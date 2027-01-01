package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/config"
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
	previousRoutes := billing_setting.GetChannelBillingExprCopy()
	t.Cleanup(func() {
		raw, err := common.Marshal(previousRoutes)
		require.NoError(t, err)
		require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"billing_setting.channel_billing_expr": string(raw)}))
	})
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
	secondary, ok := billing_setting.GetChannelBillingExpr(chLow.Id, "model-a")
	require.True(t, ok)
	assert.Equal(t, `tier("standard", p * 1 + c * 2)`, secondary)
}

func readListing(t *testing.T, id int, name string) modelListing {
	t.Helper()
	var response struct {
		Success bool
		Data    []modelListing
	}
	recorder := modelManagementRequest(t, GetModelListings, http.MethodGet, "/api/option/model_listings", nil, &response)
	require.True(t, response.Success, recorder.Body.String())
	for _, row := range response.Data {
		if row.ChannelID == id && row.ModelName == name {
			return row
		}
	}
	t.Fatalf("missing listing for channel %d model %s", id, name)
	return modelListing{}
}

func changeListing(t *testing.T, row modelListing, action, price string, success bool) {
	t.Helper()
	var response struct{ Success bool }
	recorder := modelManagementRequest(t, UpdateModelListing, http.MethodPatch, "/api/option/model_listings", listingChange{
		ChannelID: row.ChannelID, ModelName: row.ModelName, Version: row.Version, Action: action, BillingExpr: price,
	}, &response)
	require.Equal(t, success, response.Success, recorder.Body.String())
}

func changeListingMarkup(t *testing.T, row modelListing, percent float64, success bool) {
	t.Helper()
	var response struct{ Success bool }
	recorder := modelManagementRequest(t, UpdateModelListing, http.MethodPatch, "/api/option/model_listings", listingChange{
		ChannelID: row.ChannelID, ModelName: row.ModelName, Version: row.Version, Action: "set_markup", MarkupPercent: &percent,
	}, &response)
	require.Equal(t, success, response.Success, recorder.Body.String())
}

func batchListingMarkup(t *testing.T, method string, change listingChange, success bool) []modelListing {
	t.Helper()
	path := "/api/option/model_listings/batch"
	if method == http.MethodPost {
		path += "/preview"
	}
	var response struct {
		Success bool
		Data    []modelListing
	}
	recorder := modelManagementRequest(t, BatchModelListings, method, path, change, &response)
	require.Equal(t, success, response.Success, recorder.Body.String())
	return response.Data
}

func TestModelListingBatchMarkup(t *testing.T) {
	for _, dialect := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.kind, func(t *testing.T) {
			if dialect.env != "" && os.Getenv(dialect.env) == "" {
				t.Skip("set " + dialect.env + " to run this database")
			}
			db := modelManagementDB(t, dialect.kind, os.Getenv(dialect.env))
			require.NoError(t, db.AutoMigrate(&model.SystemTask{}))
			previous, err := common.Marshal(billing_setting.GetChannelBillingExprCopy())
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"billing_setting.channel_billing_expr": string(previous)}))
			})
			const shared = "markup-shared"
			const other = "markup-fixed"
			var ids []int
			for i, pct := range []float64{60, 20, 35} {
				ch := &model.Channel{Type: constant.ChannelTypeOpenAI, Name: "rates", Models: shared, Key: "test", Group: "default"}
				settings := dto.ChannelOtherSettings{PriceAutoSyncEnabled: true, PriceMarkupPercent: pct,
					ProbedCostPrices: map[string]dto.ChannelProbedCostPrice{shared: {InputPerM: float64(i + 1), OutputPerM: 4}},
				}
				if i == 0 {
					ch.Models += "," + other + ",no-cost,locked"
					settings.ProbedCostPrices[other] = dto.ChannelProbedCostPrice{InputPerM: 4, OutputPerM: 8}
					settings.ProbedCostPrices["locked"] = dto.ChannelProbedCostPrice{InputPerM: 1, OutputPerM: 2}
					settings.PriceLockedModels = []string{"locked"}
					settings.ListingPriceOverrides = map[string]string{other: `tier("manual", p * 7 + c * 9)`}
					settings.UpstreamModelUpdateLastDetectedModels = []string{"pending"}
					settings.ProbedCostPrices["pending"] = dto.ChannelProbedCostPrice{InputPerM: 1, OutputPerM: 2}
				}
				ch.SetOtherSettings(settings)
				require.NoError(t, ch.Insert())
				ids = append(ids, ch.Id)
			}
			_, err = syncChannelSellingPrices(t.Context(), 0)
			require.NoError(t, err)
			target := func(index int, name string) listingTarget {
				row := readListing(t, ids[index], name)
				return listingTarget{ChannelID: row.ChannelID, ModelName: name, Version: row.Version}
			}
			original := target(0, shared)
			legacy := target(0, other)
			untouched := target(2, shared)
			require.True(t, readListing(t, ids[0], other).CustomPrice)
			markup := 12.5
			change := listingChange{Action: "set_markup", MarkupPercent: &markup, Items: []listingTarget{target(1, shared), legacy, original}}
			proposed := batchListingMarkup(t, http.MethodPost, change, true)
			require.Len(t, proposed, 3)
			for i, want := range []string{`tier("standard", p * 2.25 + c * 4.5)`, `tier("standard", p * 4.5 + c * 9)`, `tier("standard", p * 1.125 + c * 4.5)`} {
				assert.Equal(t, want, proposed[i].SellingExpr)
				assert.Equal(t, change.Items[i].ChannelID, proposed[i].ChannelID)
				assert.False(t, proposed[i].CustomPrice)
			}
			assert.Equal(t, original, target(0, shared))
			assert.Equal(t, legacy, target(0, other))
			for _, bad := range []listingTarget{original, target(0, "no-cost"), target(0, "locked"), target(0, "pending"), {ChannelID: ids[1], ModelName: shared, Version: "outdated"}} {
				invalid := change
				invalid.Items = []listingTarget{original, bad}
				batchListingMarkup(t, http.MethodPatch, invalid, false)
				assert.Equal(t, original, target(0, shared))
			}
			for _, invalid := range []listingChange{
				{Action: "set_markup", Items: change.Items},
				{Action: "set_markup", MarkupPercent: &markup},
				{Action: "reset_markup", MarkupPercent: &markup, Items: change.Items},
				{Action: "delist", Items: change.Items},
			} {
				batchListingMarkup(t, http.MethodPatch, invalid, false)
			}
			batchListingMarkup(t, http.MethodPatch, change, true)
			_, err = syncChannelSellingPrices(t.Context(), 0)
			require.NoError(t, err)
			for _, item := range proposed {
				row := readListing(t, item.ChannelID, item.ModelName)
				assert.Equal(t, item.SellingExpr, row.SellingExpr)
				assert.True(t, row.CustomMarkup)
				assert.False(t, row.CustomPrice)
			}
			assert.Equal(t, untouched, target(2, shared))
			batchListingMarkup(t, http.MethodPatch, change, false)
			reset := listingChange{Action: "reset_markup", Items: []listingTarget{target(0, other), target(1, shared)}}
			preview := batchListingMarkup(t, http.MethodPost, reset, true)
			require.Len(t, preview, 2)
			assert.Equal(t, 60., preview[0].MarkupPercent)
			assert.Equal(t, 20., preview[1].MarkupPercent)
			batchListingMarkup(t, http.MethodPatch, reset, true)
			for _, row := range preview {
				actual := readListing(t, row.ChannelID, row.ModelName)
				assert.False(t, actual.CustomMarkup)
				assert.Equal(t, row.SellingExpr, actual.SellingExpr)
			}
			assert.Equal(t, `tier("standard", p * 6.4 + c * 12.8)`, readListing(t, ids[0], other).SellingExpr)
			assert.Equal(t, `tier("standard", p * 2.4 + c * 4.8)`, readListing(t, ids[1], shared).SellingExpr)
			assert.Equal(t, proposed[2].SellingExpr, readListing(t, ids[0], shared).SellingExpr)
			assert.Equal(t, untouched, target(2, shared))
		})
	}
}

func TestModelListingSharedPrices(t *testing.T) {
	for _, dialect := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.kind, func(t *testing.T) {
			if dialect.env != "" && os.Getenv(dialect.env) == "" {
				t.Skip("set " + dialect.env + " to run this database")
			}
			db := modelManagementDB(t, dialect.kind, os.Getenv(dialect.env))
			require.NoError(t, db.AutoMigrate(&model.SystemTask{}))
			previous, err := common.Marshal(billing_setting.GetChannelBillingExprCopy())
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"billing_setting.channel_billing_expr": string(previous)}))
			})
			const name = "dual-route"
			ids := []int{}
			for i := range 2 {
				channel := &model.Channel{Type: constant.ChannelTypeOpenAI, Name: "dual", Key: "test", Models: name, Group: "default"}
				channel.SetOtherSettings(dto.ChannelOtherSettings{PriceAutoSyncEnabled: true, ProbedCostPrices: map[string]dto.ChannelProbedCostPrice{name: {InputPerM: float64(i + 1), OutputPerM: 4}}})
				require.NoError(t, channel.Insert())
				ids = append(ids, channel.Id)
			}
			_, err = syncChannelSellingPrices(t.Context(), 0)
			require.NoError(t, err)
			primary := readListing(t, ids[0], name)
			second := readListing(t, ids[1], name)
			const special = `tier("standard", p * 3 + c * 6)`
			changeListing(t, second, "set_price", special, false)
			changeListingMarkup(t, second, 50, true)
			assert.Equal(t, special, readListing(t, ids[1], name).SellingExpr)
			assert.Equal(t, primary.SellingExpr, readListing(t, ids[0], name).SellingExpr)
			_, err = syncChannelSellingPrices(t.Context(), 0)
			require.NoError(t, err)
			assert.Equal(t, special, readListing(t, ids[1], name).SellingExpr)
			changeListing(t, primary, "delist", "", true)
			assert.Equal(t, []string{name}, model.GetGroupEnabledModels("default"))
			expr, ok := billing_setting.GetBillingExpr(name)
			require.True(t, ok)
			assert.Equal(t, special, expr)
			changeListing(t, readListing(t, ids[1], name), "delist", "", true)
			assert.Empty(t, model.GetGroupEnabledModels("default"))
		})
	}
}

