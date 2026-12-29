package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/MoeForge/moego/base64"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/relay"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

var (
	asyncRelayTimeout    = 10 * time.Minute
	launchAsyncRelayTask = func(fn func()) { go fn() }
	asyncRelayRunner     = relayWithMetrics
)

// A 2xx reply is provisional until its payload is usable and the task's
// terminal update wins. Only an attempt not already sampled by the retry loop
// has a nonzero attemptStart.
type asyncRelayMetrics struct {
	sample       perfmetrics.Sample
	eligible     bool
	attemptStart time.Time
}

func (m asyncRelayMetrics) record(status model.TaskStatus) {
	if !m.eligible {
		return
	}
	sample := m.sample
	sample.Success = sample.Success && status == model.TaskStatusSuccess
	perfmetrics.Record(sample)
	if !m.attemptStart.IsZero() {
		service.RecordChannelRoutingOutcome(sample.Model, sample.ChannelID, sample.Success, time.Since(m.attemptStart).Milliseconds(), 0, false)
	}
}

func maxAsyncRelayTaskDataBytes() int64 {
	if constant.MaxFileDownloadMB > 0 {
		return int64(constant.MaxFileDownloadMB) * 1024 * 1024
	}
	return 64 << 20
}

// RelayAsyncImage wraps ordinary OpenAI-compatible image relay calls in an
// asynchronous task so clients always use the create -> poll -> download flow.
func RelayAsyncImage(c *gin.Context) {
	serveAsyncOrdinaryRelay(c, types.RelayFormatOpenAIImage, "image", constant.TaskPlatformAsyncImage)
}

// RelayAsyncAudio wraps ordinary OpenAI-compatible audio relay calls
// (speech, transcriptions, translations) in an asynchronous task.
func RelayAsyncAudio(c *gin.Context) {
	serveAsyncOrdinaryRelay(c, types.RelayFormatOpenAIAudio, "audio", constant.TaskPlatformAsyncAudio)
}

