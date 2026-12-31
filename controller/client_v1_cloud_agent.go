package controller

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// ClientV1CloudAgentBackendFactory allows router tests to inject a mock backend.
var ClientV1CloudAgentBackendFactory func(c *gin.Context, jwt, origin string) service.ClientV1AgentBackend

// ClientV1CloudAgentEngine is wired by SetClientV1Router so production agent runs
// dispatch /llm/v1/* in-process through the full native relay, auth, and billing pipeline.
var ClientV1CloudAgentEngine http.Handler

// cloudAgentRunHandle tracks cancellation of a detached run. A
// run is keyed by the authenticated user and client supplied assistant id so a
// cancellation request cannot affect another account's run. Entries live only
// while the run is executing. Older clients that do not send an assistant id
// continue to receive the original detached behaviour and cannot be cancelled
// through this endpoint.
type cloudAgentRunHandle struct {
	mu        sync.Mutex
	cancel    context.CancelFunc
	done      chan struct{}
	cancelled bool
	finished  bool
}

// Claim the terminal event before publishing it, so a concurrent stop cannot
// replace an already visible completion, or publish a second terminal event.
func (h *cloudAgentRunHandle) finish() (cancelled bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.finished = true
	return h.cancelled
}

var cloudAgentRuns = struct {
	sync.Mutex
	items map[string]*cloudAgentRunHandle
}{items: make(map[string]*cloudAgentRunHandle)}

func cloudAgentRunKey(userID int, assistantID string) string {
	return fmt.Sprintf("%d:%s", userID, strings.TrimSpace(assistantID))
}

func registerCloudAgentRun(userID int, assistantID string, handle *cloudAgentRunHandle) bool {
	assistantID = strings.TrimSpace(assistantID)
	if assistantID == "" {
		return false
	}
	cloudAgentRuns.Lock()
	defer cloudAgentRuns.Unlock()
	key := cloudAgentRunKey(userID, assistantID)
	if _, exists := cloudAgentRuns.items[key]; exists {
		return false
	}
	cloudAgentRuns.items[key] = handle
	return true
}

func unregisterCloudAgentRun(userID int, assistantID string, handle *cloudAgentRunHandle) {
	cloudAgentRuns.Lock()
	defer cloudAgentRuns.Unlock()
	key := cloudAgentRunKey(userID, assistantID)
	if cloudAgentRuns.items[key] == handle {
		delete(cloudAgentRuns.items, key)
	}
}

func cancelCloudAgentRun(userID int, assistantID string) string {
	cloudAgentRuns.Lock()
	handle := cloudAgentRuns.items[cloudAgentRunKey(userID, assistantID)]
	cloudAgentRuns.Unlock()
	if handle == nil {
		return "already_finished"
	}
	handle.mu.Lock()
	if handle.finished || handle.cancelled {
		handle.mu.Unlock()
		return "already_finished"
	}
	handle.cancelled = true
	handle.mu.Unlock()
	handle.cancel()
	select {
	case <-handle.done:
		return "cancelled"
	case <-time.After(2 * time.Second):
		return "cancelling"
	}
}

const (
	defaultImagePollInterval = 1500 * time.Millisecond
	defaultImagePollTimeout  = 180 * time.Second
)

type ginClientV1AgentBackend struct {
	handler           http.Handler
	jwt               string
	origin            string
	imagePollInterval time.Duration
	imagePollTimeout  time.Duration
}

func defaultAgentBackend(c *gin.Context, jwt, origin string) service.ClientV1AgentBackend {
	if ClientV1CloudAgentBackendFactory != nil {
		return ClientV1CloudAgentBackendFactory(c, jwt, origin)
	}
	return &ginClientV1AgentBackend{
		handler: ClientV1CloudAgentEngine,
		jwt:     jwt,
		origin:  origin,
	}
}

func (b *ginClientV1AgentBackend) dispatch(ctx context.Context, method, path, contentType string, body io.Reader) (*httptest.ResponseRecorder, error) {
	if b.handler == nil {
		return nil, errors.New("cloud agent relay engine is not initialized")
	}
	if body == nil {
		body = http.NoBody
	}
	req, err := http.NewRequestWithContext(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		req.Body = http.NoBody
	}
	req.RequestURI = req.URL.RequestURI()
	req.Header.Set("Authorization", "Bearer "+b.jwt)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	b.handler.ServeHTTP(rec, req)
	return rec, nil
}

func (b *ginClientV1AgentBackend) dispatchWithWriter(ctx context.Context, method, path, contentType string, body io.Reader, w http.ResponseWriter) error {
	if b.handler == nil {
		return errors.New("cloud agent relay engine is not initialized")
	}
	if body == nil {
		body = http.NoBody
	}
	req, err := http.NewRequestWithContext(ctx, method, path, body)
	if err != nil {
		return err
	}
	if req.Body == nil {
		req.Body = http.NoBody
	}
	req.RequestURI = req.URL.RequestURI()
	req.Header.Set("Authorization", "Bearer "+b.jwt)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	b.handler.ServeHTTP(w, req)
	return nil
}

func (b *ginClientV1AgentBackend) ChatCompletion(ctx context.Context, req service.ClientV1AgentLLMRequest) (*service.ClientV1AgentCompletionResult, error) {
	payload := map[string]any{
		"model":    req.Model,
		"messages": req.Messages,
		"stream":   req.Stream,
	}
	if len(req.Tools) > 0 {
		payload["tools"] = req.Tools
		payload["tool_choice"] = "auto"
	}
	if effort := strings.TrimSpace(req.ReasoningEffort); effort != "" && effort != "auto" {
		payload["reasoning_effort"] = effort
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if req.Stream {
		sw := newSSEStreamingResponseWriter(req.OnText, req.OnReasoning)
		if err := b.dispatchWithWriter(ctx, http.MethodPost, "/llm/v1/chat/completions", "application/json", bytes.NewReader(encoded), sw); err != nil {
			return nil, err
		}
		if sw.statusCode < 200 || sw.statusCode >= 300 {
			msg := extractUpstreamErrorMessage(sw.rawBuf.Bytes())
			if msg == "" {
				msg = fmt.Sprintf("HTTP %d", sw.statusCode)
			}
			return nil, &service.ClientV1AgentHTTPError{StatusCode: sw.statusCode, Message: msg}
		}
		sw.flushRemaining()
		if sw.isSSE {
			return sw.finalizeResult(), nil
		}
		return parseOpenAIJSONCompletion(sw.rawBuf.Bytes(), req.OnText, req.OnReasoning)
	}
	rec, err := b.dispatch(ctx, http.MethodPost, "/llm/v1/chat/completions", "application/json", bytes.NewReader(encoded))
	if err != nil {
		return nil, err
	}
	if rec.Code < 200 || rec.Code >= 300 {
		msg := extractUpstreamErrorMessage(rec.Body.Bytes())
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", rec.Code)
		}
		return nil, &service.ClientV1AgentHTTPError{StatusCode: rec.Code, Message: msg}
	}

	contentType := strings.ToLower(rec.Header().Get("Content-Type"))
	if strings.Contains(contentType, "text/event-stream") || bytes.Contains(rec.Body.Bytes(), []byte("data:")) {
		return parseOpenAISSECompletion(rec.Body.Bytes(), req.OnText, req.OnReasoning)
	}
	return parseOpenAIJSONCompletion(rec.Body.Bytes(), req.OnText, req.OnReasoning)
}

