package router

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/i18n"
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
	completionCtxFn  func(ctx context.Context, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error)
}

type savedFakeAsset struct {
	UserID   int
	ConvID   string
	Kind     string
	Name     string
	MimeType string
	Data     []byte
}

func startCloudAgentRequest(t *testing.T, handler http.Handler, bearer string, body map[string]any) <-chan *httptest.ResponseRecorder {
	t.Helper()
	raw, err := common.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/cloud-agent/runs", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		result <- rec
	}()
	return result
}

func (f *fakeAgentBackend) ChatCompletion(ctx context.Context, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
	f.chatRounds++
	if f.failToolsWith400 && len(req.Tools) > 0 {
		return nil, &service.ClientV1AgentHTTPError{StatusCode: http.StatusBadRequest, Message: "model does not support tools"}
	}
	if f.completionCtxFn != nil {
		return f.completionCtxFn(ctx, req)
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
	require.NoError(t, i18n.Init())
	t.Setenv("CLIENT_V1_ASSET_DIR", t.TempDir())
	service.DefaultClientV1RemoteDeviceHub = service.NewClientV1RemoteDeviceHub()
	engine := setupClientV1TestEngine(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ClientCloudWorkspace{}, &model.ClientCloudConversation{}, &model.ClientCloudMessage{}, &model.ClientCloudWorkspaceFile{}, &model.ClientCloudGitCommit{}, &model.ClientCloudSchedule{}, &model.ClientCloudScheduleRun{}, &model.ClientCloudSchedulePush{}, &model.ClientCloudAsset{}))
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

func TestClientV1CloudWorkspaceLifecycle(t *testing.T) {
	engine, owner, other := setupCloudAgentTestEnv(t)
	const spaces = "/api/v1/cloud-workspaces"
	const chats = "/api/v1/cloud-chats"
	const runs = "/api/v1/cloud-agent/runs"
	post := func(path string, data map[string]any) *httptest.ResponseRecorder {
		return doClientV1JSON(t, engine, http.MethodPost, path, owner, data)
	}
	var created struct {
		Data struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Revision int    `json:"revision"`
		} `json:"data"`
	}
	res := post(spaces, map[string]any{"name": "  Release  ", "instructions": "Use past tense."})
	require.Equal(t, http.StatusOK, res.Code)
	require.NoError(t, common.Unmarshal(res.Body.Bytes(), &created))
	id := created.Data.ID
	require.NotEmpty(t, id)
	assert.Equal(t, "Release", created.Data.Name)
	require.Equal(t, 1, created.Data.Revision)
	spacePath := spaces + "/" + id
	change := map[string]any{"name": "Review", "instructions": "Use short sentences.", "revision": 1}
	require.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodPatch, spacePath, other, change).Code)
	require.Equal(t, http.StatusOK, doClientV1JSON(t, engine, http.MethodPatch, spacePath, owner, change).Code)
	require.Equal(t, http.StatusConflict, doClientV1JSON(t, engine, http.MethodPatch, spacePath, owner, change).Code)
	require.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodPost, chats, other, map[string]any{"workspace_id": id}).Code)
	createChat := func(title, space string) string {
		w := post(chats, map[string]any{"title": title, "workspace_id": space})
		require.Equal(t, http.StatusOK, w.Code)
		var obj struct {
			Data model.ClientCloudConversation `json:"data"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &obj))
		require.NotEmpty(t, obj.Data.Id)
		return obj.Data.Id
	}
	first := createChat("First", id)
	second := createChat("Second", "")
	unrelated := createChat("Unrelated", "")
	move := map[string]any{"workspace_id": id, "previous_workspace_id": ""}
	require.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodPatch, chats+"/"+second, other, move).Code)
	require.Equal(t, http.StatusOK, doClientV1JSON(t, engine, http.MethodPatch, chats+"/"+second, owner, move).Code)
	require.Equal(t, http.StatusConflict, doClientV1JSON(t, engine, http.MethodPatch, chats+"/"+second, owner, move).Code)
	filter := chats + "?include_workspaces=1&workspace_id=" + id
	require.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodGet, filter, other, nil).Code)
	page := doClientV1JSON(t, engine, http.MethodGet, filter, owner, nil)
	require.Equal(t, http.StatusOK, page.Code)
	assert.Contains(t, page.Body.String(), first)
	assert.Contains(t, page.Body.String(), second)
	assert.Contains(t, page.Body.String(), `"instructions":"Use short sentences."`)
	assert.NotContains(t, page.Body.String(), unrelated)
	next := doClientV1JSON(t, engine, http.MethodGet, filter+"&limit=1&offset=1", owner, nil)
	var rows struct {
		Data struct {
			Conversations []model.ClientCloudConversation `json:"conversations"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(next.Body.Bytes(), &rows))
	require.Len(t, rows.Data.Conversations, 1)
	assert.Contains(t, []string{first, second}, rows.Data.Conversations[0].Id)
	old := doClientV1JSON(t, engine, http.MethodGet, chats, owner, nil)
	assert.NotContains(t, old.Body.String(), `"workspaces"`)
	assert.Contains(t, old.Body.String(), unrelated)
	require.Equal(t, http.StatusBadRequest, doClientV1JSON(t, engine, http.MethodPatch, spacePath, owner, map[string]any{"name": "Review", "revision": 2}).Code)
	require.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodPatch, chats+"/"+second, owner, map[string]any{"workspace_id": "missing", "previous_workspace_id": id}).Code)
	var prompts []string
	controller.ClientV1CloudAgentBackendFactory = func(*gin.Context, string, string) service.ClientV1AgentBackend {
		return &fakeAgentBackend{completionFn: func(_ int, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
			prompt, _ := req.Messages[0]["content"].(string)
			prompts = append(prompts, prompt)
			req.OnText("Review complete")
			return &service.ClientV1AgentCompletionResult{Content: "Review complete", FinishReason: "stop"}, nil
		}}
	}
	run := map[string]any{"model": "test", "mode": "agent", "conversation_id": first, "workspace_id": id, "system_prompt": "Personal preference.", "assistant_message_id": model.NewClientCloudID("a"), "messages": []map[string]any{{"role": "user", "content": "Review"}}}
	require.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodPost, runs, other, run).Code)
	delete(run, "workspace_id")
	require.Equal(t, http.StatusConflict, post(runs, run).Code)
	run["workspace_id"] = id
	run["conversation_id"] = unrelated
	require.Equal(t, http.StatusConflict, post(runs, run).Code)
	run["conversation_id"] = first
	start := post(runs, run)
	require.Equal(t, http.StatusOK, start.Code)
	require.Contains(t, start.Body.String(), "event: done")
	require.Len(t, prompts, 1)
	assert.Equal(t, 1, strings.Count(prompts[0], "Use short sentences."))
	assert.Contains(t, prompts[0], "Personal preference.")
	assert.NotContains(t, prompts[0], "Use past tense.")
	source := doClientV1JSON(t, engine, http.MethodGet, chats+"/"+first, owner, nil)
	require.Equal(t, http.StatusOK, source.Code)
	var historyData struct {
		Data struct {
			Messages     []model.ClientCloudMessage
			Conversation model.ClientCloudConversation
		}
	}
	require.NoError(t, common.Unmarshal(source.Body.Bytes(), &historyData))
	require.Len(t, historyData.Data.Messages, 2)
	fork := post(chats+"/"+first+"/fork", map[string]any{"from_message_id": historyData.Data.Messages[0].Id})
	require.Equal(t, http.StatusOK, fork.Code)
	require.NoError(t, common.Unmarshal(fork.Body.Bytes(), &historyData))
	assert.Empty(t, historyData.Data.Messages)
	assert.Equal(t, id, historyData.Data.Conversation.WorkspaceId)
	branch := historyData.Data.Conversation.Id
	require.NotEqual(t, first, branch)
	out := map[string]any{"workspace_id": "", "previous_workspace_id": id}
	require.Equal(t, http.StatusOK, doClientV1JSON(t, engine, http.MethodPatch, chats+"/"+second, owner, out).Code)
	require.Equal(t, http.StatusConflict, doClientV1JSON(t, engine, http.MethodDelete, spacePath+"?revision=1", owner, nil).Code)
	require.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodDelete, spacePath+"?revision=2", other, nil).Code)
	require.Equal(t, http.StatusOK, doClientV1JSON(t, engine, http.MethodDelete, spacePath+"?revision=2", owner, nil).Code)
	require.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodGet, filter, owner, nil).Code)
	history := doClientV1JSON(t, engine, http.MethodGet, chats+"/"+first, owner, nil)
	require.Equal(t, http.StatusOK, history.Code)
	assert.Contains(t, history.Body.String(), "Review complete")
	assert.NotContains(t, history.Body.String(), id)
	branchHistory := doClientV1JSON(t, engine, http.MethodGet, chats+"/"+branch, owner, nil)
	require.Equal(t, http.StatusOK, branchHistory.Code)
	assert.NotContains(t, branchHistory.Body.String(), id)
	require.Equal(t, http.StatusConflict, post(runs, run).Code)
	delete(run, "workspace_id")
	run["assistant_message_id"] = model.NewClientCloudID("a")
	require.Equal(t, http.StatusOK, post(runs, run).Code)
	require.Len(t, prompts, 2)
	assert.NotContains(t, prompts[1], "Use short sentences.")
}

