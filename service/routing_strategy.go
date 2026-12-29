package service

import (
	"cmp"
	"math"
	"math/rand"
	"slices"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
)

// EffectiveRequestRouting returns the routing rules active for this request:
// explicit token routing first, empty rules for explicit custom group snapshots,
// and otherwise the site-wide default strategy.
func EffectiveRequestRouting(c *gin.Context) model.TokenRouting {
	routing, _ := common.GetContextKeyType[model.TokenRouting](c, constant.ContextKeyTokenRouting)
	if routing.Strategy != "" || len(routing.Groups) > 0 {
		return routing
	}
	if _, ok := common.GetContextKey(c, constant.ContextKeyTokenAutoGroups); ok {
		return routing
	}
	strategy := setting.GetDefaultRoutingStrategy()
	if strategy != "inherit" {
		routing.Strategy = strategy
	}
	return routing
}

// Keep one ranking per request: a retry continues at the next index even if
// new samples arrive. Rebuild the allowed pool before applying that ranking.
func scheduledModelGroups(c *gin.Context, name, userGroup string) []string {
	groups, overridden := modelRoutePool(c, name, GetRequestAutoGroups(c, userGroup))
	if value, ok := c.Get("familyRoute:" + name); ok {
		selected := make([]string, 0, len(groups))
		for _, group := range value.(familySelection).groups {
			if slices.Contains(groups, group) {
				selected = append(selected, group)
			}
		}
		return selected
	}
	if overridden || len(groups) < 2 {
		return groups
	}
	routing := EffectiveRequestRouting(c)
	switch routing.Strategy {
	case "balanced", "speed", "stability":
	default:
		return groups
	}
	key := "routingScores:" + name
	scores, ok := c.Get(key)
	if !ok {
		result, err := perfmetrics.Query(perfmetrics.QueryParams{Model: name, AllowedGroups: groups, Hours: 7 * 24})
		if err != nil {
			logger.LogWarn(c, "Failed to read routing metrics, using base group order: "+err.Error())
		}
		scores = routeScores(routing.Strategy, userGroup, result.Groups)
		c.Set(key, scores)
	}
	ranks := scores.(map[string]float64)
	slices.SortStableFunc(groups, func(a, b string) int {
		left, hasLeft := ranks[a]
		right, hasRight := ranks[b]
		if hasLeft != hasRight {
			if hasLeft {
				return -1
			}
			return 1
		}
		return cmp.Compare(right, left)
	})
	return groups
}

func routeScores(strategy, userGroup string, metrics []perfmetrics.GroupResult) map[string]float64 {
	scores := make(map[string]float64, len(metrics))
	var cheapest float64
	if strategy == "balanced" {
		for i, m := range metrics {
			ratio := GetUserGroupRatio(userGroup, m.Group)
			if i == 0 || ratio < cheapest {
				cheapest = ratio
			}
		}
	}
	for _, m := range metrics {
		switch strategy {
		case "balanced":
			// Normalize against the cheapest measured route. Free routes get full price credit.
			price := 1.0
			if ratio := GetUserGroupRatio(userGroup, m.Group); ratio > 0 {
				price = cheapest / ratio
			}
			scores[m.Group] = 60*price + 0.4*m.SuccessRate
		case "stability":
			scores[m.Group] = m.SuccessRate
		case "speed":
			effLatency := m.AvgTtftMs
			if effLatency <= 0 {
				effLatency = m.AvgLatencyMs
			}
			if effLatency > 0 && m.SuccessRate > 0 {
				scores[m.Group] = -float64(effLatency)
			}
		}
	}
	return scores
}

func rankedStrategy(strategy string) bool {
	switch strategy {
	case "cost", "balanced", "stability", "speed":
		return true
	}
	return false
}