type openAISSEToolAcc struct {
	id   string
	name string
	args strings.Builder
}

type openAISSEParserState struct {
	res         *service.ClientV1AgentCompletionResult
	accMap      map[int]*openAISSEToolAcc
	maxIdx      int
	onText      func(string)
	onReasoning func(string)
}

func newOpenAISSEParserState(onText, onReasoning func(string)) *openAISSEParserState {
	return &openAISSEParserState{
		res:         &service.ClientV1AgentCompletionResult{FinishReason: "stop"},
		accMap:      make(map[int]*openAISSEToolAcc),
		maxIdx:      -1,
		onText:      onText,
		onReasoning: onReasoning,
	}
}

func (p *openAISSEParserState) consumeLine(rawLine string) {
	line := strings.TrimSpace(rawLine)
	if !strings.HasPrefix(line, "data:") {
		return
	}
	payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
	if payload == "" || payload == "[DONE]" {
		return
	}
	var chunk struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Delta        struct {
				Content          any    `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
				Reasoning        string `json:"reasoning"`
				ToolCalls        []struct {
					Index    int    `json:"index"`
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"delta"`
		} `json:"choices"`
	}
	if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
		return
	}
	if len(chunk.Choices) == 0 {
		return
	}
	ch := chunk.Choices[0]
	if ch.FinishReason != "" {
		p.res.FinishReason = ch.FinishReason
	}
	reasoning := ch.Delta.ReasoningContent
	if reasoning == "" {
		reasoning = ch.Delta.Reasoning
	}
	if reasoning != "" {
		p.res.Reasoning += reasoning
		if p.onReasoning != nil {
			p.onReasoning(reasoning)
		}
	}
	if text, ok := ch.Delta.Content.(string); ok && text != "" {
		p.res.Content += text
		if p.onText != nil {
			p.onText(text)
		}
	}
	for _, tc := range ch.Delta.ToolCalls {
		if tc.Index > p.maxIdx {
			p.maxIdx = tc.Index
		}
		a := p.accMap[tc.Index]
		if a == nil {
			a = &openAISSEToolAcc{}
			p.accMap[tc.Index] = a
		}
		if tc.ID != "" {
			a.id = tc.ID
		}
		if tc.Function.Name != "" {
			a.name += tc.Function.Name
		}
		if tc.Function.Arguments != "" {
			a.args.WriteString(tc.Function.Arguments)
		}
	}
}

func (p *openAISSEParserState) finalize() *service.ClientV1AgentCompletionResult {
	for i := 0; i <= p.maxIdx; i++ {
		if a := p.accMap[i]; a != nil && a.name != "" {
			p.res.ToolCalls = append(p.res.ToolCalls, service.ClientV1AgentToolCall{
				ID:        a.id,
				Name:      a.name,
				Arguments: a.args.String(),
			})
		}
	}
	return p.res
}

type sseStreamingResponseWriter struct {
	header      http.Header
	statusCode  int
	wroteHeader bool
	isSSE       bool
	rawBuf      bytes.Buffer
	lineBuf     bytes.Buffer
	parser      *openAISSEParserState
}

func newSSEStreamingResponseWriter(onText, onReasoning func(string)) *sseStreamingResponseWriter {
	return &sseStreamingResponseWriter{
		header:     make(http.Header),
		statusCode: http.StatusOK,
		parser:     newOpenAISSEParserState(onText, onReasoning),
	}
}

func (w *sseStreamingResponseWriter) Header() http.Header {
	return w.header
}

func (w *sseStreamingResponseWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.statusCode = code
	w.wroteHeader = true
}

func (w *sseStreamingResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.statusCode < 200 || w.statusCode >= 300 {
		return w.rawBuf.Write(p)
	}
	if !w.isSSE {
		ct := strings.ToLower(w.header.Get("Content-Type"))
		if strings.Contains(ct, "text/event-stream") {
			w.isSSE = true
		} else {
			_, _ = w.rawBuf.Write(p)
			trimmed := bytes.TrimSpace(w.rawBuf.Bytes())
			if bytes.HasPrefix(trimmed, []byte("data:")) || bytes.HasPrefix(trimmed, []byte(":")) || bytes.HasPrefix(trimmed, []byte("event:")) {
				w.isSSE = true
				_, _ = w.lineBuf.Write(w.rawBuf.Bytes())
				w.rawBuf.Reset()
				w.drainLines()
			}
			return len(p), nil
		}
	}
	_, _ = w.lineBuf.Write(p)
	w.drainLines()
	return len(p), nil
}

func (w *sseStreamingResponseWriter) Flush() {
	// Lines are emitted immediately upon newline receipt inside Write.
}

func (w *sseStreamingResponseWriter) drainLines() {
	for {
		data := w.lineBuf.Bytes()
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			return
		}
		line := string(data[:idx])
		w.lineBuf.Next(idx + 1)
		w.parser.consumeLine(line)
	}
}

func (w *sseStreamingResponseWriter) flushRemaining() {
	if w.isSSE && w.lineBuf.Len() > 0 {
		w.parser.consumeLine(w.lineBuf.String())
		w.lineBuf.Reset()
	}
}

func (w *sseStreamingResponseWriter) finalizeResult() *service.ClientV1AgentCompletionResult {
	return w.parser.finalize()
}

func parseOpenAIJSONCompletion(raw []byte, onText, onReasoning func(string)) (*service.ClientV1AgentCompletionResult, error) {
	var parsed struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
				Reasoning        string `json:"reasoning"`
				ToolCalls        []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	res := &service.ClientV1AgentCompletionResult{FinishReason: "stop"}
	if len(parsed.Choices) == 0 {
		return res, nil
	}
	ch := parsed.Choices[0]
	res.FinishReason = ch.FinishReason
	res.Content = ch.Message.Content
	res.Reasoning = ch.Message.ReasoningContent
	if res.Reasoning == "" {
		res.Reasoning = ch.Message.Reasoning
	}
	if res.Reasoning != "" && onReasoning != nil {
		onReasoning(res.Reasoning)
	}
	if res.Content != "" && onText != nil {
		onText(res.Content)
	}
	for _, tc := range ch.Message.ToolCalls {
		res.ToolCalls = append(res.ToolCalls, service.ClientV1AgentToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: tc.Function.Arguments,
		})
	}
	return res, nil
}

func parseOpenAISSECompletion(raw []byte, onText, onReasoning func(string)) (*service.ClientV1AgentCompletionResult, error) {
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	parser := newOpenAISSEParserState(onText, onReasoning)
	for scanner.Scan() {
		parser.consumeLine(scanner.Text())
	}
	return parser.finalize(), nil
}

func imageSizeToAspectRatio(size string) string {
	trimmed := strings.TrimSpace(size)
	switch trimmed {
	case "1024x1024", "2048x2048", "4096x4096":
		return "1:1"
	case "1536x1024", "1920x1080":
		return "16:9"
	case "1024x1536", "1080x1920":
		return "9:16"
	case "1024x768":
		return "4:3"
	case "768x1024":
		return "3:4"
	}
	if strings.Contains(trimmed, ":") {
		return trimmed
	}
	return ""
}

func isSucceededTaskStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "succeeded", "success", "completed", "done":
		return true
	default:
		return false
	}
}

func isFailedTaskStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "failed", "failure", "error", "cancelled", "canceled":
		return true
	default:
		return false
	}
}

func (b *ginClientV1AgentBackend) GenerateImage(ctx context.Context, modelName, prompt, size string) ([]byte, string, error) {
	payload := map[string]any{
		"model":  modelName,
		"prompt": prompt,
		"n":      1,
	}
	if trimmedSize := strings.TrimSpace(size); trimmedSize != "" {
		payload["size"] = trimmedSize
		if ratio := imageSizeToAspectRatio(trimmedSize); ratio != "" {
			payload["aspect_ratio"] = ratio
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	rec, err := b.dispatch(ctx, http.MethodPost, "/llm/v1/images/generations", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	if rec.Code < 200 || rec.Code >= 300 {
		return nil, "", &service.ClientV1AgentHTTPError{StatusCode: rec.Code, Message: extractUpstreamErrorMessage(rec.Body.Bytes())}
	}
	return b.resolveImageResponse(ctx, rec.Body.Bytes())
}

func (b *ginClientV1AgentBackend) EditImage(ctx context.Context, modelName, prompt string, imageBytes []byte, imageMime, size string) ([]byte, string, error) {
	if imageMime == "" {
		imageMime = "image/png"
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	_ = writer.WriteField("model", modelName)
	_ = writer.WriteField("prompt", prompt)
	_ = writer.WriteField("n", "1")
	if trimmedSize := strings.TrimSpace(size); trimmedSize != "" {
		_ = writer.WriteField("size", trimmedSize)
		if ratio := imageSizeToAspectRatio(trimmedSize); ratio != "" {
			_ = writer.WriteField("aspect_ratio", ratio)
		}
	}
	hdr := make(textproto.MIMEHeader)
	hdr.Set("Content-Disposition", `form-data; name="image"; filename="image`+extensionForMime(imageMime)+`"`)
	hdr.Set("Content-Type", imageMime)
	part, err := writer.CreatePart(hdr)
	if err != nil {
		return nil, "", err
	}
	_, _ = part.Write(imageBytes)
	_ = writer.Close()

	rec, err := b.dispatch(ctx, http.MethodPost, "/llm/v1/images/edits", writer.FormDataContentType(), &buf)
	if err != nil {
		return nil, "", err
	}
	if rec.Code == http.StatusBadRequest || rec.Code == http.StatusUnsupportedMediaType {
		// Fall back to JSON edits body for plugins (e.g. cangyuan-image) expecting JSON image URLs.
		jsonPayload := map[string]any{
			"model":  modelName,
			"prompt": prompt,
			"n":      1,
			"image":  "data:" + imageMime + ";base64," + base64.StdEncoding.EncodeToString(imageBytes),
		}
		if trimmedSize := strings.TrimSpace(size); trimmedSize != "" {
			jsonPayload["size"] = trimmedSize
			if ratio := imageSizeToAspectRatio(trimmedSize); ratio != "" {
				jsonPayload["aspect_ratio"] = ratio
			}
		}
		encoded, marshalErr := json.Marshal(jsonPayload)
		if marshalErr != nil {
			return nil, "", marshalErr
		}
		recJSON, errJSON := b.dispatch(ctx, http.MethodPost, "/llm/v1/images/edits", "application/json", bytes.NewReader(encoded))
		if errJSON == nil && recJSON.Code >= 200 && recJSON.Code < 300 {
			return b.resolveImageResponse(ctx, recJSON.Body.Bytes())
		}
		if errJSON == nil && recJSON != nil {
			rec = recJSON
		}
	}
	if rec.Code < 200 || rec.Code >= 300 {
		return nil, "", &service.ClientV1AgentHTTPError{StatusCode: rec.Code, Message: extractUpstreamErrorMessage(rec.Body.Bytes())}
	}
	return b.resolveImageResponse(ctx, rec.Body.Bytes())
}

func (b *ginClientV1AgentBackend) resolveImageResponse(ctx context.Context, raw []byte) ([]byte, string, error) {
	if data, mimeType, err := b.extractImagePayload(ctx, raw); err == nil {
		return data, mimeType, nil
	}
	taskID := extractTaskID(raw)
	if taskID == "" {
		return nil, "", errors.New("empty image generation response")
	}
	var root map[string]any
	_ = json.Unmarshal(raw, &root)
	status := strings.ToLower(strings.TrimSpace(nestedString(root, "status")))
	if status == "" {
		status = strings.ToLower(strings.TrimSpace(nestedString(root, "data", "status")))
	}
	if isFailedTaskStatus(status) {
		msg := extractUpstreamErrorMessage(raw)
		if msg == "" {
			msg = "image generation failed"
		}
		return nil, "", errors.New(msg)
	}

	if isSucceededTaskStatus(status) {
		if data, mimeType, err := b.downloadImageContent(ctx, taskID); err == nil {
			return data, mimeType, nil
		}
	}

	interval := b.imagePollInterval
	if interval <= 0 {
		interval = defaultImagePollInterval
	}
	timeout := b.imagePollTimeout
	if timeout <= 0 {
		timeout = defaultImagePollTimeout
	}
	deadline := time.Now().Add(timeout)

	for {
		if time.Now().After(deadline) {
			return nil, "", errors.New("image generation timed out")
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, "", ctx.Err()
		case <-timer.C:
		}
		rec, err := b.dispatch(ctx, http.MethodGet, "/llm/v1/images/"+url.PathEscape(taskID), "", nil)
		if err != nil {
			return nil, "", err
		}
		if rec.Code < 200 || rec.Code >= 300 {
			return nil, "", &service.ClientV1AgentHTTPError{StatusCode: rec.Code, Message: extractUpstreamErrorMessage(rec.Body.Bytes())}
		}
		pollRaw := rec.Body.Bytes()
		var pollRoot map[string]any
		_ = json.Unmarshal(pollRaw, &pollRoot)
		pollStatus := strings.ToLower(strings.TrimSpace(nestedString(pollRoot, "status")))
		if pollStatus == "" {
			pollStatus = strings.ToLower(strings.TrimSpace(nestedString(pollRoot, "data", "status")))
		}
		if isFailedTaskStatus(pollStatus) {
			msg := extractUpstreamErrorMessage(pollRaw)
			if msg == "" {
				msg = "image generation failed"
			}
			return nil, "", errors.New(msg)
		}
		if isSucceededTaskStatus(pollStatus) {
			if data, mimeType, err := b.extractImagePayload(ctx, pollRaw); err == nil {
				return data, mimeType, nil
			}
			return b.downloadImageContent(ctx, taskID)
		}
	}
}

func (b *ginClientV1AgentBackend) downloadImageContent(ctx context.Context, taskID string) ([]byte, string, error) {
	rec, err := b.dispatch(ctx, http.MethodGet, "/llm/v1/images/"+url.PathEscape(taskID)+"/content?index=0", "", nil)
	if err != nil {
		return nil, "", err
	}
	if rec.Code < 200 || rec.Code >= 300 {
		msg := extractUpstreamErrorMessage(rec.Body.Bytes())
		if msg == "" {
			msg = fmt.Sprintf("failed to download image content (HTTP %d)", rec.Code)
		}
		return nil, "", errors.New(msg)
	}
	data := rec.Body.Bytes()
	if len(data) == 0 {
		return nil, "", errors.New("image content response is empty")
	}
	mt := strings.TrimSpace(rec.Header().Get("Content-Type"))
	if mt == "" || strings.HasPrefix(strings.ToLower(mt), "application/octet-stream") {
		mt = http.DetectContentType(data)
	}
	if mt == "" {
		mt = "image/png"
	}
	return data, mt, nil
}

func (b *ginClientV1AgentBackend) extractImagePayload(ctx context.Context, raw []byte) ([]byte, string, error) {
	var parsed struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
			URL     string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Data) == 0 {
		return nil, "", errors.New("empty image generation response")
	}
	first := parsed.Data[0]
	if first.B64JSON != "" {
		decoded, err := base64.StdEncoding.DecodeString(first.B64JSON)
		if err != nil {
			return nil, "", err
		}
		return decoded, http.DetectContentType(decoded), nil
	}
	if first.URL != "" {
		return b.downloadMediaURL(ctx, first.URL, "image/png")
	}
	return nil, "", errors.New("image response missing payload")
}

func (b *ginClientV1AgentBackend) SubmitVideo(ctx context.Context, modelName, prompt, aspectRatio string, durationSec int, refImageBytes []byte, refImageMime, refImageURL string) (string, string, error) {
	// Primary: JSON /llm/v1/videos (required by supplier video plugins).
	jsonPayload := map[string]any{
		"model":  modelName,
		"prompt": prompt,
	}
	if durationSec > 0 {
		jsonPayload["seconds"] = durationSec
	}
	if trimmedRatio := strings.TrimSpace(aspectRatio); trimmedRatio != "" {
		jsonPayload["aspect_ratio"] = trimmedRatio
		jsonPayload["size"] = trimmedRatio
	}
	if trimmedURL := strings.TrimSpace(refImageURL); trimmedURL != "" {
		jsonPayload["first_frame"] = trimmedURL
	} else if len(refImageBytes) > 0 {
		mimeType := refImageMime
		if mimeType == "" {
			mimeType = "image/png"
		}
		jsonPayload["first_frame"] = "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(refImageBytes)
	}
	encodedJSON, err := json.Marshal(jsonPayload)
	if err != nil {
		return "", "", err
	}
	rec, err := b.dispatch(ctx, http.MethodPost, "/llm/v1/videos", "application/json", bytes.NewReader(encodedJSON))
	if err == nil && rec.Code >= 200 && rec.Code < 300 {
		if taskID := extractTaskID(rec.Body.Bytes()); taskID != "" {
			return taskID, "openai", nil
		}
	}

	// Fallback to OpenAI Videos multipart only when the upstream explicitly rejects JSON/requires multipart.
	shouldRetryMultipart := err == nil && (rec.Code == http.StatusUnsupportedMediaType ||
		(rec.Code == http.StatusBadRequest && strings.Contains(strings.ToLower(extractUpstreamErrorMessage(rec.Body.Bytes())), "multipart")))
	if shouldRetryMultipart {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		_ = writer.WriteField("model", modelName)
		_ = writer.WriteField("prompt", prompt)
		if durationSec > 0 {
			_ = writer.WriteField("seconds", fmt.Sprintf("%d", durationSec))
		}
		if aspectRatio != "" {
			_ = writer.WriteField("size", aspectRatio)
		}
		if len(refImageBytes) > 0 {
			mimeType := refImageMime
			if mimeType == "" {
				mimeType = "image/png"
			}
			hdr := make(textproto.MIMEHeader)
			hdr.Set("Content-Disposition", `form-data; name="input_reference"; filename="ref`+extensionForMime(mimeType)+`"`)
			hdr.Set("Content-Type", mimeType)
			if part, partErr := writer.CreatePart(hdr); partErr == nil {
				_, _ = part.Write(refImageBytes)
			}
		}
		_ = writer.Close()
		recMP, errMP := b.dispatch(ctx, http.MethodPost, "/llm/v1/videos", writer.FormDataContentType(), &buf)
		if errMP == nil && recMP.Code >= 200 && recMP.Code < 300 {
			if taskID := extractTaskID(recMP.Body.Bytes()); taskID != "" {
				return taskID, "openai", nil
			}
		}
		if errMP == nil && recMP != nil {
			rec = recMP
		}
	}

	// Fallback to NewAPI video JSON route on 404/405.
	if err != nil || (rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed) {
		if rec != nil {
			return "", "", &service.ClientV1AgentHTTPError{StatusCode: rec.Code, Message: extractUpstreamErrorMessage(rec.Body.Bytes())}
		}
		return "", "", err
	}

	jsonBody := map[string]any{
		"model":        modelName,
		"prompt":       prompt,
		"aspect_ratio": aspectRatio,
	}
	if durationSec > 0 {
		jsonBody["seconds"] = fmt.Sprintf("%d", durationSec)
	}
	if strings.TrimSpace(refImageURL) != "" {
		jsonBody["image_urls"] = []string{strings.TrimSpace(refImageURL)}
	} else if len(refImageBytes) > 0 {
		mimeType := refImageMime
		if mimeType == "" {
			mimeType = "image/png"
		}
		jsonBody["image_urls"] = []string{"data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(refImageBytes)}
	}
	encoded, _ := json.Marshal(jsonBody)
	rec2, err := b.dispatch(ctx, http.MethodPost, "/llm/v1/video/generations", "application/json", bytes.NewReader(encoded))
	if err != nil {
		return "", "", err
	}
	if rec2.Code < 200 || rec2.Code >= 300 {
		return "", "", &service.ClientV1AgentHTTPError{StatusCode: rec2.Code, Message: extractUpstreamErrorMessage(rec2.Body.Bytes())}
	}
	taskID := extractTaskID(rec2.Body.Bytes())
	if taskID == "" {
		return "", "", errors.New("video task id missing from response")
	}
	return taskID, "newapi", nil
}

func (b *ginClientV1AgentBackend) PollVideo(ctx context.Context, taskID, protocol string) (*service.ClientV1VideoPollResult, error) {
	path := "/llm/v1/videos/" + url.PathEscape(taskID)
	if strings.ToLower(strings.TrimSpace(protocol)) == "newapi" {
		path = "/llm/v1/video/generations/" + url.PathEscape(taskID)
	}
	rec, err := b.dispatch(ctx, http.MethodGet, path, "", nil)
	if err != nil {
		return nil, err
	}
	if rec.Code < 200 || rec.Code >= 300 {
		return nil, &service.ClientV1AgentHTTPError{StatusCode: rec.Code, Message: extractUpstreamErrorMessage(rec.Body.Bytes())}
	}
	var root map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &root)
	status := strings.ToLower(strings.TrimSpace(nestedString(root, "status")))
	if status == "" {
		status = strings.ToLower(strings.TrimSpace(nestedString(root, "data", "status")))
	}
	progress := nestedFloat(root, "progress")
	if progress > 1 {
		progress = progress / 100.0
	}
	res := &service.ClientV1VideoPollResult{
		Status:   status,
		Progress: progress,
	}
	if isFailedTaskStatus(status) {
		res.ErrorMsg = extractUpstreamErrorMessage(rec.Body.Bytes())
		return res, nil
	}
	if isSucceededTaskStatus(status) {
		videoURL := nestedString(root, "video_url")
		if videoURL == "" {
			videoURL = nestedString(root, "data", "video_url")
		}
		if videoURL == "" {
			videoURL = nestedString(root, "data", "output", "url")
		}
		if videoURL == "" && strings.ToLower(strings.TrimSpace(protocol)) != "newapi" {
			// Download directly via in-process /llm/v1/videos/:task_id/content
			recC, err := b.dispatch(ctx, http.MethodGet, "/llm/v1/videos/"+url.PathEscape(taskID)+"/content", "", nil)
			if err != nil {
				return nil, err
			}
			if recC.Code < 200 || recC.Code >= 300 {
				return nil, fmt.Errorf("failed to download video content (HTTP %d)", recC.Code)
			}
			res.VideoBytes = recC.Body.Bytes()
			res.MimeType = recC.Header().Get("Content-Type")
			if res.MimeType == "" {
				res.MimeType = "video/mp4"
			}
			res.Progress = 1
			return res, nil
		}
		if videoURL != "" {
			data, mimeType, err := b.downloadMediaURL(ctx, videoURL, "video/mp4")
			if err != nil {
				return nil, err
			}
			res.VideoBytes = data
			res.MimeType = mimeType
			res.Progress = 1
		}
	}
	return res, nil
}

func (b *ginClientV1AgentBackend) downloadMediaURL(ctx context.Context, rawURL, fallbackMime string) ([]byte, string, error) {
	if strings.HasPrefix(rawURL, "/") || (b.origin != "" && strings.HasPrefix(rawURL, b.origin+"/")) {
		path := rawURL
		if b.origin != "" {
			path = strings.TrimPrefix(rawURL, b.origin)
		}
		if !strings.HasPrefix(path, "/llm/") {
			path = strings.Replace(path, "/v1/videos/", "/llm/v1/videos/", 1)
			path = strings.Replace(path, "/v1/images/", "/llm/v1/images/", 1)
		}
		rec, err := b.dispatch(ctx, http.MethodGet, path, "", nil)
		if err != nil {
			return nil, "", err
		}
		if rec.Code < 200 || rec.Code >= 300 {
			return nil, "", fmt.Errorf("media download failed (HTTP %d)", rec.Code)
		}
		mt := rec.Header().Get("Content-Type")
		if mt == "" {
			mt = fallbackMime
		}
		return rec.Body.Bytes(), mt, nil
	}
	if _, err := service.ValidateClientV1FetchURL(ctx, rawURL); err != nil {
		return nil, "", err
	}
	client := &http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("media download failed (HTTP %d)", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCloudAssetBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxCloudAssetBytes {
		return nil, "", errors.New("media file exceeds 30MB limit")
	}
	mt := resp.Header.Get("Content-Type")
	if mt == "" {
		mt = fallbackMime
	}
	return data, mt, nil
}

func (b *ginClientV1AgentBackend) WebSearch(ctx context.Context, query string, maxResults int) ([]service.ClientV1WebSearchResult, error) {
	return service.DefaultClientV1WebSearch(ctx, query, maxResults)
}

func (b *ginClientV1AgentBackend) WebFetch(ctx context.Context, rawURL string) (string, string, error) {
	return service.DefaultClientV1WebFetch(ctx, rawURL)
}

func (b *ginClientV1AgentBackend) SaveAsset(userID int, convID, kind, name, mimeType string, data []byte, meta map[string]any) (string, string, error) {
	asset, err := saveClientV1CloudAsset(userID, convID, kind, name, mimeType, data, meta)
	if err != nil {
		return "", "", err
	}
	return asset.Id, BuildClientV1CloudAssetURL(b.origin, userID, asset.Id), nil
}

func (b *ginClientV1AgentBackend) SignAssetURL(userID int, assetID string) string {
	aid := strings.TrimSpace(assetID)
	origin := strings.TrimSpace(b.origin)
	if aid == "" || (!strings.HasPrefix(origin, "http://") && !strings.HasPrefix(origin, "https://")) {
		return ""
	}
	return BuildClientV1CloudAssetURL(origin, userID, aid)
}

func (b *ginClientV1AgentBackend) LoadUserAsset(userID int, assetID string) ([]byte, string, error) {
	asset, err := model.GetClientCloudAssetForUser(userID, assetID)
	if err != nil {
		return nil, "", err
	}
	return readClientCloudAsset(context.Background(), asset)
}

func readClientCloudAsset(ctx context.Context, asset *model.ClientCloudAsset) ([]byte, string, error) {
	if strings.HasPrefix(asset.StoragePath, "s3:") {
		s3Cfg := service.LoadClientV1S3ConfigFromEnv()
		if !s3Cfg.IsConfigured() {
			return nil, "", errors.New("S3 storage is not configured")
		}
		s3Client := service.NewClientV1S3Client(s3Cfg)
		resp, err := s3Client.GetObject(ctx, strings.TrimPrefix(asset.StoragePath, "s3:"), "")
		if err != nil {
			return nil, "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, "", fmt.Errorf("S3 GetObject failed (HTTP %d)", resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxCloudAssetBytes+1))
		if err != nil {
			return nil, "", err
		}
		return data, asset.MimeType, nil
	}
	fullPath, err := resolveSafeAssetFilePath(clientV1AssetRootDir(), asset.UserId, asset.Id)
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, "", err
	}
	return data, asset.MimeType, nil
}

func (b *ginClientV1AgentBackend) BuildDocument(ctx context.Context, req service.ClientV1DocumentRequest) (*service.ClientV1DocumentOutput, error) {
	return service.ExecuteClientV1DocumentSandbox(ctx, req)
}

func (b *ginClientV1AgentBackend) ListCatalogModels(userID int) (imageModels, videoModels []string) {
	cfg := service.GetClientV1ModelCatalogConfig()
	curated := make([]service.ClientV1ModelConfigEntry, len(cfg.Models))
	copy(curated, cfg.Models)
	sort.SliceStable(curated, func(i, j int) bool {
		return curated[i].SortOrder < curated[j].SortOrder
	})

	filterByUser := false
	var usableGroups map[string]string
	hasActiveSub := false
	if model.DB != nil && userID > 0 {
		if user, err := model.GetUserById(userID, false); err == nil && user != nil {
			filterByUser = true
			usableGroups = service.GetUserUsableGroups(user.Group)
			if activeSubs, subErr := model.GetAllActiveUserSubscriptions(userID); subErr == nil && len(activeSubs) > 0 {
				hasActiveSub = true
			}
		}
	}

	suppressedOrSeen := make(map[string]struct{}, len(curated))
	seenImage := make(map[string]struct{})
	seenVideo := make(map[string]struct{})
	appendUnique := func(cat, modelID string) {
		id := strings.TrimSpace(modelID)
		if id == "" {
			return
		}
		switch cat {
		case "image":
			if _, ok := seenImage[id]; !ok {
				seenImage[id] = struct{}{}
				imageModels = append(imageModels, id)
			}
		case "video":
			if _, ok := seenVideo[id]; !ok {
				seenVideo[id] = struct{}{}
				videoModels = append(videoModels, id)
			}
		}
	}

	for _, entry := range curated {
		suppressedOrSeen[entry.ID] = struct{}{}
		if !entry.Enabled {
			continue
		}
		if filterByUser {
			if entry.RequireSubscription && !hasActiveSub {
				continue
			}
			if !clientV1GroupAllowed(entry.AllowedGroups, usableGroups, false) {
				continue
			}
		}
		cat := service.NormalizeClientV1Category(entry.Category)
		if cat == "" {
			cat = service.InferClientV1ModelCategory(entry.ModelID, nil, strings.Join(entry.Tags, ","), false, false)
		}
		appendUnique(cat, entry.ModelID)
	}
	if cfg.SyncPricingEnabled {
		for _, item := range model.GetPricing() {
			if _, exists := suppressedOrSeen[item.ModelName]; exists {
				continue
			}
			if filterByUser && !clientV1GroupAllowed(item.EnableGroup, usableGroups, false) {
				continue
			}
			cat := service.InferClientV1ModelCategory(
				item.ModelName,
				item.SupportedEndpointTypes,
				item.Tags,
				item.ImageRatio != nil,
				item.AudioRatio != nil,
			)
			appendUnique(cat, item.ModelName)
		}
	}
	return imageModels, videoModels
}

func extractTaskID(raw []byte) string {
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return ""
	}
	for _, path := range [][]string{{"id"}, {"task_id"}, {"data", "id"}, {"data", "task_id"}} {
		if v := strings.TrimSpace(nestedString(root, path...)); v != "" {
			return v
		}
	}
	return ""
}

func extractUpstreamErrorMessage(raw []byte) string {
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return strings.TrimSpace(string(raw))
	}
	if v := nestedString(root, "error", "message"); v != "" {
		return v
	}
	if errStr, ok := root["error"].(string); ok && strings.TrimSpace(errStr) != "" {
		return strings.TrimSpace(errStr)
	}
	if v := nestedString(root, "fail_reason"); v != "" {
		return v
	}
	if v := nestedString(root, "data", "fail_reason"); v != "" {
		return v
	}
	if v := nestedString(root, "message"); v != "" {
		return v
	}
	return ""
}

func nestedString(root map[string]any, keys ...string) string {
	var cur any = root
	for _, k := range keys {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = m[k]
	}
	if s, ok := cur.(string); ok {
		return s
	}
	return ""
}

func nestedFloat(root map[string]any, keys ...string) float64 {
	var cur any = root
	for _, k := range keys {
		m, ok := cur.(map[string]any)
		if !ok {
			return 0
		}
		cur = m[k]
	}
	switch v := cur.(type) {
	case float64:
		return v
	case int:
		return float64(v)
	default:
		return 0
	}
}

type cloudAgentRunAccumulator struct {
	mu            sync.Mutex
	userMsg       model.ClientCloudMessage
	assistantID   string
	convID        string
	userID        int
	modelName     string
	content       strings.Builder
	reasoning     strings.Builder
	attachments   []clientV1CloudAttachment
	toolCalls     []clientV1CloudToolCall
	hasAsyncVideo bool
}

func newCloudAgentRunAccumulator(req service.ClientV1AgentRequest) *cloudAgentRunAccumulator {
	var userText string
	var userAtts []clientV1CloudAttachment
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(req.Messages[i].Role), "user") {
			userText = req.Messages[i].Content
			for _, a := range req.Messages[i].Attachments {
				userAtts = append(userAtts, serviceAttachmentToCloudAttachment(a))
			}
			break
		}
	}
	userAttJSON := ""
	if len(userAtts) > 0 {
		if encoded, err := json.Marshal(userAtts); err == nil && len(encoded) <= maxCloudAttachmentsBytes {
			userAttJSON = string(encoded)
		}
	}
	uid := strings.TrimSpace(req.UserMessageID)
	if uid == "" {
		uid = model.NewClientCloudID("u")
	}
	aid := strings.TrimSpace(req.AssistantMessageID)
	if aid == "" {
		aid = model.NewClientCloudID("a")
	}
	now := time.Now().UnixMilli()
	return &cloudAgentRunAccumulator{
		convID:      strings.TrimSpace(req.ConversationID),
		userID:      req.UserID,
		modelName:   strings.TrimSpace(req.Model),
		assistantID: aid,
		userMsg: model.ClientCloudMessage{
			Id:              uid,
			ConversationId:  strings.TrimSpace(req.ConversationID),
			UserId:          req.UserID,
			Role:            "user",
			Content:         userText,
			Model:           strings.TrimSpace(req.Model),
			AttachmentsJson: userAttJSON,
			CreatedAt:       now,
		},
	}
}

