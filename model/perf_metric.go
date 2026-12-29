package model

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PerfMetric stores aggregated relay performance metrics for the model square.
type PerfMetric struct {
	Id             int    `json:"id" gorm:"primaryKey"`
	ModelName      string `json:"model_name" gorm:"size:128;uniqueIndex:idx_perf_model_group_bucket,priority:1"`
	Group          string `json:"group" gorm:"column:group;size:64;uniqueIndex:idx_perf_model_group_bucket,priority:2"`
	BucketTs       int64  `json:"bucket_ts" gorm:"uniqueIndex:idx_perf_model_group_bucket,priority:3;index:idx_perf_bucket_ts"`
	RequestCount   int64  `json:"-" gorm:"default:0"`
	SuccessCount   int64  `json:"-" gorm:"default:0"`
	TotalLatencyMs int64  `json:"-" gorm:"default:0"`
	TtftSumMs      int64  `json:"-" gorm:"default:0"`
	TtftCount      int64  `json:"-" gorm:"default:0"`
	OutputTokens   int64  `json:"-" gorm:"default:0"`
	GenerationMs   int64  `json:"-" gorm:"default:0"`
}

func (PerfMetric) TableName() string {
	return "perf_metrics"
}

// PerfChannelMetric is the attributed part of a PerfMetric bucket. Existing
// totals and samples recorded without a channel have no matching detail.
type PerfChannelMetric struct {
	ModelName      string `gorm:"size:128;primaryKey"`
	Group          string `gorm:"column:group;size:64;primaryKey"`
	BucketTs       int64  `gorm:"primaryKey;autoIncrement:false;index:idx_perf_channel_bucket_ts"`
	ChannelID      int    `gorm:"primaryKey;autoIncrement:false"`
	RequestCount   int64
	SuccessCount   int64
	TotalLatencyMs int64
	TtftSumMs      int64
	TtftCount      int64
	OutputTokens   int64
	GenerationMs   int64
}

func UpsertPerfMetric(metric *PerfMetric) error {
	return UpsertPerfMetricForChannel(metric, 0)
}

// UpsertPerfMetricForChannel commits the total and its breakdown together.
// Older readers keep using just the total and never count a channel twice.
func UpsertPerfMetricForChannel(metric *PerfMetric, channelID int) error {
	if metric == nil || metric.RequestCount == 0 {
		return nil
	}
	columns := []clause.Column{{Name: "model_name"}, {Name: "group"}, {Name: "bucket_ts"}}
	total := clause.OnConflict{Columns: columns, DoUpdates: perfMetricIncrements("perf_metrics", metric)}
	if channelID == 0 {
		return DB.Clauses(total).Create(metric).Error
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(total).Create(metric).Error; err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   append(columns, clause.Column{Name: "channel_id"}),
			DoUpdates: perfMetricIncrements("perf_channel_metrics", metric),
		}).Create(&PerfChannelMetric{
			ModelName: metric.ModelName, Group: metric.Group, BucketTs: metric.BucketTs, ChannelID: channelID,
			RequestCount: metric.RequestCount, SuccessCount: metric.SuccessCount,
			TotalLatencyMs: metric.TotalLatencyMs, TtftSumMs: metric.TtftSumMs, TtftCount: metric.TtftCount,
			OutputTokens: metric.OutputTokens, GenerationMs: metric.GenerationMs,
		}).Error
	})
}

func perfMetricIncrements(table string, metric *PerfMetric) clause.Set {
	return clause.Assignments(map[string]any{
		"request_count":    gorm.Expr(table+".request_count + ?", metric.RequestCount),
		"success_count":    gorm.Expr(table+".success_count + ?", metric.SuccessCount),
		"total_latency_ms": gorm.Expr(table+".total_latency_ms + ?", metric.TotalLatencyMs),
		"ttft_sum_ms":      gorm.Expr(table+".ttft_sum_ms + ?", metric.TtftSumMs),
		"ttft_count":       gorm.Expr(table+".ttft_count + ?", metric.TtftCount),
		"output_tokens":    gorm.Expr(table+".output_tokens + ?", metric.OutputTokens),
		"generation_ms":    gorm.Expr(table+".generation_ms + ?", metric.GenerationMs),
	})
}

func GetPerfMetrics(modelName string, group string, startTs int64, endTs int64) ([]PerfMetric, error) {
	var metrics []PerfMetric
	query := DB.Model(&PerfMetric{}).
		Where("model_name = ? AND bucket_ts >= ? AND bucket_ts <= ?", modelName, startTs, endTs)
	if group != "" {
		query = query.Where(commonGroupCol+" = ?", group)
	}
	err := query.Order("bucket_ts ASC").Find(&metrics).Error
	return metrics, err
}

