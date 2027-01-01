package controller

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moego/base64"
	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relay"
	relaychannel "github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/http/httpguts"
)

var errTaskMediaRequestRejected = errors.New("task media request rejected")

var taskMediaResponseHeaderTimeout = 60 * time.Second
var taskMediaDataURLMaxEncodedBytes = 64 << 20

type taskMediaProxyError struct {
	status  int
	code    string
	message string
	err     error
}

func (e *taskMediaProxyError) Error() string {
	if e.err == nil {
		return e.message
	}
	return e.message + ": " + e.err.Error()
}

func (e *taskMediaProxyError) Unwrap() error {
	return e.err
}

// videoProxyError returns a standardized OpenAI-style error response.
func videoProxyError(c *gin.Context, status int, errType, message string) {
	c.Header("Cache-Control", "private, no-store")
	c.JSON(status, gin.H{
		"error": gin.H{
			"message": message,
			"type":    errType,
		},
	})
}

func VideoProxy(c *gin.Context) {
	taskID := c.Param("task_id")
	if taskID == "" {
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error", "task_id is required")
		return
	}

	task, exists, err := getTaskForArtifactRequest(c, taskID)
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Failed to query task %s: %s", taskID, err.Error()))
		videoProxyError(c, http.StatusInternalServerError, "server_error", "Failed to query task")
		return
	}
	if !exists || task == nil {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Task not found")
		return
	}
	if task.Status != model.TaskStatusSuccess {
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error",
			fmt.Sprintf("Task is not completed yet, current status: %s", task.Status))
		return
	}

	var descriptor *relaychannel.TaskContentRequest
	if taskHasPluginExecution(task) {
		artifacts, projectionErr := projectTaskArtifacts(task)
		if projectionErr == nil {
			for _, artifact := range artifacts {
				if artifact.Type != "video" {
					continue
				}
				adaptor, adaptorErr := initTaskArtifactAdaptor(task)
				if adaptorErr == nil {
					if provider, ok := adaptor.(relaychannel.TaskContentRequestProvider); ok {
						descriptor, adaptorErr = provider.BuildContentRequest(c.Request.Context(), task, artifact.Key, relaychannel.TaskArtifactClientRequest{
							Method:  c.Request.Method,
							Headers: taskArtifactClientHeaders(c.Request.Header),
						})
					}
				}
				if adaptorErr != nil {
					logger.LogWarn(c.Request.Context(), common.LogText("Failed to resolve plugin video content for task %s: %v", taskID, adaptorErr))
					descriptor = nil
				}
				break
			}
		} else {
			logger.LogWarn(c.Request.Context(), common.LogText("Failed to project plugin video for task %s", taskID))
		}
	}
	if descriptor == nil {
		resultURL := task.GetResultURL()
		if isTaskMediaFallbackLoop(resultURL, task.TaskID) {
			writeTaskMediaProxyError(c, &taskMediaProxyError{
				status: http.StatusGone, code: "artifact_gone",
				message: "Artifact content is no longer available",
			})
			return
		}
		descriptor = &relaychannel.TaskContentRequest{
			URL:            resultURL,
			Method:         c.Request.Method,
			Credentialless: true,
		}
	}
	if err := proxyTaskMedia(c, task, descriptor); err != nil {
		writeTaskMediaProxyError(c, err)
	}
}

func MusicProxy(c *gin.Context) {
	taskID := c.Param("task_id")
	if taskID == "" {
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error", "task_id is required")
		return
	}
	index := 0
	if rawIndex := strings.TrimSpace(c.Query("index")); rawIndex != "" {
		parsed, err := strconv.Atoi(rawIndex)
		if err != nil || parsed < 0 {
			videoProxyError(c, http.StatusBadRequest, "invalid_request_error", "index must be a non-negative integer")
			return
		}
		index = parsed
	}
	task, exists, err := getTaskForArtifactRequest(c, taskID)
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Failed to query task %s: %s", taskID, err.Error()))
		videoProxyError(c, http.StatusInternalServerError, "server_error", "Failed to query task")
		return
	}
	if !exists || task == nil {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Task not found")
		return
	}
	if task.Status != model.TaskStatusSuccess {
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error",
			fmt.Sprintf("Task is not completed yet, current status: %s", task.Status))
		return
	}
	if !taskHasPluginExecution(task) {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Music artifact not found")
		return
	}
	artifacts, projectionErr := projectTaskArtifacts(task)
	if projectionErr != nil {
		logger.LogWarn(c.Request.Context(), common.LogText("Failed to project plugin music for task %s", taskID))
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Music artifact not found")
		return
	}
	audioArtifacts := make([]relaychannel.TaskArtifact, 0, len(artifacts))
	for _, artifact := range artifacts {
		if artifact.Type == "audio" {
			audioArtifacts = append(audioArtifacts, artifact)
		}
	}
	if index >= len(audioArtifacts) {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Music artifact index not found")
		return
	}
	adaptor, adaptorErr := initTaskArtifactAdaptor(task)
	if adaptorErr != nil {
		videoProxyError(c, http.StatusInternalServerError, "server_error", "Failed to load music plugin")
		return
	}
	provider, ok := adaptor.(relaychannel.TaskContentRequestProvider)
	if !ok {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Music artifact content provider unavailable")
		return
	}
	descriptor, err := provider.BuildContentRequest(c.Request.Context(), task, audioArtifacts[index].Key, relaychannel.TaskArtifactClientRequest{
		Method:  c.Request.Method,
		Headers: taskArtifactClientHeaders(c.Request.Header),
	})
	if err != nil {
		logger.LogWarn(c.Request.Context(), common.LogText("Failed to resolve plugin music content for task %s: %v", taskID, err))
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Music artifact content unavailable")
		return
	}
	if err := proxyTaskMedia(c, task, descriptor); err != nil {
		writeTaskMediaProxyError(c, err)
	}
}