func serviceAttachmentToCloudAttachment(a service.ClientV1AgentAttachment) clientV1CloudAttachment {
	return clientV1CloudAttachment{
		Kind:            a.Kind,
		Name:            a.Name,
		MimeType:        a.MimeType,
		DataURL:         a.DataURL,
		TextContent:     a.TextContent,
		TextStatus:      a.TextStatus,
		AssetID:         a.AssetID,
		AssetURL:        a.AssetURL,
		Title:           a.Title,
		TaskID:          a.TaskID,
		Protocol:        a.Protocol,
		Status:          a.Status,
		DurationSeconds: a.DurationSeconds,
		PageCount:       a.PageCount,
		PreviewAssetID:  a.PreviewAssetID,
		PreviewURL:      a.PreviewURL,
		SizeBytes:       a.SizeBytes,
	}
}

func upsertCloudAttachment(list []clientV1CloudAttachment, next clientV1CloudAttachment) []clientV1CloudAttachment {
	if next.TaskID != "" {
		for i := range list {
			if list[i].TaskID == next.TaskID {
				list[i] = next
				return list
			}
		}
	}
	if next.AssetID != "" {
		for i := range list {
			if list[i].AssetID == next.AssetID {
				list[i] = next
				return list
			}
		}
	}
	return append(list, next)
}

