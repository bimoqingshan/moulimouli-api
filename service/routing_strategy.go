package service

import (
	"cmp"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/gin-gonic/gin"
)

// Keep one ranking per request: a retry continues at the next index even if
// new samples arrive. Rebuild the allowed pool before applying that ranking.
func scheduledModelGroups(c *gin.Context, name, userGroup string) []string {
	groups, overridden := modelRoutePool(c, name, GetRequestAutoGroups(c, userGroup))
	if overridden || len(groups) < 2 {
		return groups
	}
	routing, _ := common.GetContextKeyType[model.TokenRouting](c, constant.ContextKeyTokenRouting)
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
			if m.AvgLatencyMs > 0 && m.SuccessRate > 0 {
				scores[m.Group] = -float64(m.AvgLatencyMs)
			}
		}
	}
	return scores
}
