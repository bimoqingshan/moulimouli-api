package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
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

func TestScheduledChannelPriceSyncModels(t *testing.T) {
	for _, dialect := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.kind, func(t *testing.T) {
			if dialect.env != "" && os.Getenv(dialect.env) == "" {
				t.Skip("set " + dialect.env + " to run this database")
			}
			db := modelManagementDB(t, dialect.kind, os.Getenv(dialect.env))
			require.NoError(t, db.AutoMigrate(&model.SystemTask{}))
			var catalog atomic.Value
			catalog.Store(`{"data":[{"id":"kept"},{"id":"target"},{"id":"new"},{"id":"new"},{"id":"unpriced"},{"id":"ignore"},{"id":"hidden-1"}]}`)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/models":
					_, _ = w.Write([]byte(catalog.Load().(string)))
				case "/api/pricing":
					_, _ = w.Write([]byte(`{"data":[{"model_name":"target","model_ratio":1},{"model_name":"new","model_ratio":2,"completion_ratio":3},{"model_name":"removed","model_ratio":12},{"model_name":"ignore","model_ratio":1},{"model_name":"hidden-1","model_ratio":1}]}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			mapping := `{"alias":"target"}`
			ch := &model.Channel{Type: constant.ChannelTypeNewAPI, Name: "sync", Key: "test", BaseURL: &server.URL,
				Models: "kept,alias,removed", ModelMapping: &mapping, Group: "default,vip"}
			ch.SetOtherSettings(dto.ChannelOtherSettings{
				PriceAutoSyncEnabled: true, PriceMarkupPercent: 25, PriceLockedModels: []string{"alias"},
				UpstreamModelUpdateIgnoredModels:      []string{"ignore", "regex:^hidden-"},
				UpstreamModelUpdateLastDetectedModels: []string{"stale"},
				UpstreamModelUpdateLastRemovedModels:  []string{"kept"},
				ProbedCostPrices:                      map[string]dto.ChannelProbedCostPrice{"removed": {InputPerM: 10}, "unpriced": {InputPerM: 99}},
			})
			require.NoError(t, ch.Insert())
			other := &model.Channel{Type: constant.ChannelTypeOpenAI, Name: "manual", Key: "test", BaseURL: &server.URL,
				Models: "removed", Group: "default"}
			require.NoError(t, other.Insert())
			_, err := probeChannelCostPrices(t.Context(), ch, false)
			require.NoError(t, err)
			afterProbe, err := model.GetChannelById(ch.Id, true)
			require.NoError(t, err)
			assert.Equal(t, "kept,alias,removed", afterProbe.Models)
			assert.NotContains(t, afterProbe.GetOtherSettings().ProbedCostPrices, "new")
			revisions, err := model.GetLatestSyncRevisions()
			require.NoError(t, err)
			summary, err := runScheduledChannelPriceSync(t.Context(), nil)
			require.NoError(t, err)
			require.Empty(t, summary.Errors)
			assert.Equal(t, []channelModelChange{{ChannelID: ch.Id, Added: []string{"new"}, Removed: []string{"removed"}}}, summary.ModelChanges)
			assert.Equal(t, []string{"new"}, summary.UpdatedModels)
			assert.Equal(t, []string{"alias"}, summary.SkippedLocked)
			assert.Equal(t, []string{"unpriced"}, summary.SkippedNoCost)
			stored, err := model.GetChannelById(ch.Id, true)
			require.NoError(t, err)
			require.Equal(t, "kept,alias,new", stored.Models)
			settings := stored.GetOtherSettings()
			assert.NotZero(t, settings.UpstreamModelUpdateLastCheckTime)
			assert.Equal(t, []string{"unpriced"}, settings.UpstreamModelUpdateLastDetectedModels)
			assert.Empty(t, settings.UpstreamModelUpdateLastRemovedModels)
			assert.NotContains(t, settings.ProbedCostPrices, "removed")
			assert.NotContains(t, settings.ProbedCostPrices, "unpriced")
			assert.Equal(t, 4.0, settings.ProbedCostPrices["new"].InputPerM)
			expr, ok := billing_setting.GetBillingExpr("new")
			require.True(t, ok)
			assert.Equal(t, `tier("standard", p * 5 + c * 15)`, expr)
			assert.ElementsMatch(t, []string{"kept", "alias", "new"}, model.GetGroupEnabledModels("vip"))
			assert.ElementsMatch(t, []string{"kept", "alias", "new", "removed"}, model.GetGroupEnabledModels("default"))

			summary, err = runScheduledChannelPriceSync(t.Context(), nil)
			require.NoError(t, err)
			assert.Empty(t, summary.UpdatedModels)
			assert.Empty(t, summary.ModelChanges)
			var bumps int64
			require.NoError(t, db.Model(&model.SystemTask{}).Where("type = ? AND id > ?", model.SyncTaskType(model.SyncTopicChannels), revisions[model.SyncTopicChannels]).Count(&bumps).Error)
			assert.Equal(t, int64(1), bumps)
			for _, invalid := range []string{`{"data":[]}`, `{"has_more":true,"data":[{"id":"new"}]}`, `{"data":[{"id":"a,b"}]}`} {
				catalog.Store(invalid)
				summary, err = runScheduledChannelPriceSync(t.Context(), nil)
				require.NoError(t, err)
				assert.NotEmpty(t, summary.Errors)
				stored, err = model.GetChannelById(ch.Id, true)
				require.NoError(t, err)
				assert.Equal(t, "kept,alias,new", stored.Models)
				assert.NotEmpty(t, stored.GetOtherSettings().PriceLastError)
			}
			catalog.Store(`{"data":[{"id":"kept"},{"id":"target"},{"id":"removed"}]}`)
			_, err = runScheduledChannelPriceSync(t.Context(), func(done, total int) {
				if done == total {
					require.NoError(t, db.Model(ch).Update("status", common.ChannelStatusManuallyDisabled).Error)
				}
			})
			require.ErrorContains(t, err, "changed during price sync")
			stored, err = model.GetChannelById(ch.Id, true)
			require.NoError(t, err)
			assert.Equal(t, "kept,alias,new", stored.Models)
			_, configured := billing_setting.GetBillingExpr("removed")
			assert.False(t, configured)
		})
	}
}

func TestScheduledChannelPriceSyncEmbeddedPricing(t *testing.T) {
	db := modelManagementDB(t, "sqlite", "")
	require.NoError(t, db.AutoMigrate(&model.SystemTask{}))
	var lists atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		lists.Add(1)
		_, _ = w.Write([]byte(`{"data":[{"id":"available","pricing":{"prompt":"0.000003","completion":"0.00001"}},{"id":"no-price"}]}`))
	}))
	defer server.Close()
	base := server.URL + "/v1"
	channel := &model.Channel{Type: constant.ChannelTypeOpenRouter, Name: "router", BaseURL: &base, Key: "test", Group: "default", Models: "gone"}
	channel.SetOtherSettings(dto.ChannelOtherSettings{PriceAutoSyncEnabled: true, UpstreamModelUpdateCheckEnabled: true, UpstreamModelUpdateAutoSyncEnabled: true})
	require.NoError(t, channel.Insert())
	monitor := operation_setting.GetMonitorSetting()
	previous := monitor.PriceAutoSyncEnabled
	monitor.PriceAutoSyncEnabled = true
	t.Cleanup(func() { monitor.PriceAutoSyncEnabled = previous })

	runChannelUpstreamModelUpdateTaskOnce(t.Context(), false, true, nil)
	summary, err := runScheduledChannelPriceSync(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, summary.Errors)
	assert.Equal(t, int32(1), lists.Load())
	assert.Equal(t, []string{"available"}, summary.UpdatedModels)
	assert.Equal(t, []string{"no-price"}, summary.SkippedNoCost)
	assert.Equal(t, []string{"available"}, model.GetGroupEnabledModels("default"))
}

func TestScheduledChannelPriceSyncDelistingWithoutPriceChanges(t *testing.T) {
	db := modelManagementDB(t, "sqlite", "")
	require.NoError(t, db.AutoMigrate(&model.SystemTask{}))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"no-price"}]}`))
		case "/v1/usage":
			_, _ = w.Write([]byte(`{"isValid":true,"remaining":10}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ch := &model.Channel{Type: constant.ChannelTypeSub2API, Name: "passive", Key: "test", BaseURL: &server.URL, Models: "retired", Group: "default"}
	ch.SetOtherSettings(dto.ChannelOtherSettings{PriceAutoSyncEnabled: true, BalanceAlertThreshold: common.GetPointer(5.0), BalanceLastAlertTime: 1})
	require.NoError(t, ch.Insert())
	summary, err := runScheduledChannelPriceSync(t.Context(), nil)
	require.NoError(t, err)
	require.Empty(t, summary.Errors)
	assert.Empty(t, summary.UpdatedModels)
	assert.Equal(t, []string{"no-price"}, summary.SkippedNoCost)
	stored, err := model.GetChannelById(ch.Id, true)
	require.NoError(t, err)
	assert.Empty(t, stored.Models)
	assert.Empty(t, model.GetGroupEnabledModels("default"))
	assert.Equal(t, 10.0, stored.Balance)
	assert.Zero(t, stored.GetOtherSettings().BalanceLastAlertTime)
	assert.Equal(t, []string{"no-price"}, stored.GetOtherSettings().UpstreamModelUpdateLastDetectedModels)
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
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.Option{}, &model.Ability{}))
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
	orCatalog, err := fetchPricedModels(t.Context(), orCh, orBase)
	require.NoError(t, err)
	orMatched := orCatalog.costs(orCh)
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

func TestChannelPriceMaintenanceStructuredNewAPIPricing(t *testing.T) {
	setupSub2APIBalanceTest(t)
	origRate := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7.3
	t.Cleanup(func() { operation_setting.USDExchangeRate = origRate })

	pricingJSON := `{
		"success": true,
		"data": [
			{
				"model_name": "muse-image-2.0",
				"quota_type": 1,
				"model_price": 0.02,
				"billing_mode": "per_image",
				"price": {"currency": "CNY", "unit": "image", "request": 0.02}
			},
			{
				"model_name": "mj-v8.2",
				"quota_type": 1,
				"model_price": 0.5,
				"billing_mode": "per_request",
				"price": {"currency": "CNY", "unit": "request", "request": 0.5}
			},
			{
				"model_name": "nano-banana-3",
				"quota_type": 1,
				"model_price": 0.07,
				"billing_mode": "tiered",
				"price": {
					"currency": "CNY",
					"unit": "image",
					"request": 0.07,
					"tiers": [
						{"label": "1k", "tier_key": "1k", "unit": "image", "request": 0.07},
						{"label": "4k", "tier_key": "4k", "unit": "image", "request": 0.07},
						{"label": "8k", "tier_key": "8k", "unit": "image", "request": 0.08}
					]
				}
			},
			{
				"model_name": "seedream-5.5-3K",
				"quota_type": 1,
				"model_price": 0.117,
				"billing_mode": "tiered",
				"price": {
					"currency": "CNY",
					"unit": "image",
					"request": 0.117,
					"tiers": [
						{"label": "3k", "tier_key": "3k", "unit": "image", "request": 0.312},
						{"label": "2k", "tier_key": "2k", "unit": "image", "request": 0.169},
						{"label": "1k", "tier_key": "1k", "unit": "image", "request": 0.117}
					]
				}
			},
			{
				"model_name": "gpt-image2",
				"quota_type": 1,
				"model_price": 0.06,
				"billing_mode": "tiered",
				"price": {
					"currency": "CNY",
					"unit": "image",
					"request": 0.06,
					"tiers": [
						{"label": "4k", "tier_key": "4k", "unit": "image", "request": 0.12},
						{"label": "4k-high", "tier_key": "4k-high", "unit": "image", "request": 0.16},
						{"label": "1k-high", "tier_key": "1k-high", "unit": "image", "request": 0.08}
					]
				}
			},
			{
				"model_name": "Midjourney-X",
				"quota_type": 1,
				"model_price": 0.4,
				"billing_mode": "tiered",
				"price": {
					"currency": "CNY",
					"unit": "request",
					"request": 0.4,
					"tiers": [
						{"label": "v9 4K", "tier_key": "v9-4k", "unit": "request", "request": 0.45},
						{"label": "普通", "tier_key": "normal", "unit": "request", "request": 0.4}
					]
				}
			},
			{
				"model_name": "gpt-image-2.5-flare-official",
				"quota_type": 0,
				"model_ratio": 11.75,
				"billing_mode": "tiered",
				"price": {
					"currency": "CNY",
					"unit": "1M_tokens",
					"input": 23.5,
					"output": 141,
					"cache": 9.4,
					"image": 37.6,
					"tiers": [{"label": "Tier 1", "unit": "1M_tokens", "input": 23.5, "output": 141, "cache": 9.4, "image": 37.6}]
				}
			}
		]
	}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/pricing" {
			_, _ = w.Write([]byte(pricingJSON))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	baseURL := srv.URL
	ch := &model.Channel{
		Type:    constant.ChannelTypeNewAPI,
		Name:    "prompt-hubs-structured",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-test",
		BaseURL: &baseURL,
		Models:  "muse-image-2.0,mj-v8.2,nano-banana-3,seedream-5.5-3K,gpt-image2,Midjourney-X,gpt-image-2.5-flare-official",
		Group:   "default",
	}
	ch.SetOtherSettings(dto.ChannelOtherSettings{UpstreamCurrency: "CNY", PriceMarkupPercent: 0})
	require.NoError(t, model.DB.Create(ch).Error)

	res, err := probeChannelCostPrices(context.Background(), ch, false)
	require.NoError(t, err)
	assert.Equal(t, "api_pricing", res.Source)
	assert.Equal(t, 7, res.ProbedCount)

	assert.Equal(t, `tier("image", fixed(0.00274)) * image_count`, res.ProbedPrices["muse-image-2.0"].BillingExpr)
	assert.Equal(t, `tier("request", fixed(0.068493))`, res.ProbedPrices["mj-v8.2"].BillingExpr)
	assert.Equal(t, `(param("resolution") == "8192x8192" || (param("resolution") == nil && param("size") == "8192x8192") || param("resolution") == "8K" || (param("resolution") == nil && param("size") == "8K") || param("resolution") == "8k" || (param("resolution") == nil && param("size") == "8k") ? tier("8k", fixed(0.010959)) : tier("image", fixed(0.009589))) * image_count`, res.ProbedPrices["nano-banana-3"].BillingExpr)
	assert.Equal(t, `(param("resolution") == "2048x2048" || (param("resolution") == nil && param("size") == "2048x2048") || param("resolution") == "2K" || (param("resolution") == nil && param("size") == "2K") || param("resolution") == "2k" || (param("resolution") == nil && param("size") == "2k") ? tier("2k", fixed(0.023151)) : param("resolution") == "3072x3072" || (param("resolution") == nil && param("size") == "3072x3072") || param("resolution") == "3K" || (param("resolution") == nil && param("size") == "3K") || param("resolution") == "3k" || (param("resolution") == nil && param("size") == "3k") ? tier("3k", fixed(0.04274)) : tier("image", fixed(0.016027))) * image_count`, res.ProbedPrices["seedream-5.5-3K"].BillingExpr)

	// Quality-specific tier must precede resolution-only tier.
	gpt2Expr := res.ProbedPrices["gpt-image2"].BillingExpr
	assert.Contains(t, gpt2Expr, `param("quality") == "high" ? tier("4k-high", fixed(0.021918))`)
	assert.Contains(t, gpt2Expr, `param("quality") == "high" ? tier("1k-high", fixed(0.010959))`)
	assert.Contains(t, gpt2Expr, `tier("4k", fixed(0.016438))`)
	assert.Less(t, strings.Index(gpt2Expr, `"4k-high"`), strings.Index(gpt2Expr, `"4k",`), "4k-high must precede 4k")
	assert.True(t, strings.HasSuffix(gpt2Expr, ") * image_count"))

	mjXExpr := res.ProbedPrices["Midjourney-X"].BillingExpr
	assert.Contains(t, mjXExpr, `tier("v9-4k", fixed(0.061644))`)
	assert.True(t, strings.HasSuffix(mjXExpr, `tier("request", fixed(0.054795))`))
	assert.NotContains(t, mjXExpr, "image_count")

	officialExpr := res.ProbedPrices["gpt-image-2.5-flare-official"].BillingExpr
	assert.Equal(t, `tier("token", p * 3.219178 + c * 19.315068 + cr * 1.287671 + img * 5.150685)`, officialExpr)

	// Markup scales all nested fixed amounts and img token coefficients.
	markedOfficial, err := applyMarkupToCostPrice(res.ProbedPrices["gpt-image-2.5-flare-official"], 10)
	require.NoError(t, err)
	assert.Equal(t, `tier("token", p * 3.541096 + c * 21.246575 + cr * 1.416438 + img * 5.665754)`, markedOfficial)

	markedSeedream, err := applyMarkupToCostPrice(res.ProbedPrices["seedream-5.5-3K"], 20)
	require.NoError(t, err)
	assert.Contains(t, markedSeedream, `tier("2k", fixed(0.027781))`)
	assert.Contains(t, markedSeedream, `tier("3k", fixed(0.051288))`)
	assert.Contains(t, markedSeedream, `tier("image", fixed(0.019232))`)
	assert.NoError(t, billing_setting.SmokeTestExpr(markedSeedream))
}

func TestProbeChannelCostPricesMarketplaceFallback(t *testing.T) {
	origDB, origSQLite, origMaster := model.DB, common.SQLitePath, common.IsMasterNode
	origRedis, origMem := common.RedisEnabled, common.MemoryCacheEnabled
	origOpts := common.OptionMap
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
		common.OptionMap = origOpts
	})
	origRate := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7.0
	t.Cleanup(func() { operation_setting.USDExchangeRate = origRate })
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.Option{}, &model.Ability{}, &model.SystemTask{}))

	origRegistry := jsplugin.DefaultRegistry
	reg := jsplugin.NewRegistry()
	jsplugin.DefaultRegistry = reg
	t.Cleanup(func() { jsplugin.DefaultRegistry = origRegistry })

	_, err := reg.Register(`export const meta = {
  apiVersion: 1,
  key: "mkt-test",
  name: "Marketplace Test",
  version: "1.0.0",
  author: { name: "Test" },
  models: [
    "topaz-starlight2.6",
    "veo-req",
    "doubao-seedance-2-5-260628",
    "seedance-2.5 jm",
    "happywan",
    "wan3.0-video",
    "gemini-omni-1.2-flash",
    "seedance-2.6-flash OR-t",
    "seedream-5.5",
    "gpt-image-2.6-sunburst",
    "seed-audio-1.5",
    "seed-audio-1.5 OR",
    "seed-audio-1.0 OR"
  ],
  fetchMode: "per_task",
  protocols: ["openai_video"],
  usageSchema: {
    seconds: { type: "number", unit: "second", description: "Video unit price" },
    resolution: { enum: ["480p", "720p", "1080p", "2k", "4k"], description: "Resolution" },
  },
  usageProfiles: [
    { models: ["topaz-starlight2.6"], schema: { seconds: { type: "number", unit: "second", description: "Upscale unit price" } } },
    { models: ["veo-req", "seedance-2.6-flash OR-t"], schema: { count: { type: "number", unit: "count", description: "Video unit price" }, resolution: { enum: ["480p", "720p"], description: "Resolution" } } },
    { models: ["doubao-seedance-2-5-260628"], schema: { tokens: { type: "number", unit: "token", description: "Token unit price" }, resolution: { enum: ["480p", "720p", "1080p", "4k"], description: "Resolution" }, reference_video: { enum: ["no", "yes"], description: "Reference video" } }, examples: [{ label: "720p", facts: { tokens: 100000, resolution: "720p", reference_video: "no" } }] },
    { models: ["seedance-2.5 jm"], schema: { seconds: { type: "number", unit: "second", description: "Video unit price" }, resolution: { enum: ["480p", "720p", "1080p", "4k"], description: "Resolution" }, reference_video: { enum: ["no", "yes"], description: "Reference video" } } },
    { models: ["happywan"], schema: { seconds: { type: "number", unit: "second", description: "Video unit price" }, reference_seconds: { type: "number", unit: "second", description: "Ref video unit price" }, resolution: { enum: ["480p", "720p", "1080p"], description: "Resolution" } } },
    { models: ["seedream-5.5", "gpt-image-2.6-sunburst"], schema: { image_count: { type: "number", unit: "count", description: "Image unit price" }, resolution: { enum: ["1k", "2k", "4k"], description: "Resolution" } } },
    { models: ["seed-audio-1.5"], schema: { seconds: { type: "number", unit: "second", description: "Audio unit price" }, video_input: { enum: ["no", "yes"], description: "Video input" } } },
    { models: ["seed-audio-1.5 OR"], schema: { count: { type: "number", unit: "count", description: "Audio unit price" }, mode: { enum: ["audio_generation", "audio_separation", "video_dubbing", "video_translation_dubbing"], description: "Mode" } } },
    { models: ["seed-audio-1.0 OR"], schema: { count: { type: "number", unit: "count", description: "Audio unit price" } } }
  ]
};
export function buildSubmitRequest() { return { url: "https://example.invalid", method: "POST" }; }
export function parseSubmitResponse() { return { taskId: "1", taskData: {} }; }
export function extractUsage() { return { seconds: 5, resolution: "720p" }; }
export function buildQueryRequest() { return { url: "https://example.invalid", method: "GET" }; }
export function parseTaskResult() { return { status: "SUCCESS" }; }
export function listArtifacts() { return []; }
export function buildContentRequest() { return { url: "https://example.invalid", method: "GET" }; }
export const protocols = { openai_video: { decodeRequest: () => ({ kind: "submit", model: "wan3.0-video", requestBody: {} }), render: () => ({}) } };`, jsplugin.Options{Key: "mkt-test"})
	require.NoError(t, err)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/pricing":
			// Mimic Tack2AI /api/pricing: returns models without numeric prices.
			_, _ = w.Write([]byte(`{"data":[{"model_name":"wan3.0-video","billing_mode":"tiered_expr","quota_type":0}]}`))
		case "/api/marketplace":
			_, _ = w.Write([]byte(`{
				"group_ratio": {"default": 1},
				"data": [
					{"model_name":"topaz-starlight2.6","billing_mode":"per_second","quota_type":1,"model_price":0.2},
					{"model_name":"veo-req","billing_mode":"per_request","quota_type":1,"model_price":0.35},
					{"model_name":"doubao-seedance-2-5-260628","billing_mode":"tiered_expr","billing_expr":"(lower(u(\"resolution\")) == \"720p\" && u(\"video_count\") == 0 ? tier(\"volcengine/720p/without_video\", 56) : lower(u(\"resolution\")) == \"720p\" && u(\"video_count\") > 0 ? tier(\"volcengine/720p/with_video\", 35) : tier(\"volcengine_unpriced\", 0)) * u(\"completion_tokens\") / 1000000"},
					{"model_name":"seedance-2.5 jm","billing_mode":"tiered_expr","billing_expr":"(lower(u(\"resolution\")) == \"720p\" && u(\"video_count\") == 0 ? tier(\"video_ref_output/720p/without_video\", 0.35) : lower(u(\"resolution\")) == \"720p\" && u(\"video_count\") > 0 ? tier(\"video_ref_output/720p/with_video\", 0.42) : tier(\"video_ref_output_unpriced\", 0)) * u(\"output_video_seconds\")"},
					{"model_name":"HappyWan","billing_mode":"tiered_expr","billing_expr":"lower(u(\"resolution\")) == \"480p\" ? tier(\"video_input_output/480p\", (u(\"input_video_seconds\") + u(\"seconds\")) * 0.21) : lower(u(\"resolution\")) == \"720p\" ? tier(\"video_input_output/720p\", (u(\"input_video_seconds\") + u(\"seconds\")) * 0.42) : lower(u(\"resolution\")) == \"1080p\" ? tier(\"video_input_output/1080p\", (u(\"input_video_seconds\") + u(\"seconds\")) * 0.84) : tier(\"video_input_output_unpriced\", 0)"},
					{"model_name":"wan3.0-video","billing_mode":"tiered_expr","billing_expr":"lower(u(\"resolution\")) == \"480p\" ? tier(\"480p\", u(\"seconds\") * 0.14) : lower(u(\"resolution\")) == \"720p\" ? tier(\"720p\", u(\"seconds\") * 0.28) : tier(\"1080p\", u(\"seconds\") * 0.56)"},
					{"model_name":"gemini-omni-1.2-flash","billing_mode":"tiered_expr","billing_expr":"u(\"seconds\") == 10 ? tier(\"tier_1\", 0.70) : u(\"seconds\") == 15 ? tier(\"tier_2\", 1.40) : tier(\"tier_3\", 0)"},
					{"model_name":"seedance-2.6-flash OR-t","billing_mode":"tiered_expr","billing_expr":"lower(u(\"resolution\")) == \"480p\" ? tier(\"request/480p\", 1.4) : tier(\"request/720p\", 2.8)"},
					{"model_name":"seedream-5.5","billing_mode":"tiered_expr","billing_expr":"(param(\"size\") == \"1K\" ? tier(\"image/size=1K\", 0.14) : param(\"size\") == \"2K\" ? tier(\"image/size=2K\", 0.21) : tier(\"image_matrix_unpriced\", 0)) * min(max(param(\"n\") ?? 1.0, 1), 128) * 1000000"},
					{"model_name":"gpt-image-2.6-sunburst","billing_mode":"tiered_expr","billing_expr":"(param(\"size\") == \"1024x1024\" ? tier(\"image/size=1024x1024\", 0.07) : param(\"size\") == \"2048x2048\" ? tier(\"image/size=2048x2048\", 0.14) : param(\"size\") == \"3840x2160\" ? tier(\"image/size=3840x2160\", 0.21) : tier(\"image_matrix_unpriced\", 0)) * min(max(param(\"n\") ?? 1.0, 1), 128) * 1000000"},
					{"model_name":"seed-audio-1.5","billing_mode":"tiered_expr","billing_expr":"u(\"video_count\") > 0 ? tier(\"tier_1\", ceil(u(\"seconds\")) * 0.07) : tier(\"tier_2\", ceil(u(\"seconds\")) * 0.014)"},
					{"model_name":"seed-audio-1.5 OR","billing_mode":"tiered_expr","billing_expr":"u(\"mode\") == \"video_dubbing\" ? tier(\"audio/video_dubbing\", ceil(u(\"source_seconds\") / 60.0) * 0.7) : u(\"mode\") == \"audio_separation\" ? tier(\"audio/audio_separation\", ceil(u(\"source_seconds\") / 60.0) * 0.28) : tier(\"audio/audio_generation\", ceil(max(u(\"prompt_chars\"), 1.0) / 800.0) * 0.35)"},
					{"model_name":"seed-audio-1.0 OR","billing_mode":"tiered_expr","billing_expr":"tier(\"audio/audio_generation\", ceil(max(u(\"prompt_chars\"), 1.0) / 800.0) * 0.21)"}
				]
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	base := srv.URL
	ch := &model.Channel{
		Type:    constant.ChannelTypeTaskPlugin,
		Name:    "tack2ai-mkt-sync",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-mkt",
		BaseURL: &base,
		Models:  "topaz-starlight2.6,veo-req,doubao-seedance-2-5-260628,seedance-2.5 jm,happywan,wan3.0-video,gemini-omni-1.2-flash,seedance-2.6-flash OR-t,seedream-5.5,gpt-image-2.6-sunburst,seed-audio-1.5,seed-audio-1.5 OR,seed-audio-1.0 OR",
		Group:   "default",
	}
	ch.SetSetting(dto.ChannelSettings{TaskPluginKey: "mkt-test"})
	ch.SetOtherSettings(dto.ChannelOtherSettings{
		UpstreamCurrency:     "CNY",
		PriceAutoSyncEnabled: true,
		PriceMarkupPercent:   45,
	})
	require.NoError(t, model.DB.Create(ch).Error)

	res, err := probeChannelCostPrices(context.Background(), ch, false)
	require.NoError(t, err)
	assert.Equal(t, "api_marketplace", res.Source)
	assert.Equal(t, 13, res.ProbedCount)
	assert.Equal(t, `tier("request", u("count") * 0.05)`, res.ProbedPrices["veo-req"].BillingExpr)
	assert.Equal(t, `u("resolution") == "480p" ? tier("480p", u("seconds") * 0.03 + u("reference_seconds") * 0.03) : u("resolution") == "720p" ? tier("720p", u("seconds") * 0.06 + u("reference_seconds") * 0.06) : tier("1080p", u("seconds") * 0.12 + u("reference_seconds") * 0.12)`, res.ProbedPrices["happywan"].BillingExpr)
	assert.Equal(t, `u("resolution") == "480p" ? tier("480p", u("seconds") * 0.02) : u("resolution") == "720p" ? tier("720p", u("seconds") * 0.04) : tier("1080p", u("seconds") * 0.08)`, res.ProbedPrices["wan3.0-video"].BillingExpr)
	assert.Equal(t, `u("reference_video") == "yes" ? tier("720p_ref", u("tokens") * 5 / 1000000) : tier("720p", u("tokens") * 8 / 1000000)`, res.ProbedPrices["doubao-seedance-2-5-260628"].BillingExpr)
	assert.Equal(t, `u("resolution") == "4k" ? tier("4k", u("image_count") * 0.03) : u("resolution") == "2k" ? tier("2k", u("image_count") * 0.02) : tier("1k", u("image_count") * 0.01)`, res.ProbedPrices["gpt-image-2.6-sunburst"].BillingExpr)
	assert.Equal(t, `u("video_input") == "yes" ? tier("video_dubbing", u("seconds") * 0.01) : tier("audio_generation", u("seconds") * 0.002)`, res.ProbedPrices["seed-audio-1.5"].BillingExpr)
	assert.Equal(t, `u("mode") == "video_dubbing" ? tier("video_dubbing", u("count") * 0.1) : u("mode") == "audio_separation" ? tier("audio_separation", u("count") * 0.04) : tier("audio_generation", u("count") * 0.05)`, res.ProbedPrices["seed-audio-1.5 OR"].BillingExpr)

	refreshed, err := model.GetChannelById(ch.Id, true)
	require.NoError(t, err)
	syncRes, err := syncChannelSellingPrices(context.Background(), refreshed.Id)
	require.NoError(t, err)
	assert.Len(t, syncRes.UpdatedModels, 13)
	assert.Empty(t, syncRes.Errors)

	veoSell, ok := billing_setting.GetPluginBillingExpr("mkt-test", "veo-req")
	require.True(t, ok)
	assert.Equal(t, `tier("request", u("count") * 0.0725)`, veoSell)

	var catalog atomic.Value
	catalog.Store(`{"has_more":true,"data":[{"model_name":"veo-req","quota_type":1,"model_price":0.35}]}`)
	next := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/marketplace" {
			_, _ = w.Write([]byte(catalog.Load().(string)))
			return
		}
		http.NotFound(w, r)
	}))
	defer next.Close()
	require.NoError(t, model.DB.Model(ch).Updates(map[string]any{"base_url": next.URL, "models": "topaz-starlight2.6,happywan"}).Error)
	syncRes, err = runScheduledChannelPriceSync(t.Context(), nil)
	require.NoError(t, err)
	assert.NotEmpty(t, syncRes.Errors)
	assert.Empty(t, syncRes.ModelChanges)
	catalog.Store(`{"data":[{"model_name":"veo-req","billing_mode":"per_request","quota_type":1,"model_price":0.42},{"model_name":"HappyWan"},{"model_name":"not-declared","quota_type":1,"model_price":0.4}]}`)
	syncRes, err = runScheduledChannelPriceSync(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, syncRes.Errors)
	assert.Equal(t, []channelModelChange{{ChannelID: ch.Id, Added: []string{"veo-req"}, Removed: []string{"topaz-starlight2.6"}}}, syncRes.ModelChanges)
	assert.ElementsMatch(t, []string{"happywan", "veo-req"}, model.GetGroupEnabledModels("default"))
	veoSell, ok = billing_setting.GetPluginBillingExpr("mkt-test", "veo-req")
	require.True(t, ok)
	assert.Equal(t, `tier("request", u("count") * 0.087)`, veoSell)
}

func TestChannelPriceMaintenanceTkeAPIMarketplace(t *testing.T) {
	setupSub2APIBalanceTest(t)
	prevRate := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7.0
	t.Cleanup(func() { operation_setting.USDExchangeRate = prevRate })

	const pluginSrc = `export const meta = {
		apiVersion: 1, key: "tke-test", name: "TKE Test", version: "1.0.0", author: { name: "Test" },
		models: ["doubao-seedance-2-6-261215", "kling-4.0", "happywan", "artsdance-tx-2-5-260901", "MiniMax-H3", "doubao-seed-audio-1-5-261128", "seed-audio-1.0", "doubao-seedream-5-5-261028", "hy-image-v3.5-preview", "MJ-niji_8"],
		fetchMode: "per_task", protocols: ["openai_video"],
		usageSchema: { seconds: { type: "number", unit: "second" }, resolution: { enum: ["480p", "720p", "768p", "1080p", "2k", "4k"] } },
		usageProfiles: [
			{ models: ["doubao-seedance-2-6-261215"], schema: { tokens: { type: "number", unit: "token" }, resolution: { enum: ["480p", "720p", "1080p", "4k"] }, video_input: { enum: ["none", "video"] } }, examples: [{ label: "720p", facts: { tokens: 1000, resolution: "720p", video_input: "none" } }] },
			{ models: ["kling-4.0"], schema: { seconds: { type: "number", unit: "second" }, resolution: { enum: ["720p", "1080p"] }, video_input: { enum: ["none", "video"] } } },
			{ models: ["happywan", "artsdance-tx-2-5-260901"], schema: { seconds: { type: "number", unit: "second" }, reference_seconds: { type: "number", unit: "second" }, resolution: { enum: ["480p", "720p", "1080p", "2k", "4k"] }, video_input: { enum: ["none", "video"] } } },
			{ models: ["doubao-seed-audio-1-5-261128"], schema: { seconds: { type: "number", unit: "second" }, mode: { enum: ["text", "separate", "dubbing", "video_ref"] } } },
			{ models: ["seed-audio-1.0"], schema: { seconds: { type: "number", unit: "second" } } },
			{ models: ["doubao-seedream-5-5-261028"], schema: { image_count: { type: "number", unit: "count" }, resolution: { enum: ["1k", "1.5k", "2k"] } } },
			{ models: ["hy-image-v3.5-preview"], schema: { image_count: { type: "number", unit: "count" }, resolution: { enum: ["1k", "2k", "4k"] } } },
			{ models: ["MJ-niji_8"], schema: { count: { type: "number", unit: "count" }, resolution: { enum: ["1k", "2k"] } } }
		]
	};
	export function buildSubmitRequest() { return { url: "https://example.com", method: "POST" }; }
	export function parseSubmitResponse() { return { taskId: "1" }; }
	export function extractUsage() { return { seconds: 1, resolution: "720p" }; }
	export function buildQueryRequest() { return { url: "https://example.com", method: "GET" }; }
	export function parseTaskResult() { return { status: "SUCCESS" }; }
	export function listArtifacts() { return []; }
	export function buildContentRequest() { return { url: "https://example.com", method: "GET" }; }
	export const protocols = { openai_video: { decodeRequest: function() { return { kind: "submit", model: "kling-4.0", action: "text_to_video", requestBody: {} }; }, render: function() { return {}; } } };`

	plugin, err := jsplugin.CompilePlugin(pluginSrc, jsplugin.Options{Key: "tke-test"})
	require.NoError(t, err)
	prevMap := jsplugin.DefaultRegistry.OverridePlugins()
	prevSlice := make([]*jsplugin.LoadedPlugin, 0, len(prevMap))
	for _, p := range prevMap {
		prevSlice = append(prevSlice, p)
	}
	nextSlice := append(append([]*jsplugin.LoadedPlugin{}, prevSlice...), plugin)
	require.NoError(t, jsplugin.DefaultRegistry.ReplaceOverrides(nextSlice))
	t.Cleanup(func() { _ = jsplugin.DefaultRegistry.ReplaceOverrides(prevSlice) })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/marketplace/public" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"models":[
				{"model_id":"doubao-seedance-2-6-261215","global_discount":0.7,"global_discount_enabled":1,"billing":{"billing_type":"tokens","billing_rule":"seedance2.0","extended_config":"{\"resolution_rates\":{\"720p\":{\"with_video\":40,\"without_video\":70},\"1080p\":{\"with_video\":50,\"without_video\":80}}}"}},
				{"model_id":"kling-4.0","global_discount":0.7,"global_discount_enabled":1,"billing":{"billing_type":"duration","billing_rule":"kling4_video","extended_config":"{\"resolution_rates\":{\"720p\":{\"no_input\":1.0,\"with_input\":0.6},\"1080p\":{\"no_input\":1.5,\"with_input\":0.9}}}"}},
				{"model_id":"happywan","global_discount":1.0,"global_discount_enabled":1,"billing":{"billing_type":"duration","billing_rule":"video_seconds_io","pricing_tiers":"[{\"enabled\":true,\"resolution\":\"720P\",\"rate\":0.7,\"input_rate\":0.7}]"}},
				{"model_id":"artsdance-tx-2-5-260901","global_discount":1.0,"global_discount_enabled":1,"billing":{"billing_type":"duration","billing_rule":"video_seconds_ref","pricing_tiers":"[{\"enabled\":true,\"resolution\":\"720p\",\"rate_no_ref\":1.4,\"rate_ref\":0.7}]"}},
				{"model_id":"MiniMax-H3","global_discount":1.0,"global_discount_enabled":1,"billing":{"billing_type":"duration","billing_rule":"minimax_h3","pricing_tiers":"[{\"enabled\":true,\"resolution\":\"768p\",\"rate\":0.7}]"}},
				{"model_id":"doubao-seed-audio-1-5-261128","global_discount":1.0,"global_discount_enabled":1,"billing":{"billing_type":"duration","billing_rule":"volc_audio_gen","extended_config":"{\"duration_unit\":\"minute\",\"price_table\":{\"separate\":0.42,\"text\":0.84,\"dubbing\":4.2,\"ref_video\":6.3}}"}},
				{"model_id":"seed-audio-1.0","global_discount":0.7,"global_discount_enabled":1,"billing":{"billing_type":"duration","billing_rule":"standard","duration_rate":0.02}},
				{"model_id":"doubao-seedream-5-5-261028","global_discount":1.0,"global_discount_enabled":1,"billing":{"billing_type":"requests","billing_rule":"volc_seedream_pro","pricing_tiers":"[{\"enabled\":true,\"max_pixels_wan\":261,\"rate\":0.14},{\"enabled\":true,\"max_pixels_wan\":463,\"rate\":0.28}]"}},
				{"model_id":"hy-image-v3.5-preview","global_discount":1.0,"global_discount_enabled":1,"billing":{"billing_type":"requests","billing_rule":"per_image","fixed_rate":0.14}},
				{"model_id":"MJ-niji_8","global_discount":1.0,"global_discount_enabled":1,"billing":{"billing_type":"requests","billing_rule":"image_resolution","pricing_tiers":"[{\"enabled\":true,\"resolution\":\"1k\",\"rate\":0.28},{\"enabled\":true,\"resolution\":\"2K\",\"rate\":0.42}]"}},
				{"model_id":"deepseek-v4.1-flash-1214","global_discount":0.5,"global_discount_enabled":1,"billing":{"billing_type":"tokens","billing_rule":"standard","prompt_rate":2.8,"completion_rate":11.2,"cached_rate":0.28}},
				{"model_id":"gpt-6.2-sol","global_discount":0.7,"global_discount_enabled":1,"billing":{"billing_type":"tokens","billing_rule":"gpt_chat","pricing_tiers":"[{\"enabled\":true,\"max_prompt_tokens\":272,\"prompt_rate\":10,\"completion_rate\":50,\"cached_rate\":1},{\"enabled\":true,\"max_prompt_tokens\":1000,\"prompt_rate\":20,\"completion_rate\":100,\"cached_rate\":2}]"}},
				{"model_id":"seed-tts-2.0","global_discount":0.7,"global_discount_enabled":1,"billing":{"billing_type":"requests","billing_rule":"characters","fixed_rate":3.0}}
			]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	base := srv.URL

	// Type-61 task plugin channel
	chPlugin := &model.Channel{
		Type:    constant.ChannelTypeTaskPlugin,
		Name:    "kemei-plugin-probe",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-km",
		BaseURL: &base,
		Models:  "doubao-seedance-2-6-261215,kling-4.0,happywan,artsdance-tx-2-5-260901,MiniMax-H3,doubao-seed-audio-1-5-261128,seed-audio-1.0,doubao-seedream-5-5-261028,hy-image-v3.5-preview,MJ-niji_8",
		Group:   "default",
	}
	chPlugin.SetSetting(dto.ChannelSettings{TaskPluginKey: "tke-test"})
	require.NoError(t, model.DB.Create(chPlugin).Error)

	res, err := probeChannelCostPrices(context.Background(), chPlugin, false)
	require.NoError(t, err)
	assert.Equal(t, "tkeapi_marketplace", res.Source)
	assert.Equal(t, 10, res.ProbedCount)
	reloadedPlugin, err := model.GetChannelById(chPlugin.Id, true)
	require.NoError(t, err)
	assert.Equal(t, "CNY", reloadedPlugin.GetOtherSettings().UpstreamCurrency)
	assert.Contains(t, res.ProbedPrices["doubao-seedance-2-6-261215"].BillingExpr, `u("tokens") * 7 / 1000000`)
	assert.Contains(t, res.ProbedPrices["kling-4.0"].BillingExpr, `u("seconds") * 0.1`)
	assert.Contains(t, res.ProbedPrices["happywan"].BillingExpr, `(u("seconds") + u("reference_seconds")) * 0.1`)
	assert.Contains(t, res.ProbedPrices["artsdance-tx-2-5-260901"].BillingExpr, `(u("seconds") + u("reference_seconds")) * 0.1`)
	assert.Equal(t, `tier("base", u("seconds") * 0.1)`, res.ProbedPrices["MiniMax-H3"].BillingExpr)
	assert.Contains(t, res.ProbedPrices["doubao-seed-audio-1-5-261128"].BillingExpr, `u("mode") == "separate"`)
	assert.Equal(t, `tier("seconds", u("seconds") * 0.002)`, res.ProbedPrices["seed-audio-1.0"].BillingExpr)
	assert.Equal(t, `u("resolution") == "2k" ? tier("2k", u("image_count") * 0.04) : tier("base", u("image_count") * 0.02)`, res.ProbedPrices["doubao-seedream-5-5-261028"].BillingExpr)
	assert.Equal(t, `tier("base", u("image_count") * 0.02)`, res.ProbedPrices["hy-image-v3.5-preview"].BillingExpr)
	assert.Equal(t, `u("resolution") == "2k" ? tier("2k", u("count") * 0.06) : tier("1k", u("count") * 0.04)`, res.ProbedPrices["MJ-niji_8"].BillingExpr)

	// Type-60 ordinary text/TTS channel
	chText := &model.Channel{
		Type:    constant.ChannelTypeNewAPI,
		Name:    "kemei-text-probe",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-km",
		BaseURL: &base,
		Models:  "deepseek-v4.1-flash-1214,gpt-6.2-sol,seed-tts-2.0",
		Group:   "default",
	}
	require.NoError(t, model.DB.Create(chText).Error)

	resText, err := probeChannelCostPrices(context.Background(), chText, false)
	require.NoError(t, err)
	assert.Equal(t, "tkeapi_marketplace", resText.Source)
	assert.Equal(t, 3, resText.ProbedCount)
	reloadedText, err := model.GetChannelById(chText.Id, true)
	require.NoError(t, err)
	assert.Equal(t, "CNY", reloadedText.GetOtherSettings().UpstreamCurrency)
	assert.InDelta(t, 0.2, resText.ProbedPrices["deepseek-v4.1-flash-1214"].InputPerM, 1e-6)
	assert.InDelta(t, 0.8, resText.ProbedPrices["deepseek-v4.1-flash-1214"].OutputPerM, 1e-6)
	assert.Contains(t, resText.ProbedPrices["gpt-6.2-sol"].BillingExpr, "len <= 272000")
	assert.InDelta(t, 30.0, resText.ProbedPrices["seed-tts-2.0"].InputPerM, 1e-6)
}
