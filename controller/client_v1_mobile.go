package controller

import (
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type clientV1DeleteAccountRequest struct {
	Password string `json:"password"`
	Confirm  string `json:"confirm"`
}

type clientV1CloudMemoryRequest struct {
	Enabled bool   `json:"enabled"`
	Content string `json:"content"`
}

type clientV1CreateReportRequest struct {
	Category       string `json:"category"`
	ConversationID string `json:"conversation_id"`
	MessageID      string `json:"message_id"`
	Reason         string `json:"reason"`
	Detail         string `json:"detail"`
	Platform       string `json:"platform"`
}

type clientV1PushTokenRequest struct {
	DeviceID string `json:"device_id"`
	Platform string `json:"platform"`
	Provider string `json:"provider"`
	Token    string `json:"token"`
}

// ClientV1DeleteMe handles POST /api/v1/users/me/delete for self-service account deletion
// required by App Store Guideline 5.1.1(v), Google Play, and mainland China regulations.
func ClientV1DeleteMe(c *gin.Context) {
	var req clientV1DeleteAccountRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	userID := c.GetInt(clientV1CtxUserID)
	user, err := model.GetUserById(userID, true)
	if err != nil {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "user not found")
		return
	}
	if user.Role >= common.RoleRootUser {
		clientV1Fail(c, http.StatusForbidden, clientV1ErrForbidden, "cannot delete super administrator account")
		return
	}
	confirm := strings.TrimSpace(req.Confirm)
	if confirm != "DELETE" && confirm != user.Username {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "confirmation text must be DELETE or match your username")
		return
	}
	if strings.TrimSpace(user.Password) != "" {
		if req.Password == "" || !common.ValidatePasswordAndHash(req.Password, user.Password) {
			clientV1Fail(c, http.StatusForbidden, clientV1ErrForbidden, "password is incorrect")
			return
		}
	}
	if err := model.PurgeClientV1UserMobileData(user.Id); err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to clear user data")
		return
	}
	_, deleteErr := model.DeleteUserById(user.Id)
	// Session revocation may return an error after the deletion committed.
	if err := model.PurgeDeletedClientCloudSchedulePushes(user.Id); err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to clear user data")
		return
	}
	if deleteErr != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to delete account")
		return
	}
	clientV1OK(c, gin.H{"deleted": true})
}

// ClientV1GetCloudMemory handles GET /api/v1/cloud-memory.
func ClientV1GetCloudMemory(c *gin.Context) {
	mem, err := model.GetClientCloudMemory(c.GetInt(clientV1CtxUserID))
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to load cloud memory")
		return
	}
	clientV1OK(c, gin.H{
		"enabled":    mem.Enabled,
		"content":    mem.Content,
		"updated_at": mem.UpdatedAt,
	})
}

// ClientV1PutCloudMemory handles PUT /api/v1/cloud-memory.
func ClientV1PutCloudMemory(c *gin.Context) {
	var req clientV1CloudMemoryRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	mem, err := model.UpsertClientCloudMemory(c.GetInt(clientV1CtxUserID), req.Enabled, req.Content)
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to save cloud memory")
		return
	}
	clientV1OK(c, gin.H{
		"enabled":    mem.Enabled,
		"content":    mem.Content,
		"updated_at": mem.UpdatedAt,
	})
}

// ClientV1CreateReport handles POST /api/v1/reports for AI content reports and user feedback.
func ClientV1CreateReport(c *gin.Context) {
	var req clientV1CreateReportRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	category := strings.ToLower(strings.TrimSpace(req.Category))
	switch category {
	case "ai_content", "feedback", "bug":
	default:
		category = "feedback"
	}
	reason := strings.TrimSpace(req.Reason)
	detail := strings.TrimSpace(req.Detail)
	if reason == "" && detail == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "reason or detail is required")
		return
	}
	if reason == "" {
		reason = category
	}
	report := &model.ClientContentReport{
		UserId:         c.GetInt(clientV1CtxUserID),
		Category:       category,
		ConversationId: strings.TrimSpace(req.ConversationID),
		MessageId:      strings.TrimSpace(req.MessageID),
		Reason:         reason,
		Detail:         detail,
		Platform:       strings.ToLower(strings.TrimSpace(req.Platform)),
	}
	if err := model.CreateClientContentReport(report); err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to submit report")
		return
	}
	clientV1OK(c, gin.H{
		"id":         report.Id,
		"created_at": report.CreatedAt,
	})
}

// ClientV1RegisterPushToken handles POST /api/v1/push-tokens.
func ClientV1RegisterPushToken(c *gin.Context) {
	var req clientV1PushTokenRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	deviceID := strings.TrimSpace(req.DeviceID)
	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	token := strings.TrimSpace(req.Token)
	if deviceID == "" || token == "" || len(deviceID) > 128 || len(token) > 512 {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "device_id and token are required")
		return
	}
	switch platform {
	case "ios", "android":
	default:
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "platform must be ios or android")
		return
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	switch provider {
	case "apns", "fcm", "hms", "other":
	default:
		if platform == "ios" {
			provider = "apns"
		} else {
			provider = "fcm"
		}
	}
	rec, err := model.UpsertClientPushToken(c.GetInt(clientV1CtxUserID), deviceID, platform, provider, token)
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to register push token")
		return
	}
	clientV1OK(c, gin.H{
		"id":               rec.Id,
		"device_id":        rec.DeviceId,
		"platform":         rec.Platform,
		"provider":         rec.Provider,
		"delivery_enabled": service.ClientV1Push().Supports(rec.Platform, rec.Provider),
		"updated_at":       rec.UpdatedAt,
	})
}

// ClientV1DeletePushToken handles DELETE /api/v1/push-tokens.
func ClientV1DeletePushToken(c *gin.Context) {
	deviceID := strings.TrimSpace(c.Query("device_id"))
	platform := strings.TrimSpace(c.Query("platform"))
	if err := model.DeleteClientPushToken(c.GetInt(clientV1CtxUserID), deviceID, platform); err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to remove push token")
		return
	}
	clientV1OK(c, gin.H{"deleted": true})
}

// ClientV1PushStatus lets a desktop confirm its own pairing without learning a provider token.
func ClientV1PushStatus(c *gin.Context) {
	route, platform := c.Param("route"), c.Param("platform")
	if !service.ClientV1PushRouteValid(route, platform) {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid route")
		return
	}
	target, err := model.FindClientPushTarget(c.GetInt(clientV1CtxUserID), route, platform)
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to check destination")
		return
	}
	clientV1OK(c, gin.H{"registered": target != nil, "delivery_enabled": target != nil && service.ClientV1Push().Supports(platform, target.Provider)})
}

// ClientV1SendRemoteAlert accepts only opaque references, scoped to the signed-in account.
func ClientV1SendRemoteAlert(c *gin.Context) {
	var alert service.ClientV1RemoteAlert
	if err := common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 2048), &alert); err != nil || !alert.Valid() {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid alert")
		return
	}
	err := service.ClientV1Push().Deliver(c.Request.Context(), c.GetInt(clientV1CtxUserID), alert)
	switch {
	case err == nil:
		clientV1OK(c, gin.H{"accepted": true})
	case errors.Is(err, service.ErrClientV1PushExpired):
		clientV1Fail(c, http.StatusNotFound, 40400, "destination unavailable")
	case errors.Is(err, service.ErrClientV1PushUnavailable):
		clientV1Fail(c, http.StatusServiceUnavailable, 50300, "push unavailable")
	default:
		clientV1Fail(c, http.StatusBadGateway, 50200, "push rejected")
	}
}
