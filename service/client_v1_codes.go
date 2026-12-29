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
	ClientV1SSETicketTTL      = 30 * time.Second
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

// ClientV1SSETicket stores a single-use short-lived ticket for authenticating
// /api/v1/events/stream without exposing a long-lived JWT in the URL query string.
type ClientV1SSETicket struct {
	Ticket    string
	UserID    int
	ExpiresAt time.Time
}

// ClientV1CodeStore holds bounded single-use PKCE, web-handoff, and SSE ticket codes.
type ClientV1CodeStore struct {
	mu         sync.Mutex
	pkce       map[string]*ClientV1PKCECode
	handoff    map[string]*ClientV1HandoffToken
	sseTickets map[string]*ClientV1SSETicket
	nowFunc    func() time.Time
	maxItems   int
}

func NewClientV1CodeStore() *ClientV1CodeStore {
	return &ClientV1CodeStore{
		pkce:       make(map[string]*ClientV1PKCECode),
		handoff:    make(map[string]*ClientV1HandoffToken),
		sseTickets: make(map[string]*ClientV1SSETicket),
		nowFunc:    time.Now,
		maxItems:   clientV1CodeStoreMaxItems,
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
	for k, v := range s.sseTickets {
		if now.After(v.ExpiresAt) {
			delete(s.sseTickets, k)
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

// IssueSSETicket issues a single-use SSE connection ticket with a 30s TTL.
func (s *ClientV1CodeStore) IssueSSETicket(userID int) (string, error) {
	if userID <= 0 {
		return "", ErrClientV1CodeInvalid
	}
	ticket, err := generateClientV1OpaqueToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)
	if s.sseTickets == nil {
		s.sseTickets = make(map[string]*ClientV1SSETicket)
	}
	if len(s.sseTickets) >= s.maxItems {
		return "", errors.New("SSE ticket store is full")
	}
	s.sseTickets[ticket] = &ClientV1SSETicket{
		Ticket:    ticket,
		UserID:    userID,
		ExpiresAt: now.Add(ClientV1SSETicketTTL),
	}
	return ticket, nil
}

// ConsumeSSETicket atomically consumes a single-use SSE connection ticket.
func (s *ClientV1CodeStore) ConsumeSSETicket(ticket string) (int, error) {
	trimmed := strings.TrimSpace(ticket)
	if trimmed == "" {
		return 0, ErrClientV1CodeInvalid
	}
	now := s.now()
	s.mu.Lock()
	entry, ok := s.sseTickets[trimmed]
	if ok {
		delete(s.sseTickets, trimmed)
	}
	s.mu.Unlock()
	if !ok {
		return 0, ErrClientV1CodeInvalid
	}
	if now.After(entry.ExpiresAt) {
		return 0, ErrClientV1CodeExpired
	}
	return entry.UserID, nil
}

const (
	clientV1LoginMaxFailures  = 5
	clientV1LoginLockWindow   = 15 * time.Minute
	clientV1LoginGuardMaxKeys = 20000
)

type clientV1LoginFailure struct {
	count   int
	resetAt time.Time
}

// ClientV1LoginGuard tracks recent failed password attempts per username and
// IP+username pair to mitigate brute-force attacks on /api/v1/auth/login.
type ClientV1LoginGuard struct {
	mu       sync.Mutex
	failures map[string]*clientV1LoginFailure
	nowFunc  func() time.Time
}

func NewClientV1LoginGuard() *ClientV1LoginGuard {
	return &ClientV1LoginGuard{
		failures: make(map[string]*clientV1LoginFailure),
		nowFunc:  time.Now,
	}
}

var DefaultClientV1LoginGuard = NewClientV1LoginGuard()

func (g *ClientV1LoginGuard) now() time.Time {
	if g.nowFunc != nil {
		return g.nowFunc()
	}
	return time.Now()
}

func (g *ClientV1LoginGuard) pruneLocked(now time.Time) {
	for k, v := range g.failures {
		if now.After(v.resetAt) {
			delete(g.failures, k)
		}
	}
}

func clientV1LoginGuardKeys(username, ip string) (string, string) {
	u := strings.ToLower(strings.TrimSpace(username))
	return u, strings.TrimSpace(ip) + "|" + u
}

func (g *ClientV1LoginGuard) Allow(username, ip string) bool {
	uKey, ipKey := clientV1LoginGuardKeys(username, ip)
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pruneLocked(now)
	if f := g.failures[uKey]; f != nil && f.count >= clientV1LoginMaxFailures {
		return false
	}
	if f := g.failures[ipKey]; f != nil && f.count >= clientV1LoginMaxFailures {
		return false
	}
	return true
}

func (g *ClientV1LoginGuard) RecordFailure(username, ip string) {
	uKey, ipKey := clientV1LoginGuardKeys(username, ip)
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pruneLocked(now)
	if len(g.failures) >= clientV1LoginGuardMaxKeys {
		clear(g.failures)
	}
	for _, key := range []string{uKey, ipKey} {
		entry := g.failures[key]
		if entry == nil || now.After(entry.resetAt) {
			g.failures[key] = &clientV1LoginFailure{
				count:   1,
				resetAt: now.Add(clientV1LoginLockWindow),
			}
		} else {
			entry.count++
		}
	}
}

func (g *ClientV1LoginGuard) Reset(username, ip string) {
	uKey, ipKey := clientV1LoginGuardKeys(username, ip)
	g.mu.Lock()
	delete(g.failures, uKey)
	delete(g.failures, ipKey)
	g.mu.Unlock()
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