func serveAsyncOrdinaryRelay(c *gin.Context, relayFormat types.RelayFormat, objectName string, platform constant.TaskPlatform) {
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		status := http.StatusBadRequest
		if common.IsRequestBodyTooLargeError(err) || errors.Is(err, common.ErrRequestBodyTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		respondAsyncRelayError(c, status, "invalid_request_error", "read_request_body_failed", err.Error())
		return
	}

	req, err := helper.GetAndValidateRequest(c, relayFormat)
	if err != nil {
		status := http.StatusBadRequest
		if common.IsRequestBodyTooLargeError(err) || errors.Is(err, common.ErrRequestBodyTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		respondAsyncRelayError(c, status, "invalid_request_error", "invalid_request", err.Error())
		return
	}

	relayMode := relayconstant.Path2RelayMode(c.Request.URL.Path)
	action := asyncRelayActionForMode(relayMode, objectName)
	audioFormat := ""
	switch typed := req.(type) {
	case *dto.ImageRequest:
		if typed.Stream != nil && *typed.Stream {
			respondAsyncRelayError(c, http.StatusBadRequest, "invalid_request_error", "stream_not_supported", "streaming is not supported; poll GET /v1/images/{id} for task completion")
			return
		}
	case *dto.AudioRequest:
		if strings.EqualFold(strings.TrimSpace(typed.StreamFormat), "sse") {
			respondAsyncRelayError(c, http.StatusBadRequest, "invalid_request_error", "stream_not_supported", "SSE streaming is not supported; poll GET /v1/audio/{id} for task completion")
			return
		}
		audioFormat = strings.TrimSpace(typed.ResponseFormat)
	}

	if _, seekErr := storage.Seek(0, io.SeekStart); seekErr != nil {
		respondAsyncRelayError(c, http.StatusInternalServerError, "server_error", "read_request_body_failed", seekErr.Error())
		return
	}

	originalModel := strings.TrimSpace(common.GetContextKeyString(c, constant.ContextKeyOriginalModel))
	now := time.Now().Unix()
	taskID := model.GenerateTaskID()
	task := &model.Task{
		TaskID:     taskID,
		Platform:   platform,
		UserId:     c.GetInt("id"),
		Group:      common.GetContextKeyString(c, constant.ContextKeyUsingGroup),
		ChannelId:  c.GetInt("channel_id"),
		Quota:      0, // Billing and consume logs remain owned by controller.Relay.
		Action:     action,
		Status:     model.TaskStatusQueued,
		Progress:   "0%",
		SubmitTime: now,
		CreatedAt:  now,
		Properties: model.Properties{
			OriginModelName: originalModel,
		},
		PrivateData: model.TaskPrivateData{
			UpstreamTaskID: taskID,
			NodeName:       common.NodeName,
			Execution:      service.TaskExecutionSnapshotFromContext(c),
		},
	}
	if err := task.InsertWithContext(c.Request.Context()); err != nil {
		logger.LogError(c, common.LogText("insert async relay task error: %s", err.Error()))
		respondAsyncRelayError(c, http.StatusInternalServerError, "server_error", "task_insert_failed", "Failed to create async task")
		return
	}

	bgTimeoutCtx, cancel := context.WithTimeout(context.Background(), asyncRelayTimeout)
	recorder := httptest.NewRecorder()
	bgCtx, _ := gin.CreateTestContext(recorder)
	bgCtx.Keys = make(map[string]any, len(c.Keys))
	maps.Copy(bgCtx.Keys, c.Keys)
	delete(bgCtx.Keys, "request_policy_state")
	if len(c.Params) > 0 {
		bgCtx.Params = append(make(gin.Params, 0, len(c.Params)), c.Params...)
	}

	// Transfer BodyStorage and FileSources ownership to bgCtx so
	// middleware.BodyStorageCleanup does not close them when POST returns.
	fileSourcesKey := string(constant.ContextKeyFileSourcesToCleanup)
	delete(c.Keys, common.KeyBodyStorage)
	delete(c.Keys, fileSourcesKey)

	clonedReq := c.Request.Clone(bgTimeoutCtx)
	clonedReq.Body = io.NopCloser(storage)
	bgCtx.Request = clonedReq

	createResp := map[string]any{
		"id":         task.TaskID,
		"object":     objectName,
		"model":      originalModel,
		"status":     task.Status.ToVideoStatus(),
		"progress":   0,
		"created_at": task.CreatedAt,
	}
	bgTask := *task
	upstreamAddresses := common.UpstreamAddresses(c)
	launchAsyncRelayTask(func() {
		defer cancel()
		defer common.CleanupBodyStorage(bgCtx)
		defer service.CleanupFileSources(bgCtx)
		var metrics asyncRelayMetrics
		var finalized bool
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.LogError(bgTimeoutCtx, common.LogText("async relay task %s panicked: %v", bgTask.TaskID, recovered))
				finalized = finalizeAsyncRelayFailure(&bgTask, model.TaskStatusInProgress, "internal_error", "Internal relay error")
			}
			if finalized {
				metrics.record(bgTask.Status)
			}
		}()

		bgTask.Status = model.TaskStatusInProgress
		bgTask.StartTime = time.Now().Unix()
		bgTask.Progress = "10%"
		fromStatus := model.TaskStatus(model.TaskStatusQueued)
		if won, updateErr := bgTask.UpdateWithStatus(model.TaskStatusQueued); updateErr != nil || !won {
			if updateErr != nil {
				logger.LogError(bgTimeoutCtx, common.LogText("async relay task %s start update failed: %v", bgTask.TaskID, updateErr))
			}
			fromStatus = bgTask.Status
		} else {
			fromStatus = model.TaskStatusInProgress
		}

		asyncRelayRunner(bgCtx, relayFormat, &metrics)
		finalized = persistAsyncRelayOutcome(&bgTask, fromStatus, relayFormat, relayMode, audioFormat, recorder, upstreamAddresses)
	})

	c.JSON(http.StatusOK, createResp)
}

