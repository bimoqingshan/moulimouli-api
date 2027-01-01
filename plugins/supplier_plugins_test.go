package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadSupplierPlugin(t *testing.T, key string) *jsplugin.LoadedPlugin {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("suppliers", key, "plugin.js"))
	require.NoError(t, err)
	plugin, err := jsplugin.CompilePlugin(string(raw), jsplugin.Options{Key: key})
	require.NoError(t, err)
	return plugin
}

func TestSupplierPluginsUnifiedProtocolContracts(t *testing.T) {
	cases := []struct {
		key      string
		protocol string
		model    string
		baseURL  string
		body     map[string]any
		wantPath string
	}{
		{
			key:      "cangyuan-music",
			protocol: "openai_music",
			model:    "su2-suno-v6",
			baseURL:  "https://direct-api.cangyuansuanli.cn",
			body:     map[string]any{"model": "su2-suno-v6", "prompt": "lofi rain piano", "instrumental": false},
			wantPath: "https://direct-api.cangyuansuanli.cn/v1/music",
		},
		{
			key:      "cangyuan-3d",
			protocol: "openai_3d",
			model:    "tripo3d-v3.1",
			baseURL:  "https://direct-api.cangyuansuanli.cn",
			body:     map[string]any{"model": "tripo3d-v3.1", "prompt": "a wooden sailing boat"},
			wantPath: "https://direct-api.cangyuansuanli.cn/v1/3d/generations",
		},
		{
			key:      "cangyuan-video",
			protocol: "openai_video",
			model:    "dreamina-seedance-2.6",
			baseURL:  "https://direct-api.cangyuansuanli.cn",
			body:     map[string]any{"model": "dreamina-seedance-2.6", "prompt": "neon rain alley", "seconds": 5, "resolution": "720p"},
			wantPath: "https://direct-api.cangyuansuanli.cn/v1/videos",
		},
		{
			key:      "cangyuan-audio",
			protocol: "openai_audio",
			model:    "minimax-speech-2.8-hd",
			baseURL:  "https://direct-api.cangyuansuanli.cn",
			body:     map[string]any{"model": "minimax-speech-2.8-hd", "input": "hello moulimouli", "voice_id": "male-qn-qingse"},
			wantPath: "https://direct-api.cangyuansuanli.cn/v1/audio/speech",
		},
		{
			key:      "cangyuan-image",
			protocol: "openai_image",
			model:    "gpt-image-2",
			baseURL:  "https://direct-api.cangyuansuanli.cn",
			body:     map[string]any{"model": "gpt-image-2", "prompt": "a glass flower", "resolution": "2k"},
			wantPath: "https://direct-api.cangyuansuanli.cn/v1/images/generations",
		},
		{
			key:      "seedance-audio",
			protocol: "openai_audio",
			model:    "doubao-seed-audio-1.0",
			baseURL:  "https://api.seedance.nz",
			body:     map[string]any{"model": "doubao-seed-audio-1.0", "prompt": "warm sunset piano melody", "format": "wav"},
			wantPath: "https://api.seedance.nz/v1/audio/generations",
		},
		{
			key:      "doubao-tts",
			protocol: "openai_audio",
			model:    "seed-audio-1.0",
			baseURL:  "https://token.xinhankr.com",
			body:     map[string]any{"model": "seed-audio-1.0", "prompt": "hello world", "format": "mp3"},
			wantPath: "https://token.xinhankr.com/api/v3/tts/create",
		},
		{
			key:      "volcengine-mediakit",
			protocol: "openai_video",
			model:    "enhance-video",
			baseURL:  "https://mediakit.cn-beijing.volces.com",
			body:     map[string]any{"model": "enhance-video", "videos": []any{"https://cdn.example/in.mp4"}, "resolution": "1080p"},
			wantPath: "https://mediakit.cn-beijing.volces.com/api/v1/tools/enhance-video-generative",
		},
		{
			key:      "yuxibox-video",
			protocol: "openai_video",
			model:    "seedance2.5-Y",
			baseURL:  "https://yuxibox.xyz",
			body:     map[string]any{"model": "seedance2.5-Y", "prompt": "ocean waves", "seconds": 5, "resolution": "720p"},
			wantPath: "https://yuxibox.xyz/v1/videos",
		},
		{
			key:      "mili-video",
			protocol: "openai_video",
			model:    "bd-seedance2.5",
			baseURL:  "https://miliapi.com/v1",
			body:     map[string]any{"model": "bd-seedance2.5", "prompt": "morning boat", "seconds": 5, "resolution": "720p"},
			wantPath: "https://miliapi.com/v1/videos",
		},
		{
			key:      "tack2ai-video",
			protocol: "openai_video",
			model:    "wan3.0-video",
			baseURL:  "https://ai.tack2ai.cn",
			body:     map[string]any{"model": "wan3.0-video", "prompt": "neon city", "seconds": 5, "resolution": "1080p"},
			wantPath: "https://ai.tack2ai.cn/v1/videos",
		},
		{
			key:      "tack2ai-image",
			protocol: "openai_image",
			model:    "seedream-5.5",
			baseURL:  "https://ai.tack2ai.cn",
			body:     map[string]any{"model": "seedream-5.5", "prompt": "minimalist tea cup", "size": "1K"},
			wantPath: "https://ai.tack2ai.cn/v1/images/generations",
		},
		{
			key:      "tack2ai-audio",
			protocol: "openai_audio",
			model:    "seed-audio-1.5",
			baseURL:  "https://ai.tack2ai.cn",
			body:     map[string]any{"model": "seed-audio-1.5", "prompt": "hello from moulimouli"},
			wantPath: "https://ai.tack2ai.cn/v1/audio/tasks",
		},
		{
			key:      "kemei-video",
			protocol: "openai_video",
			model:    "doubao-seedance-2-6-261215",
			baseURL:  "https://token.xinhankr.com",
			body:     map[string]any{"model": "doubao-seedance-2-6-261215", "prompt": "neon skyline", "seconds": 5, "resolution": "720p"},
			wantPath: "https://token.xinhankr.com/v1/video/generations",
		},
		{
			key:      "kemei-image",
			protocol: "openai_image",
			model:    "hy-image-v3.5-preview",
			baseURL:  "https://token.xinhankr.com",
			body:     map[string]any{"model": "hy-image-v3.5-preview", "prompt": "minimalist glass vase", "resolution": "2k"},
			wantPath: "https://token.xinhankr.com/v1/images/generations",
		},
		{
			key:      "kemei-audio",
			protocol: "openai_audio",
			model:    "doubao-seed-audio-1-5-261128",
			baseURL:  "https://token.xinhankr.com",
			body:     map[string]any{"model": "doubao-seed-audio-1-5-261128", "prompt": "morning forest rain"},
			wantPath: "https://token.xinhankr.com/api/v3/contents/generations",
		},
	}

	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			plugin := loadSupplierPlugin(t, tc.key)
			require.Len(t, plugin.Meta.Protocols, 1)
			assert.Equal(t, tc.protocol, plugin.Meta.Protocols[0].Name)
			assert.Contains(t, plugin.Meta.Models, tc.model)

			decoded, err := plugin.CallProtocolDecode(t.Context(), 0, tc.protocol, jsplugin.ProtocolRequestContext{
				RouteRequestContext: jsplugin.RouteRequestContext{
					Path:   "/",
					Method: "POST",
					Body:   map[string]any{"kind": "json", "value": tc.body},
				},
				Protocol:  tc.protocol,
				Operation: "create",
				Model:     tc.model,
			})
			require.NoError(t, err)
			assert.Equal(t, "submit", decoded.Result["kind"])
			assert.Equal(t, tc.model, decoded.Result["model"])

			descRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
				"model":         tc.model,
				"upstreamModel": tc.model,
				"action":        decoded.Result["action"],
				"baseUrl":       tc.baseURL,
				"apiKey":        "sk-test",
				"publicTaskId":  "task_pub_1",
				"requestBody":   decoded.Result["requestBody"],
			})
			require.NoError(t, err)
			desc, ok := descRaw.(map[string]any)
			require.True(t, ok)
			assert.Equal(t, tc.wantPath, desc["url"])
			assert.Equal(t, "POST", desc["method"])

			usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
				"model":         tc.model,
				"upstreamModel": tc.model,
				"action":        decoded.Result["action"],
				"requestBody":   decoded.Result["requestBody"],
			})
			require.NoError(t, err)
			assert.NotEmpty(t, usage)
		})
	}

	t.Run("cangyuan-image preserves edit state for polling", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "cangyuan-image")
		parsedRaw, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse",
			map[string]any{"action": "edit_image", "publicTaskId": "pub_1", "requestBody": map[string]any{"images": []any{"https://cdn.example/a.png"}}},
			map[string]any{"statusCode": 200, "headers": map[string]any{}, "body": map[string]any{"id": "img_123", "status": "queued"}},
		)
		require.NoError(t, err)
		parsed := parsedRaw.(map[string]any)
		assert.Equal(t, "img_123", parsed["taskId"])
		queryRaw, err := plugin.Engine.Call(t.Context(), "buildQueryRequest", map[string]any{
			"baseUrl": "https://direct-api.cangyuansuanli.cn",
			"apiKey":  "sk-test",
			"taskId":  "img_123",
			"state":   parsed["state"],
		})
		require.NoError(t, err)
		query := queryRaw.(map[string]any)
		assert.Equal(t, "https://direct-api.cangyuansuanli.cn/v1/images/edits/img_123", query["url"])
	})

	t.Run("cangyuan-music parses multiple tracks as audio artifacts", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "cangyuan-music")
		artifactsRaw, err := plugin.Engine.Call(t.Context(), "listArtifacts", map[string]any{
			"status": "SUCCESS",
			"data":   map[string]any{"music_url": []any{"https://cdn.example/a.mp3", "https://cdn.example/b.mp3"}},
		})
		require.NoError(t, err)
		artifacts := artifactsRaw.([]any)
		require.Len(t, artifacts, 2)
		assert.Equal(t, "audio-0", artifacts[0].(map[string]any)["key"])
		assert.Equal(t, "audio-1", artifacts[1].(map[string]any)["key"])

		taskArtifactsRaw, err := plugin.Engine.Call(t.Context(), "listArtifacts", map[string]any{
			"status": "SUCCESS",
			"data": map[string]any{"data": []any{
				map[string]any{"kind": "audio", "url": "https://cdn.example/0.mp3", "metadata": map[string]any{"audio_id": "a0", "title": "Rain"}},
				map[string]any{"kind": "text", "text": "lyrics here"},
				map[string]any{"kind": "audio", "url": "https://cdn.example/1.mp3", "metadata": map[string]any{"audio_id": "a1"}},
			}},
		})
		require.NoError(t, err)
		taskArtifacts := taskArtifactsRaw.([]any)
		require.Len(t, taskArtifacts, 2)
		assert.Equal(t, "audio-0", taskArtifacts[0].(map[string]any)["key"])
		assert.Equal(t, "audio-1", taskArtifacts[1].(map[string]any)["key"])

		elSchema, _ := plugin.Meta.UsageForModel("elevenlabs-music")
		require.NoError(t, billing_setting.SmokeTestTaskExpr(`u("output_format") == "mp3_hq" ? tier("hq", u("count") * 1.6) : tier("std", u("count") * 1.2)`, elSchema))
	})

	t.Run("cangyuan-3d validates trellis image_url and tripo3d point billing", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "cangyuan-3d")
		_, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_3d", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{Path: "/v1/3d", Method: "POST", Body: map[string]any{"kind": "json", "value": map[string]any{"model": "trellis"}}},
			Protocol: "openai_3d", Operation: "create", Model: "trellis",
		})
		require.ErrorContains(t, err, "image_url")

		trellisSchema, _ := plugin.Meta.UsageForModel("trellis")
		require.NoError(t, billing_setting.SmokeTestTaskExpr(`tier("base", u("count") * 0.05)`, trellisSchema))
		tripoSchema, _ := plugin.Meta.UsageForModel("tripo3d-v3.1")
		require.NoError(t, billing_setting.SmokeTestTaskExpr(`tier("default", u("points") * 0.005715)`, tripoSchema))

		artifactsRaw, err := plugin.Engine.Call(t.Context(), "listArtifacts", map[string]any{
			"status": "SUCCESS",
			"data":   map[string]any{"data": []any{map[string]any{"url": "https://cdn.example/model.glb"}}},
		})
		require.NoError(t, err)
		artifacts := artifactsRaw.([]any)
		require.Len(t, artifacts, 1)
		assert.Equal(t, "file", artifacts[0].(map[string]any)["type"])
		assert.Equal(t, "model/gltf-binary", artifacts[0].(map[string]any)["mimeType"])
	})

	t.Run("cangyuan-video supports prompt-optional topaz and token billing profiles", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "cangyuan-video")
		decoded, err := decodeVideoRequest(t, plugin, "topaz-video-upscale", map[string]any{"model": "topaz-video-upscale", "videos": []any{"https://cdn.example/in.mp4"}})
		require.NoError(t, err)
		assert.Equal(t, "submit", decoded["kind"])
		tokSchema, _ := plugin.Meta.UsageForModel("doubao-seedance-2.0")
		require.NoError(t, billing_setting.SmokeTestTaskExpr(`u("reference_video") == "yes" ? tier("ref", u("tokens") / 1e6 * 2.6) : tier("base", u("tokens") / 1e6 * 4.28)`, tokSchema))
	})

	t.Run("cangyuan-image supports topaz upscale without prompt and midjourney profile", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "cangyuan-image")
		decoded, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{Path: "/v1/images/generations", Method: "POST", Body: map[string]any{"kind": "json", "value": map[string]any{"model": "topaz-upscale-precision", "image_url": "https://cdn.example/in.png"}}},
			Protocol: "openai_image", Operation: "generate", Model: "topaz-upscale-precision",
		})
		require.NoError(t, err)
		assert.Equal(t, "submit", decoded.Result["kind"])
		mjSchema, _ := plugin.Meta.UsageForModel("midjourney")
		require.NoError(t, billing_setting.SmokeTestTaskExpr(`u("speed") == "fast" ? tier("fast", u("count") * 0.1072) : tier("relax", u("count") * 0.0786)`, mjSchema))
	})

	t.Run("cangyuan-audio supports char billing and seed-audio-1.5 seconds profile", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "cangyuan-audio")
		charSchema, _ := plugin.Meta.UsageForModel("minimax-speech-2.8-hd")
		require.NoError(t, billing_setting.SmokeTestTaskExpr(`tier("chars", u("characters") / 1000 * 0.115715)`, charSchema))
		secSchema, _ := plugin.Meta.UsageForModel("seed-audio-1.5")
		require.NoError(t, billing_setting.SmokeTestTaskExpr(`u("video_input") == "yes" ? tier("vid", u("seconds") * 0.010715) : tier("aud", u("seconds") * 0.001786)`, secSchema))
		usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
			"model": "minimax-speech-2.8-hd", "upstreamModel": "minimax-speech-2.8-hd",
			"requestBody": map[string]any{"input": "你好世界"},
		})
		require.NoError(t, err)
		assert.EqualValues(t, 4, usage["characters"])
	})

	t.Run("yuxibox-video v2 usage profiles cover all 47 models", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "yuxibox-video")
		assert.Equal(t, "2.2.1", plugin.Meta.Version)
		assert.Len(t, plugin.Meta.Models, 47)
		assert.Contains(t, plugin.Meta.Models, "MiniMax-H3")
		h3, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "MiniMax-H3", "baseUrl": "https://example.com",
			"requestBody": map[string]any{"model": "MiniMax-H3", "prompt": "ocean sunrise", "seconds": 5},
		})
		require.NoError(t, err)
		assert.Equal(t, "minimax-h3", h3.(map[string]any)["body"].(map[string]any)["model"])

		profileChecks := []struct {
			model    string
			body     map[string]any
			wantKeys []string
			check    func(t *testing.T, usage map[string]any)
		}{
			{
				model:    "minimax-h3-fast",
				body:     map[string]any{"model": "minimax-h3-fast", "prompt": "cat", "seconds": 3, "resolution": "720p"},
				wantKeys: []string{"billing_period", "resolution", "seconds"},
				check: func(t *testing.T, usage map[string]any) {
					assert.Equal(t, "768p", usage["resolution"])
					assert.Equal(t, int64(3), usage["seconds"])
					assert.Contains(t, []string{"peak", "off_peak"}, usage["billing_period"])
				},
			},
			{
				model:    "pixverse-v7",
				body:     map[string]any{"model": "pixverse-v7", "prompt": "cat", "seconds": 5, "resolution": "1080p", "videos": []any{map[string]any{"url": "https://cdn.example/ref.mp4", "duration": 4}}},
				wantKeys: []string{"seconds", "reference_seconds", "reference_duration_source", "resolution"},
				check: func(t *testing.T, usage map[string]any) {
					assert.Equal(t, "1080p", usage["resolution"])
					assert.Equal(t, int64(5), usage["seconds"])
					assert.Equal(t, int64(4), usage["reference_seconds"])
					assert.Equal(t, "declared", usage["reference_duration_source"])
				},
			},
			{
				model:    "seedance2.5-Y",
				body:     map[string]any{"model": "seedance2.5-Y", "prompt": "cat", "seconds": 6, "resolution": "720p", "videos": []any{"https://cdn.example/ref.mp4"}},
				wantKeys: []string{"reference_video", "resolution", "seconds"},
				check: func(t *testing.T, usage map[string]any) {
					assert.Equal(t, "yes", usage["reference_video"])
					assert.Equal(t, "720p", usage["resolution"])
					assert.Equal(t, int64(6), usage["seconds"])
				},
			},
			{
				model:    "muse-video-2.0-Y",
				body:     map[string]any{"model": "muse-video-2.0-Y", "prompt": "cat", "seconds": 4},
				wantKeys: []string{"resolution", "seconds"},
				check: func(t *testing.T, usage map[string]any) {
					assert.Equal(t, "720p", usage["resolution"])
					assert.Equal(t, int64(4), usage["seconds"])
				},
			},
			{
				model:    "vidu-q4-nopeak",
				body:     map[string]any{"model": "vidu-q4-nopeak", "prompt": "cat", "seconds": 5, "resolution": "1080p"},
				wantKeys: []string{"count", "resolution"},
				check: func(t *testing.T, usage map[string]any) {
					assert.Equal(t, int64(1), usage["count"])
					assert.Equal(t, "1080p", usage["resolution"])
				},
			},
		}
		for _, pc := range profileChecks {
			t.Run(pc.model, func(t *testing.T) {
				usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
					"model":         pc.model,
					"upstreamModel": pc.model,
					"requestBody":   pc.body,
				})
				require.NoError(t, err)
				for _, k := range pc.wantKeys {
					_, ok := usage[k]
					assert.True(t, ok, "missing usage key %q", k)
				}
				assert.Len(t, usage, len(pc.wantKeys))
				pc.check(t, usage)
			})
		}

		noRefReq, err := decodeVideoRequest(t, plugin, "happywan", map[string]any{"prompt": "clip", "videos": []any{"https://cdn.example/r.mp4"}})
		require.NoError(t, err)
		noRefUsage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{"model": "happywan", "requestBody": noRefReq["requestBody"]})
		require.NoError(t, err)
		assert.Equal(t, int64(45), noRefUsage["reference_seconds"])
		assert.Equal(t, "reserved", noRefUsage["reference_duration_source"])
		noFrameDescRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "minimax-h3-fast", "upstreamModel": "minimax-h3-fast", "baseUrl": "https://yuxibox.xyz", "apiKey": "sk-test",
			"requestBody": map[string]any{"prompt": "clip", "first_frame": "https://cdn.example/a.png", "last_frame": "https://cdn.example/b.png", "ratio": "adaptive"},
		})
		require.NoError(t, err)
		noFrameBody := noFrameDescRaw.(map[string]any)["body"].(map[string]any)
		assert.NotContains(t, noFrameBody, "first_frame")
		assert.NotContains(t, noFrameBody, "last_frame")
		assert.NotContains(t, noFrameBody, "ratio")
		assert.Equal(t, []any{"https://cdn.example/a.png", "https://cdn.example/b.png"}, noFrameBody["images"])
		directDesc, err := plugin.CallRequestDescriptor(t.Context(), "buildContentRequest", map[string]any{
			"baseUrl": "https://yuxibox.xyz", "apiKey": "sk-test", "upstreamTaskId": "vid_1",
			"artifactKey": "video", "clientRequest": map[string]any{"method": "GET"},
			"data": map[string]any{"content_url": "https://cdn.example/content.mp4"},
		})
		require.NoError(t, err)
		assert.Equal(t, "https://cdn.example/content.mp4", directDesc.URL)
		assert.True(t, directDesc.Credentialless)
		dlDesc, err := plugin.CallRequestDescriptor(t.Context(), "buildContentRequest", map[string]any{
			"baseUrl": "https://yuxibox.xyz", "apiKey": "sk-test", "upstreamTaskId": "vid_1",
			"artifactKey": "video", "clientRequest": map[string]any{"method": "GET"},
			"data": map[string]any{"download_url": "https://cdn.example/download.mp4"},
		})
		require.NoError(t, err)
		assert.Equal(t, "https://cdn.example/download.mp4", dlDesc.URL)
		assert.True(t, dlDesc.Credentialless)
		refTask := map[string]any{"model": "happywan", "requestBody": map[string]any{
			"prompt": "clip", "videos": []any{"https://cdn.example/r.mp4"}, "reference_seconds": 4,
		}}
		reserved, err := plugin.CallUsage(t.Context(), "extractUsage", refTask)
		require.NoError(t, err)
		assert.Equal(t, int64(45), reserved["reference_seconds"])
		receipt, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", refTask, map[string]any{"body": map[string]any{"id": "vid"}})
		require.NoError(t, err)
		refTask["state"] = receipt.(map[string]any)["state"]
		declared, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", refTask, map[string]any{}, map[string]any{})
		require.NoError(t, err)
		assert.Equal(t, int64(4), declared["reference_seconds"])
		assert.Equal(t, "declared", declared["reference_duration_source"])
		reported, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", refTask, map[string]any{}, map[string]any{"reference_seconds": 5.5})
		require.NoError(t, err)
		assert.Equal(t, 5.5, reported["reference_seconds"])
		assert.Equal(t, "reported", reported["reference_duration_source"])

		for _, m := range plugin.Meta.Models {
			usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
				"model":         m,
				"upstreamModel": m,
				"requestBody":   map[string]any{"model": m, "prompt": "hello"},
			})
			require.NoError(t, err, "model %s extractUsage failed", m)
			assert.NotEmpty(t, usage, "model %s returned empty usage", m)
		}
	})
}