func TestModelListingCostMarkup(t *testing.T) {
	for _, dialect := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.kind, func(t *testing.T) {
			if dialect.env != "" && os.Getenv(dialect.env) == "" {
				t.Skip("set " + dialect.env + " to run this database")
			}
			db := modelManagementDB(t, dialect.kind, os.Getenv(dialect.env))
			require.NoError(t, db.AutoMigrate(&model.SystemTask{}))
			previous, err := common.Marshal(billing_setting.GetChannelBillingExprCopy())
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"billing_setting.channel_billing_expr": string(previous)}))
			})
			const name = "rate-test"
			var price atomic.Value
			price.Store(`{"data":[{"model_name":"rate-test","model_ratio":1,"completion_ratio":2}]}`)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/models":
					_, _ = w.Write([]byte(`{"data":[{"id":"kept"},{"id":"rate-test"}]}`))
				case "/api/pricing":
					_, _ = w.Write([]byte(price.Load().(string)))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			ch := &model.Channel{Type: constant.ChannelTypeNewAPI, Name: "rates", Models: "kept", Key: "test", BaseURL: &server.URL, Group: "default"}
			ch.SetOtherSettings(dto.ChannelOtherSettings{PriceAutoSyncEnabled: true, PriceMarkupPercent: 60})
			require.NoError(t, ch.Insert())
			_, err = runScheduledChannelPriceSync(t.Context(), nil)
			require.NoError(t, err)
			pending := readListing(t, ch.Id, name)
			require.Equal(t, "pending", pending.Status)
			assert.Equal(t, `tier("standard", p * 3.2 + c * 6.4)`, pending.SellingExpr)
			assert.Equal(t, 60., pending.ChannelMarkupPercent)
			changeListing(t, pending, "set_price", `tier("custom",p * 2)`, false)
			changeListing(t, pending, "list", `tier("custom",p * 2)`, false)
			var response struct {
				Success bool
				Data    modelListing
			}
			const endpoint = "/api/option/model_listings"
			pct := 12.5
			change := listingChange{ChannelID: ch.Id, ModelName: name, Version: pending.Version, MarkupPercent: &pct}
			rec := modelManagementRequest(t, PreviewModelListing, http.MethodPost, endpoint+"/preview", change, &response)
			require.True(t, response.Success, rec.Body.String())
			assert.Equal(t, `tier("standard", p * 2.25 + c * 4.5)`, response.Data.SellingExpr)
			assert.Equal(t, pending.Version, readListing(t, ch.Id, name).Version)
			change.Action = "set_markup"
			for _, bad := range []float64{-100, 10001} {
				pct = bad
				modelManagementRequest(t, UpdateModelListing, http.MethodPatch, endpoint, change, &response)
				assert.False(t, response.Success)
			}
			pct = 0
			rec = modelManagementRequest(t, UpdateModelListing, http.MethodPatch, endpoint, change, &response)
			require.True(t, response.Success, rec.Body.String())
			zero := readListing(t, ch.Id, name)
			assert.True(t, zero.CustomMarkup)
			assert.Equal(t, zero.CostExpr, zero.SellingExpr)
			assert.NotContains(t, model.GetGroupEnabledModels("default"), name)
			changeListing(t, zero, "reset_markup", "", true)
			restored := readListing(t, ch.Id, name)
			assert.Equal(t, pending.SellingExpr, restored.SellingExpr)
			assert.False(t, restored.CustomMarkup)

			// An intervening probe invalidates both the preview and the approval.
			price.Store(`{"data":[{"model_name":"rate-test","model_ratio":2,"completion_ratio":2}]}`)
			_, err = runScheduledChannelPriceSync(t.Context(), nil)
			require.NoError(t, err)
			change.Action = "list"
			pct = 12.5
			modelManagementRequest(t, UpdateModelListing, http.MethodPatch, endpoint, change, &response)
			require.False(t, response.Success)
			change.Version = readListing(t, ch.Id, name).Version
			rec = modelManagementRequest(t, UpdateModelListing, http.MethodPatch, endpoint, change, &response)
			require.True(t, response.Success, rec.Body.String())
			listed := readListing(t, ch.Id, name)
			require.Equal(t, "listed", listed.Status)
			assert.True(t, listed.CustomMarkup)
			assert.False(t, listed.CustomPrice)
			assert.Equal(t, `tier("standard", p * 4.5 + c * 9)`, listed.SellingExpr)
			price.Store(`{"data":[{"model_name":"rate-test","model_ratio":4,"completion_ratio":2}]}`)
			_, err = runScheduledChannelPriceSync(t.Context(), nil)
			require.NoError(t, err)
			listed = readListing(t, ch.Id, name)
			assert.Equal(t, `tier("standard", p * 9 + c * 18)`, listed.SellingExpr)
			refreshed, err := model.GetChannelById(ch.Id, true)
			require.NoError(t, err)
			maintenance, err := buildChannelPriceMaintenanceResponse(refreshed)
			require.NoError(t, err)
			var shown *channelPriceMaintenanceModelRow
			for _, route := range maintenance["models"].([]channelPriceMaintenanceModelRow) {
				if route.ModelName == name {
					shown = &route
				}
			}
			require.NotNil(t, shown)
			require.NotNil(t, shown.MarkupOverride)
			assert.Equal(t, 12.5, *shown.MarkupOverride)
			assert.Equal(t, listed.SellingExpr, shown.SellingExpr)
			changeListing(t, listed, "reset_markup", "", true)
			assert.Equal(t, `tier("standard", p * 12.8 + c * 25.6)`, readListing(t, ch.Id, name).SellingExpr)
		})
	}
}