func ThreeDProxy(c *gin.Context) {
	taskID := c.Param("task_id")
	if taskID == "" {
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error", "task_id is required")
		return
	}
	index, ok := parseMediaArtifactIndex(c)
	if !ok {
		return
	}
	task, exists, err := getTaskForArtifactRequest(c, taskID)
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Failed to query task %s: %s", taskID, err.Error()))
		videoProxyError(c, http.StatusInternalServerError, "server_error", "Failed to query task")
		return
	}
	if !exists || task == nil {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Task not found")
		return
	}
	if task.Status != model.TaskStatusSuccess {
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error",
			fmt.Sprintf("Task is not completed yet, current status: %s", task.Status))
		return
	}
	if !taskHasPluginExecution(task) {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "3D artifact not found")
		return
	}
	artifacts, projectionErr := projectTaskArtifacts(task)
	if projectionErr != nil {
		logger.LogWarn(c.Request.Context(), common.LogText("Failed to project plugin 3D artifacts for task %s", taskID))
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "3D artifact not found")
		return
	}
	selected := make([]relaychannel.TaskArtifact, 0, len(artifacts))
	for _, artifact := range artifacts {
		if artifact.Type == "file" {
			selected = append(selected, artifact)
		}
	}
	if len(selected) == 0 {
		selected = artifacts
	}
	if index >= len(selected) {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "3D artifact index not found")
		return
	}
	adaptor, adaptorErr := initTaskArtifactAdaptor(task)
	if adaptorErr != nil {
		videoProxyError(c, http.StatusInternalServerError, "server_error", "Failed to load 3D plugin")
		return
	}
	provider, ok := adaptor.(relaychannel.TaskContentRequestProvider)
	if !ok {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "3D artifact content provider unavailable")
		return
	}
	descriptor, err := provider.BuildContentRequest(c.Request.Context(), task, selected[index].Key, relaychannel.TaskArtifactClientRequest{
		Method:  c.Request.Method,
		Headers: taskArtifactClientHeaders(c.Request.Header),
	})
	if err != nil {
		logger.LogWarn(c.Request.Context(), common.LogText("Failed to resolve plugin 3D content for task %s: %v", taskID, err))
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "3D artifact content unavailable")
		return
	}
	if err := proxyTaskMedia(c, task, descriptor); err != nil {
		writeTaskMediaProxyError(c, err)
	}
}

func parseMediaArtifactIndex(c *gin.Context) (int, bool) {
	rawIndex := strings.TrimSpace(c.Query("index"))
	if rawIndex == "" {
		return 0, true
	}
	parsed, err := strconv.Atoi(rawIndex)
	if err != nil || parsed < 0 {
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error", "index must be a non-negative integer")
		return 0, false
	}
	return parsed, true
}