func TestYuxiBoxFlashReferenceBilling(t *testing.T) {
	const model = "seedance-2.6-flash"
	const url = "https://cdn.example/r.mp4"
	const expression = `tier("base", u("reference_seconds") * 0.13 + u("count") * 3.8)`
	plugin := loadSupplierPlugin(t, "yuxibox-video")
	schema, _ := plugin.Meta.UsageForModel(model)
	require.NoError(t, billing_setting.SmokeTestTaskExpr(expression, schema))
	require.NoError(t, billing_setting.SmokeTestTaskExpr(`u("reference_video") == "yes" ? tier("ref", u("seconds") * 2) : tier("base", u("seconds") * 1)`, schema))

	clips := []any{map[string]any{"url": url, "duration": 2.5}, map[string]any{"url": url + "?alt", "duration": "1.5"}}
	request, err := decodeVideoRequest(t, plugin, model, map[string]any{
		"prompt": "clip", "videos": clips, "reference_seconds": 4, "seconds": 8, "video_count": 9, "n": 2,
	})
	require.NoError(t, err)
	ctx := map[string]any{"model": "alias", "upstreamModel": model, "requestBody": request["requestBody"]}
	descriptor, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	body := descriptor.(map[string]any)["body"].(map[string]any)
	assert.Equal(t, []any{url, url + "?alt"}, body["videos"])
	assert.NotContains(t, body, "n")
	assert.NotContains(t, body, "video_count")
	facts, err := plugin.CallUsage(t.Context(), "extractUsage", ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), facts["count"])
	assert.Equal(t, int64(4), facts["reference_seconds"])
	assert.Equal(t, "declared", facts["reference_duration_source"])
	assert.Equal(t, "yes", facts["reference_video"])
	assert.Equal(t, int64(8), facts["seconds"])
	reserved, _, err := billingexpr.RunExprWithRequest(expression, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: facts})
	require.NoError(t, err)
	assert.InDelta(t, 4.32, reserved, 1e-9)
	snap := &billingexpr.BillingSnapshot{
		ExprString: expression, ExprHash: billingexpr.ExprHashString(expression), UsageFacts: facts,
		TaskUsageBilling: true, GroupRatio: 1, QuotaPerUnit: 500000,
	}
	for _, tc := range []struct {
		reported any
		quota    int
		source   string
	}{
		{nil, 2160000, "declared"}, {0, 2160000, "declared"}, {-1, 2160000, "declared"},
		{true, 2160000, "declared"}, {3601, 2160000, "declared"},
		{"2.5", 2062500, "reported"}, {5.5, 2257500, "reported"},
	} {
		reply := map[string]any{"status": "completed", "seconds": 10}
		if tc.reported != nil {
			reply["reference_seconds"] = tc.reported
		}
		actual, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", map[string]any{"model": "alias", "upstreamModel": model}, map[string]any{}, reply)
		require.NoError(t, err)
		settlement, final, err := service.EvaluateTaskCompletionUsage(snap, actual)
		require.NoError(t, err)
		assert.Equal(t, tc.quota, settlement.ActualQuotaAfterGroup, "reported %v", tc.reported)
		assert.Equal(t, tc.source, final["reference_duration_source"])
		assert.Equal(t, int64(10), final["seconds"])
	}

	receipt, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{
		"body": map[string]any{"id": "vid", "reference_seconds": 6},
	})
	require.NoError(t, err)
	task := map[string]any{"model": "alias", "upstreamModel": model, "state": receipt.(map[string]any)["state"]}
	measured, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", task, map[string]any{}, map[string]any{"seconds": 12})
	require.NoError(t, err)
	assert.Equal(t, int64(6), measured["reference_seconds"])
	measured, err = plugin.CallUsage(t.Context(), "extractUsageOnComplete", task, map[string]any{}, map[string]any{"reference_seconds": 5})
	require.NoError(t, err)
	assert.Equal(t, int64(5), measured["reference_seconds"])

	legacy, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{"model": model, "requestBody": request["requestBody"], "usagePurpose": "billing_ratios"})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"reference_video": "yes", "seconds": int64(8), "resolution": "720p"}, legacy)
	for _, tc := range []struct {
		req  map[string]any
		want any
	}{
		{map[string]any{"reference_seconds": 7}, int64(0)},
		{map[string]any{"videos": []any{url}, "metadata": map[string]any{"reference_seconds": "3.5"}}, 3.5},
		{map[string]any{"videos": []any{url}, "reference_seconds": 3600}, int64(3600)},
	} {
		usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{"model": model, "upstreamModel": "endpoint-id", "requestBody": tc.req})
		require.NoError(t, err)
		assert.Equal(t, tc.want, usage["reference_seconds"])
		assert.Equal(t, int64(1), usage["count"])
	}
	for _, invalid := range []map[string]any{
		{"videos": []any{url}}, {"videos": []any{url}, "reference_seconds": 0},
		{"videos": []any{url}, "metadata": map[string]any{"reference_seconds": true}},
		{"videos": clips, "reference_seconds": 1}, {"videos": clips, "reference_seconds": 4, "metadata": map[string]any{"reference_seconds": 0}},
		{"videos": []any{clips[0], url}, "reference_seconds": 4},
		{"videos": []any{clips[0], map[string]any{"url": url, "duration": 3599}}},
	} {
		invalid["prompt"] = "clip"
		_, err = decodeVideoRequest(t, plugin, model, invalid)
		require.ErrorContains(t, err, "reference_seconds")
		_, err = plugin.CallUsage(t.Context(), "extractUsage", map[string]any{"model": "alias", "upstreamModel": model, "requestBody": invalid})
		require.Error(t, err)
	}
}

func loadBuiltInPlugin(t *testing.T, key string) *jsplugin.LoadedPlugin {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("tasks", key, "plugin.js"))
	require.NoError(t, err)
	plugin, err := jsplugin.CompilePlugin(string(raw), jsplugin.Options{Key: key})
	require.NoError(t, err)
	return plugin
}

func decodeVideoRequest(t *testing.T, plugin *jsplugin.LoadedPlugin, model string, body map[string]any) (map[string]any, error) {
	t.Helper()
	decoded, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_video", jsplugin.ProtocolRequestContext{
		RouteRequestContext: jsplugin.RouteRequestContext{
			Path:   "/v1/videos",
			Method: "POST",
			Body:   map[string]any{"kind": "json", "value": body},
		},
		Protocol:  "openai_video",
		Operation: "create",
		Model:     model,
	})
	if err != nil {
		return nil, err
	}
	return decoded.Result, nil
}

