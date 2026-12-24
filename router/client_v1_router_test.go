package router

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupClientV1TestEngine(t *testing.T) *gin.Engine {
	t.Helper()
	setupRelayRouterTestDB(t)
	prevSecret := common.SessionSecret
	prevBatch := common.BatchUpdateEnabled
	prevDataExport := common.DataExportEnabled
	prevLogConsume := common.LogConsumeEnabled
	common.SessionSecret = "test-client-v1-session-secret-0123456789"
	common.BatchUpdateEnabled = false
	common.DataExportEnabled = true
	common.LogConsumeEnabled = true
	service.InvalidateClientV1ConfigCache()
	t.Cleanup(func() {
		common.SessionSecret = prevSecret
		common.BatchUpdateEnabled = prevBatch
		common.DataExportEnabled = prevDataExport
		common.LogConsumeEnabled = prevLogConsume
		service.InvalidateClientV1ConfigCache()
	})

	// 连续运行两次 AutoMigrate 验证幂等性
	common.OptionMapRWMutex.Lock()
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	common.OptionMapRWMutex.Unlock()
	require.NoError(t, model.DB.AutoMigrate(
		&model.Option{},
		&model.Channel{},
		&model.Log{},
		&model.UserSession{},
		&model.UserAccessToken{},
		&model.Redemption{},
		&model.QuotaData{},
		&model.SubscriptionPlan{},
		&model.UserSubscription{},
		&model.SubscriptionPreConsumeRecord{},
		&model.SubscriptionOrder{},
		&model.TopUp{},
		&model.ClientAbility{},
		&model.ClientV1QuotaTransfer{},
	))
	require.NoError(t, model.DB.AutoMigrate(&model.ClientAbility{}, &model.ClientV1QuotaTransfer{}))
	require.NoError(t, model.InitializeUserAuthVersions())

	t.Setenv("CLIENT_V1_ABILITIES_DIR", filepath.Join(t.TempDir(), "abilities"))

	engine := gin.New()
	SetClientV1Router(engine)
	return engine
}

func doClientV1JSON(t *testing.T, handler http.Handler, method, path, bearer string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := common.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func makePKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func registerClientV1User(t *testing.T, engine *gin.Engine, username, password string) (string, string) {
	t.Helper()
	prevReg := common.RegisterEnabled
	prevPwdReg := common.PasswordRegisterEnabled
	common.RegisterEnabled = true
	common.PasswordRegisterEnabled = true
	t.Cleanup(func() {
		common.RegisterEnabled = prevReg
		common.PasswordRegisterEnabled = prevPwdReg
	})

	rec := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username": username,
		"password": password,
		"nickname": username,
		"client":   "desktop",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var env struct {
		Code int `json:"code"`
		Data struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &env))
	require.Equal(t, 0, env.Code)
	return env.Data.AccessToken, env.Data.RefreshToken
}

func startMockOpenAIUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id": "chatcmpl-mock-1",
			"object": "chat.completion",
			"created": 1700000000,
			"model": "gpt-4o-mini",
			"choices": [{
				"index": 0,
				"message": {"role": "assistant", "content": "pong"},
				"finish_reason": "stop"
			}],
			"usage": {"prompt_tokens": 12, "completion_tokens": 8, "total_tokens": 20}
		}`))
	}))
	t.Cleanup(ts.Close)
	return ts
}

func seedOpenAIChannelAndPricing(t *testing.T, baseURL, modelName string) {
	t.Helper()
	ch := &model.Channel{
		Type:     constant.ChannelTypeOpenAI,
		Key:      "sk-mock-upstream-key",
		Status:   common.ChannelStatusEnabled,
		Name:     "mock-openai",
		BaseURL:  &baseURL,
		Models:   modelName,
		Group:    "default",
		Priority: new(int64(10)),
		Weight:   new(uint(1)),
	}
	require.NoError(t, model.DB.Create(ch).Error)
	require.NoError(t, ch.AddAbilities(nil))
	model.InitChannelCache()
	model.RefreshPricing()

	// Ensure deterministic ratio for gpt-4o-mini in tests
	prevRatio := ratio_setting.GetModelRatioCopy()
	prevComp := ratio_setting.GetCompletionRatioCopy()
	_ = ratio_setting.UpdateModelRatioByJSONString(`{"gpt-4o-mini": 1.0}`)
	_ = ratio_setting.UpdateCompletionRatioByJSONString(`{"gpt-4o-mini": 2.0}`)
	t.Cleanup(func() {
		if raw, err := common.Marshal(prevRatio); err == nil {
			_ = ratio_setting.UpdateModelRatioByJSONString(string(raw))
		}
		if raw, err := common.Marshal(prevComp); err == nil {
			_ = ratio_setting.UpdateCompletionRatioByJSONString(string(raw))
		}
	})
}

func TestClientV1EndToEndAndRelayBridge(t *testing.T) {
	engine := setupClientV1TestEngine(t)

	// 1. /api/v1/info & /auth/status
	rec := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/info", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"deploy_mode":"personal"`)

	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/status", "", map[string]any{})
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"needs_setup":true`)

	// 2. 注册首用户（自动成为 root）
	_, refreshToken := registerClientV1User(t, engine, "owner", "password-12345")

	// 3. Refresh 一次性轮转
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/refresh", "", map[string]any{
		"refresh_token": refreshToken,
	})
	require.Equal(t, http.StatusOK, rec.Code)
	var refEnv struct {
		Code int `json:"code"`
		Data struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &refEnv))
	require.Equal(t, 0, refEnv.Code)
	accessToken := refEnv.Data.AccessToken

	// 4. 兑换码（复用原生 model.Redeem）
	require.NoError(t, model.DB.Create(&model.Redemption{
		UserId: 1,
		Key:    "MOULI-NATIVE-CODE",
		Status: common.RedemptionCodeStatusEnabled,
		Name:   "test",
		Quota:  500000,
	}).Error)

	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/redeem", accessToken, map[string]any{
		"code": "MOULI-NATIVE-CODE",
	})
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"redeemed":true`)
	assert.Contains(t, rec.Body.String(), `"quotaTokens":500000`)

	// 重复核销应失败
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/redeem", accessToken, map[string]any{
		"code": "MOULI-NATIVE-CODE",
	})
	assert.Equal(t, http.StatusConflict, rec.Code)

	// 5. /subscription/me（钱包余额回退模式）
	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/subscription/me", accessToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"active":true`)
	assert.Contains(t, rec.Body.String(), `"tier_id":"wallet"`)

	// 6. 管理员上架能力 + 匿名下载
	archive := []byte("PK-test-ability")
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/admin/abilities", accessToken, map[string]any{
		"slug":           "demo-skill",
		"type":           "skill",
		"name":           "Demo Skill",
		"version":        "1.0.0",
		"archive_base64": base64.StdEncoding.EncodeToString(archive),
	})
	require.Equal(t, http.StatusOK, rec.Code)

	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/abilities/skill/demo-skill/download", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, archive, rec.Body.Bytes())
	assert.NotEmpty(t, rec.Header().Get("X-Content-SHA256"))

	// 7. 验证 ClientV1RelayBridgeMiddleware 自动建托管 Token 并改写上游 Authorization/x-api-key
	bridge := gin.New()
	var capturedAuth, capturedAnthropic string
	bridge.Use(controller.ClientV1RelayBridgeMiddleware())
	bridge.POST("/llm/v1/messages", func(c *gin.Context) {
		capturedAuth = c.GetHeader("Authorization")
		capturedAnthropic = c.GetHeader("x-api-key")
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPost, "/llm/v1/messages", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Authorization", "Bearer "+accessToken)
	brec := httptest.NewRecorder()
	bridge.ServeHTTP(brec, req)
	require.Equal(t, http.StatusOK, brec.Code)
	assert.True(t, strings.HasPrefix(capturedAuth, "Bearer sk-"))
	assert.True(t, strings.HasPrefix(capturedAnthropic, "sk-"))

	// 再次调用应复用同一条托管 Token
	var tokenCount int64
	require.NoError(t, model.DB.Model(&model.Token{}).Where("user_id = ?", 1).Count(&tokenCount).Error)
	assert.Equal(t, int64(1), tokenCount)
}

func TestClientV1OAuthPKCEFlowAndSecurity(t *testing.T) {
	engine := setupClientV1TestEngine(t)
	webToken, _ := registerClientV1User(t, engine, "pkceuser", "password-12345")

	verifier := "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGH"
	challenge := makePKCEChallenge(verifier)

	// 1. Loopback redirect happy path (preserves state without duplicating it, no token leak)
	rec := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/deep-link/authorize", webToken, map[string]any{
		"client_redirect":       "http://127.0.0.1:43210/callback?state=xyz-state",
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
		"client":                "desktop",
		"client_version":        "0.6.53",
		"device_name":           "MacBook Pro",
		"platform":              "darwin",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var authEnv struct {
		Code int `json:"code"`
		Data struct {
			RedirectURL string `json:"redirect_url"`
			ExpiresIn   int    `json:"expires_in"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &authEnv))
	require.Equal(t, 0, authEnv.Code)
	require.Equal(t, 60, authEnv.Data.ExpiresIn)

	parsed, err := url.Parse(authEnv.Data.RedirectURL)
	require.NoError(t, err)
	q := parsed.Query()
	assert.Equal(t, []string{"xyz-state"}, q["state"])
	assert.Empty(t, q.Get("access_token"))
	assert.Empty(t, q.Get("refresh_token"))
	code := q.Get("code")
	require.NotEmpty(t, code)

	// 2. Exchange code with valid verifier -> returns Desktop JWT & refresh_token
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/token", "", map[string]any{
		"code":          code,
		"code_verifier": verifier,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var tokEnv struct {
		Code int `json:"code"`
		Data struct {
			AccessToken        string `json:"access_token"`
			RefreshToken       string `json:"refresh_token"`
			MustChangePassword bool   `json:"must_change_password"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &tokEnv))
	require.Equal(t, 0, tokEnv.Code)
	assert.NotEmpty(t, tokEnv.Data.AccessToken)
	assert.NotEmpty(t, tokEnv.Data.RefreshToken)
	assert.False(t, tokEnv.Data.MustChangePassword)

	// Valid Desktop JWT works on /api/v1/users/me
	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/users/me", tokEnv.Data.AccessToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)

	// 3. OWASP: Replay of consumed code must fail
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/token", "", map[string]any{
		"code":          code,
		"code_verifier": verifier,
	})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 4. OWASP: Custom scheme astravia://oauth/callback accepted
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/deep-link/authorize", webToken, map[string]any{
		"client_redirect":       "astravia://oauth/callback?state=deep-state",
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var deepEnv struct {
		Data struct {
			RedirectURL string `json:"redirect_url"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &deepEnv))
	assert.True(t, strings.HasPrefix(deepEnv.Data.RedirectURL, "astravia://oauth/callback?"))
	deepParsed, _ := url.Parse(deepEnv.Data.RedirectURL)
	assert.Equal(t, []string{"deep-state"}, deepParsed.Query()["state"])

	// 5. OWASP: Wrong verifier fails AND consumes code atomically
	badCode := deepParsed.Query().Get("code")
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/token", "", map[string]any{
		"code":          badCode,
		"code_verifier": "wrong-verifier-000000000000000000000000000000",
	})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/token", "", map[string]any{
		"code":          badCode,
		"code_verifier": verifier,
	})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 6. OWASP: Expired code rejected
	expiredCode, err := service.DefaultClientV1CodeStore.IssuePKCECode(service.ClientV1PKCECode{
		UserID:         1,
		CodeChallenge:  challenge,
		ClientRedirect: "astravia://oauth/callback?state=exp",
		ExpiresAt:      time.Now().Add(-1 * time.Second),
	})
	require.NoError(t, err)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/token", "", map[string]any{
		"code":          expiredCode,
		"code_verifier": verifier,
	})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 7. OWASP: Open redirect & non-S256 rejected
	for _, evil := range []string{
		"https://evil.example/callback?state=1",
		"javascript:alert(1)",
		"http://127.0.0.1.evil.com:8080/callback",
		"astravia://evil/callback",
	} {
		rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/deep-link/authorize", webToken, map[string]any{
			"client_redirect":       evil,
			"code_challenge":        challenge,
			"code_challenge_method": "S256",
		})
		assert.Equal(t, http.StatusBadRequest, rec.Code, "expected reject for %s", evil)
	}
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/deep-link/authorize", webToken, map[string]any{
		"client_redirect":       "astravia://oauth/callback?state=1",
		"code_challenge":        challenge,
		"code_challenge_method": "plain",
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestClientV1WebHandoffFlowAndSecurity(t *testing.T) {
	engine := setupClientV1TestEngine(t)
	desktopToken, _ := registerClientV1User(t, engine, "handoffuser", "password-12345")

	// 1. Safe next route preserved
	rec := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/web-handoff", desktopToken, map[string]any{
		"next": "/wallet",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var hEnv struct {
		Code int `json:"code"`
		Data struct {
			URL       string `json:"url"`
			ExpiresIn int    `json:"expires_in"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &hEnv))
	require.Equal(t, 0, hEnv.Code)
	assert.Equal(t, 120, hEnv.Data.ExpiresIn)
	u, err := url.Parse(hEnv.Data.URL)
	require.NoError(t, err)
	assert.Equal(t, "/auth/handoff", u.Path)
	token := u.Query().Get("token")
	require.NotEmpty(t, token)

	// 2. Consume sets refresh + session hint cookies and returns AuthBundle
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/web-handoff/consume", "", map[string]any{
		"token": token,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"success":true`)
	assert.Contains(t, rec.Body.String(), `"next":"/wallet"`)
	cookies := strings.Join(rec.Result().Header.Values("Set-Cookie"), "; ")
	assert.Contains(t, cookies, service.SessionHintCookieName+"=1")

	// 3. Replay fails
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/web-handoff/consume", "", map[string]any{
		"token": token,
	})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 4. Open-redirect next sanitized to /wallet
	assert.Equal(t, "/wallet", service.SanitizeClientV1HandoffNext("https://evil.example/steal"))
	assert.Equal(t, "/wallet", service.SanitizeClientV1HandoffNext("//evil.example/steal"))
	assert.Equal(t, "/wallet", service.SanitizeClientV1HandoffNext("/unknown/path"))
	assert.Equal(t, "/subscriptions", service.SanitizeClientV1HandoffNext("/subscriptions"))
}

func TestClientV1AdminConfigAndModelsSync(t *testing.T) {
	engine := setupClientV1TestEngine(t)
	adminToken, _ := registerClientV1User(t, engine, "admincfg", "password-12345")
	memberToken, _ := registerClientV1User(t, engine, "membercfg", "password-12345")

	// 1. Non-admin forbidden
	rec := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/admin/client-config/models", memberToken, nil)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 2. Admin saves curated model catalog
	rec = doClientV1JSON(t, engine, http.MethodPut, "/api/v1/admin/client-config/models", adminToken, map[string]any{
		"providerKey":        "moulimouli-cloud",
		"displayName":        "MouliMouli Pro Cloud",
		"syncPricingEnabled": false,
		"fallbackModel":      "gpt-4o-mini",
		"models": []map[string]any{
			{
				"id":            "gpt-4o-mini",
				"modelId":       "gpt-4o-mini",
				"name":          "GPT-4o Mini Curated",
				"api":           "openai-completions",
				"enabled":       true,
				"reasoning":     false,
				"input":         []string{"text", "image"},
				"contextWindow": 128000,
				"maxTokens":     16384,
				"cost":          map[string]any{"input": 0.15, "output": 0.6, "cacheRead": 0, "cacheWrite": 0},
				"sortOrder":     10,
			},
			{
				"id":                    "secret-reasoning",
				"modelId":               "secret-reasoning",
				"name":                  "Secret Reasoning",
				"api":                   "openai-responses",
				"enabled":               true,
				"reasoning":             true,
				"reasoningLevels":       []string{"low", "high"},
				"defaultReasoningLevel": "high",
				"input":                 []string{"text"},
				"contextWindow":         200000,
				"requireSubscription":   true,
				"cost":                  map[string]any{"input": 3, "output": 15, "cacheRead": 0, "cacheWrite": 0},
				"sortOrder":             20,
			},
			{
				"id":        "disabled-model",
				"modelId":   "disabled-model",
				"name":      "Disabled Model",
				"api":       "openai-completions",
				"enabled":   false,
				"sortOrder": 30,
			},
		},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// Member without subscription sees ONLY gpt-4o-mini
	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/providers/models.json", memberToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"GPT-4o Mini Curated"`)
	assert.Contains(t, rec.Body.String(), `"MouliMouli Pro Cloud"`)
	assert.NotContains(t, rec.Body.String(), `"secret-reasoning"`)
	assert.NotContains(t, rec.Body.String(), `"disabled-model"`)

	// Bind active subscription to member -> now sees secret-reasoning too!
	plan := &model.SubscriptionPlan{
		Title:            "Pro Monthly",
		Enabled:          true,
		DurationUnit:     model.SubscriptionDurationMonth,
		DurationValue:    1,
		TotalAmount:      100000,
		QuotaResetPeriod: model.SubscriptionResetNever,
		PriceAmount:      9.9,
		Currency:         "USD",
	}
	require.NoError(t, model.DB.Create(plan).Error)
	_, err := model.AdminBindSubscription(2, plan.Id, "test")
	require.NoError(t, err)

	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/providers/models.json", memberToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"secret-reasoning"`)
	assert.Contains(t, rec.Body.String(), `"reasoningLevels":["low","high"]`)

	// 3. Default products matrix includes Agent + AIGC (planned) and omits API Gateway,
	//    then legacy desktop names are normalized and admin updates are persisted & served publicly.
	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/products", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"id":"moulimouli-desktop"`)
	assert.Contains(t, rec.Body.String(), `"name":"MouliMouli Agent"`)
	assert.Contains(t, rec.Body.String(), `"nameZh":"MouliMouli Agent"`)
	assert.NotContains(t, rec.Body.String(), `"MouliMouli Desktop"`)
	assert.NotContains(t, rec.Body.String(), `"MouliMouli 桌面端"`)
	assert.Contains(t, rec.Body.String(), `"id":"moulimouli-aigc"`)
	assert.Contains(t, rec.Body.String(), `"route":"/products/aigc"`)
	assert.NotContains(t, rec.Body.String(), `"id":"api-gateway"`)

	rec = doClientV1JSON(t, engine, http.MethodPut, "/api/v1/admin/client-config/products", adminToken, map[string]any{
		"products": []map[string]any{
			{
				"id":            "moulimouli-desktop",
				"slug":          "desktop",
				"name":          "MouliMouli Desktop",
				"nameZh":        "MouliMouli 桌面端",
				"description":   "Updated desc",
				"descriptionZh": "更新后的描述",
				"route":         "/products/desktop",
				"icon":          "desktop",
				"badge":         "Desktop",
				"status":        "available",
				"enabled":       true,
				"sortOrder":     10,
			},
		},
		"desktop": map[string]any{
			"latestVersion":   "0.7.0",
			"releaseNotesUrl": "https://example.com/releases/0.7.0",
			"tagline":         "Next gen",
			"taglineZh":       "新一代",
			"downloads": map[string]any{
				"macArm64":      "https://example.com/MouliMouli-arm64.dmg",
				"macX64":        "",
				"winX64":        "https://example.com/MouliMouli-setup.exe",
				"linuxAppImage": "",
			},
			"highlights":   []string{"Fast"},
			"highlightsZh": []string{"快"},
		},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/products", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"name":"MouliMouli Agent"`)
	assert.Contains(t, rec.Body.String(), `"nameZh":"MouliMouli Agent"`)
	assert.NotContains(t, rec.Body.String(), `"MouliMouli Desktop"`)
	assert.NotContains(t, rec.Body.String(), `"MouliMouli 桌面端"`)
	assert.Contains(t, rec.Body.String(), `"latestVersion":"0.7.0"`)
	assert.Contains(t, rec.Body.String(), `"https://example.com/MouliMouli-arm64.dmg"`)

	// 4. Abilities admin list + draft + delete
	zero := 0
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/admin/abilities", adminToken, map[string]any{
		"slug":      "draft-mcp",
		"type":      "mcp",
		"name":      "Draft MCP",
		"version":   "0.1.0",
		"published": zero,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/abilities/market", "", nil)
	assert.NotContains(t, rec.Body.String(), `"draft-mcp"`)
	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/admin/abilities", adminToken, nil)
	assert.Contains(t, rec.Body.String(), `"draft-mcp"`)
	rec = doClientV1JSON(t, engine, http.MethodDelete, "/api/v1/admin/abilities/mcp/draft-mcp", adminToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)

	// 5. Announcements create -> list active -> close
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/admin/announcements", adminToken, map[string]any{
		"title":   "Maintenance",
		"content": "Upgrading gateway",
		"level":   "warning",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var annEnv struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &annEnv))
	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/announcements", adminToken, nil)
	assert.Contains(t, rec.Body.String(), `"Maintenance"`)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/admin/announcements/"+annEnv.Data.ID+"/close", adminToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/announcements", adminToken, nil)
	assert.NotContains(t, rec.Body.String(), `"Maintenance"`)
}

