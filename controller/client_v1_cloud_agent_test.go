package controller

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/service"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(r *http.Request) (int, string, string)

func (fn roundTripFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	code, ct, body := fn(r)
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(code)
	_, _ = io.WriteString(w, body)
}

func TestClientV1CloudAgentBackendAsyncImageFlow(t *testing.T) {
	pollCount := 0
	var capturedReq map[string]any
	handler := roundTripFunc(func(r *http.Request) (int, string, string) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/llm/v1/images/generations":
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &capturedReq)
			return http.StatusOK, "application/json", `{"id":"img_task_1","object":"image","model":"flux-1","status":"queued","progress":0,"created_at":1700000000}`
		case r.Method == http.MethodGet && r.URL.Path == "/llm/v1/images/img_task_1":
			pollCount++
			if pollCount == 1 {
				return http.StatusOK, "application/json", `{"id":"img_task_1","object":"image","status":"in_progress","progress":40}`
			}
			return http.StatusOK, "application/json", `{"id":"img_task_1","object":"image","status":"completed","progress":100,"data":[{"index":0,"url":"/v1/images/img_task_1/content?index=0"}]}`
		case r.Method == http.MethodGet && r.URL.Path == "/llm/v1/images/img_task_1/content":
			return http.StatusOK, "image/png", "FAKE_PNG_BYTES"
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
			return http.StatusNotFound, "application/json", `{"error":{"message":"not found"}}`
		}
	})

	backend := &ginClientV1AgentBackend{
		handler:           handler,
		jwt:               "test-jwt",
		origin:            "https://api.example.com",
		imagePollInterval: time.Millisecond,
		imagePollTimeout:  time.Second,
	}

	data, mimeType, err := backend.GenerateImage(context.Background(), "flux-1", "a cute anime puppy", "1024x1536")
	require.NoError(t, err)
	require.Equal(t, []byte("FAKE_PNG_BYTES"), data)
	require.Equal(t, "image/png", mimeType)
	require.Equal(t, 2, pollCount)
	require.Equal(t, "9:16", capturedReq["aspect_ratio"])
	require.Equal(t, "1024x1536", capturedReq["size"])
	_, hasRespFormat := capturedReq["response_format"]
	require.False(t, hasRespFormat)
}

func TestClientV1CloudAgentBackendAsyncImageFailureAndSyncCompat(t *testing.T) {
	// Async failure should surface upstream error message.
	failHandler := roundTripFunc(func(r *http.Request) (int, string, string) {
		if r.Method == http.MethodPost && r.URL.Path == "/llm/v1/images/generations" {
			return http.StatusOK, "application/json", `{"id":"img_fail","object":"image","status":"queued"}`
		}
		if r.Method == http.MethodGet && r.URL.Path == "/llm/v1/images/img_fail" {
			return http.StatusOK, "application/json", `{"id":"img_fail","object":"image","status":"failed","error":{"message":"content policy rejected"}}`
		}
		return http.StatusNotFound, "application/json", `{"error":{"message":"not found"}}`
	})
	failBackend := &ginClientV1AgentBackend{
		handler:           failHandler,
		jwt:               "test-jwt",
		imagePollInterval: time.Millisecond,
		imagePollTimeout:  time.Second,
	}
	_, _, err := failBackend.GenerateImage(context.Background(), "flux-1", "blocked", "1024x1024")
	require.ErrorContains(t, err, "content policy rejected")

	// Synchronous b64_json response remains compatible.
	syncHandler := roundTripFunc(func(r *http.Request) (int, string, string) {
		return http.StatusOK, "application/json", `{"data":[{"b64_json":"iVBORw0KGgo="}]}`
	})
	syncBackend := &ginClientV1AgentBackend{handler: syncHandler, jwt: "test-jwt"}
	data, _, err := syncBackend.GenerateImage(context.Background(), "flux-1", "cat", "1024x1024")
	require.NoError(t, err)
	require.NotEmpty(t, data)

	// Completed async status without inline data[] falls back to /content?index=0.
	contentOnlyHandler := roundTripFunc(func(r *http.Request) (int, string, string) {
		if r.Method == http.MethodPost && r.URL.Path == "/llm/v1/images/generations" {
			return http.StatusOK, "application/json", `{"id":"img_done","object":"image","status":"completed"}`
		}
		if r.Method == http.MethodGet && r.URL.Path == "/llm/v1/images/img_done/content" {
			return http.StatusOK, "image/webp", "WEBP_DATA"
		}
		return http.StatusNotFound, "application/json", `{}`
	})
	contentBackend := &ginClientV1AgentBackend{
		handler:           contentOnlyHandler,
		jwt:               "test-jwt",
		imagePollInterval: time.Millisecond,
		imagePollTimeout:  time.Second,
	}
	data2, mt2, err := contentBackend.GenerateImage(context.Background(), "flux-1", "dog", "1024x1024")
	require.NoError(t, err)
	require.Equal(t, []byte("WEBP_DATA"), data2)
	require.Equal(t, "image/webp", mt2)
}