func (a *cloudAgentRunAccumulator) apply(ev service.ClientV1AgentEvent) (shouldPersistNow bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch ev.Event {
	case "text":
		if m, ok := ev.Data.(map[string]any); ok {
			if d, ok := m["delta"].(string); ok {
				a.content.WriteString(d)
			}
		}
	case "thinking":
		if m, ok := ev.Data.(map[string]any); ok {
			if d, ok := m["delta"].(string); ok {
				a.reasoning.WriteString(d)
			}
		}
	case "tool_call":
		if m, ok := ev.Data.(map[string]any); ok {
			id, _ := m["id"].(string)
			name, _ := m["name"].(string)
			found := false
			for i := range a.toolCalls {
				if a.toolCalls[i].ID == id && id != "" {
					a.toolCalls[i].Status = "running"
					found = true
					break
				}
			}
			if !found && name != "" {
				a.toolCalls = append(a.toolCalls, clientV1CloudToolCall{ID: id, Name: name, Status: "running"})
			}
		}
	case "tool_progress":
		if m, ok := ev.Data.(map[string]any); ok {
			id, _ := m["id"].(string)
			name, _ := m["name"].(string)
			status, _ := m["status"].(string)
			detail, _ := m["detail"].(string)
			taskID, _ := m["task_id"].(string)
			progress := nestedFloat(m, "progress")
			found := false
			for i := range a.toolCalls {
				if a.toolCalls[i].ID == id && id != "" {
					if status != "" {
						a.toolCalls[i].Status = status
					}
					a.toolCalls[i].Progress = progress
					if taskID != "" {
						a.toolCalls[i].TaskID = taskID
					}
					if detail != "" {
						a.toolCalls[i].Summary = detail
					}
					found = true
					break
				}
			}
			if !found && name != "" {
				a.toolCalls = append(a.toolCalls, clientV1CloudToolCall{
					ID: id, Name: name, Status: status, Summary: detail, Progress: progress, TaskID: taskID,
				})
			}
		}
	case "tool_result":
		if m, ok := ev.Data.(map[string]any); ok {
			id, _ := m["id"].(string)
			name, _ := m["name"].(string)
			okFlag, _ := m["ok"].(bool)
			summary, _ := m["summary"].(string)
			errMsg, _ := m["error"].(string)
			status := "failed"
			prog := 0.0
			if okFlag {
				status = "succeeded"
				prog = 1.0
			}
			found := false
			for i := range a.toolCalls {
				if a.toolCalls[i].ID == id && id != "" {
					a.toolCalls[i].Status = status
					a.toolCalls[i].Summary = summary
					a.toolCalls[i].Error = errMsg
					if okFlag {
						a.toolCalls[i].Progress = 1.0
					}
					found = true
					break
				}
			}
			if !found && name != "" {
				a.toolCalls = append(a.toolCalls, clientV1CloudToolCall{
					ID: id, Name: name, Status: status, Summary: summary, Error: errMsg, Progress: prog,
				})
			}
		}
	case "artifact":
		if att, ok := ev.Data.(service.ClientV1AgentAttachment); ok {
			converted := serviceAttachmentToCloudAttachment(att)
			a.attachments = upsertCloudAttachment(a.attachments, converted)
			if strings.EqualFold(converted.Kind, "video") && strings.TrimSpace(converted.TaskID) != "" {
				a.hasAsyncVideo = true
				shouldPersistNow = true
			}
		}
	}
	return shouldPersistNow
}

