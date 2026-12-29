package router

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeAgentBackend struct {
	imageCalls       int
	editImageCalls   int
	videoSubmits     int
	videoPolls       int
	searchCalls      int
	savedAssets      []savedFakeAsset
	chatRounds       int
	failToolsWith400 bool
	completionFn     func(round int, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error)
}

type savedFakeAsset struct {
	UserID   int
	ConvID   string
	Kind     string
	Name     string
	MimeType string
	Data     []byte
}

func (f *fakeAgentBackend) ChatCompletion(ctx context.Context, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
	f.chatRounds++
	if f.failToolsWith400 && len(req.Tools) > 0 {
		return nil, &service.ClientV1AgentHTTPError{StatusCode: http.StatusBadRequest, Message: "model does not support tools"}
	}
	if f.completionFn != nil {
		return f.completionFn(f.chatRounds, req)
	}
	if req.OnText != nil {
		req.OnText("Hello from fallback!")
	}
	return &service.ClientV1AgentCompletionResult{Content: "Hello from fallback!", FinishReason: "stop"}, nil
}

func (f *fakeAgentBackend) GenerateImage(ctx context.Context, modelName, prompt, size string) ([]byte, string, error) {
	f.imageCalls++
	return []byte("PNGDATA"), "image/png", nil
}

func (f *fakeAgentBackend) EditImage(ctx context.Context, modelName, prompt string, imageBytes []byte, imageMime, size string) ([]byte, string, error) {
	f.editImageCalls++
	return []byte("EDITEDPNG"), "image/png", nil
}

func (f *fakeAgentBackend) SubmitVideo(ctx context.Context, modelName, prompt, aspectRatio string, durationSec int, refImageBytes []byte, refImageMime, refImageURL string) (string, string, error) {
	f.videoSubmits++
	return "vtask_1", "openai", nil
}

func (f *fakeAgentBackend) PollVideo(ctx context.Context, taskID, protocol string) (*service.ClientV1VideoPollResult, error) {
	f.videoPolls++
	if f.videoPolls == 1 {
		return &service.ClientV1VideoPollResult{Status: "in_progress", Progress: 0.4}, nil
	}
	return &service.ClientV1VideoPollResult{Status: "succeeded", Progress: 1.0, VideoBytes: []byte("0123456789MP4DATA"), MimeType: "video/mp4"}, nil
}

func (f *fakeAgentBackend) WebSearch(ctx context.Context, query string, maxResults int) ([]service.ClientV1WebSearchResult, error) {
	f.searchCalls++
	return []service.ClientV1WebSearchResult{
		{Title: "MouliMouli Docs", URL: "https://moulimouli.com", Snippet: "Multimodal AI assistant"},
	}, nil
}

func (f *fakeAgentBackend) WebFetch(ctx context.Context, rawURL string) (string, string, error) {
	return service.DefaultClientV1WebFetch(ctx, rawURL)
}

func (f *fakeAgentBackend) SaveAsset(userID int, convID, kind, name, mimeType string, data []byte, meta map[string]any) (string, string, error) {
	f.savedAssets = append(f.savedAssets, savedFakeAsset{
		UserID: userID, ConvID: convID, Kind: kind, Name: name, MimeType: mimeType, Data: data,
	})
	id := "casset_fake_" + kind
	return id, controller.BuildClientV1CloudAssetURL("https://api.example.com", userID, id), nil
}

func (f *fakeAgentBackend) LoadUserAsset(userID int, assetID string) ([]byte, string, error) {
	return []byte("REFIMG"), "image/png", nil
}

func (f *fakeAgentBackend) SignAssetURL(userID int, assetID string) string {
	return controller.BuildClientV1CloudAssetURL("https://api.example.com", userID, assetID)
}

func (f *fakeAgentBackend) BuildDocument(ctx context.Context, req service.ClientV1DocumentRequest) (*service.ClientV1DocumentOutput, error) {
	return service.ExecuteClientV1DocumentSandbox(ctx, req)
}