func TestClientV1CloudAgentBackendEditImageJSONFallback(t *testing.T) {
	var seenCT []string
	var jsonBody map[string]any
	handler := roundTripFunc(func(r *http.Request) (int, string, string) {
		ct := r.Header.Get("Content-Type")
		seenCT = append(seenCT, ct)
		if strings.HasPrefix(ct, "multipart/form-data") {
			return http.StatusUnsupportedMediaType, "application/json", `{"error":{"message":"JSON body required"}}`
		}
		if r.Method == http.MethodPost && r.URL.Path == "/llm/v1/images/edits" {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &jsonBody)
			return http.StatusOK, "application/json", `{"id":"edit_1","status":"completed"}`
		}
		if r.Method == http.MethodGet && r.URL.Path == "/llm/v1/images/edit_1/content" {
			return http.StatusOK, "image/png", "EDITED_BYTES"
		}
		return http.StatusNotFound, "application/json", `{}`
	})
	backend := &ginClientV1AgentBackend{
		handler:           handler,
		jwt:               "test-jwt",
		imagePollInterval: time.Millisecond,
		imagePollTimeout:  time.Second,
	}
	data, mt, err := backend.EditImage(context.Background(), "cangyuan-model", "make it anime", []byte("SRC"), "image/png", "1024x1536")
	require.NoError(t, err)
	require.Equal(t, []byte("EDITED_BYTES"), data)
	require.Equal(t, "image/png", mt)
	require.GreaterOrEqual(t, len(seenCT), 2)
	require.True(t, strings.HasPrefix(seenCT[0], "multipart/form-data"))
	require.Equal(t, "application/json", seenCT[1])
	require.Equal(t, "9:16", jsonBody["aspect_ratio"])
	require.True(t, strings.HasPrefix(jsonBody["image"].(string), "data:image/png;base64,"))
}

func TestClientV1CloudAgentBackendSubmitVideoPrefersJSONAndFallbacks(t *testing.T) {
	// 1. Primary: JSON /llm/v1/videos
	var captured map[string]any
	var contentType string
	jsonHandler := roundTripFunc(func(r *http.Request) (int, string, string) {
		contentType = r.Header.Get("Content-Type")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &captured)
		return http.StatusOK, "application/json", `{"id":"vid_json_1","status":"queued"}`
	})
	backend := &ginClientV1AgentBackend{handler: jsonHandler, jwt: "test-jwt"}
	taskID, proto, err := backend.SubmitVideo(context.Background(), "sora-2", "puppy running", "9:16", 5, []byte("IMG"), "image/png", "")
	require.NoError(t, err)
	require.Equal(t, "vid_json_1", taskID)
	require.Equal(t, "openai", proto)
	require.Equal(t, "application/json", contentType)
	require.Equal(t, "sora-2", captured["model"])
	require.Equal(t, "puppy running", captured["prompt"])
	require.Equal(t, float64(5), captured["seconds"])
	require.Equal(t, "9:16", captured["aspect_ratio"])
	require.True(t, strings.HasPrefix(captured["first_frame"].(string), "data:image/png;base64,"))
	_, hasInputRef := captured["input_reference"]
	require.False(t, hasInputRef)

	// 2. 415 -> fallback to multipart /llm/v1/videos
	var methods []string
	mpHandler := roundTripFunc(func(r *http.Request) (int, string, string) {
		methods = append(methods, r.Header.Get("Content-Type"))
		if r.Header.Get("Content-Type") == "application/json" {
			return http.StatusUnsupportedMediaType, "application/json", `{"error":{"message":"multipart required"}}`
		}
		return http.StatusOK, "application/json", `{"id":"vid_mp_1","status":"queued"}`
	})
	backendMP := &ginClientV1AgentBackend{handler: mpHandler, jwt: "test-jwt"}
	taskID, proto, err = backendMP.SubmitVideo(context.Background(), "sora-2", "waves", "16:9", 5, nil, "", "")
	require.NoError(t, err)
	require.Equal(t, "vid_mp_1", taskID)
	require.Equal(t, "openai", proto)
	require.Len(t, methods, 2)
	require.True(t, strings.HasPrefix(methods[1], "multipart/form-data"))

	// 3. 404 -> fallback to /llm/v1/video/generations
	legacyHandler := roundTripFunc(func(r *http.Request) (int, string, string) {
		if r.URL.Path == "/llm/v1/videos" {
			return http.StatusNotFound, "application/json", `{"error":{"message":"not found"}}`
		}
		if r.URL.Path == "/llm/v1/video/generations" {
			return http.StatusOK, "application/json", `{"id":"vid_legacy_1"}`
		}
		return http.StatusNotFound, "application/json", `{}`
	})
	backendLegacy := &ginClientV1AgentBackend{handler: legacyHandler, jwt: "test-jwt"}
	taskID, proto, err = backendLegacy.SubmitVideo(context.Background(), "sora-2", "waves", "16:9", 5, nil, "", "")
	require.NoError(t, err)
	require.Equal(t, "vid_legacy_1", taskID)
	require.Equal(t, "newapi", proto)
}

func TestClientV1CloudAgentBackendDownloadMediaURLNoDoubleLLM(t *testing.T) {
	var seenPath string
	handler := roundTripFunc(func(r *http.Request) (int, string, string) {
		seenPath = r.URL.Path
		return http.StatusOK, "image/png", "OK"
	})
	backend := &ginClientV1AgentBackend{handler: handler, jwt: "test-jwt", origin: "https://api.example.com"}

	_, _, err := backend.downloadMediaURL(context.Background(), "/llm/v1/images/abc/content?index=0", "image/png")
	require.NoError(t, err)
	require.Equal(t, "/llm/v1/images/abc/content", seenPath)

	_, _, err = backend.downloadMediaURL(context.Background(), "https://api.example.com/v1/images/abc/content?index=0", "image/png")
	require.NoError(t, err)
	require.Equal(t, "/llm/v1/images/abc/content", seenPath)
}

