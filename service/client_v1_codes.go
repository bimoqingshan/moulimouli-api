package service

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ClientV1PKCECodeTTL       = 60 * time.Second
	ClientV1HandoffTokenTTL   = 120 * time.Second
	clientV1CodeStoreMaxItems = 10000
)

var (
	ErrClientV1CodeInvalid          = errors.New("invalid authorization code")
	ErrClientV1CodeExpired          = errors.New("authorization code expired")
	ErrClientV1PKCEVerifierMismatch = errors.New("PKCE code_verifier mismatch")
	ErrClientV1RedirectURIInvalid   = errors.New("invalid client_redirect URI")
)

var clientV1HandoffAllowedPrefixes = []string{
	"/wallet",
	"/dashboard",
	"/subscriptions",
	"/keys",
	"/models",
	"/usage-logs",
	"/profile",
	"/security",
	"/client-management",
	"/products",
}

// ClientV1PKCECode stores a single-use short-lived authorization code for
// MouliMouli Desktop OAuth PKCE deep-link login.
type ClientV1PKCECode struct {
	Code           string
	UserID         int
	CodeChallenge  string
	ClientRedirect string
	Client         string
	ClientVersion  string
	DeviceID       string
	DeviceName     string
	Platform       string
	ExpiresAt      time.Time
}

// ClientV1HandoffToken stores a single-use short-lived token used to upgrade
// a Desktop JWT into a web portal session cookie.
type ClientV1HandoffToken struct {
	Token     string
	UserID    int
	NextPath  string
	ExpiresAt time.Time
}

// ClientV1CodeStore holds bounded single-use PKCE and web-handoff codes.
type ClientV1CodeStore struct {
	mu       sync.Mutex
	pkce     map[string]*ClientV1PKCECode
	handoff  map[string]*ClientV1HandoffToken
	nowFunc  func() time.Time
	maxItems int
}

func NewClientV1CodeStore() *ClientV1CodeStore {
	return &ClientV1CodeStore{
		pkce:     make(map[string]*ClientV1PKCECode),
		handoff:  make(map[string]*ClientV1HandoffToken),
		nowFunc:  time.Now,
		maxItems: clientV1CodeStoreMaxItems,
	}
}

var DefaultClientV1CodeStore = NewClientV1CodeStore()

func generateClientV1OpaqueToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *ClientV1CodeStore) now() time.Time {
	if s.nowFunc != nil {
		return s.nowFunc()
	}
	return time.Now()
}

func (s *ClientV1CodeStore) pruneLocked(now time.Time) {
	for k, v := range s.pkce {
		if now.After(v.ExpiresAt) {
			delete(s.pkce, k)
		}
	}
	for k, v := range s.handoff {
		if now.After(v.ExpiresAt) {
			delete(s.handoff, k)
		}
	}
}

// IssuePKCECode issues a single-use S256 PKCE authorization code with a 60s TTL.
func (s *ClientV1CodeStore) IssuePKCECode(entry ClientV1PKCECode) (string, error) {
	code, err := generateClientV1OpaqueToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)
	if len(s.pkce) >= s.maxItems {
		return "", errors.New("authorization code store is full")
	}
	entry.Code = code
	if entry.ExpiresAt.IsZero() {
		entry.ExpiresAt = now.Add(ClientV1PKCECodeTTL)
	}
	copied := entry
	s.pkce[code] = &copied
	return code, nil
}