func (f *fakeAgentBackend) ListCatalogModels(userID int) ([]string, []string) {
	return []string{"flux-1"}, []string{"sora-2"}
}

func setupCloudAgentTestEnv(t *testing.T) (*gin.Engine, string, string) {
	t.Helper()
	t.Setenv("CLIENT_V1_ASSET_DIR", t.TempDir())
	service.DefaultClientV1RemoteDeviceHub = service.NewClientV1RemoteDeviceHub()
	engine := setupClientV1TestEngine(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ClientCloudConversation{}, &model.ClientCloudMessage{}, &model.ClientCloudAsset{}))
	tokenA, _ := registerClientV1User(t, engine, "agent_user_a", "Pass123456!")
	tokenB, _ := registerClientV1User(t, engine, "agent_user_b", "Pass123456!")
	t.Cleanup(func() {
		controller.ClientV1CloudAgentBackendFactory = nil
	})
	return engine, tokenA, tokenB
}

func TestClientV1CloudAssetsIsolationTicketAndRange(t *testing.T) {
	engine, tokenA, tokenB := setupCloudAgentTestEnv(t)

	// Upload video asset as User A
	payload := []byte("0123456789ABCDEF")
	w := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-assets", tokenA, map[string]any{
		"kind":        "video",
		"name":        "clip.mp4",
		"mime_type":   "video/mp4",
		"data_base64": base64.StdEncoding.EncodeToString(payload),
	})
	require.Equal(t, http.StatusOK, w.Code)
	var uploadResp struct {
		Data struct {
			ID       string `json:"id"`
			AssetURL string `json:"asset_url"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &uploadResp))
	require.NotEmpty(t, uploadResp.Data.ID)
	require.Contains(t, uploadResp.Data.AssetURL, "ticket=")

	// User B cannot mint ticket or read User A's asset with Bearer token
	require.Equal(t, http.StatusNotFound, doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-assets/"+uploadResp.Data.ID+"/ticket", tokenB, nil).Code)
	reqB := httptest.NewRequest(http.MethodGet, "/api/v1/cloud-assets/"+uploadResp.Data.ID+"/content", nil)
	reqB.Header.Set("Authorization", "Bearer "+tokenB)
	wB := httptest.NewRecorder()
	engine.ServeHTTP(wB, reqB)
	require.Equal(t, http.StatusNotFound, wB.Code)

	// Ticket URL works without Bearer header and supports HTTP Range
	idx := strings.Index(uploadResp.Data.AssetURL, "/api/v1/")
	require.GreaterOrEqual(t, idx, 0)
	relURL := uploadResp.Data.AssetURL[idx:]
	reqRange := httptest.NewRequest(http.MethodGet, relURL, nil)
	reqRange.Header.Set("Range", "bytes=2-7")
	wRange := httptest.NewRecorder()
	engine.ServeHTTP(wRange, reqRange)
	require.Equal(t, http.StatusPartialContent, wRange.Code)
	require.Equal(t, "234567", wRange.Body.String())

	// Persist message referencing asset_id and tool_calls; GET refreshes signed asset_url
	wConv := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats", tokenA, map[string]any{"model": "gpt-4o"})
	require.Equal(t, http.StatusOK, wConv.Code)
	var convResp struct {
		Data model.ClientCloudConversation `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wConv.Body.Bytes(), &convResp))
	wApp := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats/"+convResp.Data.Id+"/messages", tokenA, map[string]any{
		"messages": []map[string]any{
			{
				"role":    "assistant",
				"content": "Here is your video",
				"attachments": []map[string]any{
					{"kind": "video", "name": "clip.mp4", "mime_type": "video/mp4", "asset_id": uploadResp.Data.ID, "status": "succeeded"},
				},
				"tool_calls": []map[string]any{
					{"id": "tc1", "name": "generate_video", "status": "succeeded", "summary": "Done", "progress": 1.0},
				},
			},
		},
	})
	require.Equal(t, http.StatusOK, wApp.Code)

	wGet := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-chats/"+convResp.Data.Id, tokenA, nil)
	require.Equal(t, http.StatusOK, wGet.Code)
	require.Contains(t, wGet.Body.String(), "ticket=")
	require.Contains(t, wGet.Body.String(), "generate_video")
}

