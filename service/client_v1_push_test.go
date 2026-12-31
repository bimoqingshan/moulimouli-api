package service

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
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

type scheduleRefresh func() (*oauth2.Token, error)

func (f scheduleRefresh) Token() (*oauth2.Token, error) { return f() }

func TestClientV1CloudSchedulePushConcurrentRefresh(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		refreshes := make(chan struct{}, 2)
		release := make(chan struct{})
		s := &ClientV1PushService{google: scheduleRefresh(func() (*oauth2.Token, error) {
			refreshes <- struct{}{}
			<-release
			return nil, io.ErrUnexpectedEOF
		})}
		results := make(chan error, 2)
		for range 2 {
			go func() {
				_, err := s.prepare(t.Context(), "android", "device", mobilePush{})
				results <- err
			}()
		}
		synctest.Wait()
		close(release)
		for range 2 {
			require.ErrorIs(t, <-results, ErrClientV1PushUnavailable)
		}
		assert.Len(t, refreshes, 1)
	})
}

func setupSchedulePushDB(t *testing.T) int {
	t.Helper()
	require.NoError(t, i18n.Init())
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	previous := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previous; require.NoError(t, conn.Close()) })
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.ClientCloudSchedulePush{}, &model.ClientPushToken{}))
	const owner = 77
	require.NoError(t, db.Create(&model.User{Id: owner, Username: "notifications", Status: common.UserStatusEnabled}).Error)
	return owner
}

func TestClientV1CloudSchedulePushLifecycle(t *testing.T) {
	owner := setupSchedulePushDB(t)
	first := &model.ClientCloudSchedulePush{UserId: owner, Platform: "ios", Route: "sp_" + strings.Repeat("a", 32), Token: strings.Repeat("a", 64), Language: "zh"}
	android := &model.ClientCloudSchedulePush{UserId: owner, Platform: "android", Route: "sp_" + strings.Repeat("b", 32), Token: "schedule-fixture", Language: "en"}
	for _, target := range []*model.ClientCloudSchedulePush{first, android} {
		require.NoError(t, model.RegisterClientCloudSchedulePush(target))
		assert.False(t, ClientV1PushRouteValid(target.Route, target.Platform))
	}
	pair := "pr_" + strings.Repeat("1", 32)
	_, err := model.UpsertClientPushToken(owner, pair, "ios", "apns", first.Token)
	require.NoError(t, err)
	fixture, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	status := http.StatusOK
	response := "{}"
	var payload map[string]any
	var collapse string
	var beforeReply func()
	sender := &ClientV1PushService{
		apple:  &applePushAuth{key: fixture, teamID: "test", keyID: "test", bundleID: "dev.example.test", endpoint: "https://push.example.test"},
		google: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "fixture"}), project: "project",
		http: &http.Client{Transport: pushHTTP(func(r *http.Request) (*http.Response, error) {
			payload = nil
			require.NoError(t, common.DecodeJson(r.Body, &payload))
			collapse = r.Header.Get("apns-collapse-id")
			if beforeReply != nil {
				beforeReply()
				beforeReply = nil
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(response))}, nil
		})},
	}
	event := scheduleAlert{workspaceID: "cws_" + strings.Repeat("a", 24), scheduleID: "csched_" + strings.Repeat("b", 24), runID: "crun_" + strings.Repeat("c", 24), completed: true}
	require.NoError(t, sender.deliverSchedule(t.Context(), first, event))
	assert.Equal(t, event.scheduleID, collapse)
	require.Len(t, payload, 2)
	assert.Equal(t, map[string]any{"workspaceId": event.workspaceID, "scheduleId": event.scheduleID, "runId": event.runID, "route": first.Route, "kind": "schedule_completed"}, payload["cloudSchedule"])
	assert.Equal(t, "云端定时任务已完成。", payload["aps"].(map[string]any)["alert"].(map[string]any)["body"])
	event.completed = false
	require.NoError(t, sender.deliverSchedule(t.Context(), android, event))
	msg := payload["message"].(map[string]any)
	assert.NotContains(t, msg, "notification")
	assert.Equal(t, map[string]any{"workspaceId": event.workspaceID, "scheduleId": event.scheduleID, "runId": event.runID, "route": android.Route, "kind": "schedule_failed"}, msg["data"])
	assert.Equal(t, "900s", msg["android"].(map[string]any)["ttl"])
	status = http.StatusServiceUnavailable
	require.ErrorIs(t, sender.deliverSchedule(t.Context(), first, event), ErrClientV1PushUnavailable)
	current, err := model.FindClientCloudSchedulePush(owner, first.Route, "ios")
	require.NoError(t, err)
	require.NotNil(t, current)
	replacement := *first
	replacement.Token = strings.Repeat("b", 64)
	beforeReply = func() { require.NoError(t, model.RegisterClientCloudSchedulePush(&replacement)) }
	status = http.StatusGone
	require.ErrorIs(t, sender.deliverSchedule(t.Context(), first, event), ErrClientV1PushExpired)
	current, err = model.FindClientCloudSchedulePush(owner, first.Route, "ios")
	require.NoError(t, err)
	require.NotNil(t, current)
	assert.Equal(t, replacement.Id, current.Id)
	require.ErrorIs(t, sender.deliverSchedule(t.Context(), &replacement, event), ErrClientV1PushExpired)
	status = http.StatusNotFound
	response = `{"error":{"details":[{"errorCode":"UNREGISTERED"}]}}`
	require.ErrorIs(t, sender.deliverSchedule(t.Context(), android, event), ErrClientV1PushExpired)
	// The device opted out while the provider was refreshing its access token.
	require.NoError(t, model.RegisterClientCloudSchedulePush(android))
	sender.google = scheduleRefresh(func() (*oauth2.Token, error) {
		require.NoError(t, model.DeleteClientCloudSchedulePush(owner, android.Route, android.Platform))
		return &oauth2.Token{AccessToken: "updated"}, nil
	})
	status, payload = http.StatusOK, nil
	require.NoError(t, sender.deliverSchedule(t.Context(), android, event))
	assert.Nil(t, payload, "a retired registration reached the provider")
	left, err := model.ListClientCloudSchedulePushes(owner)
	require.NoError(t, err)
	assert.Empty(t, left)
	paired, err := model.FindClientPushTarget(owner, pair, "ios")
	require.NoError(t, err)
	assert.NotNil(t, paired)
}

