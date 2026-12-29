package perfmetrics

import (
	"cmp"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/perf_metrics_setting"
)

type RouteDay struct {
	RequestCount int64   `json:"request_count"`
	SuccessRate  float64 `json:"success_rate"`
}

type RouteSummary struct {
	ModelName    string       `json:"model_name"`
	Group        string       `json:"group"`
	ChannelID    int          `json:"channel_id,omitempty"`
	RequestCount int64        `json:"request_count"`
	SuccessRate  float64      `json:"success_rate"`
	AvgLatencyMs int64        `json:"avg_latency_ms"`
	AvgTtftMs    int64        `json:"avg_ttft_ms"`
	AvgTps       float64      `json:"avg_tps"`
	Days         [7]*RouteDay `json:"days"`
}

type RouteMetrics struct {
	Enabled     bool           `json:"enabled"`
	WindowStart int64          `json:"window_start"`
	WindowEnd   int64          `json:"window_end"`
	Routes      []RouteSummary `json:"routes"`
}

// Match the scheduler's rolling window. Keep unrounded rates and sample
// weights so clients can combine just the routes visible to a particular key.
func QueryRoutes(groups []string) (RouteMetrics, error) {
	start, end := queryWindow(time.Now(), 7*24)
	result := RouteMetrics{
		Enabled:     perf_metrics_setting.GetSetting().Enabled,
		WindowStart: start, WindowEnd: end, Routes: []RouteSummary{},
	}
	if len(groups) == 0 {
		return result, nil
	}
	flushMu.RLock()
	defer flushMu.RUnlock()
	rows, err := model.GetRoutePerfMetrics(groups, start, end)
	if err != nil {
		return RouteMetrics{}, err
	}
	type route struct {
		model, group string
		channelID    int
	}
	type history struct {
		total counters
		days  [7]counters
	}
	histories := make(map[route]*history)
	add := func(k route, ts int64, value counters) {
		if value.requestCount == 0 {
			return
		}
		h := histories[k]
		if h == nil {
			h = &history{}
			histories[k] = h
		}
		h.total.add(value)
		h.days[(ts-start)/86400].add(value)
	}
	for _, row := range rows {
		value := counters{
			requestCount: row.RequestCount, successCount: row.SuccessCount,
			totalLatencyMs: row.TotalLatencyMs, ttftSumMs: row.TtftSumMs, ttftCount: row.TtftCount,
			outputTokens: row.OutputTokens, generationMs: row.GenerationMs,
		}
		add(route{row.ModelName, row.Group, row.ChannelID}, row.BucketTs, value)
		if row.ChannelID != 0 {
			// The persisted total also contains every channel sample. Leave
			// only genuinely unattributed history in the channel-less row.
			add(route{model: row.ModelName, group: row.Group}, row.BucketTs, counters{
				requestCount: -value.requestCount, successCount: -value.successCount,
				totalLatencyMs: -value.totalLatencyMs, ttftSumMs: -value.ttftSumMs, ttftCount: -value.ttftCount,
				outputTokens: -value.outputTokens, generationMs: -value.generationMs,
			})
		}
	}
	allowed := allowedGroupSet(groups)
	hotBuckets.Range(func(key, value any) bool {
		k := key.(bucketKey)
		if _, ok := allowed[k.group]; ok && k.bucketTs >= start && k.bucketTs <= end {
			add(route{k.model, k.group, k.channelID}, k.bucketTs, value.(*atomicBucket).snapshot())
		}
		return true
	})
	for key, h := range histories {
		total := h.total
		if total.requestCount == 0 {
			continue
		}
		summary := RouteSummary{
			ModelName: key.model, Group: key.group, ChannelID: key.channelID,
			RequestCount: total.requestCount, SuccessRate: successRate(total),
			AvgLatencyMs: avg(total.totalLatencyMs, total.requestCount),
			AvgTtftMs:    avg(total.ttftSumMs, total.ttftCount), AvgTps: avgTps(total),
		}
		for i, day := range h.days {
			if day.requestCount > 0 {
				summary.Days[i] = &RouteDay{RequestCount: day.requestCount, SuccessRate: successRate(day)}
			}
		}
		result.Routes = append(result.Routes, summary)
	}
	slices.SortFunc(result.Routes, func(a, b RouteSummary) int {
		return cmp.Or(cmp.Compare(a.ModelName, b.ModelName), cmp.Compare(a.Group, b.Group), cmp.Compare(a.ChannelID, b.ChannelID))
	})
	return result, nil
}