func TestClientV1WebFetchSSRFBlocked(t *testing.T) {
	ctx := context.Background()
	blocked := []string{
		"http://127.0.0.1:8080/secret",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/admin",
		"http://192.168.1.5/",
		"file:///etc/passwd",
		"http://localhost:3000/api/v1/info",
	}
	for _, raw := range blocked {
		_, err := service.ValidateClientV1FetchURL(ctx, raw)
		require.Error(t, err, "expected SSRF block for %s", raw)
	}
}

func TestClientV1CloudAgentModesAndFallback(t *testing.T) {
	fake := &fakeAgentBackend{}
	var events []string
	emit := func(ev service.ClientV1AgentEvent) {
		events = append(events, ev.Event)
	}

	// 1. Direct image generation
	events = nil
	err := service.RunClientV1CloudAgent(context.Background(), fake, service.ClientV1AgentRequest{
		UserID:   1,
		Mode:     "image",
		Messages: []service.ClientV1AgentMessage{{Role: "user", Content: "Draw a cat"}},
	}, emit)
	require.NoError(t, err)
	require.Equal(t, 1, fake.imageCalls)
	require.Equal(t, 0, fake.editImageCalls)
	require.Contains(t, events, "artifact")
	require.Contains(t, events, "done")

	// 2. Direct image edit when reference image is attached
	events = nil
	err = service.RunClientV1CloudAgent(context.Background(), fake, service.ClientV1AgentRequest{
		UserID: 1,
		Mode:   "image",
		Messages: []service.ClientV1AgentMessage{{
			Role:    "user",
			Content: "Make it cyber style",
			Attachments: []service.ClientV1AgentAttachment{
				{Kind: "image", Name: "ref.png", MimeType: "image/png", DataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("IMG"))},
			},
		}},
	}, emit)
	require.NoError(t, err)
	require.Equal(t, 1, fake.editImageCalls)

	// 3. Direct video mode with async progress poll
	events = nil
	err = service.RunClientV1CloudAgent(context.Background(), fake, service.ClientV1AgentRequest{
		UserID:          1,
		Mode:            "video",
		PollInterval:    time.Millisecond,
		MaxPollDuration: time.Second,
		Messages:        []service.ClientV1AgentMessage{{Role: "user", Content: "Ocean waves"}},
	}, emit)
	require.NoError(t, err)
	require.Equal(t, 1, fake.videoSubmits)
	require.Equal(t, 2, fake.videoPolls)
	require.Contains(t, events, "tool_progress")
	require.Contains(t, events, "artifact")
	require.Contains(t, events, "done")

	// 4. Multi-tool agent loop: web_search + generate_image + render_artifact
	events = nil
	fake.completionFn = func(round int, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
		if round == 1 {
			return &service.ClientV1AgentCompletionResult{
				ToolCalls: []service.ClientV1AgentToolCall{
					{ID: "c1", Name: "web_search", Arguments: `{"query":"moulimouli"}`},
					{ID: "c2", Name: "generate_image", Arguments: `{"prompt":"clean cover"}`},
					{ID: "c3", Name: "render_artifact", Arguments: `{"artifact_type":"slides","title":"Demo Deck","content":"<section>Slide 1</section>"}`},
				},
			}, nil
		}
		if req.OnText != nil {
			req.OnText("All done!")
		}
		return &service.ClientV1AgentCompletionResult{Content: "All done!", FinishReason: "stop"}, nil
	}
	err = service.RunClientV1CloudAgent(context.Background(), fake, service.ClientV1AgentRequest{
		UserID:   1,
		Mode:     "agent",
		Model:    "gpt-4o",
		Messages: []service.ClientV1AgentMessage{{Role: "user", Content: "Research, illustrate, and build slides"}},
	}, emit)
	require.NoError(t, err)
	require.Equal(t, 1, fake.searchCalls)
	require.Equal(t, 2, fake.imageCalls)
	require.Contains(t, events, "text")
	require.Contains(t, events, "artifact")
	require.Contains(t, events, "done")

	// 5. Unsupported tools 400 fallback
	events = nil
	fake.failToolsWith400 = true
	fake.completionFn = nil
	err = service.RunClientV1CloudAgent(context.Background(), fake, service.ClientV1AgentRequest{
		UserID:   1,
		Mode:     "agent",
		Model:    "legacy-chat",
		Messages: []service.ClientV1AgentMessage{{Role: "user", Content: "Hi"}},
	}, emit)
	require.NoError(t, err)
	require.Contains(t, events, "text")
	require.Contains(t, events, "done")
}

