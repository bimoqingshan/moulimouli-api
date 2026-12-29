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
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/pquerna/otp/totp"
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
		&model.AuditLog{},
		&model.UserSession{},
		&model.UserAccessToken{},
		&model.TwoFA{},
		&model.AuthFlow{},
		&model.PasskeyCredential{},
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

	// 2. 注册首用户（公开注册不再提权为 root）
	_, refreshToken := registerClientV1User(t, engine, "owner", "password-12345")
	var owner model.User
	require.NoError(t, model.DB.Where("username = ?", "owner").First(&owner).Error)
	assert.Equal(t, common.RoleCommonUser, owner.Role)
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", owner.Id).Update("role", common.RoleRootUser).Error)
	require.NoError(t, model.PublishUserAuthCache(owner.Id))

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
	assert.Contains(t, rec.Body.String(), `"currency":{`)
	assert.Contains(t, rec.Body.String(), `"quota_per_unit":`)
	assert.Contains(t, rec.Body.String(), `"usd_exchange_rate":`)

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

	// 无效/过期 JWT 返回 401，同时包含 envelope code 与 OpenAI 兼容 error 字段
	unauthReq := httptest.NewRequest(http.MethodPost, "/llm/v1/messages", bytes.NewReader([]byte(`{}`)))
	unauthReq.Header.Set("Authorization", "Bearer invalid-jwt")
	unauthRec := httptest.NewRecorder()
	bridge.ServeHTTP(unauthRec, unauthReq)
	require.Equal(t, http.StatusUnauthorized, unauthRec.Code)
	var unauthBody map[string]any
	require.NoError(t, common.Unmarshal(unauthRec.Body.Bytes(), &unauthBody))
	assert.Equal(t, float64(40100), unauthBody["code"])
	errObj, ok := unauthBody["error"].(map[string]any)
	require.True(t, ok, "expected OpenAI-compatible error object in 401 body")
	assert.Equal(t, "authentication_error", errObj["type"])

	// 验证未部署的 /releases/* 和 /llm/* 不落入 SPA index.html，返回 404 而非 200 text/html
	webEngine := gin.New()
	SetWebRouter(webEngine, WebAssets{IndexPage: []byte("<html><body>spa</body></html>")}, func(c *gin.Context) { c.Next() })
	for _, path := range []string{"/releases/desktop/stable/latest-mac.yml", "/llm/v1/unknown"} {
		wreq := httptest.NewRequest(http.MethodGet, path, nil)
		wreq.RequestURI = path
		wrec := httptest.NewRecorder()
		webEngine.ServeHTTP(wrec, wreq)
		assert.Equal(t, http.StatusNotFound, wrec.Code, "path=%s", path)
		assert.NotContains(t, wrec.Header().Get("Content-Type"), "text/html", "path=%s", path)
	}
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
	assert.Empty(t, u.Query().Get("token"), "handoff token must not appear in URL query string")
	assert.Equal(t, "/wallet", u.Query().Get("next"))
	fragValues, err := url.ParseQuery(u.Fragment)
	require.NoError(t, err)
	token := fragValues.Get("token")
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
	require.NoError(t, model.DB.Model(&model.User{}).Where("username = ?", "admincfg").Update("role", common.RoleRootUser).Error)
	require.NoError(t, model.PublishUserAuthCache(1))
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
			Currency struct {
				DisplayType     string  `json:"display_type"`
				Symbol          string  `json:"symbol"`
				QuotaPerUnit    float64 `json:"quota_per_unit"`
				USDExchangeRate float64 `json:"usd_exchange_rate"`
			} `json:"currency"`
			Points []struct {
				Requests int64 `json:"requests"`
				Tokens   int64 `json:"tokens"`
			} `json:"points"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &usageEnv))
	require.Equal(t, 0, usageEnv.Code)
	assert.NotEmpty(t, usageEnv.Data.Currency.DisplayType)
	assert.Greater(t, usageEnv.Data.Currency.QuotaPerUnit, 0.0)
	assert.Greater(t, usageEnv.Data.Currency.USDExchangeRate, 0.0)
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
	require.NoError(t, model.DB.Model(&model.User{}).Where("username = ?", "oidcadmin").Update("role", common.RoleRootUser).Error)
	require.NoError(t, model.PublishUserAuthCache(1))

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
	require.NoError(t, model.DB.Model(&model.User{}).Where("username = ?", "transferuser").Update("role", common.RoleRootUser).Error)
	require.NoError(t, model.PublishUserAuthCache(1))
	fetchSetting := system_setting.GetFetchSetting()
	prevSSRF := fetchSetting.EnableSSRFProtection
	fetchSetting.EnableSSRFProtection = false
	t.Cleanup(func() {
		fetchSetting.EnableSSRFProtection = prevSSRF
	})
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

func TestClientV1ProvidersModelsClassificationAndMediaRoutesAuth(t *testing.T) {
	engine := setupClientV1TestEngine(t)
	adminToken, _ := registerClientV1User(t, engine, "modeladmin", "StrongPass123!")
	require.NoError(t, model.DB.Model(&model.User{}).Where("username = ?", "modeladmin").Update("role", common.RoleRootUser).Error)

	// Save curated mixed-category models
	saveRec := doClientV1JSON(t, engine, http.MethodPut, "/api/v1/admin/client-config/models", adminToken, map[string]any{
		"providerKey":        "moulimouli-cloud",
		"displayName":        "MouliMouli Cloud",
		"syncPricingEnabled": false,
		"models": []map[string]any{
			{"id": "claude-sonnet-4-6", "enabled": true},
			{"id": "gpt-image-2", "enabled": true},
			{"id": "seedance-2.5-flash-w", "enabled": true},
			{"id": "whisper-1", "enabled": true},
			{"id": "text-embedding-3-large", "enabled": true},
		},
	})
	require.Equal(t, http.StatusOK, saveRec.Code, saveRec.Body.String())

	// Fetch /api/v1/providers/models.json and verify classification fields
	rec := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/providers/models.json", adminToken, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var payload struct {
		Code int `json:"code"`
		Data struct {
			Providers map[string]struct {
				DisplayName string `json:"displayName"`
				Models      []struct {
					ID         string   `json:"id"`
					Category   string   `json:"category"`
					Vendor     string   `json:"vendor"`
					Input      []string `json:"input"`
					Reasoning  bool     `json:"reasoning"`
					MediaModes []string `json:"mediaModes"`
				} `json:"models"`
			} `json:"providers"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &payload))
	assert.Equal(t, 0, payload.Code)
	provider := payload.Data.Providers["moulimouli-cloud"]
	require.Len(t, provider.Models, 5)
	byID := map[string]struct {
		Category   string
		Vendor     string
		Input      []string
		Reasoning  bool
		MediaModes []string
	}{}
	for _, m := range provider.Models {
		byID[m.ID] = struct {
			Category   string
			Vendor     string
			Input      []string
			Reasoning  bool
			MediaModes []string
		}{m.Category, m.Vendor, m.Input, m.Reasoning, m.MediaModes}
	}
	assert.Equal(t, "text", byID["claude-sonnet-4-6"].Category)
	assert.Equal(t, "Anthropic", byID["claude-sonnet-4-6"].Vendor)
	assert.True(t, byID["claude-sonnet-4-6"].Reasoning)
	assert.Contains(t, byID["claude-sonnet-4-6"].Input, "image")
	assert.Equal(t, "image", byID["gpt-image-2"].Category)
	assert.Contains(t, byID["gpt-image-2"].MediaModes, "text-to-image")
	assert.Equal(t, "video", byID["seedance-2.5-flash-w"].Category)
	assert.Equal(t, "ByteDance", byID["seedance-2.5-flash-w"].Vendor)
	assert.Contains(t, byID["seedance-2.5-flash-w"].MediaModes, "text-to-video")
	assert.Equal(t, "audio", byID["whisper-1"].Category)
	assert.Equal(t, "embedding", byID["text-embedding-3-large"].Category)

	// New multimodal /llm/v1/* routes must be registered and guarded by JWT auth
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/llm/v1/images/generations"},
		{http.MethodPost, "/llm/v1/images/edits"},
		{http.MethodPost, "/llm/v1/videos"},
		{http.MethodGet, "/llm/v1/videos/task-123"},
		{http.MethodPost, "/llm/v1/video/generations"},
		{http.MethodGet, "/llm/v1/video/generations/task-123"},
		{http.MethodPost, "/llm/v1/embeddings"},
		{http.MethodPost, "/llm/v1/rerank"},
		{http.MethodPost, "/llm/v1/audio/speech"},
	} {
		unauthRec := doClientV1JSON(t, engine, tc.method, tc.path, "", nil)
		assert.Equal(t, http.StatusUnauthorized, unauthRec.Code, "%s %s should require auth", tc.method, tc.path)
	}
}

