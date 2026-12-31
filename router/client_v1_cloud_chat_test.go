package router

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func setupCloudChatTestEnv(t *testing.T) (*gin.Engine, string, string) {
	t.Helper()
	service.DefaultClientV1RemoteDeviceHub = service.NewClientV1RemoteDeviceHub()
	engine := setupClientV1TestEngine(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ClientCloudConversation{}, &model.ClientCloudMessage{}))
	tokenA, _ := registerClientV1User(t, engine, "cloud_user_a", "Pass123456!")
	tokenB, _ := registerClientV1User(t, engine, "cloud_user_b", "Pass123456!")
	return engine, tokenA, tokenB
}

func doAuthedJSON(engine *gin.Engine, method, path, token string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func TestClientV1CloudChatCRUDAndIsolation(t *testing.T) {
	engine, tokenA, tokenB := setupCloudChatTestEnv(t)

	// Unauthenticated request rejected
	require.Equal(t, http.StatusUnauthorized, doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-chats", "", nil).Code)

	// User A creates conversation with empty title
	w := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats", tokenA, map[string]any{
		"model": "gpt-4o-mini",
	})
	require.Equal(t, http.StatusOK, w.Code)
	var createResp struct {
		Data model.ClientCloudConversation `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &createResp))
	convID := createResp.Data.Id
	require.NotEmpty(t, convID)

	// Append user + assistant messages -> auto-title from first user message
	w = doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats/"+convID+"/messages", tokenA, map[string]any{
		"messages": []map[string]any{
			{"role": "user", "content": "Hello MouliMouli cloud chat!"},
			{"role": "assistant", "content": "Hi! How can I help today?", "reasoning": "Friendly greeting", "model": "gpt-4o-mini"},
		},
	})
	require.Equal(t, http.StatusOK, w.Code)
	var appendResp struct {
		Data struct {
			Conversation model.ClientCloudConversation `json:"conversation"`
			Messages     []model.ClientCloudMessage    `json:"messages"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &appendResp))
	require.Equal(t, "Hello MouliMouli cloud chat!", appendResp.Data.Conversation.Title)
	require.Equal(t, 2, appendResp.Data.Conversation.MessageCount)
	require.Len(t, appendResp.Data.Messages, 2)

	// User B cannot read, update, append, or delete User A's conversation
	require.Equal(t, http.StatusNotFound, doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-chats/"+convID, tokenB, nil).Code)
	require.Equal(t, http.StatusNotFound, doAuthedJSON(engine, http.MethodPatch, "/api/v1/cloud-chats/"+convID, tokenB, map[string]any{"title": "hacked"}).Code)
	require.Equal(t, http.StatusNotFound, doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats/"+convID+"/messages", tokenB, map[string]any{"messages": []map[string]any{{"role": "user", "content": "x"}}}).Code)
	require.Equal(t, http.StatusNotFound, doAuthedJSON(engine, http.MethodDelete, "/api/v1/cloud-chats/"+convID, tokenB, nil).Code)

	// User A updates title and pinned state
	w = doAuthedJSON(engine, http.MethodPatch, "/api/v1/cloud-chats/"+convID, tokenA, map[string]any{
		"title":  "Pinned Chat",
		"pinned": true,
	})
	require.Equal(t, http.StatusOK, w.Code)

	// List returns pinned chat for User A and empty for User B
	wA := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-chats", tokenA, nil)
	require.Equal(t, http.StatusOK, wA.Code)
	var listA struct {
		Data struct {
			Conversations []model.ClientCloudConversation `json:"conversations"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wA.Body.Bytes(), &listA))
	require.Len(t, listA.Data.Conversations, 1)
	require.True(t, listA.Data.Conversations[0].Pinned)
	require.Equal(t, "Pinned Chat", listA.Data.Conversations[0].Title)

	// Delete succeeds for User A
	require.Equal(t, http.StatusOK, doAuthedJSON(engine, http.MethodDelete, "/api/v1/cloud-chats/"+convID, tokenA, nil).Code)
	require.Equal(t, http.StatusNotFound, doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-chats/"+convID, tokenA, nil).Code)
}

func TestClientV1RemoteDevicesDiscoveryAndPairIsolation(t *testing.T) {
	engine, tokenA, tokenB := setupCloudChatTestEnv(t)

	// Unauthenticated rejected
	require.Equal(t, http.StatusUnauthorized, doAuthedJSON(engine, http.MethodGet, "/api/v1/remote-devices", "", nil).Code)

	// User A desktop sends heartbeat
	w := doAuthedJSON(engine, http.MethodPut, "/api/v1/remote-devices/heartbeat", tokenA, map[string]any{
		"device_id":            "mac-a-1",
		"device_name":          "MacBook Pro",
		"os_label":             "macOS 15",
		"desktop_identity_key": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"lan_endpoints":        []string{"192.168.1.10:43117"},
		"relay_base_url":       "wss://api.moulimouli.com/remote-relay",
		"running_sessions":     2,
	})
	require.Equal(t, http.StatusOK, w.Code)

	// User B cannot see User A's desktop or request pairing
	wB := doAuthedJSON(engine, http.MethodGet, "/api/v1/remote-devices", tokenB, nil)
	require.Equal(t, http.StatusOK, wB.Code)
	var listB struct {
		Data struct {
			Devices []service.ClientV1OnlineDesktop `json:"devices"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wB.Body.Bytes(), &listB))
	require.Empty(t, listB.Data.Devices)
	require.Equal(t, http.StatusNotFound, doAuthedJSON(engine, http.MethodPost, "/api/v1/remote-devices/mac-a-1/pair-request", tokenB, map[string]any{
		"mobile_device_id":   "mob-b-1",
		"mobile_device_name": "Evil Phone",
	}).Code)

	// User A sees desktop and creates pair request
	wReq := doAuthedJSON(engine, http.MethodPost, "/api/v1/remote-devices/mac-a-1/pair-request", tokenA, map[string]any{
		"mobile_device_id":    "mob-a-1",
		"mobile_device_name":  "Mouli Phone",
		"mobile_identity_key": "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB",
	})
	require.Equal(t, http.StatusOK, wReq.Code)
	var reqResp struct {
		Data service.ClientV1PairRequest `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wReq.Body.Bytes(), &reqResp))
	reqID := reqResp.Data.RequestID
	require.Equal(t, "pending", reqResp.Data.Status)

	// User B cannot inspect or resolve User A's pair request
	require.Equal(t, http.StatusNotFound, doAuthedJSON(engine, http.MethodGet, "/api/v1/remote-devices/pair-requests/"+reqID, tokenB, nil).Code)
	require.Equal(t, http.StatusNotFound, doAuthedJSON(engine, http.MethodPost, "/api/v1/remote-devices/pair-requests/"+reqID+"/resolve", tokenB, map[string]any{
		"approved":   true,
		"invite_uri": "astravia://pair?v=2",
	}).Code)

	// User A approves request -> approved with invite_uri; second resolve -> 409
	wRes := doAuthedJSON(engine, http.MethodPost, "/api/v1/remote-devices/pair-requests/"+reqID+"/resolve", tokenA, map[string]any{
		"approved":   true,
		"invite_uri": "astravia://pair?v=2&id=test",
	})
	require.Equal(t, http.StatusOK, wRes.Code)
	require.Equal(t, http.StatusConflict, doAuthedJSON(engine, http.MethodPost, "/api/v1/remote-devices/pair-requests/"+reqID+"/resolve", tokenA, map[string]any{
		"approved": false,
	}).Code)

	// User A polls request -> gets approved invite_uri
	wPoll := doAuthedJSON(engine, http.MethodGet, "/api/v1/remote-devices/pair-requests/"+reqID, tokenA, nil)
	require.Equal(t, http.StatusOK, wPoll.Code)
	var pollResp struct {
		Data service.ClientV1PairRequest `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wPoll.Body.Bytes(), &pollResp))
	require.Equal(t, "approved", pollResp.Data.Status)
	require.Equal(t, "astravia://pair?v=2&id=test", pollResp.Data.InviteURI)

	// User A removes desktop
	require.Equal(t, http.StatusOK, doAuthedJSON(engine, http.MethodDelete, "/api/v1/remote-devices/mac-a-1", tokenA, nil).Code)
}