func TestUnifiedVideoFirstLastFrameAndDraftFields(t *testing.T) {
	const startURL = "https://cdn.example/start.png"
	const endURL = "https://cdn.example/end.png"

	t.Run("doubao supports top-level frames, image roles, draft and draft_task_id", func(t *testing.T) {
		plugin := loadBuiltInPlugin(t, "doubao")
		model := "doubao-seedance-2-5-260628"

		res, err := decodeVideoRequest(t, plugin, model, map[string]any{
			"model":             model,
			"prompt":            "pan across bay",
			"first_frame":       startURL,
			"last_frame":        endURL,
			"return_last_frame": true,
			"draft":             true,
		})
		require.NoError(t, err)
		assert.Equal(t, "image_to_video", res["action"])
		submitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": model, "upstreamModel": model, "baseUrl": "https://ark.example", "apiKey": "sk-test", "requestBody": res["requestBody"],
		})
		require.NoError(t, err)
		body := submitRaw.(map[string]any)["body"].(map[string]any)
		assert.Equal(t, "adaptive", body["ratio"])
		assert.Equal(t, true, body["return_last_frame"])
		assert.Equal(t, true, body["draft"])
		content := body["content"].([]any)
		assert.Equal(t, "first_frame", content[0].(map[string]any)["role"])
		assert.Equal(t, startURL, content[0].(map[string]any)["image_url"].(map[string]any)["url"])
		assert.Equal(t, "last_frame", content[1].(map[string]any)["role"])
		assert.Equal(t, endURL, content[1].(map[string]any)["image_url"].(map[string]any)["url"])

		// Object entries in images[] with roles.
		roleRes, err := decodeVideoRequest(t, plugin, model, map[string]any{
			"model":  model,
			"prompt": "role frames",
			"images": []any{map[string]any{"url": startURL, "role": "first_frame"}, map[string]any{"url": endURL, "role": "last_frame"}},
		})
		require.NoError(t, err)
		roleSubmitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": model, "upstreamModel": model, "baseUrl": "https://ark.example", "apiKey": "sk-test", "requestBody": roleRes["requestBody"],
		})
		require.NoError(t, err)
		roleContent := roleSubmitRaw.(map[string]any)["body"].(map[string]any)["content"].([]any)
		assert.Equal(t, startURL, roleContent[0].(map[string]any)["image_url"].(map[string]any)["url"])
		assert.Equal(t, endURL, roleContent[1].(map[string]any)["image_url"].(map[string]any)["url"])

		// draft_task_id pins originTaskIds and rewrites to upstream task ID.
		draftRes, err := decodeVideoRequest(t, plugin, model, map[string]any{
			"model":         model,
			"draft_task_id": "task_pub_draft",
			"resolution":    "1080p",
		})
		require.NoError(t, err)
		assert.Equal(t, []any{"task_pub_draft"}, draftRes["originTaskIds"])
		draftSubmitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": model, "upstreamModel": model, "baseUrl": "https://ark.example", "apiKey": "sk-test",
			"requestBody": draftRes["requestBody"],
			"originTasks": []any{map[string]any{"taskId": "task_pub_draft", "upstreamTaskId": "cgt-upstream-draft"}},
		})
		require.NoError(t, err)
		draftContent := draftSubmitRaw.(map[string]any)["body"].(map[string]any)["content"].([]any)
		assert.Equal(t, "draft_task", draftContent[0].(map[string]any)["type"])
		assert.Equal(t, "cgt-upstream-draft", draftContent[0].(map[string]any)["draft_task"].(map[string]any)["id"])

		// Reject draft: true combined with draft_task_id.
		_, err = decodeVideoRequest(t, plugin, model, map[string]any{
			"model": model, "draft": true, "draft_task_id": "task_pub_draft",
		})
		require.Error(t, err)

		// Render includes last_frame_url on SUCCESS.
		renderedRaw, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "render"}, map[string]any{}, map[string]any{
			"task_id": "task_1", "status": "SUCCESS", "progress": "100%",
			"data": map[string]any{"content": map[string]any{"last_frame_url": endURL}},
		})
		require.NoError(t, err)
		assert.Equal(t, endURL, renderedRaw.(map[string]any)["last_frame_url"])
	})

	builtInCases := []struct {
		key   string
		model string
		check func(t *testing.T, res map[string]any)
	}{
		{
			key: "alibaba", model: "wan2.2-kf2v-flash",
			check: func(t *testing.T, res map[string]any) {
				rb := res["requestBody"].(map[string]any)
				assert.Equal(t, startURL, rb["first_frame_url"])
				assert.Equal(t, endURL, rb["last_frame_url"])
			},
		},
		{
			key: "hailuo", model: "MiniMax-Hailuo-02",
			check: func(t *testing.T, res map[string]any) {
				meta := res["requestBody"].(map[string]any)["metadata"].(map[string]any)
				assert.Equal(t, startURL, meta["first_frame_image"])
				assert.Equal(t, endURL, meta["last_frame_image"])
			},
		},
		{
			key: "kling", model: "kling-v2-6",
			check: func(t *testing.T, res map[string]any) {
				rb := res["requestBody"].(map[string]any)
				assert.Equal(t, startURL, rb["image"])
				assert.Equal(t, endURL, rb["metadata"].(map[string]any)["image_tail"])
			},
		},
		{
			key: "vidu", model: "viduq2-pro",
			check: func(t *testing.T, res map[string]any) {
				assert.Equal(t, "first_tail_to_video", res["action"])
				assert.Equal(t, []any{startURL, endURL}, res["requestBody"].(map[string]any)["images"])
			},
		},
		{
			key: "xai", model: "grok-imagine-video",
			check: func(t *testing.T, res map[string]any) {
				rb := res["requestBody"].(map[string]any)
				assert.Equal(t, map[string]any{"url": startURL}, rb["image"])
				assert.Equal(t, map[string]any{"url": endURL}, rb["last_frame"])
			},
		},
	}
	for _, tc := range builtInCases {
		t.Run(tc.key+" maps unified first_frame and last_frame", func(t *testing.T) {
			plugin := loadBuiltInPlugin(t, tc.key)
			seconds := 5
			if tc.key == "hailuo" {
				seconds = 6
			}
			res, err := decodeVideoRequest(t, plugin, tc.model, map[string]any{
				"model":       tc.model,
				"prompt":      "frame transition",
				"first_frame": startURL,
				"last_frame":  endURL,
				"seconds":     seconds,
			})
			require.NoError(t, err)
			tc.check(t, res)
		})
	}

	supplierCases := []struct {
		key     string
		model   string
		baseURL string
	}{
		{key: "yuxibox-video", model: "seedance2.5-Y", baseURL: "https://yuxibox.xyz"},
		{key: "mili-video", model: "bd-seedance2.5", baseURL: "https://miliapi.com"},
		{key: "tack2ai-video", model: "doubao-seedance-2-5-260628", baseURL: "https://ai.tack2ai.cn"},
	}
	for _, tc := range supplierCases {
		t.Run(tc.key+" supports frames, draft and last_frame_url", func(t *testing.T) {
			plugin := loadSupplierPlugin(t, tc.key)
			res, err := decodeVideoRequest(t, plugin, tc.model, map[string]any{
				"model":             tc.model,
				"prompt":            "sunset zoom",
				"first_frame":       startURL,
				"last_frame":        endURL,
				"return_last_frame": true,
				"draft":             true,
				"seconds":           5,
			})
			require.NoError(t, err)
			assert.Equal(t, "image_to_video", res["action"])
			submitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
				"model": tc.model, "upstreamModel": tc.model, "baseUrl": tc.baseURL, "apiKey": "sk-test", "requestBody": res["requestBody"],
			})
			require.NoError(t, err)
			body := submitRaw.(map[string]any)["body"].(map[string]any)
			switch tc.key {
			case "yuxibox-video":
				assert.Equal(t, "adaptive", body["ratio"])
				assert.Equal(t, true, body["return_last_frame"])
				assert.Equal(t, true, body["draft"])
				assert.Equal(t, startURL, body["first_frame"])
				assert.Equal(t, endURL, body["last_frame"])
				_, hasInput := body["input"]
				assert.False(t, hasInput)
				_, hasParams := body["parameters"]
				assert.False(t, hasParams)
			case "mili-video":
				assert.Equal(t, "adaptive", body["ratio"])
				assert.Equal(t, true, body["return_last_frame"])
				assert.Equal(t, true, body["draft"])
				images := body["images"].([]any)
				assert.Equal(t, "first_frame", images[0].(map[string]any)["role"])
				assert.Equal(t, "last_frame", images[1].(map[string]any)["role"])
			case "tack2ai-video":
				headers := submitRaw.(map[string]any)["headers"].(map[string]any)
				assert.Equal(t, "td.video.v1", headers["X-TD-Contract"])
				assert.Equal(t, int64(5), body["duration"])
				_, hasSeconds := body["seconds"]
				assert.False(t, hasSeconds)
				assert.Equal(t, "first_last_frame", body["mode"])
				media := body["input"].(map[string]any)["media"].([]any)
				require.Len(t, media, 2)
				assert.Equal(t, "first_frame", media[0].(map[string]any)["type"])
				assert.Equal(t, startURL, media[0].(map[string]any)["url"])
				assert.Equal(t, "last_frame", media[1].(map[string]any)["type"])
				assert.Equal(t, endURL, media[1].(map[string]any)["url"])
				params := body["parameters"].(map[string]any)
				assert.Equal(t, true, params["return_last_frame"])
				assert.Equal(t, true, params["draft"])
			}

			// draft_task_id allowed without prompt and rewrites to upstream task ID.
			draftRes, err := decodeVideoRequest(t, plugin, tc.model, map[string]any{
				"model": tc.model, "draft_task_id": "task_pub_1", "resolution": "1080p",
			})
			require.NoError(t, err)
			assert.Equal(t, []any{"task_pub_1"}, draftRes["originTaskIds"])
			draftSubmitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
				"model": tc.model, "upstreamModel": tc.model, "baseUrl": tc.baseURL, "apiKey": "sk-test",
				"requestBody": draftRes["requestBody"],
				"originTasks": []any{map[string]any{"taskId": "task_pub_1", "upstreamTaskId": "up_draft_9"}},
			})
			require.NoError(t, err)
			draftBody := draftSubmitRaw.(map[string]any)["body"].(map[string]any)
			assert.Equal(t, "up_draft_9", draftBody["draft_task_id"])
			if tc.key == "tack2ai-video" {
				assert.Equal(t, "draft_finalize", draftBody["operation"])
			}

			// Conflict check.
			_, err = decodeVideoRequest(t, plugin, tc.model, map[string]any{
				"model": tc.model, "draft": true, "draft_task_id": "task_pub_1",
			})
			require.Error(t, err)

			// Render exposes last_frame_url on SUCCESS.
			renderedRaw, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "render"}, map[string]any{}, map[string]any{
				"task_id": "task_1", "status": "SUCCESS", "data": map[string]any{"last_frame_url": endURL},
			})
			require.NoError(t, err)
			assert.Equal(t, endURL, renderedRaw.(map[string]any)["last_frame_url"])
		})
	}
}