func TestClientV1SecurityHardening(t *testing.T) {
	engine := setupClientV1TestEngine(t)

	prevReg := common.RegisterEnabled
	prevPwdReg := common.PasswordRegisterEnabled
	prevPwdLogin := common.PasswordLoginEnabled
	prevEmailVerify := common.EmailVerificationEnabled
	common.RegisterEnabled = true
	common.PasswordRegisterEnabled = true
	common.PasswordLoginEnabled = true
	common.EmailVerificationEnabled = false
	t.Cleanup(func() {
		common.RegisterEnabled = prevReg
		common.PasswordRegisterEnabled = prevPwdReg
		common.PasswordLoginEnabled = prevPwdLogin
		common.EmailVerificationEnabled = prevEmailVerify
	})

	// 1. First registered user stays RoleCommonUser; unverified email is dropped when EmailVerificationEnabled=false
	rec := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username": "firstreg",
		"password": "StrongPassword123!",
		"email":    "spoofed@example.com",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var regEnv struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &regEnv))
	var firstUser model.User
	require.NoError(t, model.DB.Where("username = ?", "firstreg").First(&firstUser).Error)
	assert.Equal(t, common.RoleCommonUser, firstUser.Role)
	assert.Empty(t, firstUser.Email)

	// 2. PUT /api/v1/users/me rejects direct email mutation
	rec = doClientV1JSON(t, engine, http.MethodPut, "/api/v1/users/me", regEnv.Data.AccessToken, map[string]any{
		"email": "victim@example.com",
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// 3. Register enforces EmailVerificationEnabled
	common.EmailVerificationEnabled = true
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username": "emailuser",
		"password": "StrongPassword123!",
		"email":    "verified@example.com",
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	common.RegisterVerificationCodeWithKey("verified@example.com", "654321", common.EmailVerificationPurpose)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username": "emailuser",
		"password": "StrongPassword123!",
		"email":    "verified@example.com",
		"code":     "654321",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var emailUser model.User
	require.NoError(t, model.DB.Where("username = ?", "emailuser").First(&emailUser).Error)
	assert.Equal(t, "verified@example.com", emailUser.Email)
	common.EmailVerificationEnabled = false

	// 4. Login respects PasswordLoginEnabled, updates LastLoginAt, and creates login audit
	common.PasswordLoginEnabled = false
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "firstreg",
		"password": "StrongPassword123!",
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)
	common.PasswordLoginEnabled = true

	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "firstreg",
		"password": "StrongPassword123!",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NoError(t, model.DB.First(&firstUser, firstUser.Id).Error)
	assert.Greater(t, firstUser.LastLoginAt, int64(0))
	var auditCount int64
	require.NoError(t, model.DB.Model(&model.AuditLog{}).Where("user_id = ? AND action = ?", firstUser.Id, "login").Count(&auditCount).Error)
	assert.GreaterOrEqual(t, auditCount, int64(1))

	// 5. Login with 2FA returns challenge for /auth/login/2fa; Passkey-only blocked; password change requires step-up proof
	require.NoError(t, model.DB.Create(&model.TwoFA{
		UserId:    emailUser.Id,
		Secret:    "JBSWY3DPEHPK3PXP",
		IsEnabled: true,
	}).Error)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "emailuser",
		"password": "StrongPassword123!",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var chEnv struct {
		Code int `json:"code"`
		Data struct {
			TwoFactorRequired bool   `json:"two_factor_required"`
			Challenge         string `json:"challenge"`
			AccessToken       string `json:"access_token"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &chEnv))
	assert.Equal(t, 0, chEnv.Code)
	assert.True(t, chEnv.Data.TwoFactorRequired)
	assert.NotEmpty(t, chEnv.Data.Challenge)
	assert.Empty(t, chEnv.Data.AccessToken)

	// Wrong TOTP code rejected
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login/2fa", "", map[string]any{
		"challenge": chEnv.Data.Challenge,
		"code":      "000000",
	})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// Valid TOTP code accepted and challenge cannot be replayed
	totpCode, err := totp.GenerateCode("JBSWY3DPEHPK3PXP", time.Now())
	require.NoError(t, err)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login/2fa", "", map[string]any{
		"challenge": chEnv.Data.Challenge,
		"code":      totpCode,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"access_token"`)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login/2fa", "", map[string]any{
		"challenge": chEnv.Data.Challenge,
		"code":      totpCode,
	})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// Passkey-only user rejected on password login (must use browser flow)
	passkeyUser := model.User{
		Username: "passkeyonly",
		Password: "StrongPassword123!",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
	}
	require.NoError(t, passkeyUser.Insert(0))
	require.NoError(t, model.DB.Create(&model.PasskeyCredential{
		UserID:       passkeyUser.Id,
		CredentialID: "cred-test-1",
		PublicKey:    "pk-test-1",
	}).Error)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "passkeyonly",
		"password": "StrongPassword123!",
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Brute-force lockout triggers 429 after 5 failed attempts
	service.DefaultClientV1LoginGuard.Reset("lockoutuser", "192.0.2.1")
	for range 5 {
		rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
			"username": "lockoutuser",
			"password": "wrong-password",
		})
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	}
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "lockoutuser",
		"password": "wrong-password",
	})
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	service.DefaultClientV1LoginGuard.Reset("lockoutuser", "192.0.2.1")

	bundle2FA, err := service.CreateLoginSession(emailUser.Id, "test", "127.0.0.1", "test")
	require.NoError(t, err)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/password/change", bundle2FA.AccessToken, map[string]any{
		"old_password": "StrongPassword123!",
		"new_password": "NewStrongPassword456!",
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "SECURITY_PROOF_REQUIRED")

	// Non-2FA password change succeeds and revokes prior session
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/password/change", regEnv.Data.AccessToken, map[string]any{
		"old_password": "StrongPassword123!",
		"new_password": "NewStrongPassword456!",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/users/me", regEnv.Data.AccessToken, nil)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 6. BotProtectionCheck enforced on register (while login stays compatible with Desktop)
	common.OptionMapRWMutex.Lock()
	prevBot := common.OptionMap[common.BotProtectionOption]
	common.OptionMap[common.BotProtectionOption] = `{"provider":"turnstile","secret_key":"test-secret"}`
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		if prevBot == "" {
			delete(common.OptionMap, common.BotProtectionOption)
		} else {
			common.OptionMap[common.BotProtectionOption] = prevBot
		}
		common.OptionMapRWMutex.Unlock()
	})
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "firstreg",
		"password": "NewStrongPassword456!",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username": "blockedreg",
		"password": "StrongPassword123!",
	})
	assert.Contains(t, rec.Body.String(), "Turnstile token is empty")
	common.OptionMapRWMutex.Lock()
	delete(common.OptionMap, common.BotProtectionOption)
	common.OptionMapRWMutex.Unlock()

	// 7. OIDC scope filtering & duplicate email => email_verified: false & ignores X-Forwarded-Host
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", firstUser.Id).Update("role", common.RoleRootUser).Error)
	require.NoError(t, model.PublishUserAuthCache(firstUser.Id))
	loginRec := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "firstreg",
		"password": "NewStrongPassword456!",
	})
	require.Equal(t, http.StatusOK, loginRec.Code, loginRec.Body.String())
	var adminEnv struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(loginRec.Body.Bytes(), &adminEnv))

	const oidcSecret = "oidc-sec-test-secret-0123456789"
	const oidcCB = "https://aigc.example/cb"
	rec = doClientV1JSON(t, engine, http.MethodPut, "/api/v1/admin/client-config/oidc", adminEnv.Data.AccessToken, map[string]any{
		"issuer": "",
		"clients": []map[string]any{{
			"clientId":      "scope-test",
			"name":          "Scope Test",
			"clientSecret":  oidcSecret,
			"redirectUris":  []string{oidcCB},
			"allowedScopes": []string{"openid", "profile", "email"},
			"enabled":       true,
		}},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// Issuer ignores spoofed X-Forwarded-Host
	prevServerAddr := system_setting.ServerAddress
	system_setting.ServerAddress = ""
	t.Cleanup(func() {
		system_setting.ServerAddress = prevServerAddr
	})
	discReq := httptest.NewRequest(http.MethodGet, "/.well-known/openid-configuration", nil)
	discReq.Host = "api.moulimouli.example"
	discReq.Header.Set("X-Forwarded-Host", "evil.example")
	discReq.Header.Set("X-Forwarded-Proto", "https")
	discRec := httptest.NewRecorder()
	engine.ServeHTTP(discRec, discReq)
	require.Equal(t, http.StatusOK, discRec.Code)
	assert.NotContains(t, discRec.Body.String(), "evil.example")
	assert.Contains(t, discRec.Body.String(), "https://api.moulimouli.example")
	system_setting.ServerAddress = prevServerAddr

	// OpenID-only scope omits profile and email claims
	verifier := "sec-pkce-verifier-0123456789abcdefghijklmnopqrstuvwxyz"
	challenge := makePKCEChallenge(verifier)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/oidc/authorize/approve", adminEnv.Data.AccessToken, map[string]any{
		"client_id":             "scope-test",
		"redirect_uri":          oidcCB,
		"response_type":         "code",
		"scope":                 "openid",
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var appEnv struct {
		Data struct {
			RedirectURL string `json:"redirect_url"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &appEnv))
	uParsed, _ := url.Parse(appEnv.Data.RedirectURL)
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {uParsed.Query().Get("code")},
		"redirect_uri":  {oidcCB},
		"code_verifier": {verifier},
	}
	tokReq := httptest.NewRequest(http.MethodPost, "/api/v1/oidc/token", strings.NewReader(form.Encode()))
	tokReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokReq.SetBasicAuth("scope-test", oidcSecret)
	tokRec := httptest.NewRecorder()
	engine.ServeHTTP(tokRec, tokReq)
	require.Equal(t, http.StatusOK, tokRec.Code, tokRec.Body.String())
	var tokResp struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	require.NoError(t, common.Unmarshal(tokRec.Body.Bytes(), &tokResp))
	uiRec := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/oidc/userinfo", tokResp.AccessToken, nil)
	require.Equal(t, http.StatusOK, uiRec.Code)
	assert.NotContains(t, uiRec.Body.String(), "preferred_username")
	assert.NotContains(t, uiRec.Body.String(), "email")

	// Duplicate email in DB emits email_verified: false
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", firstUser.Id).Update("email", "verified@example.com").Error)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/oidc/authorize/approve", adminEnv.Data.AccessToken, map[string]any{
		"client_id":             "scope-test",
		"redirect_uri":          oidcCB,
		"response_type":         "code",
		"scope":                 "openid email",
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &appEnv))
	uParsed, _ = url.Parse(appEnv.Data.RedirectURL)
	form.Set("code", uParsed.Query().Get("code"))
	tokReq = httptest.NewRequest(http.MethodPost, "/api/v1/oidc/token", strings.NewReader(form.Encode()))
	tokReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokReq.SetBasicAuth("scope-test", oidcSecret)
	tokRec = httptest.NewRecorder()
	engine.ServeHTTP(tokRec, tokReq)
	require.Equal(t, http.StatusOK, tokRec.Code, tokRec.Body.String())
	require.NoError(t, common.Unmarshal(tokRec.Body.Bytes(), &tokResp))
	uiRec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/oidc/userinfo", tokResp.AccessToken, nil)
	require.Equal(t, http.StatusOK, uiRec.Code)
	assert.Contains(t, uiRec.Body.String(), `"email_verified":false`)

	// 8. Security headers, CORS without credentials on wildcard, SSE ticket single-use
	secReq := httptest.NewRequest(http.MethodGet, "/api/v1/info", nil)
	secReq.Header.Set("X-Forwarded-Proto", "https")
	secRec := httptest.NewRecorder()
	engine.ServeHTTP(secRec, secReq)
	assert.Equal(t, "nosniff", secRec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", secRec.Header().Get("X-Frame-Options"))
	assert.Equal(t, "strict-origin-when-cross-origin", secRec.Header().Get("Referrer-Policy"))
	assert.Equal(t, "frame-ancestors 'none'", secRec.Header().Get("Content-Security-Policy"))
	assert.Equal(t, "max-age=31536000; includeSubDomains", secRec.Header().Get("Strict-Transport-Security"))

	corsEngine := gin.New()
	corsEngine.Use(middleware.RelayCORS())
	corsEngine.GET("/ok", func(c *gin.Context) { c.Status(http.StatusOK) })
	corsEngine.POST("/v1/chat/completions", func(c *gin.Context) { c.Status(http.StatusOK) })
	preflightReq := httptest.NewRequest(http.MethodOptions, "/v1/chat/completions", nil)
	preflightReq.Header.Set("Origin", "https://app.example")
	preflightReq.Header.Set("Access-Control-Request-Method", "POST")
	preflightRec := httptest.NewRecorder()
	corsEngine.ServeHTTP(preflightRec, preflightReq)
	assert.Equal(t, http.StatusNoContent, preflightRec.Code)
	assert.Equal(t, "*", preflightRec.Header().Get("Access-Control-Allow-Origin"))
	assert.Empty(t, preflightRec.Header().Get("Access-Control-Allow-Credentials"))
	nonRelayReq := httptest.NewRequest(http.MethodGet, "/api/nonexistent", nil)
	nonRelayReq.Header.Set("Origin", "https://evil.example")
	nonRelayRec := httptest.NewRecorder()
	corsEngine.ServeHTTP(nonRelayRec, nonRelayReq)
	assert.Empty(t, nonRelayRec.Header().Get("Access-Control-Allow-Origin"))

	ticketRec := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/events/ticket", adminEnv.Data.AccessToken, nil)
	require.Equal(t, http.StatusOK, ticketRec.Code, ticketRec.Body.String())
	var tEnv struct {
		Data struct {
			Ticket    string `json:"ticket"`
			ExpiresIn int    `json:"expires_in"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(ticketRec.Body.Bytes(), &tEnv))
	require.NotEmpty(t, tEnv.Data.Ticket)
	assert.Equal(t, 30, tEnv.Data.ExpiresIn)
	uid, err := service.DefaultClientV1CodeStore.ConsumeSSETicket(tEnv.Data.Ticket)
	require.NoError(t, err)
	assert.Equal(t, firstUser.Id, uid)
	_, err = service.DefaultClientV1CodeStore.ConsumeSSETicket(tEnv.Data.Ticket)
	assert.Error(t, err, "SSE ticket must be single-use")

	// 9. Transfer SSRF protection blocks loopback and metadata IPs when enabled
	fetchSetting := system_setting.GetFetchSetting()
	prevSSRF := fetchSetting.EnableSSRFProtection
	fetchSetting.EnableSSRFProtection = true
	t.Cleanup(func() {
		fetchSetting.EnableSSRFProtection = prevSSRF
	})
	for _, blocked := range []string{"http://127.0.0.1:8080/grant", "http://169.254.169.254/latest/meta-data/"} {
		rec = doClientV1JSON(t, engine, http.MethodPut, "/api/v1/admin/client-config/transfers", adminEnv.Data.AccessToken, map[string]any{
			"targets": []map[string]any{{
				"id":            "ssrf-test",
				"name":          "SSRF Test",
				"endpointUrl":   blocked,
				"hmacSecret":    "hmac-secret-0123456789",
				"creditsPerUsd": 7.0,
				"enabled":       true,
			}},
		})
		assert.Equal(t, http.StatusBadRequest, rec.Code, "expected SSRF reject for %s", blocked)
	}

	// 10. Ability download sanitizes Content-Disposition filename
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/admin/abilities", adminEnv.Data.AccessToken, map[string]any{
		"slug":           `evil"name`,
		"type":           "skill",
		"name":           "Evil",
		"version":        `1.0";x=y`,
		"archive_base64": base64.StdEncoding.EncodeToString([]byte("PK-safe")),
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	dlRec := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/abilities/skill/"+url.PathEscape(`evil"name`)+"/download", "", nil)
	require.Equal(t, http.StatusOK, dlRec.Code)
	assert.Equal(t, `attachment; filename="evil_name-1.0_x_y.zip"`, dlRec.Header().Get("Content-Disposition"))
	assert.Equal(t, "nosniff", dlRec.Header().Get("X-Content-Type-Options"))
}
