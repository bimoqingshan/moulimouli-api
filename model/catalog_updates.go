package model

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// Catalog changes are published only from completed pricing snapshots. The
// previous groups are needed to show removals to the right audience.
type CatalogChange struct {
	ID           string   `json:"id"`
	PublishedAt  int64    `json:"published_at"`
	Before       *Pricing `json:"before,omitempty"`
	After        *Pricing `json:"after,omitempty"`
	PriceChanged bool     `json:"price_changed,omitempty"`
}

type catalogHistory struct {
	path    string
	Models  map[string]Pricing `json:"models"`
	Changes []CatalogChange    `json:"changes"`
}

// Protected by updatePricingLock, including the on-disk snapshot replacement.
var catalog *catalogHistory

func refreshCatalogAfterChannelChange() {
	updatePricingLock.Lock()
	enabled := catalog != nil
	updatePricingLock.Unlock()
	if enabled {
		RefreshPricing()
	}
}

func StartCatalogHistory(path string) error {
	updatePricingLock.Lock()
	defer updatePricingLock.Unlock()
	history := &catalogHistory{path: path}
	data, err := os.ReadFile(path)
	if err == nil {
		if err = common.Unmarshal(data, history); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	catalog = history
	return nil
}

func CatalogChanges() []CatalogChange {
	updatePricingLock.Lock()
	defer updatePricingLock.Unlock()
	if catalog == nil {
		return nil
	}
	return catalog.Changes
}

// Keep the public price fields. Neither metadata edits nor a different order
// of channels, plugins or groups should trigger a price alert.
func catalogPrice(p Pricing) Pricing {
	p.Description, p.Icon, p.Tags, p.PricingVersion = "", "", "", ""
	p.VendorID = 0
	p.SupportedEndpointTypes = nil
	p.EnableGroup = slices.Sorted(slices.Values(p.EnableGroup))
	p.BillingPluginVariants = slices.Clone(p.BillingPluginVariants)
	slices.SortFunc(p.BillingPluginVariants, func(a, b PricingPluginVariant) int { return cmp.Compare(a.PluginKey, b.PluginKey) })
	return p
}

func sameCatalogPrice(a, b Pricing) bool {
	a.EnableGroup, b.EnableGroup = nil, nil
	a.BillingUsageSchema, b.BillingUsageSchema = nil, nil
	a.BillingUsageExamples, b.BillingUsageExamples = nil, nil
	if len(a.ChannelRoutes) > 0 && len(b.ChannelRoutes) > 0 {
		if !slices.Equal(a.ChannelRoutes, b.ChannelRoutes) {
			return false
		}
	} else if !reflect.DeepEqual(a.RouteBillingExpr, b.RouteBillingExpr) {
		return false
	}
	a.ChannelRoutes, b.ChannelRoutes = nil, nil
	a.RouteBillingExpr, b.RouteBillingExpr = nil, nil
	a.RoutePlugins, b.RoutePlugins = nil, nil
	if len(a.BillingPluginVariants) != len(b.BillingPluginVariants) {
		return false
	}
	for i, variant := range a.BillingPluginVariants {
		other := b.BillingPluginVariants[i]
		if variant.PluginKey != other.PluginKey || variant.BillingMode != other.BillingMode || variant.BillingExpr != other.BillingExpr {
			return false
		}
	}
	a.BillingPluginVariants, b.BillingPluginVariants = nil, nil
	if a.BillingExpr != "" || b.BillingExpr != "" {
		return a.BillingExpr == b.BillingExpr
	}
	if a.QuotaType == 1 || b.QuotaType == 1 {
		return a.QuotaType == b.QuotaType && a.ModelPrice == b.ModelPrice
	}
	return reflect.DeepEqual(a, b)
}

func (h *catalogHistory) publish(prices []Pricing, now time.Time) error {
	current := make(map[string]Pricing, len(prices))
	for _, p := range prices {
		current[p.ModelName] = catalogPrice(p)
	}
	if reflect.DeepEqual(h.Models, current) {
		return nil
	}
	var changes []CatalogChange
	if h.Models != nil {
		for name, after := range current {
			before, found := h.Models[name]
			if !found {
				changes = append(changes, CatalogChange{After: &after})
				continue
			}
			changed := !sameCatalogPrice(before, after)
			if changed || !slices.Equal(before.EnableGroup, after.EnableGroup) {
				changes = append(changes, CatalogChange{Before: &before, After: &after, PriceChanged: changed})
			}
		}
		for name := range h.Models {
			if _, ok := current[name]; !ok {
				before := h.Models[name]
				changes = append(changes, CatalogChange{Before: &before})
			}
		}
	}
	for i := range changes {
		changes[i].ID = common.GetUUID()
		changes[i].PublishedAt = now.Unix()
	}
	// Keep the entire latest batch even after a bulk catalog import.
	changes = append(changes, h.Changes[:min(len(h.Changes), max(0, 100-len(changes)))]...)
	next := catalogHistory{path: h.path, Models: current, Changes: changes}
	data, err := common.Marshal(next)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(h.path), 0700); err != nil {
		return err
	}
	temp := h.path + ".tmp"
	if err = os.WriteFile(temp, data, 0600); err != nil {
		return err
	}
	if err = os.Rename(temp, h.path); err != nil {
		return err
	}
	*h = next
	return nil
}

