package service

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const (
	ClientV1OptionOIDCConfig     = "ClientV1OIDCConfig"
	ClientV1OptionOIDCSigningKey = "ClientV1OIDCSigningKey"

	ClientV1OIDCCodeTTL        = 60 * time.Second
	ClientV1OIDCAccessTokenTTL = 15 * time.Minute
	ClientV1OIDCIDTokenTTL     = 15 * time.Minute
	clientV1OIDCStoreMaxItems  = 10000
)

var (
	ErrClientV1OIDCClientNotFound = errors.New("oidc client not found or disabled")
	ErrClientV1OIDCClientSecret   = errors.New("invalid oidc client credentials")
	ErrClientV1OIDCRedirectURI    = errors.New("redirect_uri is not allowed for this client")
	ErrClientV1OIDCInvalidGrant   = errors.New("invalid or expired authorization code")
	ErrClientV1OIDCInvalidToken   = errors.New("invalid or expired oidc access token")
)

type ClientV1OIDCClient struct {
	ClientID      string   `json:"clientId"`
	Name          string   `json:"name"`
	SecretHash    string   `json:"secretHash,omitempty"`
	RedirectURIs  []string `json:"redirectUris"`
	AllowedScopes []string `json:"allowedScopes"`
	Enabled       bool     `json:"enabled"`
}

// ClientV1OIDCClientView is the redacted representation returned to admins.
type ClientV1OIDCClientView struct {
	ClientID      string   `json:"clientId"`
	Name          string   `json:"name"`
	HasSecret     bool     `json:"hasSecret"`
	RedirectURIs  []string `json:"redirectUris"`
	AllowedScopes []string `json:"allowedScopes"`
	Enabled       bool     `json:"enabled"`
}

// ClientV1OIDCClientInput is accepted by admin PUT to create/update a client.
type ClientV1OIDCClientInput struct {
	ClientID      string   `json:"clientId"`
	Name          string   `json:"name"`
	ClientSecret  string   `json:"clientSecret,omitempty"`
	RedirectURIs  []string `json:"redirectUris"`
	AllowedScopes []string `json:"allowedScopes"`
	Enabled       bool     `json:"enabled"`
}

type ClientV1OIDCConfig struct {
	Issuer  string               `json:"issuer"`
	Clients []ClientV1OIDCClient `json:"clients"`
}

type ClientV1OIDCConfigView struct {
	Issuer  string                   `json:"issuer"`
	Clients []ClientV1OIDCClientView `json:"clients"`
}

type ClientV1OIDCConfigInput struct {
	Issuer  string                    `json:"issuer"`
	Clients []ClientV1OIDCClientInput `json:"clients"`
}

func HashClientV1Secret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func DefaultClientV1OIDCConfig() ClientV1OIDCConfig {
	return ClientV1OIDCConfig{
		Issuer: "",
		Clients: []ClientV1OIDCClient{
			{
				ClientID:      "moulimouli-aigc",
				Name:          "MouliMouli AIGC",
				RedirectURIs:  []string{},
				AllowedScopes: []string{"openid", "profile", "email"},
				Enabled:       false,
			},
		},
	}
}

func GetClientV1OIDCConfig() ClientV1OIDCConfig {
	raw, ok := readClientV1OptionJSON(ClientV1OptionOIDCConfig)
	if !ok {
		return DefaultClientV1OIDCConfig()
	}
	var cfg ClientV1OIDCConfig
	if err := common.UnmarshalJsonStr(raw, &cfg); err != nil {
		return DefaultClientV1OIDCConfig()
	}
	cfg.Issuer = strings.TrimRight(strings.TrimSpace(cfg.Issuer), "/")
	if cfg.Clients == nil {
		cfg.Clients = []ClientV1OIDCClient{}
	}
	return cfg
}

func RedactClientV1OIDCConfig(cfg ClientV1OIDCConfig) ClientV1OIDCConfigView {
	views := make([]ClientV1OIDCClientView, 0, len(cfg.Clients))
	for _, cl := range cfg.Clients {
		uris := cl.RedirectURIs
		if uris == nil {
			uris = []string{}
		}
		scopes := cl.AllowedScopes
		if len(scopes) == 0 {
			scopes = []string{"openid", "profile", "email"}
		}
		views = append(views, ClientV1OIDCClientView{
			ClientID:      cl.ClientID,
			Name:          cl.Name,
			HasSecret:     cl.SecretHash != "",
			RedirectURIs:  uris,
			AllowedScopes: scopes,
			Enabled:       cl.Enabled,
		})
	}
	return ClientV1OIDCConfigView{
		Issuer:  cfg.Issuer,
		Clients: views,
	}
}

