package service

import (
	"sync"
	"time"

	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

const (
	channelRoutingBucketSeconds = 300
	channelRoutingWindowBuckets = 12
	channelRoutingWindowSeconds = channelRoutingBucketSeconds * channelRoutingWindowBuckets
	channelRoutingPruneSeconds  = 2 * 3600
	channelRoutingMaxEntries    = 20000
)

type channelRoutingKey struct {
	model     string
	channelID int
}

type channelRoutingBucket struct {
	bucketTs  int64
	requests  int64
	successes int64
	latencyMs int64
	ttftSumMs int64
	ttftCount int64
}

type channelRoutingEntry struct {
	buckets             [channelRoutingWindowBuckets]channelRoutingBucket
	consecutiveFailures int
	lastUpdated         int64
}

// ChannelRoutingStats summarizes rolling 60-minute performance for one (model, channel).
type ChannelRoutingStats struct {
	Requests            int64
	Successes           int64
	SuccessRate         float64
	AvgLatencyMs        int64
	AvgTtftMs           int64
	ConsecutiveFailures int
}

var (
	channelRoutingMu    sync.RWMutex
	channelRoutingStore = make(map[channelRoutingKey]*channelRoutingEntry)
)

func normalizeChannelRoutingModel(modelName string) string {
	if key := ratio_setting.RoutingMatchModelName(modelName); key != "" {
		return key
	}
	return modelName
}

func RecordChannelRoutingOutcome(modelName string, channelID int, success bool, latencyMs int64, ttftMs int64, hasTtft bool) {
	if channelID <= 0 || modelName == "" {
		return
	}
	if latencyMs < 0 {
		latencyMs = 0
	}
	if ttftMs < 0 {
		ttftMs = 0
	}
	now := time.Now().Unix()
	bucketTs := now - now%channelRoutingBucketSeconds
	slot := (bucketTs / channelRoutingBucketSeconds) % channelRoutingWindowBuckets
	key := channelRoutingKey{
		model:     normalizeChannelRoutingModel(modelName),
		channelID: channelID,
	}

	channelRoutingMu.Lock()
	defer channelRoutingMu.Unlock()

	if len(channelRoutingStore) >= channelRoutingMaxEntries {
		cutoff := now - channelRoutingPruneSeconds
		for k, entry := range channelRoutingStore {
			if entry.lastUpdated < cutoff {
				delete(channelRoutingStore, k)
			}
		}
	}

	entry, ok := channelRoutingStore[key]
	if !ok {
		entry = &channelRoutingEntry{}
		channelRoutingStore[key] = entry
	}
	b := &entry.buckets[slot]
	if b.bucketTs != bucketTs {
		*b = channelRoutingBucket{bucketTs: bucketTs}
	}
	b.requests++
	if success {
		b.successes++
		entry.consecutiveFailures = 0
		b.latencyMs += latencyMs
		if hasTtft {
			b.ttftSumMs += ttftMs
			b.ttftCount++
		}
	} else {
		entry.consecutiveFailures++
	}
	entry.lastUpdated = now
}

func GetChannelRoutingStats(modelName string, channelID int) ChannelRoutingStats {
	if channelID <= 0 || modelName == "" {
		return ChannelRoutingStats{}
	}
	now := time.Now().Unix()
	minBucketTs := (now - now%channelRoutingBucketSeconds) - (channelRoutingWindowSeconds - channelRoutingBucketSeconds)
	key := channelRoutingKey{
		model:     normalizeChannelRoutingModel(modelName),
		channelID: channelID,
	}

	channelRoutingMu.RLock()
	entry, ok := channelRoutingStore[key]
	if !ok {
		channelRoutingMu.RUnlock()
		return ChannelRoutingStats{}
	}
	var totalReq, totalOk, totalLat, totalTtft, totalTtftCount int64
	for _, b := range entry.buckets {
		if b.bucketTs < minBucketTs || b.requests == 0 {
			continue
		}
		totalReq += b.requests
		totalOk += b.successes
		totalLat += b.latencyMs
		totalTtft += b.ttftSumMs
		totalTtftCount += b.ttftCount
	}
	consecutiveFailures := entry.consecutiveFailures
	channelRoutingMu.RUnlock()

	if totalReq == 0 {
		return ChannelRoutingStats{}
	}
	stats := ChannelRoutingStats{
		Requests:            totalReq,
		Successes:           totalOk,
		SuccessRate:         float64(totalOk) * 100 / float64(totalReq),
		ConsecutiveFailures: consecutiveFailures,
	}
	if totalOk > 0 {
		stats.AvgLatencyMs = totalLat / totalOk
	}
	if totalTtftCount > 0 {
		stats.AvgTtftMs = totalTtft / totalTtftCount
	}
	return stats
}

// ResetChannelRoutingMetrics clears in-memory channel routing metrics.
func ResetChannelRoutingMetrics() {
	channelRoutingMu.Lock()
	channelRoutingStore = make(map[channelRoutingKey]*channelRoutingEntry)
	channelRoutingMu.Unlock()
}