func (a *cloudAgentRunAccumulator) hasOutput() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return strings.TrimSpace(a.content.String()) != "" || len(a.attachments) > 0 || len(a.toolCalls) > 0
}

func (a *cloudAgentRunAccumulator) asyncVideoStarted() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hasAsyncVideo
}

func (a *cloudAgentRunAccumulator) persist() {
	if a.convID == "" || model.DB == nil {
		return
	}
	a.mu.Lock()
	userCopy := a.userMsg
	attJSON := ""
	if len(a.attachments) > 0 {
		if encoded, err := json.Marshal(a.attachments); err == nil && len(encoded) <= maxCloudAttachmentsBytes {
			attJSON = string(encoded)
		}
	}
	tcJSON := ""
	if len(a.toolCalls) > 0 {
		if encoded, err := json.Marshal(a.toolCalls); err == nil && len(encoded) <= maxCloudToolCallsBytes {
			tcJSON = string(encoded)
		}
	}
	assistantMsg := model.ClientCloudMessage{
		Id:              a.assistantID,
		ConversationId:  a.convID,
		UserId:          a.userID,
		Role:            "assistant",
		Content:         a.content.String(),
		Reasoning:       a.reasoning.String(),
		Model:           a.modelName,
		AttachmentsJson: attJSON,
		ToolCallsJson:   tcJSON,
		CreatedAt:       userCopy.CreatedAt + 1,
	}
	a.mu.Unlock()

	_, _, _ = model.AppendClientCloudMessages(a.userID, a.convID, []model.ClientCloudMessage{userCopy, assistantMsg})
}

