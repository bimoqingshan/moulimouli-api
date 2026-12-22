package controller

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
)

type clientV1LoginRequest struct {
	Username      string `json:"username"`
	Password      string `json:"password"`
	Nickname      string `json:"nickname"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	Code          string `json:"code"`
	DeviceID      string `json:"device_id"`
	DeviceName    string `json:"device_name"`
	Platform      string `json:"platform"`
	Client        string `json:"client"`
	ClientVersion string `json:"client_version"`
}

type clientV1RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type clientV1ChangePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

func clientV1UserAgent(base string, req clientV1LoginRequest) string {
	client := strings.TrimSpace(req.Client)
	if client == "" {
		return base
	}
	parts := []string{client}
	if v := strings.TrimSpace(req.ClientVersion); v != "" {
		parts = append(parts, v)
	}
	if p := strings.TrimSpace(req.Platform); p != "" {
		parts = append(parts, p)
	}
	if d := strings.TrimSpace(req.DeviceName); d != "" {
		parts = append(parts, d)
	}
	return strings.Join(parts, " / ")
}

func ClientV1Info(c *gin.Context) {
	mode := strings.TrimSpace(os.Getenv("CLIENT_V1_DEPLOY_MODE"))
	if mode != "enterprise" {
		mode = "personal"
	}
	clientV1OK(c, gin.H{"deploy_mode": mode})
}

func ClientV1AuthStatus(c *gin.Context) {
	var userCount int64
	_ = model.DB.Model(&model.User{}).Count(&userCount).Error
	needsSetup := userCount == 0
	selfReg := needsSetup || (common.RegisterEnabled && common.PasswordRegisterEnabled)
	clientV1OK(c, gin.H{
		"needs_setup":               needsSetup,
		"self_registration":         selfReg,
		"registration_model_access": selfReg,
		"registration_org_name":     common.SystemName,
		"registration_available":    selfReg,
		"sms_dev_mode":              false,
		"email_provider":            "none",
		"email_dev_mode":            false,
	})
}

func ClientV1Login(c *gin.Context) {
	var req clientV1LoginRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" || req.Password == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "username and password are required")
		return
	}
	user := model.User{
		Username: username,
		Password: req.Password,
	}
	if err := user.ValidateAndFill(); err != nil {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "invalid username or password")
		return
	}
	if user.Status != common.UserStatusEnabled {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "account is disabled")
		return
	}
	bundle, err := service.CreateLoginSession(user.Id, "client-v1-password", c.ClientIP(), clientV1UserAgent(c.Request.UserAgent(), req))
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
		return
	}
	clientV1OK(c, gin.H{
		"access_token":         bundle.AccessToken,
		"refresh_token":        bundle.RefreshToken,
		"must_change_password": false,
	})
}

func ClientV1Register(c *gin.Context) {
	var req clientV1LoginRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	var userCount int64
	_ = model.DB.Model(&model.User{}).Count(&userCount).Error
	isFirstUser := userCount == 0
	if !isFirstUser && (!common.RegisterEnabled || !common.PasswordRegisterEnabled) {
		clientV1Fail(c, http.StatusConflict, clientV1ErrConflict, "self registration is disabled")
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" || len(req.Password) < 8 {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "username is required and password must be at least 8 characters")
		return
	}
	displayName := strings.TrimSpace(req.Nickname)
	if displayName == "" {
		displayName = username
	}
	role := common.RoleCommonUser
	if isFirstUser {
		role = common.RoleRootUser
	}
	user := model.User{
		Username:    username,
		Password:    req.Password,
		DisplayName: displayName,
		Email:       strings.TrimSpace(req.Email),
		Role:        role,
		Status:      common.UserStatusEnabled,
	}
	if err := user.Insert(0); err != nil {
		clientV1Fail(c, http.StatusConflict, clientV1ErrConflict, err.Error())
		return
	}
	bundle, err := service.CreateLoginSession(user.Id, "client-v1-password", c.ClientIP(), clientV1UserAgent(c.Request.UserAgent(), req))
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
		return
	}
	clientV1OK(c, gin.H{
		"access_token":         bundle.AccessToken,
		"refresh_token":        bundle.RefreshToken,
		"must_change_password": false,
	})
}

func ClientV1Refresh(c *gin.Context) {
	var req clientV1RefreshRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	raw := strings.TrimSpace(req.RefreshToken)
	if raw == "" {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrRefreshInvalid, "refresh token is required")
		return
	}
	bundle, _, err := service.RefreshLoginSession(raw, "", c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, service.ErrRefreshTokenInvalid):
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrRefreshInvalid, "refresh token is invalid")
		case errors.Is(err, service.ErrLoginSessionRevoked), errors.Is(err, service.ErrRefreshRace):
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrRefreshRevoked, "refresh token is revoked")
		default:
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrRefreshInvalid, "refresh token rejected")
		}
		return
	}
	clientV1OK(c, gin.H{
		"access_token":  bundle.AccessToken,
		"refresh_token": bundle.RefreshToken,
	})
}

func ClientV1Logout(c *gin.Context) {
	identity, user, ok := clientV1AuthenticateJWT(clientV1BearerToken(c))
	if ok {
		_, _ = model.RevokeUserSession(user.Id, identity.SessionID, "client_v1_logout")
	}
	clientV1OK(c, gin.H{})
}

func ClientV1ChangePassword(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	var req clientV1ChangePasswordRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	if len(req.NewPassword) < 8 {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "new password must be at least 8 characters")
		return
	}
	user, err := model.GetUserById(userID, true)
	if err != nil {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "user not found")
		return
	}
	if !common.ValidatePasswordAndHash(req.OldPassword, user.Password) {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "old password is incorrect")
		return
	}
	user.Password = req.NewPassword
	if err := user.Update(true); err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
		return
	}
	_, _ = model.BumpUserAuthVersion(userID)
	clientV1OK(c, gin.H{})
}

type clientV1WebHandoffRequest struct {
	Next string `json:"next"`
}

func ClientV1WebHandoff(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	var req clientV1WebHandoffRequest
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		_ = common.DecodeJson(c.Request.Body, &req)
	}
	next := service.SanitizeClientV1HandoffNext(req.Next)
	token, err := service.DefaultClientV1CodeStore.IssueWebHandoffToken(userID, next)
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to create handoff token")
		return
	}
	origin := resolveClientV1Origin(c)
	clientV1OK(c, gin.H{
		"url":        buildClientV1WebHandoffURL(origin, token, next),
		"expires_in": int(service.ClientV1HandoffTokenTTL.Seconds()),
	})
}

func ClientV1OAuthProviders(c *gin.Context) {
	clientV1OK(c, []string{})
}

func resolveClientV1Origin(c *gin.Context) string {
	if configured := strings.TrimRight(strings.TrimSpace(os.Getenv("CLIENT_V1_PUBLIC_BASE_URL")), "/"); configured != "" {
		return configured
	}
	if serverAddr := strings.TrimRight(strings.TrimSpace(system_setting.ServerAddress), "/"); serverAddr != "" {
		return serverAddr
	}
	scheme := "http"
	if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host
}