func TestClientV1CloudAgentSSEEndpointAndPoll(t *testing.T) {
	engine, tokenA, _ := setupCloudAgentTestEnv(t)
	fake := &fakeAgentBackend{}
	controller.ClientV1CloudAgentBackendFactory = func(c *gin.Context, jwt, origin string) service.ClientV1AgentBackend {
		return fake
	}

	w := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-agent/runs", tokenA, map[string]any{
		"mode":     "image",
		"messages": []map[string]any{{"role": "user", "content": "A mountain sunrise"}},
	})
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Header().Get("Content-Type"), "text/event-stream")
	body := w.Body.String()
	require.Contains(t, body, "event: tool_call")
	require.Contains(t, body, "event: artifact")
	require.Contains(t, body, "event: done")

	// Poll endpoint: 1st call returns running, 2nd returns succeeded with attachment
	w1 := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-agent/media-tasks/vtask_1?protocol=openai", tokenA, nil)
	require.Equal(t, http.StatusOK, w1.Code)
	require.Contains(t, w1.Body.String(), `"status":"running"`)

	w2 := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-agent/media-tasks/vtask_1?protocol=openai", tokenA, nil)
	require.Equal(t, http.StatusOK, w2.Code)
	require.Contains(t, w2.Body.String(), `"status":"succeeded"`)
	require.Contains(t, w2.Body.String(), `"asset_url"`)
}

func TestClientV1CloudAgentSlidesPPTXAndMockS3(t *testing.T) {
	var storedKey string
	mockS3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			storedKey = r.URL.Path
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.presentationml.presentation")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("PK\x03\x04MOCKPPTX"))
		}
	}))
	defer mockS3.Close()

	t.Setenv("CLIENT_V1_S3_ENDPOINT", mockS3.URL)
	t.Setenv("CLIENT_V1_S3_BUCKET", "test-bucket")
	t.Setenv("CLIENT_V1_S3_ACCESS_KEY", "ak")
	t.Setenv("CLIENT_V1_S3_SECRET_KEY", "sk")
	t.Setenv("CLIENT_V1_S3_REGION", "cn-nb2")

	engine, tokenA, _ := setupCloudAgentTestEnv(t)

	// Upload asset through HTTP -> goes to mock S3
	wUp := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-assets", tokenA, map[string]any{
		"kind":        "pptx",
		"name":        "deck.pptx",
		"mime_type":   "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		"data_base64": base64.StdEncoding.EncodeToString([]byte("PK\x03\x04MOCKPPTX")),
	})
	require.Equal(t, http.StatusOK, wUp.Code)
	require.Contains(t, storedKey, "/test-bucket/cloud-assets/")

	// Run agent in slides mode calling create_pptx
	fake := &fakeAgentBackend{
		completionFn: func(round int, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
			if round == 1 {
				return &service.ClientV1AgentCompletionResult{
					ToolCalls: []service.ClientV1AgentToolCall{
						{
							ID:        "tc_ppt",
							Name:      "create_pptx",
							Arguments: `{"title":"Product Roadmap","theme":"corporate_blue","slides":[{"title":"Goals","bullets":["Ship Phase 2","Connect S3"]}]}`,
						},
					},
				}, nil
			}
			if req.OnText != nil {
				req.OnText("Your PPTX is ready.")
			}
			return &service.ClientV1AgentCompletionResult{Content: "Your PPTX is ready.", FinishReason: "stop"}, nil
		},
	}
	controller.ClientV1CloudAgentBackendFactory = func(c *gin.Context, jwt, origin string) service.ClientV1AgentBackend {
		return fake
	}
	wRun := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-agent/runs", tokenA, map[string]any{
		"mode":     "slides",
		"model":    "gpt-4o",
		"messages": []map[string]any{{"role": "user", "content": "Make a roadmap PPT"}},
	})
	require.Equal(t, http.StatusOK, wRun.Code)
	body := wRun.Body.String()
	require.Contains(t, body, `"kind":"pptx"`)
	require.Contains(t, body, `"page_count":2`)
	require.Contains(t, body, `"preview_url"`)
}