func TestUnifiedImageLayerDecomposition(t *testing.T) {
	const posterURL = "https://cdn.example/poster.png"
	layerItem := map[string]any{
		"url":              "https://cdn.example/layer-1.png",
		"size":             "480x160",
		"z_index":          int64(1),
		"name":             "title",
		"description":      "Title text",
		"bounding_box":     map[string]any{"absolute": []any{int64(120), int64(80), int64(600), int64(240)}},
		"text_recognition": map[string]any{"text": "HELLO"},
	}

	t.Run("doubao accepts images[] alias and preserves layer metadata", func(t *testing.T) {
		plugin := loadBuiltInPlugin(t, "doubao")
		model := "doubao-seedream-5-5-261028"
		decoded, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{
				Path:   "/v1/images/generations",
				Method: "POST",
				Body: map[string]any{"kind": "json", "value": map[string]any{
					"model":                       model,
					"images":                      []any{map[string]any{"url": posterURL}},
					"size":                        "auto",
					"layer_decomposition":         true,
					"layer_decomposition_options": map[string]any{"max_images": 12, "text_recognition": true},
				}},
			},
			Protocol:  "openai_image",
			Operation: "generate",
			Model:     model,
		})
		require.NoError(t, err)
		assert.Equal(t, "image_to_image", decoded.Result["action"])
		rb := decoded.Result["requestBody"].(map[string]any)
		assert.Equal(t, []any{posterURL}, rb["image"])
		assert.Equal(t, true, rb["layer_decomposition"])

		renderedRaw, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "render"}, map[string]any{"model": model}, map[string]any{
			"created_at": 1700000000,
			"status":     "SUCCESS",
			"data":       map[string]any{"data": []any{map[string]any{"url": "https://cdn.example/title.png", "name": "title"}}},
		})
		require.NoError(t, err)
		item := renderedRaw.(map[string]any)["data"].([]any)[0].(map[string]any)
		assert.Equal(t, "title", item["name"])

		for _, m := range []string{"doubao-seedream-5-0-pro-260628", "doubao-seedream-5-0-flash-260915"} {
			_, err = plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
				RouteRequestContext: jsplugin.RouteRequestContext{
					Path: "/v1/images/generations", Method: "POST",
					Body: map[string]any{"kind": "json", "value": map[string]any{
						"model": m, "image": posterURL, "layer_decomposition": true,
						"layer_decomposition_options": map[string]any{"max_images": 18},
					}},
				},
				Protocol: "openai_image", Operation: "generate", Model: m,
			})
			require.ErrorContains(t, err, "layer_decomposition_options.max_images must be an integer between 2 and 17")

			okRes, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
				RouteRequestContext: jsplugin.RouteRequestContext{
					Path: "/v1/images/generations", Method: "POST",
					Body: map[string]any{"kind": "json", "value": map[string]any{
						"model": m, "image": posterURL, "layer_decomposition": true,
						"layer_decomposition_options": map[string]any{"max_images": 8},
					}},
				},
				Protocol: "openai_image", Operation: "generate", Model: m,
			})
			require.NoError(t, err)
			assert.Equal(t, "image_to_image", okRes.Result["action"])
		}
	})

	t.Run("cangyuan-image supports layer_decomposition without prompt and preserves metadata", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "cangyuan-image")
		model := "gpt-image-2"
		decoded, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{
				Path:   "/v1/images/generations",
				Method: "POST",
				Body: map[string]any{"kind": "json", "value": map[string]any{
					"model":                       model,
					"image":                       posterURL,
					"size":                        "auto",
					"layer_decomposition":         true,
					"layer_decomposition_options": map[string]any{"max_images": 12, "text_recognition": true},
				}},
			},
			Protocol:  "openai_image",
			Operation: "generate",
			Model:     model,
		})
		require.NoError(t, err)
		assert.Equal(t, "edit_image", decoded.Result["action"])

		submitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": model, "upstreamModel": model, "action": decoded.Result["action"],
			"baseUrl": "https://direct-api.cangyuansuanli.cn", "apiKey": "sk-test", "requestBody": decoded.Result["requestBody"],
		})
		require.NoError(t, err)
		body := submitRaw.(map[string]any)["body"].(map[string]any)
		assert.Equal(t, "auto", body["size"])
		assert.Equal(t, true, body["layer_decomposition"])
		assert.Equal(t, map[string]any{"max_images": 12, "text_recognition": true}, body["layer_decomposition_options"])
		_, hasPrompt := body["prompt"]
		assert.False(t, hasPrompt)

		usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
			"model": model, "upstreamModel": model, "action": decoded.Result["action"], "requestBody": decoded.Result["requestBody"],
		})
		require.NoError(t, err)
		assert.Equal(t, int64(12), usage["image_count"])

		// Missing input image rejected.
		_, err = plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{
				Path: "/v1/images/generations", Method: "POST",
				Body: map[string]any{"kind": "json", "value": map[string]any{"model": model, "layer_decomposition": true}},
			},
			Protocol: "openai_image", Operation: "generate", Model: model,
		})
		require.Error(t, err)

		// Invalid max_images rejected.
		_, err = plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{
				Path: "/v1/images/generations", Method: "POST",
				Body: map[string]any{"kind": "json", "value": map[string]any{
					"model": model, "image": posterURL, "layer_decomposition": true,
					"layer_decomposition_options": map[string]any{"max_images": 129},
				}},
			},
			Protocol: "openai_image", Operation: "generate", Model: model,
		})
		require.Error(t, err)

		// Render preserves layer fields.
		renderedRaw, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "render"}, map[string]any{"model": model}, map[string]any{
			"created_at": 1700000000,
			"status":     "SUCCESS",
			"data":       map[string]any{"data": []any{layerItem}},
		})
		require.NoError(t, err)
		assert.Equal(t, []any{layerItem}, renderedRaw.(map[string]any)["data"])
	})

	t.Run("image and audio plugins expose listArtifacts and buildContentRequest", func(t *testing.T) {
		for _, tc := range []struct {
			key      string
			data     map[string]any
			wantKey  string
			wantType string
			wantURL  string
		}{
			{
				key:      "cangyuan-image",
				data:     map[string]any{"data": []any{map[string]any{"url": "https://cdn.example/img.png"}}},
				wantKey:  "image-0",
				wantType: "image",
				wantURL:  "https://cdn.example/img.png",
			},
			{
				key:      "seedance-audio",
				data:     map[string]any{"audio_urls": []any{"https://cdn.example/a.wav"}},
				wantKey:  "audio-0",
				wantType: "audio",
				wantURL:  "https://cdn.example/a.wav",
			},
			{
				key:      "doubao-tts",
				data:     map[string]any{"url": "https://cdn.example/tts.mp3", "_format": "mp3"},
				wantKey:  "audio-0",
				wantType: "audio",
				wantURL:  "https://cdn.example/tts.mp3",
			},
		} {
			t.Run(tc.key, func(t *testing.T) {
				plugin := loadSupplierPlugin(t, tc.key)
				artifacts, err := plugin.CallListArtifacts(t.Context(), map[string]any{
					"taskId": "task_1", "status": "SUCCESS", "data": tc.data,
				})
				require.NoError(t, err)
				require.Len(t, artifacts, 1)
				assert.Equal(t, tc.wantKey, artifacts[0].Key)
				assert.Equal(t, tc.wantType, artifacts[0].Type)

				desc, err := plugin.CallRequestDescriptor(t.Context(), "buildContentRequest", map[string]any{
					"artifactKey": tc.wantKey, "data": tc.data, "clientRequest": map[string]any{"method": "GET"},
				})
				require.NoError(t, err)
				assert.Equal(t, tc.wantURL, desc.URL)
				assert.True(t, desc.Credentialless)
			})
		}

		// doubao-tts inline base64 yields no external artifact (served via render fallback).
		tts := loadSupplierPlugin(t, "doubao-tts")
		artifacts, err := tts.CallListArtifacts(t.Context(), map[string]any{
			"taskId": "task_2", "status": "SUCCESS", "data": map[string]any{"audio": "QUJD", "_format": "mp3"},
		})
		require.NoError(t, err)
		assert.Empty(t, artifacts)

		// Built-in doubao plugin projects audio artifacts for seed-audio tasks.
		doubaoRaw, err := os.ReadFile(filepath.Join("tasks", "doubao", "plugin.js"))
		require.NoError(t, err)
		doubaoPlugin, err := jsplugin.CompilePlugin(string(doubaoRaw), jsplugin.Options{Key: "doubao"})
		require.NoError(t, err)
		audioData := map[string]any{
			"output_format": "wav",
			"content":       map[string]any{"audios": []any{map[string]any{"url": "https://cdn.example/doubao.wav"}}},
		}
		audioArtifacts, err := doubaoPlugin.CallListArtifacts(t.Context(), map[string]any{
			"taskId": "task_3", "status": "SUCCESS", "action": "generate_audio", "data": audioData,
		})
		require.NoError(t, err)
		require.Len(t, audioArtifacts, 1)
		assert.Equal(t, "audio-0", audioArtifacts[0].Key)
		assert.Equal(t, "audio", audioArtifacts[0].Type)
		audioDesc, err := doubaoPlugin.CallRequestDescriptor(t.Context(), "buildContentRequest", map[string]any{
			"artifactKey": "audio-0", "action": "generate_audio", "data": audioData, "clientRequest": map[string]any{"method": "GET"},
		})
		require.NoError(t, err)
		assert.Equal(t, "https://cdn.example/doubao.wav", audioDesc.URL)
		assert.True(t, audioDesc.Credentialless)
	})
}