func isValidOIDCRedirectURI(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "https" {
		return true
	}
	if scheme == "http" {
		host := strings.ToLower(u.Hostname())
		return host == "127.0.0.1" || host == "localhost" || host == "::1"
	}
	return false
}

func SaveClientV1OIDCConfig(input ClientV1OIDCConfigInput) (ClientV1OIDCConfigView, error) {
	issuer := strings.TrimRight(strings.TrimSpace(input.Issuer), "/")
	if issuer != "" && !IsSafeClientV1HTTPURL(issuer) {
		return ClientV1OIDCConfigView{}, errors.New("issuer must be a valid http or https URL")
	}

	existing := GetClientV1OIDCConfig()
	existingByID := make(map[string]ClientV1OIDCClient, len(existing.Clients))
	for _, cl := range existing.Clients {
		existingByID[cl.ClientID] = cl
	}

	seen := make(map[string]struct{}, len(input.Clients))
	clients := make([]ClientV1OIDCClient, 0, len(input.Clients))
	for _, item := range input.Clients {
		id := strings.TrimSpace(item.ClientID)
		name := strings.TrimSpace(item.Name)
		if id == "" || name == "" {
			return ClientV1OIDCConfigView{}, errors.New("each OIDC client requires clientId and name")
		}
		if _, dup := seen[id]; dup {
			return ClientV1OIDCConfigView{}, errors.New("duplicate OIDC clientId: " + id)
		}
		seen[id] = struct{}{}

		uris := make([]string, 0, len(item.RedirectURIs))
		for _, rawURI := range item.RedirectURIs {
			u := strings.TrimSpace(rawURI)
			if u == "" {
				continue
			}
			if !isValidOIDCRedirectURI(u) {
				return ClientV1OIDCConfigView{}, errors.New("invalid OIDC redirectUri (https or localhost http required): " + u)
			}
			if !slices.Contains(uris, u) {
				uris = append(uris, u)
			}
		}

		scopes := make([]string, 0, len(item.AllowedScopes))
		for _, s := range item.AllowedScopes {
			s = strings.TrimSpace(s)
			if s != "" && !slices.Contains(scopes, s) {
				scopes = append(scopes, s)
			}
		}
		if !slices.Contains(scopes, "openid") {
			scopes = append([]string{"openid"}, scopes...)
		}

		secretHash := existingByID[id].SecretHash
		if trimmedSecret := strings.TrimSpace(item.ClientSecret); trimmedSecret != "" {
			if len(trimmedSecret) < 16 {
				return ClientV1OIDCConfigView{}, errors.New("clientSecret must be at least 16 characters")
			}
			secretHash = HashClientV1Secret(trimmedSecret)
		}
		if item.Enabled && (secretHash == "" || len(uris) == 0) {
			return ClientV1OIDCConfigView{}, errors.New("enabled OIDC client requires clientSecret and at least one redirectUri")
		}

		clients = append(clients, ClientV1OIDCClient{
			ClientID:      id,
			Name:          name,
			SecretHash:    secretHash,
			RedirectURIs:  uris,
			AllowedScopes: scopes,
			Enabled:       item.Enabled,
		})
	}

	next := ClientV1OIDCConfig{Issuer: issuer, Clients: clients}
	if err := writeClientV1OptionJSON(ClientV1OptionOIDCConfig, next); err != nil {
		return ClientV1OIDCConfigView{}, err
	}
	return RedactClientV1OIDCConfig(next), nil
}

func FindClientV1OIDCClient(clientID string) (*ClientV1OIDCClient, error) {
	id := strings.TrimSpace(clientID)
	if id == "" {
		return nil, ErrClientV1OIDCClientNotFound
	}
	cfg := GetClientV1OIDCConfig()
	for i := range cfg.Clients {
		if cfg.Clients[i].ClientID == id && cfg.Clients[i].Enabled {
			copied := cfg.Clients[i]
			return &copied, nil
		}
	}
	return nil, ErrClientV1OIDCClientNotFound
}