type idSyncTestBackend struct {
	round2Messages []map[string]any
}

func (b *idSyncTestBackend) ChatCompletion(ctx context.Context, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
	if len(b.round2Messages) == 0 && len(req.Messages) <= 2 {
		// Round 1: omit tool call ID to verify server synthesizes one consistent ID.
		return &service.ClientV1AgentCompletionResult{
			ToolCalls: []service.ClientV1AgentToolCall{
				{ID: "", Name: "generate_image", Arguments: `{"prompt":"anime puppy"}`},
			},
		}, nil
	}
	b.round2Messages = req.Messages
	return &service.ClientV1AgentCompletionResult{Content: "done", FinishReason: "stop"}, nil
}
func (b *idSyncTestBackend) GenerateImage(ctx context.Context, model, prompt, size string) ([]byte, string, error) {
	return []byte("PNG"), "image/png", nil
}
func (b *idSyncTestBackend) EditImage(ctx context.Context, model, prompt string, imageBytes []byte, imageMime, size string) ([]byte, string, error) {
	return nil, "", nil
}
func (b *idSyncTestBackend) SubmitVideo(ctx context.Context, model, prompt, aspectRatio string, durationSec int, refImageBytes []byte, refImageMime, refImageURL string) (string, string, error) {
	return "", "", nil
}
func (b *idSyncTestBackend) PollVideo(ctx context.Context, taskID, protocol string) (*service.ClientV1VideoPollResult, error) {
	return nil, nil
}
func (b *idSyncTestBackend) WebSearch(ctx context.Context, query string, maxResults int) ([]service.ClientV1WebSearchResult, error) {
	return nil, nil
}
func (b *idSyncTestBackend) WebFetch(ctx context.Context, rawURL string) (string, string, error) {
	return "", "", nil
}
func (b *idSyncTestBackend) SaveAsset(userID int, convID, kind, name, mimeType string, data []byte, meta map[string]any) (string, string, error) {
	return "a1", "https://api.example.com/a1", nil
}
func (b *idSyncTestBackend) LoadUserAsset(userID int, assetID string) ([]byte, string, error) {
	return nil, "", nil
}
func (b *idSyncTestBackend) SignAssetURL(userID int, assetID string) string {
	return "https://api.example.com/api/v1/cloud-assets/" + assetID + "/content?ticket=test"
}
func (b *idSyncTestBackend) BuildDocument(ctx context.Context, req service.ClientV1DocumentRequest) (*service.ClientV1DocumentOutput, error) {
	return nil, nil
}
func (b *idSyncTestBackend) ListCatalogModels(userID int) ([]string, []string) {
	return []string{"flux-1"}, nil
}

func TestClientV1CloudAgentSynthesizesConsistentToolCallID(t *testing.T) {
	fake := &idSyncTestBackend{}
	err := service.RunClientV1CloudAgent(context.Background(), fake, service.ClientV1AgentRequest{
		UserID:   1,
		Mode:     "agent",
		Model:    "deepseek-chat",
		Messages: []service.ClientV1AgentMessage{{Role: "user", Content: "画一只动漫狗狗"}},
	}, func(ev service.ClientV1AgentEvent) {})
	require.NoError(t, err)
	require.NotEmpty(t, fake.round2Messages)

	var assistantID, toolCallID string
	for _, m := range fake.round2Messages {
		switch m["role"] {
		case "assistant":
			calls, ok := m["tool_calls"].([]map[string]any)
			require.True(t, ok)
			require.Len(t, calls, 1)
			assistantID, _ = calls[0]["id"].(string)
		case "tool":
			toolCallID, _ = m["tool_call_id"].(string)
		}
	}
	require.NotEmpty(t, assistantID)
	require.Equal(t, assistantID, toolCallID)
}

type streamingRoundTripFunc func(w http.ResponseWriter, r *http.Request)

func (fn streamingRoundTripFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	fn(w, r)
}

func TestClientV1CloudAgentBackendRealTimeSSEStreaming(t *testing.T) {
	var capturedBody map[string]any
	var emittedDuringWrite []string
	doneServing := false

	handler := streamingRoundTripFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &capturedBody)
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)

		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"thinking...\"}}]}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hello \"}}]}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"tc_1\",\"function\":{\"name\":\"generate_image\",\"arguments\":\"{\\\"prompt\\\":\"}}]},\"finish_reason\":\"\"}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"\\\"cat\\\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		doneServing = true
	})

	backend := &ginClientV1AgentBackend{handler: handler, jwt: "test-jwt"}
	res, err := backend.ChatCompletion(context.Background(), service.ClientV1AgentLLMRequest{
		Model:    "deepseek-chat",
		Messages: []map[string]any{{"role": "user", "content": "hi"}},
		Tools:    []map[string]any{{"type": "function", "function": map[string]any{"name": "generate_image"}}},
		Stream:   true,
		OnReasoning: func(delta string) {
			if !doneServing {
				emittedDuringWrite = append(emittedDuringWrite, "reasoning:"+delta)
			}
		},
		OnText: func(delta string) {
			if !doneServing {
				emittedDuringWrite = append(emittedDuringWrite, "text:"+delta)
			}
		},
	})
	require.NoError(t, err)
	require.Equal(t, "auto", capturedBody["tool_choice"])
	require.Equal(t, []string{"reasoning:thinking...", "text:Hello "}, emittedDuringWrite)
	require.Equal(t, "thinking...", res.Reasoning)
	require.Equal(t, "Hello ", res.Content)
	require.Len(t, res.ToolCalls, 1)
	require.Equal(t, "tc_1", res.ToolCalls[0].ID)
	require.Equal(t, "generate_image", res.ToolCalls[0].Name)
	require.Equal(t, `{"prompt":"cat"}`, res.ToolCalls[0].Arguments)
}

