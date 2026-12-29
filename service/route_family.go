package service

import (
	"cmp"
	"math"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/gin-gonic/gin"
)

type familyRoute struct {
	name, group string
	cost, score float64
	stats       *perfmetrics.GroupResult
}

// A comparison quote only. Use the same reference workload for all suppliers:
// 1K input + 1K output, one 1K image, or 5s of 720p video (108k tokens in
// the suppliers' examples). The selected model retains its own billing path.
func routeReferenceCost(p *model.Pricing, group string) (float64, error) {
	expr := p.BillingExpr
	key := p.RoutePlugins[group]
	if key != "" {
		expr = ""
		for _, v := range p.BillingPluginVariants {
			if v.PluginKey == key {
				expr = v.BillingExpr
				break
			}
		}
	}
	if expr == "" {
		if p.QuotaType == 1 && !p.PriceUnset {
			return p.ModelPrice, nil
		}
		return math.Inf(1), nil
	}
	req := billingexpr.RequestInput{Body: []byte(`{"resolution":"1k"}`)}
	if key != "" {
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
	if key == "" {
		price /= 1e6
	}
	return price, err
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
	var routes []familyRoute
	weekly := make(map[string][]perfmetrics.GroupResult)
	generation := jsplugin.DefaultRegistry.Generation()
	filters := []dto.ChannelFilter{{Kind: dto.FilterRequestPath, RequestPath: common.NormalizeRelayPath(c.Request.URL.Path)}}
	for _, group := range groups {
		for _, name := range members {
			p := available[name]
			if p == nil || !slices.Contains(p.EnableGroup, group) || !slices.Contains(ModelRouteGroups(c, name, pool), group) {
				continue
			}
			if plugin := p.RoutePlugins[group]; plugin != "" {
				bindings := generation.LookupEndpointCandidates(c.Request.Method, c.Request.URL.Path, name)
				if !slices.ContainsFunc(bindings, func(b jsplugin.ProtocolBinding) bool { return b.Plugin.Meta.Key == plugin }) {
					continue
				}
			}
			channels, err := model.GetSatisfiedChannelCandidates(group, name, filters)
			if err != nil {
				return "", err
			}
			if len(channels) == 0 {
				continue
			}
			r := familyRoute{name: name, group: group}
			if strategy == "balanced" || strategy == "speed" || strategy == "stability" {
				if _, loaded := weekly[name]; !loaded {
					result, err := perfmetrics.Query(perfmetrics.QueryParams{Model: name, AllowedGroups: groups, Hours: 7 * 24})
					if err != nil {
						logger.LogWarn(c, "Failed to read model route metrics for "+name+": "+err.Error())
					}
					weekly[name] = result.Groups
				}
				for i := range weekly[name] {
					if weekly[name][i].Group == group {
						r.stats = &weekly[name][i]
						break
					}
				}
			}
			if strategy == "cost" || strategy == "balanced" {
				cost, err := routeReferenceCost(p, group)
				if err != nil || math.IsNaN(cost) || cost < 0 {
					logger.LogWarn(c, "Invalid routing quote for "+name+" in "+group)
					cost = math.Inf(1)
				}
				r.cost = cost * GetUserGroupRatio(userGroup, group)
			}
			routes = append(routes, r)
		}
	}
	if len(routes) == 0 {
		return root, nil
	}
	selected, order := chooseFamilyRoute(routes, strategy, override)
	c.Set("familyRouteGroups:"+selected, order)
	return selected, nil
}

// An explicit model rule orders groups, not the IDs inside a group. The
// candidates arrive in group order, with the configured root/alias order
// breaking ties. Retries must keep the selected ID and its billing context.
func chooseFamilyRoute(routes []familyRoute, strategy string, orderedGroups bool) (string, []string) {
	if orderedGroups {
		for start := 0; start < len(routes); {
			end := start + 1
			for end < len(routes) && routes[end].group == routes[start].group {
				end++
			}
			rankFamilyRoutes(routes[start:end], strategy)
			start = end
		}
	} else {
		rankFamilyRoutes(routes, strategy)
	}
	selected := routes[0].name
	order := make([]string, 0)
	for _, r := range routes {
		if r.name == selected {
			order = append(order, r.group)
		}
	}
	return selected, order
}

func rankFamilyRoutes(routes []familyRoute, strategy string) {
	cheapest := math.Inf(1)
	for _, r := range routes {
		cheapest = min(cheapest, r.cost)
	}
	for i, r := range routes {
		s := r.stats
		switch strategy {
		case "cost":
			routes[i].score = -r.cost
		case "speed":
			if s == nil {
				continue
			}
			latency := s.AvgTtftMs
			if latency <= 0 {
				latency = s.AvgLatencyMs
			}
			routes[i].score = -1
			if s.SuccessRate > 0 && latency > 0 {
				routes[i].score = 1 / float64(latency)
			}
		case "stability":
			if s != nil {
				routes[i].score = s.SuccessRate
			}
		case "balanced":
			var health float64
			if s != nil {
				health = s.SuccessRate
			}
			price := 1.0
			if r.cost > 0 && !math.IsInf(cheapest, 1) {
				price = cheapest / r.cost
			}
			routes[i].score = 60*price + 0.4*health
		}
	}
	slices.SortStableFunc(routes, func(a, b familyRoute) int { return cmp.Compare(b.score, a.score) })
}