// Read both dimensions in one snapshot. Channel zero denotes the full total,
// including historical samples that predate the channel breakdown.
func GetRoutePerfMetrics(groups []string, startTs, endTs int64) ([]PerfChannelMetric, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	columns := "model_name, " + commonGroupCol + ", bucket_ts, request_count, success_count, total_latency_ms, ttft_sum_ms, ttft_count, output_tokens, generation_ms"
	window := commonGroupCol + " IN ? AND bucket_ts >= ? AND bucket_ts <= ?"
	totals := DB.Model(&PerfMetric{}).Select("0 AS channel_id, "+columns).Where(window, groups, startTs, endTs)
	channels := DB.Model(&PerfChannelMetric{}).Select("channel_id, "+columns).Where(window, groups, startTs, endTs)
	var rows []PerfChannelMetric
	err := DB.Raw("? UNION ALL ?", totals, channels).Scan(&rows).Error
	return rows, err
}

type PerfMetricSummary struct {
	ModelName      string `json:"model_name"`
	RequestCount   int64  `json:"request_count"`
	SuccessCount   int64  `json:"success_count"`
	TotalLatencyMs int64  `json:"total_latency_ms"`
	OutputTokens   int64  `json:"output_tokens"`
	GenerationMs   int64  `json:"generation_ms"`
}

type PerfMetricSummaryBucket struct {
	ModelName      string `json:"model_name"`
	BucketTs       int64  `json:"bucket_ts"`
	RequestCount   int64  `json:"request_count"`
	SuccessCount   int64  `json:"success_count"`
	TotalLatencyMs int64  `json:"total_latency_ms"`
	OutputTokens   int64  `json:"output_tokens"`
	GenerationMs   int64  `json:"generation_ms"`
}

func GetPerfMetricsSummaryAll(startTs int64, endTs int64, groups []string) ([]PerfMetricSummary, error) {
	var summaries []PerfMetricSummary
	query := DB.Model(&PerfMetric{}).
		Select("model_name, SUM(request_count) as request_count, SUM(success_count) as success_count, SUM(total_latency_ms) as total_latency_ms, SUM(output_tokens) as output_tokens, SUM(generation_ms) as generation_ms").
		Where("bucket_ts >= ? AND bucket_ts <= ?", startTs, endTs)
	if groups != nil {
		if len(groups) == 0 {
			return summaries, nil
		}
		query = query.Where(commonGroupCol+" IN ?", groups)
	}
	err := query.
		Group("model_name").
		Having("SUM(request_count) > 0").
		Find(&summaries).Error
	return summaries, err
}

func GetPerfMetricsSummaryBucketsAll(startTs int64, endTs int64, groups []string) ([]PerfMetricSummaryBucket, error) {
	var summaries []PerfMetricSummaryBucket
	query := DB.Model(&PerfMetric{}).
		Select("model_name, bucket_ts, SUM(request_count) as request_count, SUM(success_count) as success_count, SUM(total_latency_ms) as total_latency_ms, SUM(output_tokens) as output_tokens, SUM(generation_ms) as generation_ms").
		Where("bucket_ts >= ? AND bucket_ts <= ?", startTs, endTs)
	if groups != nil {
		if len(groups) == 0 {
			return summaries, nil
		}
		query = query.Where(commonGroupCol+" IN ?", groups)
	}
	err := query.
		Group("model_name, bucket_ts").
		Having("SUM(request_count) > 0").
		Order("bucket_ts ASC").
		Find(&summaries).Error
	return summaries, err
}

// GetRecentPerfMetricSuccessBuckets reads the latest nonempty hours within
// the supplied history window, independently of the summary's reporting window.
func GetRecentPerfMetricSuccessBuckets(modelName string, startTs int64, endTs int64, groups []string, limit int) ([]PerfMetricSummaryBucket, error) {
	if modelName == "" || limit <= 0 || (groups != nil && len(groups) == 0) {
		return nil, nil
	}
	const hourBucket = "bucket_ts - (bucket_ts % 3600)"
	query := DB.Model(&PerfMetric{}).
		Select("model_name, "+hourBucket+" AS bucket_ts, SUM(request_count) AS request_count, SUM(success_count) AS success_count").
		Where("model_name = ? AND bucket_ts >= ? AND bucket_ts <= ? AND request_count > 0", modelName, startTs, endTs)
	if groups != nil {
		query = query.Where(commonGroupCol+" IN ?", groups)
	}
	var buckets []PerfMetricSummaryBucket
	err := query.Group("model_name, " + hourBucket).
		Order("bucket_ts DESC").Limit(limit).Find(&buckets).Error
	return buckets, err
}

func DeletePerfMetricsBefore(cutoffTs int64) error {
	if cutoffTs <= 0 {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("bucket_ts < ?", cutoffTs).Delete(&PerfMetric{}).Error; err != nil {
			return err
		}
		return tx.Where("bucket_ts < ?", cutoffTs).Delete(&PerfChannelMetric{}).Error
	})
}

func PerfMetricStartTime(hours int) int64 {
	if hours <= 0 {
		hours = 24
	}
	return time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
}