type multiTurnMediaBackend struct {
	round           int
	seenHistoryText string
	loadedAssetIDs  []string
	editedBytes     []byte
	videoRefBytes   []byte
	videoModelUsed  string
}

func (b *multiTurnMediaBackend) ChatCompletion(ctx context.Context, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
	b.round++
	raw, _ := json.Marshal(req.Messages)
	if b.round == 1 {
		b.seenHistoryText = string(raw)
		return &service.ClientV1AgentCompletionResult{
			ToolCalls: []service.ClientV1AgentToolCall{
				{ID: "e1", Name: "edit_image", Arguments: `{"prompt":"add sunglasses","reference_image_asset_id":"casset_dog"}`},
			},
		}, nil
	}
	if b.round == 2 {
		return &service.ClientV1AgentCompletionResult{Content: "已给狗狗戴上墨镜", FinishReason: "stop"}, nil
	}
	if b.round == 3 {
		return &service.ClientV1AgentCompletionResult{
			ToolCalls: []service.ClientV1AgentToolCall{
				{ID: "v1", Name: "generate_video", Arguments: `{"prompt":"dog wagging tail","use_reference_image":true}`},
			},
		}, nil
	}
	return &service.ClientV1AgentCompletionResult{Content: "视频已生成", FinishReason: "stop"}, nil
}
func (b *multiTurnMediaBackend) GenerateImage(ctx context.Context, model, prompt, size string) ([]byte, string, error) {
	return []byte("NEWIMG"), "image/png", nil
}
func (b *multiTurnMediaBackend) EditImage(ctx context.Context, model, prompt string, imageBytes []byte, imageMime, size string) ([]byte, string, error) {
	b.editedBytes = imageBytes
	return []byte("EDITED"), "image/png", nil
}
func (b *multiTurnMediaBackend) SubmitVideo(ctx context.Context, model, prompt, aspectRatio string, durationSec int, refImageBytes []byte, refImageMime, refImageURL string) (string, string, error) {
	b.videoRefBytes = refImageBytes
	b.videoModelUsed = model
	return "vt_1", "openai", nil
}
func (b *multiTurnMediaBackend) PollVideo(ctx context.Context, taskID, protocol string) (*service.ClientV1VideoPollResult, error) {
	return &service.ClientV1VideoPollResult{Status: "completed", Progress: 1, VideoBytes: []byte("MP4"), MimeType: "video/mp4"}, nil
}
func (b *multiTurnMediaBackend) WebSearch(ctx context.Context, query string, maxResults int) ([]service.ClientV1WebSearchResult, error) {
	return nil, nil
}
func (b *multiTurnMediaBackend) WebFetch(ctx context.Context, rawURL string) (string, string, error) {
	return "", "", nil
}
func (b *multiTurnMediaBackend) SaveAsset(userID int, convID, kind, name, mimeType string, data []byte, meta map[string]any) (string, string, error) {
	return "casset_out_" + kind, "https://api.example.com/" + kind, nil
}
func (b *multiTurnMediaBackend) LoadUserAsset(userID int, assetID string) ([]byte, string, error) {
	b.loadedAssetIDs = append(b.loadedAssetIDs, assetID)
	return []byte("PRIOR_" + assetID), "image/png", nil
}
func (b *multiTurnMediaBackend) SignAssetURL(userID int, assetID string) string {
	return "https://api.example.com/api/v1/cloud-assets/" + assetID + "/content?ticket=test"
}
func (b *multiTurnMediaBackend) BuildDocument(ctx context.Context, req service.ClientV1DocumentRequest) (*service.ClientV1DocumentOutput, error) {
	return nil, nil
}
func (b *multiTurnMediaBackend) ListCatalogModels(userID int) ([]string, []string) {
	return []string{"flux-1"}, []string{"sora-2"}
}

func TestClientV1CloudAgentMultiTurnEditAndAnimatePriorImage(t *testing.T) {
	fake := &multiTurnMediaBackend{}
	history := []service.ClientV1AgentMessage{
		{Role: "user", Content: "画一只动漫狗狗"},
		{
			Role:    "assistant",
			Content: "已生成动漫狗狗图片。",
			Attachments: []service.ClientV1AgentAttachment{
				{Kind: "image", Name: "generated.png", MimeType: "image/png", AssetID: "casset_dog", Title: "anime puppy"},
			},
		},
		{Role: "user", Content: "给它戴上墨镜"},
	}

	err := service.RunClientV1CloudAgent(context.Background(), fake, service.ClientV1AgentRequest{
		UserID:          1,
		Mode:            "agent",
		Model:           "deepseek-chat",
		Messages:        history,
		PollInterval:    time.Millisecond,
		MaxPollDuration: time.Second,
	}, func(ev service.ClientV1AgentEvent) {})
	require.NoError(t, err)
	require.Contains(t, fake.seenHistoryText, "asset_id=casset_dog")
	require.Equal(t, []byte("PRIOR_casset_dog"), fake.editedBytes)

	// Next turn: animate prior image via use_reference_image=true
	history = append(history,
		service.ClientV1AgentMessage{
			Role:    "assistant",
			Content: "已给狗狗戴上墨镜",
			Attachments: []service.ClientV1AgentAttachment{
				{Kind: "image", Name: "edited.png", MimeType: "image/png", AssetID: "casset_sunglasses", Title: "puppy with sunglasses"},
			},
		},
		service.ClientV1AgentMessage{Role: "user", Content: "让它动起来"},
	)
	err = service.RunClientV1CloudAgent(context.Background(), fake, service.ClientV1AgentRequest{
		UserID:          1,
		Mode:            "agent",
		Model:           "deepseek-chat",
		Messages:        history,
		PollInterval:    time.Millisecond,
		MaxPollDuration: time.Second,
	}, func(ev service.ClientV1AgentEvent) {})
	require.NoError(t, err)
	require.Equal(t, []byte("PRIOR_casset_sunglasses"), fake.videoRefBytes)
	require.Equal(t, "sora-2", fake.videoModelUsed)
}