func TestModelListingSeedanceCompositeQuote(t *testing.T) {
	db := modelManagementDB(t, "sqlite", "")
	require.NoError(t, db.AutoMigrate(&model.SystemTask{}))
	previousRegistry, previousRate := jsplugin.DefaultRegistry, operation_setting.USDExchangeRate
	jsplugin.DefaultRegistry = jsplugin.NewRegistry()
	operation_setting.USDExchangeRate = 7
	t.Cleanup(func() { jsplugin.DefaultRegistry, operation_setting.USDExchangeRate = previousRegistry, previousRate })
	const pluginKey = "yuxibox-video"
	const name = "seedance-2.6-flash"
	source, err := os.ReadFile("../plugins/suppliers/yuxibox-video/plugin.js")
	require.NoError(t, err)
	_, err = jsplugin.DefaultRegistry.Register(string(source), jsplugin.Options{Key: pluginKey})
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/pricing" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"group_ratio":{"default":1},"data":[{"model_name":"seedance-2.6-flash","billing_mode":"tiered_expr","billing_expr":"tier(\"base\", u(\"reference_seconds\") * 0.13 + u(\"video_count\") * 3.8)"}]}`))
	}))
	defer server.Close()
	ch := &model.Channel{Type: constant.ChannelTypeTaskPlugin, Name: "YuxiBox · 视频", Key: "test", BaseURL: &server.URL, Group: "default", Status: common.ChannelStatusEnabled}
	ch.SetSetting(dto.ChannelSettings{TaskPluginKey: pluginKey})
	ch.SetOtherSettings(dto.ChannelOtherSettings{PriceAutoSyncEnabled: true, PriceMarkupPercent: 60, UpstreamCurrency: "CNY", UpstreamModelUpdateLastDetectedModels: []string{name}, ListingUpstreamQuotes: map[string]string{name: "prior incompatible quote"}})
	require.NoError(t, ch.Insert())
	_, err = probeChannelCostPrices(t.Context(), ch, false)
	require.NoError(t, err)
	pending := readListing(t, ch.Id, name)
	require.Equal(t, "pending", pending.Status)
	assert.Empty(t, pending.UpstreamQuote)
	require.True(t, pending.Priced)
	for _, tc := range []struct {
		expr         string
		seconds, cny float64
	}{
		{pending.CostExpr, 0, 3.8}, {pending.CostExpr, 5, 4.45},
		{pending.SellingExpr, 0, 6.08}, {pending.SellingExpr, 5, 7.12},
	} {
		usd, _, err := billingexpr.RunExprWithRequest(tc.expr, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: map[string]any{"count": 1., "reference_seconds": tc.seconds}})
		require.NoError(t, err)
		assert.InDelta(t, tc.cny, usd*7, 1e-9)
	}
	assert.NotContains(t, model.GetGroupEnabledModels("default"), name)
	changeListing(t, pending, "list", "", true)
	expr, ok := billing_setting.GetPluginBillingExpr(pluginKey, name)
	require.True(t, ok)
	assert.Equal(t, pending.SellingExpr, expr)
	assert.Contains(t, model.GetGroupEnabledModels("default"), name)

	listed := readListing(t, ch.Id, name)
	percent := 10.
	change := listingChange{Action: "set_markup", MarkupPercent: &percent, Items: []listingTarget{{ChannelID: ch.Id, ModelName: name, Version: listed.Version}}}
	preview := batchListingMarkup(t, http.MethodPost, change, true)
	require.Len(t, preview, 1)
	batchListingMarkup(t, http.MethodPatch, change, true)
	listed = readListing(t, ch.Id, name)
	require.Equal(t, preview[0].SellingExpr, listed.SellingExpr)
	usd, _, err := billingexpr.RunExprWithRequest(listed.SellingExpr, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: map[string]any{"count": 1., "reference_seconds": 5.}})
	require.NoError(t, err)
	assert.InDelta(t, 4.895, usd*7, 1e-9)
	changeListing(t, listed, "reset_markup", "", true)
	assert.Equal(t, expr, readListing(t, ch.Id, name).SellingExpr)

	mapping := `{"alias":"seedance-2.6-flash"}`
	alias := &model.Channel{Type: constant.ChannelTypeTaskPlugin, Name: "Mapped", Key: "test", Group: "default", Status: common.ChannelStatusEnabled, Models: "alias", ModelMapping: &mapping}
	alias.SetSetting(dto.ChannelSettings{TaskPluginKey: pluginKey})
	require.NoError(t, alias.Insert())
	shared := readListing(t, ch.Id, name)
	require.True(t, shared.SharedPrice)
	change.Items[0].Version = shared.Version
	batchListingMarkup(t, http.MethodPatch, change, false)
	assert.Equal(t, expr, readListing(t, alias.Id, "alias").SellingExpr)
}

func TestListingCatalogPendingPrices(t *testing.T) {
	for _, dialect := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.kind, func(t *testing.T) {
			if dialect.env != "" && os.Getenv(dialect.env) == "" {
				t.Skip("set " + dialect.env + " to run this database")
			}
			db := modelManagementDB(t, dialect.kind, os.Getenv(dialect.env))
			require.NoError(t, db.AutoMigrate(&model.SystemTask{}))
			var pricing atomic.Value
			pricing.Store(`{"data":[{"model_name":"kept","model_ratio":1},{"model_name":"movie","supported_endpoint_types":["openai","video"],"model_ratio":1},{"model_name":"art","tags":["image"],"model_ratio":3},{"model_name":"fresh","tags":"text","model_ratio":2}]}`)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/models":
					_, _ = w.Write([]byte(`{"data":[{"id":"kept"},{"id":"movie"},{"id":"art"},{"id":"fresh"},{"id":"fresh"},{"id":"seedance-2.6-flash"},{"id":"embedded","pricing":{"prompt":"0.000002","completion":"0.000003"}}]}`))
				case "/api/pricing":
					_, _ = w.Write([]byte(pricing.Load().(string)))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			ch := &model.Channel{Type: constant.ChannelTypeNewAPI, Name: "test · 文本", Key: "test", BaseURL: &server.URL, Models: "kept,art", Group: "default"}
			ch.SetOtherSettings(dto.ChannelOtherSettings{PriceAutoSyncEnabled: true, PriceMarkupPercent: 60, UpstreamModelUpdateLastDetectedModels: []string{"movie"}, ProbedCostPrices: map[string]dto.ChannelProbedCostPrice{"kept": {InputPerM: 99}}})
			require.NoError(t, ch.Insert())
			settings := ch.GetOtherSettings()
			require.NoError(t, checkAndPersistChannelUpstreamModelUpdates(t.Context(), ch, &settings, true))
			saved, err := model.GetChannelById(ch.Id, true)
			require.NoError(t, err)
			assert.Equal(t, "kept,art", saved.Models)
			settings = saved.GetOtherSettings()
			assert.ElementsMatch(t, []string{"fresh", "embedded"}, settings.UpstreamModelUpdateLastDetectedModels)
			assert.Empty(t, settings.UpstreamModelUpdateLastRemovedModels)
			assert.Equal(t, 99., settings.ProbedCostPrices["kept"].InputPerM)
			assert.Equal(t, 4., settings.ProbedCostPrices["fresh"].InputPerM)
			assert.Equal(t, 2., settings.ProbedCostPrices["embedded"].InputPerM)
			assert.NotContains(t, settings.ProbedCostPrices, "movie")
			pricing.Store(`{"data":[{"model_name":"kept","model_ratio":1},{"model_name":"movie","tags":"video,seedance","model_ratio":2},{"model_name":"fresh","model_ratio":3}]}`)
			_, err = probeChannelCostPrices(t.Context(), saved, false)
			require.NoError(t, err)
			saved, err = model.GetChannelById(ch.Id, true)
			require.NoError(t, err)
			assert.Equal(t, 6., saved.GetOtherSettings().ProbedCostPrices["fresh"].InputPerM)
			assert.Equal(t, 2., saved.GetOtherSettings().ProbedCostPrices["embedded"].InputPerM)
			update, _, err := prepareChannelPriceSync(t.Context(), saved, false)
			require.NoError(t, err)
			assert.ElementsMatch(t, []string{"kept", "art"}, update.Models)
			assert.ElementsMatch(t, []string{"fresh", "embedded"}, update.Settings.UpstreamModelUpdateLastDetectedModels)
			assert.NotContains(t, update.Settings.ProbedCostPrices, "movie")
		})
	}
}

func TestListingCatalogMarketplaceModalities(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"live"},{"id":"mixed"},{"id":"new-chat"},{"id":"opaque-1"},{"id":"opaque-2"},{"id":"opaque-3"}]}`))
		case "/api/v1/marketplace/public":
			_, _ = w.Write([]byte(`{"models":[
				{"model_id":"live","type_name":"聊天","billing":{"billing_type":"tokens","billing_rule":"standard","prompt_rate":1,"completion_rate":4}},
				{"model_id":"mixed","type_name":"图片"},
				{"model_id":"new-chat","type_name":"聊天","billing":{"billing_type":"tokens","billing_rule":"standard","prompt_rate":7,"completion_rate":14}},
				{"model_id":"opaque-1","type_name":"视频","billing":{"billing_type":"tokens","billing_rule":"standard","prompt_rate":1,"completion_rate":4}},
				{"model_id":"opaque-2","type_name":"图片"},
				{"model_id":"opaque-3","type_name":"音频"}
			]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ch := &model.Channel{Type: constant.ChannelTypeNewAPI, Name: "test · 文本", Key: "test", BaseURL: &server.URL, Models: "live,mixed"}
	update, _, err := prepareChannelPriceSync(t.Context(), ch, true)
	require.NoError(t, err)
	assert.Equal(t, []string{"live", "mixed"}, update.Models)
	assert.Equal(t, []string{"new-chat"}, update.Settings.UpstreamModelUpdateLastDetectedModels)
	assert.Positive(t, update.Settings.ProbedCostPrices["new-chat"].InputPerM)
	assert.Empty(t, update.Settings.UpstreamModelUpdateLastRemovedModels)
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
			assert.Equal(t, []channelModelChange{{ChannelID: ch.Id, Added: []string{}, Removed: []string{"removed"}}}, summary.ModelChanges)
			assert.Empty(t, summary.UpdatedModels)
			assert.Equal(t, []string{"alias"}, summary.SkippedLocked)
			assert.Equal(t, []string{"unpriced"}, summary.SkippedNoCost)
			stored, err := model.GetChannelById(ch.Id, true)
			require.NoError(t, err)
			require.Equal(t, "kept,alias", stored.Models)
			settings := stored.GetOtherSettings()
			assert.NotZero(t, settings.UpstreamModelUpdateLastCheckTime)
			assert.Equal(t, []string{"new", "unpriced"}, settings.UpstreamModelUpdateLastDetectedModels)
			assert.Empty(t, settings.UpstreamModelUpdateLastRemovedModels)
			assert.NotContains(t, settings.ProbedCostPrices, "removed")
			assert.NotContains(t, settings.ProbedCostPrices, "unpriced")
			assert.Equal(t, 4.0, settings.ProbedCostPrices["new"].InputPerM)
			_, active := billing_setting.GetBillingExpr("new")
			require.False(t, active)
			assert.ElementsMatch(t, []string{"kept", "alias"}, model.GetGroupEnabledModels("vip"))
			pending := readListing(t, ch.Id, "new")
			assert.Equal(t, "pending", pending.Status)
			assert.Equal(t, `tier("standard", p * 5 + c * 15)`, pending.SellingExpr)
			changeListing(t, readListing(t, ch.Id, "unpriced"), "list", "", false)
			changeListing(t, readListing(t, ch.Id, "removed"), "list", `tier("bad", p * 1)`, false)
			changeListing(t, pending, "list", "", true)
			changeListing(t, pending, "reject", "", false)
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
			assert.Equal(t, int64(2), bumps)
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
			changeListing(t, readListing(t, ch.Id, "alias"), "set_price", `tier("bad", p * 1)`, false)
			changeListing(t, readListing(t, ch.Id, "unpriced"), "reject", "", true)
			listed := readListing(t, ch.Id, "new")
			changeListing(t, listed, "set_price", `tier("invalid", p * -1)`, false)
			const custom = `tier("standard", p * 8 + c * 24)`
			changeListing(t, listed, "set_price", custom, false)
			changeListingMarkup(t, listed, 100, true)
			changeListing(t, listed, "delist", "", false)
			_, err = runScheduledChannelPriceSync(t.Context(), nil)
			require.NoError(t, err)
			assert.Equal(t, "delisted", readListing(t, ch.Id, "unpriced").Status)
			updated := readListing(t, ch.Id, "new")
			assert.True(t, updated.CustomMarkup)
			assert.Equal(t, custom, updated.SellingExpr)
			changeListing(t, updated, "reset_markup", "", true)
			restored := readListing(t, ch.Id, "new")
			assert.False(t, restored.CustomMarkup)
			assert.Equal(t, expr, restored.SellingExpr)
			changeListing(t, restored, "delist", "", true)
			_, err = runScheduledChannelPriceSync(t.Context(), nil)
			require.NoError(t, err)
			assert.NotContains(t, model.GetGroupEnabledModels("vip"), "new")
			hidden := readListing(t, ch.Id, "new")
			assert.Equal(t, "delisted", hidden.Status)
			changeListing(t, hidden, "list", "", true)
			catalog.Store(`{"data":[{"id":"kept"},{"id":"target"}]}`)
			_, err = runScheduledChannelPriceSync(t.Context(), nil)
			require.NoError(t, err)
			assert.Equal(t, "unavailable", readListing(t, ch.Id, "new").Status)
			catalog.Store(`{"data":[{"id":"kept"},{"id":"target"},{"id":"new"},{"id":"unpriced"}]}`)
			_, err = runScheduledChannelPriceSync(t.Context(), nil)
			require.NoError(t, err)
			assert.NotContains(t, model.GetGroupEnabledModels("vip"), "new")
			reappeared := readListing(t, ch.Id, "new")
			assert.Equal(t, "pending", reappeared.Status)
			assert.Equal(t, "pending", readListing(t, ch.Id, "unpriced").Status)
			changeListing(t, reappeared, "list", "", true)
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

	runChannelUpstreamModelUpdateTaskOnce(t.Context(), false, nil)
	summary, err := runScheduledChannelPriceSync(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, summary.Errors)
	assert.Equal(t, int32(1), lists.Load())
	assert.Empty(t, summary.UpdatedModels)
	assert.Equal(t, []string{"no-price"}, summary.SkippedNoCost)
	assert.Empty(t, model.GetGroupEnabledModels("default"))
	pending := readListing(t, channel.Id, "no-price")
	changeListing(t, pending, "set_price", `tier("draft", p * 3 + c * 4)`, false)
	assert.Empty(t, model.GetGroupEnabledModels("default"))
	_, billed := billing_setting.GetBillingExpr("no-price")
	assert.False(t, billed)
	changeListing(t, pending, "list", `tier("draft", p * 3 + c * 4)`, false)
	changeListing(t, pending, "list", "", false)
	assert.Empty(t, model.GetGroupEnabledModels("default"))
	assert.Equal(t, "pending", readListing(t, channel.Id, "available").Status)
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
		ProbedCostPrices:       map[string]dto.ChannelProbedCostPrice{"m1": {InputPerM: 0.2, OutputPerM: 0.8}},
		PriceLastSyncTime:      12345,
		ListingMarkupOverrides: map[string]float64{"m1": 0},
		PriceLastError:         "prev error",
		BalanceLastAlertTime:   67890,
		PriceLockedModels:      []string{"m1"},
	}
	target := dto.ChannelOtherSettings{PriceMarkupPercent: 25}
	preserveServerManagedMaintenanceSettings(&target, origin)
	assert.Equal(t, origin.ProbedCostPrices, target.ProbedCostPrices)
	assert.Equal(t, origin.ListingMarkupOverrides, target.ListingMarkupOverrides)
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

	t.Run("unsupported usage is quoted but cannot silently set a price", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/pricing" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(`{"data":[
				{"model_name":"vid-count","billing_mode":"tiered_expr","billing_expr":"tier(\"base\", u(\"reference_seconds\") * 0.13 + u(\"video_count\") * 3.8)"},
				{"model_name":"vid-sec","billing_mode":"tiered_expr","billing_expr":"tier(\"base\", u(\"seconds\") * 2)"}
			]}`))
		}))
		defer server.Close()
		ch := &model.Channel{Type: constant.ChannelTypeTaskPlugin, Name: "video", Status: common.ChannelStatusEnabled, Key: "test", BaseURL: &server.URL, Models: "vid-sec", Group: "default"}
		ch.SetSetting(dto.ChannelSettings{TaskPluginKey: "test-video"})
		ch.SetOtherSettings(dto.ChannelOtherSettings{UpstreamCurrency: "CNY", PriceAutoSyncEnabled: true})
		update, _, err := prepareChannelPriceSync(t.Context(), ch, false)
		require.NoError(t, err)
		assert.Equal(t, []string{"vid-count"}, update.Settings.UpstreamModelUpdateLastDetectedModels)
		assert.NotContains(t, update.Settings.ProbedCostPrices, "vid-count")
		ch.SetOtherSettings(update.Settings)
		change := listingChange{ChannelID: ch.Id, ModelName: "vid-count", Action: "list"}
		rows, err := modelListings([]*model.Channel{ch}, map[listingKey]int{{ch.Id, change.ModelName}: 0})
		require.NoError(t, err)
		require.Len(t, rows, 1)
		assert.Equal(t, `CNY · tier("base", u("reference_seconds") * 0.13 + u("video_count") * 3.8)`, rows[0].UpstreamQuote)
		assert.False(t, rows[0].Priced)
		err = prepareListingChange(&model.ChannelPriceUpdate{Before: ch, Settings: ch.GetOtherSettings(), Models: ch.GetModels()}, &rows[0], change)
		require.Error(t, err)
	})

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
			{"model_name":"nano-banana","group_prices":{"官转香蕉":{"currency":"CNY","unit":"image","request":0.18}}},
			{"model_name":"nano-banana-2","price":{"currency":"CNY","unit":"image","request":0.06},
				"group_prices":{"生图":{"currency":"CNY","unit":"image","request":0.05,
					"tiers":[{"tier_key":"4k","request":0.06}]},"稳定香蕉":{"currency":"CNY","unit":"image","request":0.12}}},
			{"model_name":"flux-2-max","price":{"currency":"CNY","unit":"image","request":0.19,"tiers":[
				{"label":"Tier 1","request":0.42},{"label":"Tier 2","request":0.28},
				{"label":"Tier 3","request":0.20},{"label":"Tier 4","request":0.19}]}},
			{"model_name":"flux-3-image","price":{"currency":"CNY","unit":"image","request":0.16,"tiers":[
				{"tier_key":"4k","request":2},{"tier_key":"2k","request":0.38},
				{"tier_key":"1k","request":0.19},{"label":"Tier 1","request":0.16}]}},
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
				"model_name": "seedream-5.5-3K-官转",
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
		Models:  "flux-2-max,flux-3-image,muse-image-2.0,mj-v8.2,nano-banana-3,seedream-5.5-3K-官转,gpt-image2,Midjourney-X,gpt-image-2.5-flare-official",
		Group:   "default",
	}
	ch.SetOtherSettings(dto.ChannelOtherSettings{UpstreamCurrency: "CNY", PriceMarkupPercent: 0})
	require.NoError(t, model.DB.Create(ch).Error)

	res, err := probeChannelCostPrices(context.Background(), ch, false)
	require.NoError(t, err)
	assert.Equal(t, "api_pricing", res.Source)
	assert.Equal(t, 9, res.ProbedCount)
	count := 2
	for _, tc := range []struct {
		model   string
		body    string
		costCNY float64
	}{
		{"muse-image-2.0", `{}`, 0.04},
		{"mj-v8.2", `{}`, 0.5},
		{"nano-banana-3", `{"size":"8K"}`, 0.16},
		{"nano-banana-3", `{"resolution":"4k","size":"8K"}`, 0.14},
		{"seedream-5.5-3K-官转", `{}`, 0.338},
		{"seedream-5.5-3K-官转", `{"resolution":"1k"}`, 0.234},
		{"seedream-5.5-3K-官转", `{"resolution":"3K"}`, 0.624},
		{"gpt-image2", `{"quality":"high"}`, 0.16},
		{"gpt-image2", `{"size":"3840x2160","quality":"high"}`, 0.32},
		{"gpt-image2", `{"resolution":"4k"}`, 0.24},
		{"Midjourney-X", `{"resolution":"4k"}`, 0.45},
		{"Midjourney-X", `{}`, 0.40},
		{"flux-2-max", `{"resolution":"4"}`, 0.84},
		{"flux-2-max", `{"resolution":2}`, 0.56},
		{"flux-2-max", `{}`, 0.38},
		{"flux-3-image", `{}`, 0.38},
		{"flux-3-image", `{"resolution":"768"}`, 0.32},
	} {
		cost := res.ProbedPrices[tc.model]
		marked, err := applyMarkupToCostPrice(cost, 25)
		require.NoError(t, err)
		for _, price := range []struct {
			expr  string
			ratio float64
		}{{cost.BillingExpr, 1}, {marked, 1.25}} {
			val, _, err := billingexpr.RunExprWithRequest(price.expr, billingexpr.TokenParams{}, billingexpr.RequestInput{ImageCount: &count, Body: []byte(tc.body)})
			require.NoError(t, err, "%s %s", tc.model, tc.body)
			assert.InDelta(t, tc.costCNY*price.ratio, val/1e6*7.3, 1e-9, "%s %s", tc.model, tc.body)
		}
	}
	official := res.ProbedPrices["gpt-image-2.5-flare-official"]
	marked, err := applyMarkupToCostPrice(official, 10)
	require.NoError(t, err)
	for _, price := range []struct {
		expr  string
		ratio float64
	}{{official.BillingExpr, 1}, {marked, 1.1}} {
		val, _, err := billingexpr.RunExpr(price.expr, billingexpr.TokenParams{P: 1, C: 2, CR: 3, Img: 4})
		require.NoError(t, err)
		assert.InDelta(t, (23.5+2*141+3*9.4+4*37.6)*price.ratio, val*7.3, 1e-9)
	}

	t.Run("use configured upstream group and explicit banana exceptions", func(t *testing.T) {
		const key = "billing_setting.upstream_pricing_group"
		previous := config.GlobalConfig.ExportAllConfigs()[key]
		t.Cleanup(func() { require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{key: previous})) })
		require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{key: `{"24":"生图","25":"未开通"}`}))
		groupChannel := &model.Channel{Id: 24, Type: constant.ChannelTypeNewAPI, Models: "nano-banana,nano-banana-2", BaseURL: &baseURL}
		prices, _, err := tryProbeNewAPIPricing(t.Context(), groupChannel, baseURL, newListingCatalog(groupChannel, nil))
		require.NoError(t, err)
		for _, tc := range []struct {
			model string
			body  string
			total float64
		}{
			{"nano-banana", `{}`, 0.36},
			{"nano-banana-2", `{}`, 0.10},
			{"nano-banana-2", `{"resolution":"4k"}`, 0.12},
		} {
			value, _, err := billingexpr.RunExprWithRequest(prices[tc.model].BillingExpr, billingexpr.TokenParams{}, billingexpr.RequestInput{ImageCount: &count, Body: []byte(tc.body)})
			require.NoError(t, err)
			assert.InDelta(t, tc.total, value/1e6, 1e-9)
		}
		groupChannel.Id = 25
		_, err = fetchChannelCostPrices(t.Context(), groupChannel, false, nil, newListingCatalog(groupChannel, nil))
		require.ErrorIs(t, err, errUpstreamPricingGroup)
	})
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
    { models: ["happywan","wan3.0-video"], schema: { seconds: { type: "number", unit: "second", description: "Video unit price" }, reference_seconds: { type: "number", unit: "second", description: "Ref video unit price" }, resolution: { enum: ["480p", "720p", "1080p"], description: "Resolution" } } },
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
					{"model_name":"wan3.0-video","billing_mode":"tiered_expr","video_seconds_basis":"input_output","billing_expr":"lower(u(\"resolution\")) == \"480p\" ? tier(\"480p\", u(\"seconds\") * 0.14) : lower(u(\"resolution\")) == \"720p\" ? tier(\"720p\", u(\"seconds\") * 0.28) : tier(\"1080p\", u(\"seconds\") * 0.56)"},
					{"model_name":"gemini-omni-1.2-flash","billing_mode":"tiered_expr","billing_expr":"u(\"seconds\") == 10 ? tier(\"tier_1\", 0.70) : u(\"seconds\") == 15 ? tier(\"tier_2\", 1.40) : tier(\"tier_3\", 0)"},
					{"model_name":"seedance-2.6-flash OR-t","billing_mode":"tiered_expr","billing_expr":"lower(u(\"resolution\")) == \"480p\" ? tier(\"request/480p\", 1.4) : tier(\"request/720p\", 2.8)"},
					{"model_name":"seedream-5.5","billing_mode":"tiered_expr","billing_expr":"(param(\"size\") == \"1K\" ? tier(\"image/size=1K\", 0.14) : param(\"size\") == \"2K\" ? tier(\"image/size=2K\", 0.21) : tier(\"image_matrix_unpriced\", 0)) * min(max(param(\"n\") ?? 1.0, 1), 128) * 1000000"},
					{"model_name":"gpt-image-2.6-sunburst","billing_mode":"tiered_expr","billing_expr":"(param(\"size\") == \"1024x1024\" ? tier(\"image/size=1024x1024\", 0.07) : param(\"size\") == \"2048x2048\" ? tier(\"image/size=2048x2048\", 0.14) : param(\"size\") == \"3840x2160\" ? tier(\"image/size=3840x2160\", 0.21) : tier(\"image_matrix_unpriced\", 0)) * min(max(param(\"n\") ?? 1.0, 1), 128) * 1000000"},
					{"model_name":"seed-audio-1.5","billing_mode":"tiered_expr","billing_expr":"u(\"video_count\") > 0 ? tier(\"tier_1\", ceil(u(\"seconds\")) * 0.07) : tier(\"tier_2\", ceil(u(\"seconds\")) * 0.014)"},
					{"model_name":"seed-audio-1.5 OR","billing_mode":"tiered_expr","billing_expr":"u(\"mode\") == \"video_dubbing\" ? tier(\"audio/video_dubbing\", ceil(u(\"source_seconds\") / 60.0) * 0.7) : u(\"mode\") == \"video_translation_dubbing\" ? tier(\"audio/video_translation_dubbing\", ceil(u(\"source_seconds\") / 60.0) * u(\"language_count\") * 0.7) : u(\"mode\") == \"audio_separation\" ? tier(\"audio/audio_separation\", ceil(u(\"source_seconds\") / 60.0) * 0.28) : tier(\"audio/audio_generation\", ceil(max(u(\"prompt_chars\"), 1.0) / 800.0) * 0.35)"},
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
	wanCost, _, err := billingexpr.RunExprWithRequest(res.ProbedPrices["wan3.0-video"].BillingExpr, billingexpr.TokenParams{}, billingexpr.RequestInput{
		Usage: map[string]any{"seconds": 5.0, "reference_seconds": 3.0, "resolution": "1080p"},
	})
	require.NoError(t, err)
	assert.InDelta(t, 0.64, wanCost, 1e-10)
	assert.Equal(t, `u("reference_video") == "yes" ? tier("720p_ref", u("tokens") * 5 / 1000000) : tier("720p", u("tokens") * 8 / 1000000)`, res.ProbedPrices["doubao-seedance-2-5-260628"].BillingExpr)
	assert.Equal(t, `u("resolution") == "4k" ? tier("4k", u("image_count") * 0.03) : u("resolution") == "2k" ? tier("2k", u("image_count") * 0.02) : tier("1k", u("image_count") * 0.01)`, res.ProbedPrices["gpt-image-2.6-sunburst"].BillingExpr)
	assert.Equal(t, `u("video_input") == "yes" ? tier("video_dubbing", u("seconds") * 0.01) : tier("audio_generation", u("seconds") * 0.002)`, res.ProbedPrices["seed-audio-1.5"].BillingExpr)
	assert.Equal(t, `u("mode") == "video_dubbing" ? tier("video_dubbing", u("count") * 0.1) : u("mode") == "video_translation_dubbing" ? tier("video_translation_dubbing", u("count") * 0.1) : u("mode") == "audio_separation" ? tier("audio_separation", u("count") * 0.04) : tier("audio_generation", u("count") * 0.05)`, res.ProbedPrices["seed-audio-1.5 OR"].BillingExpr)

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
	assert.Equal(t, []channelModelChange{{ChannelID: ch.Id, Added: []string{}, Removed: []string{"topaz-starlight2.6"}}}, syncRes.ModelChanges)
	assert.Equal(t, []string{"happywan"}, model.GetGroupEnabledModels("default"))
	candidate := readListing(t, ch.Id, "veo-req")
	assert.Equal(t, "pending", candidate.Status)
	assert.Equal(t, `tier("request", u("count") * 0.087)`, candidate.SuggestedExpr)
	previous, ok := billing_setting.GetPluginBillingExpr("mkt-test", "veo-req")
	require.True(t, ok)
	assert.Equal(t, veoSell, previous)
	originalLogDB := model.LOG_DB
	model.LOG_DB = model.DB
	t.Cleanup(func() { model.LOG_DB = originalLogDB })
	require.NoError(t, model.DB.AutoMigrate(&model.AuditLog{}, &model.SystemTask{}))
	changeListing(t, candidate, "list", "", true)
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
		models: ["doubao-seedance-2-6-261215", "doubao-seedance-2-6-flash-tj", "doubao-seedance-2-6-flash-stj", "kling-4.0", "happywan", "artsdance-tx-2-5-260901", "MiniMax-H3", "doubao-seed-audio-1-5-261128", "seed-audio-1.0", "doubao-seedream-5-5-261028", "hy-image-v3.5-preview", "MJ-niji_8"],
		fetchMode: "per_task", protocols: ["openai_video"],
		usageSchema: { seconds: { type: "number", unit: "second" }, resolution: { enum: ["480p", "720p", "768p", "1080p", "2k", "4k"] } },
		usageProfiles: [
			{ models: ["doubao-seedance-2-6-261215", "doubao-seedance-2-6-flash-tj"], schema: { tokens: { type: "number", unit: "token" }, resolution: { enum: ["480p", "720p", "1080p", "4k"] }, video_input: { enum: ["none", "video"] } }, examples: [{ label: "720p", facts: { tokens: 1000, resolution: "720p", video_input: "none" } }] },
			{ models: ["kling-4.0"], schema: { reference_seconds: { type:"number", unit:"second" }, seconds: { type: "number", unit: "second" }, resolution: { enum: ["720p", "1080p"] }, video_input: { enum: ["none", "video"] } } },
			{ models: ["happywan", "artsdance-tx-2-5-260901"], schema: { seconds: { type: "number", unit: "second" }, reference_seconds: { type: "number", unit: "second" }, resolution: { enum: ["480p", "720p", "1080p", "2k", "4k"] }, video_input: { enum: ["none", "video"] } } },
			{ models: ["doubao-seed-audio-1-5-261128"], schema: { seconds: { type: "number", unit: "second" }, mode: { enum: ["text", "separate", "dubbing", "video_ref"] } } },
			{ models: ["seed-audio-1.0", "doubao-seedance-2-6-flash-stj"], schema: { seconds: { type: "number", unit: "second" } } },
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
				{"created_at":"2026-12-25T00:00:00Z","model_id":"doubao-seedance-2-6-flash-stj","name":"doubao-seedance-2-6-flash-tj","billing":{"billing_type":"duration","billing_rule":"standard","duration_rate":0.7}},
				{"created_at":"2026-04-21T00:00:00Z","model_id":"doubao-seedance-2-6-flash-stj","billing":{"billing_type":"duration","billing_rule":"standard","duration_rate":0.35}},
                {"model_id":"doubao-seedance-2-6-flash-tj","global_discount":0.7,"global_discount_enabled":1,"billing":{"billing_type":"tokens","billing_rule":"seedance2.0","extended_config":"{\"resolution_rates\":{\"720p\":{\"with_video\":40,\"without_video\":70},\"1080p\":{\"with_video\":50,\"without_video\":80}}}"}},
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
		Models:  "doubao-seedance-2-6-261215,doubao-seedance-2-6-flash-tj,doubao-seedance-2-6-flash-stj,kling-4.0,happywan,artsdance-tx-2-5-260901,MiniMax-H3,doubao-seed-audio-1-5-261128,seed-audio-1.0,doubao-seedream-5-5-261028,hy-image-v3.5-preview,MJ-niji_8",
		Group:   "default",
	}
	chPlugin.SetSetting(dto.ChannelSettings{TaskPluginKey: "tke-test"})
	require.NoError(t, model.DB.Create(chPlugin).Error)

	res, err := probeChannelCostPrices(context.Background(), chPlugin, false)
	require.NoError(t, err)
	assert.Equal(t, "tkeapi_marketplace", res.Source)
	assert.Equal(t, 12, res.ProbedCount)
	assert.Contains(t, res.ProbedPrices["doubao-seedance-2-6-flash-tj"].BillingExpr, `u("tokens") * 7 / 1000000`)
	assert.Contains(t, res.ProbedPrices["doubao-seedance-2-6-flash-stj"].BillingExpr, `u("seconds") * 0.1`)
	reloadedPlugin, err := model.GetChannelById(chPlugin.Id, true)
	require.NoError(t, err)
	assert.Equal(t, "CNY", reloadedPlugin.GetOtherSettings().UpstreamCurrency)
	assert.Contains(t, res.ProbedPrices["doubao-seedance-2-6-261215"].BillingExpr, `u("tokens") * 7 / 1000000`)
	assert.Contains(t, res.ProbedPrices["kling-4.0"].BillingExpr, `u("seconds") * 0.1`)
	assert.Contains(t, res.ProbedPrices["happywan"].BillingExpr, `u("seconds") * 0.1 + u("reference_seconds") * 0.1`)
	assert.Contains(t, res.ProbedPrices["artsdance-tx-2-5-260901"].BillingExpr, `u("seconds") * 0.1 + u("reference_seconds") * 0.1`)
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

func TestChannelPriceMaintenanceTkeTextPricing(t *testing.T) {
	cacheDiscount := 1.1
	item := tkeAPIMarketplaceItem{TypeName: "聊天", GlobalDiscountEnabled: 1, GlobalDiscount: 0.5, CacheReadGlobalDiscount: &cacheDiscount}
	item.Billing.BillingType = "tokens"
	item.Billing.BillingRule = "gpt_chat"
	item.Billing.ExtendedConfig = `{"service_tier_fast_multiplier":2}`
	item.Billing.PricingTiers = `[
		{"max_prompt_tokens":272,"prompt_rate":10,"completion_rate":50,"cached_rate":2,"cache_write_rate":20,"cache_write_12h_rate":30},
		{"max_prompt_tokens":1000,"prompt_rate":20,"completion_rate":75,"cached_rate":4,"cache_write_rate":30,"cache_write_12h_rate":60}
	]`
	for _, tc := range []struct {
		length  float64
		forward bool
		body    string
		want    float64
	}{
		{272000, true, "{}", 35.75},
		{272001, false, `{"service_tier":"priority"}`, 60.5625},
		{272001, true, `{"service_tier":"priority"}`, 121.125},
	} {
		cost, err := convertTkeAPIItemToOrdinaryCost(item, 0.5, 0, tc.forward, false)
		require.NoError(t, err)
		require.NotNil(t, cost)
		selling, err := applyMarkupToCostPrice(*cost, 25)
		require.NoError(t, err)
		got, _, err := billingexpr.RunExprWithRequest(selling, billingexpr.TokenParams{Len: tc.length, P: 1, C: 1, CR: 1, CC: 1, CC12h: 1}, billingexpr.RequestInput{Body: []byte(tc.body)})
		require.NoError(t, err)
		assert.InDelta(t, tc.want, got, 1e-8)
	}

	item.Billing.BillingRule = "doubao_chat"
	item.Billing.ExtendedConfig = `{"doubao_fast_enabled":true}`
	item.Billing.PricingTiers = `[{"prompt_rate":1,"completion_rate":2,"audio_prompt_rate":15,"fast_prompt_rate":2,"fast_completion_rate":4,"fast_audio_prompt_rate":30}]`
	cost, err := convertTkeAPIItemToOrdinaryCost(item, 1, 0, true, false)
	require.NoError(t, err)
	require.NotNil(t, cost)
	got, _, err := billingexpr.RunExprWithRequest(cost.BillingExpr, billingexpr.TokenParams{AI: 1}, billingexpr.RequestInput{Body: []byte(`{"service_tier":"fast"}`)})
	require.NoError(t, err)
	assert.Equal(t, 15.0, got)

	item.Billing.BillingRule = "standard"
	item.Billing.PricingTiers = ""
	item.Billing.PromptRate = 6
	item.Billing.ExtendedConfig = `{"enable_time_multipliers":true,"time_multipliers":[{"days":[1,2,3,4,5,6,7],"all_day":true,"multiplier":2}]}`
	cost, err = convertTkeAPIItemToOrdinaryCost(item, 1, 0, false, false)
	require.NoError(t, err)
	require.NotNil(t, cost)
	got, _, err = billingexpr.RunExpr(cost.BillingExpr, billingexpr.TokenParams{P: 1})
	require.NoError(t, err)
	assert.Equal(t, 6.0, got)

	item.Billing.ExtendedConfig = `{"enable_time_multipliers":true,"time_multipliers":[{"start":"bad","end":"12:00","multiplier":2}]}`
	_, err = convertTkeAPIItemToOrdinaryCost(item, 1, 0, false, false)
	require.Error(t, err)
}

func TestChannelPriceMaintenanceXCM(t *testing.T) {
	var catalog xcmPublicPrices
	require.NoError(t, common.UnmarshalJsonStr(`{"status":"ok","models":[{"model":"demo","enabled":true,"groups":[
		{"name":"国模【稳定全模型】海外企业部署","enabled":true,"multiplier":"0.08","billing_mode":"token",
		"local_price":{"input_price":2,"output_price":8,"cache_read_price":0.04,"cache_write_price":null,"cache_write_1h_price":null},
		"final_price":{"input_price":0.16,"output_price":0.64,"cache_read_price":0.0032,"cache_write_price":null,"cache_write_1h_price":null,"per_request_price":null}}
	]}]}`, &catalog))
	prices, err := catalog.costs([]string{"demo"}, "", "xcm:domestic:0.08", 1.0/7)
	require.NoError(t, err)
	sale, err := applyMarkupToCostPrice(prices.ProbedPrices["demo"], 25)
	require.NoError(t, err)
	for _, tc := range []struct {
		input   float64
		wantCNY float64
	}{{1, 0.000625}, {1e6, 0.2}} {
		got, _, err := billingexpr.RunExpr(sale, billingexpr.TokenParams{P: tc.input})
		require.NoError(t, err)
		assert.InDelta(t, tc.wantCNY, got*7/1e6, 1e-10)
	}
	for _, modelNames := range [][]string{{"demo", "missing"}, {"demo"}} {
		if len(modelNames) == 1 {
			catalog.Models[0].Groups[0].Multiplier = "0.15"
		}
		prices, err = catalog.costs(modelNames, "", "xcm:domestic:0.08", 1.0/7)
		require.Error(t, err)
		assert.Empty(t, prices.ProbedPrices)
	}
}

func TestChannelPriceMaintenanceXCMFreeFast(t *testing.T) {
	var catalog xcmPublicPrices
	require.NoError(t, common.UnmarshalJsonStr(`{"status":"ok","models":[{"model":"gpt-6.2-sol","enabled":true,"groups":[]}]}`, &catalog))
	for _, name := range []string{"GPT【免费Fast】【Pro大客户组】", "GPT【免费Fast】【精养不降智】"} {
		catalog.Models[0].Groups = append(catalog.Models[0].Groups, xcmGroupPrice{
			Name: name, Enabled: true, Multiplier: "0.12", BillingMode: "token",
			LocalPrice: map[string]any{"input_price": 2.0, "output_price": 10.0, "cache_read_price": 0.1, "cache_write_price": 2.5, "cache_write_1h_price": 5.0},
			FinalPrice: map[string]any{"input_price": 0.24, "output_price": 1.2, "cache_read_price": 0.012, "cache_write_price": 0.3, "cache_write_1h_price": 0.6, "per_request_price": nil},
		})
	}
	prices, err := catalog.costs([]string{"gpt-6.2-sol"}, "", "xcm:gpt:0.12", 1.0/7)
	require.NoError(t, err)
	for _, tc := range []struct{ length, want float64 }{{272000, 2.352}, {272001, 4.104}} {
		got, _, err := billingexpr.RunExpr(prices.ProbedPrices["gpt-6.2-sol"].BillingExpr, billingexpr.TokenParams{P: 1, C: 1, CR: 1, CC: 1, CC12h: 1, Len: tc.length})
		require.NoError(t, err)
		assert.InDelta(t, tc.want, got*7, 1e-10)
	}
	group := &catalog.Models[0].Groups[1]
	group.LocalPrice["output_price"] = 20.0
	group.FinalPrice["output_price"] = 2.4
	prices, err = catalog.costs([]string{"gpt-6.2-sol"}, "", "xcm:gpt:0.12", 1.0/7)
	require.Error(t, err)
	assert.Empty(t, prices.ProbedPrices)
}

func TestCangyuanPricingConversionAndPrecision(t *testing.T) {
	previousRegistry, previousRate := jsplugin.DefaultRegistry, operation_setting.USDExchangeRate
	jsplugin.DefaultRegistry = jsplugin.NewRegistry()
	operation_setting.USDExchangeRate = 7
	t.Cleanup(func() {
		jsplugin.DefaultRegistry = previousRegistry
		operation_setting.USDExchangeRate = previousRate
	})

	plugins := make(map[string]*jsplugin.LoadedPlugin, 5)
	for _, key := range []string{"cangyuan-image", "cangyuan-video", "cangyuan-audio", "cangyuan-music", "cangyuan-3d"} {
		source, err := os.ReadFile("../plugins/suppliers/" + key + "/plugin.js")
		require.NoError(t, err)
		loaded, err := jsplugin.DefaultRegistry.Register(string(source), jsplugin.Options{Key: key})
		require.NoError(t, err)
		plugins[key] = loaded
	}

	t.Run("ordinary in_window expression", func(t *testing.T) {
		raw := `in_window("Asia/Shanghai", "mon-fri 09:00-12:00,14:00-18:00") ? tier("peak", p * 2 + c * 8 + cr * 0.04) : tier("off_peak", p * 1 + c * 4 + cr * 0.02)`
		converted := convertCangyuanOrdinaryExpr(raw)
		require.NoError(t, billing_setting.SmokeTestExpr(converted))
		cost := scaleProbedCostPrice(dto.ChannelProbedCostPrice{BillingExpr: scaleBillingExpr(converted, 0.45)}, 1.0/7.0)
		sale, err := applyMarkupToCostPrice(cost, 60)
		require.NoError(t, err)
		assert.Contains(t, sale, `weekday("Asia/Shanghai") >= 1`)
		assert.Contains(t, sale, `hour("Asia/Shanghai") >= 9`)
		assert.Contains(t, sale, `hour("Asia/Shanghai") >= 14`)
		// Check peak/off-peak numeric accuracy when multiplied back by 7 (no 6-decimal drift)
		assert.InDelta(t, 1.44, 0.45*2*1.6, 1e-10)
	})

	taskCases := []struct {
		pluginKey string
		modelName string
		rawExpr   string
		wantExpr  string
	}{
		{
			pluginKey: "cangyuan-image",
			modelName: "z-image-turbo",
			rawExpr:   `tier("default", img_n * 0.045)`,
			wantExpr:  `tier("default", u("image_count") * 0.045)`,
		},
		{
			pluginKey: "cangyuan-image",
			modelName: "flux-3-image",
			rawExpr:   `param("resolution") == "768sq" ? tier("768sq", n * 0.574) : param("resolution") == "1.5K" ? tier("1.5K", n * 0.98) : param("resolution") == "2K" ? tier("2K", n * 1.4) : param("resolution") == "4K" ? tier("4K", n * 8.498) : tier("1K", n * 0.672)`,
			wantExpr:  `u("resolution") == "768sq" ? tier("768sq", u("image_count") * 0.574) : u("resolution") == "1.5k" ? tier("1.5K", u("image_count") * 0.98) : u("resolution") == "2k" ? tier("2K", u("image_count") * 1.4) : u("resolution") == "4k" ? tier("4K", u("image_count") * 8.498) : tier("1K", u("image_count") * 0.672)`,
		},
		{
			pluginKey: "cangyuan-image",
			modelName: "gemini-nano-banana-3",
			rawExpr:   `has(param("quality"), "8k") || has(param("quality"), "8K") ? tier("8k", img_n * 0.18) : has(param("quality"), "4k") || has(param("quality"), "4K") ? tier("4k", img_n * 0.08) : has(param("quality"), "2k") || has(param("quality"), "2K") ? tier("2k", img_n * 0.06) : tier("1k", img_n * 0.06)`,
			wantExpr:  `u("resolution") == "8k" ? tier("8k", u("image_count") * 0.18) : u("resolution") == "4k" ? tier("4k", u("image_count") * 0.08) : u("resolution") == "2k" ? tier("2k", u("image_count") * 0.06) : tier("1k", u("image_count") * 0.06)`,
		},
		{
			pluginKey: "cangyuan-image",
			modelName: "midjourney",
			rawExpr:   `(param("speed") == "fast" || has(param("prompt"), "--fast")) ? tier("fast", n * 0.75) : tier("relax", n * 0.55)`,
			wantExpr:  `u("speed") == "fast" ? tier("fast", u("count") * 0.75) : tier("relax", u("count") * 0.55)`,
		},
		{
			pluginKey: "cangyuan-image",
			modelName: "topaz-denoise",
			rawExpr:   `pts > 0 ? pts * 10.5 : 1.12`,
			wantExpr:  `tier("default", u("points") * 10.5 / 1000)`,
		},
		{
			pluginKey: "cangyuan-video",
			modelName: "doubao-seedance-2.0",
			rawExpr:   `has(param("resolution"), "4k") || has(param("resolution"), "4K") ? (vref > 0 ? tier("4K含参考视频", tok / 1e6 * 10.4) : tier("4K无参考视频", tok / 1e6 * 16.9)) : has(param("resolution"), "1080") ? (vref > 0 ? tier("1080p含参考视频", tok / 1e6 * 20.15) : tier("1080p无参考视频", tok / 1e6 * 33.15)) : (vref > 0 ? tier("480p/720p含参考视频", tok / 1e6 * 18.2) : tier("480p/720p无参考视频", tok / 1e6 * 29.9))`,
			wantExpr:  `u("resolution") == "4k" ? (u("reference_video") == "yes" ? tier("4K含参考视频", u("tokens") * 10.4 / 1000000) : tier("4K无参考视频", u("tokens") * 16.9 / 1000000)) : u("resolution") == "1080p" ? (u("reference_video") == "yes" ? tier("1080p含参考视频", u("tokens") * 20.15 / 1000000) : tier("1080p无参考视频", u("tokens") * 33.15 / 1000000)) : (u("reference_video") == "yes" ? tier("480p/720p含参考视频", u("tokens") * 18.2 / 1000000) : tier("480p/720p无参考视频", u("tokens") * 29.9 / 1000000))`,
		},
		{
			pluginKey: "cangyuan-video",
			modelName: "doubao-seedance-2.5",
			rawExpr:   `has(param("resolution"), "480") ? tier("480p", (vs == 0 ? 5 : vs) * 0.95) : tier("720p", (vs == 0 ? 5 : vs) * 1.98)`,
			wantExpr:  `u("resolution") == "480p" ? tier("480p", u("seconds") * 0.95) : tier("720p", u("seconds") * 1.98)`,
		},
		{
			pluginKey: "cangyuan-video",
			modelName: "dreamina-seedance-2.6",
			rawExpr:   `has(param("resolution"), "4k") || has(param("resolution"), "4K") ? tier("4K", ((vs == 0 ? 5 : vs) + ivs) * 3.00) : has(param("resolution"), "1080") ? tier("1080p", ((vs == 0 ? 5 : vs) + ivs) * 2.00) : tier("720p", ((vs == 0 ? 5 : vs) + ivs) * 0.45)`,
			wantExpr:  `u("resolution") == "4k" ? tier("4K", u("seconds") * 3.00 + u("reference_seconds") * 3.00) : u("resolution") == "1080p" ? tier("1080p", u("seconds") * 2.00 + u("reference_seconds") * 2.00) : tier("720p", u("seconds") * 0.45 + u("reference_seconds") * 0.45)`,
		},
		{
			pluginKey: "cangyuan-video",
			modelName: "wan3.0-video",
			rawExpr:   `has(param("resolution"), "480") ? tier("480p", vs * 0.171 + ivs * 0.171) : has(param("resolution"), "720") ? tier("720p", vs * 0.342 + ivs * 0.342) : tier("1080p", vs * 0.684 + ivs * 0.684)`,
			wantExpr:  `u("resolution") == "480p" ? tier("480p", u("seconds") * 0.171 + u("reference_seconds") * 0.171) : u("resolution") == "720p" ? tier("720p", u("seconds") * 0.342 + u("reference_seconds") * 0.342) : tier("1080p", u("seconds") * 0.684 + u("reference_seconds") * 0.684)`,
		},
		{
			pluginKey: "cangyuan-video",
			modelName: "enhance-video",
			rawExpr:   `has(param("resolution"), "4K") || has(param("resolution"), "4k") ? tier("4K", (vs > 0 ? vs : max(ivs, 1)) * 0.15) : has(param("resolution"), "2K") || has(param("resolution"), "2k") ? tier("2K", (vs > 0 ? vs : max(ivs, 1)) * 0.08) : has(param("resolution"), "1080") ? tier("1080p", (vs > 0 ? vs : max(ivs, 1)) * 0.04) : tier("720p", (vs > 0 ? vs : max(ivs, 1)) * 0.02)`,
			wantExpr:  `u("resolution") == "4k" ? tier("4K", u("seconds") * 0.15) : u("resolution") == "2k" ? tier("2K", u("seconds") * 0.08) : u("resolution") == "1080p" ? tier("1080p", u("seconds") * 0.04) : tier("720p", u("seconds") * 0.02)`,
		},
		{
			pluginKey: "cangyuan-video",
			modelName: "topaz-video-upscale",
			rawExpr:   `pts > 0 ? pts * 10.5 : 0.15`,
			wantExpr:  `tier("default", u("points") * 10.5 / 1000)`,
		},
		{
			pluginKey: "cangyuan-audio",
			modelName: "seed-audio-1.5",
			rawExpr:   `(param("video_urls.#") != nil && param("video_urls.#") > 0) ? tier("含参考视频", ceil(as > 0 ? as : max(30, kch * 200)) * 0.075) : tier("无参考视频", ceil(as > 0 ? as : max(1, kch * 200)) * 0.0125)`,
			wantExpr:  `u("video_input") == "yes" ? tier("含参考视频", u("seconds") * 0.075) : tier("无参考视频", u("seconds") * 0.0125)`,
		},
		{
			pluginKey: "cangyuan-audio",
			modelName: "seed-tts-3.0",
			rawExpr:   `tier("kchar", max(1, ceil(kch)) * 0.25)`,
			wantExpr:  `tier("kchar", u("characters") * 0.25 / 1000)`,
		},
		{
			pluginKey: "cangyuan-audio",
			modelName: "elevenlabs-dialogue",
			rawExpr:   `tier("chars", kch * 2.153844)`,
			wantExpr:  `tier("chars", u("characters") * 2.153844 / 1000)`,
		},
		{
			pluginKey: "cangyuan-music",
			modelName: "elevenlabs-music",
			rawExpr:   `param("output_format") == "mp3_hq" ? (param("duration") == "10" ? tier("10hq", n * 3.733324) : param("duration") == "60" ? tier("60hq", n * 22.4) : param("duration") == "120" ? tier("120hq", n * 44.8) : param("duration") == "180" ? tier("180hq", n * 67.2) : tier("30hq", n * 11.2)) : (param("duration") == "10" ? tier("10", n * 2.756432) : param("duration") == "60" ? tier("60", n * 16.538676) : param("duration") == "120" ? tier("120", n * 33.077324) : param("duration") == "180" ? tier("180", n * 49.616) : tier("30", n * 8.269324))`,
			wantExpr:  `u("output_format") == "mp3_hq" ? (u("duration") == "10" ? tier("10hq", u("count") * 3.733324) : u("duration") == "60" ? tier("60hq", u("count") * 22.4) : u("duration") == "120" ? tier("120hq", u("count") * 44.8) : u("duration") == "180" ? tier("180hq", u("count") * 67.2) : tier("30hq", u("count") * 11.2)) : (u("duration") == "10" ? tier("10", u("count") * 2.756432) : u("duration") == "60" ? tier("60", u("count") * 16.538676) : u("duration") == "120" ? tier("120", u("count") * 33.077324) : u("duration") == "180" ? tier("180", u("count") * 49.616) : tier("30", u("count") * 8.269324))`,
		},
		{
			pluginKey: "cangyuan-3d",
			modelName: "tripo3d-p1",
			rawExpr:   `tier("default", (pts > 0 ? pts : 70) * 0.04)`,
			wantExpr:  `tier("default", u("points") * 0.04)`,
		},
	}

	for _, tc := range taskCases {
		t.Run(tc.pluginKey+"/"+tc.modelName, func(t *testing.T) {
			schema, _ := plugins[tc.pluginKey].Meta.UsageForModel(tc.modelName)
			require.NotEmpty(t, schema)
			converted := convertCangyuanTaskExpr(tc.rawExpr, schema)
			assert.Equal(t, tc.wantExpr, converted)
			require.NoError(t, billing_setting.SmokeTestTaskExpr(converted, schema))
			cost := scaleProbedCostPrice(dto.ChannelProbedCostPrice{BillingExpr: converted}, 1.0/7.0)
			sale, err := applyMarkupToCostPriceWithSchema(cost, 60, schema)
			require.NoError(t, err)
			require.NoError(t, billing_setting.SmokeTestTaskExpr(sale, schema))
		})
	}

	t.Run("precisePrice avoids 0.200004 drift", func(t *testing.T) {
		cost := scaleProbedCostPrice(dto.ChannelProbedCostPrice{BillingExpr: `tier("request", u("count") * 0.2)`}, 1.0/7.0)
		assert.Equal(t, `tier("request", u("count") * 0.028571428571)`, cost.BillingExpr)
		sale, err := applyMarkupToCostPriceWithSchema(cost, 60, map[string]jsplugin.UsageFieldSchema{"count": {Type: "number", Unit: "count"}})
		require.NoError(t, err)
		got, _, err := billingexpr.RunExprWithRequest(sale, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: map[string]any{"count": 1.0}})
		require.NoError(t, err)
		assert.InDelta(t, 0.32, got*7, 1e-10)
	})

	t.Run("tryProbeNewAPIPricing handles case-insensitive lookup, group ratios, and v1/models intersection", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/pricing":
				_, _ = w.Write([]byte(`{
					"group_ratio": {"VIDEO": 1, "全模型-无claude/gpt": 1, "LLM-GPT-plus": 0.08, "LLM-GPT-企业级": 0.28},
					"data": [
						{"model_name":"MAGI-2","quota_type":1,"model_price":4.5,"supported_endpoint_types":["openai-video"],"enable_groups":["VIDEO"]},
						{"model_name":"minimax-h3","quota_type":1,"model_price":2.9,"supported_endpoint_types":["openai-video"],"enable_groups":["VIDEO"],"billing_expr":"has(param(\"resolution\"), \"2K\") || has(param(\"resolution\"), \"2k\") ? tier(\"2k\", n * 2.9) : tier(\"768p\", n * 1.9)"},
						{"model_name":"kling-4.5","quota_type":1,"model_price":3.8,"supported_endpoint_types":["openai-video"],"enable_groups":["VIDEO"],"billing_expr":"tier(\"base\", n * 3.2)"},
						{"model_name":"vidu-q4","quota_type":1,"model_price":0.85,"supported_endpoint_types":["openai-video"],"enable_groups":["VIDEO"]}
					]
				}`))
			case "/v1/models":
				_, _ = w.Write([]byte(`{"data":[{"id":"MAGI-2"},{"id":"minimax-h3"},{"id":"kling-4.5"}]}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer server.Close()

		ch := &model.Channel{
			Type:   constant.ChannelTypeTaskPlugin,
			Name:   "沧元 · 视频",
			Key:    "test",
			Models: "magi-2,MiniMax-H3",
			Group:  "default",
			Status: common.ChannelStatusEnabled,
		}
		ch.BaseURL = &server.URL
		ch.SetSetting(dto.ChannelSettings{TaskPluginKey: "cangyuan-video"})
		ch.SetOtherSettings(dto.ChannelOtherSettings{UpstreamCurrency: "CNY", PriceMarkupPercent: 60})

		prices, listed, err := tryProbeNewAPIPricing(t.Context(), ch, server.URL, newListingCatalog(ch, nil))
		require.NoError(t, err)
		assert.Contains(t, listed, "magi-2")
		assert.Contains(t, listed, "MiniMax-H3")
		assert.Contains(t, listed, "kling-4.5")
		assert.NotContains(t, listed, "vidu-q4") // not in /v1/models
		assert.Contains(t, prices, "magi-2")
		assert.Contains(t, prices, "MiniMax-H3")
		assert.Equal(t, `tier("request", u("count") * 4.5)`, prices["magi-2"].BillingExpr)
		assert.Equal(t, `u("resolution") == "2k" ? tier("2k", u("count") * 2.9) : tier("768p", u("count") * 1.9)`, prices["MiniMax-H3"].BillingExpr)

		// Group ratio fallback without "default"
		assert.Equal(t, 0.28, resolveNewAPIItemGroupRatio(
			newAPIPricingItem{EnableGroups: []string{"LLM-GPT-plus", "LLM-GPT-企业级"}},
			map[string]float64{"LLM-GPT-plus": 0.08, "LLM-GPT-企业级": 0.28},
			1.0,
		))
		assert.Equal(t, 1.0, resolveNewAPIItemGroupRatio(
			newAPIPricingItem{EnableGroups: []string{"LLM-GPT-plus"}},
			map[string]float64{"default": 1.0, "LLM-GPT-plus": 0.08},
			1.0,
		))
	})

	t.Run("listingCatalog scopes Cangyuan text channels by modality and protocol", func(t *testing.T) {
		chOpenAI := &model.Channel{Type: constant.ChannelTypeOpenAI, Name: "沧元 · 文本 (OpenAI)"}
		catOpenAI := newListingCatalog(chOpenAI, []string{"gpt-6-sol", "claude-opus-5", "muse-asr", "Z-Image-Turbo", "suno-v6", "trellis"})
		assert.True(t, catOpenAI.acceptEndpointTypes("gpt-6-sol", []string{"openai"}))
		assert.False(t, catOpenAI.acceptEndpointTypes("claude-opus-5", []string{"anthropic", "openai"}))
		assert.False(t, catOpenAI.accept("Z-Image-Turbo", (newAPIPricingItem{SupportedEndpointTypes: []string{"openai-image"}}).listingKind()))
		assert.False(t, catOpenAI.accept("suno-v6", (newAPIPricingItem{SupportedEndpointTypes: []string{"openai-music"}}).listingKind()))
		assert.False(t, catOpenAI.accept("trellis", (newAPIPricingItem{SupportedEndpointTypes: []string{"openai-threed"}}).listingKind()))

		chAnthropic := &model.Channel{Type: constant.ChannelTypeAnthropic, Name: "沧元 · 文本 (Anthropic)"}
		catAnthropic := newListingCatalog(chAnthropic, []string{"claude-opus-5", "gpt-6-sol"})
		assert.True(t, catAnthropic.acceptEndpointTypes("claude-opus-5", []string{"anthropic", "openai"}))
		assert.False(t, catAnthropic.acceptEndpointTypes("gpt-6-sol", []string{"openai"}))

		chGemini := &model.Channel{Type: constant.ChannelTypeGemini, Name: "沧元 · 文本 (Gemini)"}
		catGemini := newListingCatalog(chGemini, []string{"gemini-4-carbon", "gpt-6-sol"})
		assert.True(t, catGemini.acceptEndpointTypes("gemini-4-carbon", []string{"gemini", "openai"}))
		assert.False(t, catGemini.acceptEndpointTypes("gpt-6-sol", []string{"openai"}))
	})
}
