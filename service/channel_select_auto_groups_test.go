package service

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupChannelSelectAutoGroupsTest(t *testing.T) *gorm.DB {
	t.Helper()

	originalDB := model.DB
	originalMemoryCacheEnabled := common.MemoryCacheEnabled
	originalRetryTimes := common.RetryTimes
	originalAutoGroups := setting.AutoGroups2JsonString()
	originalUsableGroups := setting.UserUsableGroups2JSONString()
	originalGroupRatios := ratio_setting.GroupRatio2JSONString()
	originalMaxTokenAutoGroups := setting.GetMaxTokenAutoGroups()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.Model{}, &model.Vendor{}))
	model.DB = db
	common.MemoryCacheEnabled = true
	common.RetryTimes = 0

	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`[]`))
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","vip":"VIP"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":2}`))
	require.NoError(t, setting.UpdateMaxTokenAutoGroups("2"))

	t.Cleanup(func() {
		model.DB = originalDB
		common.MemoryCacheEnabled = originalMemoryCacheEnabled
		common.RetryTimes = originalRetryTimes
		require.NoError(t, setting.UpdateAutoGroupsByJsonString(originalAutoGroups))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(originalUsableGroups))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(originalGroupRatios))
		require.NoError(t, setting.UpdateMaxTokenAutoGroups(fmt.Sprintf("%d", originalMaxTokenAutoGroups)))

		if originalMemoryCacheEnabled && originalDB != nil &&
			originalDB.Migrator().HasTable(&model.Channel{}) && originalDB.Migrator().HasTable(&model.Ability{}) {
			model.InitChannelCache()
		}
		sqlDB, err := db.DB()
		if err == nil {
			require.NoError(t, sqlDB.Close())
		}
	})

	return db
}

func createChannelSelectAutoGroupsChannel(t *testing.T, db *gorm.DB, id int, group, modelName string) {
	t.Helper()
	priority := int64(0)
	weight := uint(100)
	require.NoError(t, db.Create(&model.Channel{
		Id:       id,
		Type:     constant.ChannelTypeOpenAI,
		Key:      fmt.Sprintf("key-%d", id),
		Status:   common.ChannelStatusEnabled,
		Name:     fmt.Sprintf("channel-%d", id),
		Weight:   &weight,
		Models:   modelName,
		Group:    group,
		Priority: &priority,
	}).Error)
	require.NoError(t, db.Create(&model.Ability{
		Group:     group,
		Model:     modelName,
		ChannelId: id,
		Enabled:   true,
		Priority:  &priority,
		Weight:    weight,
	}).Error)
}

func TestCacheGetRandomSatisfiedChannelUsesTokenAutoGroupsWhenGlobalAutoIsEmpty(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	const modelName = "auto-groups-runtime-model"
	createChannelSelectAutoGroupsChannel(t, db, 2101, "vip", modelName)
	createChannelSelectAutoGroupsChannel(t, db, 2102, "default", modelName)
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip", "default"})
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)

	retry := 0
	param := &RetryParam{
		Ctx:         ctx,
		TokenGroup:  "auto",
		ModelName:   modelName,
		RequestPath: "/v1/chat/completions",
		Retry:       &retry,
	}

	first, selectedGroup, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, 2101, first.Id)
	assert.Equal(t, "vip", selectedGroup)
	assert.Equal(t, "vip", common.GetContextKeyString(ctx, constant.ContextKeyAutoGroup))
	assert.Empty(t, setting.GetAutoGroups(), "the selection must not depend on the global Auto list")

	param.IncreaseRetry()
	second, selectedGroup, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.Equal(t, 2102, second.Id)
	assert.Equal(t, "default", selectedGroup)
	assert.Equal(t, "default", common.GetContextKeyString(ctx, constant.ContextKeyAutoGroup))
}

func TestSmartRoutingSelectsModelOverrideAndHonorsRevocation(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	for i, name := range []string{"alpha", "beta"} {
		createChannelSelectAutoGroupsChannel(t, db, 3200+i*2, "default", name)
		createChannelSelectAutoGroupsChannel(t, db, 3201+i*2, "vip", name)
	}
	model.InitChannelCache()
	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`["vip"]`))
	for _, tc := range []struct{ strategy, name, expected string }{{"all", "alpha", "vip"}, {"cost", "alpha", "default"}, {"cost", "beta", "vip"}} {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
		common.SetContextKey(ctx, constant.ContextKeyTokenRouting, model.TokenRouting{Strategy: tc.strategy, Models: map[string][]string{"beta": {"vip"}}})
		param := &RetryParam{Ctx: ctx, TokenGroup: "auto", ModelName: tc.name}
		selected, group, err := CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, selected)
		assert.Equal(t, tc.expected, group)
		if tc.name == "beta" {
			require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default"}`))
			selected, _, err = CacheGetRandomSatisfiedChannel(param)
			assert.Error(t, err)
			assert.Nil(t, selected)
		}
	}
}