func TestClientV1FullRelaySubscriptionBillingAndUsageLoop(t *testing.T) {
	engine := setupClientV1TestEngine(t)
	upstream := startMockOpenAIUpstream(t)
	seedOpenAIChannelAndPricing(t, upstream.URL, "gpt-4o-mini")

	token, _ := registerClientV1User(t, engine, "billinguser", "password-12345")

	// Give user wallet quota and subscribe to SSE events before binding a subscription
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", 1).Update("quota", 500000).Error)
	sseCh, cancelSSE := service.DefaultClientV1SseHub.Subscribe(1)
	defer cancelSSE()

	plan := &model.SubscriptionPlan{
		Title:            "Starter Plan",
		Enabled:          true,
		DurationUnit:     model.SubscriptionDurationMonth,
		DurationValue:    1,
		TotalAmount:      200000,
		QuotaResetPeriod: model.SubscriptionResetNever,
		PriceAmount:      0,
		Currency:         "USD",
	}
	require.NoError(t, model.DB.Create(plan).Error)
	_, err := model.AdminBindSubscription(1, plan.Id, "sse-test")
	require.NoError(t, err)

	// Verify real-time SSE subscription:changed event pushed!
	select {
	case frame := <-sseCh:
		assert.Contains(t, frame, "event: subscription:changed")
	case <-time.After(2 * time.Second):
		t.Fatal("expected SSE subscription:changed event after AdminBindSubscription")
	}

	// Send real /llm/v1/chat/completions request using Desktop JWT
	rec := doClientV1JSON(t, engine, http.MethodPost, "/llm/v1/chat/completions", token, map[string]any{
		"model":    "gpt-4o-mini",
		"messages": []map[string]any{{"role": "user", "content": "ping"}},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"pong"`)

	// Flush buffered QuotaData and verify /api/v1/usage/me/series returns non-empty points
	model.SaveQuotaDataCache()
	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/usage/me/series?days=7", token, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var usageEnv struct {
		Code int `json:"code"`
		Data struct {
			Points []struct {
				Requests int64 `json:"requests"`
				Tokens   int64 `json:"tokens"`
			} `json:"points"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &usageEnv))
	require.Equal(t, 0, usageEnv.Code)
	require.NotEmpty(t, usageEnv.Data.Points, "expected non-empty usage points after relay call")
	assert.GreaterOrEqual(t, usageEnv.Data.Points[0].Requests, int64(1))
	assert.GreaterOrEqual(t, usageEnv.Data.Points[0].Tokens, int64(1))
}