func ImageProxy(c *gin.Context) {
	taskID := c.Param("task_id")
	if taskID == "" {
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error", "task_id is required")
		return
	}
	index, ok := parseMediaArtifactIndex(c)
	if !ok {
		return
	}
	task, exists, err := getTaskForArtifactRequest(c, taskID)
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Failed to query task %s: %s", taskID, err.Error()))
		videoProxyError(c, http.StatusInternalServerError, "server_error", "Failed to query task")
		return
	}
	if !exists || task == nil || !task.ResultRetrievable() {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Task not found")
		return
	}
	if task.Platform == constant.TaskPlatformAsyncAudio {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Image artifact not found")
		return
	}
	if task.Status != model.TaskStatusSuccess {
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error",
			fmt.Sprintf("Task is not completed yet, current status: %s", task.Status))
		return
	}
	if task.Platform == constant.TaskPlatformAsyncImage {
		var payload relay.AsyncRelayImagePayload
		if err := common.Unmarshal(task.Data, &payload); err != nil {
			videoProxyError(c, http.StatusInternalServerError, "server_error", "Failed to read image result")
			return
		}
		if index >= len(payload.Data) {
			videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Image artifact index not found")
			return
		}
		entry := payload.Data[index]
		if b64, _ := entry["b64_json"].(string); strings.TrimSpace(b64) != "" {
			if err := writeImageOrDataURLBase64(c, strings.TrimSpace(b64)); err != nil {
				writeTaskMediaProxyError(c, &taskMediaProxyError{
					status: http.StatusBadGateway, code: "artifact_upstream_error",
					message: "Failed to decode image content", err: err,
				})
			}
			return
		}
		rawURL, _ := entry["url"].(string)
		if strings.TrimSpace(rawURL) == "" {
			videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Image artifact content unavailable")
			return
		}
		if err := proxyTaskMedia(c, task, &relaychannel.TaskContentRequest{
			URL:            strings.TrimSpace(rawURL),
			Method:         c.Request.Method,
			Credentialless: true,
		}); err != nil {
			writeTaskMediaProxyError(c, err)
		}
		return
	}
	if !taskHasPluginExecution(task) {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Image artifact not found")
		return
	}
	if artifacts, projectionErr := projectTaskArtifacts(task); projectionErr == nil {
		imageArtifacts := make([]relaychannel.TaskArtifact, 0, len(artifacts))
		for _, artifact := range artifacts {
			if artifact.Type == "image" {
				imageArtifacts = append(imageArtifacts, artifact)
			}
		}
		if index < len(imageArtifacts) {
			adaptor, adaptorErr := initTaskArtifactAdaptor(task)
			if adaptorErr == nil {
				if provider, ok := adaptor.(relaychannel.TaskContentRequestProvider); ok {
					descriptor, buildErr := provider.BuildContentRequest(c.Request.Context(), task, imageArtifacts[index].Key, relaychannel.TaskArtifactClientRequest{
						Method:  c.Request.Method,
						Headers: taskArtifactClientHeaders(c.Request.Header),
					})
					if buildErr == nil {
						if err := proxyTaskMedia(c, task, descriptor); err != nil {
							writeTaskMediaProxyError(c, err)
						}
						return
					}
					logger.LogWarn(c.Request.Context(), common.LogText("Failed to resolve plugin image content for task %s: %v", taskID, buildErr))
				}
			}
		}
	}
	adaptor := relay.GetTaskAdaptor(task.Platform)
	rawRenderer, ok := adaptor.(relaychannel.OpenAIImageRawRenderer)
	if !ok {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Image artifact not found")
		return
	}
	rendered, err := rawRenderer.RenderOpenAIImageRaw(task)
	if err != nil {
		logger.LogWarn(c.Request.Context(), common.LogText("Failed to render plugin image content for task %s: %v", taskID, err))
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Image artifact content unavailable")
		return
	}
	rawData, _ := rendered["data"].([]any)
	if index >= len(rawData) {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Image artifact index not found")
		return
	}
	entry, ok := rawData[index].(map[string]any)
	if !ok {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Image artifact content unavailable")
		return
	}
	if b64, _ := entry["b64_json"].(string); strings.TrimSpace(b64) != "" {
		if err := writeImageOrDataURLBase64(c, strings.TrimSpace(b64)); err != nil {
			writeTaskMediaProxyError(c, &taskMediaProxyError{
				status: http.StatusBadGateway, code: "artifact_upstream_error",
				message: "Failed to decode image content", err: err,
			})
		}
		return
	}
	rawURL, _ := entry["url"].(string)
	if strings.TrimSpace(rawURL) == "" {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Image artifact content unavailable")
		return
	}
	if err := proxyTaskMedia(c, task, &relaychannel.TaskContentRequest{
		URL:            strings.TrimSpace(rawURL),
		Method:         c.Request.Method,
		Credentialless: true,
	}); err != nil {
		writeTaskMediaProxyError(c, err)
	}
}