func TestModelRulePrioritizesGroupsAndSchedulesCompatibleIDsWithinEach(t *testing.T) {
	for _, tc := range []struct {
		strategy string
		ordered  bool
		name     string
		retries  []string
	}{
		{"cost", false, "cheapest", []string{"C"}},
		{"cost", true, "alternate", []string{"B", "C"}},
		{"stability", true, "alternate", []string{"B", "C"}},
		{"speed", true, "alternate", []string{"B", "C"}},
		{"balanced", true, "alternate", []string{"B", "C"}},
		{"all", true, "root", []string{"B"}},
		{"", false, "root", []string{"B"}},
	} {
		routes := []channelRoute{
			{name: "root", group: "B", cost: 8, channel: &model.Channel{}, stats: ChannelRoutingStats{Requests: 2, SuccessRate: 50, AvgLatencyMs: 300}},
			{name: "alternate", group: "B", cost: 2, channel: &model.Channel{}, stats: ChannelRoutingStats{Requests: 2, SuccessRate: 90, AvgLatencyMs: 150}},
			{name: "cheapest", group: "C", cost: 1, channel: &model.Channel{}, stats: ChannelRoutingStats{Requests: 2, SuccessRate: 100, AvgLatencyMs: 50}},
			{name: "alternate", group: "C", channel: &model.Channel{}, cost: 2},
		}
		name, selection := chooseFamilyRoute(routes, tc.strategy, tc.ordered)
		assert.Equal(t, tc.name, name, tc.strategy)
		assert.Equal(t, tc.retries, selection.groups, tc.strategy)
	}
}

func TestIntraGroupChannelSmartRoutingAndRetryExclusion(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	require.NoError(t, db.AutoMigrate(&model.PerfMetric{}))
	common.RetryTimes = 2
	ResetChannelRoutingMetrics()
	t.Cleanup(ResetChannelRoutingMetrics)
	originalStrategy := setting.GetDefaultRoutingStrategy()
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateDefaultRoutingStrategy(originalStrategy))
	})

	const modelName = "intra-group-smart-model"
	// Channel 4601: fast TTFT, high success
	createChannelSelectAutoGroupsChannel(t, db, 4601, "default", modelName)
	// Channel 4602: slower, lower success
	createChannelSelectAutoGroupsChannel(t, db, 4602, "default", modelName)
	// Channel 4603: backup group
	createChannelSelectAutoGroupsChannel(t, db, 4603, "vip", modelName)
	model.InitChannelCache()

	for range 4 {
		RecordChannelRoutingOutcome(modelName, 4601, true, 1200, 120, true)
		RecordChannelRoutingOutcome(modelName, 4602, true, 600, 450, true)
	}
	RecordChannelRoutingOutcome(modelName, 4602, false, 900, 0, false)
	RecordChannelRoutingOutcome(modelName, 4602, false, 900, 0, false)

	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`["default","vip"]`))
	for _, strategy := range []string{"stability", "speed", "balanced"} {
		t.Run(strategy, func(t *testing.T) {
			require.NoError(t, setting.UpdateDefaultRoutingStrategy(strategy))
			ctx := newRequestAutoGroupsContext()
			common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
			common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
			retry := 0
			param := &RetryParam{Ctx: ctx, TokenGroup: "auto", ModelName: modelName, Retry: &retry}

			first, group, err := CacheGetRandomSatisfiedChannel(param)
			require.NoError(t, err)
			require.NotNil(t, first)
			assert.Equal(t, "default", group)
			assert.Equal(t, 4601, first.Id)

			// Mark 4601 as used; retry must pick 4602 inside default before failing over to vip.
			AppendUsedChannel(ctx, first.Id)
			param.IncreaseRetry()
			second, group, err := CacheGetRandomSatisfiedChannel(param)
			require.NoError(t, err)
			require.NotNil(t, second)
			assert.Equal(t, "default", group)
			assert.Equal(t, 4602, second.Id)

			// Mark 4602 as used; default is exhausted, so retry must fail over to vip (4603).
			AppendUsedChannel(ctx, second.Id)
			param.IncreaseRetry()
			third, group, err := CacheGetRandomSatisfiedChannel(param)
			require.NoError(t, err)
			require.NotNil(t, third)
			assert.Equal(t, "vip", group)
			assert.Equal(t, 4603, third.Id)
		})
	}

	// Explicit per-token auto_groups snapshot must not be overridden by DefaultRoutingStrategy.
	require.NoError(t, setting.UpdateDefaultRoutingStrategy("cost"))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":0.5}`))
	ctx := newRequestAutoGroupsContext()
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"default"})
	retry := 0
	selected, group, err := CacheGetRandomSatisfiedChannel(&RetryParam{Ctx: ctx, TokenGroup: "auto", ModelName: modelName, Retry: &retry})
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "default", group)
}