type intentFallbackBackend struct {
	mode          string
	imageSize     string
	videoRatio    string
	videoDuration int
	imageCalls    int
	videoCalls    int
}

func (b *intentFallbackBackend) ChatCompletion(ctx context.Context, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
	if b.mode == "unsupported_tools" && len(req.Tools) > 0 {
		return nil, &service.ClientV1AgentHTTPError{StatusCode: http.StatusBadRequest, Message: "tools are not supported"}
	}
	if b.mode == "refusal" {
		msg := "很抱歉，我目前无法直接生成图片。你可以使用 Midjourney 等工具。"
		if req.OnText != nil {
			req.OnText(msg)
		}
		return &service.ClientV1AgentCompletionResult{Content: msg, FinishReason: "stop"}, nil
	}
	return &service.ClientV1AgentCompletionResult{Content: "normal reply", FinishReason: "stop"}, nil
}
func (b *intentFallbackBackend) GenerateImage(ctx context.Context, model, prompt, size string) ([]byte, string, error) {
	b.imageCalls++
	b.imageSize = size
	return []byte("PNG"), "image/png", nil
}
func (b *intentFallbackBackend) EditImage(ctx context.Context, model, prompt string, imageBytes []byte, imageMime, size string) ([]byte, string, error) {
	return []byte("EDITED"), "image/png", nil
}
func (b *intentFallbackBackend) SubmitVideo(ctx context.Context, model, prompt, aspectRatio string, durationSec int, refImageBytes []byte, refImageMime, refImageURL string) (string, string, error) {
	b.videoCalls++
	b.videoRatio = aspectRatio
	b.videoDuration = durationSec
	return "vid_fb_1", "openai", nil
}
func (b *intentFallbackBackend) PollVideo(ctx context.Context, taskID, protocol string) (*service.ClientV1VideoPollResult, error) {
	return &service.ClientV1VideoPollResult{Status: "completed", Progress: 1, VideoBytes: []byte("MP4"), MimeType: "video/mp4"}, nil
}
func (b *intentFallbackBackend) WebSearch(ctx context.Context, query string, maxResults int) ([]service.ClientV1WebSearchResult, error) {
	return nil, nil
}
func (b *intentFallbackBackend) WebFetch(ctx context.Context, rawURL string) (string, string, error) {
	return "", "", nil
}
func (b *intentFallbackBackend) SaveAsset(userID int, convID, kind, name, mimeType string, data []byte, meta map[string]any) (string, string, error) {
	return "casset_fb_" + kind, "https://api.example.com/" + kind, nil
}
func (b *intentFallbackBackend) LoadUserAsset(userID int, assetID string) ([]byte, string, error) {
	return nil, "", nil
}
func (b *intentFallbackBackend) SignAssetURL(userID int, assetID string) string {
	return "https://api.example.com/api/v1/cloud-assets/" + assetID + "/content?ticket=test"
}
func (b *intentFallbackBackend) BuildDocument(ctx context.Context, req service.ClientV1DocumentRequest) (*service.ClientV1DocumentOutput, error) {
	return nil, nil
}
func (b *intentFallbackBackend) ListCatalogModels(userID int) ([]string, []string) {
	return []string{"flux-1"}, []string{"sora-2"}
}

func TestClientV1CloudAgentUnsupportedToolsAutoRoutesMediaIntent(t *testing.T) {
	fakeImg := &intentFallbackBackend{mode: "unsupported_tools"}
	var events []string
	err := service.RunClientV1CloudAgent(context.Background(), fakeImg, service.ClientV1AgentRequest{
		UserID:   1,
		Mode:     "agent",
		Model:    "legacy-model",
		Messages: []service.ClientV1AgentMessage{{Role: "user", Content: "帮我生成一张9:16动漫狗狗图片"}},
	}, func(ev service.ClientV1AgentEvent) {
		events = append(events, ev.Event)
	})
	require.NoError(t, err)
	require.Equal(t, 1, fakeImg.imageCalls)
	require.Equal(t, "1024x1536", fakeImg.imageSize)
	require.Contains(t, events, "artifact")

	fakeVid := &intentFallbackBackend{mode: "unsupported_tools"}
	err = service.RunClientV1CloudAgent(context.Background(), fakeVid, service.ClientV1AgentRequest{
		UserID:          1,
		Mode:            "agent",
		Model:           "legacy-model",
		PollInterval:    time.Millisecond,
		MaxPollDuration: time.Second,
		Messages:        []service.ClientV1AgentMessage{{Role: "user", Content: "帮我生成一段10秒竖屏小狗奔跑视频"}},
	}, func(ev service.ClientV1AgentEvent) {})
	require.NoError(t, err)
	require.Equal(t, 1, fakeVid.videoCalls)
	require.Equal(t, "9:16", fakeVid.videoRatio)
	require.Equal(t, 10, fakeVid.videoDuration)
}

