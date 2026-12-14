package controller

import (
	"net/http"
	"strings"
	"sync"
	"unicode"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

var botProtectionSaveMu sync.Mutex

func UpdateBotProtection(c *gin.Context) {
	var input struct {
		Provider string `json:"provider"`
		ID       string `json:"id"`
		Secret   string `json:"secret"`
	}
	if err := common.DecodeJsonBody(http.MaxBytesReader(c.Writer, c.Request.Body, 4096), &input); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	input.ID = strings.TrimSpace(input.ID)
	input.Secret = strings.TrimSpace(input.Secret)
	if len(input.ID) > 256 || len(input.Secret) > 512 || strings.IndexFunc(input.ID, unicode.IsControl) >= 0 || strings.IndexFunc(input.Secret, unicode.IsControl) >= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	botProtectionSaveMu.Lock()
	defer botProtectionSaveMu.Unlock()
	config := common.CurrentBotProtection()
	var id, secret *string
	switch input.Provider {
	case "none":
	case "geetest":
		id, secret = &config.CaptchaID, &config.CaptchaKey
	case "turnstile":
		id, secret = &config.SiteKey, &config.SecretKey
	default:
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if id != nil {
		if input.ID == "" || (input.Secret == "" && (*secret == "" || input.ID != *id)) {
			common.ApiErrorT(c, "Enter the matching secret when setting or changing the ID or site key.")
			return
		}
		*id = input.ID
		if input.Secret != "" {
			*secret = input.Secret
		}
	}
	config.Provider = input.Provider
	encoded, err := common.Marshal(config)
	if err != nil || model.UpdateOptionsBulk(map[string]string{common.BotProtectionOption: string(encoded)}) != nil {
		common.ApiErrorT(c, "Failed to update setting")
		return
	}
	recordManageAudit(c, "option.update", map[string]any{"key": "BotProtectionProvider", "provider": input.Provider})
	common.ApiSuccess(c, nil)
}