func TestSmartRoutingComparesTariffsWithinGroup(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(k, v string) error { saved[k] = v; return nil }))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(saved))
		model.InvalidatePricingCache()
		ResetChannelRoutingMetrics()
	})
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode":         `{"shared-tariff":"tiered_expr"}`,
		"billing_setting.billing_expr":         `{"shared-tariff":"tier(\"main\", p * 2 + c * 2)"}`,
		"billing_setting.channel_billing_expr": `{"5402":{"shared-tariff":"tier(\"alternate\", p * 0.5 + c * 0.5)"}}`,
	}))
	const name = "shared-tariff"
	createChannelSelectAutoGroupsChannel(t, db, 5401, "default", name)
	createChannelSelectAutoGroupsChannel(t, db, 5402, "default", name)
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", 5401).Update("priority", 100).Error)
	model.InitChannelCache()
	ResetChannelRoutingMetrics()
	RecordChannelRoutingOutcome(name, 5401, true, 100, 10, true)
	RecordChannelRoutingOutcome(name, 5402, true, 1000, 100, true)
	RecordChannelRoutingOutcome(name, 5402, false, 1000, 0, false)
	common.RetryTimes = 2
	for _, tc := range []struct {
		strategy string
		first    int
	}{
		{"cost", 5402}, {"balanced", 5402}, {"speed", 5401}, {"stability", 5401}, {"all", 5401},
	} {
		t.Run(tc.strategy, func(t *testing.T) {
			ctx := newRequestAutoGroupsContext()
			common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
			common.SetContextKey(ctx, constant.ContextKeyTokenRouting, model.TokenRouting{Strategy: tc.strategy})
			param := &RetryParam{Ctx: ctx, TokenGroup: "auto", ModelName: name}
			first, _, err := CacheGetRandomSatisfiedChannel(param)
			require.NoError(t, err)
			require.NotNil(t, first)
			assert.Equal(t, tc.first, first.Id)
			AppendUsedChannel(ctx, first.Id)
			param.IncreaseRetry()
			second, _, err := CacheGetRandomSatisfiedChannel(param)
			require.NoError(t, err)
			require.NotNil(t, second)
			assert.NotEqual(t, first.Id, second.Id)
		})
	}
}

func TestSmartRoutingUsesWeeklyModelMetrics(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	require.NoError(t, db.AutoMigrate(&model.PerfMetric{}))
	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`["vip"]`))
	for i, name := range []string{"measured", "cold"} {
		createChannelSelectAutoGroupsChannel(t, db, 5100+i*2, "default", name)
		createChannelSelectAutoGroupsChannel(t, db, 5101+i*2, "vip", name)
	}
	model.InitChannelCache()
	now := time.Now().Unix()
	require.NoError(t, db.Create(&[]model.PerfMetric{
		{ModelName: "measured", Group: "default", BucketTs: now, RequestCount: 10, SuccessCount: 1, TotalLatencyMs: 1000},
		{ModelName: "measured", Group: "vip", BucketTs: now, RequestCount: 10, SuccessCount: 10, TotalLatencyMs: 5000},
		{ModelName: "measured", Group: "vip", BucketTs: now - 8*86400, RequestCount: 200, SuccessCount: 0},
	}).Error)
	for _, tc := range []struct{ strategy, name, first string }{
		{"balanced", "measured", "vip"}, {"stability", "measured", "vip"}, {"speed", "measured", "default"}, {"cost", "measured", "default"},
		{"balanced", "cold", "default"}, {"stability", "cold", "vip"}, {"speed", "cold", "vip"},
	} {
		t.Run(tc.strategy+"/"+tc.name, func(t *testing.T) {
			ctx := newRequestAutoGroupsContext()
			common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
			common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
			common.SetContextKey(ctx, constant.ContextKeyTokenRouting, model.TokenRouting{Strategy: tc.strategy})
			param := &RetryParam{Ctx: ctx, TokenGroup: "auto", ModelName: tc.name}
			first, group, err := CacheGetRandomSatisfiedChannel(param)
			require.NoError(t, err)
			require.NotNil(t, first)
			assert.Equal(t, tc.first, group)
			param.IncreaseRetry()
			second, next, err := CacheGetRandomSatisfiedChannel(param)
			require.NoError(t, err)
			require.NotNil(t, second)
			assert.NotEqual(t, group, next)
		})
	}
}