func asyncRelayActionForMode(relayMode int, objectName string) string {
	switch relayMode {
	case relayconstant.RelayModeImagesEdits, relayconstant.RelayModeEdits:
		return "edit_image"
	case relayconstant.RelayModeImagesGenerations:
		return "generate_image"
	case relayconstant.RelayModeAudioTranscription:
		return "audio_transcription"
	case relayconstant.RelayModeAudioTranslation:
		return "audio_translation"
	case relayconstant.RelayModeAudioSpeech:
		return "audio_speech"
	default:
		return objectName
	}
}

func persistAsyncRelayOutcome(
	task *model.Task,
	fromStatus model.TaskStatus,
	relayFormat types.RelayFormat,
	relayMode int,
	audioFormat string,
	recorder *httptest.ResponseRecorder,
	upstreamAddresses []string,
) bool {
	statusCode := recorder.Code
	bodyBytes := recorder.Body.Bytes()
	if statusCode < http.StatusOK || statusCode >= http.StatusMultipleChoices {
		errCode, errMsg := parseAsyncRelayErrorEnvelope(bodyBytes, statusCode, upstreamAddresses)
		return finalizeAsyncRelayFailure(task, fromStatus, errCode, errMsg)
	}

	maxBytes := maxAsyncRelayTaskDataBytes()
	var dataBytes []byte
	var marshalErr error
	switch relayFormat {
	case types.RelayFormatOpenAIImage:
		dataBytes, marshalErr = buildAsyncRelayImageData(bodyBytes)
		if marshalErr != nil {
			return finalizeAsyncRelayFailure(task, fromStatus, "image_generation_failed", marshalErr.Error())
		}
	case types.RelayFormatOpenAIAudio:
		contentType := strings.TrimSpace(recorder.Header().Get("Content-Type"))
		dataBytes, marshalErr = buildAsyncRelayAudioData(relayMode, audioFormat, contentType, bodyBytes)
		if marshalErr != nil {
			return finalizeAsyncRelayFailure(task, fromStatus, "audio_generation_failed", marshalErr.Error())
		}
	default:
		return finalizeAsyncRelayFailure(task, fromStatus, "unsupported_relay_format", "Unsupported async relay format")
	}

	if int64(len(dataBytes)) > maxBytes {
		return finalizeAsyncRelayFailure(task, fromStatus, "result_too_large", "Generated result exceeds maximum storage size")
	}

	task.Status = model.TaskStatusSuccess
	task.Progress = "100%"
	task.FinishTime = time.Now().Unix()
	task.Data = json.RawMessage(dataBytes)
	won, err := task.UpdateWithStatus(fromStatus)
	if err != nil {
		logger.LogError(context.Background(), common.LogText("async relay task %s success update failed: %v", task.TaskID, err))
	}
	return won
}

func buildAsyncRelayImageData(bodyBytes []byte) ([]byte, error) {
	var parsed struct {
		Created int64           `json:"created"`
		Data    json.RawMessage `json:"data"`
		Usage   any             `json:"usage"`
	}
	if err := common.Unmarshal(bodyBytes, &parsed); err != nil {
		return nil, fmt.Errorf("invalid image response body: %w", err)
	}
	var rawItems []map[string]any
	if len(parsed.Data) > 0 {
		switch common.GetJsonType(parsed.Data) {
		case "array":
			if err := common.Unmarshal(parsed.Data, &rawItems); err != nil {
				return nil, fmt.Errorf("invalid image response data array: %w", err)
			}
		case "object":
			var single map[string]any
			if err := common.Unmarshal(parsed.Data, &single); err != nil {
				return nil, fmt.Errorf("invalid image response data object: %w", err)
			}
			rawItems = []map[string]any{single}
		}
	}
	entries := make([]map[string]any, 0, len(rawItems))
	for _, item := range rawItems {
		if item == nil {
			continue
		}
		rawURL, _ := item["url"].(string)
		rawB64, _ := item["b64_json"].(string)
		if strings.TrimSpace(rawURL) == "" && strings.TrimSpace(rawB64) == "" {
			continue
		}
		entries = append(entries, item)
	}
	if len(entries) == 0 {
		return nil, errors.New("image generation returned no image payload")
	}
	payload := relay.AsyncRelayImagePayload{
		Kind:    "image",
		Created: parsed.Created,
		Data:    entries,
		Usage:   parsed.Usage,
	}
	return common.Marshal(payload)
}