func TestClientV1CloudAgentRefusalFallbackGeneratesMedia(t *testing.T) {
	fake := &intentFallbackBackend{mode: "refusal"}
	var events []string
	err := service.RunClientV1CloudAgent(context.Background(), fake, service.ClientV1AgentRequest{
		UserID:   1,
		Mode:     "agent",
		Model:    "deepseek-chat",
		Messages: []service.ClientV1AgentMessage{{Role: "user", Content: "你能帮我生成一张动漫狗狗的图片吗"}},
	}, func(ev service.ClientV1AgentEvent) {
		events = append(events, ev.Event)
	})
	require.NoError(t, err)
	require.Equal(t, 1, fake.imageCalls)
	require.Contains(t, events, "artifact")
	require.Contains(t, events, "done")
}

func TestClientV1CloudAgentDispatchNeverSendsNilBodyOrEmptyRequestURI(t *testing.T) {
	var seenBodyNil bool
	var seenRequestURI string
	handler := roundTripFunc(func(r *http.Request) (int, string, string) {
		seenBodyNil = r.Body == nil
		seenRequestURI = r.RequestURI
		return http.StatusOK, "application/json", `{"ok":true}`
	})
	backend := &ginClientV1AgentBackend{handler: handler, jwt: "test-jwt"}

	rec, err := backend.dispatch(context.Background(), http.MethodGet, "/llm/v1/images/task_123?index=0", "", nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, rec.Code)
	require.False(t, seenBodyNil, "in-process GET dispatch must set non-nil Body (http.NoBody)")
	require.Equal(t, "/llm/v1/images/task_123?index=0", seenRequestURI)

	sw := newSSEStreamingResponseWriter(nil, nil)
	err = backend.dispatchWithWriter(context.Background(), http.MethodGet, "/llm/v1/videos/vid_123", "", nil, sw)
	require.NoError(t, err)
	require.False(t, seenBodyNil, "dispatchWithWriter must set non-nil Body (http.NoBody)")
	require.Equal(t, "/llm/v1/videos/vid_123", seenRequestURI)
}

type postArtifact429Backend struct {
	calls         int
	alwaysFail429 bool
}

func (b *postArtifact429Backend) ChatCompletion(ctx context.Context, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
	b.calls++
	if b.calls == 1 {
		return &service.ClientV1AgentCompletionResult{
			ToolCalls: []service.ClientV1AgentToolCall{
				{ID: "edit_1", Name: "edit_image", Arguments: `{"prompt":"change scarf to red","reference_image_asset_id":"casset_dog"}`},
			},
		}, nil
	}
	if b.alwaysFail429 || b.calls == 2 {
		return nil, &service.ClientV1AgentHTTPError{StatusCode: http.StatusTooManyRequests, Message: "Upstream rate limit exceeded, please retry later"}
	}
	if req.OnText != nil {
		req.OnText("已把围巾改成红色。")
	}
	return &service.ClientV1AgentCompletionResult{Content: "已把围巾改成红色。", FinishReason: "stop"}, nil
}
func (b *postArtifact429Backend) GenerateImage(ctx context.Context, model, prompt, size string) ([]byte, string, error) {
	return []byte("PNG"), "image/png", nil
}
func (b *postArtifact429Backend) EditImage(ctx context.Context, model, prompt string, imageBytes []byte, imageMime, size string) ([]byte, string, error) {
	return []byte("EDITED"), "image/png", nil
}
func (b *postArtifact429Backend) SubmitVideo(ctx context.Context, model, prompt, aspectRatio string, durationSec int, refImageBytes []byte, refImageMime, refImageURL string) (string, string, error) {
	return "", "", nil
}
func (b *postArtifact429Backend) PollVideo(ctx context.Context, taskID, protocol string) (*service.ClientV1VideoPollResult, error) {
	return nil, nil
}
func (b *postArtifact429Backend) WebSearch(ctx context.Context, query string, maxResults int) ([]service.ClientV1WebSearchResult, error) {
	return nil, nil
}
func (b *postArtifact429Backend) WebFetch(ctx context.Context, rawURL string) (string, string, error) {
	return "", "", nil
}
func (b *postArtifact429Backend) SaveAsset(userID int, convID, kind, name, mimeType string, data []byte, meta map[string]any) (string, string, error) {
	return "casset_red", "https://api.example.com/casset_red", nil
}
func (b *postArtifact429Backend) LoadUserAsset(userID int, assetID string) ([]byte, string, error) {
	return []byte("DOG"), "image/png", nil
}
func (b *postArtifact429Backend) SignAssetURL(userID int, assetID string) string {
	return "https://api.example.com/api/v1/cloud-assets/" + assetID + "/content?ticket=test"
}
func (b *postArtifact429Backend) BuildDocument(ctx context.Context, req service.ClientV1DocumentRequest) (*service.ClientV1DocumentOutput, error) {
	return nil, nil
}
func (b *postArtifact429Backend) ListCatalogModels(userID int) ([]string, []string) {
	return []string{"gpt-image-2"}, nil
}

