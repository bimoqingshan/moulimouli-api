package model

import (
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"testing"
	"time"
)

func TestCatalogUpdatesOnChannelChanges(t *testing.T) {
	resetPricingEndpointTestTables(t)
	previous := catalog
	t.Cleanup(func() { catalog = previous })
	path := filepath.Join(t.TempDir(), "history.json")
	require.NoError(t, StartCatalogHistory(path))
	insertPricingEndpointChannel(t, 1, constant.ChannelTypeOpenAI, dto.ChannelOtherSettings{})
	insertPricingEndpointAbility(t, 1, "existing")
	RefreshPricing()
	assert.Empty(t, CatalogChanges())
	insertPricingEndpointAbility(t, 1, "new-model")
	InitChannelCache()
	require.Len(t, CatalogChanges(), 1)
	first := CatalogChanges()[0]
	require.NotNil(t, first.After)
	assert.Equal(t, "new-model", first.After.ModelName)
	assert.Nil(t, first.Before)
	require.NoError(t, StartCatalogHistory(path))
	RefreshPricing()
	require.Len(t, CatalogChanges(), 1)
	assert.Equal(t, first.ID, CatalogChanges()[0].ID)
	require.NoError(t, DB.Where("model = ?", "new-model").Delete(&Ability{}).Error)
	InitChannelCache()
	require.Len(t, CatalogChanges(), 2)
	removal := CatalogChanges()[0]
	assert.Nil(t, removal.After)
	require.NotNil(t, removal.Before)
	assert.Equal(t, "new-model", removal.Before.ModelName)
	_, visible := removal.ForGroups(map[string]string{"other": ""})
	assert.False(t, visible)
}
func TestCatalogPriceChangesAndAudience(t *testing.T) {
	history := catalogHistory{path: filepath.Join(t.TempDir(), "history.json")}
	now := time.Unix(1700000000, 0)
	row := Pricing{ModelName: "sample", QuotaType: 1, ModelPrice: 1, EnableGroup: []string{"a", "b"}}
	require.NoError(t, history.publish([]Pricing{row}, now))
	row.Description = "edited"
	row.EnableGroup = []string{"b", "a"}
	require.NoError(t, history.publish([]Pricing{row}, now))
	assert.Empty(t, history.Changes)
	row.ModelPrice = 0
	row.EnableGroup = []string{"b", "c"}
	require.NoError(t, history.publish([]Pricing{row}, now))
	require.Len(t, history.Changes, 1)
	change := history.Changes[0]
	price, ok := change.ForGroups(map[string]string{"b": ""})
	require.True(t, ok)
	require.True(t, price.PriceChanged)
	assert.Equal(t, 1.0, price.Before.ModelPrice)
	assert.Zero(t, price.After.ModelPrice)
	assert.Equal(t, []string{"b"}, price.Before.EnableGroup)
	added, ok := change.ForGroups(map[string]string{"c": ""})
	require.True(t, ok)
	assert.Nil(t, added.Before)
	assert.False(t, added.PriceChanged)
	removed, ok := change.ForGroups(map[string]string{"a": ""})
	require.True(t, ok)
	assert.Nil(t, removed.After)
	assert.False(t, removed.PriceChanged)
	row.ModelPrice = 1
	require.NoError(t, history.publish([]Pricing{row}, now))
	require.Len(t, history.Changes, 2)
	assert.NotEqual(t, change.ID, history.Changes[0].ID)
}

func TestCatalogRoutePriceVisibility(t *testing.T) {
	before := Pricing{
		ModelName: "shared", EnableGroup: []string{"default", "internal"},
		ChannelRoutes: []PricingChannelRoute{
			{ChannelID: 1, Group: "default", PluginKey: "public"},
			{ChannelID: 2, Group: "internal", PluginKey: "private", BillingExpr: "1"},
		},
		BillingPluginVariants: []PricingPluginVariant{{PluginKey: "public"}, {PluginKey: "private"}},
	}
	after := before
	after.ChannelRoutes = append([]PricingChannelRoute(nil), before.ChannelRoutes...)
	after.ChannelRoutes[1].BillingExpr = "2"
	change := CatalogChange{Before: &before, After: &after, PriceChanged: true}
	guest, changed := change.ForGroups(map[string]string{"default": ""})
	assert.False(t, changed)
	assert.Equal(t, before.ChannelRoutes[:1], guest.After.ChannelRoutes)
	assert.Equal(t, before.BillingPluginVariants[:1], guest.After.BillingPluginVariants)
	member, changed := change.ForGroups(map[string]string{"default": "", "internal": ""})
	require.True(t, changed)
	assert.Len(t, member.After.ChannelRoutes, 2)
	assert.Len(t, member.After.BillingPluginVariants, 2)
}
