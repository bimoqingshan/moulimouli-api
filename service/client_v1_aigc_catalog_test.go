package service

import (
	"compress/gzip"
	"fmt"
	"os"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertPricingItemToAIGC(t *testing.T) {
	const rate = 7.0
	tests := []struct {
		name      string
		item      model.Pricing
		wantOK    bool
		wantCap   string
		wantProto string
		wantMode  string
		wantRef   bool
		check     func(t *testing.T, dto ClientV1AIGCModelDTO)
	}{
		{
			name: "text flat with max min-charge",
			item: model.Pricing{
				ModelName:              "minimax-m3.1-flash",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI},
				BillingExpr:            `tier("standard", max(114.285714285714, p * 0.018285714286 + c * 0.073142857142 + cr * 0.001828571429))`,
			},
			wantOK: true, wantCap: "text", wantProto: "newapi-chat", wantMode: "token",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 1)
				assert.Equal(t, int64(128000), dto.PriceTiers[0].InputTokenPriceMicrocredits)
				assert.Equal(t, int64(512000), dto.PriceTiers[0].OutputTokenPriceMicrocredits)
				assert.Equal(t, int64(12800), dto.PriceTiers[0].CachedTokenPriceMicrocredits)
			},
		},
		{
			name: "text context tier len <= 272000",
			item: model.Pricing{
				ModelName:              "gpt-6.3-astra",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI},
				BillingExpr:            `len <= 272000 ? tier("standard", p * 0.219428571429 + c * 1.097142857142 + cr * 0.010971428571 + cc * 0.274285714286) : tier("long_context", p * 0.438857142858 + c * 1.645714285714 + cr * 0.021942857142 + cc * 0.548571428571)`,
			},
			wantOK: true, wantCap: "text", wantProto: "newapi-chat", wantMode: "token",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 1)
				tier := dto.PriceTiers[0]
				assert.True(t, tier.TokenPriceRulesEnabled)
				require.Len(t, tier.TokenPriceRules, 2)
				assert.Equal(t, int64(272000), tier.TokenPriceRules[0].MaxInputTokens)
				assert.Equal(t, int64(272000), tier.TokenPriceRules[1].MinInputTokens)
				assert.Equal(t, int64(0), tier.TokenPriceRules[1].MaxInputTokens)
			},
		},
		{
			name: "image per-resolution plugin expr",
			item: model.Pricing{
				ModelName:              "banana2",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI, constant.EndpointTypeImageGeneration},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `u("resolution") == "1k" ? tier("1k", u("image_count") * 0.013714285714) : u("resolution") == "2k" ? tier("2k", u("image_count") * 0.016) : tier("4k", u("image_count") * 0.020571428571)`},
				},
				BillingUsageSchema: map[string]jsplugin.UsageFieldSchema{
					"resolution": {Enum: []string{"1k", "2k", "4k"}},
				},
			},
			wantOK: true, wantCap: "image", wantProto: "moulimouli-image", wantMode: "fixed_request",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 3)
				assert.Equal(t, "1k", dto.PriceTiers[0].Selector["imageResolution"])
				assert.Equal(t, int64(96000), dto.PriceTiers[0].UnitPriceMicrocredits)
				assert.Equal(t, "2k", dto.PriceTiers[1].Selector["imageResolution"])
				assert.Equal(t, int64(112000), dto.PriceTiers[1].UnitPriceMicrocredits)
				assert.Equal(t, "4k", dto.PriceTiers[2].Selector["imageResolution"])
				assert.Equal(t, int64(144000), dto.PriceTiers[2].UnitPriceMicrocredits)
			},
		},
		{
			name: "image seedream pixel bands with input_images uses image_usage",
			item: model.Pricing{
				ModelName:              "doubao-seedream-5-5-261028",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeImageGeneration},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `tier("base", u("image_count_261") * 0.016342857142 + u("image_count_463") * 0.028914285714 + u("image_count_830") * 0.065371428571 + u("input_images") * 0.006285714286)`},
				},
			},
			wantOK: true, wantCap: "image", wantProto: "moulimouli-image", wantMode: "image_usage",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 1)
				require.NotNil(t, dto.PriceTiers[0].ImagePricing)
				assert.Equal(t, int64(44000), dto.PriceTiers[0].ImagePricing.InputPriceMicrocredits)
				require.Len(t, dto.PriceTiers[0].ImagePricing.OutputTiers, 3)
				assert.Equal(t, int64(114400), dto.PriceTiers[0].ImagePricing.OutputTiers[0].UnitPriceMicrocredits)
				assert.Equal(t, int64(0), dto.PriceTiers[0].ImagePricing.OutputTiers[2].MaxPixels)
			},
		},
		{
			name: "video per-second with reference seconds",
			item: model.Pricing{
				ModelName:              "wan3.0-video",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI, constant.EndpointTypeOpenAIVideo},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `u("resolution") == "480p" ? tier("480p", u("seconds") * 0.029714285714 + u("reference_seconds") * 0.029714285714) : u("resolution") == "720p" ? tier("720p", u("seconds") * 0.059428571429 + u("reference_seconds") * 0.059428571429) : tier("1080p", u("seconds") * 0.125714285714 + u("reference_seconds") * 0.125714285714)`},
				},
				BillingUsageSchema: map[string]jsplugin.UsageFieldSchema{
					"resolution": {Enum: []string{"480p", "720p", "1080p"}},
				},
			},
			wantOK: true, wantCap: "video", wantProto: "moulimouli-video", wantMode: "per_second", wantRef: true,
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 3)
				assert.Equal(t, "480p", dto.PriceTiers[0].Resolution)
				assert.Equal(t, int64(208000), dto.PriceTiers[0].UnitPriceMicrocredits)
				assert.Equal(t, int64(208000), dto.PriceTiers[0].ReferenceVideoUnitPriceMicrocredits)
				assert.Equal(t, "1080p", dto.PriceTiers[2].Resolution)
				assert.Equal(t, int64(880000), dto.PriceTiers[2].UnitPriceMicrocredits)
			},
		},
		{
			name: "video token-based with ref video",
			item: model.Pricing{
				ModelName:              "doubao-seedance-2-6-flash-261215",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIVideo},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `u("resolution") == "1080p" && u("reference_video") == "yes" ? tier("1080p_ref", u("tokens") * 2.708571428571 / 1000000) : u("resolution") == "1080p" ? tier("1080p", u("tokens") * 4.514285714286 / 1000000) : u("reference_video") == "yes" ? tier("720p_ref", u("tokens") * 3.069714285714 / 1000000) : tier("720p", u("tokens") * 5.056 / 1000000)`},
				},
				BillingUsageSchema: map[string]jsplugin.UsageFieldSchema{
					"resolution": {Enum: []string{"720p", "1080p"}},
				},
			},
			wantOK: true, wantCap: "video", wantProto: "moulimouli-video", wantMode: "token", wantRef: true,
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 2)
				assert.Equal(t, "720p", dto.PriceTiers[0].Resolution)
				assert.Equal(t, int64(35392000), dto.PriceTiers[0].OutputTokenPriceMicrocredits)
				assert.Equal(t, int64(21488000), dto.PriceTiers[0].ReferenceVideoOutputTokenPriceMicrocredits)
				assert.Equal(t, "1080p", dto.PriceTiers[1].Resolution)
				assert.Equal(t, int64(31600000), dto.PriceTiers[1].OutputTokenPriceMicrocredits)
				assert.Equal(t, int64(18960000), dto.PriceTiers[1].ReferenceVideoOutputTokenPriceMicrocredits)
			},
		},
		{
			name: "audio TTS characters",
			item: model.Pricing{
				ModelName:              "doubao-seed-tts-3.0",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI},
				Tags:                   "audio",
				BillingExpr:            `tier("characters", p * 29.142857142858 + c * 0)`,
			},
			wantOK: true, wantCap: "audio", wantProto: "moulimouli-tts", wantMode: "token",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 1)
				assert.Equal(t, int64(204000000), dto.PriceTiers[0].InputTokenPriceMicrocredits)
			},
		},
		{
			name: "audio per-second multi-mode takes max",
			item: model.Pricing{
				ModelName:              "doubao-seed-audio-1-5-261128",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIAudio},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `u("mode") == "separate" ? tier("separate", u("seconds") * 0.001053333333) : u("mode") == "dubbing" ? tier("dubbing", u("seconds") * 0.012038095238) : u("mode") == "video_ref" ? tier("video_ref", u("seconds") * 0.018057142858) : tier("text", u("seconds") * 0.00300952381)`},
				},
			},
			wantOK: true, wantCap: "audio", wantProto: "moulimouli-audio", wantMode: "per_second",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 1)
				assert.Equal(t, int64(126400), dto.PriceTiers[0].UnitPriceMicrocredits)
			},
		},
		{
			name: "music plugin maps to moulimouli-music",
			item: model.Pricing{
				ModelName:              "suno-v6",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIMusic},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `tier("default", u("count") * 0.1)`},
				},
			},
			wantOK: true, wantCap: "audio", wantProto: "moulimouli-music", wantMode: "fixed_request",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 1)
				assert.Equal(t, int64(700000), dto.PriceTiers[0].UnitPriceMicrocredits)
			},
		},
		{
			name: "audio plugin character billing maps to moulimouli-tts token rate",
			item: model.Pricing{
				ModelName:              "minimax-speech-2.8-hd",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIAudio},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `tier("chars", u("characters") / 1000 * 0.115715)`},
				},
			},
			wantOK: true, wantCap: "audio", wantProto: "moulimouli-tts", wantMode: "token",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 1)
				assert.Equal(t, int64(810005000), dto.PriceTiers[0].InputTokenPriceMicrocredits)
			},
		},
		{
			name: "3d tripo3d-v3.1 exports with default 70 points price and capabilities",
			item: model.Pricing{
				ModelName:              "tripo3d-v3.1",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI3D},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `tier("default", u("points") * 0.005715)`},
				},
			},
			wantOK: true, wantCap: "3d", wantProto: "moulimouli-3d", wantMode: "fixed_request",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 1)
				assert.Equal(t, int64(2800350), dto.PriceTiers[0].UnitPriceMicrocredits)
				threeD := dto.CapabilityConfig["threeD"].(map[string]any)
				assert.True(t, threeD["supportsQuad"].(bool))
				assert.True(t, threeD["supportsGeometryQuality"].(bool))
			},
		},
		{
			name: "3d tripo3d-p2 exports with default 130 points price",
			item: model.Pricing{
				ModelName:              "tripo3d-p2",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI3D},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `tier("default", u("points") * 0.005715)`},
				},
			},
			wantOK: true, wantCap: "3d", wantProto: "moulimouli-3d", wantMode: "fixed_request",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 1)
				assert.Equal(t, int64(5200650), dto.PriceTiers[0].UnitPriceMicrocredits)
				threeD := dto.CapabilityConfig["threeD"].(map[string]any)
				assert.True(t, threeD["supportsQuad"].(bool))
				assert.False(t, threeD["supportsGeometryQuality"].(bool))
			},
		},
		{
			name: "3d trellis exports as image-only count price",
			item: model.Pricing{
				ModelName:              "trellis",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI3D},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `tier("base", u("count") * 0.05)`},
				},
			},
			wantOK: true, wantCap: "3d", wantProto: "moulimouli-3d", wantMode: "fixed_request",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 1)
				assert.Equal(t, int64(350000), dto.PriceTiers[0].UnitPriceMicrocredits)
				threeD := dto.CapabilityConfig["threeD"].(map[string]any)
				assert.True(t, threeD["imageOnly"].(bool))
				assert.False(t, threeD["promptSupported"].(bool))
			},
		},
		{
			name: "image 2D resolution x quality pricing",
			item: model.Pricing{
				ModelName:              "gpt-image-2.6-flare-official",
				Description:            "官转 | 1K/2K/4K | 质量 low/medium/high/xhigh/max | 16种画幅 | 参考图≤14 | 输出 PNG/WebP/JPEG/GIF",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeImageGeneration},
				BillingExpr: `((param("resolution") in ["2k","2K"] && param("quality") == "high" ? tier("2k-high", fixed(0.10)) : ` +
					`param("resolution") in ["2k","2K"] && param("quality") == "max" ? tier("2k-max", fixed(0.35)) : ` +
					`param("resolution") in ["2k","2K"] && param("quality") == "medium" ? tier("2k-medium", fixed(0.08)) : ` +
					`param("resolution") in ["2k","2K"] && param("quality") == "xhigh" ? tier("2k-xhigh", fixed(0.16)) : ` +
					`param("resolution") in ["4k","4K"] && param("quality") == "high" ? tier("4k-high", fixed(0.12)) : ` +
					`param("resolution") in ["4k","4K"] && param("quality") == "max" ? tier("4k-max", fixed(0.46)) : ` +
					`param("resolution") in ["4k","4K"] && param("quality") == "medium" ? tier("4k-medium", fixed(0.10)) : ` +
					`param("resolution") in ["4k","4K"] && param("quality") == "xhigh" ? tier("4k-xhigh", fixed(0.21)) : ` +
					`param("resolution") in ["2k","2K"] ? tier("2k-low", fixed(0.05)) : ` +
					`param("resolution") in ["4k","4K"] ? tier("4k-low", fixed(0.06)) : ` +
					`param("quality") == "high" ? tier("1k-high", fixed(0.058)) : ` +
					`param("quality") == "max" ? tier("1k-max", fixed(0.18)) : ` +
					`param("quality") == "medium" ? tier("1k-medium", fixed(0.048)) : ` +
					`param("quality") == "xhigh" ? tier("1k-xhigh", fixed(0.09)) : ` +
					`tier("image", fixed(0.034))) * image_count)`,
			},
			wantOK: true, wantCap: "image", wantProto: "moulimouli-image", wantMode: "fixed_request",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 15)
				seen := map[string]int64{}
				for _, tier := range dto.PriceTiers {
					seen[tier.Selector["imageResolution"]+":"+tier.Selector["quality"]] = tier.UnitPriceMicrocredits
				}
				assert.Equal(t, int64(238000), seen["1k:low"])
				assert.Equal(t, int64(3220000), seen["4k:max"])
				img := dto.CapabilityConfig["image"].(map[string]any)
				assert.True(t, img["quality"].(map[string]any)["supported"].(bool))
				assert.Len(t, img["quality"].(map[string]any)["values"].([]string), 5)
				assert.Len(t, img["size"].(map[string]any)["values"].([]string), 16)
			},
		},
		{
			name: "video text_video keeps images and audios",
			item: model.Pricing{
				ModelName:              "seedance2.5-ss",
				Description:            "480p/720p · 4–30秒 · 支持首尾帧 · 最多30图、10音（不支持参考视频）· 按条计费",
				RouteConstraint:        "text_video",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIVideo},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `u("resolution") == "480p" ? tier("480p", u("count") * 0.9) : tier("720p", u("count") * 1.4)`},
				},
			},
			wantOK: true, wantCap: "video", wantProto: "moulimouli-video", wantMode: "fixed_request",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				v := dto.CapabilityConfig["video"].(map[string]any)
				refs := v["references"].(map[string]any)
				assert.Equal(t, 30, refs["maxImages"])
				assert.Equal(t, 10, refs["maxAudios"])
				assert.Equal(t, 0, refs["maxVideos"])
				assert.NotContains(t, v["operations"], "first_last_frame")
			},
		},
		{
			name: "embedding model skipped",
			item: model.Pricing{
				ModelName:              "doubao-embedding-vision-251215",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeEmbeddings, constant.EndpointTypeOpenAI},
				BillingExpr:            `tier("standard", p * 0.16 + c * 0)`,
			},
			wantOK: false,
		},
		{
			name: "tack2ai video capabilities aligned for seedance-2.6-flash jm, muse-video, muse-2.0, minimax h3",
			item: model.Pricing{
				ModelName:              "muse-video",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIVideo},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `tier("720p", u("seconds") * 0.1)`},
				},
			},
			wantOK: true, wantCap: "video", wantProto: "moulimouli-video", wantMode: "per_second",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				v := dto.CapabilityConfig["video"].(map[string]any)
				dur := v["duration"].(map[string]any)
				assert.Equal(t, "enum", dur["selection"])
				assert.Equal(t, []int{10, 20, 30, 40, 50, 60}, dur["values"])
				assert.Equal(t, 10, dur["default"])
				assert.NotContains(t, v["ratios"], "adaptive")
				assert.Equal(t, false, v["generateAudio"].(map[string]any)["supported"])
			},
		},
		{
			name: "yuxibox minimax-h3-fast enforces minImages=1 and reference_to_video",
			item: model.Pricing{
				ModelName:              "minimax-h3-fast",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIVideo},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `tier("768p", u("seconds") * 0.1)`},
				},
			},
			wantOK: true, wantCap: "video", wantProto: "moulimouli-video", wantMode: "per_second",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				v := dto.CapabilityConfig["video"].(map[string]any)
				assert.Equal(t, 1, v["references"].(map[string]any)["minImages"])
				assert.Equal(t, []string{"reference_to_video"}, v["operations"])
			},
		},
		{
			name: "tack2ai midjourney-niji-8 restricts ratios and sets maxImages=14",
			item: model.Pricing{
				ModelName:              "midjourney-niji-8",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeImageGeneration},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `tier("base", u("image_count") * 0.1)`},
				},
			},
			wantOK: true, wantCap: "image", wantProto: "moulimouli-image", wantMode: "fixed_request",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				img := dto.CapabilityConfig["image"].(map[string]any)
				assert.Equal(t, []string{"1:1", "16:9", "9:16", "4:3", "3:4"}, img["size"].(map[string]any)["values"])
				assert.Equal(t, 14, img["references"].(map[string]any)["maxImages"])
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dto, ok := convertPricingItemToAIGC(tc.item, "", rate)
			require.Equal(t, tc.wantOK, ok)
			if !ok {
				return
			}
			assert.Equal(t, tc.wantCap, dto.Capability)
			assert.Equal(t, tc.wantProto, dto.Protocol)
			assert.Equal(t, tc.wantMode, dto.BillingMode)
			assert.Equal(t, tc.wantRef, dto.ReferenceVideoBilling)
			if tc.check != nil {
				tc.check(t, dto)
			}
		})
	}
}