func TestClientV1CloudAgentInProcessImagePollAndContentThroughRealRouter(t *testing.T) {
	engine, tokenA, _ := setupCloudAgentTestEnv(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Task{}))

	var userA model.User
	require.NoError(t, model.DB.Where("username = ?", "agent_user_a").First(&userA).Error)

	// Minimal valid 1x1 PNG bytes encoded as base64.
	pngBytes := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde")
	payload, err := json.Marshal(relay.AsyncRelayImagePayload{
		Kind: "image",
		Data: []map[string]any{
			{"b64_json": base64.StdEncoding.EncodeToString(pngBytes)},
		},
	})
	require.NoError(t, err)

	task := &model.Task{
		TaskID:   "task_img_real_router_1",
		Platform: constant.TaskPlatformAsyncImage,
		UserId:   userA.Id,
		Group:    "default",
		Action:   "generate_image",
		Status:   model.TaskStatusSuccess,
		Progress: "100%",
		Data:     payload,
		Properties: model.Properties{
			OriginModelName: "nano-banana-2",
		},
	}
	require.NoError(t, model.DB.Create(task).Error)

	// 1. Poll via GET /llm/v1/images/:task_id with http.NoBody & RequestURI (real Distribute + RelayTaskFetch)
	reqPoll := httptest.NewRequest(http.MethodGet, "/llm/v1/images/"+task.TaskID, http.NoBody)
	reqPoll.Header.Set("Authorization", "Bearer "+tokenA)
	wPoll := httptest.NewRecorder()
	engine.ServeHTTP(wPoll, reqPoll)
	require.Equal(t, http.StatusOK, wPoll.Code, wPoll.Body.String())
	require.Contains(t, wPoll.Body.String(), `"status":"completed"`)
	require.Contains(t, wPoll.Body.String(), `/v1/images/`+task.TaskID+`/content?index=0`)

	// 2. Download content via GET /llm/v1/images/:task_id/content?index=0 (real ImageProxy)
	reqContent := httptest.NewRequest(http.MethodGet, "/llm/v1/images/"+task.TaskID+"/content?index=0", http.NoBody)
	reqContent.Header.Set("Authorization", "Bearer "+tokenA)
	wContent := httptest.NewRecorder()
	engine.ServeHTTP(wContent, reqContent)
	require.Equal(t, http.StatusOK, wContent.Code, wContent.Body.String())
	require.Equal(t, pngBytes, wContent.Body.Bytes())
}