func AudioProxy(c *gin.Context) {
	taskID := c.Param("task_id")
	if taskID == "" {
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error", "task_id is required")
		return
	}
	asset := c.Query("asset")
	switch asset {
	case "", "video", "subtitles", "subtitles_source":
	default:
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error", "Unknown audio asset")
		return
	}
	index, ok := parseMediaArtifactIndex(c)
	if !ok {
		return
	}
	task, exists, err := getTaskForArtifactRequest(c, taskID)
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Failed to query task %s: %s", taskID, err.Error()))
		videoProxyError(c, http.StatusInternalServerError, "server_error", "Failed to query task")
		return
	}
	if !exists || task == nil || !task.ResultRetrievable() {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Task not found")
		return
	}
	if task.Platform == constant.TaskPlatformAsyncImage {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Audio artifact not found")
		return
	}
	if task.Status != model.TaskStatusSuccess {
		videoProxyError(c, http.StatusBadRequest, "invalid_request_error",
			fmt.Sprintf("Task is not completed yet, current status: %s", task.Status))
		return
	}
	if task.Platform == constant.TaskPlatformAsyncAudio {
		if asset != "" || index != 0 {
			videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Audio artifact index not found")
			return
		}
		var payload relay.AsyncRelayAudioPayload
		if err := common.Unmarshal(task.Data, &payload); err != nil {
			videoProxyError(c, http.StatusInternalServerError, "server_error", "Failed to read audio result")
			return
		}
		switch payload.Kind {
		case "audio_speech":
			contentType := strings.TrimSpace(payload.ContentType)
			if contentType == "" {
				contentType = audioMimeTypeForFormat(payload.Format)
			}
			if err := writeTaskMediaBase64(c, contentType, payload.AudioBase64); err != nil {
				writeTaskMediaProxyError(c, &taskMediaProxyError{
					status: http.StatusBadGateway, code: "artifact_upstream_error",
					message: "Failed to decode audio content", err: err,
				})
			}
		case "audio_text":
			contentType := strings.TrimSpace(payload.ContentType)
			if contentType == "" {
				if len(payload.Result) > 0 {
					contentType = "application/json; charset=utf-8"
				} else {
					contentType = "text/plain; charset=utf-8"
				}
			}
			if err := writeTaskMediaBase64(c, contentType, payload.BodyBase64); err != nil {
				writeTaskMediaProxyError(c, &taskMediaProxyError{
					status: http.StatusBadGateway, code: "artifact_upstream_error",
					message: "Failed to decode audio transcript content", err: err,
				})
			}
		default:
			videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Audio artifact content unavailable")
		}
		return
	}
	if !taskHasPluginExecution(task) || (asset != "" && !strings.HasPrefix(task.PrivateData.Execution.RequestPath, "/v1/audio/")) {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Audio artifact not found")
		return
	}
	adaptor := relay.GetTaskAdaptor(task.Platform)
	rawRenderer, ok := adaptor.(relaychannel.OpenAIAudioRawRenderer)
	if !ok {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Audio artifact not found")
		return
	}
	rendered, err := rawRenderer.RenderOpenAIAudioRaw(task)
	if err != nil {
		logger.LogWarn(c.Request.Context(), common.LogText("Failed to render plugin audio content for task %s: %v", taskID, err))
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Audio artifact content unavailable")
		return
	}
	var entry map[string]any
	tracks, _ := rendered["data"].([]any)
	switch asset {
	case "":
		if index < len(tracks) {
			entry, _ = tracks[index].(map[string]any)
		}
	case "video":
		if index == 0 && rendered["video_url"] != nil {
			entry = map[string]any{"url": rendered["video_url"]}
		}
	case "subtitles", "subtitles_source":
		files, _ := rendered[asset].([]any)
		if index < len(files) {
			entry, _ = files[index].(map[string]any)
		}
	}
	if entry == nil {
		videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Audio artifact index not found")
		return
	}
	format, _ := entry["format"].(string)
	if b64, _ := entry["b64_json"].(string); asset == "" && strings.TrimSpace(b64) != "" {
		raw := strings.TrimSpace(b64)
		if strings.HasPrefix(raw, "data:") {
			if err := writeVideoDataURL(c, raw); err != nil {
				writeTaskMediaProxyError(c, &taskMediaProxyError{
					status: http.StatusBadGateway, code: "artifact_upstream_error",
					message: "Failed to decode audio content", err: err,
				})
			}
			return
		}
		if err := writeTaskMediaBase64(c, audioMimeTypeForFormat(format), raw); err != nil {
			writeTaskMediaProxyError(c, &taskMediaProxyError{
				status: http.StatusBadGateway, code: "artifact_upstream_error",
				message: "Failed to decode audio content", err: err,
			})
		}
		return
	}
	descriptor, err := pluginAudioContentRequest(c, task, asset, index, len(tracks))
	if err != nil {
		logger.LogWarn(c.Request.Context(), common.LogText("Failed to resolve plugin audio content for task %s: %v", taskID, err))
	}
	if descriptor == nil {
		rawURL, _ := entry["url"].(string)
		if strings.TrimSpace(rawURL) == "" {
			videoProxyError(c, http.StatusNotFound, "invalid_request_error", "Audio artifact content unavailable")
			return
		}
		descriptor = &relaychannel.TaskContentRequest{URL: strings.TrimSpace(rawURL), Method: c.Request.Method, Credentialless: true}
	}
	if err := proxyTaskMedia(c, task, descriptor); err != nil {
		writeTaskMediaProxyError(c, err)
	}
}

func pluginAudioContentRequest(c *gin.Context, task *model.Task, asset string, index, trackCount int) (*relaychannel.TaskContentRequest, error) {
	artifacts, err := projectTaskArtifacts(task)
	if err != nil {
		return nil, err
	}
	var key string
	audioCount := 0
	for _, artifact := range artifacts {
		switch asset {
		case "":
			if artifact.Type == "audio" {
				if audioCount == index {
					key = artifact.Key
				}
				audioCount++
			}
		case "video":
			if artifact.Type == "video" && artifact.Key == "video" {
				key = artifact.Key
			}
		case "subtitles", "subtitles_source":
			if artifact.Type == "file" && artifact.Key == asset+"-"+strconv.Itoa(index) {
				key = artifact.Key
			}
		}
	}
	// Inline tracks have no URL artifact, so a sparse list cannot be indexed
	// by position. The rendered track already contains the exact fallback URL.
	if key == "" || (asset == "" && audioCount != trackCount) {
		return nil, nil
	}
	adaptor, err := initTaskArtifactAdaptor(task)
	if err != nil {
		return nil, err
	}
	provider, ok := adaptor.(relaychannel.TaskContentRequestProvider)
	if !ok {
		return nil, nil
	}
	return provider.BuildContentRequest(c.Request.Context(), task, key, relaychannel.TaskArtifactClientRequest{
		Method: c.Request.Method, Headers: taskArtifactClientHeaders(c.Request.Header),
	})
}

func writeImageOrDataURLBase64(c *gin.Context, raw string) error {
	if strings.HasPrefix(raw, "data:") {
		return writeVideoDataURL(c, raw)
	}
	mimeType := "image/png"
	sample := raw
	if len(sample) > 512 {
		sample = sample[:512]
		sample = sample[:len(sample)/4*4]
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if decoded, err := enc.DecodeString(sample); err == nil && len(decoded) > 0 {
			detected := http.DetectContentType(decoded)
			if strings.HasPrefix(detected, "image/") {
				mimeType = detected
			}
			break
		}
	}
	return writeTaskMediaBase64(c, mimeType, raw)
}