func TestClientV1CloudAgentPostArtifact429RetriesAndGracefullyFinishes(t *testing.T) {
	history := []service.ClientV1AgentMessage{
		{
			Role:    "assistant",
			Content: "dog image",
			Attachments: []service.ClientV1AgentAttachment{
				{Kind: "image", Name: "dog.png", MimeType: "image/png", AssetID: "casset_dog"},
			},
		},
		{Role: "user", Content: "把围巾改成红色的"},
	}

	// Case A: transient 429 on round 2 succeeds on automatic retry.
	retryOK := &postArtifact429Backend{}
	var eventsA []string
	err := service.RunClientV1CloudAgent(context.Background(), retryOK, service.ClientV1AgentRequest{
		UserID:     1,
		Mode:       "agent",
		Model:      "deepseek-v4.1-flash-1214",
		RetryDelay: time.Millisecond,
		Messages:   history,
	}, func(ev service.ClientV1AgentEvent) {
		eventsA = append(eventsA, ev.Event)
	})
	require.NoError(t, err)
	require.Equal(t, 3, retryOK.calls)
	require.Contains(t, eventsA, "artifact")
	require.Contains(t, eventsA, "text")
	require.Contains(t, eventsA, "done")
	require.NotContains(t, eventsA, "error")

	// Case B: persistent 429 after artifact emitted finishes gracefully with done and no error event.
	persistent := &postArtifact429Backend{alwaysFail429: true}
	var eventsB []string
	err = service.RunClientV1CloudAgent(context.Background(), persistent, service.ClientV1AgentRequest{
		UserID:     1,
		Mode:       "agent",
		Model:      "deepseek-v4.1-flash-1214",
		RetryDelay: time.Millisecond,
		Messages:   history,
	}, func(ev service.ClientV1AgentEvent) {
		eventsB = append(eventsB, ev.Event)
	})
	require.NoError(t, err)
	require.Equal(t, 3, persistent.calls)
	require.Contains(t, eventsB, "artifact")
	require.Contains(t, eventsB, "done")
	require.NotContains(t, eventsB, "error")
}

type minimaxVideoTestBackend struct {
	round          int
	systemPrompt   string
	submittedModel string
	submittedURL   string
	submittedDur   int
	toolModelArg   string
	savedRefCount  int
}

func (b *minimaxVideoTestBackend) ChatCompletion(ctx context.Context, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
	b.round++
	if b.round == 1 {
		if len(req.Messages) > 0 {
			if s, ok := req.Messages[0]["content"].(string); ok {
				b.systemPrompt = s
			}
		}
		args := `{"prompt":"puppy wagging tail","duration_seconds":5,"use_reference_image":true`
		if b.toolModelArg != "" {
			args += `,"model":"` + b.toolModelArg + `"`
		}
		args += `}`
		return &service.ClientV1AgentCompletionResult{
			ToolCalls: []service.ClientV1AgentToolCall{
				{ID: "vid_1", Name: "generate_video", Arguments: args},
			},
		}, nil
	}
	return &service.ClientV1AgentCompletionResult{Content: "done", FinishReason: "stop"}, nil
}
func (b *minimaxVideoTestBackend) GenerateImage(ctx context.Context, model, prompt, size string) ([]byte, string, error) {
	return []byte("PNG"), "image/png", nil
}
func (b *minimaxVideoTestBackend) EditImage(ctx context.Context, model, prompt string, imageBytes []byte, imageMime, size string) ([]byte, string, error) {
	return []byte("EDITED"), "image/png", nil
}
func (b *minimaxVideoTestBackend) SubmitVideo(ctx context.Context, model, prompt, aspectRatio string, durationSec int, refImageBytes []byte, refImageMime, refImageURL string) (string, string, error) {
	b.submittedModel = model
	b.submittedURL = refImageURL
	b.submittedDur = durationSec
	return "vt_mm_1", "openai", nil
}
func (b *minimaxVideoTestBackend) PollVideo(ctx context.Context, taskID, protocol string) (*service.ClientV1VideoPollResult, error) {
	return &service.ClientV1VideoPollResult{Status: "completed", Progress: 1, VideoBytes: []byte("MP4"), MimeType: "video/mp4"}, nil
}
func (b *minimaxVideoTestBackend) WebSearch(ctx context.Context, query string, maxResults int) ([]service.ClientV1WebSearchResult, error) {
	return nil, nil
}
func (b *minimaxVideoTestBackend) WebFetch(ctx context.Context, rawURL string) (string, string, error) {
	return "", "", nil
}
func (b *minimaxVideoTestBackend) SaveAsset(userID int, convID, kind, name, mimeType string, data []byte, meta map[string]any) (string, string, error) {
	if meta["purpose"] == "video_reference" {
		b.savedRefCount++
		return "casset_inline_ref", "https://api.example.com/api/v1/cloud-assets/casset_inline_ref/content?ticket=inline", nil
	}
	return "casset_vid", "https://api.example.com/api/v1/cloud-assets/casset_vid/content?ticket=vid", nil
}
func (b *minimaxVideoTestBackend) LoadUserAsset(userID int, assetID string) ([]byte, string, error) {
	return []byte("DOG_IMG"), "image/png", nil
}
func (b *minimaxVideoTestBackend) SignAssetURL(userID int, assetID string) string {
	return "https://api.example.com/api/v1/cloud-assets/" + assetID + "/content?ticket=signed"
}
func (b *minimaxVideoTestBackend) BuildDocument(ctx context.Context, req service.ClientV1DocumentRequest) (*service.ClientV1DocumentOutput, error) {
	return nil, nil
}
func (b *minimaxVideoTestBackend) ListCatalogModels(userID int) ([]string, []string) {
	return []string{"gpt-image-2", "nano-banana-2.1", "nano-banana-pro"},
		[]string{"seedance2.5-yx-count", "minimax-h3-15s", "minimax-h3-fast", "minimax-h3-quality", "kling4.5-w"}
}