func TestClientV1CloudAgentIdempotentAppendMessages(t *testing.T) {
	engine, tokenA, _ := setupCloudAgentTestEnv(t)

	wConv := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats", tokenA, map[string]any{"model": "deepseek-chat"})
	require.Equal(t, http.StatusOK, wConv.Code)
	var convResp struct {
		Data model.ClientCloudConversation `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wConv.Body.Bytes(), &convResp))

	// First append inserts 2 rows.
	w1 := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats/"+convResp.Data.Id+"/messages", tokenA, map[string]any{
		"messages": []map[string]any{
			{"id": "u_idem_1", "role": "user", "content": "生成视频"},
			{
				"id":      "a_idem_1",
				"role":    "assistant",
				"content": "生成中...",
				"attachments": []map[string]any{
					{"kind": "video", "name": "generated.mp4", "mime_type": "video/mp4", "task_id": "vt_idem", "status": "running"},
				},
			},
		},
	})
	require.Equal(t, http.StatusOK, w1.Code)

	// Second append with same IDs updates in place without duplicating rows or inflating count.
	w2 := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats/"+convResp.Data.Id+"/messages", tokenA, map[string]any{
		"messages": []map[string]any{
			{"id": "u_idem_1", "role": "user", "content": "生成视频"},
			{
				"id":      "a_idem_1",
				"role":    "assistant",
				"content": "视频已完成",
				"attachments": []map[string]any{
					{"kind": "video", "name": "generated.mp4", "mime_type": "video/mp4", "task_id": "vt_idem", "asset_id": "casset_done", "status": "succeeded"},
				},
			},
		},
	})
	require.Equal(t, http.StatusOK, w2.Code)

	wGet := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-chats/"+convResp.Data.Id, tokenA, nil)
	require.Equal(t, http.StatusOK, wGet.Code)
	var getResp struct {
		Data struct {
			Conversation model.ClientCloudConversation `json:"conversation"`
			Messages     []struct {
				ID          string `json:"id"`
				Content     string `json:"content"`
				Attachments []struct {
					Status  string `json:"status"`
					AssetID string `json:"asset_id"`
				} `json:"attachments"`
			} `json:"messages"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wGet.Body.Bytes(), &getResp))
	require.Equal(t, 2, getResp.Data.Conversation.MessageCount)
	require.Len(t, getResp.Data.Messages, 2)
	require.Equal(t, "视频已完成", getResp.Data.Messages[1].Content)
	require.Equal(t, "succeeded", getResp.Data.Messages[1].Attachments[0].Status)
	require.Equal(t, "casset_done", getResp.Data.Messages[1].Attachments[0].AssetID)
}

type slowDisconnectVideoBackend struct {
	fakeAgentBackend
	startedPoll chan struct{}
	releasePoll chan struct{}
}

func (b *slowDisconnectVideoBackend) PollVideo(ctx context.Context, taskID, protocol string) (*service.ClientV1VideoPollResult, error) {
	b.videoPolls++
	if b.videoPolls == 1 {
		select {
		case <-b.startedPoll:
		default:
			close(b.startedPoll)
		}
		return &service.ClientV1VideoPollResult{Status: "in_progress", Progress: 0.25}, nil
	}
	<-b.releasePoll
	return &service.ClientV1VideoPollResult{Status: "succeeded", Progress: 1.0, VideoBytes: []byte("MP4FINAL"), MimeType: "video/mp4"}, nil
}

