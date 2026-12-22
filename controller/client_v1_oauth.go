package controller

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type clientV1DeepLinkAuthorizeRequest struct {
	ClientRedirect      string `json:"client_redirect"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	Client              string `json:"client"`
	ClientVersion       string `json:"client_version"`
	DeviceID            string `json:"device_id"`
	DeviceName          string `json:"device_name"`
	Platform            string `json:"platform"`
}

type clientV1OAuthTokenRequest struct {
	Code         string `json:"code"`
	CodeVerifier string `json:"code_verifier"`
}

type clientV1WebHandoffConsumeRequest struct {
	Token string `json:"token"`
}

// ClientV1DeepLinkAuthorize issues a single-use S256 PKCE authorization code
// for an already-authenticated web portal user (password, OAuth, Passkey, 2FA).
func ClientV1DeepLinkAuthorize(c *gin.Context) {
	userID := c.GetInt("id")
	if userID <= 0 {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
		return
	}
	user, err := model.GetUserById(userID, false)
	if err != nil || user.Status != common.UserStatusEnabled {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "account is disabled or not found")
		return
	}

	var req clientV1DeepLinkAuthorizeRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	if !strings.EqualFold(strings.TrimSpace(req.CodeChallengeMethod), "S256") {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "code_challenge_method must be S256")
		return
	}
	challenge := strings.TrimSpace(req.CodeChallenge)
	if len(challenge) < 43 || len(challenge) > 128 {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid code_challenge")
		return
	}
	if _, err := service.ValidateClientV1RedirectURI(req.ClientRedirect); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid client_redirect URI")
		return
	}

	code, err := service.DefaultClientV1CodeStore.IssuePKCECode(service.ClientV1PKCECode{
		UserID:         user.Id,
		CodeChallenge:  challenge,
		ClientRedirect: req.ClientRedirect,
		Client:         strings.TrimSpace(req.Client),
		ClientVersion:  strings.TrimSpace(req.ClientVersion),
		DeviceID:       strings.TrimSpace(req.DeviceID),
		DeviceName:     strings.TrimSpace(req.DeviceName),
		Platform:       strings.TrimSpace(req.Platform),
	})
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to issue authorization code")
		return
	}
	redirectURL, err := service.BuildClientV1RedirectWithCode(req.ClientRedirect, code)
	if err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid client_redirect URI")
		return
	}
	clientV1OK(c, gin.H{
		"redirect_url": redirectURL,
		"expires_in":   int(service.ClientV1PKCECodeTTL.Seconds()),
	})
}

// ClientV1OAuthTokenExchange exchanges a single-use PKCE authorization code and
// matching code_verifier for Desktop access/refresh tokens.
func ClientV1OAuthTokenExchange(c *gin.Context) {
	var req clientV1OAuthTokenRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	entry, err := service.DefaultClientV1CodeStore.ConsumePKCECode(req.Code, req.CodeVerifier)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrClientV1CodeExpired):
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "authorization code expired")
		case errors.Is(err, service.ErrClientV1PKCEVerifierMismatch):
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "invalid code_verifier")
		default:
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "invalid authorization code")
		}
		return
	}

	user, err := model.GetUserById(entry.UserID, false)
	if err != nil || user.Status != common.UserStatusEnabled {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "account is disabled or not found")
		return
	}
	ua := clientV1UserAgent(c.Request.UserAgent(), clientV1LoginRequest{
		Client:        entry.Client,
		ClientVersion: entry.ClientVersion,
		DeviceID:      entry.DeviceID,
		DeviceName:    entry.DeviceName,
		Platform:      entry.Platform,
	})
	bundle, err := service.CreateLoginSession(user.Id, "client-v1-oauth", c.ClientIP(), ua)
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to create login session")
		return
	}
	clientV1OK(c, gin.H{
		"access_token":         bundle.AccessToken,
		"refresh_token":        bundle.RefreshToken,
		"must_change_password": false,
	})
}

// ClientV1WebHandoffConsume exchanges a single-use desktop handoff token for a
// web portal session (refresh cookie + AuthBundle response).
func ClientV1WebHandoffConsume(c *gin.Context) {
	var req clientV1WebHandoffConsumeRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	entry, err := service.DefaultClientV1CodeStore.ConsumeWebHandoffToken(req.Token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": "Invalid or expired handoff token",
		})
		return
	}
	currentUser, err := model.GetSelfUserById(entry.UserID)
	if err != nil || currentUser.Status != common.UserStatusEnabled {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": "User has been banned",
		})
		return
	}
	bundle, err := service.CreateLoginSession(currentUser.Id, "client-v1-handoff", c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		writeAuthSessionError(c, err)
		return
	}
	c.Set("login_method", bundle.Session.LoginMethod)
	model.UpdateUserLastLoginAt(currentUser.Id)
	service.WriteRefreshCookie(c, bundle.RefreshToken)
	setAuthNoStore(c)
	recordLoginAudit(currentUser, c)
	c.JSON(http.StatusOK, gin.H{
		"message": "",
		"success": true,
		"data": gin.H{
			"access_token":      bundle.AccessToken,
			"token_type":        bundle.TokenType,
			"access_expires_at": bundle.AccessExpiresAt,
			"session":           bundle.Session,
			"user":              buildSelfUserData(currentUser),
			"next":              service.SanitizeClientV1HandoffNext(entry.NextPath),
		},
	})
}

func buildClientV1WebHandoffURL(origin, token, next string) string {
	q := url.Values{}
	q.Set("token", token)
	q.Set("next", next)
	return origin + "/auth/handoff?" + q.Encode()
}