func TestClientV1CrossRepoContractVerifier(t *testing.T) {
	if _, err := exec.LookPath("bun"); err != nil {
		t.Skip("bun not installed")
	}
	engine := setupClientV1TestEngine(t)
	upstream := startMockOpenAIUpstream(t)
	seedOpenAIChannelAndPricing(t, upstream.URL, "gpt-4o-mini")

	srv := httptest.NewServer(engine)
	defer srv.Close()
	t.Setenv("CLIENT_V1_PUBLIC_BASE_URL", srv.URL)

	// 创建用户与兑换码
	registerClientV1User(t, engine, "alice", "password-12345")
	require.NoError(t, model.DB.Create(&model.Redemption{
		UserId: 1,
		Key:    "CONTRACT-REDEEM",
		Status: common.RedemptionCodeStatusEnabled,
		Name:   "contract",
		Quota:  100000,
	}).Error)

	cmd := exec.Command(
		"bun",
		"/Users/apple/Desktop/moulimouli-agents/scripts/verify-bff-contract.mjs",
		"--server", srv.URL+"/api/v1",
		"--username", "alice",
		"--password", "password-12345",
		"--redeem-code", "CONTRACT-REDEEM",
		"--probe-llm", "moulimouli-cloud/gpt-4o-mini",
		"--no-refresh",
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "contract verifier failed:\n%s", string(out))
	assert.Contains(t, string(out), "全部必填契约项通过")
	assert.Contains(t, string(out), "HTTP 200")
}