func TestVerifyClientV1BridgeRequestSignature(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef"
	now := time.Unix(1700000000, 0)
	payload := []byte("/api/v1/internal/aigc/catalog")
	sig := ComputeClientV1TransferSignature(secret, "1700000000", payload)

	assert.True(t, VerifyClientV1BridgeRequestSignature(secret, "1700000000", sig, payload, now))
	assert.False(t, VerifyClientV1BridgeRequestSignature(secret, "1699999000", sig, payload, now))
	assert.False(t, VerifyClientV1BridgeRequestSignature(secret, "1700000000", "bad", payload, now))
	assert.False(t, VerifyClientV1BridgeRequestSignature("short", "1700000000", sig, payload, now))
}

func TestConvertLiveSnapshotIfPresent(t *testing.T) {
	path := os.Getenv("AIGC_PRICING_SNAPSHOT")
	if path == "" {
		t.Skip("AIGC_PRICING_SNAPSHOT not set")
	}
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()
	gz, err := gzip.NewReader(f)
	require.NoError(t, err)
	defer gz.Close()
	var resp struct {
		Data []model.Pricing `json:"data"`
	}
	require.NoError(t, common.DecodeJson(gz, &resp))
	counts := map[string]int{}
	var zeroPriced []string
	var skipped []string
	var exported []ClientV1AIGCModelDTO
	for _, item := range resp.Data {
		dto, ok := convertPricingItemToAIGC(item, "", 7.0)
		if !ok {
			skipped = append(skipped, item.ModelName)
			continue
		}
		exported = append(exported, dto)
		counts[dto.Capability]++
		for _, tier := range dto.PriceTiers {
			if tier.UnitPriceMicrocredits == 0 && tier.InputTokenPriceMicrocredits == 0 && tier.OutputTokenPriceMicrocredits == 0 {
				zeroPriced = append(zeroPriced, dto.ModelKey+"("+dto.Capability+"/"+dto.BillingMode+") expr="+dto.SourceExpr)
			}
			if dto.ReferenceVideoBilling && tier.BillingMode == "per_second" && tier.ReferenceVideoUnitPriceMicrocredits == 0 {
				zeroPriced = append(zeroPriced, dto.ModelKey+"(missing ref sec)")
			}
			if dto.ReferenceVideoBilling && tier.BillingMode == "token" && tier.ReferenceVideoOutputTokenPriceMicrocredits == 0 {
				zeroPriced = append(zeroPriced, dto.ModelKey+"(missing ref tok)")
			}
		}
		// Never emit invalid video operation name.
		if dto.Capability == "video" {
			v := dto.CapabilityConfig["video"].(map[string]any)
			for _, op := range v["operations"].([]string) {
				assert.NotEqual(t, "first_last_frame", op, "model=%s", dto.ModelKey)
			}
		}
	}
	if outPath := os.Getenv("AIGC_CATALOG_EXPORT"); outPath != "" {
		raw, err := common.Marshal(ClientV1AIGCCatalog{
			CatalogVersion:  "v2-local-test",
			USDExchangeRate: 7.0,
			Models:          exported,
		})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(outPath, raw, 0644))
		t.Logf("exported %d models to %s", len(exported), outPath)
	}
	t.Logf("counts=%v skipped=%v zeroPricedCount=%d", counts, skipped, len(zeroPriced))
	for _, z := range zeroPriced {
		t.Logf("  ZERO/ISSUE: %s", z)
	}
	assert.Empty(t, zeroPriced)
}

