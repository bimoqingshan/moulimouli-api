package service

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
)

type pushHTTP func(*http.Request) (*http.Response, error)

func (f pushHTTP) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClientV1PushLifecycle(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	previous := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previous; require.NoError(t, conn.Close()) })
	require.NoError(t, db.AutoMigrate(&model.ClientPushToken{}))
	const user = 97
	device := "pr_" + strings.Repeat("e", 32)
	alert := ClientV1RemoteAlert{DeviceID: device, Platform: "ios", SessionID: strings.Repeat("a", 24), Kind: "waiting", Language: "zh"}
	require.True(t, alert.Valid())
	token := strings.Repeat("d", 64)
	_, err = model.UpsertClientPushToken(user, device, "ios", "apns", token)
	require.NoError(t, err)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	apple := &applePushAuth{key: key, teamID: "team", keyID: "test", bundleID: "dev.example.test", endpoint: "https://push.example.test"}
	code := http.StatusOK
	body := "{}"
	var payload map[string]any
	client := &http.Client{Transport: pushHTTP(func(req *http.Request) (*http.Response, error) {
		require.NoError(t, common.DecodeJson(req.Body, &payload))
		assert.NotEmpty(t, req.Header.Get("Authorization"))
		if alert.Platform == "ios" {
			assert.Equal(t, "/3/device/"+token, req.URL.Path)
			assert.Equal(t, "alert", req.Header.Get("apns-push-type"))
			assert.Equal(t, apple.bundleID, req.Header.Get("apns-topic"))
			assert.Equal(t, alert.SessionID, req.Header.Get("apns-collapse-id"))
		} else {
			assert.Equal(t, "https://fcm.googleapis.com/v1/projects/project/messages:send", req.URL.String())
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	sender := &ClientV1PushService{http: client, apple: apple, google: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "fixture"}), project: "project"}
	require.ErrorIs(t, sender.Deliver(t.Context(), user+1, alert), ErrClientV1PushExpired)
	assert.Nil(t, payload)
	require.NoError(t, sender.Deliver(t.Context(), user, alert))
	require.Len(t, payload, 2)
	assert.Equal(t, map[string]any{"route": device, "kind": "waiting", "sessionId": alert.SessionID}, payload["remote"])
	assert.Equal(t, alert.body(), payload["aps"].(map[string]any)["alert"].(map[string]any)["body"])
	code = http.StatusServiceUnavailable
	require.ErrorIs(t, sender.Deliver(t.Context(), user, alert), ErrClientV1PushUnavailable)
	code = http.StatusGone
	require.ErrorIs(t, sender.Deliver(t.Context(), user, alert), ErrClientV1PushExpired)
	row, err := model.FindClientPushTarget(user, device, "ios")
	require.NoError(t, err)
	assert.Nil(t, row)
	first, err := apple.bearer(time.Now())
	require.NoError(t, err)
	same, err := apple.bearer(time.Now().Add(10 * time.Minute))
	require.NoError(t, err)
	renewed, err := apple.bearer(time.Now().Add(50 * time.Minute))
	require.NoError(t, err)
	assert.True(t, first == same && first != renewed)

	alert.Platform = "android"
	alert.Kind = "failed"
	payload = nil
	code = http.StatusOK
	_, err = model.UpsertClientPushToken(user, device, "android", "fcm", "first")
	require.NoError(t, err)
	require.NoError(t, sender.Deliver(t.Context(), user, alert))
	message := payload["message"].(map[string]any)
	assert.NotContains(t, message, "notification")
	assert.Equal(t, map[string]any{"route": device, "kind": "failed", "sessionId": alert.SessionID}, message["data"])
	stale, err := model.FindClientPushTarget(user, device, "android")
	require.NoError(t, err)
	_, err = model.UpsertClientPushToken(user, device, "android", "fcm", "replacement")
	require.NoError(t, err)
	require.NoError(t, model.RetireClientPushTarget(stale))
	code = http.StatusNotFound
	body = `{"error":{"details":[{"errorCode":"UNREGISTERED"}]}}`
	require.ErrorIs(t, sender.Deliver(t.Context(), user, alert), ErrClientV1PushExpired)
	assert.Equal(t, "replacement", payload["message"].(map[string]any)["token"])
	row, err = model.FindClientPushTarget(user, device, "android")
	require.NoError(t, err)
	assert.Nil(t, row)
}