func proxyTaskMedia(c *gin.Context, task *model.Task, descriptor *relaychannel.TaskContentRequest) error {
	if descriptor == nil {
		return &taskMediaProxyError{
			status: http.StatusInternalServerError, code: "artifact_plugin_error",
			message: "Artifact content plugin returned no request",
		}
	}
	rawURL := strings.TrimSpace(descriptor.URL)
	if rawURL == "" {
		return &taskMediaProxyError{
			status: http.StatusGone, code: "artifact_gone",
			message: "Artifact content is no longer available",
		}
	}
	if strings.HasPrefix(rawURL, "data:") {
		if len(rawURL) > taskMediaDataURLMaxEncodedBytes {
			return &taskMediaProxyError{
				status: http.StatusBadGateway, code: "artifact_request_rejected",
				message: "Artifact request was rejected", err: errTaskMediaRequestRejected,
			}
		}
		if err := writeVideoDataURL(c, rawURL); err != nil {
			return &taskMediaProxyError{
				status: http.StatusBadGateway, code: "artifact_upstream_error",
				message: "Failed to decode artifact content", err: err,
			}
		}
		return nil
	}
	if len(rawURL) > 64<<10 {
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_request_rejected",
			message: "Artifact request was rejected", err: errTaskMediaRequestRejected,
		}
	}

	parsedURL, err := url.Parse(rawURL)
	if err != nil || parsedURL == nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") ||
		parsedURL.Host == "" || parsedURL.User != nil || parsedURL.Fragment != "" {
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_request_rejected",
			message: "Artifact request was rejected", err: errTaskMediaRequestRejected,
		}
	}
	if isTaskMediaFallbackLoop(rawURL, task.TaskID) || isSelfTaskMediaURL(c, parsedURL) {
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_request_rejected",
			message: "Artifact proxy loop was rejected", err: errTaskMediaRequestRejected,
		}
	}

	method := strings.ToUpper(strings.TrimSpace(descriptor.Method))
	if method == "" {
		method = c.Request.Method
	}
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost:
	default:
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_request_rejected",
			message: "Artifact request method was rejected", err: errTaskMediaRequestRejected,
		}
	}
	if len(descriptor.Body) > 1<<20 {
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_request_rejected",
			message: "Artifact request body was rejected", err: errTaskMediaRequestRejected,
		}
	}
	if descriptor.Credentialless &&
		(method != http.MethodGet && method != http.MethodHead ||
			descriptor.Body != nil || len(descriptor.Headers) != 0) {
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_request_rejected",
			message: "Credentialless artifact request was rejected", err: errTaskMediaRequestRejected,
		}
	}

	channel, err := model.CacheGetChannel(task.ChannelId)
	if err != nil {
		return &taskMediaProxyError{
			status: http.StatusServiceUnavailable, code: "artifact_plugin_unavailable",
			message: "Artifact channel is unavailable", err: err,
		}
	}
	setting := channel.GetSetting()
	proxy := strings.TrimSpace(setting.Proxy)
	var trustedOrigin *url.URL
	if taskHasPluginExecution(task) && !descriptor.Credentialless {
		baseURL := channel.GetBaseURL()
		if baseURL == "" {
			baseURL = constant.GetChannelBaseURL(channel.Type)
		}
		channelURL, parseErr := url.Parse(baseURL)
		if parseErr == nil && channelURL.User == nil && channelURL.Fragment == "" && sameTaskMediaOrigin(channelURL, parsedURL) {
			// A validated plugin request to the operator-configured channel uses
			// the same private upstream transport as submission and polling.
			trustedOrigin = channelURL
		}
	}
	if trustedOrigin == nil {
		if err := validateTaskMediaURL(rawURL, proxy); err != nil {
			return &taskMediaProxyError{
				status: http.StatusBadGateway, code: "artifact_request_rejected",
				message: "Artifact request was rejected", err: err,
			}
		}
	}

	client := service.GetSSRFProtectedHTTPClient()
	if trustedOrigin != nil || proxy != "" {
		client, err = service.GetHttpClientWithProxySettings(proxy, setting)
		if err != nil {
			return &taskMediaProxyError{
				status: http.StatusInternalServerError, code: "artifact_internal_error",
				message: "Failed to create artifact proxy client", err: err,
			}
		}
	}
	if client == nil {
		client = http.DefaultClient
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), method, parsedURL.String(), bytes.NewReader(descriptor.Body))
	if err != nil {
		return &taskMediaProxyError{
			status: http.StatusInternalServerError, code: "artifact_internal_error",
			message: "Failed to create artifact request", err: err,
		}
	}
	if err := applyTaskMediaRequestHeaders(req.Header, descriptor.Headers); err != nil {
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_request_rejected",
			message: "Artifact request headers were rejected", err: err,
		}
	}
	// Range and validators address the media, not a JSON reply carrying it.
	clientHeaders := map[string]string{}
	if len(descriptor.ContentPath) == 0 {
		clientHeaders = taskArtifactClientHeaders(c.Request.Header)
	}
	for name, value := range clientHeaders {
		req.Header.Set(name, value)
	}

	client = taskMediaRedirectClient(client, proxy, c, clientHeaders, descriptor.Credentialless, trustedOrigin)
	clientWithoutBodyTimeout := *client
	clientWithoutBodyTimeout.Timeout = 0
	resp, err := doTaskMediaRequest(&clientWithoutBodyTimeout, req, taskMediaResponseHeaderTimeout)
	if err != nil {
		if errors.Is(err, errTaskMediaRequestRejected) {
			return &taskMediaProxyError{
				status: http.StatusBadGateway, code: "artifact_request_rejected",
				message: "Artifact redirect was rejected", err: err,
			}
		}
		var netErr net.Error
		if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout() {
			return &taskMediaProxyError{
				status: http.StatusGatewayTimeout, code: "artifact_upstream_timeout",
				message: "Artifact upstream request timed out", err: err,
			}
		}
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_upstream_error",
			message: "Failed to fetch artifact content", err: err,
		}
	}
	defer resp.Body.Close()

	if len(descriptor.ContentPath) > 0 && resp.StatusCode == http.StatusOK {
		return writeTaskMediaContentPath(c, resp.Body, descriptor)
	}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified, http.StatusRequestedRangeNotSatisfiable:
		copyTaskMediaResponseHeaders(c.Writer.Header(), resp.Header)
		setTaskMediaResponseSecurityHeaders(c.Writer.Header())
		c.Status(resp.StatusCode)
		c.Writer.WriteHeaderNow()
		if c.Request.Method == http.MethodHead || resp.StatusCode == http.StatusNotModified {
			return nil
		}
		if _, err := io.Copy(c.Writer, resp.Body); err != nil {
			logger.LogError(c.Request.Context(), common.LogText("Failed to stream task media: %v", err))
		}
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_upstream_auth_failed",
			message: "Artifact upstream authentication failed",
		}
	case http.StatusNotFound, http.StatusGone:
		return &taskMediaProxyError{
			status: http.StatusGone, code: "artifact_gone",
			message: "Artifact content is no longer available",
		}
	case http.StatusTooManyRequests:
		if retryAfter := strings.TrimSpace(resp.Header.Get("Retry-After")); retryAfter != "" &&
			len(retryAfter) <= 256 && !strings.ContainsAny(retryAfter, "\r\n") {
			c.Header("Retry-After", retryAfter)
		}
		return &taskMediaProxyError{
			status: http.StatusServiceUnavailable, code: "artifact_upstream_busy",
			message: "Artifact upstream is busy",
		}
	default:
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_upstream_error",
			message: fmt.Sprintf("Artifact upstream returned status %d", resp.StatusCode),
		}
	}
}

