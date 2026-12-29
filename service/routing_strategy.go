package service

import (
	"cmp"
	"math"
	"math/rand"
	"slices"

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
	if order, ok := c.Get("familyRouteGroups:" + name); ok {
		selected := make([]string, 0, len(groups))
		for _, group := range order.([]string) {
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

func selectChannelWithStrategy(
	c *gin.Context,
	group string,
	modelName string,
	retry int,
	filters []dto.ChannelFilter,
	strategy string,
) (*model.Channel, error) {
	switch strategy {
	case "balanced", "stability", "speed":
	default:
		return model.GetRandomSatisfiedChannel(group, modelName, retry, filters)
	}

	candidates, err := model.GetSatisfiedChannelCandidates(group, modelName, filters)
	if err != nil || len(candidates) == 0 {
		return nil, err
	}

	usedSlice := c.GetStringSlice("use_channel")
	usedIDs := make(map[int]struct{}, len(usedSlice))
	for _, raw := range usedSlice {
		var id int
		for i := range len(raw) {
			ch := raw[i]
			if ch < '0' || ch > '9' {
				id = 0
				break
			}
			id = id*10 + int(ch-'0')
		}
		if id > 0 {
			usedIDs[id] = struct{}{}
		}
	}

	untried := make([]*model.Channel, 0, len(candidates))
	for _, ch := range candidates {
		if _, used := usedIDs[ch.Id]; !used {
			untried = append(untried, ch)
		}
	}
	if len(untried) == 0 {
		if retry > 0 {
			return nil, nil
		}
		untried = candidates
	}
	if len(untried) == 1 {
		return untried[0], nil
	}

	statsList := make([]ChannelRoutingStats, len(untried))
	var fastestLat int64
	for i, ch := range untried {
		stats := GetChannelRoutingStats(modelName, ch.Id)
		statsList[i] = stats
		if stats.Requests == 0 || stats.SuccessRate <= 0 {
			continue
		}
		effLat := stats.AvgTtftMs
		if effLat <= 0 {
			effLat = stats.AvgLatencyMs
		}
		if effLat > 0 && (fastestLat == 0 || effLat < fastestLat) {
			fastestLat = effLat
		}
	}

	scores := make([]float64, len(untried))
	topScore := math.Inf(-1)
	for i, stats := range statsList {
		var score float64
		if stats.Requests == 0 {
			switch strategy {
			case "stability":
				score = 80.0
			case "speed":
				score = 50.0
			default: // balanced
				score = 70.0
			}
		} else {
			penalty := float64(min(stats.ConsecutiveFailures*15, 60))
			effLat := stats.AvgTtftMs
			if effLat <= 0 {
				effLat = stats.AvgLatencyMs
			}
			switch strategy {
			case "stability":
				score = max(stats.SuccessRate-penalty, 0)
			case "speed":
				if stats.SuccessRate > 0 && effLat > 0 && fastestLat > 0 {
					score = (100.0 * float64(fastestLat) / float64(effLat)) * math.Pow(0.5, float64(stats.ConsecutiveFailures))
				} else {
					score = -1.0
				}
			default: // balanced
				health := max(stats.SuccessRate-penalty, 0)
				speed := 0.0
				if stats.SuccessRate > 0 && effLat > 0 && fastestLat > 0 {
					speed = 100.0 * float64(fastestLat) / float64(effLat)
				}
				score = 0.6*health + 0.4*speed
			}
		}
		scores[i] = score
		if score > topScore {
			topScore = score
		}
	}

	topTier := make([]*model.Channel, 0, len(untried))
	var topPriority int64
	hasPriority := false
	for i, ch := range untried {
		if topScore-scores[i] > 0.5 {
			continue
		}
		priority := ch.GetPriority()
		if !hasPriority || priority > topPriority {
			topPriority = priority
			hasPriority = true
			topTier = topTier[:0]
			topTier = append(topTier, ch)
		} else if priority == topPriority {
			topTier = append(topTier, ch)
		}
	}
	if len(topTier) == 1 {
		return topTier[0], nil
	}

	sumWeight := 0
	for _, ch := range topTier {
		sumWeight += ch.GetWeight()
	}
	smoothingFactor := 1
	smoothingAdjustment := 0
	if sumWeight == 0 {
		sumWeight = len(topTier) * 100
		smoothingAdjustment = 100
	} else if sumWeight/len(topTier) < 10 {
		smoothingFactor = 100
	}
	totalWeight := sumWeight * smoothingFactor
	randomWeight := rand.Intn(totalWeight)
	for _, ch := range topTier {
		randomWeight -= ch.GetWeight()*smoothingFactor + smoothingAdjustment
		if randomWeight < 0 {
			return ch, nil
		}
	}
	return topTier[0], nil
}