func AuthenticateClientV1OIDCClient(clientID, clientSecret string) (*ClientV1OIDCClient, error) {
	cl, err := FindClientV1OIDCClient(clientID)
	if err != nil {
		return nil, err
	}
	if cl.SecretHash == "" || clientSecret == "" {
		return nil, ErrClientV1OIDCClientSecret
	}
	computed := HashClientV1Secret(clientSecret)
	if subtle.ConstantTimeCompare([]byte(computed), []byte(cl.SecretHash)) != 1 {
		return nil, ErrClientV1OIDCClientSecret
	}
	return cl, nil
}

func ValidateClientV1OIDCRedirect(cl *ClientV1OIDCClient, redirectURI string) error {
	if cl == nil || redirectURI == "" {
		return ErrClientV1OIDCRedirectURI
	}
	if slices.Contains(cl.RedirectURIs, redirectURI) {
		return nil
	}
	return ErrClientV1OIDCRedirectURI
}

func FilterClientV1OIDCScopes(cl *ClientV1OIDCClient, rawScope string) ([]string, error) {
	requested := strings.Fields(rawScope)
	if !slices.Contains(requested, "openid") {
		return nil, errors.New("scope must include openid")
	}
	allowed := cl.AllowedScopes
	if len(allowed) == 0 {
		allowed = []string{"openid", "profile", "email"}
	}
	granted := make([]string, 0, len(requested))
	for _, s := range requested {
		if slices.Contains(allowed, s) && !slices.Contains(granted, s) {
			granted = append(granted, s)
		}
	}
	if !slices.Contains(granted, "openid") {
		return nil, errors.New("openid scope is not allowed")
	}
	return granted, nil
}

// --- RS256 Key Management & JWT Signing ---

var (
	oidcKeyMu     sync.RWMutex
	oidcCachedKey *rsa.PrivateKey
	oidcCachedKID string
)

func computeRSAKeyID(pub *rsa.PublicKey) string {
	h := sha256.New()
	h.Write(pub.N.Bytes())
	h.Write(big.NewInt(int64(pub.E)).Bytes())
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))[:16]
}

func GetOrCreateClientV1OIDCSigningKey() (*rsa.PrivateKey, string, error) {
	oidcKeyMu.RLock()
	if oidcCachedKey != nil && oidcCachedKID != "" {
		k, kid := oidcCachedKey, oidcCachedKID
		oidcKeyMu.RUnlock()
		return k, kid, nil
	}
	oidcKeyMu.RUnlock()

	oidcKeyMu.Lock()
	defer oidcKeyMu.Unlock()
	if oidcCachedKey != nil && oidcCachedKID != "" {
		return oidcCachedKey, oidcCachedKID, nil
	}

	if raw, ok := readClientV1OptionJSON(ClientV1OptionOIDCSigningKey); ok {
		var stored struct {
			PrivateKeyPEM string `json:"privateKeyPem"`
		}
		if err := common.UnmarshalJsonStr(raw, &stored); err == nil && stored.PrivateKeyPEM != "" {
			if block, _ := pem.Decode([]byte(stored.PrivateKeyPEM)); block != nil {
				if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
					if rsaKey, ok := parsed.(*rsa.PrivateKey); ok {
						oidcCachedKey = rsaKey
						oidcCachedKID = computeRSAKeyID(&rsaKey.PublicKey)
						return oidcCachedKey, oidcCachedKID, nil
					}
				}
			}
		}
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, "", err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, "", err
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	_ = writeClientV1OptionJSON(ClientV1OptionOIDCSigningKey, map[string]string{
		"privateKeyPem": string(pemBytes),
	})
	oidcCachedKey = key
	oidcCachedKID = computeRSAKeyID(&key.PublicKey)
	return oidcCachedKey, oidcCachedKID, nil
}

func BuildClientV1OIDCJWKS() (map[string]any, error) {
	key, kid, err := GetOrCreateClientV1OIDCSigningKey()
	if err != nil {
		return nil, err
	}
	pub := &key.PublicKey
	return map[string]any{
		"keys": []map[string]any{
			{
				"kty": "RSA",
				"use": "sig",
				"alg": "RS256",
				"kid": kid,
				"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
			},
		},
	}, nil
}

func SignClientV1IDToken(claims map[string]any) (string, error) {
	key, kid, err := GetOrCreateClientV1OIDCSigningKey()
	if err != nil {
		return "", err
	}
	headerBytes, err := common.Marshal(map[string]string{
		"alg": "RS256",
		"typ": "JWT",
		"kid": kid,
	})
	if err != nil {
		return "", err
	}
	payloadBytes, err := common.Marshal(claims)
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) + "." + base64.RawURLEncoding.EncodeToString(payloadBytes)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// --- Single-use Authorization Code & OIDC Access Token Store ---