type taskMediaHTTPResult struct {
	response *http.Response
	err      error
}

// writeTaskMediaContentPath answers with an artifact the upstream delivers
// inside a long-running operation: the base64 string at the descriptor's
// ContentPath of the JSON reply. An operation that failed is an upstream
// error, one not yet done is not ready, and one without the string, expired
// or written to storage instead, no longer has the content.
func writeTaskMediaContentPath(c *gin.Context, body io.Reader, descriptor *relaychannel.TaskContentRequest) error {
	limitMB := constant.MaxFileDownloadMB
	if limitMB <= 0 {
		limitMB = 64
	}
	// Base64 makes the media a third larger; the rest of the reply is small.
	limit := int64(limitMB)<<20*4/3 + 1<<20
	raw, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_upstream_error",
			message: "Failed to fetch artifact content", err: err,
		}
	}
	if int64(len(raw)) > limit {
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_request_rejected",
			message: "Artifact request was rejected", err: errTaskMediaRequestRejected,
		}
	}
	if !ojson.ValidBytes(raw) {
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_upstream_error",
			message: "Failed to decode artifact content",
		}
	}
	// The root shares memory with raw, which stays unchanged until the
	// artifact is written, so the base64 payload is not copied.
	operation := ojson.GetBytesNoCopy(raw, "@this")
	if failure := operation.Get("error"); failure.Exists() && failure.Type != ojson.Null {
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_upstream_error",
			message: "Artifact upstream returned an error",
		}
	}
	// An interaction reports completion through status, not done.
	if operation.Get("done").Type != ojson.True && operation.Get("status").String() != "completed" {
		return &taskMediaProxyError{
			status: http.StatusConflict, code: "artifact_not_ready",
			message: "Task artifacts are not ready",
		}
	}
	content := operation
	for _, segment := range descriptor.ContentPath {
		if key, isKey := segment.(string); isKey && content.IsObject() {
			content = content.Get(ojson.Escape(key))
			continue
		}
		index := ""
		switch typed := segment.(type) {
		case int:
			index = strconv.Itoa(typed)
		case int64:
			index = strconv.FormatInt(typed, 10)
		case float64:
			index = strconv.FormatFloat(typed, 'f', -1, 64)
		}
		if index == "" || !content.IsArray() {
			content = ojson.Result{}
			break
		}
		content = content.Get(index)
	}
	if content.Type != ojson.String || content.Str == "" {
		return &taskMediaProxyError{
			status: http.StatusGone, code: "artifact_gone",
			message: "Artifact content is no longer available",
		}
	}
	if err := writeTaskMediaBase64(c, descriptor.MimeType, content.Str); err != nil {
		return &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_upstream_error",
			message: "Failed to decode artifact content", err: err,
		}
	}
	return nil
}

type taskMediaCancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
	once   sync.Once
}

