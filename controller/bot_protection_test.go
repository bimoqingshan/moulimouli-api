package controller

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBotProtectionSettings(t *testing.T) {
	user, _ := setupAccessTokenAudit(t)
	require.NoError(t, model.DB.AutoMigrate(&model.SystemTask{}))
	var version string
	require.NoError(t, model.DB.Raw("SELECT sqlite_version()").Scan(&version).Error)
	t.Log("SQLite", version)
	previous, enabled, site, key := common.OptionMap, common.TurnstileCheckEnabled, common.TurnstileSiteKey, common.TurnstileSecretKey
	t.Cleanup(func() {
		common.OptionMap, common.TurnstileCheckEnabled, common.TurnstileSiteKey, common.TurnstileSecretKey = previous, enabled, site, key
	})
	common.OptionMap = map[string]string{}
	common.TurnstileCheckEnabled, common.TurnstileSiteKey, common.TurnstileSecretKey = true, "legacy-site", "legacy-private"
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("id", user.Id); c.Set("role", common.RoleRootUser) })
	router.PUT("/settings", UpdateBotProtection)
	router.GET("/settings", GetOptions)
	router.GET("/status", GetStatus)
	assert.Equal(t, "turnstile", common.CurrentBotProtection().Provider)
	for _, step := range []struct {
		body     string
		success  bool
		provider string
	}{
		{`{"provider":"geetest","id":"app"}`, false, "turnstile"},
		{`{"provider":"geetest","id":"app","secret":"private-test-key"}`, true, "geetest"},
		{`{"provider":"geetest","id":"changed"}`, false, "geetest"},
		{`{"provider":"other"}`, false, "geetest"},
		{`{"provider":"none"}`, true, "none"},
		{`{"provider":"turnstile","id":"legacy-site"}`, true, "turnstile"},
		{`{"provider":"geetest","id":"app"}`, true, "geetest"},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/settings", strings.NewReader(step.body)))
		var result struct {
			Success bool `json:"success"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &result))
		require.Equal(t, step.success, result.Success)
		require.Equal(t, step.provider, common.CurrentBotProtection().Provider)
	}
	delete(common.OptionMap, common.BotProtectionOption)
	require.NoError(t, model.LoadOptionsFromDatabase())
	config := common.CurrentBotProtection()
	assert.Equal(t, "geetest", config.Provider)
	assert.Equal(t, "private-test-key", config.CaptchaKey)
	assert.Equal(t, "legacy-private", config.SecretKey)
	for _, path := range []string{"/settings", "/status"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Contains(t, w.Body.String(), `"geetest"`)
		assert.NotContains(t, w.Body.String(), "private-test-key")
		assert.NotContains(t, w.Body.String(), "legacy-private")
	}
}

func TestBotProtectionVerification(t *testing.T) {
	old, transport := common.OptionMap, http.DefaultTransport
	t.Cleanup(func() { common.OptionMap, http.DefaultTransport = old, transport })
	common.OptionMap = map[string]string{common.BotProtectionOption: `{"provider":"geetest","captcha_id":"app","captcha_key":"fixture"}`}
	router := gin.New()
	router.POST("/protected", middleware.BotProtectionCheck(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	const proof = `{"lot_number":"lot","captcha_output":"output","pass_token":"proof","gen_time":"1700000000"}`
	for _, tc := range []struct {
		name, header, response string
		allowed                bool
	}{
		{"missing", "", "", false}, {"invalid", `{"gen_time":"-1"}`, "", false},
		{"accepted", proof, `{"result":"success","captcha_args":{"lot_number":"lot"}}`, true},
		{"consumed", proof, `{"result":"fail","reason":"replayed"}`, false},
		{"expired", proof, `{"result":"fail","reason":"expired"}`, false},
		{"mismatch", proof, `{"result":"success","captcha_args":{"lot_number":"different"}}`, false},
		{"unavailable", proof, `not-json`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			http.DefaultTransport = emailHTTPTransport(func(req *http.Request) (*http.Response, error) {
				called = true
				assert.Equal(t, "https://gcaptcha4.geetest.com/validate?captcha_id=app", req.URL.String())
				require.NoError(t, req.ParseForm())
				sign := hmac.New(sha256.New, []byte("fixture"))
				sign.Write([]byte("lot"))
				assert.Equal(t, hex.EncodeToString(sign.Sum(nil)), req.PostForm.Get("sign_token"))
				assert.Equal(t, "proof", req.PostForm.Get("pass_token"))
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.response))}, nil
			})
			req := httptest.NewRequest(http.MethodPost, "/protected", nil)
			req.Header.Set("X-Geetest-Proof", tc.header)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			assert.Equal(t, tc.response != "", called)
			assert.Equal(t, tc.allowed, w.Code == http.StatusNoContent)
			if !tc.allowed {
				assert.Contains(t, w.Body.String(), `"success":false`)
			}
		})
	}
}