func TestClientV1CloudSchedulePushDispatch(t *testing.T) {
	owner := setupSchedulePushDB(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ClientCloudWorkspace{}, &model.ClientCloudWorkspaceFile{}, &model.ClientCloudSchedule{}, &model.ClientCloudScheduleRun{}))
	worker := filepath.Join(t.TempDir(), "runner")
	if runtime.GOOS == "windows" {
		worker += ".exe"
	}
	log, err := exec.Command("go", "build", "-o", worker, "../cmd/client_v1_runner").CombinedOutput()
	require.NoError(t, err, string(log))
	t.Setenv("CLIENT_V1_WORKSPACE_RUNNER", worker)
	t.Setenv("CLIENT_V1_WORKSPACE_SCHEDULER", "true")

	space, err := model.CreateClientCloudWorkspace(owner, "Private project", "")
	require.NoError(t, err)
	script, err := model.CreateClientCloudWorkspaceFile(owner, space.Id, "run.js", "console.log('private output')", "")
	require.NoError(t, err)
	now := time.Now()
	task := &model.ClientCloudSchedule{WorkspaceId: space.Id, UserId: owner, Name: "Private task", FileId: script.Id, Path: script.Path, FileRevision: 1, Inputs: "[]", Cycle: "once", NextAt: now.UnixMilli()}
	require.NoError(t, model.CreateClientCloudSchedule(task))
	target := &model.ClientCloudSchedulePush{UserId: owner, Platform: "android", Route: "sp_" + strings.Repeat("c", 32), Token: "scheduled-device", Language: "en"}
	require.NoError(t, model.RegisterClientCloudSchedulePush(target))

	delivered := make(chan []byte, 1)
	sender := &ClientV1PushService{google: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "fixture"}), project: "test-project",
		http: &http.Client{Transport: pushHTTP(func(r *http.Request) (*http.Response, error) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			delivered <- body
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})}}
	previous := ClientV1Push
	ClientV1Push = func() *ClientV1PushService { return sender }
	t.Cleanup(func() { ClientV1Push = previous })
	require.NoError(t, DispatchClientCloudSchedules(t.Context(), func() time.Time { return now }))
	runs, err := model.ListClientCloudScheduleRuns(owner, space.Id, task.Id)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	require.Equal(t, "ok", runs[0].Status)
	assert.True(t, runs[0].Unread)
	assert.Contains(t, string(runs[0].Stdout), "private output")
	select {
	case body := <-delivered:
		var got struct {
			Message struct {
				Data  map[string]string
				Token string
			}
		}
		require.NoError(t, common.Unmarshal(body, &got))
		assert.Equal(t, target.Token, got.Message.Token)
		assert.Equal(t, map[string]string{"route": target.Route, "kind": "schedule_completed", "workspaceId": space.Id, "scheduleId": task.Id, "runId": runs[0].Id}, got.Message.Data)
		assert.NotContains(t, strings.ToLower(string(body)), "private")
	case <-time.After(5 * time.Second):
		t.Fatal("committed result did not reach the local notification transport")
	}
}