func (b *taskMediaCancelBody) Close() error {
	b.once.Do(b.cancel)
	return b.ReadCloser.Close()
}

func doTaskMediaRequest(client *http.Client, request *http.Request, responseHeaderTimeout time.Duration) (*http.Response, error) {
	if client == nil {
		client = http.DefaultClient
	}
	requestContext, cancel := context.WithCancel(request.Context())
	request = request.Clone(requestContext)
	resultChannel := make(chan taskMediaHTTPResult, 1)
	go func() {
		response, err := client.Do(request)
		resultChannel <- taskMediaHTTPResult{response: response, err: err}
	}()

	timer := time.NewTimer(responseHeaderTimeout)
	defer timer.Stop()
	cleanupResult := func() {
		go func() {
			result := <-resultChannel
			if result.response != nil && result.response.Body != nil {
				_ = result.response.Body.Close()
			}
		}()
	}

	select {
	case result := <-resultChannel:
		if result.err != nil {
			cancel()
			if result.response != nil && result.response.Body != nil {
				_ = result.response.Body.Close()
			}
			return nil, result.err
		}
		if result.response == nil || result.response.Body == nil {
			cancel()
			return nil, errors.New("artifact upstream returned no response body")
		}
		result.response.Body = &taskMediaCancelBody{
			ReadCloser: result.response.Body,
			cancel:     cancel,
		}
		return result.response, nil
	case <-timer.C:
		cancel()
		cleanupResult()
		return nil, context.DeadlineExceeded
	case <-request.Context().Done():
		cancel()
		cleanupResult()
		return nil, request.Context().Err()
	}
}

func applyTaskMediaRequestHeaders(destination http.Header, headers map[string]string) error {
	if jsplugin.ValidateRequestHeaders(headers) != nil {
		return errTaskMediaRequestRejected
	}
	for name, value := range headers {
		destination.Set(strings.TrimSpace(name), value)
	}
	return nil
}

func taskMediaRedirectClient(base *http.Client, proxy string, c *gin.Context, clientHeaders map[string]string, credentialless bool, trustedOrigin *url.URL) *http.Client {
	cloned := *base
	cloned.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("%w: too many redirects", errTaskMediaRequestRejected)
		}
		if req.URL == nil || (req.URL.Scheme != "http" && req.URL.Scheme != "https") ||
			req.URL.Host == "" || req.URL.User != nil || req.URL.Fragment != "" {
			return fmt.Errorf("%w: invalid redirect URL", errTaskMediaRequestRejected)
		}
		if trustedOrigin != nil {
			if !sameTaskMediaOrigin(trustedOrigin, req.URL) {
				return fmt.Errorf("%w: redirect outside channel origin", errTaskMediaRequestRejected)
			}
		} else if err := validateTaskMediaURL(req.URL.String(), proxy); err != nil {
			return fmt.Errorf("%w: %v", errTaskMediaRequestRejected, err)
		}
		if isSelfTaskMediaURL(c, req.URL) {
			return fmt.Errorf("%w: proxy loop", errTaskMediaRequestRejected)
		}
		if len(via) > 0 && !sameTaskMediaOrigin(via[len(via)-1].URL, req.URL) {
			if !credentialless {
				return fmt.Errorf("%w: credentialed cross-origin redirect", errTaskMediaRequestRejected)
			}
			for name := range req.Header {
				req.Header.Del(name)
			}
			req.Body = http.NoBody
			req.GetBody = nil
			req.ContentLength = 0
		}
		for name, value := range clientHeaders {
			req.Header.Set(name, value)
		}
		return nil
	}
	return &cloned
}

func validateTaskMediaURL(rawURL, proxy string) error {
	if proxy == "" {
		return service.ValidateSSRFProtectedFetchURL(rawURL)
	}
	fetchSetting := system_setting.GetFetchSetting()
	return common.ValidateURLWithFetchSetting(
		rawURL,
		fetchSetting.EnableSSRFProtection,
		fetchSetting.AllowPrivateIp,
		fetchSetting.DomainFilterMode,
		fetchSetting.IpFilterMode,
		fetchSetting.DomainList,
		fetchSetting.IpList,
		fetchSetting.AllowedPorts,
		fetchSetting.ApplyIPFilterForDomain,
	)
}

func sameTaskMediaOrigin(left, right *url.URL) bool {
	if left == nil || right == nil {
		return false
	}
	return strings.EqualFold(left.Scheme, right.Scheme) &&
		strings.EqualFold(normalizeTaskMediaHost(left.Scheme, left.Host), normalizeTaskMediaHost(right.Scheme, right.Host))
}

func normalizeTaskMediaHost(scheme, host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	hostname, port, err := net.SplitHostPort(host)
	if err != nil {
		return strings.TrimSuffix(host, ".")
	}
	if (strings.EqualFold(scheme, "http") && port == "80") || (strings.EqualFold(scheme, "https") && port == "443") {
		// Keep an IPv6 literal bracketed, as it is when the port is omitted.
		host = strings.TrimSuffix(host, ":"+port)
		return strings.TrimSuffix(host, ".")
	}
	return net.JoinHostPort(strings.TrimSuffix(hostname, "."), port)
}

