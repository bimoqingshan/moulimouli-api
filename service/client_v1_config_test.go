package service

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/stretchr/testify/assert"
)

func TestInferClientV1ContextWindow(t *testing.T) {
	tests := []struct {
		modelID string
		want    int
	}{
		{"deepseek-v4.1-flash-1214", 256000},
		{"deepseek-v3.2-exp", 256000},
		{"deepseek-v3.1", 256000},
		{"kimi-k2-0905", 256000},
		{"qwen3-coder-plus", 256000},
		{"claude-sonnet-4", 200000},
		{"o3-mini", 200000},
		{"o4-mini", 200000},
		{"glm-4.6", 200000},
		{"minimax-m2", 200000},
		{"gpt-5", 400000},
		{"gpt-4.1", 1000000},
		{"gemini-2.5-pro", 1000000},
		{"deepseek-chat", 128000},
	}
	for _, tc := range tests {
		assert.Equal(t, tc.want, InferClientV1ContextWindow(tc.modelID), "modelID=%s", tc.modelID)
	}
}

func TestInferClientV1ModelCategory(t *testing.T) {
	tests := []struct {
		name      string
		modelID   string
		endpoints []constant.EndpointType
		tags      string
		hasAudio  bool
		want      string
	}{
		{"seedance video", "seedance-2.5-flash-w", nil, "", false, "video"},
		{"seedance stable", "seedance2.6-stable", nil, "", false, "video"},
		{"happywan video", "happywan-prime", nil, "", false, "video"},
		{"gpt-6.1 text", "gpt-6.1-sol", nil, "", false, "text"},
		{"gpt-image-2 image", "gpt-image-2", nil, "", false, "image"},
		{"flux image", "flux-pro", nil, "", false, "image"},
		{"whisper audio", "whisper-1", nil, "", false, "audio"},
		{"embedding model", "text-embedding-3-large", nil, "", false, "embedding"},
		{"rerank model", "jina-rerank-v2", nil, "", false, "embedding"},
		{"endpoint image overrides openai", "custom-gen", []constant.EndpointType{constant.EndpointTypeImageGeneration, constant.EndpointTypeOpenAI}, "", false, "image"},
		{"endpoint video overrides name", "custom-clip", []constant.EndpointType{constant.EndpointTypeOpenAIVideo}, "", false, "video"},
		{"endpoint embedding", "custom-vec", []constant.EndpointType{constant.EndpointTypeEmbeddings}, "", false, "embedding"},
		{"endpoint audio", "custom-voice", []constant.EndpointType{constant.EndpointTypeOpenAIAudio}, "", false, "audio"},
		{"audio ratio fallback", "custom-audio-x", nil, "", true, "audio"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, InferClientV1ModelCategory(tc.modelID, tc.endpoints, tc.tags, false, tc.hasAudio))
		})
	}
}

func TestInferClientV1ModelVendor(t *testing.T) {
	assert.Equal(t, "Anthropic", InferClientV1ModelVendor("claude-sonnet-4-6", "", ""))
	assert.Equal(t, "OpenAI", InferClientV1ModelVendor("gpt-6.1-sol", "", ""))
	assert.Equal(t, "ByteDance", InferClientV1ModelVendor("seedance-2.5-flash-w", "", ""))
	assert.Equal(t, "Qwen", InferClientV1ModelVendor("happywan-prime", "", ""))
	assert.Equal(t, "DeepSeek", InferClientV1ModelVendor("deepseek-v3.2", "", ""))
	assert.Equal(t, "Google", InferClientV1ModelVendor("gemini-2.5-pro", "", "Google"))
}

func TestNormalizeClientV1ModelCatalogConfigContextWindow(t *testing.T) {
	cfg := NormalizeClientV1ModelCatalogConfig(ClientV1ModelCatalogConfig{
		Models: []ClientV1ModelConfigEntry{
			{ID: "deepseek-v4.1-flash-1214"},
			{ID: "custom-model", ContextWindow: 512000},
			{ID: "seedance-2.5-flash-w"},
		},
	})
	assert.Equal(t, 256000, cfg.Models[0].ContextWindow)
	assert.Equal(t, "text", cfg.Models[0].Category)
	assert.Equal(t, "DeepSeek", cfg.Models[0].Vendor)
	assert.Equal(t, 512000, cfg.Models[1].ContextWindow)
	assert.Equal(t, "video", cfg.Models[2].Category)
	assert.Equal(t, "ByteDance", cfg.Models[2].Vendor)
	assert.Contains(t, cfg.Models[2].MediaModes, "text-to-video")
}