func updatePersistedMediaTaskAttachment(userID int, convID, taskID, status, errorMsg string, completedAtt *clientV1CloudAttachment) {
	if model.DB == nil || userID <= 0 || strings.TrimSpace(taskID) == "" {
		return
	}
	_ = model.UpdateClientCloudMessageByMediaTask(userID, convID, taskID, func(attJSON, tcJSON string) (string, string, bool) {
		changed := false
		nextAttJSON := attJSON
		if strings.TrimSpace(attJSON) != "" {
			var atts []clientV1CloudAttachment
			if err := json.Unmarshal([]byte(attJSON), &atts); err == nil {
				for i := range atts {
					if atts[i].TaskID != taskID {
						continue
					}
					if completedAtt != nil {
						next := *completedAtt
						if next.Title == "" {
							next.Title = atts[i].Title
						}
						if next.DurationSeconds == 0 {
							next.DurationSeconds = atts[i].DurationSeconds
						}
						atts[i] = next
					} else {
						atts[i].Status = status
					}
					changed = true
				}
				if changed {
					if encoded, err := json.Marshal(atts); err == nil {
						nextAttJSON = string(encoded)
					}
				}
			}
		}
		nextTCJSON := tcJSON
		if strings.TrimSpace(tcJSON) != "" {
			var tcs []clientV1CloudToolCall
			if err := json.Unmarshal([]byte(tcJSON), &tcs); err == nil {
				tcChanged := false
				for i := range tcs {
					if tcs[i].TaskID == taskID || (status == "succeeded" && tcs[i].Name == "generate_video") {
						tcs[i].Status = status
						if status == "succeeded" {
							tcs[i].Progress = 1.0
							tcs[i].Error = ""
						} else if errorMsg != "" {
							tcs[i].Error = errorMsg
						}
						tcChanged = true
					}
				}
				if tcChanged {
					if encoded, err := json.Marshal(tcs); err == nil {
						nextTCJSON = string(encoded)
						changed = true
					}
				}
			}
		}
		return nextAttJSON, nextTCJSON, changed
	})
}

