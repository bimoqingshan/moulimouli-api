package relay

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

type AsyncRelayError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

type AsyncRelayImagePayload struct {
	Kind    string           `json:"kind"`
	Created int64            `json:"created,omitempty"`
	Data    []map[string]any `json:"data,omitempty"`
	Usage   any              `json:"usage,omitempty"`
	Error   *AsyncRelayError `json:"error,omitempty"`
}

type AsyncRelayAudioPayload struct {
	Kind        string           `json:"kind"`
	ContentType string           `json:"content_type,omitempty"`
	Format      string           `json:"format,omitempty"`
	AudioBase64 string           `json:"audio_base64,omitempty"`
	Text        string           `json:"text,omitempty"`
	Result      json.RawMessage  `json:"result,omitempty"`
	BodyBase64  string           `json:"body_base64,omitempty"`
	Error       *AsyncRelayError `json:"error,omitempty"`
}

func ConvertAsyncRelayImageTask(task *model.Task) ([]byte, error) {
	if task == nil {
		return nil, fmt.Errorf("task is required")
	}
	host := task.ToOpenAIVideo()
	out := map[string]any{
		"id":         host.ID,
		"object":     "image",
		"model":      host.Model,
		"status":     host.Status,
		"progress":   host.Progress,
		"created_at": host.CreatedAt,
	}
	if host.CompletedAt != 0 {
		out["completed_at"] = host.CompletedAt
	}
	var payload AsyncRelayImagePayload
	if len(task.Data) > 0 {
		if err := common.Unmarshal(task.Data, &payload); err != nil {
			return nil, err
		}
	}
	switch task.Status {
	case model.TaskStatusSuccess:
		items := make([]map[string]any, 0, len(payload.Data))
		for i, entry := range payload.Data {
			item := make(map[string]any, len(entry)+2)
			maps.Copy(item, entry)
			item["index"] = i
			item["url"] = fmt.Sprintf("/v1/images/%s/content?index=%d", url.PathEscape(host.ID), i)
			delete(item, "b64_json")
			items = append(items, item)
		}
		out["data"] = items
		if payload.Usage != nil {
			out["usage"] = payload.Usage
		}
	case model.TaskStatusFailure:
		errCode := "image_generation_failed"
		errMsg := strings.TrimSpace(task.FailReason)
		if payload.Error != nil {
			if strings.TrimSpace(payload.Error.Code) != "" {
				errCode = strings.TrimSpace(payload.Error.Code)
			}
			if strings.TrimSpace(payload.Error.Message) != "" {
				errMsg = strings.TrimSpace(payload.Error.Message)
			}
		}
		if errMsg == "" {
			errMsg = "image generation failed"
		}
		out["error"] = map[string]any{
			"code":    errCode,
			"message": errMsg,
		}
	}
	return common.Marshal(out)
}

func ConvertAsyncRelayAudioTask(task *model.Task) ([]byte, error) {
	if task == nil {
		return nil, fmt.Errorf("task is required")
	}
	host := task.ToOpenAIVideo()
	out := map[string]any{
		"id":         host.ID,
		"object":     "audio",
		"model":      host.Model,
		"status":     host.Status,
		"progress":   host.Progress,
		"created_at": host.CreatedAt,
	}
	if host.CompletedAt != 0 {
		out["completed_at"] = host.CompletedAt
	}
	var payload AsyncRelayAudioPayload
	if len(task.Data) > 0 {
		if err := common.Unmarshal(task.Data, &payload); err != nil {
			return nil, err
		}
	}
	switch task.Status {
	case model.TaskStatusSuccess:
		switch payload.Kind {
		case "audio_speech":
			entry := map[string]any{
				"index":     0,
				"audio_url": fmt.Sprintf("/v1/audio/%s/content?index=0", url.PathEscape(host.ID)),
			}
			if strings.TrimSpace(payload.Format) != "" {
				entry["format"] = strings.TrimSpace(payload.Format)
			}
			out["data"] = []map[string]any{entry}
		case "audio_text":
			out["text"] = payload.Text
			out["content_url"] = fmt.Sprintf("/v1/audio/%s/content", url.PathEscape(host.ID))
			if len(payload.Result) > 0 {
				var parsed any
				if err := common.Unmarshal(payload.Result, &parsed); err == nil {
					out["result"] = parsed
				}
			}
		default:
			out["content_url"] = fmt.Sprintf("/v1/audio/%s/content", url.PathEscape(host.ID))
		}
	case model.TaskStatusFailure:
		errCode := "audio_generation_failed"
		errMsg := strings.TrimSpace(task.FailReason)
		if payload.Error != nil {
			if strings.TrimSpace(payload.Error.Code) != "" {
				errCode = strings.TrimSpace(payload.Error.Code)
			}
			if strings.TrimSpace(payload.Error.Message) != "" {
				errMsg = strings.TrimSpace(payload.Error.Message)
			}
		}
		if errMsg == "" {
			errMsg = "audio generation failed"
		}
		out["error"] = map[string]any{
			"code":    errCode,
			"message": errMsg,
		}
	}
	return common.Marshal(out)
}
