package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientV1MobileComplianceAndSync(t *testing.T) {
	engine := setupClientV1TestEngine(t)
	require.NoError(t, model.DB.AutoMigrate(
		&model.ClientCloudWorkspace{}, &model.ClientCloudWorkspaceFile{}, &model.ClientCloudGitCommit{}, &model.ClientCloudSchedule{}, &model.ClientCloudScheduleRun{},
		&model.ClientCloudConversation{},
		&model.ClientCloudMessage{},
		&model.ClientCloudAsset{},
		&model.ClientCloudMemory{},
		&model.ClientContentReport{},
		&model.ClientPushToken{},
		&model.ClientCloudSchedulePush{},
	))

	common.PasswordRegisterEnabled = true
	common.PasswordLoginEnabled = true

	// 1. Register a regular user & a root admin user
	hash, err := common.Password2Hash("UserPass123!")
	require.NoError(t, err)
	regular := &model.User{
		Username:    "mobileuser",
		DisplayName: "Mobile User",
		Password:    hash,
		Role:        common.RoleCommonUser,
		Status:      common.UserStatusEnabled,
		AffCode:     "MOB1",
		AuthVersion: 1,
	}
	require.NoError(t, model.DB.Create(regular).Error)

	root := &model.User{
		Username:    "rootadmin",
		DisplayName: "Root",
		Password:    hash,
		Role:        common.RoleRootUser,
		Status:      common.UserStatusEnabled,
		AffCode:     "ROOT1",
		AuthVersion: 1,
	}
	require.NoError(t, model.DB.Create(root).Error)

	// Login both
	login := func(username string) string {
		rec := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
			"username": username,
			"password": "UserPass123!",
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var env struct {
			Code int `json:"code"`
			Data struct {
				AccessToken string `json:"access_token"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &env))
		require.Equal(t, 0, env.Code)
		require.NotEmpty(t, env.Data.AccessToken)
		return env.Data.AccessToken
	}

	userToken := login("mobileuser")
	rootToken := login("rootadmin")

	// 2. Synced cloud memory: default empty -> PUT -> GET
	rec := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/cloud-memory", userToken, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = doClientV1JSON(t, engine, http.MethodPut, "/api/v1/cloud-memory", userToken, map[string]any{
		"enabled": true,
		"content": "Prefer concise Chinese replies.",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/cloud-memory", userToken, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var memEnv struct {
		Code int `json:"code"`
		Data struct {
			Enabled   bool   `json:"enabled"`
			Content   string `json:"content"`
			UpdatedAt int64  `json:"updated_at"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &memEnv))
	assert.True(t, memEnv.Data.Enabled)
	assert.Equal(t, "Prefer concise Chinese replies.", memEnv.Data.Content)
	assert.Greater(t, memEnv.Data.UpdatedAt, int64(0))

	// 3. Submit AI content report & feedback
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/reports", userToken, map[string]any{
		"category":        "ai_content",
		"conversation_id": "conv_1",
		"message_id":      "msg_2",
		"reason":          "inappropriate",
		"detail":          "test report",
		"platform":        "ios",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var reportCount int64
	require.NoError(t, model.DB.Model(&model.ClientContentReport{}).Where("user_id = ?", regular.Id).Count(&reportCount).Error)
	assert.Equal(t, int64(1), reportCount)

	// Missing reason & detail rejected
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/reports", userToken, map[string]any{
		"category": "feedback",
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// 4. Push token register (upsert) and delete
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/push-tokens", userToken, map[string]any{
		"device_id": "dev-1",
		"platform":  "ios",
		"provider":  "apns",
		"token":     "apns-token-v1",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/push-tokens", userToken, map[string]any{
		"device_id": "dev-1",
		"platform":  "ios",
		"provider":  "apns",
		"token":     "apns-token-v2",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var pushTokens []model.ClientPushToken
	require.NoError(t, model.DB.Where("user_id = ?", regular.Id).Find(&pushTokens).Error)
	require.Len(t, pushTokens, 1)
	assert.Equal(t, "apns-token-v2", pushTokens[0].Token)

	rec = doClientV1JSON(t, engine, http.MethodDelete, "/api/v1/push-tokens?device_id=dev-1&platform=ios", userToken, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NoError(t, model.DB.Where("user_id = ?", regular.Id).Find(&pushTokens).Error)
	assert.Empty(t, pushTokens)

	// Routing is constrained by the signed-in account, even for administrator accounts.
	route := "pr_" + strings.Repeat("a", 32)
	token := strings.Repeat("a", 64)
	registration := map[string]any{"device_id": route, "platform": "ios", "provider": "apns", "token": token}
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/push-tokens", userToken, registration)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), token)
	statusURL := "/api/v1/push-tokens/" + route + "/ios"
	rec = doClientV1JSON(t, engine, http.MethodGet, statusURL, userToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"registered":true`)
	assert.NotContains(t, rec.Body.String(), token)
	rec = doClientV1JSON(t, engine, http.MethodGet, statusURL, rootToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"registered":false`)
	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/push-tokens/not-a-route/ios", userToken, nil)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	alert := map[string]any{"device_id": route, "platform": "ios", "language": "zh", "session_id": strings.Repeat("b", 24), "kind": "waiting"}
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/remote-alerts", "", alert)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/remote-alerts", rootToken, alert)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	alert["session_id"] = "/home/project/report"
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/remote-alerts", userToken, alert)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	alert["session_id"] = ""
	alert["kind"] = "arbitrary"
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/remote-alerts", userToken, alert)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	rec = doClientV1JSON(t, engine, http.MethodDelete, "/api/v1/push-tokens?device_id="+route+"&platform=ios", userToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	alert["kind"] = "approval"
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/remote-alerts", userToken, alert)
	assert.Equal(t, http.StatusNotFound, rec.Code)

	// 5. Account deletion guards: wrong confirm, wrong password, root forbidden
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/users/me/delete", userToken, map[string]any{
		"password": "UserPass123!",
		"confirm":  "NO",
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/users/me/delete", userToken, map[string]any{
		"password": "WrongPassword!",
		"confirm":  "DELETE",
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/users/me/delete", rootToken, map[string]any{
		"password": "UserPass123!",
		"confirm":  "DELETE",
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Create a cloud chat & message for regular user to verify purge
	conv := &model.ClientCloudConversation{
		Id:     model.NewClientCloudID("conv"),
		UserId: regular.Id,
		Title:  "to delete",
	}
	require.NoError(t, model.DB.Create(conv).Error)
	msg := &model.ClientCloudMessage{
		Id:             model.NewClientCloudID("msg"),
		ConversationId: conv.Id,
		UserId:         regular.Id,
		Role:           "user",
		Content:        "hello",
	}
	require.NoError(t, model.DB.Create(msg).Error)

	space, err := model.CreateClientCloudWorkspace(regular.Id, "Personal", "Shared context")
	require.NoError(t, err)
	_, err = model.CreateClientCloudWorkspaceFile(regular.Id, space.Id, "plan.md", "Private draft", "")
	require.NoError(t, err)

	// 6. Successful deletion purges mobile data and invalidates /users/me
	rec = doClientV1JSON(t, engine, http.MethodPost, "/api/v1/users/me/delete", userToken, map[string]any{
		"password": "UserPass123!",
		"confirm":  "DELETE",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var convCount, msgCount, memCount, workspaceCount int64
	require.NoError(t, model.DB.Model(&model.ClientCloudWorkspace{}).Where("user_id = ?", regular.Id).Count(&workspaceCount).Error)
	assert.Zero(t, workspaceCount)
	var fileCount int64
	require.NoError(t, model.DB.Model(&model.ClientCloudWorkspaceFile{}).Where("user_id = ?", regular.Id).Count(&fileCount).Error)
	assert.Zero(t, fileCount)
	require.NoError(t, model.DB.Model(&model.ClientCloudConversation{}).Where("user_id = ?", regular.Id).Count(&convCount).Error)
	require.NoError(t, model.DB.Model(&model.ClientCloudMessage{}).Where("user_id = ?", regular.Id).Count(&msgCount).Error)
	require.NoError(t, model.DB.Model(&model.ClientCloudMemory{}).Where("user_id = ?", regular.Id).Count(&memCount).Error)
	assert.Equal(t, int64(0), convCount)
	assert.Equal(t, int64(0), msgCount)
	assert.Equal(t, int64(0), memCount)

	rec = doClientV1JSON(t, engine, http.MethodGet, "/api/v1/users/me", userToken, nil)
	assert.NotEqual(t, http.StatusOK, rec.Code)
}

func TestClientV1CloudSchedulePushContract(t *testing.T) {
	engine, owner, other := setupCloudAgentTestEnv(t)
	previous := service.ClientV1Push
	service.ClientV1Push = func() *service.ClientV1PushService { return &service.ClientV1PushService{} }
	t.Cleanup(func() { service.ClientV1Push = previous })
	const prefix = "/api/v1/cloud-schedule-push/"
	route := "sp_" + strings.Repeat("a", 32)
	endpoint := prefix + route + "/ios"
	response := func(method, path string, params map[string]any) *httptest.ResponseRecorder {
		return doClientV1JSON(t, engine, method, path, owner, params)
	}
	assert.Equal(t, 401, doClientV1JSON(t, engine, http.MethodGet, endpoint, "", nil).Code)
	unavailable := response(http.MethodGet, endpoint, nil)
	require.Equal(t, http.StatusOK, unavailable.Code)
	assert.Contains(t, unavailable.Body.String(), `"registered":false`)
	assert.Contains(t, unavailable.Body.String(), `"delivery_enabled":false`)
	for _, invalid := range []string{prefix + "pr_" + strings.Repeat("a", 32) + "/ios", prefix + route + "/mac", prefix + "bad/android"} {
		assert.Equal(t, 400, response(http.MethodGet, invalid, nil).Code)
	}
	for _, invalid := range []map[string]any{
		{"token": "too-short", "language": "en"}, {"token": strings.Repeat("a", 64), "language": "wrong"},
	} {
		assert.Equal(t, 400, response(http.MethodPut, endpoint, invalid).Code)
	}
	for _, invalid := range []string{"", "space in value", strings.Repeat("x", 513), "\x00"} {
		assert.Equal(t, 400, response(http.MethodPut, prefix+route+"/android", map[string]any{"token": invalid, "language": "zh"}).Code)
	}
	token := strings.Repeat("a", 64)
	rejected := response(http.MethodPut, endpoint, map[string]any{"token": token, "language": "zh"})
	assert.Equal(t, http.StatusServiceUnavailable, rejected.Code)
	assert.NotContains(t, rejected.Body.String(), token)
	assert.Contains(t, response(http.MethodGet, endpoint, nil).Body.String(), `"registered":false`)

	// Operators can disable delivery without stranding existing registrations.
	var user model.User
	require.NoError(t, model.DB.Select("id").Where("username = ?", "agent_user_a").First(&user).Error)
	require.NoError(t, model.RegisterClientCloudSchedulePush(&model.ClientCloudSchedulePush{
		UserId: user.Id, Platform: "ios", Language: "en", Route: route, Token: token,
	}))
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		foreign := doClientV1JSON(t, engine, method, endpoint, other, nil)
		require.Equal(t, http.StatusOK, foreign.Code)
		assert.Contains(t, foreign.Body.String(), `"registered":false`)
	}
	status := response(http.MethodGet, endpoint, nil)
	require.Equal(t, http.StatusOK, status.Code)
	assert.Contains(t, status.Body.String(), `"registered":true`)
	assert.Contains(t, status.Body.String(), `"delivery_enabled":false`)
	assert.NotContains(t, status.Body.String(), token)
	assert.Equal(t, http.StatusOK, response(http.MethodDelete, endpoint, nil).Code)
	assert.Contains(t, response(http.MethodGet, endpoint, nil).Body.String(), `"registered":false`)
	assert.Equal(t, http.StatusOK, response(http.MethodDelete, endpoint, nil).Code)
	assert.Equal(t, 400, response(http.MethodPost, "/api/v1/remote-alerts", map[string]any{"device_id": route, "kind": "schedule_completed", "platform": "ios", "language": "en"}).Code)
}
