package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

var captchaClient = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func verifyCaptcha(ctx context.Context, endpoint string, form url.Values, result any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := captchaClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK && common.DecodeJsonBody(io.LimitReader(res.Body, 64<<10), result) == nil
}

func verifyGeetest(ctx context.Context, config common.BotProtectionConfig, raw string) bool {
	var proof struct {
		LotNumber     string `json:"lot_number"`
		CaptchaOutput string `json:"captcha_output"`
		PassToken     string `json:"pass_token"`
		GenTime       string `json:"gen_time"`
	}
	if config.CaptchaID == "" || config.CaptchaKey == "" || len(raw) > 12<<10 || common.UnmarshalJsonStr(raw, &proof) != nil {
		return false
	}
	for _, field := range []struct {
		value string
		limit int
	}{{proof.LotNumber, 128}, {proof.CaptchaOutput, 8192}, {proof.PassToken, 2048}, {proof.GenTime, 20}} {
		if strings.TrimSpace(field.value) == "" || len(field.value) > field.limit || strings.IndexFunc(field.value, unicode.IsControl) >= 0 {
			return false
		}
	}
	if generated, err := strconv.ParseInt(proof.GenTime, 10, 64); err != nil || generated <= 0 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(config.CaptchaKey))
	mac.Write([]byte(proof.LotNumber))
	form := url.Values{"lot_number": {proof.LotNumber}, "captcha_output": {proof.CaptchaOutput}, "pass_token": {proof.PassToken}, "gen_time": {proof.GenTime}, "sign_token": {hex.EncodeToString(mac.Sum(nil))}}
	var result struct {
		Status      string `json:"status"`
		Result      string `json:"result"`
		CaptchaArgs struct {
			LotNumber string `json:"lot_number"`
		} `json:"captcha_args"`
	}
	// GeeTest validates expiry and consumes the proof for each protected action.
	endpoint := "https://gcaptcha4.geetest.com/validate?captcha_id=" + url.QueryEscape(config.CaptchaID)
	return verifyCaptcha(ctx, endpoint, form, &result) && (result.Status == "" || result.Status == "success") && result.Result == "success" && (result.CaptchaArgs.LotNumber == "" || result.CaptchaArgs.LotNumber == proof.LotNumber)
}

func BotProtectionCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		config := common.CurrentBotProtection()
		valid := false
		switch config.Provider {
		case "none":
			valid = true
		case "geetest":
			valid = verifyGeetest(c.Request.Context(), config, c.GetHeader("X-Geetest-Proof"))
		case "turnstile":
			token := c.GetHeader("X-Turnstile-Token")
			if token == "" {
				token = c.Query("turnstile")
			}
			if token == "" {
				common.ApiErrorT(c, "Turnstile token is empty")
				c.Abort()
				return
			}
			var result struct {
				Success bool `json:"success"`
			}
			valid = config.SecretKey != "" && verifyCaptcha(c.Request.Context(), "https://challenges.cloudflare.com/turnstile/v0/siteverify", url.Values{"secret": {config.SecretKey}, "response": {token}, "remoteip": {c.ClientIP()}}, &result) && result.Success
		}
		if !valid {
			common.ApiErrorT(c, "Verification failed. Please try again.")
			c.Abort()
			return
		}
		c.Next()
	}
}