func TestClientV1OIDCProviderFlowAndSecurity(t *testing.T) {
	engine := setupClientV1TestEngine(t)
	adminToken, _ := registerClientV1User(t, engine, "oidcadmin", "password-12345")

	// 1. Admin configures MouliMouli AIGC OIDC client; response must redact secret
	const clientSecret = "aigc-oidc-secret-0123456789"
	const redirectURI = "https://aigc.moulimouli.example/api/auth/oidc/callback"
	rec := doClientV1JSON(t, engine, http.MethodPut, "/api/v1/admin/client-config/oidc", adminToken, map[string]any{
		"issuer": "https://api.moulimouli.example",
		"clients": []map[string]any{
			{
				"clientId":      "moulimouli-aigc",
				"name":          "MouliMouli AIGC",
				"clientSecret":  clientSecret,
				"redirectUris":  []string{redirectURI},
				"allowedScopes": []string{"openid", "profile", "email"},
				"enabled":       true,
			},
		},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), clientSecret)
	assert.Contains(t, rec.Body.String(), `"hasSecret":true`)

	// 2. Discovery & JWKS
	rec = doClientV1JSON(t, engine, http.MethodGet, "/.well-known/openid-configuration", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"issuer":"https://api.moulimouli.example"`)
	assert.Contains(t, rec.Body.String(), `"jwks_uri":"https://api.moulimouli.example/.well-known/jwks.json"`)

	rec = doClientV1JSON(t, engine, http.MethodGet, "/.well-known/jwks.json", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	var jwks struct {
		Keys []struct {
			Kty string `json:"kty"`
			Alg string `json:"alg"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &jwks))
	require.Len(t, jwks.Keys, 1)
	assert.Equal(t, "RS256", jwks.Keys[0].Alg)

	// 3. Reject untrusted redirect_uri without redirecting
	verifier := "oidc-pkce-verifier-0123456789abcdefghijklmnopqrstuvwxyz"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	badReq := httptest.NewRequest(http.MethodGet, "/api/v1/oidc/authorize?client_id=moulimouli-aigc&redirect_uri=https://evil.example/cb&response_type=code&scope=openid&code_challenge="+challenge+"&code_challenge_method=S256", nil)
	badRec := httptest.NewRecorder()
	engine.ServeHTTP(badRec, badReq)
	require.Equal(t, http.StatusBadRequest, badRec.Code)

	// 4. Valid authorize approve issues single-use code
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/oidc/authorize/approve", adminToken, map[string]any{
		"client_id":             "moulimouli-aigc",
		"redirect_uri":          redirectURI,
		"response_type":         "code",
		"scope":                 "openid profile email",
		"state":                 "st-12345",
		"nonce":                 "nonce-xyz",
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var approveEnv struct {
		Code int `json:"code"`
		Data struct {
			RedirectURL string `json:"redirect_url"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &approveEnv))
	parsedRedirect, err := url.Parse(approveEnv.Data.RedirectURL)
	require.NoError(t, err)
	assert.Equal(t, "st-12345", parsedRedirect.Query().Get("state"))
	code := parsedRedirect.Query().Get("code")
	require.NotEmpty(t, code)

	// 5. Exchange code via standard form-encoded POST + Basic Auth
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
	}
	tokenReq := httptest.NewRequest(http.MethodPost, "/api/v1/oidc/token", strings.NewReader(form.Encode()))
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenReq.SetBasicAuth("moulimouli-aigc", clientSecret)
	tokenRec := httptest.NewRecorder()
	engine.ServeHTTP(tokenRec, tokenReq)
	require.Equal(t, http.StatusOK, tokenRec.Code, tokenRec.Body.String())

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
		TokenType   string `json:"token_type"`
	}
	require.NoError(t, common.Unmarshal(tokenRec.Body.Bytes(), &tokenResp))
	require.NotEmpty(t, tokenResp.IDToken)
	require.NotEmpty(t, tokenResp.AccessToken)

	// Verify RS256 ID token signature against published JWKS public key
	parts := strings.Split(tokenResp.IDToken, ".")
	require.Len(t, parts, 3)
	nBytes, err := base64.RawURLEncoding.DecodeString(jwks.Keys[0].N)
	require.NoError(t, err)
	eBytes, err := base64.RawURLEncoding.DecodeString(jwks.Keys[0].E)
	require.NoError(t, err)
	pubKey := &rsa.PublicKey{
		N: new(big.Int).SetBytes(nBytes),
		E: int(new(big.Int).SetBytes(eBytes).Int64()),
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	require.NoError(t, err)
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	require.NoError(t, rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, digest[:], sigBytes))

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var idClaims map[string]any
	require.NoError(t, common.Unmarshal(payloadBytes, &idClaims))
	assert.Equal(t, "https://api.moulimouli.example", idClaims["iss"])
	assert.Equal(t, "1", idClaims["sub"])
	assert.Equal(t, "moulimouli-aigc", idClaims["aud"])
	assert.Equal(t, "nonce-xyz", idClaims["nonce"])
	assert.Equal(t, "oidcadmin", idClaims["preferred_username"])

	// 6. Replay of consumed code MUST fail
	replayReq := httptest.NewRequest(http.MethodPost, "/api/v1/oidc/token", strings.NewReader(form.Encode()))
	replayReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	replayReq.SetBasicAuth("moulimouli-aigc", clientSecret)
	replayRec := httptest.NewRecorder()
	engine.ServeHTTP(replayRec, replayReq)
	require.Equal(t, http.StatusBadRequest, replayRec.Code)

	// 7. UserInfo endpoint returns claims for OIDC access token
	uiRec := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/oidc/userinfo", tokenResp.AccessToken, nil)
	require.Equal(t, http.StatusOK, uiRec.Code, uiRec.Body.String())
	assert.Contains(t, uiRec.Body.String(), `"sub":"1"`)
	assert.Contains(t, uiRec.Body.String(), `"preferred_username":"oidcadmin"`)
}

func TestClientV1QuotaTransferFlowAndRollback(t *testing.T) {
	engine := setupClientV1TestEngine(t)
	adminToken, _ := registerClientV1User(t, engine, "transferuser", "password-12345")
	const initialQuota = 10_000_000 // $20 USD (500,000 quota = $1)
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", 1).Update("quota", initialQuota).Error)

	const hmacSecret = "bridge-test-hmac-secret-0123456789"
	var mode atomic.Int32 // 0 = ok, 1 = 404 unbound, 2 = 503 transient
	var lastTransferID string

	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		ts := r.Header.Get(service.ClientV1BridgeHeaderTimestamp)
		gotSig := r.Header.Get(service.ClientV1BridgeHeaderSignature)
		wantSig := service.ComputeClientV1BridgeHMAC(hmacSecret, ts, raw)
		require.Equal(t, wantSig, gotSig, "HMAC signature mismatch")

		var payload map[string]any
		require.NoError(t, common.Unmarshal(raw, &payload))
		lastTransferID = payload["transfer_id"].(string)

		switch mode.Load() {
		case 1:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"user_not_bound","error":"account not bound"}`))
		case 2:
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"code":"unavailable","error":"temporary outage"}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"granted":true,"idempotent":false,"ledger_entry_id":"ledg_001"}`))
		}
	}))
	defer downstream.Close()

	// Admin configures target
	rec := doClientV1JSON(t, engine, http.MethodPut, "/api/v1/admin/client-config/transfers", adminToken, map[string]any{
		"targets": []map[string]any{
			{
				"id":            "moulimouli-aigc",
				"name":          "MouliMouli AIGC",
				"nameZh":        "MouliMouli AIGC",
				"endpointUrl":   downstream.URL,
				"hmacSecret":    hmacSecret,
				"creditsPerUsd": 7.0,
				"unitLabel":     "Credits",
				"unitLabelZh":   "积分",
				"minUsd":        1.0,
				"maxUsd":        500.0,
				"enabled":       true,
			},
		},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), hmacSecret)

	// 1. Successful transfer ($2 -> 1,000,000 quota deducted, 14 credits granted)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/transfers", adminToken, map[string]any{
		"target_product": "moulimouli-aigc",
		"usd_amount":     2.0,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"status":"completed"`)
	assert.Contains(t, rec.Body.String(), `"target_credits":14`)
	var u model.User
	require.NoError(t, model.DB.First(&u, 1).Error)
	assert.Equal(t, initialQuota-1_000_000, u.Quota)

	// 2. Deterministic 404 (unbound user) -> automatic atomic refund
	mode.Store(1)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/transfers", adminToken, map[string]any{
		"target_product": "moulimouli-aigc",
		"usd_amount":     3.0,
	})
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.NoError(t, model.DB.First(&u, 1).Error)
	assert.Equal(t, initialQuota-1_000_000, u.Quota, "quota must be refunded on 404")

	// 3. Transient 503 -> kept pending, then safe idempotent retry completes it
	mode.Store(2)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/transfers", adminToken, map[string]any{
		"target_product": "moulimouli-aigc",
		"usd_amount":     1.0,
	})
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"status":"pending"`)
	pendingID := lastTransferID
	require.NotEmpty(t, pendingID)

	mode.Store(0)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/transfers/"+pendingID+"/retry", adminToken, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"status":"completed"`)
	assert.Equal(t, pendingID, lastTransferID, "retry must send identical transfer_id")
	require.NoError(t, model.DB.First(&u, 1).Error)
	assert.Equal(t, initialQuota-1_500_000, u.Quota)
}
