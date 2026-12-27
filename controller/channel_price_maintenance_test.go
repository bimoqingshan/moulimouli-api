package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelPriceMaintenanceApplyMarkup(t *testing.T) {
	tests := []struct {
		name    string
		cost    dto.ChannelProbedCostPrice
		markup  float64
		want    string
		wantErr bool
	}{
		{
			name:   "0 percent keeps exact cost",
			cost:   dto.ChannelProbedCostPrice{InputPerM: 0.16, OutputPerM: 0.64, CacheReadPerM: 0.0032},
			markup: 0,
			want:   `tier("standard", p * 0.16 + cr * 0.0032 + c * 0.64)`,
		},
		{
			name:   "+25 percent scales input output and cache",
			cost:   dto.ChannelProbedCostPrice{InputPerM: 0.8, OutputPerM: 2.4},
			markup: 25,
			want:   `tier("standard", p * 1 + c * 3)`,
		},
		{
			name:   "-10 percent scales downward safely",
			cost:   dto.ChannelProbedCostPrice{InputPerM: 1, OutputPerM: 4},
			markup: -10,
			want:   `tier("standard", p * 0.9 + c * 3.6)`,
		},
		{
			name:    "-100 percent is rejected",
			cost:    dto.ChannelProbedCostPrice{InputPerM: 1, OutputPerM: 4},
			markup:  -100,
			wantErr: true,
		},
		{
			name:   "conditional peak/off_peak expression preserves branches",
			cost:   dto.ChannelProbedCostPrice{BillingExpr: `hour("Asia/Shanghai") >= 9 ? tier("peak", p * 1 + c * 2) : tier("off_peak", p * 0.5 + c * 1)`},
			markup: 50,
			want:   `hour("Asia/Shanghai") >= 9 ? tier("peak", p * 1.5 + c * 3) : tier("off_peak", p * 0.75 + c * 1.5)`,
		},
		{
			name:   "fixed expression scales fixed amount",
			cost:   dto.ChannelProbedCostPrice{BillingExpr: `tier("request", fixed(0.02))`},
			markup: 100,
			want:   `tier("request", fixed(0.04))`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := applyMarkupToCostPrice(tc.cost, tc.markup)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestChannelPriceMaintenanceSolveSub2APITwoPoint(t *testing.T) {
	before := &sub2APIUsageSnapshot{
		ModelStats: []struct {
			Model           string  `json:"model"`
			Requests        int     `json:"requests"`
			InputTokens     int64   `json:"input_tokens"`
			OutputTokens    int64   `json:"output_tokens"`
			CacheReadTokens int64   `json:"cache_read_tokens"`
			Cost            float64 `json:"cost"`
			ActualCost      float64 `json:"actual_cost"`
		}{
			{Model: "demo", Requests: 1, InputTokens: 10, OutputTokens: 2, Cost: 0.000036},
		},
	}
	mid := &sub2APIUsageSnapshot{
		ModelStats: []struct {
			Model           string  `json:"model"`
			Requests        int     `json:"requests"`
			InputTokens     int64   `json:"input_tokens"`
			OutputTokens    int64   `json:"output_tokens"`
			CacheReadTokens int64   `json:"cache_read_tokens"`
			Cost            float64 `json:"cost"`
			ActualCost      float64 `json:"actual_cost"`
		}{
			{Model: "demo", Requests: 2, InputTokens: 20, OutputTokens: 10, Cost: 0.000120},
		},
	}
	after := &sub2APIUsageSnapshot{
		ModelStats: []struct {
			Model           string  `json:"model"`
			Requests        int     `json:"requests"`
			InputTokens     int64   `json:"input_tokens"`
			OutputTokens    int64   `json:"output_tokens"`
			CacheReadTokens int64   `json:"cache_read_tokens"`
			Cost            float64 `json:"cost"`
			ActualCost      float64 `json:"actual_cost"`
		}{
			{Model: "demo", Requests: 3, InputTokens: 220, OutputTokens: 50, Cost: 0.000840},
		},
	}
	// Nominal: in=$2/1M, out=$8/1M; discount=0.08 -> real: in=$0.16, out=$0.64
	solved, ok := solveSub2APITwoPointCost(before, mid, after, "demo", 0.08)
	require.True(t, ok)
	assert.Equal(t, 0.16, solved.InputPerM)
	assert.Equal(t, 0.64, solved.OutputPerM)
	assert.Equal(t, "sub2api_probe", solved.Source)
}

func TestChannelPriceMaintenancePriorityAndLock(t *testing.T) {
	origDB, origSQLite, origMaster := model.DB, common.SQLitePath, common.IsMasterNode
	origRedis, origMem := common.RedisEnabled, common.MemoryCacheEnabled
	origOptions := common.OptionMap
	common.IsMasterNode = false
	common.RedisEnabled, common.MemoryCacheEnabled = false, false
	common.OptionMap = map[string]string{}
	common.SQLitePath = ":memory:"
	t.Setenv("SQL_DSN", "")
	t.Setenv("LOG_SQL_DSN", "")
	require.NoError(t, model.InitDB())
	t.Cleanup(func() {
		model.DB = origDB
		common.SQLitePath = origSQLite
		common.IsMasterNode = origMaster
		common.RedisEnabled, common.MemoryCacheEnabled = origRedis, origMem
		common.OptionMap = origOptions
	})
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.Option{}, &model.Ability{}))

	highPriority := int64(10)
	lowPriority := int64(1)

	chLow := &model.Channel{
		Type:     constant.ChannelTypeOpenAI,
		Name:     "low-prio",
		Status:   common.ChannelStatusEnabled,
		Key:      "sk-low",
		Models:   "model-a,model-b",
		Group:    "default",
		Priority: &lowPriority,
	}
	chLow.SetOtherSettings(dto.ChannelOtherSettings{
		PriceAutoSyncEnabled: true,
		PriceMarkupPercent:   0,
		ProbedCostPrices: map[string]dto.ChannelProbedCostPrice{
			"model-a": {InputPerM: 1, OutputPerM: 2},
			"model-b": {InputPerM: 0.5, OutputPerM: 1},
		},
	})
	require.NoError(t, model.DB.Create(chLow).Error)

	chHigh := &model.Channel{
		Type:     constant.ChannelTypeOpenAI,
		Name:     "high-prio",
		Status:   common.ChannelStatusEnabled,
		Key:      "sk-high",
		Models:   "model-a",
		Group:    "default",
		Priority: &highPriority,
	}
	chHigh.SetOtherSettings(dto.ChannelOtherSettings{
		PriceAutoSyncEnabled: true,
		PriceMarkupPercent:   20,
		PriceLockedModels:    []string{"model-b"},
		ProbedCostPrices: map[string]dto.ChannelProbedCostPrice{
			"model-a": {InputPerM: 2, OutputPerM: 4},
		},
	})
	require.NoError(t, model.DB.Create(chHigh).Error)

	summary, err := syncChannelSellingPrices(context.Background(), 0)
	require.NoError(t, err)
	assert.Equal(t, []string{"model-a"}, summary.UpdatedModels)
	assert.Equal(t, []string{"model-b"}, summary.SkippedLocked)

	snapshot, err := model.GetModelPricingSnapshot([]string{"model-a", "model-b"})
	require.NoError(t, err)
	var exprA string
	for _, entry := range snapshot.Entries {
		if entry.ModelName == "model-a" {
			exprA, _ = entry.Effective["billing_setting.billing_expr"].(string)
		}
	}
	assert.Equal(t, `tier("standard", p * 2.4 + c * 4.8)`, exprA)
}

func TestChannelPriceMaintenanceValidationAndPreserve(t *testing.T) {
	threshold := -1.0
	assert.Error(t, validateChannelMaintenanceSettings(dto.ChannelOtherSettings{PriceMarkupPercent: -100}))
	assert.Error(t, validateChannelMaintenanceSettings(dto.ChannelOtherSettings{BalanceAlertThreshold: &threshold}))

	validThreshold := 2.5
	require.NoError(t, validateChannelMaintenanceSettings(dto.ChannelOtherSettings{
		PriceMarkupPercent:    15,
		BalanceAlertThreshold: &validThreshold,
	}))

	origin := dto.ChannelOtherSettings{
		ProbedCostPrices:     map[string]dto.ChannelProbedCostPrice{"m1": {InputPerM: 0.2, OutputPerM: 0.8}},
		PriceLastSyncTime:    12345,
		PriceLastError:       "prev error",
		BalanceLastAlertTime: 67890,
		PriceLockedModels:    []string{"m1"},
	}
	target := dto.ChannelOtherSettings{PriceMarkupPercent: 25}
	preserveServerManagedMaintenanceSettings(&target, origin)
	assert.Equal(t, origin.ProbedCostPrices, target.ProbedCostPrices)
	assert.Equal(t, origin.PriceLastSyncTime, target.PriceLastSyncTime)
	assert.Equal(t, origin.PriceLastError, target.PriceLastError)
	assert.Equal(t, origin.BalanceLastAlertTime, target.BalanceLastAlertTime)
	assert.Equal(t, []string{"m1"}, target.PriceLockedModels)
}

func TestChannelBalanceOpenAIFallsBackToSub2APIUsage(t *testing.T) {
	setupSub2APIBalanceTest(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/usage" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"isValid":true,"balance":7.99,"remaining":7.99}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	baseURL := srv.URL
	ch := &model.Channel{
		Type:    constant.ChannelTypeOpenAI,
		Name:    "xcmapi-test",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-test",
		BaseURL: &baseURL,
	}
	require.NoError(t, model.DB.Create(ch).Error)

	balance, err := updateStandardChannelBalance(ch)
	require.NoError(t, err)
	assert.InDelta(t, 7.99, balance, 1e-6)
}

func TestChannelPriceMaintenanceUpstreamCurrencyConversion(t *testing.T) {
	origRate := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7
	t.Cleanup(func() { operation_setting.USDExchangeRate = origRate })

	// Default / USD stays 1.0
	assert.InDelta(t, 1.0, upstreamToInternalUSDFactor(dto.ChannelOtherSettings{}), 1e-9)
	assert.InDelta(t, 1.0, upstreamToInternalUSDFactor(dto.ChannelOtherSettings{UpstreamCurrency: "USD"}), 1e-9)
	// CNY converts by 1 / 7
	assert.InDelta(t, 1.0/7.0, upstreamToInternalUSDFactor(dto.ChannelOtherSettings{UpstreamCurrency: "CNY"}), 1e-9)
	// Custom unit cost (2 CNY per upstream unit) converts by 2 / 7
	unitCost := 2.0
	assert.InDelta(t, 2.0/7.0, upstreamToInternalUSDFactor(dto.ChannelOtherSettings{UpstreamUnitCostCNY: &unitCost}), 1e-9)

	// Invalid currency rejected
	assert.Error(t, validateChannelMaintenanceSettings(dto.ChannelOtherSettings{UpstreamCurrency: "EUR"}))
	neg := -0.5
	assert.Error(t, validateChannelMaintenanceSettings(dto.ChannelOtherSettings{UpstreamUnitCostCNY: &neg}))

	// Sub2API balance in CNY stores internal USD = 7.98 / 7 = 1.14
	setupSub2APIBalanceTest(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"isValid":true,"balance":7.98,"remaining":7.98}`))
	}))
	defer srv.Close()

	baseURL := srv.URL
	ch := &model.Channel{
		Type:    constant.ChannelTypeSub2API,
		Name:    "cny-sub2api",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-test",
		BaseURL: &baseURL,
	}
	ch.SetOtherSettings(dto.ChannelOtherSettings{UpstreamCurrency: "CNY"})
	require.NoError(t, model.DB.Create(ch).Error)

	internalBal, err := updateChannelSub2APIBalance(ch)
	require.NoError(t, err)
	assert.InDelta(t, 1.14, internalBal, 1e-6)

	// Scaling ¥0.16 / ¥0.64 into internal USD
	scaled := scaleProbedCostPrice(dto.ChannelProbedCostPrice{
		InputPerM:  0.16,
		OutputPerM: 0.64,
		Source:     "sub2api_probe",
	}, 1.0/7.0)
	assert.InDelta(t, 0.022857, scaled.InputPerM, 1e-6)
	assert.InDelta(t, 0.091429, scaled.OutputPerM, 1e-6)

	// Anthropic & Gemini custom base URL balance fallback with CNY conversion
	for _, chType := range []int{constant.ChannelTypeAnthropic, constant.ChannelTypeGemini} {
		customCh := &model.Channel{
			Type:    chType,
			Name:    "custom-sub2api",
			Status:  common.ChannelStatusEnabled,
			Key:     "sk-test",
			BaseURL: &baseURL,
		}
		customCh.SetOtherSettings(dto.ChannelOtherSettings{UpstreamCurrency: "CNY"})
		require.NoError(t, model.DB.Create(customCh).Error)
		gotBal, err := updateStandardChannelBalance(customCh)
		require.NoError(t, err)
		assert.InDelta(t, 1.14, gotBal, 1e-6)
	}

	// Discount fallback to model_stats when daily_usage is below floor heuristic
	claudeSnap := &sub2APIUsageSnapshot{
		ModelStats: []struct {
			Model           string  `json:"model"`
			Requests        int     `json:"requests"`
			InputTokens     int64   `json:"input_tokens"`
			OutputTokens    int64   `json:"output_tokens"`
			CacheReadTokens int64   `json:"cache_read_tokens"`
			Cost            float64 `json:"cost"`
			ActualCost      float64 `json:"actual_cost"`
		}{
			{Model: "claude-sonnet-5-5", Requests: 2, InputTokens: 6, OutputTokens: 2, Cost: 0.000032, ActualCost: 0.0000112},
		},
	}
	assert.InDelta(t, 0.35, estimateSub2APIDiscountFactor(claudeSnap), 1e-6)

	geminiSnap := &sub2APIUsageSnapshot{
		ModelStats: []struct {
			Model           string  `json:"model"`
			Requests        int     `json:"requests"`
			InputTokens     int64   `json:"input_tokens"`
			OutputTokens    int64   `json:"output_tokens"`
			CacheReadTokens int64   `json:"cache_read_tokens"`
			Cost            float64 `json:"cost"`
			ActualCost      float64 `json:"actual_cost"`
		}{
			{Model: "gemini-4-hydrogen", Requests: 2, InputTokens: 4, OutputTokens: 2, Cost: 0.000021, ActualCost: 0.00000798},
		},
	}
	assert.InDelta(t, 0.38, estimateSub2APIDiscountFactor(geminiSnap), 1e-6)

	// New API balance respects CNY upstream_currency conversion (14 / 7 = 2.0)
	newAPISrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/usage/token/":
			_, _ = w.Write([]byte(`{"code":true,"message":"ok","data":{"total_available":7000000,"unlimited_quota":false}}`))
		case "/api/status":
			_, _ = w.Write([]byte(`{"success":true,"data":{"quota_per_unit":500000}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer newAPISrv.Close()
	newAPIBase := newAPISrv.URL
	newAPICh := &model.Channel{
		Type:    constant.ChannelTypeNewAPI,
		Name:    "cny-newapi",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-newapi",
		BaseURL: &newAPIBase,
	}
	newAPICh.SetOtherSettings(dto.ChannelOtherSettings{UpstreamCurrency: "CNY"})
	require.NoError(t, model.DB.Create(newAPICh).Error)
	newAPIBal, err := updateChannelNewAPIBalance(newAPICh)
	require.NoError(t, err)
	assert.InDelta(t, 2.0, newAPIBal, 1e-6)

	// Type-61 task plugin channel probing, markup scaling, and syncing into plugin_billing_expr
	origRegistry := jsplugin.DefaultRegistry
	reg := jsplugin.NewRegistry()
	jsplugin.DefaultRegistry = reg
	t.Cleanup(func() { jsplugin.DefaultRegistry = origRegistry })

	_, err = reg.Register(`export const meta = {
  apiVersion: 1,
  key: "test-video",
  name: "Test Video",
  version: "1.0.0",
  author: { name: "Test" },
  models: ["vid-count", "vid-sec", "vid-locked"],
  fetchMode: "per_task",
  protocols: ["openai_video"],
  usageSchema: {
    count: { type: "number", unit: "count", description: "Video unit price" },
    seconds: { type: "number", unit: "second", description: "Video unit price" },
    resolution: { enum: ["480p", "720p"], description: "Resolution" },
  },
};
export function buildSubmitRequest() { return { url: "https://example.invalid", method: "POST" }; }
export function parseSubmitResponse() { return { taskId: "1", taskData: {} }; }
export function extractUsage() { return { count: 1, seconds: 5, resolution: "720p" }; }
export function buildQueryRequest() { return { url: "https://example.invalid", method: "GET" }; }
export function parseTaskResult() { return { status: "SUCCESS" }; }
export function listArtifacts() { return []; }
export function buildContentRequest() { return { url: "https://example.invalid", method: "GET" }; }
export const protocols = { openai_video: { decodeRequest: () => ({ kind: "submit", model: "vid-count", requestBody: {} }), render: () => ({}) } };`, jsplugin.Options{Key: "test-video"})
	require.NoError(t, err)
	_, err = reg.Register(`export const meta = {
  apiVersion: 1,
  key: "other-plugin",
  name: "Other Plugin",
  version: "1.0.0",
  author: { name: "Test" },
  models: ["vid-count"],
  fetchMode: "per_task",
  protocols: ["openai_video"],
  usageSchema: {
    count: { type: "number", unit: "count", description: "Video unit price" },
  },
};
export function buildSubmitRequest() { return { url: "https://example.invalid", method: "POST" }; }
export function parseSubmitResponse() { return { taskId: "1", taskData: {} }; }
export function extractUsage() { return { count: 1 }; }
export function buildQueryRequest() { return { url: "https://example.invalid", method: "GET" }; }
export function parseTaskResult() { return { status: "SUCCESS" }; }
export function listArtifacts() { return []; }
export function buildContentRequest() { return { url: "https://example.invalid", method: "GET" }; }
export const protocols = { openai_video: { decodeRequest: () => ({ kind: "submit", model: "vid-count", requestBody: {} }), render: () => ({}) } };`, jsplugin.Options{Key: "other-plugin"})
	require.NoError(t, err)

	pricingSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/pricing":
			_, _ = w.Write([]byte(`{
				"group_ratio": {"default": 1},
				"data": [
					{"model_name":"vid-count","billing_mode":"tiered_expr","billing_expr":"tier(\"base\", u(\"video_count\") * 2.1)"},
					{"model_name":"vid-sec","billing_mode":"tiered_expr","billing_expr":"u(\"resolution\") == \"480p\" ? tier(\"480p\", u(\"seconds\") * 0.7) : tier(\"720p\", u(\"seconds\") * 1.4)"},
					{"model_name":"vid-locked","quota_type":1,"model_price":3.5}
				]
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer pricingSrv.Close()
	pricingBase := pricingSrv.URL + "/v1"
	pluginCh := &model.Channel{
		Type:    constant.ChannelTypeTaskPlugin,
		Name:    "plugin-sync",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-plugin",
		BaseURL: &pricingBase,
		Models:  "vid-count,vid-sec,vid-locked",
		Group:   "default",
	}
	pluginCh.SetSetting(dto.ChannelSettings{TaskPluginKey: "test-video"})
	pluginCh.SetOtherSettings(dto.ChannelOtherSettings{
		UpstreamCurrency:     "CNY",
		PriceAutoSyncEnabled: true,
		PriceMarkupPercent:   45,
		PriceLockedModels:    []string{"vid-locked"},
	})
	require.NoError(t, model.DB.Create(pluginCh).Error)

	// Seed an existing ordinary price on vid-count and another plugin override to confirm preservation.
	origOpts := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() { common.OptionMap = origOpts })
	require.NoError(t, model.DB.AutoMigrate(&model.Option{}, &model.Ability{}))
	require.NoError(t, model.UpdateModelPricingOptions(map[string]string{
		"billing_setting.billing_mode":        `{"vid-count":"tiered_expr"}`,
		"billing_setting.billing_expr":        `{"vid-count":"tier(\"image\", fixed(0.01)) * image_count"}`,
		"billing_setting.plugin_billing_expr": `{"other-plugin::vid-count":"tier(\"base\", u(\"count\") * 0.5)"}`,
	}))

	probeRes, err := probeChannelCostPrices(context.Background(), pluginCh, false)
	require.NoError(t, err)
	assert.Equal(t, "api_pricing", probeRes.Source)
	assert.Equal(t, 3, probeRes.ProbedCount)
	assert.Equal(t, `tier("base", u("count") * 0.3)`, probeRes.ProbedPrices["vid-count"].BillingExpr)
	assert.Equal(t, `u("resolution") == "480p" ? tier("480p", u("seconds") * 0.1) : tier("720p", u("seconds") * 0.2)`, probeRes.ProbedPrices["vid-sec"].BillingExpr)
	assert.Equal(t, `tier("request", u("count") * 0.5)`, probeRes.ProbedPrices["vid-locked"].BillingExpr)

	refreshedPluginCh, err := model.GetChannelById(pluginCh.Id, true)
	require.NoError(t, err)
	syncRes, err := syncChannelSellingPrices(context.Background(), refreshedPluginCh.Id)
	require.NoError(t, err)
	assert.Equal(t, []string{"vid-count", "vid-sec"}, syncRes.UpdatedModels)
	assert.Equal(t, []string{"vid-locked"}, syncRes.SkippedLocked)

	vidCountExpr, ok := billing_setting.GetPluginBillingExpr("test-video", "vid-count")
	require.True(t, ok)
	assert.Equal(t, `tier("base", u("count") * 0.435)`, vidCountExpr)
	vidSecExpr, ok := billing_setting.GetPluginBillingExpr("test-video", "vid-sec")
	require.True(t, ok)
	assert.Equal(t, `u("resolution") == "480p" ? tier("480p", u("seconds") * 0.145) : tier("720p", u("seconds") * 0.29)`, vidSecExpr)
	// Existing ordinary price and other plugin override remain intact!
	otherExpr, ok := billing_setting.GetPluginBillingExpr("other-plugin", "vid-count")
	require.True(t, ok)
	assert.Equal(t, `tier("base", u("count") * 0.5)`, otherExpr)
	ordExpr, ok := billing_setting.GetBillingExpr("vid-count")
	require.True(t, ok)
	assert.Equal(t, `tier("image", fixed(0.01)) * image_count`, ordExpr)

	// OpenRouter-style /v1/models pricing fallback
	orSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/models" {
			_, _ = w.Write([]byte(`{"data":[{"id":"openai/gpt-demo","pricing":{"prompt":"0.0000025","completion":"0.00001","input_cache_read":"0.0000005"}}]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer orSrv.Close()
	orBase := orSrv.URL
	orCh := &model.Channel{Type: constant.ChannelTypeOpenAI, Name: "openrouter-probe", Status: common.ChannelStatusEnabled, Key: "sk-or", BaseURL: &orBase, Models: "openai/gpt-demo"}
	orMatched, orOK, err := tryProbeModelsPricing(context.Background(), orCh, orBase)
	require.NoError(t, err)
	require.True(t, orOK)
	assert.InDelta(t, 2.5, orMatched["openai/gpt-demo"].InputPerM, 1e-6)
	assert.InDelta(t, 10.0, orMatched["openai/gpt-demo"].OutputPerM, 1e-6)
	assert.InDelta(t, 0.5, orMatched["openai/gpt-demo"].CacheReadPerM, 1e-6)

	// Legacy One API /api/ratio_config fallback
	rcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/ratio_config" {
			_, _ = w.Write([]byte(`{"data":{"model_ratio":{"legacy-chat":1.5},"completion_ratio":{"legacy-chat":4},"model_price":{"legacy-img":0.04}}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer rcSrv.Close()
	rcBase := rcSrv.URL
	rcCh := &model.Channel{Type: constant.ChannelTypeOpenAI, Name: "ratio-cfg", Status: common.ChannelStatusEnabled, Key: "sk-rc", BaseURL: &rcBase, Models: "legacy-chat,legacy-img"}
	rcMatched, rcOK, err := tryProbeRatioConfig(context.Background(), rcCh, rcBase)
	require.NoError(t, err)
	require.True(t, rcOK)
	assert.InDelta(t, 3.0, rcMatched["legacy-chat"].InputPerM, 1e-6)
	assert.InDelta(t, 12.0, rcMatched["legacy-chat"].OutputPerM, 1e-6)
	assert.Equal(t, `tier("request", fixed(0.04))`, rcMatched["legacy-img"].BillingExpr)
}