func TestClientV1CloudAgentVideoUsesPublicAssetURLAndResolvesMinimax(t *testing.T) {
	// Case 1: LLM omits model, user asks for "minimax" 5s video -> resolves minimax-h3-fast & signed public URL.
	fake1 := &minimaxVideoTestBackend{}
	var summaries1 []string
	err := service.RunClientV1CloudAgent(context.Background(), fake1, service.ClientV1AgentRequest{
		UserID:          1,
		Mode:            "agent",
		Model:           "deepseek-v4.1-flash-1214",
		PollInterval:    time.Millisecond,
		MaxPollDuration: time.Second,
		Messages: []service.ClientV1AgentMessage{
			{
				Role:    "assistant",
				Content: "dog image",
				Attachments: []service.ClientV1AgentAttachment{
					{Kind: "image", Name: "dog.png", MimeType: "image/png", AssetID: "casset_dog_99"},
				},
			},
			{Role: "user", Content: "可以 用minimax生成5秒视频"},
		},
	}, func(ev service.ClientV1AgentEvent) {
		if ev.Event == "tool_result" {
			if m, ok := ev.Data.(map[string]any); ok {
				if s, ok := m["summary"].(string); ok {
					summaries1 = append(summaries1, s)
				}
			}
		}
	})
	require.NoError(t, err)
	require.Contains(t, fake1.systemPrompt, "minimax-h3-fast")
	require.Equal(t, "minimax-h3-fast", fake1.submittedModel)
	require.Equal(t, "https://api.example.com/api/v1/cloud-assets/casset_dog_99/content?ticket=signed", fake1.submittedURL)
	require.Contains(t, summaries1, "Generated video (minimax-h3-fast)")

	// Case 2: LLM passes alias "海螺" and user asks for 15s -> resolves minimax-h3-15s.
	fake2 := &minimaxVideoTestBackend{toolModelArg: "海螺"}
	err = service.RunClientV1CloudAgent(context.Background(), fake2, service.ClientV1AgentRequest{
		UserID:          1,
		Mode:            "agent",
		Model:           "deepseek-v4.1-flash-1214",
		PollInterval:    time.Millisecond,
		MaxPollDuration: time.Second,
		Messages:        []service.ClientV1AgentMessage{{Role: "user", Content: "用海螺生成15秒视频"}},
	}, func(ev service.ClientV1AgentEvent) {})
	require.NoError(t, err)
	require.Equal(t, "minimax-h3-15s", fake2.submittedModel)

	// Case 3: Inline data URL upload gets persisted via SaveAsset to obtain a public HTTPS URL.
	fake3 := &minimaxVideoTestBackend{}
	err = service.RunClientV1CloudAgent(context.Background(), fake3, service.ClientV1AgentRequest{
		UserID:          1,
		Mode:            "agent",
		Model:           "deepseek-v4.1-flash-1214",
		PollInterval:    time.Millisecond,
		MaxPollDuration: time.Second,
		Messages: []service.ClientV1AgentMessage{
			{
				Role:    "user",
				Content: "用海螺高质量视频让这张图动起来",
				Attachments: []service.ClientV1AgentAttachment{
					{Kind: "image", Name: "upload.png", MimeType: "image/png", DataURL: "data:image/png;base64,aGVsbG8="},
				},
			},
		},
	}, func(ev service.ClientV1AgentEvent) {})
	require.NoError(t, err)
	require.Equal(t, "minimax-h3-quality", fake3.submittedModel)
	require.Equal(t, 1, fake3.savedRefCount)
	require.Equal(t, "https://api.example.com/api/v1/cloud-assets/casset_inline_ref/content?ticket=inline", fake3.submittedURL)
}

func TestClientV1CloudAgentSubmitVideoDoesNotMask400WithMultipart(t *testing.T) {
	var seenCT []string
	var capturedBody map[string]any
	handler := roundTripFunc(func(r *http.Request) (int, string, string) {
		seenCT = append(seenCT, r.Header.Get("Content-Type"))
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &capturedBody)
		return http.StatusBadRequest, "application/json", `{"error":{"code":"VIDEO_PUBLIC_URL_REQUIRED","message":"视频素材仅支持公网 HTTPS URL"}}`
	})
	backend := &ginClientV1AgentBackend{handler: handler, jwt: "test-jwt"}
	_, _, err := backend.SubmitVideo(
		context.Background(),
		"seedance2.5-yx-count",
		"dog",
		"9:16",
		5,
		[]byte("IMG"),
		"image/png",
		"https://api.example.com/api/v1/cloud-assets/a1/content?ticket=t",
	)
	require.Error(t, err)
	require.ErrorContains(t, err, "视频素材仅支持公网 HTTPS URL")
	require.Equal(t, []string{"application/json"}, seenCT)
	require.Equal(t, "https://api.example.com/api/v1/cloud-assets/a1/content?ticket=t", capturedBody["first_frame"])
	_, hasInputRef := capturedBody["input_reference"]
	require.False(t, hasInputRef)
}