func TestAuditAllLiveModelsNoUndercharge(t *testing.T) {
	path := os.Getenv("AIGC_PRICING_SNAPSHOT")
	if path == "" {
		const defaultSnapshot = "/Users/apple/.gemini/antigravity/brain/72e21852-c58e-41d1-ab50-1ff840dffe72/scratch/live_api_pricing_now.json.gz"
		if _, err := os.Stat(defaultSnapshot); err == nil {
			path = defaultSnapshot
		} else {
			t.Skip("AIGC_PRICING_SNAPSHOT not set")
		}
	}
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()
	gz, err := gzip.NewReader(f)
	require.NoError(t, err)
	defer gz.Close()
	var resp struct {
		Data []model.Pricing `json:"data"`
	}
	require.NoError(t, common.DecodeJson(gz, &resp))

	const rate = 7.0
	// Live default-group priorities on api.moulimouli.com after Step 4: CH#21 and CH#31 are backup-only (-1), all others are 0.
	buildPrios := func(item model.Pricing) map[int]int64 {
		p := map[int]int64{}
		for _, r := range item.ChannelRoutes {
			if r.Group != "default" {
				continue
			}
			if r.ChannelID == 21 || r.ChannelID == 31 {
				p[r.ChannelID] = -1
			} else {
				p[r.ChannelID] = 0
			}
		}
		return p
	}

	byKey := map[string]ClientV1AIGCModelDTO{}
	var exported []ClientV1AIGCModelDTO
	var undercharges []string

	imagePrice := func(dto ClientV1AIGCModelDTO, res, qual string) int64 {
		var best int64
		for _, tier := range dto.PriceTiers {
			tr := tier.Selector["imageResolution"]
			tq := tier.Selector["quality"]
			if (tr == "" || tr == res || res == "") && (tq == "" || tq == qual || qual == "") {
				best = max(best, tier.UnitPriceMicrocredits)
			}
		}
		return best
	}
	videoPrice := func(dto ClientV1AIGCModelDTO, res string, ref bool) int64 {
		for _, tier := range dto.PriceTiers {
			if tier.Resolution == "*" || tier.Resolution == res {
				if dto.BillingMode == "token" {
					if ref && dto.ReferenceVideoBilling {
						return tier.ReferenceVideoOutputTokenPriceMicrocredits
					}
					return tier.OutputTokenPriceMicrocredits
				}
				if ref && dto.ReferenceVideoBilling && dto.BillingMode == "per_second" {
					return tier.ReferenceVideoUnitPriceMicrocredits
				}
				return tier.UnitPriceMicrocredits
			}
		}
		return 0
	}

	for _, item := range resp.Data {
		prios := buildPrios(item)
		dto, ok := convertPricingItemToAIGC(item, "", rate, prios)
		if !ok {
			continue
		}
		byKey[dto.ModelKey] = dto
		exported = append(exported, dto)

		// Exhaustive branch-level invariant check against every highest-priority default route.
		exprs := resolveEffectiveAIGCExprs(item, prios)
		for _, raw := range exprs {
			main := stripAIGCExprMain(raw)
			branches := parseAIGCExprBranches(main)
			hasPeakOrSDR := false
			for _, b := range branches {
				_, _, _, _, _, bp, dr, _, _, _, _, _, _ := parseCondInfo(b.conds)
				_, _, _, _, lblOffPeak, lblHDR := parseTierLabelInfo(extractTierLabel(b.value))
				if bp == "" && lblOffPeak {
					bp = "off_peak"
				}
				if dr == "" && lblHDR {
					dr = "hdr"
				}
				if bp != "off_peak" && dr != "hdr" {
					hasPeakOrSDR = true
					break
				}
			}

			for _, b := range branches {
				coeffs := map[string]float64{}
				extractLinearCoeffs(b.value, coeffs)
				resList, qualList, hasRef, refNo, mode, bp, dr, _, _, _, _, _, _ := parseCondInfo(b.conds)
				labelRes, labelQual, lblRef, _, lblOffPeak, lblHDR := parseTierLabelInfo(extractTierLabel(b.value))
				if bp == "" && lblOffPeak {
					bp = "off_peak"
				}
				if dr == "" && lblHDR {
					dr = "hdr"
				}
				if !hasRef && !refNo && lblRef {
					hasRef = true
				}
				if len(resList) == 0 && labelRes != "" {
					resList = []string{labelRes}
				}
				if len(qualList) == 0 && labelQual != "" {
					qualList = []string{labelQual}
				}

				switch dto.Capability {
				case "text":
					t := dto.PriceTiers[0]
					maxIn, maxOut := t.InputTokenPriceMicrocredits, t.OutputTokenPriceMicrocredits
					for _, r := range t.TokenPriceRules {
						maxIn = max(maxIn, r.InputTokenPriceMicrocredits)
						maxOut = max(maxOut, r.OutputTokenPriceMicrocredits)
					}
					apiIn := aigcUSDToMicrocredits(coeffs["p"], rate)
					apiOut := aigcUSDToMicrocredits(coeffs["c"], rate)
					if maxIn+1 < apiIn || maxOut+1 < apiOut {
						undercharges = append(undercharges, dto.ModelKey+" text: got in/out "+string(rune(0))+assertFmt(maxIn, apiIn, maxOut, apiOut))
					}
				case "image":
					if mode == "layer" {
						continue
					}
					if p261, ok := coeffs["u:image_count_261"]; ok {
						if dto.BillingMode == "image_usage" {
							require.NotNil(t, dto.PriceTiers[0].ImagePricing)
							ip := dto.PriceTiers[0].ImagePricing
							if got, want := ip.OutputTiers[0].UnitPriceMicrocredits, aigcUSDToMicrocredits(p261, rate); got+1 < want {
								undercharges = append(undercharges, dto.ModelKey+" image_usage 261")
							}
							if inp, ok := coeffs["u:input_images"]; ok {
								if got, want := ip.InputPriceMicrocredits, aigcUSDToMicrocredits(inp, rate); got+1 < want {
									undercharges = append(undercharges, dto.ModelKey+" image_usage input_images")
								}
							}
							continue
						}
						if got, want := imagePrice(dto, "1k", ""), aigcUSDToMicrocredits(p261, rate); got+1 < want {
							undercharges = append(undercharges, dto.ModelKey+" image 1k(261)")
						}
						if p463, ok := coeffs["u:image_count_463"]; ok {
							if got, want := imagePrice(dto, "2k", ""), aigcUSDToMicrocredits(p463, rate); got+1 < want {
								undercharges = append(undercharges, dto.ModelKey+" image 2k(463)")
							}
						}
						if p830, ok := coeffs["u:image_count_830"]; ok {
							if got, want := imagePrice(dto, "4k", ""), aigcUSDToMicrocredits(p830, rate); got+1 < want {
								undercharges = append(undercharges, dto.ModelKey+" image 4k(830)")
							}
						}
						continue
					}
					if dto.BillingMode == "image_usage" {
						var wantIn int64
						if inp, ok := coeffs["u:input_images"]; ok {
							wantIn = aigcUSDToMicrocredits(inp, rate)
						}
						var wantOut int64
						if coeffs["u:image_count"] > 0 {
							wantOut = aigcUSDToMicrocredits(coeffs["u:image_count"], rate)
						}
						if len(resList) == 0 {
							resList = []string{""}
						}
						for _, r := range resList {
							for _, tier := range dto.PriceTiers {
								if tier.Selector["imageResolution"] == r || r == "" {
									require.NotNil(t, tier.ImagePricing)
									if tier.ImagePricing.InputPriceMicrocredits+1 < wantIn {
										undercharges = append(undercharges, dto.ModelKey+" image_usage in "+r)
									}
									if wantOut > 0 && tier.ImagePricing.OutputTiers[0].UnitPriceMicrocredits+1 < wantOut {
										undercharges = append(undercharges, dto.ModelKey+" image_usage out "+r)
									}
								}
							}
						}
						continue
					}
					var usd float64
					switch {
					case coeffs["u:image_count"] > 0:
						usd = coeffs["u:image_count"]
					case coeffs["image_count"] > 0:
						usd = coeffs["image_count"]
					case coeffs["u:count"] > 0:
						usd = coeffs["u:count"]
					case coeffs["fixed"] > 0:
						usd = coeffs["fixed"]
					}
					want := aigcUSDToMicrocredits(usd, rate)
					if want <= 0 {
						continue
					}
					if len(resList) == 0 {
						resList = []string{""}
					}
					if len(qualList) == 0 {
						qualList = []string{""}
					}
					for _, r := range resList {
						for _, q := range qualList {
							got := imagePrice(dto, r, q)
							if got+1 < want {
								undercharges = append(undercharges, dto.ModelKey+" image "+r+":"+q+" got<want "+assertFmt(got, want, 0, 0))
							}
						}
					}
				case "video":
					if (bp == "off_peak" || dr == "hdr") && hasPeakOrSDR {
						continue
					}
					var want int64
					switch {
					case dto.BillingMode == "token" && coeffs["u:tokens"] > 0:
						rawTok := coeffs["u:tokens"]
						usdPerM := rawTok * 1_000_000
						if usdPerM < 0.001 {
							usdPerM = rawTok
						}
						want = aigcUSDToMicrocredits(usdPerM, rate)
					case dto.BillingMode == "per_second" && coeffs["u:seconds"] > 0:
						want = aigcUSDToMicrocredits(coeffs["u:seconds"], rate)
					case dto.BillingMode == "per_second" && coeffs["u:count"] > 0:
						// At min duration 4s, per-second rate * 4 must cover fixed per-count route.
						want = (aigcUSDToMicrocredits(coeffs["u:count"], rate) + 3) / 4
					case dto.BillingMode == "fixed_request":
						cnt := coeffs["u:count"]
						if cnt <= 0 {
							cnt = coeffs["fixed"]
						}
						want = aigcUSDToMicrocredits(cnt, rate)
					}
					if want <= 0 {
						continue
					}
					if len(resList) == 0 {
						fb := pickFallbackVideoRes(dto.ModelKey, map[string]*aigcVideoResSlot{}, aigcSchemaResolutions(item))
						if fb == "" {
							for _, tier := range dto.PriceTiers {
								got := videoPrice(dto, tier.Resolution, hasRef)
								if got+1 < want {
									undercharges = append(undercharges, dto.ModelKey+" video "+tier.Resolution+" ref="+boolStr(hasRef)+" "+assertFmt(got, want, 0, 0))
								}
							}
						} else {
							got := videoPrice(dto, fb, hasRef)
							if got+1 < want {
								undercharges = append(undercharges, dto.ModelKey+" video "+fb+"(base) ref="+boolStr(hasRef)+" "+assertFmt(got, want, 0, 0))
							}
						}
					} else {
						for _, r := range resList {
							got := videoPrice(dto, r, hasRef)
							if got+1 < want {
								undercharges = append(undercharges, dto.ModelKey+" video "+r+" ref="+boolStr(hasRef)+" "+assertFmt(got, want, 0, 0))
							}
						}
					}
				case "audio":
					if dto.Protocol == "moulimouli-tts" {
						want := aigcUSDToMicrocredits(coeffs["p"], rate)
						got := dto.PriceTiers[0].InputTokenPriceMicrocredits
						if got+1 < want {
							undercharges = append(undercharges, dto.ModelKey+" tts "+assertFmt(got, want, 0, 0))
						}
					} else {
						var usd float64
						if dto.BillingMode == "per_second" {
							usd = coeffs["u:seconds"]
						} else {
							usd = coeffs["u:count"]
							if usd <= 0 {
								usd = coeffs["fixed"]
							}
						}
						want := aigcUSDToMicrocredits(usd, rate)
						got := dto.PriceTiers[0].UnitPriceMicrocredits
						if got+1 < want {
							undercharges = append(undercharges, dto.ModelKey+" audio "+assertFmt(got, want, 0, 0))
						}
					}
				}
			}
		}
	}

	// Exact assertions for every known incident model.
	nb3 := byKey["nano-banana-3"]
	require.NotEmpty(t, nb3.ModelKey)
	assert.Equal(t, int64(208000), imagePrice(nb3, "1k", ""))
	assert.Equal(t, int64(240000), imagePrice(nb3, "2k", ""))
	assert.Equal(t, int64(288000), imagePrice(nb3, "4k", ""))
	assert.Equal(t, int64(560000), imagePrice(nb3, "8k", ""))

	assert.Equal(t, int64(192000), imagePrice(byKey["gpt-image-2.6-flare"], "1k", ""))
	assert.Equal(t, int64(192000), imagePrice(byKey["gpt-image-2.6-sunburst"], "4k", ""))
	assert.Equal(t, int64(192000), imagePrice(byKey["gpt-image-2.5"], "1k", ""))

	assert.Equal(t, int64(112000), imagePrice(byKey["banana-pro"], "1k", ""))
	assert.Equal(t, int64(128000), imagePrice(byKey["banana-pro"], "2k", ""))
	assert.Equal(t, int64(160000), imagePrice(byKey["banana-pro"], "4k", ""))
	assert.Equal(t, int64(176000), imagePrice(byKey["banana-3"], "1k", ""))
	assert.Equal(t, int64(320000), imagePrice(byKey["banana-3"], "8k", ""))
	assert.Equal(t, int64(96000), imagePrice(byKey["banana2"], "1k", ""))
	assert.Equal(t, int64(144000), imagePrice(byKey["banana2"], "4k", ""))

	assert.Equal(t, int64(7040000), videoPrice(byKey["seedance2.0-Y"], "4k", true))
	assert.Equal(t, int64(4000000), videoPrice(byKey["seedance2.0-Y"], "4k", false))
	assert.Equal(t, int64(8800000), videoPrice(byKey["seedance2.5-Y"], "4k", true))
	assert.Equal(t, int64(4240000), videoPrice(byKey["seedance2.5-Y"], "4k", false))
	assert.Equal(t, int64(5920000), videoPrice(byKey["seedance2.6-Y"], "4k", true))
	assert.Equal(t, int64(4736000), videoPrice(byKey["seedance2.6-Y"], "4k", false))
	assert.Equal(t, int64(1088000), videoPrice(byKey["seedance2.6-flash-Y"], "1080p", true))
	assert.Equal(t, int64(864000), videoPrice(byKey["seedance2.6-flash-Y"], "1080p", false))

	assert.Equal(t, int64(336000), videoPrice(byKey["happywan"], "480p", false))
	assert.Equal(t, int64(672000), videoPrice(byKey["happywan"], "720p", false))
	assert.Equal(t, int64(1344000), videoPrice(byKey["happywan"], "1080p", false))

	assert.Equal(t, int64(496800), videoPrice(byKey["happywan-prime"], "480p", false))
	assert.Equal(t, int64(993600), videoPrice(byKey["happywan-prime"], "720p", false))
	assert.Equal(t, int64(1987200), videoPrice(byKey["happywan-prime"], "1080p", false))
	assert.Equal(t, int64(3643200), videoPrice(byKey["happywan-prime"], "4k", false))
	assert.Equal(t, int64(3643200), videoPrice(byKey["happywan-prime"], "4k", true))

	assert.Equal(t, int64(320000), videoPrice(byKey["pixverse-v7"], "480p", false))
	assert.Equal(t, int64(544000), videoPrice(byKey["pixverse-v7"], "720p", false))
	assert.Equal(t, int64(960000), videoPrice(byKey["pixverse-v7"], "1080p", false))
	assert.Equal(t, int64(1718880), videoPrice(byKey["pixverse-v7"], "2k", false))

	assert.Equal(t, "per_second", byKey["magi-2"].BillingMode)
	assert.Equal(t, int64(1000000), videoPrice(byKey["magi-2"], "1080p", false))

	assert.Equal(t, int64(126400), byKey["doubao-seed-audio-1-5-261128"].PriceTiers[0].UnitPriceMicrocredits)
	assert.Equal(t, int64(112000), byKey["seed-audio-1.5"].PriceTiers[0].UnitPriceMicrocredits)

	// CH#21 backup-only (-1) must NOT overwrite primary CH#19/CH#20 prices.
	assert.Equal(t, "token", byKey["gemini-4-neon"].BillingMode)
	assert.Equal(t, int64(1824000), byKey["gemini-4-neon"].PriceTiers[0].InputTokenPriceMicrocredits)
	assert.Equal(t, int64(1120000), byKey["claude-sonnet-5-5"].PriceTiers[0].InputTokenPriceMicrocredits)

	// CH#31 lowered to backup priority (-1): shared text models use CH#17/CH#18 normal prices,
	// while CH#31-exclusive models still use CH#31.
	assert.Less(t, byKey["gpt-6.3-astra"].PriceTiers[0].InputTokenPriceMicrocredits, int64(5_000_000))
	assert.Less(t, byKey["qwen4-max"].PriceTiers[0].InputTokenPriceMicrocredits, int64(5_000_000))
	assert.Less(t, byKey["deepseek-v4-pro"].PriceTiers[0].InputTokenPriceMicrocredits, int64(3_000_000))
	assert.Greater(t, byKey["MiniMax-M4"].PriceTiers[0].InputTokenPriceMicrocredits, int64(5_000_000))
	assert.Greater(t, byKey["glm-5.3"].PriceTiers[0].InputTokenPriceMicrocredits, int64(5_000_000))
	assert.Greater(t, byKey["hy4"].PriceTiers[0].InputTokenPriceMicrocredits, int64(4_000_000))

	// Exact image_usage billing checks for per-reference-image models.
	assert.Equal(t, "image_usage", byKey["doubao-seedream-5-5-261028"].BillingMode)
	assert.Equal(t, int64(44000), byKey["doubao-seedream-5-5-261028"].PriceTiers[0].ImagePricing.InputPriceMicrocredits)
	assert.Equal(t, "image_usage", byKey["doubao-seedream-5-0-pro-260628"].BillingMode)
	assert.Equal(t, int64(16640), byKey["doubao-seedream-5-0-pro-260628"].PriceTiers[0].ImagePricing.InputPriceMicrocredits)
	assert.Equal(t, "image_usage", byKey["qwen-image-3.0-pro"].BillingMode)
	assert.Equal(t, int64(32000), byKey["qwen-image-3.0-pro"].PriceTiers[0].ImagePricing.InputPriceMicrocredits)

	// MiniMax-H3 / MiniMax-H3-Max reference image cap prevents extra_images surcharge (>5).
	for _, k := range []string{"MiniMax-H3", "MiniMax-H3-Max"} {
		vid := byKey[k].CapabilityConfig["video"].(map[string]any)
		refs := vid["references"].(map[string]any)
		assert.Equal(t, 5, refs["maxImages"], "model=%s", k)
	}

	// Price-ascending sort order, descriptions, and valid @lobehub/icons IDs.
	displayGroupOrder := assignAIGCPriceSorting(exported)
	assert.NotEmpty(t, displayGroupOrder)

	const tocPath = "/Users/apple/Desktop/moulimouli-canvas/web/node_modules/@lobehub/icons/es/toc.json"
	validIcons := map[string]bool{}
	if tocRaw, err := os.ReadFile(tocPath); err == nil {
		var entries []struct {
			ID    string `json:"id"`
			Group string `json:"group"`
		}
		require.NoError(t, common.Unmarshal(tocRaw, &entries))
		for _, e := range entries {
			if e.Group == "model" || e.Group == "provider" || e.Group == "application" {
				validIcons[e.ID] = true
			}
		}
	}

	prevCap := ""
	var prevPrice int64
	var prevUpscale bool
	reForbiddenBrand := regexp.MustCompile(`(?i)(openai|\bgpt\b|gpt-|anthropic|\bclaude\b|claude-|\bgoogle\b|\bgemini\b|gemini-|midjourney|\bgrok\b|grok-|\bxai\b|\bveo\b|veo3|\btopaz\b|topaz-|\bmeta\b|meta-)`)
	groupCounts := map[string]int{}
	for _, m := range exported {
		assert.NotEmpty(t, m.Description, "empty description: %s", m.ModelKey)
		assert.NotEmpty(t, m.Icon, "empty icon: %s", m.ModelKey)
		assert.NotContains(t, m.Icon, ".Color", "icon must be bare ID: %s (%s)", m.ModelKey, m.Icon)
		assert.NotEqual(t, "VIDEO", m.Icon, "invalid icon VIDEO: %s", m.ModelKey)
		assert.NotEqual(t, "Wan", m.Icon, "invalid icon Wan: %s", m.ModelKey)
		if len(validIcons) > 0 {
			assert.True(t, validIcons[m.Icon], "icon not in @lobehub/icons toc.json: %s -> %s", m.ModelKey, m.Icon)
		}
		assert.False(t, reForbiddenBrand.MatchString(m.DisplayName), "forbidden brand in displayName: %s -> %s", m.ModelKey, m.DisplayName)
		assert.False(t, reForbiddenBrand.MatchString(m.ChannelLabel), "forbidden brand in channelLabel: %s -> %s", m.ModelKey, m.ChannelLabel)
		assert.False(t, reForbiddenBrand.MatchString(m.Description), "forbidden brand in description: %s -> %s", m.ModelKey, m.Description)
		for _, tag := range m.Tags {
			assert.False(t, reForbiddenBrand.MatchString(tag.Text), "forbidden brand in tag: %s -> %s", m.ModelKey, tag.Text)
		}
		groupCounts[m.DisplayName]++
		up := isAIGCUpscaleModel(m)
		p := aigcModelSortPrice(m)
		if m.Capability == prevCap {
			if prevUpscale {
				assert.True(t, up, "non-upscale model sorted after upscale: %s", m.ModelKey)
			}
			if prevUpscale == up {
				assert.LessOrEqual(t, prevPrice, p, "sort price not ascending for %s", m.ModelKey)
			}
		}
		prevCap = m.Capability
		prevPrice = p
		prevUpscale = up
	}

	assert.LessOrEqual(t, len(displayGroupOrder), 35, "expected consolidated vendor groups, got %d: %v", len(displayGroupOrder), displayGroupOrder)
	assert.Equal(t, 20, groupCounts["Mouli Image"])
	assert.Equal(t, 15, groupCounts["Mouli Banana"])
	assert.Equal(t, 13, groupCounts["Seedream"])
	assert.Equal(t, 45, groupCounts["Seedance"])
	assert.Equal(t, 10, groupCounts["Wan"])
	assert.Equal(t, 3, groupCounts["图片超分"])
	assert.Equal(t, 1, groupCounts["视频超分"])
	assert.Equal(t, 7, groupCounts["Doubao Audio"])
	assert.Equal(t, "图片超分", displayGroupOrder[slices.Index(displayGroupOrder, "图片超分")])
	// 图片超分 must be right before the first video group; 视频超分 must be right before the first text group.
	assert.Equal(t, "图片超分", displayGroupOrder[10])
	assert.Equal(t, "视频超分", displayGroupOrder[20])

	if outPath := os.Getenv("AIGC_CATALOG_EXPORT"); outPath != "" {
		raw, err := common.Marshal(ClientV1AIGCCatalog{
			CatalogVersion:    "v5-local-test",
			USDExchangeRate:   rate,
			DisplayGroupOrder: displayGroupOrder,
			Models:            exported,
		})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(outPath, raw, 0644))
		t.Logf("exported %d models and %d display groups to %s", len(exported), len(displayGroupOrder), outPath)
	}

	t.Logf("audited %d live models, undercharges=%d", len(exported), len(undercharges))
	for _, u := range undercharges {
		t.Errorf("UNDERCHARGE: %s", u)
	}
}

func assertFmt(a, b, c, d int64) string {
	return fmt.Sprintf("(%d<%d,%d<%d)", a, b, c, d)
}

func boolStr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}
