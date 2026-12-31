package service

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"
	googlejwt "golang.org/x/oauth2/jwt"
	"golang.org/x/sync/singleflight"
)

// The only phone-visible attributes a desktop may select. No prompt, action arguments,
// session title, link or arbitrary notification text crosses this boundary.
type ClientV1RemoteAlert struct {
	DeviceID  string `json:"device_id"`
	Platform  string `json:"platform"`
	Language  string `json:"language"`
	SessionID string `json:"session_id"`
	Kind      string `json:"kind"`
}

var (
	pushRoutePattern           = regexp.MustCompile(`^pr_[a-f0-9]{32}$`)
	pushSessionPattern         = regexp.MustCompile(`^[0-9a-f]{24}$`)
	apnsTokenPattern           = regexp.MustCompile(`^[0-9a-fA-F]{32,512}$`)
	fcmProjectPattern          = regexp.MustCompile(`^[a-zA-Z0-9-]+$`)
	ErrClientV1PushUnavailable = errors.New("mobile delivery unavailable")
	ErrClientV1PushRejected    = errors.New("mobile delivery rejected")
	ErrClientV1PushExpired     = errors.New("mobile delivery destination expired")
)

func ClientV1PushRouteValid(route, platform string) bool {
	return pushRoutePattern.MatchString(route) && (platform == "ios" || platform == "android")
}

func (a ClientV1RemoteAlert) Valid() bool {
	if !ClientV1PushRouteValid(a.DeviceID, a.Platform) || (a.Language != "zh" && a.Language != "en") {
		return false
	}
	switch a.Kind {
	case "approval":
		return a.SessionID == ""
	case "waiting", "failed", "completed":
		return pushSessionPattern.MatchString(a.SessionID)
	default:
		return false
	}
}

func (a ClientV1RemoteAlert) body() string {
	chinese := a.Language == "zh"
	switch a.Kind {
	case "approval":
		if chinese {
			return "电脑上有请求等待你确认。"
		}
		return "A request on your computer needs your approval."
	case "waiting":
		if chinese {
			return "电脑上的任务正在等待你的回复。"
		}
		return "A task on your computer is waiting for your reply."
	case "failed":
		if chinese {
			return "电脑上的任务执行失败。"
		}
		return "A task on your computer failed."
	default:
		if chinese {
			return "电脑上的任务已完成。"
		}
		return "A task on your computer finished."
	}
}

type applePushAuth struct {
	key                               *ecdsa.PrivateKey
	teamID, keyID, bundleID, endpoint string
	mu                                sync.Mutex
	issued                            time.Time
	signed                            string
}

func (a *applePushAuth) bearer(now time.Time) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	// Apple requires a refresh between 20 and 60 minutes, even across multiple devices.
	if a.signed != "" && now.Sub(a.issued) >= 0 && now.Sub(a.issued) < 40*time.Minute {
		return a.signed, nil
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.RegisteredClaims{Issuer: a.teamID, IssuedAt: jwt.NewNumericDate(now)})
	token.Header["kid"] = a.keyID
	signed, err := token.SignedString(a.key)
	if err != nil {
		return "", ErrClientV1PushUnavailable
	}
	a.signed, a.issued = signed, now
	return signed, nil
}

type ClientV1PushService struct {
	http    *http.Client
	apple   *applePushAuth
	google  oauth2.TokenSource
	refresh singleflight.Group
	project string
}

var ClientV1Push = sync.OnceValue(newClientV1PushService)

func newClientV1PushService() *ClientV1PushService {
	client := &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	s := &ClientV1PushService{http: client}
	if path := os.Getenv("CLIENT_V1_APNS_KEY_FILE"); path != "" {
		keyData, err := os.ReadFile(path)
		key, parseErr := jwt.ParseECPrivateKeyFromPEM(keyData)
		team, keyID, bundle := os.Getenv("CLIENT_V1_APNS_TEAM_ID"), os.Getenv("CLIENT_V1_APNS_KEY_ID"), os.Getenv("CLIENT_V1_APNS_BUNDLE_ID")
		if err == nil && parseErr == nil && key.Curve.Params().BitSize == 256 && team != "" && keyID != "" && bundle != "" {
			endpoint := "https://api.push.apple.com"
			if os.Getenv("CLIENT_V1_APNS_SANDBOX") == "true" {
				endpoint = "https://api.sandbox.push.apple.com"
			}
			s.apple = &applePushAuth{key: key, teamID: team, keyID: keyID, bundleID: bundle, endpoint: endpoint}
		}
	}
	if path := os.Getenv("CLIENT_V1_FCM_SERVICE_ACCOUNT_FILE"); path != "" {
		var account struct {
			Project string `json:"project_id"`
			Email   string `json:"client_email"`
			Key     string `json:"private_key"`
			KeyID   string `json:"private_key_id"`
		}
		data, err := os.ReadFile(path)
		if err == nil && common.Unmarshal(data, &account) == nil && fcmProjectPattern.MatchString(account.Project) && account.Email != "" {
			if _, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(account.Key)); err != nil {
				return s
			}
			config := googlejwt.Config{Email: account.Email, PrivateKey: []byte(account.Key), PrivateKeyID: account.KeyID,
				TokenURL: "https://oauth2.googleapis.com/token", Scopes: []string{"https://www.googleapis.com/auth/firebase.messaging"}}
			s.google = config.TokenSource(context.WithValue(context.Background(), oauth2.HTTPClient, client))
			s.project = account.Project
		}
	}
	return s
}