func selectChannelWithStrategy(
	c *gin.Context,
	group string,
	modelName string,
	retry int,
	filters []dto.ChannelFilter,
	strategy string,
) (*model.Channel, error) {
	if !rankedStrategy(strategy) {
		return model.GetRandomSatisfiedChannel(group, modelName, retry, filters)
	}
	candidates, err := model.GetSatisfiedChannelCandidates(group, modelName, filters)
	if err != nil || len(candidates) == 0 {
		return nil, err
	}
	// The family choice precedes plugin decoding. It is a preference, never
	// a pin: membership, endpoint and accepted-plugin filters still apply.
	var preferred int
	if value, ok := c.Get("familyRoute:" + modelName); ok && retry == 0 {
		plan := value.(familySelection)
		if plan.groups[0] == group {
			preferred = plan.channelID
		}
	}
	used := c.GetStringSlice("use_channel")
	routes := make([]channelRoute, 0, len(candidates))
	for _, ch := range candidates {
		if len(used) != 0 && slices.Contains(used, strconv.Itoa(ch.Id)) {
			continue
		}
		if ch.Id == preferred {
			return ch, nil
		}
		routes = append(routes, channelRoute{name: modelName, group: group, channel: ch})
	}
	switch len(routes) {
	case 0:
		return nil, nil
	case 1:
		return routes[0].channel, nil
	}
	var p *model.Pricing
	if strategy == "cost" || strategy == "balanced" {
		prices := model.GetPricing()
		for i := range prices {
			if prices[i].ModelName == modelName {
				p = &prices[i]
				break
			}
		}
	}
	for i := range routes {
		routes[i].measure(c, p, strategy, filters)
	}
	rankChannelRoutes(routes, strategy)
	return chooseTopRoute(routes, strategy).channel, nil
}

// Use the same reference prices and per-channel observations to rank aliases
// and providers. Group history cannot distinguish providers in one group.
func rankChannelRoutes(routes []channelRoute, strategy string) {
	if !rankedStrategy(strategy) {
		return
	}
	cheapest := math.Inf(1)
	var fastest int64
	for _, r := range routes {
		cheapest = min(cheapest, r.cost)
		latency := r.stats.effectiveLatency()
		if r.stats.SuccessRate > 0 && latency > 0 && (fastest == 0 || latency < fastest) {
			fastest = latency
		}
	}
	for i, r := range routes {
		score := -r.cost
		if strategy != "cost" {
			score = r.stats.score(strategy, fastest)
			if strategy == "balanced" {
				price := 1.0
				if r.cost > 0 && !math.IsInf(cheapest, 1) {
					price = cheapest / r.cost
				}
				score = 60*price + 0.4*score
			}
		}
		routes[i].score = score
	}
	slices.SortStableFunc(routes, func(a, b channelRoute) int { return cmp.Compare(b.score, a.score) })
}

func (s ChannelRoutingStats) effectiveLatency() int64 {
	if s.AvgTtftMs > 0 {
		return s.AvgTtftMs
	}
	return s.AvgLatencyMs
}

func (s ChannelRoutingStats) score(strategy string, fastest int64) float64 {
	if s.Requests == 0 {
		switch strategy {
		case "stability":
			return 80
		case "speed":
			return 50
		default:
			return 70
		}
	}
	health := max(s.SuccessRate-float64(min(s.ConsecutiveFailures*15, 60)), 0)
	if strategy == "stability" {
		return health
	}
	speed := 0.0
	if latency := s.effectiveLatency(); s.SuccessRate > 0 && latency > 0 {
		speed = 100 * float64(fastest) / float64(latency)
	}
	if strategy == "speed" {
		if speed == 0 {
			return -1
		}
		return math.Ldexp(speed, -s.ConsecutiveFailures)
	}
	return 0.6*health + 0.4*speed
}

// Performance samples allow a half-point tie. A price difference is always
// significant for cost, even when one request costs a fraction of a cent.
func chooseTopRoute(routes []channelRoute, strategy string) channelRoute {
	tolerance := 0.5
	if strategy == "cost" {
		tolerance = 0
	}
	priority := routes[0].channel.GetPriority()
	var top []channelRoute
	for _, route := range routes {
		if route.score < routes[0].score-tolerance {
			break
		}
		if p := route.channel.GetPriority(); p > priority {
			priority = p
			top = top[:0]
		}
		if route.channel.GetPriority() == priority {
			top = append(top, route)
		}
	}
	if len(top) == 1 {
		return top[0]
	}
	weight := 0
	for _, route := range top {
		weight += route.channel.GetWeight()
	}
	if weight == 0 {
		return top[rand.Intn(len(top))]
	}
	draw := rand.Intn(weight)
	for _, route := range top {
		draw -= route.channel.GetWeight()
		if draw < 0 {
			return route
		}
	}
	return top[0]
}