func TestClientV1CloudAgentDisconnectPersistsBackgroundVideo(t *testing.T) {
	engine, tokenA, _ := setupCloudAgentTestEnv(t)
	wConv := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats", tokenA, map[string]any{"model": "deepseek-chat"})
	require.Equal(t, http.StatusOK, wConv.Code)
	var convResp struct {
		Data model.ClientCloudConversation `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wConv.Body.Bytes(), &convResp))

	fake := &slowDisconnectVideoBackend{
		startedPoll: make(chan struct{}),
		releasePoll: make(chan struct{}),
	}
	controller.ClientV1CloudAgentBackendFactory = func(c *gin.Context, jwt, origin string) service.ClientV1AgentBackend {
		return fake
	}

	reqBody, _ := json.Marshal(map[string]any{
		"conversation_id":      convResp.Data.Id,
		"user_message_id":      "u_disc_1",
		"assistant_message_id": "a_disc_1",
		"mode":                 "video",
		"poll_interval":        0,
		"messages":             []map[string]any{{"role": "user", "content": "用minimax生成5秒视频"}},
	})
	reqCtx, cancelReq := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodPost, "/api/v1/cloud-agent/runs", bytes.NewReader(reqBody)).WithContext(reqCtx)
	req.Header.Set("Authorization", "Bearer "+tokenA)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	httpDone := make(chan struct{})
	go func() {
		defer close(httpDone)
		engine.ServeHTTP(w, req)
	}()

	// Wait until video task has been submitted and first poll fired, then disconnect the client HTTP stream!
	select {
	case <-fake.startedPoll:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for video poll start")
	}
	cancelReq()
	select {
	case <-httpDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for HTTP handler to return after client disconnect")
	}

	// Verify the running video message is ALREADY persisted even though HTTP disconnected.
	var midMsgs []model.ClientCloudMessage
	require.NoError(t, model.DB.Where("conversation_id = ?", convResp.Data.Id).Order("created_at ASC").Find(&midMsgs).Error)
	require.Len(t, midMsgs, 2)
	require.Contains(t, midMsgs[1].AttachmentsJson, `"task_id":"vtask_1"`)
	require.Contains(t, midMsgs[1].AttachmentsJson, `"status":"running"`)

	// Release second poll so background goroutine finishes and persists succeeded asset.
	close(fake.releasePoll)
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		var finalMsg model.ClientCloudMessage
		if err := model.DB.Where("id = ?", "a_disc_1").First(&finalMsg).Error; err == nil && strings.Contains(finalMsg.AttachmentsJson, `"status":"succeeded"`) {
			require.Contains(t, finalMsg.AttachmentsJson, `"asset_id":"casset_fake_video"`)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("background goroutine did not persist completed video attachment after client disconnect")
}

func TestClientV1CloudAgentPollMediaTaskUpdatesPersistedMessage(t *testing.T) {
	engine, tokenA, _ := setupCloudAgentTestEnv(t)
	wConv := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats", tokenA, map[string]any{"model": "deepseek-chat"})
	require.Equal(t, http.StatusOK, wConv.Code)
	var convResp struct {
		Data model.ClientCloudConversation `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wConv.Body.Bytes(), &convResp))

	// Seed a running video message referencing vtask_1.
	wSeed := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats/"+convResp.Data.Id+"/messages", tokenA, map[string]any{
		"messages": []map[string]any{
			{"id": "u_poll_1", "role": "user", "content": "animate dog"},
			{
				"id":      "a_poll_1",
				"role":    "assistant",
				"content": "生成中",
				"attachments": []map[string]any{
					{"kind": "video", "name": "generated.mp4", "mime_type": "video/mp4", "task_id": "vtask_1", "protocol": "openai", "status": "running"},
				},
				"tool_calls": []map[string]any{
					{"id": "tc_v1", "name": "generate_video", "status": "running", "task_id": "vtask_1", "progress": 0.2},
				},
			},
		},
	})
	require.Equal(t, http.StatusOK, wSeed.Code)

	fake := &fakeAgentBackend{}
	controller.ClientV1CloudAgentBackendFactory = func(c *gin.Context, jwt, origin string) service.ClientV1AgentBackend {
		return fake
	}

	// 1st poll: running
	w1 := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-agent/media-tasks/vtask_1?protocol=openai&conversation_id="+convResp.Data.Id, tokenA, nil)
	require.Equal(t, http.StatusOK, w1.Code)
	require.Contains(t, w1.Body.String(), `"status":"running"`)

	// 2nd poll: succeeded -> also updates persisted DB message.
	w2 := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-agent/media-tasks/vtask_1?protocol=openai&conversation_id="+convResp.Data.Id, tokenA, nil)
	require.Equal(t, http.StatusOK, w2.Code)
	require.Contains(t, w2.Body.String(), `"status":"succeeded"`)

	var msg model.ClientCloudMessage
	require.NoError(t, model.DB.Where("id = ?", "a_poll_1").First(&msg).Error)
	require.Contains(t, msg.AttachmentsJson, `"status":"succeeded"`)
	require.Contains(t, msg.AttachmentsJson, `"asset_id":"casset_fake_video"`)
	require.Contains(t, msg.ToolCallsJson, `"status":"succeeded"`)
}

