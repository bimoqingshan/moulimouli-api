package plugins

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/pkg/jsplugin"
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
	})

	t.Run("yuxibox-video v2 usage profiles cover all 38 models", func(t *testing.T) {
		plugin := loadSupplierPlugin(t, "yuxibox-video")
		assert.Equal(t, "2.0.0", plugin.Meta.Version)
		assert.Len(t, plugin.Meta.Models, 38)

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
				wantKeys: []string{"seconds", "reference_seconds", "resolution"},
				check: func(t *testing.T, usage map[string]any) {
					assert.Equal(t, "1080p", usage["resolution"])
					assert.Equal(t, int64(5), usage["seconds"])
					assert.Equal(t, int64(4), usage["reference_seconds"])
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
		{key: "tack2ai-video", model: "wan3.0-video", baseURL: "https://ai.tack2ai.cn"},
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
				assert.Equal(t, startURL, body["first_frame"])
				assert.Equal(t, endURL, body["last_frame"])
				assert.Equal(t, true, body["return_last_frame"])
				assert.Equal(t, true, body["draft"])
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