func TestClientV1CloudChatSearchAttachmentsAndTruncate(t *testing.T) {
	engine, tokenA, tokenB := setupCloudChatTestEnv(t)

	// Create two conversations for search filtering
	w1 := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats", tokenA, map[string]any{
		"title": "Kotlin Coroutines Guide",
		"model": "gpt-4o-mini",
	})
	require.Equal(t, http.StatusOK, w1.Code)
	var c1 struct {
		Data model.ClientCloudConversation `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w1.Body.Bytes(), &c1))

	w2 := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats", tokenA, map[string]any{
		"title": "Weekly Report",
		"model": "gpt-4o-mini",
	})
	require.Equal(t, http.StatusOK, w2.Code)

	// Search with ?q= matches only the Kotlin conversation
	wSearch := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-chats?q=kotlin", tokenA, nil)
	require.Equal(t, http.StatusOK, wSearch.Code)
	var listResp struct {
		Data struct {
			Conversations []model.ClientCloudConversation `json:"conversations"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wSearch.Body.Bytes(), &listResp))
	require.Len(t, listResp.Data.Conversations, 1)
	require.Equal(t, c1.Data.Id, listResp.Data.Conversations[0].Id)

	// Append two turns including image + text attachments
	wApp := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats/"+c1.Data.Id+"/messages", tokenA, map[string]any{
		"messages": []map[string]any{
			{
				"id":      "msg-1",
				"role":    "user",
				"content": "Inspect this image and file",
				"attachments": []map[string]any{
					{"kind": "image", "name": "shot.png", "mime_type": "image/png", "data_url": "data:image/png;base64,iVBORw0KGgo="},
					{"kind": "file", "name": "notes.txt", "mime_type": "text/plain", "text_content": "hello world"},
				},
			},
			{"id": "msg-2", "role": "assistant", "content": "First answer"},
			{"id": "msg-3", "role": "user", "content": "Follow up"},
			{"id": "msg-4", "role": "assistant", "content": "Second answer"},
		},
	})
	require.Equal(t, http.StatusOK, wApp.Code)

	// GET returns persisted attachments array
	wGet := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-chats/"+c1.Data.Id, tokenA, nil)
	require.Equal(t, http.StatusOK, wGet.Code)
	var getResp struct {
		Data struct {
			Messages []struct {
				ID          string `json:"id"`
				Attachments []struct {
					Kind        string `json:"kind"`
					Name        string `json:"name"`
					MimeType    string `json:"mime_type"`
					DataURL     string `json:"data_url"`
					TextContent string `json:"text_content"`
				} `json:"attachments"`
			} `json:"messages"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wGet.Body.Bytes(), &getResp))
	require.Len(t, getResp.Data.Messages, 4)
	require.Len(t, getResp.Data.Messages[0].Attachments, 2)
	require.Equal(t, "shot.png", getResp.Data.Messages[0].Attachments[0].Name)
	require.Equal(t, "hello world", getResp.Data.Messages[0].Attachments[1].TextContent)

	// Forking before msg-3 preserves the source conversation and copies only its prefix.
	wFork := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats/"+c1.Data.Id+"/fork", tokenA, map[string]any{
		"from_message_id": "msg-3",
	})
	require.Equal(t, http.StatusOK, wFork.Code)
	var forkResp struct {
		Data struct {
			Conversation model.ClientCloudConversation `json:"conversation"`
			Messages     []model.ClientCloudMessage    `json:"messages"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(wFork.Body.Bytes(), &forkResp))
	require.NotEmpty(t, forkResp.Data.Conversation.Id)
	require.NotEqual(t, c1.Data.Id, forkResp.Data.Conversation.Id)
	require.Equal(t, 2, forkResp.Data.Conversation.MessageCount)
	require.Len(t, forkResp.Data.Messages, 2)
	require.NotEqual(t, "msg-1", forkResp.Data.Messages[0].Id)
	require.NotEqual(t, "msg-2", forkResp.Data.Messages[1].Id)
	require.Equal(t, "First answer", forkResp.Data.Messages[1].Content)
	// Even a resend in the same millisecond as the fork must sort after the prefix.
	require.Less(t, forkResp.Data.Messages[1].CreatedAt, forkResp.Data.Conversation.CreatedAt)
	branchPath := "/api/v1/cloud-chats/" + forkResp.Data.Conversation.Id
	require.Equal(t, http.StatusOK, doAuthedJSON(engine, http.MethodPost, branchPath+"/messages", tokenA, map[string]any{
		"messages": []map[string]any{{"role": "user", "content": "Edited follow up"}},
	}).Code)
	branch := doAuthedJSON(engine, http.MethodGet, branchPath, tokenA, nil)
	require.Equal(t, http.StatusOK, branch.Code)
	require.NoError(t, common.Unmarshal(branch.Body.Bytes(), &forkResp))
	require.Len(t, forkResp.Data.Messages, 3)
	require.Equal(t, "First answer", forkResp.Data.Messages[1].Content)
	require.Equal(t, "Edited follow up", forkResp.Data.Messages[2].Content)

	// The original remains complete and another user cannot fork it.
	require.Equal(t, http.StatusNotFound, doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats/"+c1.Data.Id+"/fork", tokenB, map[string]any{
		"from_message_id": "msg-3",
	}).Code)
	wSource := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-chats/"+c1.Data.Id, tokenA, nil)
	require.Equal(t, http.StatusOK, wSource.Code)
	var sourceResp struct {
		Data struct {
			Messages []model.ClientCloudMessage `json:"messages"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(wSource.Body.Bytes(), &sourceResp))
	require.Len(t, sourceResp.Data.Messages, 4)

	// Cross-user truncate rejected with 404
	require.Equal(t, http.StatusNotFound, doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats/"+c1.Data.Id+"/truncate", tokenB, map[string]any{
		"from_message_id": "msg-3",
	}).Code)

	// User A truncates from msg-3 -> msg-1 and msg-2 remain, message_count=2
	wTrunc := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats/"+c1.Data.Id+"/truncate", tokenA, map[string]any{
		"from_message_id": "msg-3",
	})
	require.Equal(t, http.StatusOK, wTrunc.Code)
	var truncResp struct {
		Data struct {
			Conversation model.ClientCloudConversation `json:"conversation"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wTrunc.Body.Bytes(), &truncResp))
	require.Equal(t, 2, truncResp.Data.Conversation.MessageCount)
	require.Equal(t, "First answer", truncResp.Data.Conversation.LastMessagePreview)

	wAfter := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-chats/"+c1.Data.Id, tokenA, nil)
	require.Equal(t, http.StatusOK, wAfter.Code)
	var afterResp struct {
		Data struct {
			Messages []model.ClientCloudMessage `json:"messages"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wAfter.Body.Bytes(), &afterResp))
	require.Len(t, afterResp.Data.Messages, 2)
	require.Equal(t, "msg-2", afterResp.Data.Messages[1].Id)
}