func (s *ClientV1PushService) Supports(platform, provider string) bool {
	return (platform == "ios" && provider == "apns" && s.apple != nil) ||
		(platform == "android" && provider == "fcm" && s.google != nil)
}

func (s *ClientV1PushService) Deliver(ctx context.Context, userID int, alert ClientV1RemoteAlert) error {
	if userID <= 0 {
		return ErrClientV1PushRejected
	}
	target, err := model.FindClientPushTarget(userID, alert.DeviceID, alert.Platform)
	if err != nil {
		return ErrClientV1PushUnavailable
	}
	if target == nil {
		return ErrClientV1PushExpired
	}
	if !s.Supports(alert.Platform, target.Provider) {
		return ErrClientV1PushUnavailable
	}
	collapse := alert.SessionID
	if collapse == "" {
		collapse = "approvals"
	}
	req, err := s.prepare(ctx, alert.Platform, target.Token, mobilePush{
		collapse: collapse, field: "remote", body: alert.body(),
		data: map[string]string{"route": alert.DeviceID, "kind": alert.Kind, "sessionId": alert.SessionID},
	})
	if err != nil {
		return err
	}
	err = s.send(req, alert.Platform)
	if errors.Is(err, ErrClientV1PushExpired) {
		if retireErr := model.RetireClientPushTarget(target); retireErr != nil {
			return ErrClientV1PushUnavailable
		}
	}
	return err
}

// Only typed, server-constructed notifications reach the provider transport.
type mobilePush struct {
	field, collapse, body string
	data                  map[string]string
}

func (s *ClientV1PushService) prepare(ctx context.Context, platform, token string, msg mobilePush) (*http.Request, error) {
	var url, auth string
	var payload map[string]any
	headers := make(http.Header)
	headers.Set("Content-Type", "application/json")
	now := time.Now()
	if platform == "ios" {
		if !apnsTokenPattern.MatchString(token) {
			return nil, ErrClientV1PushRejected
		}
		signed, err := s.apple.bearer(now)
		if err != nil {
			return nil, err
		}
		url = s.apple.endpoint + "/3/device/" + token
		auth = "bearer " + signed
		headers.Set("apns-push-type", "alert")
		headers.Set("apns-topic", s.apple.bundleID)
		headers.Set("apns-expiration", strconv.FormatInt(now.Add(15*time.Minute).Unix(), 10))
		headers.Set("apns-collapse-id", msg.collapse)
		payload = map[string]any{"aps": map[string]any{"alert": map[string]string{"title": "MouliMouli", "body": msg.body}, "sound": "default", "thread-id": msg.collapse}, msg.field: msg.data}
	} else {
		// The provider serializes refreshes but does not cache failures.
		// Share an in-flight attempt across devices instead of retrying per recipient.
		result, err, _ := s.refresh.Do("fcm", func() (any, error) { return s.google.Token() })
		if err != nil {
			return nil, ErrClientV1PushUnavailable
		}
		access := result.(*oauth2.Token)
		url = "https://fcm.googleapis.com/v1/projects/" + s.project + "/messages:send"
		auth = access.Type() + " " + access.AccessToken
		// A data message lets Android apply the user's project mutes and quiet hours locally.
		payload = map[string]any{"message": map[string]any{"token": token, "data": msg.data, "android": map[string]string{"priority": "high", "ttl": "900s", "collapse_key": msg.collapse}}}
	}
	body, err := common.Marshal(payload)
	if err != nil {
		return nil, ErrClientV1PushRejected
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, ErrClientV1PushRejected
	}
	req.Header = headers
	req.Header.Set("Authorization", auth)
	return req, nil
}

func (s *ClientV1PushService) send(req *http.Request, platform string) error {
	res, err := s.http.Do(req)
	if err != nil {
		return ErrClientV1PushUnavailable
	}
	defer res.Body.Close()
	detail, err := io.ReadAll(io.LimitReader(res.Body, 8192))
	if err != nil {
		return ErrClientV1PushUnavailable
	}
	if res.StatusCode == http.StatusOK {
		return nil
	}
	if platform == "ios" && res.StatusCode == http.StatusGone {
		return ErrClientV1PushExpired
	}
	if platform == "android" && res.StatusCode == http.StatusNotFound {
		var failure struct {
			Error struct {
				Details []struct {
					Code string `json:"errorCode"`
				} `json:"details"`
			} `json:"error"`
		}
		if common.Unmarshal(detail, &failure) == nil {
			for _, reason := range failure.Error.Details {
				if reason.Code == "UNREGISTERED" {
					return ErrClientV1PushExpired
				}
			}
		}
	}
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return ErrClientV1PushUnavailable
	}
	return ErrClientV1PushRejected
}
