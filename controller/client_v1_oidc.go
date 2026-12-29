package controller

import (
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
)

func resolveClientV1OIDCIssuer(c *gin.Context) string {
	cfg := service.GetClientV1OIDCConfig()
	if cfg.Issuer != "" {
		return cfg.Issuer
	}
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

func setOIDCNoStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
}

// ClientV1OIDCDiscovery serves /.well-known/openid-configuration.
func ClientV1OIDCDiscovery(c *gin.Context) {
	issuer := resolveClientV1OIDCIssuer(c)
	c.JSON(http.StatusOK, gin.H{
		"issuer":                                issuer,
		"authorization_endpoint":                issuer + "/api/v1/oidc/authorize",
		"token_endpoint":                        issuer + "/api/v1/oidc/token",
		"userinfo_endpoint":                     issuer + "/api/v1/oidc/userinfo",
		"jwks_uri":                              issuer + "/.well-known/jwks.json",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"scopes_supported":                      []string{"openid", "profile", "email"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"},
		"code_challenge_methods_supported":      []string{"S256"},
		"claims_supported": []string{
			"sub", "iss", "aud", "azp", "exp", "iat", "nonce",
			"preferred_username", "name", "email", "email_verified",
		},
	})
}

// ClientV1OIDCJWKS serves /.well-known/jwks.json.
func ClientV1OIDCJWKS(c *gin.Context) {
	jwks, err := service.BuildClientV1OIDCJWKS()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "server_error"})
		return
	}
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(http.StatusOK, jwks)
}

func validateOIDCAuthorizeParams(clientID, redirectURI, responseType, scope, challenge, challengeMethod string) (*service.ClientV1OIDCClient, []string, string) {
	cl, err := service.FindClientV1OIDCClient(clientID)
	if err != nil {
		return nil, nil, "unknown or disabled client_id"
	}
	if err := service.ValidateClientV1OIDCRedirect(cl, redirectURI); err != nil {
		return nil, nil, "redirect_uri is not allowed"
	}
	if responseType != "code" {
		return nil, nil, "response_type must be code"
	}
	if !strings.EqualFold(strings.TrimSpace(challengeMethod), "S256") {
		return nil, nil, "code_challenge_method must be S256"
	}
	ch := strings.TrimSpace(challenge)
	if len(ch) < 43 || len(ch) > 128 {
		return nil, nil, "invalid code_challenge"
	}
	granted, err := service.FilterClientV1OIDCScopes(cl, scope)
	if err != nil {
		return nil, nil, err.Error()
	}
	return cl, granted, ""
}

// ClientV1OIDCAuthorize validates OIDC authorization requests and redirects
// the browser to the web portal consent page (/auth/oidc).
func ClientV1OIDCAuthorize(c *gin.Context) {
	setOIDCNoStore(c)
	clientID := strings.TrimSpace(c.Query("client_id"))
	redirectURI := strings.TrimSpace(c.Query("redirect_uri"))
	responseType := strings.TrimSpace(c.Query("response_type"))
	scope := strings.TrimSpace(c.Query("scope"))
	state := strings.TrimSpace(c.Query("state"))
	nonce := strings.TrimSpace(c.Query("nonce"))
	challenge := strings.TrimSpace(c.Query("code_challenge"))
	challengeMethod := strings.TrimSpace(c.Query("code_challenge_method"))

	if _, _, errMsg := validateOIDCAuthorizeParams(clientID, redirectURI, responseType, scope, challenge, challengeMethod); errMsg != "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":             "invalid_request",
			"error_description": errMsg,
		})
		return
	}

	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", responseType)
	q.Set("scope", scope)
	if state != "" {
		q.Set("state", state)
	}
	if nonce != "" {
		q.Set("nonce", nonce)
	}
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	c.Redirect(http.StatusFound, "/auth/oidc?"+q.Encode())
}

