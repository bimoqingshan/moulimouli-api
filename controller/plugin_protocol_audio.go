package controller

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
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

// serveTaskPluginAudioProtocol submits a unified Audio API request claimed by
// a task plugin and immediately returns the async task envelope. Clients poll
// GET /v1/audio/:task_id and download audio from GET /v1/audio/:task_id/content.
func serveTaskPluginAudioProtocol(c *gin.Context, pinned pluginruntime.PinnedEndpoint, deps pluginProtocolBridgeDeps) {
	serveTaskPluginAsyncMediaProtocol(c, pinned, deps, "audio", "audio_generation_failed")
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
