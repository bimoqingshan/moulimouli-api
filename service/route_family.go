package service

import (
	"math"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/gin-gonic/gin"
)

type channelRoute struct {
	name, group string
	channel     *model.Channel
	cost, score float64
	stats       ChannelRoutingStats
}

type familySelection struct {
	groups    []string
	channelID int
}

// A New API or legacy channel may implement a task endpoint for one model
// and relay other requests normally. Match the accepted candidates in the
// same order used for execution, including after a plugin retry.
func taskQuoteProvider(c *gin.Context, channel *model.Channel, filters []dto.ChannelFilter) string {
	for i := len(filters) - 1; i >= 0; i-- {
		f := filters[i]
		if f.Kind != dto.FilterTaskPluginIdentity && f.Kind != dto.FilterTaskPluginEndpoint {
			continue
		}
		if f.TaskPluginRelayOnly || len(f.TaskPluginKeys) == 0 {
			return ""
		}
		if channel.Type == constant.ChannelTypeTaskPlugin || channel.Type == constant.ChannelTypeNewAPI {
			settings := channel.GetSetting()
			for _, key := range f.TaskPluginKeys {
				if settings.BindsTaskPlugin(key) {
					return key
				}
			}
			return ""
		}
		if !slices.Contains(f.TaskPluginChannelTypes, channel.Type) {
			return ""
		}
		generation := jsplugin.DefaultRegistry.Generation()
		if pinned, ok := c.Get(jsplugin.ContextKeyPinnedPlugin); ok {
			generation = pinned.(jsplugin.PinnedPlugin).Generation
		}
		for _, key := range f.TaskPluginKeys {
			if plugin, ok := generation.Get(key); ok && slices.Contains(plugin.Meta.ChannelTypes, channel.Type) {
				return key
			}
		}
		return ""
	}
	return ""
}

// A comparison quote only. Use the same reference workload for all suppliers:
// 1K input + 1K output, one 1K image, or 5s of 720p video (108k tokens in
// the suppliers' examples). The selected model retains its own billing path.
func routeReferenceCost(p *model.Pricing, group string, channelID int, plugin string) (float64, error) {
	i := slices.IndexFunc(p.ChannelRoutes, func(r model.PricingChannelRoute) bool {
		return r.ChannelID == channelID && r.Group == group
	})
	if i < 0 {
		return math.Inf(1), nil
	}
	route := p.ChannelRoutes[i]
	expr := route.BillingExpr
	if plugin != route.PluginKey {
		expr = p.BillingExpr
		if plugin != "" {
			for _, variant := range p.BillingPluginVariants {
				if variant.PluginKey == plugin {
					expr = variant.BillingExpr
					break
				}
			}
		} else if override, ok := billing_setting.GetChannelBillingExpr(channelID, p.ModelName); ok {
			expr = override
		}
	}
	if expr == "" {
		if p.QuotaType == 1 && !p.PriceUnset {
			return p.ModelPrice, nil
		}
		return math.Inf(1), nil
	}
	req := billingexpr.RequestInput{Body: []byte(`{"resolution":"1k"}`)}
	if plugin != "" {
		resolution := "720p"
		if slices.Contains(p.SupportedEndpointTypes, constant.EndpointTypeImageGeneration) {
			resolution = "1k"
		}
		req.Usage = map[string]any{
			"seconds": 5.0, "count": 1.0, "image_count": 1.0, "tokens": 108000.0,
			"resolution": resolution, "reference_seconds": 0.0, "reference_video": "no", "video_input": "none",
		}
	}
	price, _, err := billingexpr.RunExprWithRequest(expr, billingexpr.TokenParams{P: 1000, C: 1000, Len: 1000}, req)
	if plugin == "" {
		price /= 1e6
	}
	return price, err
}