// ClientV1OIDCAuthorizeInfo returns verified client metadata for the consent UI.
func ClientV1OIDCAuthorizeInfo(c *gin.Context) {
	setOIDCNoStore(c)
	cl, granted, errMsg := validateOIDCAuthorizeParams(
		strings.TrimSpace(c.Query("client_id")),
		strings.TrimSpace(c.Query("redirect_uri")),
		strings.TrimSpace(c.Query("response_type")),
		strings.TrimSpace(c.Query("scope")),
		strings.TrimSpace(c.Query("code_challenge")),
		strings.TrimSpace(c.Query("code_challenge_method")),
	)
	if errMsg != "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, errMsg)
		return
	}
	clientV1OK(c, gin.H{
		"client_id":    cl.ClientID,
		"client_name":  cl.Name,
		"redirect_uri": strings.TrimSpace(c.Query("redirect_uri")),
		"scopes":       granted,
	})
}

type clientV1OIDCApproveRequest struct {
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	ResponseType        string `json:"response_type"`
	Scope               string `json:"scope"`
	State               string `json:"state"`
	Nonce               string `json:"nonce"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
}

// ClientV1OIDCAuthorizeApprove issues a single-use OIDC authorization code for
// an authenticated portal user.
func ClientV1OIDCAuthorizeApprove(c *gin.Context) {
	setOIDCNoStore(c)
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

	var req clientV1OIDCApproveRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	cl, granted, errMsg := validateOIDCAuthorizeParams(
		strings.TrimSpace(req.ClientID),
		strings.TrimSpace(req.RedirectURI),
		strings.TrimSpace(req.ResponseType),
		strings.TrimSpace(req.Scope),
		strings.TrimSpace(req.CodeChallenge),
		strings.TrimSpace(req.CodeChallengeMethod),
	)
	if errMsg != "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, errMsg)
		return
	}

	code, err := service.DefaultClientV1OIDCStore.IssueCode(service.ClientV1OIDCCode{
		UserID:        user.Id,
		ClientID:      cl.ClientID,
		RedirectURI:   strings.TrimSpace(req.RedirectURI),
		CodeChallenge: strings.TrimSpace(req.CodeChallenge),
		Nonce:         strings.TrimSpace(req.Nonce),
		Scope:         strings.Join(granted, " "),
	})
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to issue authorization code")
		return
	}

	u, err := url.Parse(strings.TrimSpace(req.RedirectURI))
	if err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid redirect_uri")
		return
	}
	q := u.Query()
	q.Set("code", code)
	if strings.TrimSpace(req.State) != "" {
		q.Set("state", strings.TrimSpace(req.State))
	}
	u.RawQuery = q.Encode()

	clientV1OK(c, gin.H{
		"redirect_url": u.String(),
		"expires_in":   int(service.ClientV1OIDCCodeTTL.Seconds()),
	})
}

// ClientV1OIDCToken exchanges an authorization code + PKCE verifier for an
// RS256 ID token and short-lived UserInfo access token.
func ClientV1OIDCToken(c *gin.Context) {
	setOIDCNoStore(c)

	var grantType, code, redirectURI, codeVerifier, clientID, clientSecret string
	if strings.HasPrefix(strings.ToLower(c.ContentType()), "application/json") {
		var body struct {
			GrantType    string `json:"grant_type"`
			Code         string `json:"code"`
			RedirectURI  string `json:"redirect_uri"`
			CodeVerifier string `json:"code_verifier"`
			ClientID     string `json:"client_id"`
			ClientSecret string `json:"client_secret"`
		}
		if err := common.DecodeJson(c.Request.Body, &body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
			return
		}
		grantType = body.GrantType
		code = body.Code
		redirectURI = body.RedirectURI
		codeVerifier = body.CodeVerifier
		clientID = body.ClientID
		clientSecret = body.ClientSecret
	} else {
		grantType = c.PostForm("grant_type")
		code = c.PostForm("code")
		redirectURI = c.PostForm("redirect_uri")
		codeVerifier = c.PostForm("code_verifier")
		clientID = c.PostForm("client_id")
		clientSecret = c.PostForm("client_secret")
	}

	if basicID, basicSecret, ok := c.Request.BasicAuth(); ok {
		if unescapedID, err := url.QueryUnescape(basicID); err == nil {
			basicID = unescapedID
		}
		if unescapedSecret, err := url.QueryUnescape(basicSecret); err == nil {
			basicSecret = unescapedSecret
		}
		clientID = basicID
		clientSecret = basicSecret
	}

	if strings.TrimSpace(grantType) != "authorization_code" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported_grant_type"})
		return
	}

	cl, err := service.AuthenticateClientV1OIDCClient(clientID, clientSecret)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_client"})
		return
	}

	entry, err := service.DefaultClientV1OIDCStore.ConsumeCode(code, cl.ClientID, strings.TrimSpace(redirectURI), strings.TrimSpace(codeVerifier))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_grant", "error_description": "invalid or expired authorization code"})
		return
	}

	user, err := model.GetUserById(entry.UserID, false)
	if err != nil || user.Status != common.UserStatusEnabled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_grant", "error_description": "account disabled"})
		return
	}

	now := time.Now().UTC()
	issuer := resolveClientV1OIDCIssuer(c)
	scopes := strings.Fields(entry.Scope)
	claims := map[string]any{
		"iss": issuer,
		"sub": strconv.Itoa(user.Id),
		"aud": cl.ClientID,
		"azp": cl.ClientID,
		"iat": now.Unix(),
		"exp": now.Add(service.ClientV1OIDCIDTokenTTL).Unix(),
	}
	if entry.Nonce != "" {
		claims["nonce"] = entry.Nonce
	}
	if slices.Contains(scopes, "profile") {
		displayName := strings.TrimSpace(user.DisplayName)
		if displayName == "" {
			displayName = user.Username
		}
		claims["preferred_username"] = user.Username
		claims["name"] = displayName
	}
	if slices.Contains(scopes, "email") && user.Email != "" {
		claims["email"] = user.Email
		claims["email_verified"] = model.EnsureEmailAvailable(user.Email, user.Id) == nil
	}

	idToken, err := service.SignClientV1IDToken(claims)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "server_error"})
		return
	}
	accessToken, expiresIn, err := service.DefaultClientV1OIDCStore.IssueAccessToken(user.Id, cl.ClientID, entry.Scope)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "server_error"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token": accessToken,
		"token_type":   "Bearer",
		"expires_in":   expiresIn,
		"id_token":     idToken,
		"scope":        entry.Scope,
	})
}

// ClientV1OIDCUserInfo returns standard OIDC claims for a valid OIDC access token.
func ClientV1OIDCUserInfo(c *gin.Context) {
	setOIDCNoStore(c)
	authz := strings.TrimSpace(c.GetHeader("Authorization"))
	rawToken, ok := strings.CutPrefix(authz, "Bearer ")
	if !ok || strings.TrimSpace(rawToken) == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_token"})
		return
	}
	entry, err := service.DefaultClientV1OIDCStore.ResolveAccessToken(rawToken)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_token"})
		return
	}
	user, err := model.GetUserById(entry.UserID, false)
	if err != nil || user.Status != common.UserStatusEnabled {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_token"})
		return
	}
	scopes := strings.Fields(entry.Scope)
	resp := gin.H{
		"sub": strconv.Itoa(user.Id),
	}
	if slices.Contains(scopes, "profile") {
		displayName := strings.TrimSpace(user.DisplayName)
		if displayName == "" {
			displayName = user.Username
		}
		resp["preferred_username"] = user.Username
		resp["name"] = displayName
	}
	if slices.Contains(scopes, "email") && user.Email != "" {
		resp["email"] = user.Email
		resp["email_verified"] = model.EnsureEmailAvailable(user.Email, user.Id) == nil
	}
	c.JSON(http.StatusOK, resp)
}

func ClientV1AdminGetOIDCConfig(c *gin.Context) {
	cfg := service.GetClientV1OIDCConfig()
	clientV1OK(c, service.RedactClientV1OIDCConfig(cfg))
}

func ClientV1AdminSaveOIDCConfig(c *gin.Context) {
	var input service.ClientV1OIDCConfigInput
	if err := common.DecodeJson(c.Request.Body, &input); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	saved, err := service.SaveClientV1OIDCConfig(input)
	if err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, err.Error())
		return
	}
	clientV1OK(c, saved)
}
