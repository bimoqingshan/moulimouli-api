package service

import (
	"compress/gzip"
	"os"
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
			name: "image seedream pixel bands",
			item: model.Pricing{
				ModelName:              "doubao-seedream-5-5-261028",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeImageGeneration},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `tier("base", u("image_count_261") * 0.016342857142 + u("image_count_463") * 0.028914285714 + u("image_count_830") * 0.065371428571)`},
				},
			},
			wantOK: true, wantCap: "image", wantProto: "moulimouli-image", wantMode: "fixed_request",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.GreaterOrEqual(t, len(dto.PriceTiers), 3)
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
			name: "audio per-second multi-mode",
			item: model.Pricing{
				ModelName:              "doubao-seed-audio-1-5-261128",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIAudio},
				ChannelRoutes: []model.PricingChannelRoute{
					{Group: "default", BillingExpr: `u("mode") == "separate" ? tier("separate", u("seconds") * 0.001053333333) : u("mode") == "dubbing" ? tier("dubbing", u("seconds") * 0.012038095238) : tier("text", u("seconds") * 0.00300952381)`},
				},
			},
			wantOK: true, wantCap: "audio", wantProto: "moulimouli-audio", wantMode: "per_second",
			check: func(t *testing.T, dto ClientV1AIGCModelDTO) {
				require.Len(t, dto.PriceTiers, 1)
				assert.Equal(t, int64(21067), dto.PriceTiers[0].UnitPriceMicrocredits)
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