func (r *channelRoute) measure(c *gin.Context, p *model.Pricing, strategy string, filters []dto.ChannelFilter) {
	if strategy == "speed" || strategy == "stability" || strategy == "balanced" {
		r.stats = GetChannelRoutingStats(r.name, r.channel.Id)
	}
	if strategy != "cost" && strategy != "balanced" {
		return
	}
	r.cost = math.Inf(1)
	if p == nil {
		return
	}
	price, err := routeReferenceCost(p, r.group, r.channel.Id, taskQuoteProvider(c, r.channel, filters))
	if err != nil {
		logger.LogWarn(c, "Invalid routing quote for "+r.name+": "+err.Error())
		return
	}
	if price >= 0 && !math.IsInf(price, 1) {
		r.cost = price * GetUserGroupRatio(common.GetContextKeyString(c, constant.ContextKeyUserGroup), r.group)
	}
}

// Resolve the concrete ID before endpoint ownership, validation and pricing.
// A retry can only reuse the prepared payload on routes for that concrete ID.
func SelectFamilyRoute(c *gin.Context, root string, members []string) (string, error) {
	userGroup := common.GetContextKeyString(c, constant.ContextKeyUserGroup)
	pool := GetRequestAutoGroups(c, userGroup)
	groups, override := modelRoutePool(c, root, pool)
	strategy := EffectiveRequestRouting(c).Strategy
	available := make(map[string]*model.Pricing, len(members))
	pricing := model.GetPricing()
	for i := range pricing {
		if pricing[i].RouteRoot == root {
			available[pricing[i].ModelName] = &pricing[i]
		}
	}
	var routes []channelRoute
	generation := jsplugin.DefaultRegistry.Generation()
	path := common.NormalizeRelayPath(c.Request.URL.Path)
	filters := slices.Clone(GetChannelConstraints(c).Filters)
	filters = append(filters, dto.ChannelFilter{Kind: dto.FilterRequestPath, RequestPath: path})
	for _, group := range groups {
		for _, name := range members {
			p := available[name]
			if p == nil || !slices.Contains(p.EnableGroup, group) || !slices.Contains(ModelRouteGroups(c, name, pool), group) {
				continue
			}
			endpointFilter := dto.ChannelFilter{Kind: dto.FilterTaskPluginIdentity, RequestPath: path}
			if generation != nil {
				if endpoint, ok := LookupTaskPluginEndpoint(generation, c.Request.Method, path, name); ok {
					endpointFilter = TaskPluginEndpointFilter(endpoint, path)
				}
			}
			eligible := append(filters, endpointFilter)
			channels, err := model.GetSatisfiedChannelCandidates(group, name, eligible)
			if err != nil {
				return "", err
			}
			for _, channel := range channels {
				r := channelRoute{name: name, group: group, channel: channel}
				r.measure(c, p, strategy, eligible)
				routes = append(routes, r)
			}
		}
	}
	if len(routes) == 0 {
		return root, nil
	}
	selected, plan := chooseFamilyRoute(routes, strategy, override)
	c.Set("familyRoute:"+selected, plan)
	return selected, nil
}

// A model rule orders groups, not the IDs inside a group. After a model is
// chosen, later attempts can only use other channels for that same ID.
func chooseFamilyRoute(routes []channelRoute, strategy string, orderedGroups bool) (string, familySelection) {
	first := routes
	if orderedGroups {
		for start := 0; start < len(routes); {
			end := start + 1
			for end < len(routes) && routes[end].group == routes[start].group {
				end++
			}
			rankChannelRoutes(routes[start:end], strategy)
			if start == 0 {
				first = routes[:end]
			}
			start = end
		}
	} else {
		rankChannelRoutes(routes, strategy)
	}
	selected := first[0]
	var plan familySelection
	if rankedStrategy(strategy) {
		selected = chooseTopRoute(first, strategy)
		plan.channelID = selected.channel.Id
	}
	plan.groups = []string{selected.group}
	for _, r := range routes {
		if r.name == selected.name && !slices.Contains(plan.groups, r.group) {
			plan.groups = append(plan.groups, r.group)
		}
	}
	return selected.name, plan
}
