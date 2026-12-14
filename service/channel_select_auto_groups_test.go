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
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}))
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

func TestMemberSharedChannelSelection(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	const name = "member-shared-model"
	createChannelSelectAutoGroupsChannel(t, db, 4601, "default", name)
	model.InitChannelCache()
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"member3":0.9}`))
	ctx := newRequestAutoGroupsContext()
	ctx.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "member3")
	channel, route, failure := SelectChannelForRequest(ctx, name, &RetryParam{Ctx: ctx, ModelName: name, TokenGroup: "member3"})
	require.Nil(t, failure)
	require.NotNil(t, channel)
	assert.Equal(t, 4601, channel.Id)
	assert.Equal(t, "default", route)
	assert.Equal(t, 0.9, GetUserGroupRatio(common.GetContextKeyString(ctx, constant.ContextKeyUserGroup), route))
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