// ForGroups compares the two sides independently. Moving a model between
// groups is a listing for one audience and a removal for the other.
func (change CatalogChange) ForGroups(groups map[string]string) (CatalogChange, bool) {
	change.Before = visibleCatalogPrice(change.Before, groups)
	change.After = visibleCatalogPrice(change.After, groups)
	if change.Before == nil || change.After == nil {
		change.PriceChanged = false
		return change, change.Before != change.After
	}
	if change.PriceChanged {
		change.PriceChanged = !sameCatalogPrice(*change.Before, *change.After)
	}
	return change, change.PriceChanged
}

// Keep per-route prices scoped to the same audience as the routes.
func (p *Pricing) FilterRoutePrices() {
	if len(p.ChannelRoutes) > 0 {
		visible := make([]PricingChannelRoute, 0, len(p.ChannelRoutes))
		for _, route := range p.ChannelRoutes {
			if slices.Contains(p.EnableGroup, route.Group) {
				visible = append(visible, route)
			}
		}
		if len(visible) != len(p.ChannelRoutes) && len(p.BillingPluginVariants) > 0 {
			variants := make([]PricingPluginVariant, 0, len(p.BillingPluginVariants))
			for _, variant := range p.BillingPluginVariants {
				if slices.ContainsFunc(visible, func(r PricingChannelRoute) bool { return r.PluginKey == variant.PluginKey }) {
					variants = append(variants, variant)
				}
			}
			p.BillingPluginVariants = variants
		}
		p.ChannelRoutes = visible
	}
	if len(p.RouteBillingExpr) > 0 {
		prices := make(map[string]string, len(p.EnableGroup))
		for _, group := range p.EnableGroup {
			if expr, ok := p.RouteBillingExpr[group]; ok {
				prices[group] = expr
			}
		}
		p.RouteBillingExpr = prices
	}
	if len(p.RoutePlugins) > 0 {
		plugins := make(map[string]string, len(p.EnableGroup))
		for _, group := range p.EnableGroup {
			if key, ok := p.RoutePlugins[group]; ok {
				plugins[group] = key
			}
		}
		p.RoutePlugins = plugins
	}
}

func visibleCatalogPrice(price *Pricing, groups map[string]string) *Pricing {
	if price == nil || len(groups) == 0 {
		return nil
	}
	visible := *price
	visible.EnableGroup = nil
	for _, name := range price.EnableGroup {
		if _, ok := groups[name]; ok || name == "all" {
			visible.EnableGroup = append(visible.EnableGroup, name)
		}
	}
	if len(visible.EnableGroup) == 0 {
		return nil
	}
	visible.FilterRoutePrices()
	return &visible
}