// ConsumePKCECode atomically consumes the code before checking expiry or PKCE
// verifier so failed attempts cannot be replayed or brute-forced.
func (s *ClientV1CodeStore) ConsumePKCECode(code, codeVerifier string) (*ClientV1PKCECode, error) {
	trimmedCode := strings.TrimSpace(code)
	trimmedVerifier := strings.TrimSpace(codeVerifier)
	if trimmedCode == "" || trimmedVerifier == "" {
		return nil, ErrClientV1CodeInvalid
	}
	now := s.now()
	s.mu.Lock()
	entry, ok := s.pkce[trimmedCode]
	if ok {
		delete(s.pkce, trimmedCode)
	}
	s.mu.Unlock()
	if !ok {
		return nil, ErrClientV1CodeInvalid
	}
	if now.After(entry.ExpiresAt) {
		return nil, ErrClientV1CodeExpired
	}
	sum := sha256.Sum256([]byte(trimmedVerifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(computed), []byte(entry.CodeChallenge)) != 1 {
		return nil, ErrClientV1PKCEVerifierMismatch
	}
	return entry, nil
}

// IssueWebHandoffToken issues a single-use web-handoff token with a 120s TTL.
func (s *ClientV1CodeStore) IssueWebHandoffToken(userID int, nextPath string) (string, error) {
	token, err := generateClientV1OpaqueToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)
	if len(s.handoff) >= s.maxItems {
		return "", errors.New("web handoff store is full")
	}
	s.handoff[token] = &ClientV1HandoffToken{
		Token:     token,
		UserID:    userID,
		NextPath:  SanitizeClientV1HandoffNext(nextPath),
		ExpiresAt: now.Add(ClientV1HandoffTokenTTL),
	}
	return token, nil
}

// ConsumeWebHandoffToken atomically consumes a single-use web-handoff token.
func (s *ClientV1CodeStore) ConsumeWebHandoffToken(token string) (*ClientV1HandoffToken, error) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return nil, ErrClientV1CodeInvalid
	}
	now := s.now()
	s.mu.Lock()
	entry, ok := s.handoff[trimmed]
	if ok {
		delete(s.handoff, trimmed)
	}
	s.mu.Unlock()
	if !ok {
		return nil, ErrClientV1CodeInvalid
	}
	if now.After(entry.ExpiresAt) {
		return nil, ErrClientV1CodeExpired
	}
	return entry, nil
}

// ValidateClientV1RedirectURI strictly allows only the desktop custom scheme
// (astravia://oauth/callback) or HTTP loopback URLs with an explicit port.
func ValidateClientV1RedirectURI(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "\\\r\n\t") {
		return nil, ErrClientV1RedirectURIInvalid
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.User != nil || u.Fragment != "" {
		return nil, ErrClientV1RedirectURIInvalid
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	switch scheme {
	case "astravia":
		if host != "oauth" || u.Port() != "" || u.Path != "/callback" {
			return nil, ErrClientV1RedirectURIInvalid
		}
		return u, nil
	case "http":
		if host != "127.0.0.1" && host != "localhost" {
			return nil, ErrClientV1RedirectURIInvalid
		}
		portStr := u.Port()
		if portStr == "" {
			return nil, ErrClientV1RedirectURIInvalid
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port <= 0 || port > 65535 {
			return nil, ErrClientV1RedirectURIInvalid
		}
		return u, nil
	default:
		return nil, ErrClientV1RedirectURIInvalid
	}
}

// BuildClientV1RedirectWithCode appends the single-use code parameter to a
// validated client_redirect URI while preserving any existing state parameter
// without duplicating it and stripping any accidental token parameters.
func BuildClientV1RedirectWithCode(rawRedirect, code string) (string, error) {
	u, err := ValidateClientV1RedirectURI(rawRedirect)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Del("access_token")
	q.Del("refresh_token")
	q.Del("token")
	q.Set("code", code)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// SanitizeClientV1HandoffNext restricts post-handoff navigation to known
// portal-local paths and defaults safely to /wallet.
func SanitizeClientV1HandoffNext(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") || strings.Contains(trimmed, "\\") {
		return "/wallet"
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.IsAbs() || u.Host != "" || u.Scheme != "" {
		return "/wallet"
	}
	for _, prefix := range clientV1HandoffAllowedPrefixes {
		if u.Path == prefix || strings.HasPrefix(u.Path, prefix+"/") {
			return u.RequestURI()
		}
	}
	return "/wallet"
}
