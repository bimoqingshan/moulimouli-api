package controller

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/MoeForge/moego/base64"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relay"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// RelayAudioGenerationUnsupported rejects POST /v1/audio/generations requests
// whose model is not claimed by any enabled openai_audio task plugin.
func RelayAudioGenerationUnsupported(c *gin.Context) {
	modelName := strings.TrimSpace(common.GetContextKeyString(c, constant.ContextKeyOriginalModel))
	message := "The requested model does not support /v1/audio/generations"
	if modelName != "" {
		message = fmt.Sprintf("Model %q does not support /v1/audio/generations", modelName)
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
		"message": common.MessageWithRequestId(message, c.GetString(common.RequestIdKey)),
		"type":    "invalid_request_error",
		"code":    "audio_generation_not_supported",
	}})
}

// serveTaskPluginAudioProtocol answers unified Audio API requests claimed by
// a task plugin. Both operations are synchronous from the client's view:
// generate returns unified JSON, speech returns raw audio bytes.
func serveTaskPluginAudioProtocol(c *gin.Context, pinned pluginruntime.PinnedEndpoint, deps pluginProtocolBridgeDeps) {
	deps = deps.withDefaults()
	requestValue, exists := c.Get(pluginruntime.ContextKeyProtocolRequest)
	protocolRequest, ok := requestValue.(pluginruntime.ProtocolRequestContext)
	if !exists || !ok || protocolRequest.Protocol != pinned.Protocol || pinned.Plugin == nil {
		respondPluginProtocolError(c, http.StatusInternalServerError, "task_protocol_error", "Task protocol request failed")
		return
	}
	clientRequest := c.Request
	var relayInfo *relaycommon.RelayInfo
	var relayInfoErr error
	var outcome *taskSubmissionOutcome
	var taskErr *dto.TaskError
	defer func() {
		requestplugin.Report(c, types.RelayFormatTask, relayInfo, nil, taskReportError(taskErr))
	}()
	func() {
		submissionContext, cancelSubmission := context.WithTimeout(
			context.WithoutCancel(clientRequest.Context()),
			deps.submissionTimeout,
		)
		c.Request = clientRequest.Clone(submissionContext)
		defer func() {
			c.Request = clientRequest
			cancelSubmission()
		}()

		relayInfo, relayInfoErr = relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
		if relayInfoErr != nil {
			return
		}
		relayInfo.IsStream = false
		relayInfo.OriginModelName = c.GetString("resolved_task_model")
		if action := c.GetString("task_action"); action != "" {
			relayInfo.Action = action
		}
		if taskErr = relay.ResolveOriginTask(c, relayInfo); taskErr != nil {
			return
		}
		if taskErr = relay.ApplyOriginTaskAffinity(c, relayInfo); taskErr != nil {
			return
		}
		outcome, taskErr = deps.submit(c, relayInfo)
	}()
	if clientRequest.Context().Err() != nil {
		return
	}
	if relayInfoErr != nil {
		logger.LogError(c, common.LogText("build task protocol relay info failed: %s", relayInfoErr.Error()))
		respondPluginProtocolError(c, http.StatusInternalServerError, "task_protocol_error", "Task protocol request failed")
		return
	}
	if taskErr != nil {
		respondTaskPluginImageError(c, taskErr)
		return
	}
	if outcome == nil || outcome.Task == nil || outcome.Task.Platform != constant.TaskPlatform(pinned.Plugin.Meta.Key) {
		logger.LogError(c, common.LogText("task protocol submission returned an invalid durable outcome"))
		respondPluginProtocolError(c, http.StatusInternalServerError, "task_protocol_error", "Task protocol request failed")
		return
	}
	task := outcome.Task
	if task.Status != model.TaskStatusSuccess && task.Status != model.TaskStatusFailure {
		if taskErr = waitTaskPluginImageTask(c, task, deps); taskErr != nil {
			if c.Request.Context().Err() == nil {
				respondTaskPluginImageError(c, taskErr)
			}
			return
		}
	}
	if task.Status == model.TaskStatusFailure {
		reason := strings.TrimSpace(task.FailReason)
		if reason == "" {
			reason = "audio generation failed"
		}
		taskErr = service.TaskErrorWrapper(fmt.Errorf("%s", reason), "audio_generation_failed", http.StatusBadRequest, common.UpstreamAddresses(c)...)
		taskErr.LocalError = true
		respondTaskPluginImageError(c, taskErr)
		return
	}
	view, err := service.BuildTaskPluginView(task)
	if err != nil {
		logger.LogError(c, common.LogText("build task protocol view failed: %s", err.Error()))
		respondPluginProtocolError(c, http.StatusInternalServerError, "task_protocol_error", "Task protocol request failed")
		return
	}
	viewValue, err := taskPluginProtocolJSONValue(view)
	if err != nil {
		logger.LogError(c, common.LogText("encode task protocol view failed: %s", err.Error()))
		respondPluginProtocolError(c, http.StatusInternalServerError, "task_protocol_error", "Task protocol request failed")
		return
	}
	payload, err := pinned.Plugin.Engine.CallPathWithAdmissionTimeout(c.Request.Context(), deps.admissionTimeout, "protocols", []string{pinned.Protocol, "render"}, protocolRequest.JSValue(), viewValue)
	if err != nil {
		logger.LogError(c, common.LogText("task protocol audio render hook failed: %s", err.Error()))
		respondPluginProtocolError(c, http.StatusInternalServerError, "task_protocol_error", "Task protocol request failed")
		return
	}
	response, ok := payload.(map[string]any)
	data, hasData := response["data"].([]any)
	if !ok || !hasData {
		logger.LogError(c, common.LogText("task protocol audio render hook must return an object with a data array"))
		respondPluginProtocolError(c, http.StatusInternalServerError, "task_protocol_error", "Task protocol request failed")
		return
	}

	createdAt := task.CreatedAt
	if createdAt == 0 {
		createdAt = task.SubmitTime
	}
	modelName := strings.TrimSpace(task.Properties.OriginModelName)
	if modelName == "" {
		modelName = protocolRequest.Model
	}
	response["id"] = task.TaskID
	response["object"] = "audio.generation"
	response["model"] = modelName
	if _, present := response["created_at"]; !present {
		response["created_at"] = createdAt
	}

	if pinned.Operation.Name == "speech" {
		writeTaskPluginSpeechResponse(c, data, protocolRequest)
		return
	}

	if taskPluginAudioResponseFormat(protocolRequest) == "b64_json" {
		for _, entry := range data {
			item, isObject := entry.(map[string]any)
			if !isObject {
				continue
			}
			rawURL, _ := item["url"].(string)
			if existing, _ := item["b64_json"].(string); strings.TrimSpace(rawURL) == "" || existing != "" {
				continue
			}
			_, rawBytes, downloadErr := downloadAudioFromURL(rawURL)
			if downloadErr != nil {
				logger.LogWarn(c, common.LogText("task protocol audio download failed; returning the upstream URL instead of b64_json: %s", common.MaskSensitiveInfo(downloadErr.Error(), common.UpstreamAddresses(c)...)))
				continue
			}
			item["b64_json"] = base64.StdEncoding.EncodeToString(rawBytes)
		}
	}
	c.JSON(http.StatusOK, response)
}