func TestTack2AISupplierPluginsAndCoexistence(t *testing.T) {
	t.Run("tack2ai-video v2 covers all 59 models, case mapping, upscale, smart duration, and archiving", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "tack2ai-video")
		assert.Equal(t, "2.2.1", plugin.Meta.Version)
		assert.Len(t, plugin.Meta.Models, 59)

		for _, m := range plugin.Meta.Models {
			body := map[string]any{"model": m, "prompt": "ocean sunrise"}
			if m == "topaz-starlight2.6" || m == "topaz-starlight-2.6" {
				body = map[string]any{"model": m, "videos": []any{"https://cdn.example/in.mp4"}, "source_seconds": 7}
			}
			usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
				"model":         m,
				"upstreamModel": m,
				"requestBody":   body,
			})
			require.NoError(t, err, "model %s extractUsage failed", m)
			assert.NotEmpty(t, usage, "model %s returned empty usage", m)
		}

		caseMap := map[string]string{
			"MiniMax-H3":     "minimax-h3",
			"happywan":       "HappyWan",
			"happywan-prime": "HappyWan-prime",
			"magi-2":         "MAGI-2",
			"pixverse-v7":    "PixVerse-V7",
		}
		for localName, upstreamName := range caseMap {
			descRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
				"model":         localName,
				"upstreamModel": localName,
				"baseUrl":       "https://ai.tack2ai.cn",
				"apiKey":        "sk-test",
				"publicTaskId":  "pub_" + localName,
				"requestBody":   map[string]any{"model": localName, "prompt": "test clip", "seconds": 5},
			})
			require.NoError(t, err)
			desc := descRaw.(map[string]any)
			assert.Equal(t, upstreamName, desc["body"].(map[string]any)["model"])
			assert.Equal(t, "td.video.v1", desc["headers"].(map[string]any)["X-TD-Contract"])
			assert.Equal(t, "pub_"+localName, desc["headers"].(map[string]any)["Idempotency-Key"])
		}

		// topaz-starlight2.6 video upscale omits prompt requirement and requires Idempotency-Key.
		decoded, err := decodeVideoRequest(t, plugin, "topaz-starlight2.6", map[string]any{
			"model":                "topaz-starlight2.6",
			"videos":               []any{"https://cdn.example/src.mp4"},
			"source_seconds":       5,
			"scale":                2,
			"enhancement_strength": 0.7,
		})
		require.NoError(t, err)
		assert.Equal(t, "upscale_video", decoded["action"])
		upscaleRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model":         "topaz-starlight2.6",
			"upstreamModel": "topaz-starlight2.6",
			"baseUrl":       "https://ai.tack2ai.cn",
			"apiKey":        "sk-test",
			"requestBody":   decoded["requestBody"],
		})
		require.NoError(t, err)
		upscaleDesc := upscaleRaw.(map[string]any)
		assert.Equal(t, "td.video-upscale.v1", upscaleDesc["headers"].(map[string]any)["X-TD-Contract"])
		assert.NotEmpty(t, upscaleDesc["headers"].(map[string]any)["Idempotency-Key"])
		upscaleBody := upscaleDesc["body"].(map[string]any)
		assert.Equal(t, "topaz-starlight2.6", upscaleBody["model"])
		media := upscaleBody["input"].(map[string]any)["media"].([]any)
		assert.Equal(t, "reference_video", media[0].(map[string]any)["type"])
		assert.Equal(t, "https://cdn.example/src.mp4", media[0].(map[string]any)["url"])
		_, hasPrompt := upscaleBody["prompt"]
		assert.False(t, hasPrompt)

		// Missing video rejected for topaz-starlight2.6.
		_, err = decodeVideoRequest(t, plugin, "topaz-starlight2.6", map[string]any{"model": "topaz-starlight2.6"})
		require.Error(t, err)
		_, err = decodeVideoRequest(t, plugin, "topaz-starlight2.6", map[string]any{"videos": []any{"https://cdn.example/src.mp4"}})
		require.ErrorContains(t, err, "source_seconds")
		upscaleTask := map[string]any{"model": "topaz-starlight2.6", "requestBody": decoded["requestBody"]}
		upscaleReservation, err := plugin.CallUsage(t.Context(), "extractUsage", upscaleTask)
		require.NoError(t, err)
		assert.Equal(t, int64(180), upscaleReservation["seconds"])
		upscaleReceipt, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", upscaleTask, map[string]any{"body": map[string]any{"id": "vid"}})
		require.NoError(t, err)
		upscaleTask["state"] = upscaleReceipt.(map[string]any)["state"]
		upscaleDeclared, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", upscaleTask, map[string]any{}, map[string]any{})
		require.NoError(t, err)
		assert.Equal(t, int64(5), upscaleDeclared["seconds"])
		assert.Equal(t, "declared", upscaleDeclared["duration_source"])
		upscaleReported, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", upscaleTask, map[string]any{}, map[string]any{"billing": map[string]any{"billed_seconds": 9}})
		require.NoError(t, err)
		assert.Equal(t, int64(9), upscaleReported["seconds"])
		assert.Equal(t, "reported", upscaleReported["duration_source"])

		// Smart duration -1 reserves model max and forwards duration: -1 upstream.
		for _, sc := range []struct {
			model   string
			wantMax int64
		}{
			{model: "doubao-seedance-2-0-260128", wantMax: 15},
			{model: "wan3.0-video", wantMax: 30},
		} {
			smartReq := map[string]any{"model": sc.model, "prompt": "auto length", "seconds": -1}
			smartSubmitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
				"model": sc.model, "upstreamModel": sc.model, "baseUrl": "https://ai.tack2ai.cn", "apiKey": "sk-test", "requestBody": smartReq,
			})
			require.NoError(t, err)
			smartBody := smartSubmitRaw.(map[string]any)["body"].(map[string]any)
			assert.Equal(t, int64(-1), smartBody["duration"])
			_, hasSeconds := smartBody["seconds"]
			assert.False(t, hasSeconds)
			if sc.model == "wan3.0-video" {
				assert.Equal(t, "720P", smartBody["resolution"])
			}
			smartUsage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
				"model": sc.model, "upstreamModel": sc.model, "requestBody": smartReq,
			})
			require.NoError(t, err)
			if sc.model == "doubao-seedance-2-0-260128" {
				assert.Equal(t, int64(324000), smartUsage["tokens"])
				assert.Equal(t, "no", smartUsage["reference_video"])
			} else {
				assert.Equal(t, sc.wantMax, smartUsage["seconds"])
			}
		}

		// Token-billed doubao-seedance settles from usage.completion_tokens; per-request and total-seconds profiles match Tack2AI billing.
		tokSettled, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete",
			map[string]any{"model": "doubao-seedance-2-5-260628"},
			map[string]any{"status": "SUCCESS"},
			map[string]any{"usage": map[string]any{"completion_tokens": 123456}},
		)
		require.NoError(t, err)
		assert.Equal(t, int64(123456), tokSettled["tokens"])

		flashSingleUsage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
			"model": "seedance-2.5-flash single", "upstreamModel": "seedance-2.5-flash single",
			"requestBody": map[string]any{"model": "seedance-2.5-flash single", "prompt": "clip"},
		})
		require.NoError(t, err)
		assert.Equal(t, int64(1), flashSingleUsage["count"])

		happywanUsage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
			"model": "happywan", "upstreamModel": "happywan",
			"requestBody": map[string]any{"model": "happywan", "prompt": "clip", "seconds": 5, "videos": []any{map[string]any{"url": "https://cdn.example/r.mp4", "duration": 3}}},
		})
		require.NoError(t, err)
		assert.Equal(t, int64(5), happywanUsage["seconds"])
		assert.Equal(t, int64(30), happywanUsage["reference_seconds"])
		prime := map[string]any{"model": "wan3.0-video-prime", "requestBody": map[string]any{
			"prompt": "clip", "videos": []any{"https://cdn.example/r.mp4"}, "reference_seconds": 3,
		}}
		primeUsage, err := plugin.CallUsage(t.Context(), "extractUsage", prime)
		require.NoError(t, err)
		assert.Equal(t, "1080p", primeUsage["resolution"])
		assert.Equal(t, int64(15), primeUsage["reference_seconds"])
		receipt, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", prime, map[string]any{"body": map[string]any{"id": "vid"}})
		require.NoError(t, err)
		prime["state"] = receipt.(map[string]any)["state"]
		fromRequest, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", prime, map[string]any{}, map[string]any{})
		require.NoError(t, err)
		assert.Equal(t, int64(3), fromRequest["reference_seconds"])
		assert.Equal(t, "declared", fromRequest["reference_duration_source"])
		wanNoRef, err := decodeVideoRequest(t, plugin, "wan3.0-video", map[string]any{"prompt": "clip", "videos": []any{"https://cdn.example/r.mp4"}})
		require.NoError(t, err)
		wanNoRefUsage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{"model": "wan3.0-video", "requestBody": wanNoRef["requestBody"]})
		require.NoError(t, err)
		assert.Equal(t, int64(15), wanNoRefUsage["reference_seconds"])
		assert.Equal(t, "reserved", wanNoRefUsage["reference_duration_source"])

		// Verify TD video mode inference, parameter whitelists, ratio filtering, and duration normalization.
		for _, tc := range []struct {
			name      string
			model     string
			req       map[string]any
			wantMode  string
			wantRatio any
			hasRatio  bool
			wantRes   string
			wantDur   int64
			hasParams bool
			checkP    func(t *testing.T, p map[string]any)
			wantMedia []string
		}{
			{
				name: "seedance-2.6-flash jm t2v strips adaptive and params",
				model: "seedance-2.6-flash jm",
				req: map[string]any{"prompt": "waves", "ratio": "adaptive", "resolution": "720p", "seconds": 5, "generate_audio": true, "watermark": false},
				wantMode: "text_to_video", hasRatio: false, wantRes: "720p", wantDur: 5, hasParams: false,
			},
			{
				name: "seedance-2.6-flash jm single reference_image uses multi_ref",
				model: "seedance-2.6-flash jm",
				req: map[string]any{"prompt": "waves", "images": []any{map[string]any{"url": "https://cdn.example/r.png", "role": "reference_image"}}, "resolution": "480p", "seconds": 5},
				wantMode: "multi_ref", hasRatio: false, wantRes: "480p", wantDur: 5, hasParams: false, wantMedia: []string{"reference_image"},
			},
			{
				name: "seedance-2.6-flash jm single first_frame uses image_to_video",
				model: "seedance-2.6-flash jm",
				req: map[string]any{"prompt": "waves", "first_frame": "https://cdn.example/f.png", "resolution": "720p", "seconds": 5},
				wantMode: "image_to_video", hasRatio: false, wantRes: "720p", wantDur: 5, hasParams: false, wantMedia: []string{"first_frame"},
			},
			{
				name: "minimax h3 downgrades frames to reference_image and strips params",
				model: "minimax h3",
				req: map[string]any{"prompt": "hero", "first_frame": "https://cdn.example/f.png", "last_frame": "https://cdn.example/l.png", "ratio": "adaptive", "generate_audio": false},
				wantMode: "multi_ref", hasRatio: false, wantRes: "768p", wantDur: 5, hasParams: false, wantMedia: []string{"reference_image", "reference_image"},
			},
			{
				name: "muse-video clamps default duration to 10 and omits params",
				model: "muse-video",
				req: map[string]any{"prompt": "forest", "ratio": "adaptive", "generate_audio": true},
				wantMode: "text_to_video", hasRatio: false, wantRes: "720p", wantDur: 10, hasParams: false,
			},
			{
				name: "muse-video snaps invalid 5s duration to 10s",
				model: "muse-video",
				req: map[string]any{"prompt": "forest", "seconds": 5},
				wantMode: "text_to_video", hasRatio: false, wantRes: "720p", wantDur: 10, hasParams: false,
			},
			{
				name: "muse-2.0 forces 720p and omits params",
				model: "muse-2.0",
				req: map[string]any{"prompt": "sky", "resolution": "1080p", "ratio": "16:9", "generate_audio": true},
				wantMode: "text_to_video", hasRatio: true, wantRatio: "16:9", wantRes: "720p", wantDur: 5, hasParams: false,
			},
			{
				name: "wan3.0-video maps generate_audio to audio and strips draft/return_last_frame",
				model: "wan3.0-video",
				req: map[string]any{"prompt": "city", "generate_audio": true, "watermark": false, "draft": true, "return_last_frame": true, "ratio": "adaptive"},
				wantMode: "text_to_video", hasRatio: true, wantRatio: "adaptive", wantRes: "720P", wantDur: 5, hasParams: true,
				checkP: func(t *testing.T, p map[string]any) {
					assert.Equal(t, true, p["audio"])
					assert.Equal(t, false, p["watermark"])
					assert.NotContains(t, p, "generate_audio")
					assert.NotContains(t, p, "draft")
					assert.NotContains(t, p, "return_last_frame")
				},
			},
			{
				name: "doubao-seedance-2-6-261215 keeps generate_audio, watermark and adaptive",
				model: "doubao-seedance-2-6-261215",
				req: map[string]any{"prompt": "city", "generate_audio": true, "watermark": false, "draft": true, "ratio": "adaptive"},
				wantMode: "text_to_video", hasRatio: true, wantRatio: "adaptive", wantRes: "720p", wantDur: 5, hasParams: true,
				checkP: func(t *testing.T, p map[string]any) {
					assert.Equal(t, true, p["generate_audio"])
					assert.Equal(t, false, p["watermark"])
					assert.NotContains(t, p, "draft")
				},
			},
			{
				name: "seedance-2.6 Special enforces min duration 10 and multi_ref",
				model: "seedance-2.6 Special",
				req: map[string]any{"prompt": "epic", "first_frame": "https://cdn.example/f.png", "seconds": 5, "ratio": "adaptive"},
				wantMode: "multi_ref", hasRatio: true, wantRatio: "adaptive", wantRes: "720p", wantDur: 10, hasParams: false, wantMedia: []string{"reference_image"},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				descRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
					"model": tc.model, "upstreamModel": tc.model, "baseUrl": "https://ai.tack2ai.cn", "apiKey": "sk-test", "requestBody": tc.req,
				})
				require.NoError(t, err)
				body := descRaw.(map[string]any)["body"].(map[string]any)
				assert.Equal(t, tc.wantMode, body["mode"])
				assert.Equal(t, tc.wantRes, body["resolution"])
				assert.Equal(t, tc.wantDur, body["duration"])
				r, hasR := body["ratio"]
				assert.Equal(t, tc.hasRatio, hasR)
				if tc.hasRatio {
					assert.Equal(t, tc.wantRatio, r)
				}
				p, hasP := body["parameters"]
				assert.Equal(t, tc.hasParams, hasP)
				if tc.hasParams && tc.checkP != nil {
					tc.checkP(t, p.(map[string]any))
				}
				if len(tc.wantMedia) > 0 {
					media := body["input"].(map[string]any)["media"].([]any)
					require.Len(t, media, len(tc.wantMedia))
					for i, wantType := range tc.wantMedia {
						assert.Equal(t, wantType, media[i].(map[string]any)["type"])
					}
				}
			})
		}

		// Non-smart model rejects -1 duration.
		_, err = decodeVideoRequest(t, plugin, "minimax h3", map[string]any{"model": "minimax h3", "prompt": "bad", "seconds": -1})
		require.Error(t, err)

		// delivery_status: archiving keeps polling in progress; ready completes.
		archivingRaw, err := plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{}, map[string]any{
			"status": "succeeded", "delivery_status": "archiving",
		})
		require.NoError(t, err)
		assert.Equal(t, "IN_PROGRESS", archivingRaw.(map[string]any)["status"])
		assert.Equal(t, "99%", archivingRaw.(map[string]any)["progress"])

		readyRaw, err := plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{}, map[string]any{
			"status": "succeeded", "delivery_status": "ready", "video_url": "https://cdn.example/out.mp4",
		})
		require.NoError(t, err)
		assert.Equal(t, "SUCCESS", readyRaw.(map[string]any)["status"])

		// Settlement reads billing.billed_seconds and billing.input_seconds.
		settled, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete",
			map[string]any{"model": "wan3.0-video"},
			map[string]any{"status": "SUCCESS"},
			map[string]any{"billing": map[string]any{"billed_seconds": 8, "input_seconds": 3}},
		)
		require.NoError(t, err)
		assert.Equal(t, int64(5), settled["seconds"])
		assert.Equal(t, int64(3), settled["reference_seconds"])
		assert.Equal(t, "reported", settled["reference_duration_source"])

		// metadata.url direct delivery (upstream_direct) and expired cos_private fallback.
		directVideo, err := plugin.CallRequestDescriptor(t.Context(), "buildContentRequest", map[string]any{
			"baseUrl": "https://ai.tack2ai.cn", "apiKey": "sk-test", "upstreamTaskId": "task_up_1",
			"artifactKey": "video", "clientRequest": map[string]any{"method": "GET"},
			"data": map[string]any{"metadata": map[string]any{
				"delivery_mode": "upstream_direct",
				"url":           "https://oss.example/direct/result.mp4",
			}},
		})
		require.NoError(t, err)
		assert.Equal(t, "https://oss.example/direct/result.mp4", directVideo.URL)
		assert.True(t, directVideo.Credentialless)

		expiredCos, err := plugin.CallRequestDescriptor(t.Context(), "buildContentRequest", map[string]any{
			"baseUrl": "https://ai.tack2ai.cn", "apiKey": "sk-test", "upstreamTaskId": "task_up_2",
			"artifactKey": "video", "clientRequest": map[string]any{"method": "GET"},
			"data": map[string]any{"metadata": map[string]any{
				"delivery_mode":  "cos_private",
				"url":            "https://cos.example/expired.mp4",
				"url_expires_at": "2020-01-01T00:00:00Z",
			}},
		})
		require.NoError(t, err)
		assert.Equal(t, "https://ai.tack2ai.cn/v1/videos/task_up_2/content", expiredCos.URL)
		assert.Equal(t, "Bearer sk-test", expiredCos.Headers["Authorization"])
	})

	t.Run("tack2ai-image v1 covers all 26 models, family sizes, layers, sync/async, and payload billing", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "tack2ai-image")
		assert.Equal(t, "1.1.1", plugin.Meta.Version)
		assert.Len(t, plugin.Meta.Models, 26)

		for _, m := range plugin.Meta.Models {
			usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
				"model":         m,
				"upstreamModel": m,
				"requestBody":   map[string]any{"model": m, "prompt": "a red apple"},
			})
			require.NoError(t, err, "model %s extractUsage failed", m)
			assert.NotEmpty(t, usage, "model %s returned empty usage", m)
		}

		for size, expected := range map[string]string{"3136x1344": "2k", "2880x2880": "4k", "3840x2160": "4k"} {
			usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
				"model": "gpt-image-2.6-flare", "requestBody": map[string]any{"size": size, "resolution": "1k"},
			})
			require.NoError(t, err)
			assert.Equal(t, expected, usage["resolution"], size)
		}
		// Per-family size normalization.
		sizeCases := []struct {
			model    string
			req      map[string]any
			wantSize any
			hasSize  bool
		}{
			{model: "gpt-image-2.6-sunburst", req: map[string]any{"prompt": "cat", "size": "2k", "quality": "high"}, wantSize: "2048x2048", hasSize: true},
			{model: "seedream-5.5", req: map[string]any{"prompt": "cat", "size": "4k"}, wantSize: "2K", hasSize: true},
			{model: "banana-2.1", req: map[string]any{"prompt": "cat", "size": "4k"}, wantSize: "4K", hasSize: true},
			{model: "nano-banana-3", req: map[string]any{"prompt": "cat", "size": "8k"}, wantSize: "8k", hasSize: true},
			{model: "banana-2.1 async", req: map[string]any{"prompt": "cat", "size": "2K"}, wantSize: "2k", hasSize: true},
			{model: "muse-image", req: map[string]any{"prompt": "cat", "aspect_ratio": "16:9"}, hasSize: false},
			{model: "midjourney-niji-8", req: map[string]any{"prompt": "cat", "style": "anime"}, hasSize: false},
		}
		for _, sc := range sizeCases {
			descRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
				"model": sc.model, "upstreamModel": sc.model, "baseUrl": "https://ai.tack2ai.cn", "apiKey": "sk-test", "requestBody": sc.req,
			})
			require.NoError(t, err)
			body := descRaw.(map[string]any)["body"].(map[string]any)
			got, exists := body["size"]
			assert.Equal(t, sc.hasSize, exists, "model %s size presence mismatch", sc.model)
			if sc.hasSize {
				assert.Equal(t, sc.wantSize, got, "model %s size value mismatch", sc.model)
			}
		}

		// nano-banana-3 layer decomposition maps layer and layer_max_count and preserves metadata in render.
		layerDecoded, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{
				Path:   "/v1/images/generations",
				Method: "POST",
				Body: map[string]any{"kind": "json", "value": map[string]any{
					"model":                       "nano-banana-3",
					"image":                       "https://cdn.example/poster.png",
					"layer_decomposition":         true,
					"layer_decomposition_options": map[string]any{"max_images": 6},
				}},
			},
			Protocol:  "openai_image",
			Operation: "generate",
			Model:     "nano-banana-3",
		})
		require.NoError(t, err)
		assert.Equal(t, "edit_image", layerDecoded.Result["action"])
		layerSubmitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "nano-banana-3", "upstreamModel": "nano-banana-3", "action": "edit_image",
			"baseUrl": "https://ai.tack2ai.cn", "apiKey": "sk-test", "requestBody": layerDecoded.Result["requestBody"],
		})
		require.NoError(t, err)
		layerDesc := layerSubmitRaw.(map[string]any)
		assert.Equal(t, "https://ai.tack2ai.cn/v1/images/edits", layerDesc["url"])
		assert.Equal(t, "td.image.v1", layerDesc["headers"].(map[string]any)["X-TD-Contract"])
		assert.Equal(t, []any{"https://cdn.example/poster.png"}, layerDesc["body"].(map[string]any)["image"])
		assert.NotContains(t, layerDesc["body"].(map[string]any), "images")
		assert.Equal(t, true, layerDesc["body"].(map[string]any)["layer"])
		assert.Equal(t, int64(6), layerDesc["body"].(map[string]any)["layer_max_count"])

		// GPT-Image maps (aspect_ratio, resolution) to exact valid pixel size.
		gpt2kRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "gpt-image-2.6-flare", "upstreamModel": "gpt-image-2.6-flare", "baseUrl": "https://ai.tack2ai.cn", "apiKey": "sk-test",
			"requestBody": map[string]any{"prompt": "banner", "aspect_ratio": "16:9", "resolution": "2k", "output_format": "webp"},
		})
		require.NoError(t, err)
		gpt2kBody := gpt2kRaw.(map[string]any)["body"].(map[string]any)
		assert.Equal(t, "2048x1152", gpt2kBody["size"])
		assert.Equal(t, "png", gpt2kBody["output_format"])

		gpt4kRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "gpt-image-2.6-flare", "upstreamModel": "gpt-image-2.6-flare", "baseUrl": "https://ai.tack2ai.cn", "apiKey": "sk-test",
			"requestBody": map[string]any{"prompt": "poster", "size": "9:16", "resolution": "4k"},
		})
		require.NoError(t, err)
		assert.Equal(t, "2160x3840", gpt4kRaw.(map[string]any)["body"].(map[string]any)["size"])

		// Multipart edit prefers image_urls (for nano-banana-3) and falls back to __fileRef dataUrl.
		mpURLDecoded, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{
				Path: "/v1/images/edits", Method: "POST",
				Body: map[string]any{
					"kind":   "multipart",
					"fields": map[string]any{"model": []any{"nano-banana-3"}, "prompt": []any{"relight"}, "image_urls": []any{"https://cdn.example/src.png"}},
					"files":  []any{map[string]any{"ref": "request_file:image", "field": "image", "filename": "a.png", "mimeType": "image/png", "size": 100}},
				},
			},
			Protocol: "openai_image", Operation: "edit", Model: "nano-banana-3",
		})
		require.NoError(t, err)
		assert.Equal(t, []any{"https://cdn.example/src.png"}, mpURLDecoded.Result["requestBody"].(map[string]any)["images"])

		mpFileDecoded, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{
				Path: "/v1/images/edits", Method: "POST",
				Body: map[string]any{
					"kind":   "multipart",
					"fields": map[string]any{"model": []any{"gpt-image-2.6-flare"}, "prompt": []any{"relight"}},
					"files":  []any{map[string]any{"ref": "request_file:image", "field": "image", "filename": "a.png", "mimeType": "image/png", "size": 100}},
				},
			},
			Protocol: "openai_image", Operation: "edit", Model: "gpt-image-2.6-flare",
		})
		require.NoError(t, err)
		fileImgs := mpFileDecoded.Result["requestBody"].(map[string]any)["images"].([]any)
		require.Len(t, fileImgs, 1)
		assert.Equal(t, "request_file:image", fileImgs[0].(map[string]any)["__fileRef"])
		assert.Equal(t, "dataUrl", fileImgs[0].(map[string]any)["encoding"])

		// Sync immediate vs async submit + payload-based extractUsageOnComplete.
		syncRaw, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse",
			map[string]any{"publicTaskId": "pub_img_1"},
			map[string]any{"statusCode": 200, "body": map[string]any{"data": []any{map[string]any{"url": "https://cdn.example/img.png"}}}},
		)
		require.NoError(t, err)
		assert.Equal(t, "SUCCESS", syncRaw.(map[string]any)["immediate"].(map[string]any)["status"])

		asyncRaw, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse",
			map[string]any{"publicTaskId": "pub_img_2"},
			map[string]any{"statusCode": 200, "body": map[string]any{"task_id": "img_task_9", "status": "queued"}},
		)
		require.NoError(t, err)
		_, hasImmediate := asyncRaw.(map[string]any)["immediate"]
		assert.False(t, hasImmediate)
		assert.Equal(t, "img_task_9", asyncRaw.(map[string]any)["taskId"])

		splitUsage, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete",
			map[string]any{"model": "seedream-5.5"},
			map[string]any{"status": "SUCCESS"},
			map[string]any{"data": []any{
				map[string]any{"url": "https://cdn.example/a.png"},
				map[string]any{"b64_json": "QUJD"},
				map[string]any{"revised_prompt": "no payload"},
			}},
		)
		require.NoError(t, err)
		assert.Equal(t, int64(1), splitUsage["image_count"])
	})

	t.Run("tack2ai-audio v1 covers all 4 models, explicit mode, archiving, artifacts, and ceiling seconds", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "tack2ai-audio")
		assert.Equal(t, "1.1.1", plugin.Meta.Version)
		assert.Len(t, plugin.Meta.Models, 4)

		for _, m := range plugin.Meta.Models {
			usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
				"model": m, "upstreamModel": m, "requestBody": map[string]any{"model": m, "prompt": "hello"},
			})
			require.NoError(t, err)
			assert.NotEmpty(t, usage)
		}
		dubUsage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
			"model": "seed-audio-1.5", "upstreamModel": "seed-audio-1.5",
			"requestBody": map[string]any{"model": "seed-audio-1.5", "prompt": "dub", "videos": []any{"https://cdn.example/in.mp4"}},
		})
		require.NoError(t, err)
		assert.Equal(t, "yes", dubUsage["video_input"])
		orUsage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
			"model": "seed-audio-1.5 OR", "upstreamModel": "seed-audio-1.5 OR",
			"requestBody": map[string]any{"model": "seed-audio-1.5 OR", "mode": "audio_separation", "source_seconds": 61, "audios": []any{"https://cdn.example/in.mp3"}},
		})
		require.NoError(t, err)
		assert.Equal(t, int64(6), orUsage["count"])
		assert.Equal(t, "audio_separation", orUsage["mode"])
		for _, m := range []string{"seed-audio-1.0 OR", "seed-audio-1.5 OR"} {
			usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
				"model": m, "requestBody": map[string]any{"input": strings.Repeat("界", 800) + "🌍"},
			})
			require.NoError(t, err)
			assert.Equal(t, int64(2), usage["count"])
			complete, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", map[string]any{"model": m}, map[string]any{}, map[string]any{})
			require.NoError(t, err)
			assert.NotContains(t, complete, "count")
		}
		dub := map[string]any{"model": "seed-audio-1.5 OR", "requestBody": map[string]any{
			"mode": "video_translation_dubbing", "target_languages": []any{"en", "fr"}, "source_seconds": 63,
			"videos": []any{"https://cdn.example/in.mp4"},
		}}
		reserved, err := plugin.CallUsage(t.Context(), "extractUsage", dub)
		require.NoError(t, err)
		assert.Equal(t, int64(12), reserved["count"])
		response, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", dub, map[string]any{"body": map[string]any{"id": "audio"}})
		require.NoError(t, err)
		dub["state"] = response.(map[string]any)["state"]
		for _, tc := range []struct {
			billing map[string]any
			want    int64
			source  string
		}{
			{map[string]any{"source_seconds": 121}, 6, "reported"},
			{map[string]any{}, 4, "declared"},
		} {
			charged, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", dub, map[string]any{}, map[string]any{"billing": tc.billing})
			require.NoError(t, err)
			assert.Equal(t, tc.want, charged["count"])
			assert.Equal(t, tc.source, charged["duration_source"])
		}

		// Explicit mode on POST /v1/audio/tasks.
		submitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model":         "seed-audio-1.5",
			"upstreamModel": "seed-audio-1.5",
			"baseUrl":       "https://ai.tack2ai.cn",
			"apiKey":        "sk-test",
			"requestBody":   map[string]any{"model": "seed-audio-1.5", "prompt": "你好世界"},
		})
		require.NoError(t, err)
		submitDesc := submitRaw.(map[string]any)
		assert.Equal(t, "https://ai.tack2ai.cn/v1/audio/tasks", submitDesc["url"])
		assert.Equal(t, "td.audio.v1", submitDesc["headers"].(map[string]any)["X-TD-Contract"])
		assert.Equal(t, "audio_generation", submitDesc["body"].(map[string]any)["mode"])

		// seed-audio-1.5 OR reserves 6 * langs when source_seconds omitted.
		orNoDurUsage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
			"model": "seed-audio-1.5 OR", "upstreamModel": "seed-audio-1.5 OR",
			"requestBody": map[string]any{"model": "seed-audio-1.5 OR", "mode": "audio_separation", "audios": []any{"https://cdn.example/mix.wav"}},
		})
		require.NoError(t, err)
		assert.Equal(t, int64(6), orNoDurUsage["count"])
		assert.Equal(t, "reserved", orNoDurUsage["duration_source"])

		// Archiving stays IN_PROGRESS, ready completes.
		archivingRaw, err := plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{}, map[string]any{
			"status": "succeeded", "delivery_status": "archiving",
		})
		require.NoError(t, err)
		assert.Equal(t, "IN_PROGRESS", archivingRaw.(map[string]any)["status"])

		readyRaw, err := plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{}, map[string]any{
			"status": "succeeded", "delivery_status": "ready",
		})
		require.NoError(t, err)
		assert.Equal(t, "SUCCESS", readyRaw.(map[string]any)["status"])

		// Artifact content falls back to /v1/tasks/{id}/artifacts/audio-0/content with Bearer auth.
		artifacts, err := plugin.CallListArtifacts(t.Context(), map[string]any{
			"taskId": "task_aud_1", "status": "SUCCESS", "data": map[string]any{}, "state": map[string]any{"format": "mp3"},
		})
		require.NoError(t, err)
		require.Len(t, artifacts, 1)
		assert.Equal(t, "audio-0", artifacts[0].Key)

		contentDesc, err := plugin.CallRequestDescriptor(t.Context(), "buildContentRequest", map[string]any{
			"baseUrl":        "https://ai.tack2ai.cn",
			"apiKey":         "sk-test",
			"upstreamTaskId": "task_aud_1",
			"artifactKey":    "audio-0",
			"data":           map[string]any{},
			"clientRequest":  map[string]any{"method": "GET"},
		})
		require.NoError(t, err)
		assert.Equal(t, "https://ai.tack2ai.cn/v1/tasks/task_aud_1/artifacts/audio-0/content", contentDesc.URL)
		assert.Equal(t, "Bearer sk-test", contentDesc.Headers["Authorization"])

		// seed-audio-1.5 settles with Math.ceil(billed_seconds).
		settled, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete",
			map[string]any{"model": "seed-audio-1.5"},
			map[string]any{"status": "SUCCESS"},
			map[string]any{"billing": map[string]any{"billed_seconds": 3.2}},
		)
		require.NoError(t, err)
		assert.Equal(t, int64(4), settled["seconds"])
	})

	t.Run("all supplier plugins and built-in alibaba, doubao, kling coexist with zero routing or case conflicts", func(t *testing.T) {
		registry := jsplugin.NewRegistry()
		builtIns := []string{"alibaba", "doubao", "kling"}
		for _, key := range builtIns {
			raw, err := os.ReadFile(filepath.Join("tasks", key, "plugin.js"))
			require.NoError(t, err)
			_, err = registry.Register(string(raw), jsplugin.Options{Key: key})
			require.NoError(t, err, "failed registering built-in %s", key)
		}
		entries, err := os.ReadDir("suppliers")
		require.NoError(t, err)
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			key := entry.Name()
			raw, err := os.ReadFile(filepath.Join("suppliers", key, "plugin.js"))
			require.NoError(t, err)
			_, err = registry.Register(string(raw), jsplugin.Options{Key: key})
			require.NoError(t, err, "failed registering supplier %s", key)
		}
		assert.Empty(t, registry.RoutingErrors(), "expected zero routing errors in combined registry: %v", registry.RoutingErrors())
	})
}

