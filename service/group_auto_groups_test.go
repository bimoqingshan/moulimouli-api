package service

import (
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func configureRequestAutoGroupsTest(t *testing.T) {
	t.Helper()
	originalMax := setting.GetMaxTokenAutoGroups()
	originalAutoGroups := setting.AutoGroups2JsonString()
	originalUsableGroups := setting.UserUsableGroups2JSONString()
	originalRatios := ratio_setting.GroupRatio2JSONString()
	require.NoError(t, setting.UpdateMaxTokenAutoGroups("2"))
	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`["vip","default","svip"]`))
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","vip":"VIP","svip":"SVIP"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":1,"svip":1}`))
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateMaxTokenAutoGroups(fmt.Sprintf("%d", originalMax)))
		require.NoError(t, setting.UpdateAutoGroupsByJsonString(originalAutoGroups))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(originalUsableGroups))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(originalRatios))
	})
}

func newRequestAutoGroupsContext() *gin.Context {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	return ctx
}

func TestGetRequestAutoGroupsInheritedListIsNotLimited(t *testing.T) {
	configureRequestAutoGroupsTest(t)
	ctx := newRequestAutoGroupsContext()

	groups := GetRequestAutoGroups(ctx, "default")

	assert.Equal(t, []string{"vip", "default", "svip"}, groups)
}

func TestGetRequestAutoGroupsFiltersBeforeApplyingCurrentLimit(t *testing.T) {
	configureRequestAutoGroupsTest(t)
	ctx := newRequestAutoGroupsContext()
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"revoked", "vip", "default", "svip"})
	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`[]`))

	groups := GetRequestAutoGroups(ctx, "default")

	assert.Equal(t, []string{"vip", "default"}, groups)
	require.NoError(t, setting.UpdateMaxTokenAutoGroups("1"))
	assert.Equal(t, []string{"vip"}, GetRequestAutoGroups(ctx, "default"))
}

func TestGetRequestAutoGroupsDoesNotFallBackAfterPermissionChange(t *testing.T) {
	configureRequestAutoGroupsTest(t)
	ctx := newRequestAutoGroupsContext()
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip"})
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default"}`))

	groups := GetRequestAutoGroups(ctx, "default")

	assert.Empty(t, groups)
}

func TestDefaultRoutingStrategyAndEffectiveAutoGroups(t *testing.T) {
	configureRequestAutoGroupsTest(t)
	originalStrategy := setting.GetDefaultRoutingStrategy()
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateDefaultRoutingStrategy(originalStrategy))
	})

	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`["vip"]`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":2,"svip":0.5}`))
	require.NoError(t, setting.UpdateDefaultRoutingStrategy("inherit"))
	assert.Equal(t, []string{"vip"}, GetUserEffectiveAutoGroups("default"))
	ctx := newRequestAutoGroupsContext()
	assert.Equal(t, []string{"vip"}, GetRequestAutoGroups(ctx, "default"))

	require.NoError(t, setting.UpdateDefaultRoutingStrategy("balanced"))
	assert.Equal(t, []string{"vip", "default", "svip"}, GetUserEffectiveAutoGroups("default"))
	assert.Equal(t, []string{"svip", "default", "vip"}, GetRequestAutoGroups(ctx, "default"))

	require.NoError(t, setting.UpdateDefaultRoutingStrategy("cost"))
	assert.Equal(t, []string{"svip", "default", "vip"}, GetRequestAutoGroups(ctx, "default"))
	common.SetContextKey(ctx, constant.ContextKeyTokenRouting, model.TokenRouting{
		Models: map[string][]string{"root": {"vip", "svip"}},
	})
	assert.Equal(t, "cost", EffectiveRequestRouting(ctx).Strategy)
	pool := GetRequestAutoGroups(ctx, "default")
	assert.Equal(t, []string{"vip", "svip"}, ModelRouteGroups(ctx, "root", pool))
	assert.Equal(t, []string{"svip", "default", "vip"}, ModelRouteGroups(ctx, "other", pool))

	// Explicit per-token custom group snapshots are never overridden by DefaultRoutingStrategy.
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip"})
	assert.Empty(t, EffectiveRequestRouting(ctx).Strategy)
	assert.Equal(t, []string{"vip"}, GetRequestAutoGroups(ctx, "default"))

	// Pure route groups: no hidden member group redirection.
	assert.Equal(t, 1.0, GetUserGroupRatio("economy", "default"))
	assert.NoError(t, setting.ValidateDefaultRoutingStrategy("balanced"))
	assert.Error(t, setting.ValidateDefaultRoutingStrategy("unknown_strategy"))
}