func writeTaskPluginSpeechResponse(c *gin.Context, data []any, request pluginruntime.ProtocolRequestContext) {
	if len(data) == 0 {
		respondPluginProtocolError(c, http.StatusBadGateway, "audio_generation_empty", "Audio generation returned no audio data")
		return
	}
	item, ok := data[0].(map[string]any)
	if !ok {
		respondPluginProtocolError(c, http.StatusBadGateway, "audio_generation_empty", "Audio generation returned no audio data")
		return
	}
	format, _ := item["format"].(string)
	if strings.TrimSpace(format) == "" {
		format = taskPluginAudioBodyField(request, "response_format")
	}
	if strings.TrimSpace(format) == "" {
		format = taskPluginAudioBodyField(request, "format")
	}
	contentType := audioMimeTypeForFormat(format)

	if b64, _ := item["b64_json"].(string); strings.TrimSpace(b64) != "" {
		raw := strings.TrimSpace(b64)
		if prefix, rest, found := strings.Cut(raw, ","); found && strings.HasPrefix(prefix, "data:") {
			raw = rest
			if semi, _, hasSemi := strings.Cut(strings.TrimPrefix(prefix, "data:"), ";"); hasSemi && strings.TrimSpace(semi) != "" {
				contentType = strings.TrimSpace(semi)
			}
		}
		decoded, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			logger.LogError(c, common.LogText("decode task protocol audio base64 failed: %s", err.Error()))
			respondPluginProtocolError(c, http.StatusBadGateway, "audio_decode_failed", "Failed to decode generated audio")
			return
		}
		c.Data(http.StatusOK, contentType, decoded)
		return
	}

	rawURL, _ := item["url"].(string)
	if strings.TrimSpace(rawURL) == "" {
		respondPluginProtocolError(c, http.StatusBadGateway, "audio_generation_empty", "Audio generation returned no audio URL or data")
		return
	}
	fetchedType, rawBytes, err := downloadAudioFromURL(rawURL)
	if err != nil {
		logger.LogWarn(c, common.LogText("task protocol speech download failed: %s", common.MaskSensitiveInfo(err.Error(), common.UpstreamAddresses(c)...)))
		respondPluginProtocolError(c, http.StatusBadGateway, "audio_download_failed", "Failed to download generated audio")
		return
	}
	if strings.HasPrefix(fetchedType, "audio/") {
		contentType = fetchedType
	}
	c.Data(http.StatusOK, contentType, rawBytes)
}