func TestClientV1CloudDocumentTurn(t *testing.T) {
	engine, token, _ := setupCloudAgentTestEnv(t)
	var buf bytes.Buffer
	zipper := zip.NewWriter(&buf)
	xml, err := zipper.Create("word/document.xml")
	require.NoError(t, err)
	_, err = xml.Write([]byte(`<w:document><w:body><w:p><w:r><w:t>Budget €145</w:t></w:r></w:p></w:body></w:document>`))
	require.NoError(t, err)
	require.NoError(t, zipper.Close())
	body := map[string]any{"kind": "file", "name": "report.docx", "data_base64": base64.StdEncoding.EncodeToString(buf.Bytes())}
	old := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-assets", token, body)
	require.Equal(t, http.StatusOK, old.Code)
	assert.NotContains(t, old.Body.String(), "text_content")
	body["extract_text"] = true
	upload := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-assets", token, body)
	require.Equal(t, http.StatusOK, upload.Code)
	var result struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(upload.Body.Bytes(), &result))
	require.Equal(t, "Budget €145", result.Data["text_content"])
	assert.Equal(t, "read", result.Data["text_status"])
	require.NotEmpty(t, result.Data["id"])
	var prompt string
	controller.ClientV1CloudAgentBackendFactory = func(*gin.Context, string, string) service.ClientV1AgentBackend {
		return &fakeAgentBackend{completionFn: func(_ int, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
			last := req.Messages[len(req.Messages)-1]
			prompt, _ = last["content"].(string)
			return &service.ClientV1AgentCompletionResult{Content: "€145", FinishReason: "stop"}, nil
		}}
	}
	conversation := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-chats", token, map[string]any{"model": "gpt-4o"})
	var created struct {
		Data model.ClientCloudConversation `json:"data"`
	}
	require.NoError(t, common.Unmarshal(conversation.Body.Bytes(), &created))
	require.NotEmpty(t, created.Data.Id)
	message := map[string]any{"role": "user", "content": "Budget?", "attachments": []map[string]any{{
		"kind": "file", "name": body["name"], "asset_id": result.Data["id"],
		"text_content": result.Data["text_content"], "text_status": result.Data["text_status"],
	}}}
	run := doAuthedJSON(engine, http.MethodPost, "/api/v1/cloud-agent/runs", token, map[string]any{
		"conversation_id": created.Data.Id, "assistant_message_id": model.NewClientCloudID("a"), "mode": "agent", "model": "gpt-4o", "messages": []map[string]any{message},
	})
	require.Equal(t, http.StatusOK, run.Code)
	require.Contains(t, run.Body.String(), "event: done")
	assert.Contains(t, prompt, "Budget €145")
	assert.Contains(t, prompt, result.Data["id"])
	history := doAuthedJSON(engine, http.MethodGet, "/api/v1/cloud-chats/"+created.Data.Id, token, nil)
	require.Equal(t, http.StatusOK, history.Code)
	assert.Contains(t, history.Body.String(), `"text_status":"read"`)
	assert.Contains(t, history.Body.String(), `"text_content":"Budget €145"`)
}