func TestClientV1CloudAgentCancelDetachedRun(t *testing.T) {
	engine, owner, other := setupCloudAgentTestEnv(t)
	started := make(chan struct{})
	controller.ClientV1CloudAgentBackendFactory = func(_ *gin.Context, _, _ string) service.ClientV1AgentBackend {
		return &fakeAgentBackend{completionCtxFn: func(ctx context.Context, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
			req.OnText("partial output")
			close(started)
			<-ctx.Done()
			return nil, ctx.Err()
		}}
	}

	conversation := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-chats", owner, map[string]any{"model": "gpt-4o"})
	var created struct {
		Data model.ClientCloudConversation `json:"data"`
	}
	require.NoError(t, common.Unmarshal(conversation.Body.Bytes(), &created))
	assistantID := model.NewClientCloudID("a")
	runRequest := startCloudAgentRequest(t, engine, owner, map[string]any{
		"conversation_id":      created.Data.Id,
		"assistant_message_id": assistantID,
		"model":                "gpt-4o",
		"messages":             []map[string]any{{"role": "user", "content": "stop me"}},
	})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("cloud agent did not start")
	}
	duplicate := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-agent/runs", owner, map[string]any{
		"conversation_id": created.Data.Id, "assistant_message_id": assistantID, "model": "gpt-4o",
		"messages": []map[string]any{{"role": "user", "content": "duplicate"}},
	})
	require.Equal(t, http.StatusConflict, duplicate.Code)
	// A different account cannot cancel the owner's run.
	otherCancel := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-agent/runs/"+assistantID+"/cancel", other, nil)
	require.Equal(t, http.StatusOK, otherCancel.Code)
	assert.Contains(t, otherCancel.Body.String(), `"status":"already_finished"`)

	cancel := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-agent/runs/"+assistantID+"/cancel", owner, nil)
	require.Equal(t, http.StatusOK, cancel.Code)
	assert.Contains(t, cancel.Body.String(), `"status":"cancelled"`)

	run := <-runRequest
	require.Equal(t, http.StatusOK, run.Code)
	assert.Contains(t, run.Body.String(), `"finish_reason":"cancelled"`)
	assert.Equal(t, 1, strings.Count(run.Body.String(), "event: done"))
	assert.NotContains(t, run.Body.String(), "event: error")
	history := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/cloud-chats/"+created.Data.Id, owner, nil)
	require.Equal(t, http.StatusOK, history.Code)
	var saved struct {
		Data struct {
			Messages []model.ClientCloudMessage `json:"messages"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(history.Body.Bytes(), &saved))
	require.Len(t, saved.Data.Messages, 2)
	assert.Equal(t, assistantID, saved.Data.Messages[1].Id)
	assert.Equal(t, "partial output", saved.Data.Messages[1].Content)
	again := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-agent/runs/"+assistantID+"/cancel", owner, nil)
	require.Equal(t, http.StatusOK, again.Code)
	assert.Contains(t, again.Body.String(), `"status":"already_finished"`)
}

func TestClientV1CloudAgentCancelBeforeUpstreamHeaders(t *testing.T) {
	engine, owner, _ := setupCloudAgentTestEnv(t)
	started := make(chan struct{}, 1)
	disconnected := make(chan struct{}, 1)
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		started <- struct{}{}
		select {
		case <-r.Context().Done():
			disconnected <- struct{}{}
		case <-release:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer upstream.Close()
	defer close(release)
	seedOpenAIChannelAndPricing(t, upstream.URL, "gpt-4o-mini")
	require.NoError(t, model.DB.Model(&model.User{}).Where("username = ?", "agent_user_a").Update("quota", 500000).Error)
	chat := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-chats", owner, map[string]any{"model": "gpt-4o-mini"})
	require.Equal(t, http.StatusOK, chat.Code)
	var created struct{ Data model.ClientCloudConversation }
	require.NoError(t, common.Unmarshal(chat.Body.Bytes(), &created))
	assistantID := model.NewClientCloudID("a")
	result := startCloudAgentRequest(t, engine, owner, map[string]any{
		"conversation_id": created.Data.Id, "assistant_message_id": assistantID, "model": "gpt-4o-mini",
		"messages": []map[string]any{{"role": "user", "content": "stop before first token"}},
	})
	select {
	case <-started:
	case early := <-result:
		t.Fatalf("agent finished before reaching the local upstream (%d)", early.Code)
	case <-time.After(5 * time.Second):
		t.Fatal("agent did not reach the local upstream")
	}
	cancel := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-agent/runs/"+assistantID+"/cancel", owner, nil)
	require.Equal(t, http.StatusOK, cancel.Code)
	require.Contains(t, cancel.Body.String(), `"status":"cancelled"`)
	select {
	case <-disconnected:
	case <-time.After(2 * time.Second):
		t.Fatal("the upstream connection stayed open after cancellation")
	}
	run := <-result
	require.Contains(t, run.Body.String(), `"finish_reason":"cancelled"`)
	assert.NotContains(t, run.Body.String(), "event: error")
}

func TestClientV1CloudAgentCancelAfterNaturalCompletion(t *testing.T) {
	engine, owner, _ := setupCloudAgentTestEnv(t)
	controller.ClientV1CloudAgentBackendFactory = func(_ *gin.Context, _, _ string) service.ClientV1AgentBackend {
		return &fakeAgentBackend{completionFn: func(_ int, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
			return &service.ClientV1AgentCompletionResult{Content: "finished", FinishReason: "stop"}, nil
		}}
	}

	conversation := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-chats", owner, map[string]any{"model": "gpt-4o"})
	var created struct {
		Data model.ClientCloudConversation `json:"data"`
	}
	require.NoError(t, common.Unmarshal(conversation.Body.Bytes(), &created))
	assistantID := model.NewClientCloudID("a")
	run := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-agent/runs", owner, map[string]any{
		"conversation_id":      created.Data.Id,
		"assistant_message_id": assistantID,
		"model":                "gpt-4o",
		"messages":             []map[string]any{{"role": "user", "content": "finish me"}},
	})
	require.Equal(t, http.StatusOK, run.Code)
	assert.Contains(t, run.Body.String(), "event: done")

	cancel := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-agent/runs/"+assistantID+"/cancel", owner, nil)
	require.Equal(t, http.StatusOK, cancel.Code)
	assert.Contains(t, cancel.Body.String(), `"status":"already_finished"`)
}

func TestClientV1CloudWorkspaceValidation(t *testing.T) {
	engine, owner, _ := setupCloudAgentTestEnv(t)
	const path = "/api/v1/cloud-workspaces"
	require.Equal(t, http.StatusUnauthorized, doClientV1JSON(t, engine, http.MethodPost, path, "", nil).Code)
	for _, data := range []map[string]any{
		{"name": "   ", "instructions": ""},
		{"name": strings.Repeat("项", 81), "instructions": ""},
		{"name": "项目", "instructions": strings.Repeat("项", 8001)},
	} {
		assert.Equal(t, http.StatusBadRequest, doClientV1JSON(t, engine, http.MethodPost, path, owner, data).Code)
	}
	limit := map[string]any{"name": strings.Repeat("项", 80), "instructions": strings.Repeat("项", 8000)}
	require.Equal(t, http.StatusOK, doClientV1JSON(t, engine, http.MethodPost, path, owner, limit).Code)
	assert.Equal(t, http.StatusBadRequest, doClientV1JSON(t, engine, http.MethodDelete, path+"/missing", owner, nil).Code)
	assert.Equal(t, http.StatusBadRequest, doClientV1JSON(t, engine, http.MethodPatch, "/api/v1/cloud-chats/id", owner, map[string]any{"workspace_id": ""}).Code)
}

func TestClientV1CloudWorkspaceFiles(t *testing.T) {
	engine, owner, other := setupCloudAgentTestEnv(t)
	const spaces = "/api/v1/cloud-workspaces"
	res := doClientV1JSON(t, engine, http.MethodPost, spaces, owner, map[string]any{"name": "Project"})
	var space struct{ Data model.ClientCloudWorkspace }
	require.NoError(t, common.Unmarshal(res.Body.Bytes(), &space))
	require.NotEmpty(t, space.Data.Id)
	base := spaces + "/" + space.Data.Id
	files := base + "/files"
	post := func(body map[string]any) *httptest.ResponseRecorder {
		return doClientV1JSON(t, engine, http.MethodPost, files, owner, body)
	}
	res = post(map[string]any{"path": "docs/需求.md", "content": "  中文\n"})
	require.Equal(t, http.StatusOK, res.Code)
	var row struct {
		Data struct {
			ID       string
			Revision int
			Size     int `json:"size_bytes"`
		}
	}
	require.NoError(t, common.Unmarshal(res.Body.Bytes(), &row))
	require.NotEmpty(t, row.Data.ID)
	assert.Equal(t, 1, row.Data.Revision)
	assert.Equal(t, 9, row.Data.Size)
	file := files + "/" + row.Data.ID
	for _, url := range []string{files, file} {
		assert.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodGet, url, other, nil).Code)
	}
	res = doClientV1JSON(t, engine, http.MethodGet, files, owner, nil)
	require.Equal(t, http.StatusOK, res.Code)
	assert.Contains(t, res.Body.String(), "docs/需求.md")
	assert.NotContains(t, res.Body.String(), "content")
	res = doClientV1JSON(t, engine, http.MethodGet, file, owner, nil)
	require.Equal(t, http.StatusOK, res.Code)
	assert.Contains(t, res.Body.String(), `"content":"  中文\n"`)
	for _, bad := range []string{"", "..", "./foo", "/foo", "foo/", "foo//bar", "foo/..", "a\\b", "x/ y", "x/\n", strings.Repeat("名", 41), strings.Repeat("a", 120) + "/" + strings.Repeat("b", 120)} {
		assert.Equal(t, http.StatusBadRequest, post(map[string]any{"path": bad, "content": ""}).Code)
	}
	for _, bad := range []map[string]any{{"path": "a"}, {"path": "a", "asset_id": "x", "content": ""}, {"path": "a", "content": "\x00"}, {"path": "a", "content": strings.Repeat("中", 40001)}} {
		assert.Equal(t, http.StatusBadRequest, post(bad).Code)
	}
	assert.Equal(t, http.StatusConflict, post(map[string]any{"path": "docs", "content": ""}).Code)
	patch := map[string]any{"revision": 1, "path": "empty.txt", "content": ""}
	assert.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodPatch, file, other, patch).Code)
	require.Equal(t, http.StatusOK, doClientV1JSON(t, engine, http.MethodPatch, file, owner, patch).Code)
	assert.Equal(t, http.StatusConflict, doClientV1JSON(t, engine, http.MethodPatch, file, owner, patch).Code)
	assert.Contains(t, doClientV1JSON(t, engine, http.MethodGet, file, owner, nil).Body.String(), `"content":""`)
	assert.Equal(t, http.StatusConflict, doClientV1JSON(t, engine, http.MethodDelete, file+"?revision=1", owner, nil).Code)
	assert.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodDelete, file+"?revision=2", other, nil).Code)
	assert.Equal(t, http.StatusConflict, doClientV1JSON(t, engine, http.MethodDelete, base+"?revision=1", owner, nil).Code)
	require.Equal(t, http.StatusOK, doClientV1JSON(t, engine, http.MethodDelete, file+"?revision=2", owner, nil).Code)
	assert.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodGet, file, owner, nil).Code)
	assert.Equal(t, http.StatusOK, doClientV1JSON(t, engine, http.MethodDelete, base+"?revision=1", owner, nil).Code)
}

func TestClientV1CloudWorkspaceAssetReference(t *testing.T) {
	engine, owner, other := setupCloudAgentTestEnv(t)
	const assets = "/api/v1/cloud-assets"
	const spaces = "/api/v1/cloud-workspaces"
	call := func(method, url, user string, body map[string]any) map[string]any {
		t.Helper()
		res := doClientV1JSON(t, engine, method, url, user, body)
		require.Equal(t, http.StatusOK, res.Code)
		var data struct{ Data map[string]any }
		require.NoError(t, common.Unmarshal(res.Body.Bytes(), &data))
		return data.Data
	}
	assert.Equal(t, true, call(http.MethodGet, "/api/v1/cloud-chats?include_workspaces=1", owner, nil)["workspace_files"])
	assert.NotContains(t, call(http.MethodGet, "/api/v1/cloud-chats", owner, nil), "workspace_files")
	spaceID := call(http.MethodPost, spaces, owner, map[string]any{"name": "Drafts"})["id"].(string)
	space := spaces + "/" + spaceID
	second := spaces + "/" + call(http.MethodPost, spaces, other, map[string]any{"name": "Other"})["id"].(string)
	asset := call(http.MethodPost, assets, owner, map[string]any{"kind": "file", "name": "notes.txt", "text_content": "Final budget"})
	id := asset["id"].(string)
	link := map[string]any{"path": "docs/budget.txt", "asset_id": id}
	assert.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodPost, second+"/files", other, link).Code)
	row := call(http.MethodPost, space+"/files", owner, link)
	assert.Equal(t, id, row["asset_id"])
	file := space + "/files/" + row["id"].(string)
	assert.Equal(t, http.StatusBadRequest, doClientV1JSON(t, engine, http.MethodPatch, file, owner, map[string]any{"revision": 1, "content": ""}).Code)
	call(http.MethodPatch, file, owner, map[string]any{"revision": 1, "path": "docs/approved.txt"})
	detail := call(http.MethodGet, file, owner, nil)
	attachment := detail["attachment"].(map[string]any)
	assert.Equal(t, "Final budget", attachment["text_content"])
	assert.Equal(t, "docs/approved.txt", attachment["name"])
	assert.Equal(t, id, attachment["asset_id"])
	assert.Equal(t, "read", attachment["text_status"])
	assert.True(t, strings.HasPrefix(attachment["asset_url"].(string), "http://"))
	assert.NotContains(t, attachment, "storage_path")
	checkDelete := func(want bool) {
		t.Helper()
		rows := call(http.MethodGet, assets, owner, nil)["assets"].([]any)
		require.Len(t, rows, 1)
		assert.Equal(t, want, rows[0].(map[string]any)["deletable"])
	}
	checkDelete(false)
	call(http.MethodPost, space+"/files", owner, map[string]any{"path": "private.txt", "content": "not attached"})
	chat := call(http.MethodPost, "/api/v1/cloud-chats", owner, map[string]any{"workspace_id": spaceID, "model": "test"})
	var sent string
	controller.ClientV1CloudAgentBackendFactory = func(*gin.Context, string, string) service.ClientV1AgentBackend {
		return &fakeAgentBackend{completionFn: func(_ int, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
			for _, message := range req.Messages {
				text, _ := message["content"].(string)
				sent += text
			}
			req.OnText("Read budget")
			return &service.ClientV1AgentCompletionResult{Content: "Read budget", FinishReason: "stop"}, nil
		}}
	}
	run := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-agent/runs", owner, map[string]any{
		"conversation_id": chat["id"], "workspace_id": spaceID, "assistant_message_id": model.NewClientCloudID("a"), "mode": "agent", "model": "test",
		"messages": []map[string]any{{"role": "user", "content": "Review", "attachments": []map[string]any{attachment}}},
	})
	require.Equal(t, http.StatusOK, run.Code)
	require.Contains(t, run.Body.String(), "event: done")
	assert.Contains(t, sent, "Final budget")
	assert.NotContains(t, sent, "not attached")
	assert.Equal(t, http.StatusConflict, doClientV1JSON(t, engine, http.MethodDelete, assets+"/"+id, owner, nil).Code)
	assert.Equal(t, http.StatusConflict, doClientV1JSON(t, engine, http.MethodDelete, space+"?revision=1", owner, nil).Code)
	call(http.MethodDelete, space+"?revision=1&delete_files=true", owner, nil)
	assert.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodGet, file, owner, nil).Code)
	history := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/cloud-chats/"+chat["id"].(string), owner, nil)
	require.Equal(t, http.StatusOK, history.Code)
	assert.Contains(t, history.Body.String(), "Final budget")
	assert.NotContains(t, history.Body.String(), "not attached")
	checkDelete(true)
	call(http.MethodDelete, assets+"/"+id, owner, nil)
}