func buildAsyncRelayAudioData(relayMode int, audioFormat, contentType string, bodyBytes []byte) ([]byte, error) {
	if relayMode == relayconstant.RelayModeAudioTranscription || relayMode == relayconstant.RelayModeAudioTranslation {
		payload := relay.AsyncRelayAudioPayload{
			Kind:        "audio_text",
			ContentType: contentType,
			BodyBase64:  base64.StdEncoding.EncodeToString(bodyBytes),
		}
		var obj map[string]any
		if common.Unmarshal(bodyBytes, &obj) == nil && obj != nil {
			payload.Result = json.RawMessage(bodyBytes)
			if text, ok := obj["text"].(string); ok {
				payload.Text = text
			}
		} else {
			payload.Text = string(bodyBytes)
		}
		return common.Marshal(payload)
	}
	if len(bodyBytes) == 0 {
		return nil, errors.New("audio generation returned empty body")
	}
	format := strings.TrimSpace(audioFormat)
	if format == "" {
		format = "mp3"
	}
	if strings.TrimSpace(contentType) == "" {
		contentType = audioMimeTypeForFormat(format)
	}
	payload := relay.AsyncRelayAudioPayload{
		Kind:        "audio_speech",
		ContentType: contentType,
		Format:      format,
		AudioBase64: base64.StdEncoding.EncodeToString(bodyBytes),
	}
	return common.Marshal(payload)
}

func parseAsyncRelayErrorEnvelope(bodyBytes []byte, statusCode int, upstreamAddresses []string) (string, string) {
	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	code := "relay_failed"
	message := ""
	if common.Unmarshal(bodyBytes, &envelope) == nil {
		if strings.TrimSpace(envelope.Error.Code) != "" {
			code = strings.TrimSpace(envelope.Error.Code)
		}
		message = strings.TrimSpace(envelope.Error.Message)
	}
	if message == "" {
		preview := strings.TrimSpace(common.LocalLogPreview(string(bodyBytes)))
		if preview != "" {
			message = preview
		} else {
			message = fmt.Sprintf("Request failed with status %d", statusCode)
		}
	}
	message = common.MaskSensitiveInfo(message, upstreamAddresses...)
	return code, message
}

func finalizeAsyncRelayFailure(task *model.Task, fromStatus model.TaskStatus, code, message string) bool {
	if strings.TrimSpace(message) == "" {
		message = "task failed"
	}
	if strings.TrimSpace(code) == "" {
		code = "relay_failed"
	}
	task.Status = model.TaskStatusFailure
	task.Progress = "100%"
	task.FinishTime = time.Now().Unix()
	task.FailReason = message
	payload := map[string]any{
		"error": relay.AsyncRelayError{
			Code:    code,
			Message: message,
		},
	}
	if encoded, err := common.Marshal(payload); err == nil {
		task.Data = json.RawMessage(encoded)
	}
	won, err := task.UpdateWithStatus(fromStatus)
	if err != nil {
		logger.LogError(context.Background(), common.LogText("async relay task %s failure update failed: %v", task.TaskID, err))
	}
	return won
}

func respondAsyncRelayError(c *gin.Context, status int, errType, code, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"message": common.MessageWithRequestId(message, c.GetString(common.RequestIdKey)),
			"type":    errType,
			"code":    code,
		},
	})
}