func isSelfTaskMediaURL(c *gin.Context, target *url.URL) bool {
	if c == nil || target == nil || !isTaskMediaProxyPath(target.Path) {
		return false
	}
	targetHost := normalizeTaskMediaHost(target.Scheme, target.Host)
	if targetHost == "" {
		return true
	}
	scheme := strings.TrimSpace(strings.Split(c.Request.Header.Get("X-Forwarded-Proto"), ",")[0])
	if scheme == "" {
		scheme = "http"
		if c.Request.TLS != nil {
			scheme = "https"
		}
	}
	hosts := []string{c.Request.Host}
	if forwardedHost := strings.TrimSpace(strings.Split(c.Request.Header.Get("X-Forwarded-Host"), ",")[0]); forwardedHost != "" {
		hosts = append(hosts, forwardedHost)
	}
	for _, host := range hosts {
		if strings.EqualFold(targetHost, normalizeTaskMediaHost(scheme, host)) {
			return true
		}
	}
	return false
}

func isTaskMediaProxyPath(path string) bool {
	if strings.HasSuffix(path, "/content") &&
		(strings.HasPrefix(path, "/v1/videos/") ||
			strings.HasPrefix(path, "/v1/images/") ||
			strings.HasPrefix(path, "/v1/audio/") ||
			strings.HasPrefix(path, "/v1/music/")) {
		return true
	}
	return strings.HasPrefix(path, "/v1/tasks/") &&
		strings.Contains(path, "/artifacts/") &&
		strings.HasSuffix(path, "/content")
}

func isTaskMediaFallbackLoop(rawURL, taskID string) bool {
	parsedURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsedURL == nil {
		return false
	}
	path, err := url.PathUnescape(parsedURL.EscapedPath())
	if err != nil {
		path = parsedURL.Path
	}
	switch path {
	case "/v1/videos/" + taskID + "/content",
		"/v1/images/" + taskID + "/content",
		"/v1/audio/" + taskID + "/content",
		"/v1/music/" + taskID + "/content":
		return true
	}
	artifactPrefix := "/v1/tasks/" + taskID + "/artifacts/"
	return strings.HasPrefix(path, artifactPrefix) && strings.HasSuffix(path, "/content")
}

func copyTaskMediaResponseHeaders(destination, source http.Header) {
	for _, name := range []string{
		"Content-Type",
		"Content-Length",
		"Content-Range",
		"Accept-Ranges",
		"ETag",
		"Last-Modified",
		"Content-Disposition",
	} {
		for _, value := range source.Values(name) {
			destination.Add(name, value)
		}
	}
}

func setTaskMediaResponseSecurityHeaders(header http.Header) {
	header.Set("Cache-Control", "private, no-store")
	header.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Content-Type-Options", "nosniff")
}

func writeTaskMediaProxyError(c *gin.Context, err error) {
	if c.Writer.Written() {
		logger.LogError(c.Request.Context(), err.Error())
		return
	}
	var proxyErr *taskMediaProxyError
	if !errors.As(err, &proxyErr) {
		proxyErr = &taskMediaProxyError{
			status: http.StatusBadGateway, code: "artifact_upstream_error",
			message: "Failed to fetch artifact content", err: err,
		}
	}
	c.Header("Cache-Control", "private, no-store")
	writeTaskArtifactError(c, proxyErr.status, proxyErr.code, proxyErr.message)
}

func writeVideoDataURL(c *gin.Context, dataURL string) error {
	if len(dataURL) > taskMediaDataURLMaxEncodedBytes {
		return errTaskMediaRequestRejected
	}
	parts := strings.SplitN(dataURL, ",", 2)
	if len(parts) != 2 {
		return fmt.Errorf("invalid data url")
	}

	header := parts[0]
	payload := parts[1]
	if !strings.HasPrefix(header, "data:") || !strings.Contains(header, ";base64") {
		return fmt.Errorf("unsupported data url")
	}

	mimeType := strings.TrimPrefix(header, "data:")
	mimeType = strings.TrimSuffix(mimeType, ";base64")
	return writeTaskMediaBase64(c, mimeType, payload)
}

// writeTaskMediaBase64 answers with media the upstream delivered as base64,
// decoding it while it streams; HEAD gets the headers only. The media type
// defaults to video/mp4.
func writeTaskMediaBase64(c *gin.Context, mimeType, payload string) error {
	if mimeType == "" {
		mimeType = "video/mp4"
	}
	if len(mimeType) > 255 || !httpguts.ValidHeaderFieldValue(mimeType) {
		return fmt.Errorf("invalid data url media type")
	}

	var encoding *base64.Encoding
	var contentLength int64
	for _, candidate := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		decodedLength, err := candidate.ValidateString(payload)
		if err == nil {
			encoding = candidate
			contentLength = int64(decodedLength)
			break
		}
	}
	if encoding == nil {
		return fmt.Errorf("invalid base64 data")
	}

	c.Writer.Header().Set("Content-Type", mimeType)
	c.Writer.Header().Set("Content-Length", strconv.FormatInt(contentLength, 10))
	setTaskMediaResponseSecurityHeaders(c.Writer.Header())
	c.Writer.WriteHeader(http.StatusOK)
	if c.Request.Method == http.MethodHead {
		return nil
	}
	_, err := io.Copy(c.Writer, base64.NewDecoder(encoding, strings.NewReader(payload)))
	return err
}