func downloadAudioFromURL(rawURL string) (string, []byte, error) {
	resp, err := service.DoDownloadRequest(rawURL)
	if err != nil {
		return "", nil, fmt.Errorf("failed to download audio: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("failed to download audio: HTTP %d", resp.StatusCode)
	}
	maxBytes := int64(constant.MaxFileDownloadMB * 1024 * 1024)
	if maxBytes <= 0 {
		maxBytes = 64 * 1024 * 1024
	}
	if resp.ContentLength > maxBytes {
		return "", nil, fmt.Errorf("audio size %d exceeds maximum allowed size of %d bytes", resp.ContentLength, maxBytes)
	}
	var buffer bytes.Buffer
	written, err := io.Copy(&buffer, io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return "", nil, fmt.Errorf("failed to read audio data: %w", err)
	}
	if written >= maxBytes {
		return "", nil, fmt.Errorf("audio size exceeds maximum allowed size of %d bytes", maxBytes)
	}
	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if semi, _, found := strings.Cut(contentType, ";"); found {
		contentType = strings.TrimSpace(semi)
	}
	return contentType, buffer.Bytes(), nil
}

func audioMimeTypeForFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "wav":
		return "audio/wav"
	case "opus", "ogg", "ogg_opus":
		return "audio/ogg"
	case "aac":
		return "audio/aac"
	case "flac":
		return "audio/flac"
	case "pcm":
		return "audio/pcm"
	default:
		return "audio/mpeg"
	}
}

func taskPluginAudioResponseFormat(request pluginruntime.ProtocolRequestContext) string {
	return taskPluginAudioBodyField(request, "response_format")
}

func taskPluginAudioBodyField(request pluginruntime.ProtocolRequestContext, field string) string {
	body, ok := request.Body.(map[string]any)
	if !ok {
		return ""
	}
	if body["kind"] == string(pluginruntime.BodyJSON) {
		value, _ := body["value"].(map[string]any)
		result, _ := value[field].(string)
		return strings.TrimSpace(result)
	}
	return ""
}