func TestKeMeiSupplierPlugins(t *testing.T) {
	const startURL = "https://cdn.example/start.png"
	const endURL = "https://cdn.example/end.png"

	t.Run("kemei-video meters Seedance special offers by upstream model", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "kemei-video")
		for _, tc := range []struct {
			model, field, unit string
			reserve, settle    int64
		}{
			{"doubao-seedance-2-6-tj", "tokens", "token", 172800, 123456},
			{"doubao-seedance-2-6-flash-tj", "tokens", "token", 172800, 123456},
			{"doubao-seedance-2-6-stj", "seconds", "second", 5, 7},
			{"doubao-seedance-2-6-flash-stj", "seconds", "second", 5, 7},
		} {
			schema, _ := plugin.Meta.UsageForModel(tc.model)
			assert.Equal(t, tc.unit, schema[tc.field].Unit, tc.model)
			ctx := map[string]any{"model": "alias", "upstreamModel": tc.model, "requestBody": map[string]any{
				"prompt": "pan", "seconds": 5, "resolution": "720p",
				"videos": []any{map[string]any{"url": "https://cdn.example/in.mp4", "duration": 3}},
			}}
			usage, err := plugin.CallUsage(t.Context(), "extractUsage", ctx)
			require.NoError(t, err, tc.model)
			assert.Equal(t, map[string]any{tc.field: tc.reserve, "resolution": "720p", "video_input": "video"}, usage, tc.model)
			complete, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", ctx, map[string]any{"status": "SUCCESS"},
				map[string]any{"usage": map[string]any{"completion_tokens": 123456, "output_video_duration": 7}})
			require.NoError(t, err, tc.model)
			assert.Equal(t, map[string]any{tc.field: tc.settle}, complete, tc.model)
		}
	})

	t.Run("kemei-video accounts for reference media, output duration and HDR", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "kemei-video")
		ctx := map[string]any{"model": "kling-4.0", "requestBody": map[string]any{
			"prompt": "pan", "seconds": 5, "videos": []any{"https://cdn.example/in.mp4"}, "reference_seconds": 2,
		}}
		usage, err := plugin.CallUsage(t.Context(), "extractUsage", ctx)
		require.NoError(t, err)
		assert.Equal(t, int64(5), usage["reference_seconds"])
		submitted, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{"body": map[string]any{"id": "k4"}})
		require.NoError(t, err)
		query := map[string]any{"model": "kling-4.0", "state": submitted.(map[string]any)["state"]}
		for _, input := range []int64{3, 10} {
			complete, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", query, map[string]any{"status": "SUCCESS"},
				map[string]any{"usage": map[string]any{"input_video_duration": input, "output_video_duration": 7}})
			require.NoError(t, err)
			assert.Equal(t, max(input, 7), complete["reference_seconds"])
		}

		images := []any{"https://cdn.example/1", "https://cdn.example/2", "https://cdn.example/3", "https://cdn.example/4", "https://cdn.example/5", "https://cdn.example/6"}
		for _, count := range []int{5, 6} {
			usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
				"model": "MiniMax-H3", "requestBody": map[string]any{"images": images[:count]},
			})
			require.NoError(t, err)
			assert.Equal(t, int64(count-5), usage["extra_images"])
		}

		happy := map[string]any{"model": "happywan-prime-tj", "requestBody": map[string]any{
			"prompt": "sunset", "resolution": "4k", "dynamic_range": "hdr", "seconds": -1,
		}}
		usage, err = plugin.CallUsage(t.Context(), "extractUsage", happy)
		require.NoError(t, err)
		assert.Equal(t, int64(45), usage["seconds"])
		assert.Equal(t, "hdr", usage["dynamic_range"])
		submit, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", happy)
		require.NoError(t, err)
		assert.Equal(t, usage["dynamic_range"], submit.(map[string]any)["body"].(map[string]any)["dynamic_range"])
		for _, model := range []string{"happywan-prime-tj", "pixverse-v7", "muse-video-2-tj"} {
			usage, err = plugin.CallUsage(t.Context(), "extractUsageOnComplete", map[string]any{"model": model}, map[string]any{"status": "SUCCESS"},
				map[string]any{"usage": map[string]any{"input_video_duration": 6, "output_video_duration": 8, "duration": 14}})
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"seconds": int64(8), "reference_seconds": int64(6)}, usage, model)
		}
	})

	t.Run("kemei-video covers frames, draft, smart duration, settlement, and artifacts", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "kemei-video")
		assert.Equal(t, "1.0.5", plugin.Meta.Version)
		assert.Len(t, plugin.Meta.Models, 63)
		assert.Subset(t, plugin.Meta.Models, []string{"MiniMax-H3", "MiniMax-H3-Max"})

		for _, m := range plugin.Meta.Models {
			usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
				"model":         m,
				"upstreamModel": m,
				"requestBody":   map[string]any{"model": m, "prompt": "test shot"},
			})
			require.NoError(t, err, "model %s extractUsage failed", m)
			assert.NotEmpty(t, usage, "model %s returned empty usage", m)
		}

		// Forbids adaptive ratio on pixverse-v7, muse-video-2, magi-2 and normalizes MiniMax-H3 720p->768p.
		for _, m := range []string{"pixverse-v7", "muse-video-2", "magi-2"} {
			rRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
				"model": m, "upstreamModel": m, "baseUrl": "https://token.xinhankr.com", "apiKey": "sk-test",
				"requestBody": map[string]any{"model": m, "prompt": "clip", "ratio": "adaptive", "seconds": 5},
			})
			require.NoError(t, err)
			assert.NotContains(t, rRaw.(map[string]any)["body"].(map[string]any), "ratio", m)
		}
		h3Raw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "MiniMax-H3", "upstreamModel": "MiniMax-H3", "baseUrl": "https://token.xinhankr.com", "apiKey": "sk-test",
			"requestBody": map[string]any{"model": "MiniMax-H3", "prompt": "clip", "resolution": "720p"},
		})
		require.NoError(t, err)
		assert.Equal(t, "768p", h3Raw.(map[string]any)["body"].(map[string]any)["resolution"])

		// First/last frame and draft fields.
		decoded, err := decodeVideoRequest(t, plugin, "doubao-seedance-2-6-261215", map[string]any{
			"model":             "doubao-seedance-2-6-261215",
			"prompt":            "pan across coast",
			"first_frame":       startURL,
			"last_frame":        endURL,
			"return_last_frame": true,
			"draft":             true,
			"seconds":           5,
		})
		require.NoError(t, err)
		assert.Equal(t, "image_to_video", decoded["action"])
		submitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "doubao-seedance-2-6-261215", "upstreamModel": "doubao-seedance-2-6-261215",
			"baseUrl": "https://token.xinhankr.com", "apiKey": "sk-test", "requestBody": decoded["requestBody"],
		})
		require.NoError(t, err)
		body := submitRaw.(map[string]any)["body"].(map[string]any)
		assert.Equal(t, "adaptive", body["ratio"])
		assert.Equal(t, true, body["return_last_frame"])
		assert.Equal(t, true, body["draft"])
		assert.Equal(t, int64(5), body["duration"])
		images := body["images"].([]any)
		require.Len(t, images, 2)
		assert.Equal(t, "first_frame", images[0].(map[string]any)["role"])
		assert.Equal(t, "last_frame", images[1].(map[string]any)["role"])

		// draft_task_id pins originTaskIds and rewrites to upstream task ID.
		draftRes, err := decodeVideoRequest(t, plugin, "doubao-seedance-2-6-261215", map[string]any{
			"model": "doubao-seedance-2-6-261215", "draft_task_id": "task_pub_draft", "resolution": "1080p",
		})
		require.NoError(t, err)
		assert.Equal(t, []any{"task_pub_draft"}, draftRes["originTaskIds"])
		draftSubmitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "doubao-seedance-2-6-261215", "upstreamModel": "doubao-seedance-2-6-261215",
			"baseUrl": "https://token.xinhankr.com", "apiKey": "sk-test", "requestBody": draftRes["requestBody"],
			"originTasks": []any{map[string]any{"taskId": "task_pub_draft", "upstreamTaskId": "up_draft_42"}},
		})
		require.NoError(t, err)
		assert.Equal(t, "up_draft_42", draftSubmitRaw.(map[string]any)["body"].(map[string]any)["draft_task_id"])

		_, err = decodeVideoRequest(t, plugin, "doubao-seedance-2-6-261215", map[string]any{
			"model": "doubao-seedance-2-6-261215", "draft": true, "draft_task_id": "task_pub_draft",
		})
		require.Error(t, err)

		// Smart duration -1 reserves max duration (15s for 2-0, 30s for 2-5/2-6).
		usage20, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
			"model": "doubao-seedance-2-0-260128", "upstreamModel": "doubao-seedance-2-0-260128",
			"requestBody": map[string]any{"model": "doubao-seedance-2-0-260128", "prompt": "hi", "seconds": -1, "resolution": "720p"},
		})
		require.NoError(t, err)
		usage26, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
			"model": "doubao-seedance-2-6-261215", "upstreamModel": "doubao-seedance-2-6-261215",
			"requestBody": map[string]any{"model": "doubao-seedance-2-6-261215", "prompt": "hi", "seconds": -1, "resolution": "720p"},
		})
		require.NoError(t, err)
		assert.Equal(t, int64(usage20["tokens"].(int64)*2), usage26["tokens"].(int64))

		// Completion settlement for token-based and second-based models.
		tokSettled, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete",
			map[string]any{"model": "doubao-seedance-2-6-261215"},
			map[string]any{"status": "SUCCESS"},
			map[string]any{"usage": map[string]any{"completion_tokens": 123456}},
		)
		require.NoError(t, err)
		assert.Equal(t, int64(123456), tokSettled["tokens"])

		ioSettled, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete",
			map[string]any{"model": "wan3.0-video"},
			map[string]any{"status": "SUCCESS"},
			map[string]any{"usage": map[string]any{"output_duration": 8, "input_video_duration": 3}},
		)
		require.NoError(t, err)
		assert.Equal(t, int64(8), ioSettled["seconds"])
		assert.Equal(t, int64(3), ioSettled["reference_seconds"])

		// Render last_frame_url and list/fetch video artifact.
		completedData := map[string]any{
			"status": "completed",
			"data":   []any{map[string]any{"url": "https://cdn.example/out.mp4", "last_frame_url": endURL}},
		}
		parsedRaw, err := plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{}, completedData)
		require.NoError(t, err)
		assert.Equal(t, "SUCCESS", parsedRaw.(map[string]any)["status"])
		assert.Equal(t, "https://cdn.example/out.mp4", parsedRaw.(map[string]any)["url"])

		renderedRaw, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "render"}, map[string]any{}, map[string]any{
			"task_id": "t1", "status": "SUCCESS", "data": completedData,
		})
		require.NoError(t, err)
		assert.Equal(t, endURL, renderedRaw.(map[string]any)["last_frame_url"])

		// Non-string boolean last_frame_url from upstream must be omitted (not coerced to "false").
		boolLastFrameRaw, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "render"}, map[string]any{}, map[string]any{
			"task_id": "t2", "status": "SUCCESS", "data": map[string]any{"last_frame_url": false},
		})
		require.NoError(t, err)
		_, hasBoolLastFrame := boolLastFrameRaw.(map[string]any)["last_frame_url"]
		assert.False(t, hasBoolLastFrame)

		artifacts, err := plugin.CallListArtifacts(t.Context(), map[string]any{"taskId": "t1", "status": "SUCCESS", "data": completedData})
		require.NoError(t, err)
		require.Len(t, artifacts, 1)
		desc, err := plugin.CallRequestDescriptor(t.Context(), "buildContentRequest", map[string]any{
			"artifactKey": "video", "data": completedData, "clientRequest": map[string]any{"method": "GET"},
		})
		require.NoError(t, err)
		assert.Equal(t, "https://cdn.example/out.mp4", desc.URL)
		assert.True(t, desc.Credentialless)
	})

	t.Run("kemei-image covers 18 models, layer decomposition, payload counting, and MJ per-request billing", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "kemei-image")
		assert.Equal(t, "1.1.0", plugin.Meta.Version)
		assert.Len(t, plugin.Meta.Models, 18)

		for _, m := range plugin.Meta.Models {
			usage, err := plugin.CallUsage(t.Context(), "extractUsage", map[string]any{
				"model": m, "upstreamModel": m, "requestBody": map[string]any{"model": m, "prompt": "cat"},
			})
			require.NoError(t, err, "model %s extractUsage failed", m)
			assert.NotEmpty(t, usage)
		}

		// Seedream 5.5 maps (size:"16:9", resolution:"2k") to 2560x1440 without losing resolution;
		// Seedream 5.0 clamps 1k->2k; qwen-image-3.0-pro keeps resolution + aspect_ratio.
		sr55Raw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "doubao-seedream-5-5-261028", "upstreamModel": "doubao-seedream-5-5-261028",
			"baseUrl": "https://token.xinhankr.com", "apiKey": "sk-test",
			"requestBody": map[string]any{"prompt": "banner", "size": "16:9", "resolution": "2k"},
		})
		require.NoError(t, err)
		assert.Equal(t, "2560x1440", sr55Raw.(map[string]any)["body"].(map[string]any)["size"])

		sr50Raw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "doubao-seedream-5-0-260128", "upstreamModel": "doubao-seedream-5-0-260128",
			"baseUrl": "https://token.xinhankr.com", "apiKey": "sk-test",
			"requestBody": map[string]any{"prompt": "banner", "resolution": "1k"},
		})
		require.NoError(t, err)
		assert.Equal(t, "2K", sr50Raw.(map[string]any)["body"].(map[string]any)["size"])

		qwRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "qwen-image-3.0-pro", "upstreamModel": "qwen-image-3.0-pro",
			"baseUrl": "https://token.xinhankr.com", "apiKey": "sk-test",
			"requestBody": map[string]any{"prompt": "logo", "size": "16:9", "resolution": "2k"},
		})
		require.NoError(t, err)
		qwBody := qwRaw.(map[string]any)["body"].(map[string]any)
		assert.NotContains(t, qwBody, "size")
		assert.Equal(t, "2k", qwBody["resolution"])
		assert.Equal(t, "16:9", qwBody["aspect_ratio"])

		// Multipart edit with files fallback.
		kmMP, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{
				Path: "/v1/images/edits", Method: "POST",
				Body: map[string]any{
					"kind":   "multipart",
					"fields": map[string]any{"model": []any{"doubao-seedream-5-5-261028"}, "prompt": []any{"edit"}},
					"files":  []any{map[string]any{"ref": "request_file:image", "field": "image", "filename": "a.png", "mimeType": "image/png", "size": 100}},
				},
			},
			Protocol: "openai_image", Operation: "edit", Model: "doubao-seedream-5-5-261028",
		})
		require.NoError(t, err)
		assert.Equal(t, "request_file:image", kmMP.Result["requestBody"].(map[string]any)["images"].([]any)[0].(map[string]any)["__fileRef"])

		// Seedream 5.5 layer decomposition without prompt and size auto.
		layerDec, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{
				Path: "/v1/images/generations", Method: "POST",
				Body: map[string]any{"kind": "json", "value": map[string]any{
					"model": "doubao-seedream-5-5-261028", "image": startURL, "size": "auto",
					"layer_decomposition": true, "layer_decomposition_options": map[string]any{"max_images": 10, "text_recognition": true},
				}},
			},
			Protocol: "openai_image", Operation: "generate", Model: "doubao-seedream-5-5-261028",
		})
		require.NoError(t, err)
		submitRaw, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "doubao-seedream-5-5-261028", "upstreamModel": "doubao-seedream-5-5-261028",
			"baseUrl": "https://token.xinhankr.com", "apiKey": "sk-test", "requestBody": layerDec.Result["requestBody"],
		})
		require.NoError(t, err)
		assert.Equal(t, "https://token.xinhankr.com/api/v3/images/generations", submitRaw.(map[string]any)["url"])
		assert.Equal(t, "auto", submitRaw.(map[string]any)["body"].(map[string]any)["size"])
		assert.Equal(t, startURL, submitRaw.(map[string]any)["body"].(map[string]any)["image"])
		ctx := map[string]any{"model": "doubao-seedream-5-5-261028", "requestBody": layerDec.Result["requestBody"]}
		reserved, err := plugin.CallUsage(t.Context(), "extractUsage", ctx)
		require.NoError(t, err)
		assert.Equal(t, "layer", reserved["mode"])
		assert.Equal(t, int64(1), reserved["input_images"])
		assert.Equal(t, int64(10), reserved["image_count_830"])
		layers := map[string]any{"data": []any{
			map[string]any{"url": startURL, "size": "3840x2160"},
			map[string]any{"url": endURL, "size": "2048x2048"},
			map[string]any{"url": startURL, "size": "1024x1024"},
			map[string]any{"revised_prompt": "no payload", "size": "3840x2160"},
		}}
		settled, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", ctx, map[string]any{"status": "SUCCESS"}, layers)
		require.NoError(t, err)
		assert.Equal(t, map[string]any{
			"image_count": int64(3), "image_count_261": int64(1), "image_count_463": int64(1), "image_count_830": int64(1),
		}, settled)

		pro := map[string]any{"model": "doubao-seedream-5-0-pro-260628", "requestBody": map[string]any{
			"image": startURL, "images": []any{endURL}, "size": "2048x2048", "resolution": "1k",
		}}
		usage, err := plugin.CallUsage(t.Context(), "extractUsage", pro)
		require.NoError(t, err)
		assert.Equal(t, "generate", usage["mode"])
		assert.Equal(t, int64(1), usage["input_images"])
		assert.Equal(t, int64(1), usage["image_count_3600"])
		assert.Equal(t, int64(0), usage["image_count_261"])

		qwen := map[string]any{"model": "qwen-image-3.0-pro", "requestBody": map[string]any{
			"image": startURL, "size": "1600*1600", "resolution": "1k",
		}}
		usage, err = plugin.CallUsage(t.Context(), "extractUsage", qwen)
		require.NoError(t, err)
		assert.Equal(t, int64(1), usage["input_images"])
		assert.Equal(t, "2k", usage["resolution"])
		usage, err = plugin.CallUsage(t.Context(), "extractUsageOnComplete", qwen, map[string]any{"status": "SUCCESS"}, map[string]any{
			"data": map[string]any{"url": endURL}, "usage": map[string]any{"output_image_type": "qima_output_1k", "output_image_count": 1},
		})
		require.NoError(t, err)
		assert.Equal(t, "1k", usage["resolution"])

		// max_images bound enforced (17 for 5.0 pro, 100 for 5.5).
		_, err = plugin.CallProtocolDecode(t.Context(), 0, "openai_image", jsplugin.ProtocolRequestContext{
			RouteRequestContext: jsplugin.RouteRequestContext{
				Path: "/v1/images/generations", Method: "POST",
				Body: map[string]any{"kind": "json", "value": map[string]any{
					"model": "doubao-seedream-5-0-pro-260628", "image": startURL,
					"layer_decomposition": true, "layer_decomposition_options": map[string]any{"max_images": 18},
				}},
			},
			Protocol: "openai_image", Operation: "generate", Model: "doubao-seedream-5-0-pro-260628",
		})
		require.Error(t, err)

		// Payload counting handles split url+b64, payload-less entries, and object data.
		splitUsage, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete",
			map[string]any{"model": "hy-image-v3.5-preview"},
			map[string]any{"status": "SUCCESS"},
			map[string]any{"data": []any{
				map[string]any{"url": "https://cdn.example/a.png"},
				map[string]any{"b64_json": "QUJD"},
				map[string]any{"revised_prompt": "only prompt"},
			}},
		)
		require.NoError(t, err)
		assert.Equal(t, int64(1), splitUsage["image_count"])

		objUsage, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete",
			map[string]any{"model": "hy-image-v3.5-preview"},
			map[string]any{"status": "SUCCESS"},
			map[string]any{"data": map[string]any{"url": "https://cdn.example/obj.png"}},
		)
		require.NoError(t, err)
		assert.Equal(t, int64(1), objUsage["image_count"])

		// MJ-niji_8 bills per request regardless of 4 returned images.
		mjUsage, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete",
			map[string]any{"model": "MJ-niji_8"},
			map[string]any{"status": "SUCCESS"},
			map[string]any{"data": []any{
				map[string]any{"url": "https://cdn.example/1.png"},
				map[string]any{"url": "https://cdn.example/2.png"},
				map[string]any{"url": "https://cdn.example/3.png"},
				map[string]any{"url": "https://cdn.example/4.png"},
			}},
		)
		require.NoError(t, err)
		assert.Equal(t, int64(1), mjUsage["count"])

		// listArtifacts & buildContentRequest.
		imgData := map[string]any{"data": []any{map[string]any{"url": "https://cdn.example/i0.png"}}}
		artifacts, err := plugin.CallListArtifacts(t.Context(), map[string]any{"taskId": "ti1", "status": "SUCCESS", "data": imgData})
		require.NoError(t, err)
		require.Len(t, artifacts, 1)
		desc, err := plugin.CallRequestDescriptor(t.Context(), "buildContentRequest", map[string]any{
			"artifactKey": "image-0", "data": imgData, "clientRequest": map[string]any{"method": "GET"},
		})
		require.NoError(t, err)
		assert.Equal(t, "https://cdn.example/i0.png", desc.URL)
		assert.True(t, desc.Credentialless)
	})

	t.Run("kemei-audio covers 3 models, 4 modes, duration settlement, and artifacts", func(t *testing.T) {
		const model = "doubao-seed-audio-1-5-261128"
		const audio = "https://cdn.example/a.wav"
		const video = "https://cdn.example/v.mp4"
		plugin := loadSupplierPlugin(t, "kemei-audio")
		assert.Equal(t, "1.1.1", plugin.Meta.Version)
		assert.Len(t, plugin.Meta.Models, 3)

		decode := func(body map[string]any) (map[string]any, error) {
			decoded, err := plugin.CallProtocolDecode(t.Context(), 0, "openai_audio", jsplugin.ProtocolRequestContext{
				RouteRequestContext: jsplugin.RouteRequestContext{
					Method: "POST", Path: "/v1/audio/generations", Body: map[string]any{"kind": "json", "value": body},
				},
				Protocol: "openai_audio", Operation: "generate", Model: model,
			})
			return decoded.Result, err
		}
		dubbing := map[string]any{"target_language": "en", "dialogue_enhancement": "low",
			"glossaries": []any{map[string]any{"source": "毛利", "target": "Mouli"}}}
		custom := map[string]any{"target_language": "pt-BR", "custom_subtitle": map[string]any{"format": "srt", "url": "tos://bucket/sub.srt"}}
		speaker := map[string]any{"type": "audio_url", "role": "reference_audio", "audio_url": map[string]any{"url": "speaker://narrator"}}
		for _, tc := range []struct {
			name, mode string
			fields     map[string]any
			roles      []string
		}{
			{"text", "text", map[string]any{"mode": "generate", "prompt": "rain", "watermark": false, "format": "opus", "speed": 1.2, "sample_rate": 48000, "pitch_rate": 0}, []string{"text"}},
			{"voice and video", "video_ref", map[string]any{"mode": "reference", "prompt": "read", "voice": "narrator", "reference_video": video}, []string{"text", "reference_audio", "reference_video"}},
			{"separate", "separate", map[string]any{"mode": "separate_audio", "prompt": "split", "reference_audios": []any{audio}}, []string{"text", "separate_audio"}},
			{"dub", "dubbing", map[string]any{"mode": "dub_video", "reference_videos": []any{video}, "dubbing_config": dubbing, "include": []any{"video_url", "subtitles_source.srt"}}, []string{"dubbing_video"}},
			{"legacy separation", "separate", map[string]any{"prompt": "split", "separate_audio": audio}, []string{"text", "separate_audio"}},
			{"legacy dubbing", "dubbing", map[string]any{"dubbing_video": video, "dubbing_config": custom}, []string{"dubbing_video"}},
			{"legacy reference", "video_ref", map[string]any{"prompt": "foley", "videos": []any{video}}, []string{"text", "reference_video"}},
			{"structured", "text", map[string]any{"content": []any{map[string]any{"type": "text", "text": "read"}, speaker}}, []string{"text", "reference_audio"}},
			{"alloy ignored", "text", map[string]any{"mode": "audio_generation", "prompt": "hi", "voice": "alloy"}, []string{"text"}},
			{"video_dubbing alias", "dubbing", map[string]any{"mode": "video_dubbing", "videos": []any{video}, "dubbing_config": dubbing}, []string{"dubbing_video"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ctx, err := decode(tc.fields)
				require.NoError(t, err)
				ctx["baseUrl"] = plugin.Meta.BaseURL
				desc, err := plugin.CallRequestDescriptor(t.Context(), "buildSubmitRequest", ctx)
				require.NoError(t, err)
				body := desc.Body.(map[string]any)
				items := body["content"].([]any)
				require.Len(t, items, len(tc.roles))
				for i, role := range tc.roles {
					item := items[i].(map[string]any)
					if role == "text" {
						assert.Equal(t, "text", item["type"])
					} else {
						assert.Equal(t, role, item["role"])
					}
				}
				if tc.name == "text" {
					assert.Equal(t, false, body["watermark"])
					assert.Equal(t, "ogg_opus", body["output_format"])
					assert.Equal(t, map[string]any{"speech_rate": 20.0, "sample_rate": 48000.0, "pitch_rate": 0.0}, body["audio_config"])
				}
				if tc.name == "voice and video" {
					assert.Equal(t, speaker, items[1])
				}
				assert.Equal(t, tc.fields["include"], body["include"])
				assert.Equal(t, tc.fields["dubbing_config"], body["dubbing_config"])
				usage, err := plugin.CallUsage(t.Context(), "extractUsage", ctx)
				require.NoError(t, err)
				assert.Equal(t, map[string]any{"seconds": int64(10), "mode": tc.mode}, usage)
			})
		}
		for _, invalid := range []map[string]any{
			{"prompt": "foley", "mode": "separate", "videos": []any{video}},
			{"separate_audio": audio, "dubbing_video": video},
			{"prompt": "read", "mode": "reference"},
			{"prompt": "read", "input": "duplicate"},
			{"prompt": "split", "mode": "separate_audio", "reference_audios": []any{"speaker://narrator"}},
			{"prompt": "read", "reference_images": []any{startURL}, "voice": "narrator"},
			{"prompt": "read", "reference_video": map[string]any{}},
			{"prompt": "read", "reference_videos": []any{video, video}},
			{"prompt": "read", "reference_audios": []any{audio, audio, audio, audio, audio, audio}, "voice": "narrator"},
			{"prompt": "read", "include": []any{"video_url"}},
			{"prompt": "read", "format": "opus", "sample_rate": 44100},
			{"prompt": "read", "seconds": 361},
			{"prompt": "read", "audio_config": map[string]any{"pitch_rate": 13}},
			{"separate_audio": audio},
			{"separate_audio": audio, "prompt": "split", "speed": 1.1},
			{"dubbing_video": video},
			{"dubbing_video": video, "dubbing_config": dubbing, "prompt": "read"},
			{"dubbing_video": video, "dubbing_config": map[string]any{"target_language": "en", "custom_subtitle": custom["custom_subtitle"], "glossaries": dubbing["glossaries"]}},
			{"content": []any{map[string]any{"type": "video_url", "role": "separate_audio", "video_url": map[string]any{"url": video}}}},
		} {
			_, err := decode(invalid)
			require.Error(t, err, "%v", invalid)
		}

		for _, tc := range []struct {
			action string
			ms     int
			want   map[string]any
		}{
			{"generate_audio", 4200, map[string]any{"seconds": int64(5)}},
			{"dub_video", 360001, map[string]any{}},
			{"separate_audio", 2160000, map[string]any{"seconds": int64(2160)}},
			{"separate_audio", 2160001, map[string]any{}},
		} {
			settled, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete", map[string]any{"model": model, "action": tc.action}, map[string]any{"status": "SUCCESS"}, map[string]any{"usage": map[string]any{"duration_ms": tc.ms, "final_duration_ms": 1500}})
			require.NoError(t, err)
			assert.Equal(t, tc.want, settled)
		}

		a15Data := map[string]any{
			"_model":        "doubao-seed-audio-1-5-261128",
			"output_format": "wav",
			"content": map[string]any{"audios": []any{
				map[string]any{"url": "https://cdn.example/t0.wav"},
				map[string]any{"url": "https://cdn.example/t1.wav"},
			}},
		}
		artifacts, err := plugin.CallListArtifacts(t.Context(), map[string]any{"taskId": "ta1", "status": "SUCCESS", "data": a15Data})
		require.NoError(t, err)
		require.Len(t, artifacts, 2)
		assert.Equal(t, "audio-0", artifacts[0].Key)
		assert.Equal(t, "audio-1", artifacts[1].Key)

		content := map[string]any{
			"audios":           []any{map[string]any{"b64_json": "QUJD"}, map[string]any{"url": audio, "type": "composite", "description": "BGM and effects"}},
			"video_url":        video,
			"subtitles":        []any{map[string]any{"format": "srt", "url": "https://cdn.example/en.srt"}},
			"subtitles_source": []any{map[string]any{"format": "jsonl", "url": "https://cdn.example/zh.jsonl"}},
		}
		parsed, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", map[string]any{"model": model, "publicTaskId": "test"}, map[string]any{"body": map[string]any{"content": content}})
		require.NoError(t, err)
		task := map[string]any{"status": "SUCCESS", "data": parsed.(map[string]any)["taskData"]}
		raw, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_audio", "render"}, map[string]any{}, task)
		require.NoError(t, err)
		result := raw.(map[string]any)
		assert.Equal(t, video, result["video_url"])
		assert.Equal(t, content["subtitles_source"], result["subtitles_source"])
		assert.Equal(t, content["subtitles"], result["subtitles"])
		assert.Equal(t, map[string]any{"url": audio, "type": "composite", "description": "BGM and effects", "format": "wav"}, result["data"].([]any)[1])
		artifacts, err = plugin.CallListArtifacts(t.Context(), task)
		require.NoError(t, err)
		urls := map[string]string{"audio-1": audio, "video": video, "subtitles-0": "https://cdn.example/en.srt", "subtitles_source-0": "https://cdn.example/zh.jsonl"}
		require.Len(t, artifacts, len(urls))
		for _, artifact := range artifacts {
			desc, err := plugin.CallRequestDescriptor(t.Context(), "buildContentRequest", map[string]any{
				"data": task["data"], "artifactKey": artifact.Key, "clientRequest": map[string]any{"method": "HEAD"},
			})
			require.NoError(t, err)
			assert.Equal(t, urls[artifact.Key], desc.URL)
			assert.True(t, desc.Credentialless)
			assert.Equal(t, "HEAD", desc.Method)
		}

		// Audio 1.0 original_duration settlement and base64 fallback.
		s10, err := plugin.CallUsage(t.Context(), "extractUsageOnComplete",
			map[string]any{"model": "seed-audio-1.0"},
			map[string]any{"status": "SUCCESS"},
			map[string]any{"original_duration": 3.1},
		)
		require.NoError(t, err)
		assert.Equal(t, int64(4), s10["seconds"])

		emptyArtifacts, err := plugin.CallListArtifacts(t.Context(), map[string]any{
			"taskId": "ta2", "status": "SUCCESS", "data": map[string]any{"_model": "seed-audio-1.0", "audio": "QUJD", "_format": "mp3"},
		})
		require.NoError(t, err)
		assert.Empty(t, emptyArtifacts)
	})

	t.Run("all 3 kemei plugins expose tkeapi balance hooks", func(t *testing.T) {
		for _, key := range []string{"kemei-video", "kemei-image", "kemei-audio"} {
			t.Run(key, func(t *testing.T) {
				plugin := loadSupplierPlugin(t, key)
				assert.True(t, plugin.HasProviderHook("buildBalanceRequest"))
				assert.True(t, plugin.HasProviderHook("parseBalance"))

				reqRaw, err := plugin.Engine.Call(t.Context(), "buildBalanceRequest", map[string]any{"apiKey": "sk-km"})
				require.NoError(t, err)
				req := reqRaw.(map[string]any)
				assert.Equal(t, "GET", req["method"])
				assert.Equal(t, "/v1/balance", req["path"])
				assert.Equal(t, "Bearer sk-km", req["headers"].(map[string]any)["Authorization"])

				// Finite CNY balance with quota window.
				finiteRaw, err := plugin.Engine.Call(t.Context(), "parseBalance", map[string]any{}, map[string]any{
					"status": 200,
					"body":   `{"success":true,"is_active":1,"remain_balance":42.5,"unlimited_quota":false,"quota_limit":100,"used_balance":57.5}`,
				})
				require.NoError(t, err)
				finite := finiteRaw.(map[string]any)
				assert.Equal(t, float64(42.5), finite["amount"])
				assert.Equal(t, "CNY", finite["currency"])
				assert.Len(t, finite["windows"].([]any), 1)

				// Unlimited key.
				unlimRaw, err := plugin.Engine.Call(t.Context(), "parseBalance", map[string]any{}, map[string]any{
					"status": 200,
					"body":   `{"success":true,"is_active":1,"remain_balance":-1,"unlimited_quota":true}`,
				})
				require.NoError(t, err)
				assert.Equal(t, true, unlimRaw.(map[string]any)["unlimited"])

				// Disabled key.
				disRaw, err := plugin.Engine.Call(t.Context(), "parseBalance", map[string]any{}, map[string]any{
					"status": 200,
					"body":   `{"success":true,"is_active":0,"remain_balance":10}`,
				})
				require.NoError(t, err)
				assert.Contains(t, disRaw.(map[string]any)["error"], "disabled")

				// HTTP error.
				errRaw, err := plugin.Engine.Call(t.Context(), "parseBalance", map[string]any{}, map[string]any{
					"status": 401,
					"body":   "unauthorized",
				})
				require.NoError(t, err)
				assert.Equal(t, "HTTP 401", errRaw.(map[string]any)["error"])
			})
		}
	})
}