type ClientV1OIDCCode struct {
	UserID        int
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	Nonce         string
	Scope         string
	ExpiresAt     time.Time
}

type ClientV1OIDCAccessToken struct {
	UserID    int
	ClientID  string
	Scope     string
	ExpiresAt time.Time
}

type ClientV1OIDCStore struct {
	mu     sync.Mutex
	codes  map[string]ClientV1OIDCCode
	tokens map[string]ClientV1OIDCAccessToken
}

func NewClientV1OIDCStore() *ClientV1OIDCStore {
	return &ClientV1OIDCStore{
		codes:  make(map[string]ClientV1OIDCCode),
		tokens: make(map[string]ClientV1OIDCAccessToken),
	}
}

var DefaultClientV1OIDCStore = NewClientV1OIDCStore()

func (s *ClientV1OIDCStore) pruneLocked(now time.Time) {
	for k, v := range s.codes {
		if now.After(v.ExpiresAt) {
			delete(s.codes, k)
		}
	}
	for k, v := range s.tokens {
		if now.After(v.ExpiresAt) {
			delete(s.tokens, k)
		}
	}
}

func (s *ClientV1OIDCStore) IssueCode(entry ClientV1OIDCCode) (string, error) {
	raw, err := generateClientV1OpaqueToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	if entry.ExpiresAt.IsZero() {
		entry.ExpiresAt = now.Add(ClientV1OIDCCodeTTL)
	}
	s.mu.Lock()
	s.pruneLocked(now)
	if len(s.codes) >= clientV1OIDCStoreMaxItems {
		s.mu.Unlock()
		return "", errors.New("authorization code store is full")
	}
	s.codes[HashClientV1Secret(raw)] = entry
	s.mu.Unlock()
	return raw, nil
}

// ConsumeCode atomically consumes a single-use authorization code and verifies
// client_id, redirect_uri, and S256 PKCE code_verifier.
func (s *ClientV1OIDCStore) ConsumeCode(code, clientID, redirectURI, codeVerifier string) (*ClientV1OIDCCode, error) {
	if strings.TrimSpace(code) == "" || strings.TrimSpace(codeVerifier) == "" {
		return nil, ErrClientV1OIDCInvalidGrant
	}
	codeHash := HashClientV1Secret(strings.TrimSpace(code))
	now := time.Now()

	s.mu.Lock()
	s.pruneLocked(now)
	entry, ok := s.codes[codeHash]
	if ok {
		// Always consume on lookup to prevent replay or verifier oracle attacks.
		delete(s.codes, codeHash)
	}
	s.mu.Unlock()

	if !ok || now.After(entry.ExpiresAt) {
		return nil, ErrClientV1OIDCInvalidGrant
	}
	if entry.ClientID != clientID || entry.RedirectURI != redirectURI {
		return nil, ErrClientV1OIDCInvalidGrant
	}
	sum := sha256.Sum256([]byte(codeVerifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(computed), []byte(entry.CodeChallenge)) != 1 {
		return nil, ErrClientV1OIDCInvalidGrant
	}
	return &entry, nil
}

func (s *ClientV1OIDCStore) IssueAccessToken(userID int, clientID, scope string) (string, int, error) {
	raw, err := generateClientV1OpaqueToken()
	if err != nil {
		return "", 0, err
	}
	now := time.Now()
	s.mu.Lock()
	s.pruneLocked(now)
	if len(s.tokens) >= clientV1OIDCStoreMaxItems {
		s.mu.Unlock()
		return "", 0, errors.New("oidc access token store is full")
	}
	s.tokens[HashClientV1Secret(raw)] = ClientV1OIDCAccessToken{
		UserID:    userID,
		ClientID:  clientID,
		Scope:     scope,
		ExpiresAt: now.Add(ClientV1OIDCAccessTokenTTL),
	}
	s.mu.Unlock()
	return raw, int(ClientV1OIDCAccessTokenTTL.Seconds()), nil
}

func (s *ClientV1OIDCStore) ResolveAccessToken(raw string) (*ClientV1OIDCAccessToken, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, ErrClientV1OIDCInvalidToken
	}
	now := time.Now()
	s.mu.Lock()
	s.pruneLocked(now)
	entry, ok := s.tokens[HashClientV1Secret(trimmed)]
	s.mu.Unlock()
	if !ok || now.After(entry.ExpiresAt) {
		return nil, ErrClientV1OIDCInvalidToken
	}
	return &entry, nil
}