// ClientV1CloudAgentRun handles POST /api/v1/cloud-agent/runs (SSE stream).
func ClientV1CloudAgentRun(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	var input struct {
		service.ClientV1AgentRequest
		WorkspaceID string `json:"workspace_id"`
	}
	if err := common.DecodeJson(c.Request.Body, &input); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	req := input.ClientV1AgentRequest
	if len(req.Messages) == 0 {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "messages is required")
		return
	}
	req.UserID = userID
	req.ConversationID = strings.TrimSpace(req.ConversationID)
	if input.WorkspaceID != "" && (req.ConversationID == "" || model.DB == nil) {
		invalidWorkspace(c)
		return
	}
	if req.ConversationID != "" && model.DB != nil {
		instructions, err := model.ClientCloudRunInstructions(userID, req.ConversationID, input.WorkspaceID)
		if err != nil {
			cloudWorkspaceFailure(c, err)
			return
		}
		if instructions != "" {
			req.SystemPrompt = strings.TrimSpace(req.SystemPrompt + "\n\nWorkspace instructions:\n" + instructions)
		}
	}
	origin := resolveClientV1Origin(c)
	jwt := clientV1BearerToken(c)
	backend := defaultAgentBackend(c, jwt, origin)

	// When no conversation_id or DB is configured, stream synchronously inline.
	if strings.TrimSpace(req.ConversationID) == "" || model.DB == nil {
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Header("Cache-Control", "no-cache")
		c.Header("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)
		flusher, _ := c.Writer.(http.Flusher)
		writeEvent := func(ev service.ClientV1AgentEvent) {
			data, err := json.Marshal(ev.Data)
			if err != nil {
				return
			}
			_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", ev.Event, data)
			if flusher != nil {
				flusher.Flush()
			}
		}
		_ = service.RunClientV1CloudAgent(c.Request.Context(), backend, req, writeEvent)
		return
	}

	// Detached background execution: closing the HTTP stream (switching chats / backgrounding)
	// never kills an in-flight agent run or video poll, and results are persisted idempotently.
	acc := newCloudAgentRunAccumulator(req)
	hasExplicitMsgID := strings.TrimSpace(req.AssistantMessageID) != ""

	var (
		queueMu    sync.Mutex
		queue      []service.ClientV1AgentEvent
		clientGone atomic.Bool
	)
	notifyCh := make(chan struct{}, 1)
	runDone := make(chan struct{})
	runCtx, runCancel := context.WithTimeout(context.Background(), 10*time.Minute)
	var runHandle *cloudAgentRunHandle
	if hasExplicitMsgID {
		runCtx = context.WithValue(runCtx, service.ClientV1CloudAgentRunKey{}, true)
		runHandle = &cloudAgentRunHandle{cancel: runCancel, done: runDone}
		if !registerCloudAgentRun(userID, req.AssistantMessageID, runHandle) {
			runCancel()
			clientV1Fail(c, http.StatusConflict, clientV1ErrConflict, "cloud agent run is already active")
			return
		}
	}
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	flusher, _ := c.Writer.(http.Flusher)

	enqueue := func(ev service.ClientV1AgentEvent) {
		if clientGone.Load() {
			return
		}
		queueMu.Lock()
		queue = append(queue, ev)
		queueMu.Unlock()
		select {
		case notifyCh <- struct{}{}:
		default:
		}
	}

	drainQueue := func() {
		for {
			queueMu.Lock()
			if len(queue) == 0 {
				queueMu.Unlock()
				return
			}
			batch := queue
			queue = nil
			queueMu.Unlock()
			for _, ev := range batch {
				data, err := json.Marshal(ev.Data)
				if err != nil {
					continue
				}
				if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", ev.Event, data); err != nil {
					clientGone.Store(true)
					return
				}
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
	}

	go func() {
		if runHandle != nil {
			defer unregisterCloudAgentRun(userID, req.AssistantMessageID, runHandle)
		}
		defer close(runDone)
		defer runCancel()
		_ = service.RunClientV1CloudAgent(runCtx, backend, req, func(ev service.ClientV1AgentEvent) {
			if runHandle != nil && (ev.Event == "done" || ev.Event == "error") && runHandle.finish() {
				return
			}
			if acc.apply(ev) {
				acc.persist()
			}
			enqueue(ev)
		})
		// Cancellation can also cause the service to return without any terminal event.
		wasCancelled := runHandle != nil && runHandle.finish()
		if hasExplicitMsgID || (clientGone.Load() && acc.hasOutput()) || acc.asyncVideoStarted() {
			acc.persist()
		}
		if wasCancelled {
			enqueue(service.ClientV1AgentEvent{Event: "done", Data: map[string]any{"finish_reason": "cancelled"}})
		}
	}()

	reqCtx := c.Request.Context()
	for {
		select {
		case <-reqCtx.Done():
			clientGone.Store(true)
			return
		case <-notifyCh:
			drainQueue()
		case <-runDone:
			drainQueue()
			return
		}
	}
}

// ClientV1CloudAgentCancel cancels a detached run created by the authenticated
// caller. It is intentionally idempotent: a completed or unknown run is
// reported as already_finished, so old clients can ignore the endpoint when
// they have already closed their local stream.
func ClientV1CloudAgentCancel(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	assistantID := strings.TrimSpace(c.Param("assistant_message_id"))
	if assistantID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "assistant_message_id is required")
		return
	}
	clientV1OK(c, map[string]any{"status": cancelCloudAgentRun(userID, assistantID)})
}

// ClientV1CloudAgentPollMediaTask handles GET /api/v1/cloud-agent/media-tasks/:task_id.
func ClientV1CloudAgentPollMediaTask(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	taskID := strings.TrimSpace(c.Param("task_id"))
	if taskID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "task_id is required")
		return
	}
	protocol := strings.TrimSpace(c.Query("protocol"))
	if protocol == "" {
		protocol = "openai"
	}
	conversationID := strings.TrimSpace(c.Query("conversation_id"))
	origin := resolveClientV1Origin(c)
	jwt := clientV1BearerToken(c)
	backend := defaultAgentBackend(c, jwt, origin)

	res, err := backend.PollVideo(c.Request.Context(), taskID, protocol)
	if err != nil {
		clientV1Fail(c, http.StatusBadGateway, 50200, err.Error())
		return
	}
	status := strings.ToLower(strings.TrimSpace(res.Status))
	if isFailedTaskStatus(status) {
		updatePersistedMediaTaskAttachment(userID, conversationID, taskID, "failed", res.ErrorMsg, nil)
		clientV1OK(c, gin.H{
			"status":   "failed",
			"progress": res.Progress,
			"error":    res.ErrorMsg,
		})
		return
	}
	if isSucceededTaskStatus(status) && len(res.VideoBytes) > 0 {
		mimeType := res.MimeType
		if mimeType == "" {
			mimeType = "video/mp4"
		}
		ext := ".mp4"
		if strings.Contains(strings.ToLower(mimeType), "webm") {
			ext = ".webm"
		}
		name := "generated" + ext
		assetID, assetURL, saveErr := backend.SaveAsset(userID, conversationID, "video", name, mimeType, res.VideoBytes, map[string]any{
			"task_id":  taskID,
			"protocol": protocol,
		})
		if saveErr != nil {
			clientV1Fail(c, http.StatusInternalServerError, 50000, saveErr.Error())
			return
		}
		att := clientV1CloudAttachment{
			Kind:     "video",
			Name:     name,
			MimeType: mimeType,
			AssetID:  assetID,
			AssetURL: assetURL,
			TaskID:   taskID,
			Protocol: protocol,
			Status:   "succeeded",
		}
		updatePersistedMediaTaskAttachment(userID, conversationID, taskID, "succeeded", "", &att)
		clientV1OK(c, gin.H{
			"status":     "succeeded",
			"progress":   1,
			"attachment": att,
		})
		return
	}
	clientV1OK(c, gin.H{
		"status":   "running",
		"progress": res.Progress,
	})
}
