package controller

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	maxChannelMarkupPercent       = 10000
	minChannelMarkupPercent       = -100 // exclusive
	maxSub2APIActiveProbeModels   = 15
	channelPriceProbeHTTPTimeout  = 15 * time.Second
	channelPriceProbeResponseSize = 8 << 20 // 8MB
	sub2APIMinCostFloorUSD        = 0.0005
)

var (
	// Prompt Hubs publishes reference input prices in the CNY model description only.
	promptHubsReferencePrice = regexp.MustCompile(`参考图≤(?:14（|5张，)(每张|首张免费，第2张起)\s*([0-9]+(?:\.[0-9]+)?)\s*元`)

	billingMinimumCoeffRe = regexp.MustCompile(`(tier\("[^"]+",\s*max\(\s*)([0-9]+(?:\.[0-9]+)?)(,\s*p\s*\*)`)
	// Matches `p * 1.23`, `cr * 0.044`, `c * 3.96`, `cc * 2`, `cc1h * 4`, `cc12h * 4`, `img * 8`, `img_cr * 2`, `ai * 1`, `ao * 2`.
	billingUnitCoeffRe = regexp.MustCompile(`\b(p|cr|cc12h|cc1h|cc|img_cr|img_o|img|ai|ao|c|image_count|max\(0, \(param\("reference_image_count"\) \?\? 0\.0\) - [01]\))(\s*\*\s*)([0-9]+(?:\.[0-9]+)?)`)
	// Matches `fixed(0.01)`.
	billingFixedCoeffRe = regexp.MustCompile(`\bfixed(\s*\(\s*)([0-9]+(?:\.[0-9]+)?)(\s*\))`)
	// Matches `u("seconds") * 0.06` or `0.06 * u("seconds")`.
	billingUsageCoeffRe       = regexp.MustCompile(`(u\(\s*"[^"]+"\s*\)\s*\*\s*)([0-9]+(?:\.[0-9]+)?)`)
	billingUsagePrefixCoeffRe = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)(\s*\*\s*u\(\s*"[^"]+"\s*\))`)

	cangyuanInWindowRe            = regexp.MustCompile(`in_window\(\s*"([^"]+)"\s*,\s*"([^"]+)"\s*\)`)
	cangyuanTopazPtsRe            = regexp.MustCompile(`^\s*pts\s*>\s*0\s*\?\s*pts\s*\*\s*([0-9]+(?:\.[0-9]+)?)\s*:\s*[0-9]+(?:\.[0-9]+)?\s*$`)
	cangyuanTripoPtsRe            = regexp.MustCompile(`\(\s*pts\s*>\s*0\s*\?\s*pts\s*:\s*[0-9]+(?:\.[0-9]+)?\s*\)\s*\*\s*([0-9]+(?:\.[0-9]+)?)`)
	cangyuanTokenRateRe           = regexp.MustCompile(`\btok\s*/\s*(?:1e6|1000000)\s*\*\s*([0-9]+(?:\.[0-9]+)?)`)
	cangyuanResQualityRe          = regexp.MustCompile(`has\(\s*param\("quality"\)\s*,\s*"(1k|2k|4k|8k)"\s*\)\s*\|\|\s*has\(\s*param\("quality"\)\s*,\s*"(1K|2K|4K|8K)"\s*\)`)
	cangyuanResQualitySingleRe    = regexp.MustCompile(`has\(\s*param\("quality"\)\s*,\s*"([1248][kK])"\s*\)`)
	cangyuanResHasPairRe          = regexp.MustCompile(`has\(\s*param\("resolution"\)\s*,\s*"([0-9]+[kK])"\s*\)\s*\|\|\s*has\(\s*param\("resolution"\)\s*,\s*"([0-9]+[kK])"\s*\)`)
	cangyuanResHasNumRe           = regexp.MustCompile(`has\(\s*param\("resolution"\)\s*,\s*"(480|720|768|1080|2k|2K|4k|4K|8k|8K)"\s*\)`)
	cangyuanResEqRe               = regexp.MustCompile(`param\("resolution"\)\s*==\s*"([^"]+)"`)
	cangyuanMidjourneySpeedRe     = regexp.MustCompile(`\(\s*param\("speed"\)\s*==\s*"fast"\s*\|\|\s*has\(\s*param\("prompt"\)\s*,\s*"--fast"\s*\)\s*\)`)
	cangyuanVideoInputRe          = regexp.MustCompile(`\(\s*param\("video_urls\.#"\)\s*!=\s*nil\s*&&\s*param\("video_urls\.#"\)\s*>\s*0\s*\)`)
	cangyuanAudioCeilSecRe        = regexp.MustCompile(`ceil\(\s*as\s*>\s*0\s*\?\s*as\s*:\s*max\([^)]+\)\s*\)\s*\*\s*([0-9]+(?:\.[0-9]+)?)`)
	cangyuanKcharCeilRe           = regexp.MustCompile(`max\(\s*1\s*,\s*ceil\(\s*kch\s*\)\s*\)\s*\*\s*([0-9]+(?:\.[0-9]+)?)`)
	cangyuanKcharRe               = regexp.MustCompile(`\bkch\s*\*\s*([0-9]+(?:\.[0-9]+)?)`)
	cangyuanVsPlusIvsRe           = regexp.MustCompile(`\(\s*\(\s*vs\s*==\s*0\s*\?\s*[0-9]+(?:\.[0-9]+)?\s*:\s*vs\s*\)\s*\+\s*ivs\s*\)\s*\*\s*([0-9]+(?:\.[0-9]+)?)`)
	cangyuanVsAndIvsRe            = regexp.MustCompile(`\bvs\s*\*\s*([0-9]+(?:\.[0-9]+)?)\s*\+\s*ivs\s*\*\s*([0-9]+(?:\.[0-9]+)?)`)
	cangyuanVsFallbackRe          = regexp.MustCompile(`\(\s*(?:vs\s*==\s*0\s*\?\s*[0-9]+(?:\.[0-9]+)?\s*:\s*vs|vs\s*>\s*0\s*\?\s*vs\s*:\s*max\(\s*ivs\s*,\s*[0-9]+\s*\))\s*\)\s*\*\s*([0-9]+(?:\.[0-9]+)?)`)
	cangyuanMusicOptFmtRe         = regexp.MustCompile(`param\("output_format"\)\s*==\s*"([^"]+)"`)
	cangyuanMusicDurationRe       = regexp.MustCompile(`param\("duration"\)\s*==\s*"([^"]+)"`)
	cangyuanCountVarRe            = regexp.MustCompile(`\b(img_n|n)\b`)
)

func scaleBillingExpr(raw string, factor float64) string {
	scaled := billingUnitCoeffRe.ReplaceAllStringFunc(raw, func(match string) string {
		groups := billingUnitCoeffRe.FindStringSubmatch(match)
		if len(groups) != 4 {
			return match
		}
		val, err := strconv.ParseFloat(groups[3], 64)
		if err != nil {
			return match
		}
		return groups[1] + groups[2] + precisePrice(val*factor)
	})
	scaled = billingMinimumCoeffRe.ReplaceAllStringFunc(scaled, func(match string) string {
		groups := billingMinimumCoeffRe.FindStringSubmatch(match)
		val, err := strconv.ParseFloat(groups[2], 64)
		if err != nil {
			return match
		}
		return groups[1] + precisePrice(val*factor) + groups[3]
	})
	scaled = billingFixedCoeffRe.ReplaceAllStringFunc(scaled, func(match string) string {
		groups := billingFixedCoeffRe.FindStringSubmatch(match)
		if len(groups) != 4 {
			return match
		}
		val, err := strconv.ParseFloat(groups[2], 64)
		if err != nil {
			return match
		}
		return "fixed" + groups[1] + precisePrice(val*factor) + groups[3]
	})
	scaled = billingUsageCoeffRe.ReplaceAllStringFunc(scaled, func(match string) string {
		groups := billingUsageCoeffRe.FindStringSubmatch(match)
		if len(groups) != 3 {
			return match
		}
		val, err := strconv.ParseFloat(groups[2], 64)
		if err != nil {
			return match
		}
		return groups[1] + precisePrice(val*factor)
	})
	scaled = billingUsagePrefixCoeffRe.ReplaceAllStringFunc(scaled, func(match string) string {
		groups := billingUsagePrefixCoeffRe.FindStringSubmatch(match)
		if len(groups) != 3 {
			return match
		}
		val, err := strconv.ParseFloat(groups[1], 64)
		if err != nil {
			return match
		}
		return precisePrice(val*factor) + groups[2]
	})
	return scaled
}

func pricingAPIRootURL(baseURL string) string {
	root := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	lower := strings.ToLower(root)
	switch {
	case strings.HasSuffix(lower, "/v1beta"):
		root = root[:len(root)-len("/v1beta")]
	case strings.HasSuffix(lower, "/v1"):
		root = root[:len(root)-len("/v1")]
	}
	return strings.TrimRight(root, "/")
}

func taskPluginUsageSchemaForModel(channel *model.Channel, modelName string) (string, map[string]jsplugin.UsageFieldSchema, bool) {
	if channel == nil || channel.Type != constant.ChannelTypeTaskPlugin {
		return "", nil, false
	}
	plugin, ok := service.PluginOfChannel(channel)
	if !ok || plugin == nil {
		return "", nil, false
	}
	schema, _ := plugin.Meta.UsageForModel(modelName)
	return plugin.Meta.Key, schema, true
}

func normalizeTaskUsageExprForSchema(expr string, schema map[string]jsplugin.UsageFieldSchema) string {
	if len(schema) == 0 || strings.TrimSpace(expr) == "" {
		return expr
	}
	aliases := [][2]string{
		{"video_count", "count"},
		{"count", "video_count"},
		{"image_count", "count"},
		{"count", "image_count"},
		{"duration", "seconds"},
		{"seconds", "duration"},
	}
	out := expr
	for _, pair := range aliases {
		src, dst := pair[0], pair[1]
		if _, hasSrc := schema[src]; hasSrc {
			continue
		}
		if _, hasDst := schema[dst]; !hasDst {
			continue
		}
		out = strings.ReplaceAll(out, fmt.Sprintf(`u("%s")`, src), fmt.Sprintf(`u("%s")`, dst))
		out = strings.ReplaceAll(out, fmt.Sprintf(`u('%s')`, src), fmt.Sprintf(`u("%s")`, dst))
	}
	return out
}

func upstreamToInternalUSDFactor(settings dto.ChannelOtherSettings) float64 {
	siteRate := operation_setting.USDExchangeRate
	if siteRate <= 0 || math.IsNaN(siteRate) || math.IsInf(siteRate, 0) {
		siteRate = 7.0
	}
	if settings.UpstreamUnitCostCNY != nil && *settings.UpstreamUnitCostCNY > 0 &&
		!math.IsNaN(*settings.UpstreamUnitCostCNY) && !math.IsInf(*settings.UpstreamUnitCostCNY, 0) {
		return *settings.UpstreamUnitCostCNY / siteRate
	}
	if strings.EqualFold(strings.TrimSpace(settings.UpstreamCurrency), "CNY") {
		return 1.0 / siteRate
	}
	return 1.0
}

func scaleProbedCostPrice(cost dto.ChannelProbedCostPrice, factor float64) dto.ChannelProbedCostPrice {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) || factor == 1.0 {
		return cost
	}
	out := cost
	out.InputPerM = roundPrice12(cost.InputPerM * factor)
	out.OutputPerM = roundPrice12(cost.OutputPerM * factor)
	out.CacheReadPerM = roundPrice12(cost.CacheReadPerM * factor)
	if strings.TrimSpace(cost.BillingExpr) != "" {
		out.BillingExpr = scaleBillingExpr(cost.BillingExpr, factor)
	}
	return out
}

func validChannelMarkup(percent float64) bool {
	return percent > minChannelMarkupPercent && percent <= maxChannelMarkupPercent
}

func validateChannelMaintenanceSettings(settings dto.ChannelOtherSettings) error {
	if !validChannelMarkup(settings.PriceMarkupPercent) {
		return fmt.Errorf("price_markup_percent must be greater than -100 and at most %d", maxChannelMarkupPercent)
	}
	switch strings.ToUpper(strings.TrimSpace(settings.UpstreamCurrency)) {
	case "", "USD", "CNY":
	default:
		return errors.New("upstream_currency must be USD or CNY")
	}
	if settings.UpstreamUnitCostCNY != nil {
		rate := *settings.UpstreamUnitCostCNY
		if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 || rate > 1000 {
			return errors.New("upstream_unit_cost_cny must be between 0 and 1000")
		}
	}
	if settings.BalanceAlertThreshold != nil {
		threshold := *settings.BalanceAlertThreshold
		if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 {
			return errors.New("balance_alert_threshold must be a finite non-negative number")
		}
	}
	return nil
}

// preserveServerManagedMaintenanceSettings keeps server-owned probe snapshots
// and alert timestamps intact when the generic channel edit drawer submits
// ChannelOtherSettings.
func preserveServerManagedMaintenanceSettings(target *dto.ChannelOtherSettings, origin dto.ChannelOtherSettings) {
	if target == nil {
		return
	}
	target.ListingHiddenModels = origin.ListingHiddenModels
	target.ListingUnavailableModels = origin.ListingUnavailableModels
	target.ListingPriceOverrides = origin.ListingPriceOverrides
	target.ListingMarkupOverrides = origin.ListingMarkupOverrides
	target.ListingUpstreamQuotes = origin.ListingUpstreamQuotes
	target.UpstreamModelUpdateLastDetectedModels = origin.UpstreamModelUpdateLastDetectedModels
	target.UpstreamModelUpdateLastRemovedModels = origin.UpstreamModelUpdateLastRemovedModels
	target.UpstreamModelUpdateLastCheckTime = origin.UpstreamModelUpdateLastCheckTime
	target.ProbedCostPrices = origin.ProbedCostPrices
	target.PriceLastSyncTime = origin.PriceLastSyncTime
	target.PriceLastError = origin.PriceLastError
	target.BalanceLastAlertTime = origin.BalanceLastAlertTime
	if target.PriceLockedModels == nil && len(origin.PriceLockedModels) > 0 {
		target.PriceLockedModels = slices.Clone(origin.PriceLockedModels)
	}
}

func roundPrice6(value float64) float64 {
	if value == 0 {
		return 0
	}
	return math.Round(value*1e6) / 1e6
}

func roundPrice12(value float64) float64 {
	if value == 0 {
		return 0
	}
	return math.Round(value*1e12) / 1e12
}

// Keep sub-cent rates through currency conversion and markup. Round quota
// only after multiplying by actual usage.
func precisePrice(value float64) string {
	return strconv.FormatFloat(math.Round(value*1e12)/1e12, 'f', -1, 64)
}

func formatPriceNumber(value float64) string {
	return strconv.FormatFloat(roundPrice6(value), 'f', -1, 64)
}

func buildCostBillingExpr(cost dto.ChannelProbedCostPrice) string {
	if expr := strings.TrimSpace(cost.BillingExpr); expr != "" {
		if billing_setting.SmokeTestExpr(expr) == nil {
			return expr
		}
	}
	parts := make([]string, 0, 3)
	parts = append(parts, fmt.Sprintf("p * %s", precisePrice(max(cost.InputPerM, 0))))
	if cost.CacheReadPerM > 0 {
		parts = append(parts, fmt.Sprintf("cr * %s", precisePrice(cost.CacheReadPerM)))
	}
	parts = append(parts, fmt.Sprintf("c * %s", precisePrice(max(cost.OutputPerM, 0))))
	return fmt.Sprintf(`tier("standard", %s)`, strings.Join(parts, " + "))
}

// applyMarkupToCostPrice returns a validated billing expression with
// markupPercent applied to cost. It preserves conditional tier expressions
// (such as peak/off_peak) by scaling their numeric coefficients directly.
func applyMarkupToCostPrice(cost dto.ChannelProbedCostPrice, markupPercent float64) (string, error) {
	return applyMarkupToCostPriceWithSchema(cost, markupPercent, nil)
}

func applyMarkupToCostPriceWithSchema(cost dto.ChannelProbedCostPrice, markupPercent float64, taskSchema map[string]jsplugin.UsageFieldSchema) (string, error) {
	if !validChannelMarkup(markupPercent) {
		return "", fmt.Errorf("markup percentage must be greater than -100 and at most %d", maxChannelMarkupPercent)
	}
	factor := 1.0 + markupPercent/100.0
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return "", errors.New("invalid markup factor")
	}

	var expr string
	if raw := strings.TrimSpace(cost.BillingExpr); raw != "" {
		expr = raw
		if factor != 1 {
			expr = scaleBillingExpr(raw, factor)
		}
	} else {
		if math.IsNaN(cost.InputPerM) || math.IsInf(cost.InputPerM, 0) || cost.InputPerM < 0 ||
			math.IsNaN(cost.OutputPerM) || math.IsInf(cost.OutputPerM, 0) || cost.OutputPerM < 0 ||
			math.IsNaN(cost.CacheReadPerM) || math.IsInf(cost.CacheReadPerM, 0) || cost.CacheReadPerM < 0 {
			return "", errors.New("cost prices must be finite and non-negative")
		}
		scaledCost := dto.ChannelProbedCostPrice{
			InputPerM:     roundPrice12(cost.InputPerM * factor),
			OutputPerM:    roundPrice12(cost.OutputPerM * factor),
			CacheReadPerM: roundPrice12(cost.CacheReadPerM * factor),
		}
		expr = buildCostBillingExpr(scaledCost)
	}

	var err error
	if taskSchema != nil {
		err = billing_setting.SmokeTestTaskExpr(expr, taskSchema)
	} else {
		err = billing_setting.SmokeTestExpr(expr)
	}
	if err != nil {
		return "", fmt.Errorf("generated billing expression failed validation: %w", err)
	}
	return expr, nil
}

func resolveMappedModelName(modelName string, modelMapping string) string {
	trimmed := strings.TrimSpace(modelMapping)
	if trimmed == "" || trimmed == "{}" {
		return modelName
	}
	mapping := map[string]string{}
	if err := common.UnmarshalJsonStr(trimmed, &mapping); err != nil {
		return modelName
	}
	current := modelName
	seen := map[string]bool{}
	for {
		next, ok := mapping[current]
		if !ok || strings.TrimSpace(next) == "" || next == current {
			return current
		}
		if seen[current] {
			return modelName
		}
		seen[current] = true
		current = strings.TrimSpace(next)
	}
}

func normalizeLockedModelList(models []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(models))
	for _, m := range models {
		trimmed := strings.TrimSpace(m)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	slices.Sort(out)
	return out
}

func doChannelMaintenanceHTTP(ctx context.Context, channel *model.Channel, method string, rawURL string, headers http.Header, body []byte) (int, []byte, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	for k, vals := range headers {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
		if strings.EqualFold(k, "Host") {
			req.Host = headers.Get(k)
		}
	}
	setting := channel.GetSetting()
	client, err := service.GetHttpClientWithProxySettings(setting.Proxy, setting)
	if err != nil {
		return 0, nil, err
	}
	clientCopy := *client
	clientCopy.Timeout = channelPriceProbeHTTPTimeout
	resp, err := clientCopy.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, channelPriceProbeResponseSize+1))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if len(data) > channelPriceProbeResponseSize {
		return resp.StatusCode, nil, fmt.Errorf("upstream response exceeds %d bytes", channelPriceProbeResponseSize)
	}
	return resp.StatusCode, data, nil
}

type probePricesResult struct {
	listedPluginModels []string
	balanceUSD         *float64
	Source             string                                `json:"source"`
	ProbedCount        int                                   `json:"probed_count"`
	DiscountFactor     float64                               `json:"discount_factor,omitempty"`
	ProbedPrices       map[string]dto.ChannelProbedCostPrice `json:"probed_prices"`
	Errors             []string                              `json:"errors,omitempty"`
}

type newAPIStructuredPriceTier struct {
	Label   string  `json:"label"`
	TierKey string  `json:"tier_key"`
	Unit    string  `json:"unit"`
	Request float64 `json:"request"`
	Input   float64 `json:"input"`
	Output  float64 `json:"output"`
	Cache   float64 `json:"cache"`
	Image   float64 `json:"image"`
}

type newAPIStructuredPrice struct {
	Currency string                      `json:"currency"`
	Unit     string                      `json:"unit"`
	Request  float64                     `json:"request"`
	Input    float64                     `json:"input"`
	Output   float64                     `json:"output"`
	Cache    float64                     `json:"cache"`
	Image    float64                     `json:"image"`
	Tiers    []newAPIStructuredPriceTier `json:"tiers"`
}

type newAPIPricingItem struct {
	SupportedEndpointTypes []string                         `json:"supported_endpoint_types"`
	Tags                   any                              `json:"tags"`
	Description            string                           `json:"description"`
	ModelName              string                           `json:"model_name"`
	QuotaType              int                              `json:"quota_type"`
	ModelRatio             float64                          `json:"model_ratio"`
	CompletionRatio        float64                          `json:"completion_ratio"`
	CacheRatio             float64                          `json:"cache_ratio"`
	CreateCacheRatio       float64                          `json:"create_cache_ratio"`
	ModelPrice             float64                          `json:"model_price"`
	BillingMode            string                           `json:"billing_mode"`
	BillingUnit            string                           `json:"billing_unit"`
	VideoSecondsBasis      string                           `json:"video_seconds_basis"`
	BillingExpr            string                           `json:"billing_expr"`
	EnableGroups           []string                         `json:"enable_groups"`
	Price                  *newAPIStructuredPrice           `json:"price"`
	GroupPrices            map[string]newAPIStructuredPrice `json:"group_prices"`
}

var (
	marketplaceResSimpleRe    = regexp.MustCompile(`lower\(u\("resolution"\)\)\s*==\s*"([^"]+)"\s*\?\s*tier\("[^"]+",\s*(?:\(u\("input_video_seconds"\)\s*\+\s*u\("seconds"\)\)\s*\*\s*|u\("seconds"\)\s*\*\s*)?([0-9]+(?:\.[0-9]+)?)\)`)
	marketplaceResFallbackRe  = regexp.MustCompile(`:\s*tier\("(?:[^"/]+/)?([0-9a-zA-Z]+)"[^,]*,\s*(?:\(u\("input_video_seconds"\)\s*\+\s*u\("seconds"\)\)\s*\*\s*|u\("seconds"\)\s*\*\s*)?([0-9]+(?:\.[0-9]+)?)\)?\s*$`)
	marketplaceResRefRe       = regexp.MustCompile(`lower\(u\("resolution"\)\)\s*==\s*"([^"]+)"\s*&&\s*u\("video_count"\)\s*(==\s*0|>\s*0)\s*\?\s*tier\("[^"]+",\s*([0-9]+(?:\.[0-9]+)?)\)`)
	marketplaceSizePairRe     = regexp.MustCompile(`param\("size"\)\s*==\s*"([^"]+)"\s*\?\s*tier\("[^"]+",\s*([0-9]+(?:\.[0-9]+)?)\)`)
	marketplaceAudioDubRe     = regexp.MustCompile(`u\("video_count"\)\s*>\s*0\s*\?\s*tier\("[^"]+",[^*]+\*\s*([0-9]+(?:\.[0-9]+)?)\)\s*:\s*tier\("[^"]+",[^*]+\*\s*([0-9]+(?:\.[0-9]+)?)\)`)
	marketplaceAudioModeRe    = regexp.MustCompile(`u\("mode"\)\s*==\s*"([^"]+)"\s*\?\s*tier\("[^"]+",\s*ceil\(u\("source_seconds"\)\s*/\s*60(?:\.0+)?\)\s*\*\s*(?:u\("language_count"\)\s*\*\s*)?([0-9]+(?:\.[0-9]+)?)\)`)
	marketplaceTrailingMultRe = regexp.MustCompile(`\*\s*([0-9]+(?:\.[0-9]+)?)\s*\)?\s*$`)
	marketplaceStepDurRe      = regexp.MustCompile(`u\("seconds"\)\s*==\s*([0-9]+)\s*\?\s*tier\("[^"]+",\s*([0-9]+(?:\.[0-9]+)?)\)`)
	marketplaceSingleTierRe   = regexp.MustCompile(`^\s*tier\("([^"]+)",\s*(?:u\("seconds"\)\s*\*\s*)?([0-9]+(?:\.[0-9]+)?)\)\s*$`)
)

func parseMarketplaceResMap(expr string) map[string]float64 {
	out := map[string]float64{}
	for _, m := range marketplaceResSimpleRe.FindAllStringSubmatch(expr, -1) {
		if val, err := strconv.ParseFloat(m[2], 64); err == nil && val >= 0 {
			out[strings.ToLower(strings.TrimSpace(m[1]))] = val
		}
	}
	if m := marketplaceResFallbackRe.FindStringSubmatch(expr); len(m) == 3 {
		key := strings.ToLower(strings.TrimSpace(m[1]))
		switch key {
		case "480p", "720p", "768p", "1080p", "2k", "4k":
			if _, exists := out[key]; !exists {
				if val, err := strconv.ParseFloat(m[2], 64); err == nil && val >= 0 {
					out[key] = val
				}
			}
		}
	}
	return out
}

func formatMarketplaceResChain(rmap map[string]float64, order []string, valueFn func(price float64) string) string {
	var present []string
	for _, r := range order {
		if _, ok := rmap[r]; ok {
			present = append(present, r)
		}
	}
	if len(present) == 0 {
		return ""
	}
	if len(present) == 1 {
		r := present[0]
		return fmt.Sprintf(`tier("%s", %s)`, r, valueFn(rmap[r]))
	}
	parts := make([]string, 0, len(present))
	for i, r := range present {
		if i == len(present)-1 {
			parts = append(parts, fmt.Sprintf(`tier("%s", %s)`, r, valueFn(rmap[r])))
		} else {
			parts = append(parts, fmt.Sprintf(`u("resolution") == "%s" ? tier("%s", %s)`, r, r, valueFn(rmap[r])))
		}
	}
	return strings.Join(parts, " : ")
}

func formatMarketplaceResRefChain(expr string, valueFn func(price float64) string) string {
	type resRefKey struct {
		res string
		ref bool
	}
	rr := map[resRefKey]float64{}
	for _, m := range marketplaceResRefRe.FindAllStringSubmatch(expr, -1) {
		val, err := strconv.ParseFloat(m[3], 64)
		if err != nil || val < 0 {
			continue
		}
		isRef := strings.HasPrefix(strings.TrimSpace(m[2]), ">")
		rr[resRefKey{res: strings.ToLower(strings.TrimSpace(m[1])), ref: isRef}] = val
	}
	if len(rr) == 0 {
		return ""
	}
	var order []string
	for _, r := range []string{"4k", "1080p", "480p", "720p"} {
		_, hasNo := rr[resRefKey{r, false}]
		_, hasYes := rr[resRefKey{r, true}]
		if hasNo || hasYes {
			order = append(order, r)
		}
	}
	if len(order) == 0 {
		return ""
	}
	parts := make([]string, 0, len(order)*2)
	for i, r := range order {
		noVal, hasNo := rr[resRefKey{r, false}]
		yesVal, hasYes := rr[resRefKey{r, true}]
		if !hasNo {
			noVal = yesVal
		}
		if i == len(order)-1 {
			if hasYes {
				parts = append(parts, fmt.Sprintf(`u("reference_video") == "yes" ? tier("%s_ref", %s)`, r, valueFn(yesVal)))
			}
			parts = append(parts, fmt.Sprintf(`tier("%s", %s)`, r, valueFn(noVal)))
		} else {
			if hasYes {
				parts = append(parts, fmt.Sprintf(`u("resolution") == "%s" && u("reference_video") == "yes" ? tier("%s_ref", %s)`, r, r, valueFn(yesVal)))
			}
			parts = append(parts, fmt.Sprintf(`u("resolution") == "%s" ? tier("%s", %s)`, r, r, valueFn(noVal)))
		}
	}
	return strings.Join(parts, " : ")
}

// The supplier's non-square canvases follow pixel area, not the longest edge.
// Keep the bands in sync with tack2ai-image's normalizeResolution.
func marketplaceImageResolution(size string) string {
	switch size {
	case "1k", "2k", "4k", "8k":
		return size
	}
	w, h, ok := strings.Cut(size, "x")
	width, errW := strconv.ParseUint(w, 10, 16)
	height, errH := strconv.ParseUint(h, 10, 16)
	if !ok || errW != nil || errH != nil || width == 0 || height == 0 {
		return ""
	}
	switch pixels := width * height; {
	case pixels >= 1280*3840:
		return "4k"
	case pixels > 1536*1024:
		return "2k"
	default:
		return "1k"
	}
}

func convertMarketplaceItemToTaskExpr(item newAPIPricingItem, schema map[string]jsplugin.UsageFieldSchema) string {
	bm := strings.ToLower(strings.TrimSpace(item.BillingMode))
	expr := strings.TrimSpace(item.BillingExpr)
	_, hasSeconds := schema["seconds"]
	_, hasRefSeconds := schema["reference_seconds"]
	_, hasRefVideo := schema["reference_video"]
	_, hasTokens := schema["tokens"]
	_, hasCount := schema["count"]
	_, hasImgCount := schema["image_count"]
	_, hasVideoInput := schema["video_input"]
	_, hasMode := schema["mode"]

	// 1. Flat per-second / per-output-second
	if (bm == "per_second" || bm == "per_output_second") && item.ModelPrice > 0 && hasSeconds {
		return fmt.Sprintf(`tier("seconds", u("seconds") * %s)`, formatPriceNumber(item.ModelPrice))
	}
	// 2. Flat per-request (or quota_type=1 without billing_expr)
	if (bm == "per_request" || (item.QuotaType == 1 && expr == "")) && item.ModelPrice > 0 {
		if hasCount {
			return fmt.Sprintf(`tier("request", u("count") * %s)`, formatPriceNumber(item.ModelPrice))
		}
		if hasImgCount {
			return fmt.Sprintf(`tier("image", u("image_count") * %s)`, formatPriceNumber(item.ModelPrice))
		}
	}
	if expr == "" {
		return ""
	}
	// 3. Token-billed video: completion_tokens + video_count
	if strings.Contains(expr, `u("completion_tokens")`) && hasTokens && hasRefVideo {
		return formatMarketplaceResRefChain(expr, func(p float64) string {
			return fmt.Sprintf(`u("tokens") * %s / 1000000`, formatPriceNumber(p))
		})
	}
	// 4. Video ref + output_video_seconds
	if strings.Contains(expr, `u("output_video_seconds")`) && hasSeconds && hasRefVideo {
		return formatMarketplaceResRefChain(expr, func(p float64) string {
			return fmt.Sprintf(`u("seconds") * %s`, formatPriceNumber(p))
		})
	}
	// WAN folds input time into seconds. Other models name both durations explicitly.
	if item.VideoSecondsBasis == "input_output" || strings.Contains(expr, `u("input_video_seconds")`) {
		if !hasSeconds || !hasRefSeconds {
			return ""
		}
		return formatMarketplaceResChain(parseMarketplaceResMap(expr), []string{"480p", "720p", "768p", "1080p", "2k", "4k"}, func(p float64) string {
			s := formatPriceNumber(p)
			return fmt.Sprintf(`u("seconds") * %s + u("reference_seconds") * %s`, s, s)
		})
	}
	// 6. Image size matrix: param("size")
	if strings.Contains(expr, `param("size")`) && hasImgCount {
		pairs := marketplaceSizePairRe.FindAllStringSubmatch(expr, -1)
		if len(pairs) > 0 {
			tierMap := map[string]float64{}
			allTiers := true
			for _, m := range pairs {
				val, err := strconv.ParseFloat(m[2], 64)
				sz := strings.ToLower(strings.TrimSpace(m[1]))
				res := marketplaceImageResolution(sz)
				if err != nil || val < 0 || res == "" {
					return ""
				}
				if previous, ok := tierMap[res]; ok && val != previous {
					return ""
				}
				allTiers = allTiers && sz == res
				tierMap[res] = val
			}
			order := []string{"1k", "2k", "4k", "8k"}
			if !allTiers && len(tierMap) >= 3 {
				slices.Reverse(order)
			}
			return formatMarketplaceResChain(tierMap, order, func(p float64) string {
				return fmt.Sprintf(`u("image_count") * %s`, formatPriceNumber(p))
			})
		}
	}
	// 7. Audio dubbing vs generation: u("video_count") > 0 + u("seconds")
	if strings.Contains(expr, `u("video_count") > 0`) && hasSeconds && hasVideoInput {
		if m := marketplaceAudioDubRe.FindStringSubmatch(expr); len(m) == 3 {
			dubRate, err1 := strconv.ParseFloat(m[1], 64)
			genRate, err2 := strconv.ParseFloat(m[2], 64)
			if err1 == nil && err2 == nil {
				return fmt.Sprintf(`u("video_input") == "yes" ? tier("video_dubbing", u("seconds") * %s) : tier("audio_generation", u("seconds") * %s)`,
					formatPriceNumber(dubRate), formatPriceNumber(genRate))
			}
		}
	}
	// 8. Audio mode / prompt_chars
	if (strings.Contains(expr, `u("mode")`) || strings.Contains(expr, `u("prompt_chars")`)) && hasCount {
		if strings.Contains(expr, `u("mode")`) && hasMode {
			modeMatches := marketplaceAudioModeRe.FindAllStringSubmatch(expr, -1)
			if len(modeMatches) != strings.Count(expr, `u("mode")`) {
				return ""
			}
			fallback := 0.0
			if fm := marketplaceTrailingMultRe.FindStringSubmatch(expr); len(fm) == 2 {
				fallback, _ = strconv.ParseFloat(fm[1], 64)
			}
			if len(modeMatches) > 0 && fallback > 0 {
				var parts []string
				for _, m := range modeMatches {
					val, err := strconv.ParseFloat(m[2], 64)
					if err != nil {
						continue
					}
					mode := strings.TrimSpace(m[1])
					parts = append(parts, fmt.Sprintf(`u("mode") == "%s" ? tier("%s", u("count") * %s)`, mode, mode, formatPriceNumber(val)))
				}
				parts = append(parts, fmt.Sprintf(`tier("audio_generation", u("count") * %s)`, formatPriceNumber(fallback)))
				return strings.Join(parts, " : ")
			}
		}
		if fm := marketplaceTrailingMultRe.FindStringSubmatch(expr); len(fm) == 2 {
			if val, err := strconv.ParseFloat(fm[1], 64); err == nil && val > 0 {
				return fmt.Sprintf(`tier("audio_generation", u("count") * %s)`, formatPriceNumber(val))
			}
		}
	}
	// 9. Fixed-duration step video: u("seconds") == N ? tier(..., total)
	if hasSeconds && strings.Contains(expr, `u("seconds") ==`) {
		steps := marketplaceStepDurRe.FindAllStringSubmatch(expr, -1)
		if len(steps) > 0 {
			type durStep struct {
				dur  int
				rate float64
			}
			parsed := make([]durStep, 0, len(steps))
			for _, m := range steps {
				dur, err1 := strconv.Atoi(m[1])
				total, err2 := strconv.ParseFloat(m[2], 64)
				if err1 == nil && err2 == nil && dur > 0 && total >= 0 {
					parsed = append(parsed, durStep{dur: dur, rate: total / float64(dur)})
				}
			}
			if len(parsed) > 0 {
				sort.Slice(parsed, func(i, j int) bool { return parsed[i].dur < parsed[j].dur })
				parts := make([]string, 0, len(parsed))
				for i, st := range parsed {
					if i == len(parsed)-1 {
						parts = append(parts, fmt.Sprintf(`tier("%ds", u("seconds") * %s)`, st.dur, formatPriceNumber(st.rate)))
					} else {
						parts = append(parts, fmt.Sprintf(`u("seconds") <= %d ? tier("%ds", u("seconds") * %s)`, st.dur, st.dur, formatPriceNumber(st.rate)))
					}
				}
				return strings.Join(parts, " : ")
			}
		}
	}
	// 10. Single-tier literal: tier("label", price) or tier("label", u("seconds") * price)
	if m := marketplaceSingleTierRe.FindStringSubmatch(expr); len(m) == 3 {
		label := strings.TrimSpace(m[1])
		if val, err := strconv.ParseFloat(m[2], 64); err == nil && val >= 0 {
			if hasCount && (strings.Contains(label, "request") || !strings.Contains(expr, `u("seconds")`)) {
				return fmt.Sprintf(`tier("request", u("count") * %s)`, formatPriceNumber(val))
			}
			if hasSeconds {
				return fmt.Sprintf(`tier("%s", u("seconds") * %s)`, label, formatPriceNumber(val))
			}
		}
	}
	// 11. Resolution-tiered per-request (e.g. tier("request/480p", 1.8)) or per-second
	if strings.Contains(expr, `lower(u("resolution"))`) {
		rmap := parseMarketplaceResMap(expr)
		if hasCount && strings.Contains(expr, `tier("request/`) {
			return formatMarketplaceResChain(rmap, []string{"480p", "720p", "768p", "1080p", "2k", "4k"}, func(p float64) string {
				return fmt.Sprintf(`u("count") * %s`, formatPriceNumber(p))
			})
		}
		if hasSeconds {
			return formatMarketplaceResChain(rmap, []string{"480p", "720p", "768p", "1080p", "2k", "4k"}, func(p float64) string {
				return fmt.Sprintf(`u("seconds") * %s`, formatPriceNumber(p))
			})
		}
	}
	// 12. Generic fallback
	return normalizeTaskUsageExprForSchema(expr, schema)
}

func tryProbeMarketplacePricing(ctx context.Context, channel *model.Channel, baseURL string) (map[string]dto.ChannelProbedCostPrice, []string, error) {
	if channel == nil || channel.Type != constant.ChannelTypeTaskPlugin {
		return nil, nil, nil
	}
	endpoint := pricingAPIRootURL(baseURL) + "/api/marketplace"
	headers := http.Header{}
	if strings.TrimSpace(channel.Key) != "" {
		headers.Set("Authorization", "Bearer "+strings.TrimSpace(channel.Key))
	}
	status, body, err := doChannelMaintenanceHTTP(ctx, channel, http.MethodGet, endpoint, headers, nil)
	if err != nil || status != http.StatusOK {
		return nil, nil, err
	}
	var payload struct {
		upstreamCatalogStatus
		Data       []newAPIPricingItem `json:"data"`
		GroupRatio map[string]float64  `json:"group_ratio"`
	}
	if err := common.Unmarshal(body, &payload); err != nil || !payload.complete() || len(payload.Data) == 0 {
		return nil, nil, nil
	}
	plugin, ok := service.PluginOfChannel(channel)
	if !ok || plugin == nil {
		return nil, nil, errors.New("task plugin is not loaded for this channel")
	}
	defaultGroupRatio := 1.0
	if r, ok := payload.GroupRatio["default"]; ok && r > 0 && !math.IsNaN(r) && !math.IsInf(r, 0) {
		defaultGroupRatio = r
	}
	modelMapping := ""
	if channel.ModelMapping != nil {
		modelMapping = *channel.ModelMapping
	}
	itemsByModel := make(map[string]newAPIPricingItem, len(payload.Data))
	itemsByLower := make(map[string]newAPIPricingItem, len(payload.Data))
	for _, item := range payload.Data {
		name := strings.TrimSpace(item.ModelName)
		if name == "" {
			continue
		}
		itemsByModel[name] = item
		itemsByLower[strings.ToLower(name)] = item
	}
	var listed []string
	now := common.GetTimestamp()
	matched := map[string]dto.ChannelProbedCostPrice{}
	for _, modelName := range channel.GetModels() {
		target := resolveMappedModelName(modelName, modelMapping)
		item, found := itemsByModel[target]
		if !found {
			item, found = itemsByModel[modelName]
		}
		if !found {
			item, found = itemsByLower[strings.ToLower(target)]
		}
		if !found {
			item, found = itemsByLower[strings.ToLower(modelName)]
		}
		if !found {
			continue
		}
		listed = append(listed, modelName)
		schema, _ := plugin.Meta.UsageForModel(modelName)
		if len(schema) == 0 && target != modelName {
			schema, _ = plugin.Meta.UsageForModel(target)
		}
		expr := convertMarketplaceItemToTaskExpr(item, schema)
		if expr == "" {
			continue
		}
		if defaultGroupRatio != 1.0 {
			expr = scaleBillingExpr(expr, defaultGroupRatio)
		}
		if billing_setting.SmokeTestTaskExpr(expr, schema) == nil {
			matched[modelName] = dto.ChannelProbedCostPrice{
				BillingExpr: expr,
				Source:      "api_marketplace",
				UpdatedAt:   now,
			}
		}
	}
	if len(matched) == 0 {
		return nil, nil, nil
	}
	return matched, listed, nil
}

type tkeAPIMarketplaceItem struct {
	CreatedAt               string   `json:"created_at"`
	TypeName                string   `json:"type_name"`
	CacheReadGlobalDiscount *float64 `json:"cache_read_global_discount"`
	ModelID                 string   `json:"model_id"`
	Name                    string   `json:"name"`
	GlobalDiscount          float64  `json:"global_discount"`
	GlobalDiscountEnabled   int      `json:"global_discount_enabled"`
	Billing                 struct {
		BillingType             string  `json:"billing_type"`
		BillingRule             string  `json:"billing_rule"`
		PromptRate              float64 `json:"prompt_rate"`
		CompletionRate          float64 `json:"completion_rate"`
		CachedRate              float64 `json:"cached_rate"`
		ClaudeCacheReadRate     float64 `json:"claude_cache_read_rate"`
		ClaudeCacheCreationRate float64 `json:"claude_cache_creation_rate"`
		DurationRate            float64 `json:"duration_rate"`
		FixedRate               float64 `json:"fixed_rate"`
		PricingTiers            string  `json:"pricing_tiers"`
		ExtendedConfig          string  `json:"extended_config"`
	} `json:"billing"`
}

type tkeAPIPricingTier struct {
	HDR                 bool    `json:"hdr"`
	LayerRate           float64 `json:"layer_rate"`
	MaxCompletionTokens float64 `json:"max_completion_tokens"`
	CacheWrite1hRate    float64 `json:"cache_write_1h_rate"`
	CacheWrite12hRate   float64 `json:"cache_write_12h_rate"`
	AudioPromptRate     float64 `json:"audio_prompt_rate"`
	FastPromptRate      float64 `json:"fast_prompt_rate"`
	FastCompletionRate  float64 `json:"fast_completion_rate"`
	FastCachedRate      float64 `json:"fast_cached_rate"`
	FastAudioPromptRate float64 `json:"fast_audio_prompt_rate"`
	Enabled             *bool   `json:"enabled"`
	Resolution          string  `json:"resolution"`
	MaxPixelsWan        float64 `json:"max_pixels_wan"`
	MaxPromptTokens     float64 `json:"max_prompt_tokens"`
	Rate                float64 `json:"rate"`
	InputRate           float64 `json:"input_rate"`
	RateNoRef           float64 `json:"rate_no_ref"`
	RateRef             float64 `json:"rate_ref"`
	InputRateRef        float64 `json:"input_rate_ref"`
	PromptRate          float64 `json:"prompt_rate"`
	CompletionRate      float64 `json:"completion_rate"`
	CachedRate          float64 `json:"cached_rate"`
	CacheWriteRate      float64 `json:"cache_write_rate"`
}

type tkeAPIExtendedConfig struct {
	DurationUnit    string                        `json:"duration_unit"`
	PriceTable      map[string]float64            `json:"price_table"`
	ResolutionRates map[string]map[string]float64 `json:"resolution_rates"`
}

func tkeAPICNYToUSDFactor(settings dto.ChannelOtherSettings) float64 {
	siteRate := operation_setting.USDExchangeRate
	if siteRate <= 0 || math.IsNaN(siteRate) || math.IsInf(siteRate, 0) {
		siteRate = 7.0
	}
	if settings.UpstreamUnitCostCNY != nil && *settings.UpstreamUnitCostCNY > 0 &&
		!math.IsNaN(*settings.UpstreamUnitCostCNY) && !math.IsInf(*settings.UpstreamUnitCostCNY, 0) {
		return *settings.UpstreamUnitCostCNY / siteRate
	}
	return 1.0 / siteRate
}

func tkeAPIFormatPrice(cny, mult float64) string {
	return precisePrice(cny * mult)
}

func convertTkeAPIItemToTaskExpr(item tkeAPIMarketplaceItem, mult float64, schema map[string]jsplugin.UsageFieldSchema) string {
	b := item.Billing
	var ext tkeAPIExtendedConfig
	if strings.TrimSpace(b.ExtendedConfig) != "" {
		_ = common.UnmarshalJsonStr(b.ExtendedConfig, &ext)
	}
	var rawTiers []tkeAPIPricingTier
	if strings.TrimSpace(b.PricingTiers) != "" {
		_ = common.UnmarshalJsonStr(b.PricingTiers, &rawTiers)
	}
	enabledTiers := make([]tkeAPIPricingTier, 0, len(rawTiers))
	for _, t := range rawTiers {
		if t.Enabled != nil && !*t.Enabled {
			continue
		}
		enabledTiers = append(enabledTiers, t)
	}

	resOrder := []string{"4k", "2k", "1080p", "768p", "720p", "480p"}
	normResMap := func(src map[string]map[string]float64) map[string]map[string]float64 {
		out := map[string]map[string]float64{}
		for k, v := range src {
			out[strings.ToLower(strings.TrimSpace(k))] = v
		}
		return out
	}

	switch b.BillingType + ":" + b.BillingRule {
	case "tokens:seedance2.0":
		rates := normResMap(ext.ResolutionRates)
		if len(rates) == 0 {
			return ""
		}
		parts := make([]string, 0, 8)
		defaultRes := "720p"
		if _, ok := rates[defaultRes]; !ok {
			for _, r := range resOrder {
				if _, exists := rates[r]; exists {
					defaultRes = r
					break
				}
			}
		}
		for _, r := range []string{"4k", "1080p", "480p"} {
			if r == defaultRes {
				continue
			}
			rv, ok := rates[r]
			if !ok {
				continue
			}
			if wv := rv["with_video"]; wv > 0 {
				parts = append(parts, fmt.Sprintf(`u("resolution") == %q && u("video_input") == "video" ? tier("%s_v2v", u("tokens") * %s / 1000000)`, r, r, tkeAPIFormatPrice(wv, mult)))
			}
			if wo := rv["without_video"]; wo > 0 {
				parts = append(parts, fmt.Sprintf(`u("resolution") == %q ? tier("%s", u("tokens") * %s / 1000000)`, r, r, tkeAPIFormatPrice(wo, mult)))
			}
		}
		base := rates[defaultRes]
		if wv := base["with_video"]; wv > 0 {
			parts = append(parts, fmt.Sprintf(`u("video_input") == "video" ? tier("base_v2v", u("tokens") * %s / 1000000)`, tkeAPIFormatPrice(wv, mult)))
		}
		if wo := base["without_video"]; wo > 0 {
			parts = append(parts, fmt.Sprintf(`tier("base", u("tokens") * %s / 1000000)`, tkeAPIFormatPrice(wo, mult)))
		}
		return strings.Join(parts, " : ")

	case "duration:video_res_ref", "duration:kling4_video":
		withInput := func(rate float64) string {
			price := tkeAPIFormatPrice(rate, mult)
			term := `u("seconds") * ` + price
			if b.BillingRule == "kling4_video" {
				term += ` + u("reference_seconds") * ` + price
			}
			return term
		}
		rates := normResMap(ext.ResolutionRates)
		if len(rates) == 0 {
			return ""
		}
		defaultRes := "720p"
		if _, ok := rates[defaultRes]; !ok {
			for _, r := range resOrder {
				if _, exists := rates[r]; exists {
					defaultRes = r
					break
				}
			}
		}
		parts := make([]string, 0, 8)
		for _, r := range []string{"4k", "2k", "1080p", "480p"} {
			if r == defaultRes {
				continue
			}
			rv, ok := rates[r]
			if !ok {
				continue
			}
			if wi := rv["with_input"]; wi > 0 {
				parts = append(parts, fmt.Sprintf(`u("resolution") == %q && u("video_input") == "video" ? tier("%s_v2v", %s)`, r, r, withInput(wi)))
			}
			if ni := rv["no_input"]; ni > 0 {
				parts = append(parts, fmt.Sprintf(`u("resolution") == %q ? tier("%s", u("seconds") * %s)`, r, r, tkeAPIFormatPrice(ni, mult)))
			}
		}
		base := rates[defaultRes]
		if wi := base["with_input"]; wi > 0 {
			parts = append(parts, fmt.Sprintf(`u("video_input") == "video" ? tier("%s_v2v", %s)`, defaultRes, withInput(wi)))
		}
		if ni := base["no_input"]; ni > 0 {
			parts = append(parts, fmt.Sprintf(`tier("%s", u("seconds") * %s)`, defaultRes, tkeAPIFormatPrice(ni, mult)))
		}
		return strings.Join(parts, " : ")

	case "duration:video_seconds_io":
		hdr := map[string]tkeAPIPricingTier{}
		byRes := map[string]tkeAPIPricingTier{}
		for _, t := range enabledTiers {
			r := strings.ToLower(strings.TrimSpace(t.Resolution))
			if r != "" && t.Rate > 0 {
				if t.HDR {
					hdr[r] = t
					continue
				}
				byRes[r] = t
			}
		}
		if len(byRes) == 0 {
			return ""
		}
		defaultRes := "720p"
		if _, ok := byRes[defaultRes]; !ok {
			for _, r := range resOrder {
				if _, exists := byRes[r]; exists {
					defaultRes = r
					break
				}
			}
		}
		tierExpr := func(label string, t tkeAPIPricingTier) string {
			inRate := t.InputRate
			if inRate <= 0 {
				inRate = t.Rate
			}
			return fmt.Sprintf(`tier(%q, u("seconds") * %s + u("reference_seconds") * %s)`, label, tkeAPIFormatPrice(t.Rate, mult), tkeAPIFormatPrice(inRate, mult))
		}
		parts := make([]string, 0, len(byRes)+len(hdr))
		for _, r := range resOrder {
			if h, ok := hdr[r]; ok {
				parts = append(parts, fmt.Sprintf(`u("resolution") == %q && u("dynamic_range") == "hdr" ? %s`, r, tierExpr(r+"_hdr", h)))
			}
			if r == defaultRes {
				continue
			}
			t, ok := byRes[r]
			if !ok {
				continue
			}
			parts = append(parts, fmt.Sprintf(`u("resolution") == %q ? %s`, r, tierExpr(r, t)))
		}
		parts = append(parts, tierExpr("base", byRes[defaultRes]))
		return strings.Join(parts, " : ")

	case "duration:video_seconds_ref":
		byRes := map[string]tkeAPIPricingTier{}
		for _, t := range enabledTiers {
			r := strings.ToLower(strings.TrimSpace(t.Resolution))
			if r != "" && (t.RateNoRef > 0 || t.Rate > 0) {
				byRes[r] = t
			}
		}
		if len(byRes) == 0 {
			return ""
		}
		defaultRes := "720p"
		if _, ok := byRes[defaultRes]; !ok {
			for _, r := range resOrder {
				if _, exists := byRes[r]; exists {
					defaultRes = r
					break
				}
			}
		}
		branch := func(r string, t tkeAPIPricingTier, condPrefix string) []string {
			noRef := t.RateNoRef
			if noRef <= 0 {
				noRef = t.Rate
			}
			withRef := t.RateRef
			if withRef <= 0 {
				withRef = noRef
			}
			out := make([]string, 0, 2)
			if withRef != noRef {
				if condPrefix != "" {
					out = append(out, fmt.Sprintf(`%s && u("video_input") == "video" ? tier("%s_v2v", u("seconds") * %s + u("reference_seconds") * %[3]s)`, condPrefix, r, tkeAPIFormatPrice(withRef, mult)))
					out = append(out, fmt.Sprintf(`%s ? tier("%s", u("seconds") * %s)`, condPrefix, r, tkeAPIFormatPrice(noRef, mult)))
				} else {
					out = append(out, fmt.Sprintf(`u("video_input") == "video" ? tier("%s_v2v", u("seconds") * %s + u("reference_seconds") * %[2]s)`, r, tkeAPIFormatPrice(withRef, mult)))
					out = append(out, fmt.Sprintf(`tier("%s", u("seconds") * %s)`, r, tkeAPIFormatPrice(noRef, mult)))
				}
			} else if condPrefix != "" {
				out = append(out, fmt.Sprintf(`%s ? tier("%s", u("seconds") * %s + u("reference_seconds") * %[3]s)`, condPrefix, r, tkeAPIFormatPrice(noRef, mult)))
			} else {
				out = append(out, fmt.Sprintf(`tier("%s", u("seconds") * %s + u("reference_seconds") * %[2]s)`, r, tkeAPIFormatPrice(noRef, mult)))
			}
			return out
		}
		parts := make([]string, 0, len(byRes)*2)
		for _, r := range resOrder {
			if r == defaultRes {
				continue
			}
			t, ok := byRes[r]
			if !ok {
				continue
			}
			parts = append(parts, branch(r, t, fmt.Sprintf(`u("resolution") == %q`, r))...)
		}
		parts = append(parts, branch(defaultRes, byRes[defaultRes], "")...)
		return strings.Join(parts, " : ")

	case "duration:minimax_h3", "duration:video_resolution":
		extra := ""
		if b.BillingRule == "minimax_h3" && b.PromptRate > 0 {
			extra = ` + u("extra_images") * ` + tkeAPIFormatPrice(b.PromptRate, mult)
		}
		byRes := map[string]float64{}
		for _, t := range enabledTiers {
			r := strings.ToLower(strings.TrimSpace(t.Resolution))
			if r != "" && t.Rate > 0 {
				byRes[r] = t.Rate
			}
		}
		if len(byRes) == 0 {
			return ""
		}
		defaultRes := "768p"
		if _, ok := byRes[defaultRes]; !ok {
			if _, ok := byRes["1080p"]; ok {
				defaultRes = "1080p"
			} else {
				for _, r := range resOrder {
					if _, exists := byRes[r]; exists {
						defaultRes = r
						break
					}
				}
			}
		}
		parts := make([]string, 0, len(byRes))
		for _, r := range resOrder {
			if r == defaultRes {
				continue
			}
			rate, ok := byRes[r]
			if !ok {
				continue
			}
			parts = append(parts, fmt.Sprintf(`u("resolution") == %q ? tier("%s", u("seconds") * %s%s)`, r, r, tkeAPIFormatPrice(rate, mult), extra))
		}
		parts = append(parts, fmt.Sprintf(`tier("base", u("seconds") * %s%s)`, tkeAPIFormatPrice(byRes[defaultRes], mult), extra))
		return strings.Join(parts, " : ")

	case "duration:standard":
		if b.DurationRate <= 0 {
			return ""
		}
		return fmt.Sprintf(`tier("seconds", u("seconds") * %s)`, tkeAPIFormatPrice(b.DurationRate, mult))

	case "duration:volc_audio_gen":
		if len(ext.PriceTable) == 0 {
			return ""
		}
		div := 1.0
		if strings.EqualFold(ext.DurationUnit, "minute") {
			div = 60.0
		}
		textRate := ext.PriceTable["text"]
		if textRate <= 0 {
			textRate = b.DurationRate
		}
		if textRate <= 0 {
			return ""
		}
		parts := make([]string, 0, 4)
		for _, mode := range []string{"separate", "dubbing"} {
			if r := ext.PriceTable[mode]; r > 0 {
				parts = append(parts, fmt.Sprintf(`u("mode") == %q ? tier(%q, u("seconds") * %s)`, mode, mode, tkeAPIFormatPrice(r/div, mult)))
			}
		}
		if r := ext.PriceTable["ref_video"]; r > 0 {
			parts = append(parts, fmt.Sprintf(`u("mode") == "video_ref" ? tier("video_ref", u("seconds") * %s)`, tkeAPIFormatPrice(r/div, mult)))
		}
		parts = append(parts, fmt.Sprintf(`tier("text", u("seconds") * %s)`, tkeAPIFormatPrice(textRate/div, mult)))
		return strings.Join(parts, " : ")

	case "requests:volc_seedream_pro":
		if _, ok := schema["image_count_261"]; ok {
			var generated, layers []string
			for _, t := range enabledTiers {
				key := "image_count_" + strconv.FormatFloat(t.MaxPixelsWan, 'f', -1, 64)
				if _, exists := schema[key]; !exists || t.Rate <= 0 || t.LayerRate <= 0 {
					return ""
				}
				generated = append(generated, fmt.Sprintf(`u(%q) * %s`, key, tkeAPIFormatPrice(t.Rate, mult)))
				layers = append(layers, fmt.Sprintf(`u(%q) * %s`, key, tkeAPIFormatPrice(t.LayerRate, mult)))
			}
			if len(generated) == 0 {
				return ""
			}
			ref := ` + u("input_images") * ` + tkeAPIFormatPrice(b.PromptRate, mult)
			if slices.Equal(generated, layers) {
				return `tier("base", ` + strings.Join(generated, " + ") + ref + ")"
			}
			return fmt.Sprintf(`u("mode") == "layer" ? tier("layer", %s) : tier("generate", %s)`, strings.Join(layers, " + ")+ref, strings.Join(generated, " + ")+ref)
		}
		var baseRate, highRate float64
		for _, t := range enabledTiers {
			if t.Rate <= 0 {
				continue
			}
			if t.MaxPixelsWan > 0 && t.MaxPixelsWan <= 261 {
				if baseRate == 0 || t.Rate < baseRate {
					baseRate = t.Rate
				}
			} else if t.MaxPixelsWan > 261 && t.MaxPixelsWan <= 500 {
				highRate = t.Rate
			} else if baseRate == 0 {
				baseRate = t.Rate
			}
		}
		if baseRate <= 0 {
			return ""
		}
		if highRate > 0 && highRate != baseRate {
			return fmt.Sprintf(`u("resolution") == "2k" ? tier("2k", u("image_count") * %s) : tier("base", u("image_count") * %s)`, tkeAPIFormatPrice(highRate, mult), tkeAPIFormatPrice(baseRate, mult))
		}
		return fmt.Sprintf(`tier("base", u("image_count") * %s)`, tkeAPIFormatPrice(baseRate, mult))

	case "requests:per_image":
		if b.FixedRate <= 0 {
			return ""
		}
		return fmt.Sprintf(`tier("base", u("image_count") * %s)`, tkeAPIFormatPrice(b.FixedRate, mult))

	case "requests:image_resolution", "requests:image_resolution_io":
		ref := map[string]string{}
		byRes := map[string]float64{}
		for _, t := range enabledTiers {
			r := strings.ToLower(strings.TrimSpace(t.Resolution))
			if r != "" && t.Rate > 0 {
				if t.InputRate > 0 {
					ref[r] = ` + u("input_images") * ` + tkeAPIFormatPrice(t.InputRate, mult)
				}
				byRes[r] = t.Rate
			}
		}
		if len(byRes) == 0 {
			return ""
		}
		countField := "image_count"
		if _, hasCount := schema["count"]; hasCount {
			countField = "count"
		}
		baseRes := "1k"
		if _, ok := byRes[baseRes]; !ok {
			for _, r := range []string{"1k", "2k", "4k"} {
				if _, exists := byRes[r]; exists {
					baseRes = r
					break
				}
			}
		}
		parts := make([]string, 0, len(byRes))
		for _, r := range []string{"4k", "2k", "1k"} {
			if r == baseRes {
				continue
			}
			rate, ok := byRes[r]
			if !ok {
				continue
			}
			parts = append(parts, fmt.Sprintf(`u("resolution") == %q ? tier("%s", u("%s") * %s%s)`, r, r, countField, tkeAPIFormatPrice(rate, mult), ref[r]))
		}
		parts = append(parts, fmt.Sprintf(`tier("%s", u("%s") * %s%s)`, baseRes, countField, tkeAPIFormatPrice(byRes[baseRes], mult), ref[baseRes]))
		return strings.Join(parts, " : ")
	}
	return ""
}

type tkeAPITextConfig struct {
	CacheWriteRate            float64 `json:"cache_write_rate"`
	CacheWrite1hRate          float64 `json:"cache_write_1h_rate"`
	CacheWrite12hRate         float64 `json:"cache_write_12h_rate"`
	ClaudeCacheCreation1h     float64 `json:"claude_cache_creation_1h_rate"`
	ImagePromptRate           float64 `json:"image_prompt_rate"`
	ServiceTierFastMultiplier float64 `json:"service_tier_fast_multiplier"`
	DoubaoFastEnabled         bool    `json:"doubao_fast_enabled"`
	EnableTimeMultipliers     bool    `json:"enable_time_multipliers"`
	InvertTimeMultipliers     bool    `json:"invert_time_multipliers"`
	InvertRemainderMultiplier float64 `json:"invert_remainder_multiplier"`
	TimeMultipliers           []struct {
		Days       []int   `json:"days"`
		AllDay     bool    `json:"all_day"`
		Start      string  `json:"start"`
		End        string  `json:"end"`
		Multiplier float64 `json:"multiplier"`
	} `json:"time_multipliers"`
}

func (cfg tkeAPITextConfig) timeTierExpr(base string) (string, error) {
	fallback := 1.0
	if cfg.InvertTimeMultipliers {
		fallback = cfg.InvertRemainderMultiplier
	}
	if fallback <= 0 || len(cfg.TimeMultipliers) == 0 {
		return "", errors.New("invalid time-based pricing")
	}
	var parts []string
	for idx, slot := range cfg.TimeMultipliers {
		var conditions []string
		if len(slot.Days) > 0 {
			days := make([]string, 0, len(slot.Days))
			for _, day := range slot.Days {
				if day < 1 || day > 7 {
					return "", fmt.Errorf("invalid pricing weekday %d", day)
				}
				// The marketplace uses Sunday=7, billingexpr uses Sunday=0.
				days = append(days, fmt.Sprintf(`weekday("Asia/Shanghai") == %d`, day%7))
			}
			conditions = append(conditions, "("+strings.Join(days, " || ")+")")
		}
		if !slot.AllDay {
			start, err := time.Parse("15:04", slot.Start)
			if err != nil {
				return "", err
			}
			end, err := time.Parse("15:04", slot.End)
			if err != nil || !start.Before(end) {
				return "", fmt.Errorf("invalid pricing interval %s-%s", slot.Start, slot.End)
			}
			if start.Minute() == 0 && end.Minute() == 0 {
				conditions = append(conditions, fmt.Sprintf(`hour("Asia/Shanghai") >= %d && hour("Asia/Shanghai") < %d`, start.Hour(), end.Hour()))
			} else {
				const clock = `(hour("Asia/Shanghai") * 60 + minute("Asia/Shanghai"))`
				conditions = append(conditions, fmt.Sprintf("%s >= %d && %s < %d", clock, start.Hour()*60+start.Minute(), clock, end.Hour()*60+end.Minute()))
			}
		}
		if len(conditions) == 0 || slot.Multiplier <= 0 {
			return "", errors.New("invalid pricing time slot")
		}
		// The catalogue and usage logs need concrete token tiers for each time window.
		label := fmt.Sprintf(`tier("slot_%d_`, idx+1)
		rate := strings.ReplaceAll(scaleBillingExpr(base, slot.Multiplier), `tier("`, label)
		parts = append(parts, strings.Join(conditions, " && ")+" ? ("+rate+")")
	}
	return strings.Join(append(parts, scaleBillingExpr(base, fallback)), " : "), nil
}

func doubaoFastMultiplier(tiers []tkeAPIPricingTier) float64 {
	if tiers[0].PromptRate <= 0 {
		return 0
	}
	ratio := tiers[0].FastPromptRate / tiers[0].PromptRate
	for _, t := range tiers {
		if roundPrice6(t.PromptRate*ratio) != t.FastPromptRate || roundPrice6(t.CompletionRate*ratio) != t.FastCompletionRate ||
			roundPrice6(t.CachedRate*ratio) != t.FastCachedRate || roundPrice6(t.AudioPromptRate*ratio) != t.FastAudioPromptRate ||
			t.CacheWriteRate > 0 || t.CacheWrite1hRate > 0 || t.CacheWrite12hRate > 0 {
			return 0
		}
	}
	return ratio
}

func tkeAPITextTierExpr(tiers []tkeAPIPricingTier, mult, cacheMult, imageRate float64, fast bool) (string, error) {
	parts := make([]string, 0, len(tiers))
	for idx, t := range tiers {
		label := "standard"
		if len(tiers) > 1 {
			label = fmt.Sprintf("tier_%d", idx+1)
		}
		if fast {
			label = "fast_" + label
			t.PromptRate, t.CompletionRate = t.FastPromptRate, t.FastCompletionRate
			t.CachedRate, t.AudioPromptRate = t.FastCachedRate, t.FastAudioPromptRate
		}
		if t.PromptRate <= 0 && t.CompletionRate <= 0 {
			return "", fmt.Errorf("missing token prices for %s", label)
		}
		terms := make([]string, 0, 8)
		for _, field := range []struct {
			name             string
			rate, multiplier float64
		}{
			{"p", t.PromptRate, mult}, {"c", t.CompletionRate, mult}, {"cr", t.CachedRate, cacheMult},
			{"cc", t.CacheWriteRate, mult}, {"cc1h", t.CacheWrite1hRate, mult}, {"cc12h", t.CacheWrite12hRate, mult},
			{"ai", t.AudioPromptRate, mult}, {"img", imageRate, mult},
		} {
			if field.rate < 0 || field.multiplier < 0 {
				return "", fmt.Errorf("invalid %s price in %s", field.name, label)
			}
			if field.rate > 0 || field.name == "p" || field.name == "c" {
				terms = append(terms, field.name+" * "+tkeAPIFormatPrice(field.rate, field.multiplier))
			}
		}
		expr := fmt.Sprintf(`tier(%q, %s)`, label, strings.Join(terms, " + "))
		if idx < len(tiers)-1 {
			if t.MaxPromptTokens <= 0 {
				return "", fmt.Errorf("missing context limit in %s", label)
			}
			cond := fmt.Sprintf("len <= %.0f", t.MaxPromptTokens*1000)
			if t.MaxCompletionTokens > 0 {
				cond += fmt.Sprintf(" && c <= %.0f", t.MaxCompletionTokens*1000)
			}
			expr = cond + " ? " + expr
		}
		parts = append(parts, expr)
	}
	return strings.Join(parts, " : "), nil
}

func convertTkeAPIItemToOrdinaryCost(item tkeAPIMarketplaceItem, cnyToUSD float64, now int64, allowTier, allowSpeed bool) (*dto.ChannelProbedCostPrice, error) {
	b := item.Billing
	mult := cnyToUSD
	if item.GlobalDiscountEnabled == 1 && item.GlobalDiscount > 0 {
		mult *= item.GlobalDiscount
	}
	cost := &dto.ChannelProbedCostPrice{Source: "tkeapi_marketplace", UpdatedAt: now}
	switch b.BillingType + ":" + b.BillingRule {
	case "requests:characters":
		if b.FixedRate <= 0 {
			return nil, errors.New("missing character rate")
		}
		// The marketplace quotes per 10k characters. AudioRequest counts characters.
		cost.InputPerM = b.FixedRate * 100 * mult
		cost.BillingExpr = fmt.Sprintf(`tier("characters", p * %s + c * 0)`, precisePrice(cost.InputPerM))
		return cost, nil
	case "tokens:standard", "tokens:glm_5_3", "tokens:kimi_chat", "tokens:claude", "tokens:multimodal",
		"tokens:tiered", "tokens:doubao_chat", "tokens:gpt_chat":
	default:
		return nil, nil
	}

	// Chat cache reads have their own discount, independent of input/output.
	cacheMult := mult
	if item.GlobalDiscountEnabled == 1 && item.CacheReadGlobalDiscount != nil && strings.Contains(item.TypeName, "聊天") {
		cacheMult = cnyToUSD * *item.CacheReadGlobalDiscount
	}
	var cfg tkeAPITextConfig
	if strings.TrimSpace(b.ExtendedConfig) != "" {
		if err := common.UnmarshalJsonStr(b.ExtendedConfig, &cfg); err != nil {
			return nil, fmt.Errorf("invalid text pricing configuration: %w", err)
		}
	}
	var tiers []tkeAPIPricingTier
	if strings.TrimSpace(b.PricingTiers) != "" {
		if err := common.UnmarshalJsonStr(b.PricingTiers, &tiers); err != nil {
			return nil, fmt.Errorf("invalid text pricing tiers: %w", err)
		}
	}
	if len(tiers) == 0 {
		t := tkeAPIPricingTier{
			PromptRate: b.PromptRate, CompletionRate: b.CompletionRate, CachedRate: b.CachedRate,
			CacheWriteRate: cfg.CacheWriteRate, CacheWrite1hRate: cfg.CacheWrite1hRate, CacheWrite12hRate: cfg.CacheWrite12hRate,
		}
		if b.BillingRule == "claude" {
			if t.CachedRate == 0 {
				t.CachedRate = b.ClaudeCacheReadRate
			}
			t.CacheWriteRate, t.CacheWrite1hRate = b.ClaudeCacheCreationRate, cfg.ClaudeCacheCreation1h
		}
		tiers = []tkeAPIPricingTier{t}
	} else {
		tiers = slices.DeleteFunc(tiers, func(t tkeAPIPricingTier) bool { return t.Enabled != nil && !*t.Enabled })
		if len(tiers) == 0 {
			return nil, errors.New("no enabled text pricing tiers")
		}
		sort.SliceStable(tiers, func(i, j int) bool {
			return tiers[i].MaxPromptTokens < tiers[j].MaxPromptTokens
		})
	}
	cost.InputPerM = tiers[0].PromptRate * mult
	cost.OutputPerM = tiers[0].CompletionRate * mult
	cost.CacheReadPerM = tiers[0].CachedRate * cacheMult
	expr, err := tkeAPITextTierExpr(tiers, mult, cacheMult, cfg.ImagePromptRate, false)
	if err != nil {
		return nil, err
	}
	// Only price premium fields the relay forwards. An incoming flex request
	// alone cannot establish that the upstream applied a discount.
	if cfg.DoubaoFastEnabled && allowTier {
		if factor := doubaoFastMultiplier(tiers); factor > 0 {
			expr = fmt.Sprintf(`(%s) * (param("service_tier") == "fast" ? %s : 1)`, expr, precisePrice(factor))
		} else {
			fast, err := tkeAPITextTierExpr(tiers, mult, cacheMult, cfg.ImagePromptRate, true)
			if err != nil {
				return nil, err
			}
			expr = `param("service_tier") == "fast" ? (` + fast + ") : (" + expr + ")"
		}
	}
	if cfg.ServiceTierFastMultiplier > 1 {
		var conditions []string
		if b.BillingRule == "claude" {
			if allowSpeed {
				conditions = append(conditions, `param("speed") == "fast"`)
			}
			if allowTier {
				conditions = append(conditions, `param("service_tier") == "fast"`)
			}
		} else if allowTier {
			conditions = append(conditions, `param("service_tier") == "priority"`)
		}
		if len(conditions) > 0 {
			expr = fmt.Sprintf("(%s) * (%s ? %s : 1)", expr, strings.Join(conditions, " || "), formatPriceNumber(cfg.ServiceTierFastMultiplier))
		}
	}
	if cfg.EnableTimeMultipliers {
		expr, err = cfg.timeTierExpr(expr)
		if err != nil {
			return nil, err
		}
	}
	if err := billing_setting.SmokeTestExpr(expr); err != nil {
		return nil, err
	}
	cost.BillingExpr = expr
	return cost, nil
}

func tryProbeTkeAPIMarketplacePricing(ctx context.Context, channel *model.Channel, baseURL string, review *listingCatalog) (map[string]dto.ChannelProbedCostPrice, []string, error) {
	if channel == nil {
		return nil, nil, nil
	}
	endpoint := pricingAPIRootURL(baseURL) + "/api/v1/marketplace/public"
	headers := http.Header{}
	headers.Set("Accept", "application/json")
	if strings.TrimSpace(channel.Key) != "" {
		headers.Set("Authorization", "Bearer "+strings.TrimSpace(channel.Key))
	}
	status, body, err := doChannelMaintenanceHTTP(ctx, channel, http.MethodGet, endpoint, headers, nil)
	if err != nil || status != http.StatusOK {
		return nil, nil, err
	}
	var payload struct {
		upstreamCatalogStatus
		Models []tkeAPIMarketplaceItem `json:"models"`
	}
	if err := common.Unmarshal(body, &payload); err != nil || !payload.complete() || len(payload.Models) == 0 {
		return nil, nil, nil
	}
	settings := channel.GetOtherSettings()
	cnyToUSD := tkeAPICNYToUSDFactor(settings)
	itemsByModel := make(map[string]tkeAPIMarketplaceItem, len(payload.Models))
	itemsByLower := make(map[string]tkeAPIMarketplaceItem, len(payload.Models))
	for _, item := range payload.Models {
		if id := strings.TrimSpace(item.ModelID); id != "" {
			// The marketplace can retain an older tariff under the same ID.
			if prev, ok := itemsByModel[id]; ok && prev.CreatedAt >= item.CreatedAt {
				continue
			}
			itemsByModel[id] = item
			itemsByLower[strings.ToLower(id)] = item
		}
	}
	if channel.Type != constant.ChannelTypeTaskPlugin {
		// Text aliases may use the display name, but never shadow an actual model ID.
		for _, item := range payload.Models {
			name := strings.ToLower(strings.TrimSpace(item.Name))
			if _, exists := itemsByLower[name]; name != "" && !exists {
				itemsByLower[name] = item
			}
		}
	}
	modelMapping := ""
	if channel.ModelMapping != nil {
		modelMapping = *channel.ModelMapping
	}
	var listed []string
	now := common.GetTimestamp()
	matched := map[string]dto.ChannelProbedCostPrice{}

	if channel.Type == constant.ChannelTypeTaskPlugin {
		plugin, ok := service.PluginOfChannel(channel)
		if !ok || plugin == nil {
			return nil, nil, errors.New("task plugin is not loaded for this channel")
		}
		for _, modelName := range channel.GetModels() {
			target := resolveMappedModelName(modelName, modelMapping)
			item, found := itemsByModel[target]
			if !found {
				continue
			}
			disc := 1.0
			if item.GlobalDiscountEnabled == 1 && item.GlobalDiscount > 0 && !math.IsNaN(item.GlobalDiscount) && !math.IsInf(item.GlobalDiscount, 0) {
				disc = item.GlobalDiscount
			}
			listed = append(listed, modelName)
			schema, _ := plugin.Meta.UsageForModel(modelName)
			if len(schema) == 0 && target != modelName {
				schema, _ = plugin.Meta.UsageForModel(target)
			}
			expr := convertTkeAPIItemToTaskExpr(item, disc*cnyToUSD, schema)
			if expr == "" {
				return nil, nil, fmt.Errorf("unsupported upstream billing rule for %s: %s/%s", target, item.Billing.BillingType, item.Billing.BillingRule)
			}
			if err := billing_setting.SmokeTestTaskExpr(expr, schema); err != nil {
				return nil, nil, fmt.Errorf("upstream price does not match plugin usage for %s: %w", target, err)
			}
			matched[modelName] = dto.ChannelProbedCostPrice{
				BillingExpr: expr, Source: "tkeapi_marketplace", UpdatedAt: now,
			}
		}
	} else {
		passThrough := model_setting.GetGlobalSettings().PassThroughRequestEnabled || channel.GetSetting().PassThroughBodyEnabled
		allowTier, allowSpeed := passThrough || settings.AllowServiceTier, passThrough || settings.AllowSpeed
		for _, modelName := range channel.GetModels() {
			target := resolveMappedModelName(modelName, modelMapping)
			item, found := itemsByModel[target]
			if !found {
				item, found = itemsByModel[modelName]
			}
			if !found {
				item, found = itemsByLower[strings.ToLower(target)]
			}
			if !found {
				item, found = itemsByLower[strings.ToLower(modelName)]
			}
			if !found {
				continue
			}
			var kind string
			switch strings.TrimSpace(item.TypeName) {
			case "聊天", "向量":
				kind = "text"
			case "视频":
				kind = "video"
			case "音频":
				kind = "audio"
			case "图片":
				kind = "image"
			}
			if !review.accept(modelName, kind) {
				continue
			}
			cost, err := convertTkeAPIItemToOrdinaryCost(item, cnyToUSD, now, allowTier, allowSpeed)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid upstream price for %s: %w", modelName, err)
			}
			if cost != nil {
				matched[modelName] = *cost
			}
		}
	}
	if len(matched) == 0 {
		return nil, nil, nil
	}
	return matched, listed, nil
}

func imageResolutionExpr(res string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(res)) {
	case "512":
		return `param("resolution") == "512" || param("resolution") == "0.5k" || param("resolution") == "0.5K"`, true
	case "768":
		return `param("resolution") == "768" || param("resolution") == 768`, true
	case "1", "2", "4":
		return fmt.Sprintf(`param("resolution") == "%[1]s" || param("resolution") == %[1]s`, res), true
	case "1k":
		return `param("resolution") == "1024x1024" || (param("resolution") == nil && param("size") == "1024x1024") || param("resolution") == "1K" || (param("resolution") == nil && param("size") == "1K") || param("resolution") == "1k" || (param("resolution") == nil && param("size") == "1k")`, true
	case "1.5k":
		return `param("resolution") == "1.5K" || (param("resolution") == nil && param("size") == "1.5K") || param("resolution") == "1.5k" || (param("resolution") == nil && param("size") == "1.5k")`, true
	case "2k":
		const sizes = `["2k","2K","2048x2048","2560x1440","1440x2560","2048x1152","1152x2048","2048x1536","1536x2048","2304x1536","1536x2304","2560x1280","1280x2560","2240x1792","1792x2240","3072x1024","1024x3072","3136x1344","1344x3136"]`
		return `param("resolution") in ` + sizes + ` || (param("resolution") == nil && param("size") in ` + sizes + `)`, true
	case "3k":
		return `param("resolution") == "3072x3072" || (param("resolution") == nil && param("size") == "3072x3072") || param("resolution") == "3K" || (param("resolution") == nil && param("size") == "3K") || param("resolution") == "3k" || (param("resolution") == nil && param("size") == "3k")`, true
	case "4k":
		const sizes = `["4k","4K","4096x4096","3840x2160","2160x3840","3840x1280","1280x3840","3840x1920","1920x3840","3808x1632","1632x3808","3456x2304","2304x3456","3264x2448","2448x3264","3200x2560","2560x3200","2880x2880"]`
		return `param("resolution") in ` + sizes + ` || (param("resolution") == nil && param("size") in ` + sizes + `)`, true
	case "8k":
		return `param("resolution") == "8192x8192" || (param("resolution") == nil && param("size") == "8192x8192") || param("resolution") == "8K" || (param("resolution") == nil && param("size") == "8K") || param("resolution") == "8k" || (param("resolution") == nil && param("size") == "8k")`, true
	default:
		return "", false
	}
}

func buildNewAPIStructuredPriceCost(item newAPIPricingItem, groupRatio float64, now int64) (dto.ChannelProbedCostPrice, bool) {
	p := item.Price
	if p == nil {
		return dto.ChannelProbedCostPrice{}, false
	}
	unit := strings.ToLower(strings.TrimSpace(p.Unit))
	if unit == "" && len(p.Tiers) > 0 {
		unit = strings.ToLower(strings.TrimSpace(p.Tiers[0].Unit))
	}

	switch unit {
	case "1m_tokens":
		inVal, outVal, cacheVal, imgVal := p.Input, p.Output, p.Cache, p.Image
		if inVal == 0 && outVal == 0 && len(p.Tiers) > 0 {
			inVal = p.Tiers[0].Input
			outVal = p.Tiers[0].Output
			cacheVal = p.Tiers[0].Cache
			imgVal = p.Tiers[0].Image
		}
		if inVal == 0 && outVal == 0 {
			return dto.ChannelProbedCostPrice{}, false
		}
		inPerM := roundPrice6(inVal * groupRatio)
		outPerM := roundPrice6(outVal * groupRatio)
		cachePerM := roundPrice6(cacheVal * groupRatio)
		imgPerM := roundPrice6(imgVal * groupRatio)
		parts := []string{
			fmt.Sprintf("p * %s", formatPriceNumber(inPerM)),
			fmt.Sprintf("c * %s", formatPriceNumber(outPerM)),
		}
		if cachePerM > 0 {
			parts = append(parts, fmt.Sprintf("cr * %s", formatPriceNumber(cachePerM)))
		}
		if imgPerM > 0 {
			parts = append(parts, fmt.Sprintf("img * %s", formatPriceNumber(imgPerM)))
		}
		expr := fmt.Sprintf(`tier("token", %s)`, strings.Join(parts, " + "))
		if billing_setting.SmokeTestExpr(expr) != nil {
			return dto.ChannelProbedCostPrice{}, false
		}
		return dto.ChannelProbedCostPrice{
			InputPerM:     inPerM,
			OutputPerM:    outPerM,
			CacheReadPerM: cachePerM,
			BillingExpr:   expr,
			Source:        "api_pricing",
			UpdatedAt:     now,
		}, true

	case "image", "request":
		isImage := unit == "image"
		basePrice := p.Request
		// Prompt Hubs lists the minimum price even when the default resolution costs more.
		defaultTier := ""
		switch item.ModelName {
		case "flux-3-image":
			defaultTier = "1k"
		case "seedream-5.5-3K-官转":
			defaultTier = "2k"
		}
		if defaultTier != "" {
			for _, tier := range p.Tiers {
				if tier.TierKey == defaultTier {
					basePrice = tier.Request
					break
				}
			}
		}
		if basePrice <= 0 && item.ModelPrice > 0 {
			basePrice = item.ModelPrice
		}
		if basePrice <= 0 {
			for _, t := range p.Tiers {
				if t.Request > 0 && (basePrice <= 0 || t.Request < basePrice) {
					basePrice = t.Request
				}
			}
		}
		basePrice = roundPrice6(basePrice * groupRatio)
		if basePrice <= 0 {
			return dto.ChannelProbedCostPrice{}, false
		}

		type tierBranch struct {
			key      string
			cond     string
			price    float64
			priority int
		}
		seen := make(map[string]bool, len(p.Tiers))
		branches := make([]tierBranch, 0, len(p.Tiers))
		for _, t := range p.Tiers {
			price := roundPrice6(t.Request * groupRatio)
			if price <= 0 || math.Abs(price-basePrice) < 1e-9 {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(t.TierKey))
			if key == "" {
				key = strings.ToLower(strings.TrimSpace(t.Label))
				// The public catalog numbers the FLUX MP tiers in descending resolution order.
				switch item.ModelName {
				case "flux-2-max":
					key = map[string]string{"tier 1": "4", "tier 2": "2", "tier 3": "1"}[key]
				case "flux-2-klein":
					key = map[string]string{"tier 1": "2", "tier 2": "1"}[key]
				case "flux-3-image":
					if key == "tier 1" {
						key = "768"
					}
				}
			}
			if key == "" || seen[key] {
				continue
			}
			var cond string
			var priority int
			if key == "v9-4k" {
				if resCond, ok := imageResolutionExpr("4k"); ok {
					cond = resCond
					priority = 2
				}
			} else if res, qual, hasDash := strings.Cut(key, "-"); hasDash {
				if resCond, ok := imageResolutionExpr(res); ok {
					switch qual {
					case "low", "medium", "high", "xhigh", "max":
						cond = fmt.Sprintf(`(%s) && param("quality") == %q`, resCond, qual)
						priority = 1
						if res == "1k" && strings.HasPrefix(item.ModelName, "gpt-image") {
							// The omitted size defaults to 1K. Evaluate larger resolutions first.
							cond = fmt.Sprintf(`param("quality") == %q`, qual)
							priority = 3
						} else if qual == "low" && strings.HasSuffix(item.ModelName, "-official") {
							cond = resCond
							priority = 2
						}
					}
				}
			} else if resCond, ok := imageResolutionExpr(key); ok {
				cond = resCond
				priority = 2
			}
			if cond == "" {
				continue
			}
			seen[key] = true
			branches = append(branches, tierBranch{
				key:      key,
				cond:     cond,
				price:    price,
				priority: priority,
			})
		}

		sort.Slice(branches, func(i, j int) bool {
			if branches[i].priority != branches[j].priority {
				return branches[i].priority < branches[j].priority
			}
			return branches[i].key < branches[j].key
		})

		fallbackTierName := "request"
		if isImage {
			fallbackTierName = "image"
		}
		leaf := `tier(%q, fixed(%s))`
		refPrice := promptHubsReferencePrice.FindStringSubmatch(item.Description)
		hasReferences := isImage && p.Currency == "CNY" &&
			(item.ModelName == "seedream-5.5-官转" || item.ModelName == "seedream-5.0-pro-官转" || item.ModelName == "grok-imagine-image-2.0-稳定")
		if hasReferences {
			if len(refPrice) == 0 {
				return dto.ChannelProbedCostPrice{}, false
			}
			rate, err := strconv.ParseFloat(refPrice[2], 64)
			if err != nil || math.IsInf(rate, 0) {
				return dto.ChannelProbedCostPrice{}, false
			}
			free := 0
			if refPrice[1] == "首张免费，第2张起" {
				free = 1
			}
			leaf = fmt.Sprintf(`tier(%%q, (image_count * %%s + max(0, (param("reference_image_count") ?? 0.0) - %d) * %s) * 1000000)`, free, precisePrice(rate*groupRatio))
		}
		expr := fmt.Sprintf(leaf, fallbackTierName, formatPriceNumber(basePrice))
		for i := len(branches) - 1; i >= 0; i-- {
			b := branches[i]
			expr = fmt.Sprintf("%s ? %s : %s", b.cond, fmt.Sprintf(leaf, b.key, formatPriceNumber(b.price)), expr)
		}
		if isImage && !hasReferences {
			if len(branches) > 0 {
				expr = fmt.Sprintf("(%s) * image_count", expr)
			} else {
				expr = expr + " * image_count"
			}
		}
		if billing_setting.SmokeTestExpr(expr) != nil {
			return dto.ChannelProbedCostPrice{}, false
		}
		return dto.ChannelProbedCostPrice{
			BillingExpr: expr,
			Source:      "api_pricing",
			UpdatedAt:   now,
		}, true

	default:
		return dto.ChannelProbedCostPrice{}, false
	}
}

var errUpstreamPricingGroup = errors.New("upstream pricing group unavailable")

func resolveNewAPIItemGroupRatio(item newAPIPricingItem, groupRatios map[string]float64, defaultGroupRatio float64) float64 {
	if _, hasDefault := groupRatios["default"]; hasDefault {
		return defaultGroupRatio
	}
	if len(item.EnableGroups) == 0 || len(groupRatios) == 0 {
		return defaultGroupRatio
	}
	best := 0.0
	for _, grp := range item.EnableGroups {
		r, ok := groupRatios[strings.TrimSpace(grp)]
		if ok && r > 0 && !math.IsNaN(r) && !math.IsInf(r, 0) && r > best {
			best = r
		}
	}
	if best > 0 {
		return best
	}
	return defaultGroupRatio
}

func parseCangyuanDayRange(spec string, tz string) string {
	dayNums := map[string]int{
		"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6,
	}
	parts := strings.Split(strings.ToLower(strings.TrimSpace(spec)), ",")
	conds := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if startStr, endStr, ok := strings.Cut(part, "-"); ok {
			start, ok1 := dayNums[strings.TrimSpace(startStr)]
			end, ok2 := dayNums[strings.TrimSpace(endStr)]
			if !ok1 || !ok2 {
				return ""
			}
			conds = append(conds, fmt.Sprintf(`(weekday(%q) >= %d && weekday(%q) <= %d)`, tz, start, tz, end))
			continue
		}
		day, ok := dayNums[part]
		if !ok {
			return ""
		}
		conds = append(conds, fmt.Sprintf(`weekday(%q) == %d`, tz, day))
	}
	if len(conds) == 0 {
		return ""
	}
	if len(conds) == 1 {
		return conds[0]
	}
	return "(" + strings.Join(conds, " || ") + ")"
}

func convertCangyuanOrdinaryExpr(raw string) string {
	out := strings.TrimSpace(raw)
	if out == "" {
		return ""
	}
	out = cangyuanInWindowRe.ReplaceAllStringFunc(out, func(match string) string {
		groups := cangyuanInWindowRe.FindStringSubmatch(match)
		if len(groups) != 3 {
			return match
		}
		tz := strings.TrimSpace(groups[1])
		spec := strings.TrimSpace(groups[2])
		fields := strings.Fields(spec)
		var dayCond, timePart string
		if len(fields) == 2 {
			dayCond = parseCangyuanDayRange(fields[0], tz)
			if dayCond == "" {
				return match
			}
			timePart = fields[1]
		} else if len(fields) == 1 {
			timePart = fields[0]
		} else {
			return match
		}
		windows := strings.Split(timePart, ",")
		winConds := make([]string, 0, len(windows))
		for _, w := range windows {
			startStr, endStr, ok := strings.Cut(strings.TrimSpace(w), "-")
			if !ok {
				return match
			}
			shStr, smStr, ok1 := strings.Cut(strings.TrimSpace(startStr), ":")
			ehStr, emStr, ok2 := strings.Cut(strings.TrimSpace(endStr), ":")
			if !ok1 || !ok2 {
				return match
			}
			sh, err1 := strconv.Atoi(shStr)
			sm, err2 := strconv.Atoi(smStr)
			eh, err3 := strconv.Atoi(ehStr)
			em, err4 := strconv.Atoi(emStr)
			if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
				return match
			}
			if sm == 0 && em == 0 {
				winConds = append(winConds, fmt.Sprintf(`(hour(%q) >= %d && hour(%q) < %d)`, tz, sh, tz, eh))
			} else {
				winConds = append(winConds, fmt.Sprintf(`(hour(%q) * 60 + minute(%q) >= %d && hour(%q) * 60 + minute(%q) < %d)`, tz, tz, sh*60+sm, tz, tz, eh*60+em))
			}
		}
		if len(winConds) == 0 {
			return match
		}
		timeCond := winConds[0]
		if len(winConds) > 1 {
			timeCond = "(" + strings.Join(winConds, " || ") + ")"
		}
		if dayCond != "" {
			return fmt.Sprintf("(%s && %s)", dayCond, timeCond)
		}
		return timeCond
	})
	return out
}

func convertCangyuanTaskExpr(raw string, schema map[string]jsplugin.UsageFieldSchema) string {
	expr := strings.TrimSpace(raw)
	if expr == "" || len(schema) == 0 {
		return ""
	}
	_, hasPoints := schema["points"]
	_, hasRefSec := schema["reference_seconds"]
	countKey := ""
	if _, ok := schema["image_count"]; ok {
		countKey = "image_count"
	} else if _, ok := schema["count"]; ok {
		countKey = "count"
	}

	if hasPoints {
		if m := cangyuanTopazPtsRe.FindStringSubmatch(expr); len(m) == 2 {
			return fmt.Sprintf(`tier("default", u("points") * %s / 1000)`, m[1])
		}
		expr = cangyuanTripoPtsRe.ReplaceAllString(expr, `u("points") * $1`)
	}

	expr = cangyuanTokenRateRe.ReplaceAllString(expr, `u("tokens") * $1 / 1000000`)
	expr = cangyuanResQualityRe.ReplaceAllString(expr, `u("resolution") == "$1"`)
	expr = cangyuanResQualitySingleRe.ReplaceAllStringFunc(expr, func(match string) string {
		m := cangyuanResQualitySingleRe.FindStringSubmatch(match)
		if len(m) != 2 {
			return match
		}
		return fmt.Sprintf(`u("resolution") == %q`, strings.ToLower(m[1]))
	})
	expr = cangyuanResHasPairRe.ReplaceAllStringFunc(expr, func(match string) string {
		m := cangyuanResHasPairRe.FindStringSubmatch(match)
		if len(m) != 3 {
			return match
		}
		return fmt.Sprintf(`u("resolution") == %q`, strings.ToLower(m[1]))
	})
	expr = cangyuanResHasNumRe.ReplaceAllStringFunc(expr, func(match string) string {
		m := cangyuanResHasNumRe.FindStringSubmatch(match)
		if len(m) != 2 {
			return match
		}
		res := strings.ToLower(m[1])
		if res == "480" || res == "720" || res == "768" || res == "1080" {
			res += "p"
		}
		return fmt.Sprintf(`u("resolution") == %q`, res)
	})
	expr = cangyuanResEqRe.ReplaceAllStringFunc(expr, func(match string) string {
		m := cangyuanResEqRe.FindStringSubmatch(match)
		if len(m) != 2 {
			return match
		}
		return fmt.Sprintf(`u("resolution") == %q`, strings.ToLower(m[1]))
	})

	expr = cangyuanMidjourneySpeedRe.ReplaceAllString(expr, `u("speed") == "fast"`)
	expr = strings.ReplaceAll(expr, `vref > 0`, `u("reference_video") == "yes"`)
	expr = cangyuanVideoInputRe.ReplaceAllString(expr, `u("video_input") == "yes"`)
	expr = cangyuanMusicOptFmtRe.ReplaceAllString(expr, `u("output_format") == "$1"`)
	expr = cangyuanMusicDurationRe.ReplaceAllString(expr, `u("duration") == "$1"`)
	expr = cangyuanAudioCeilSecRe.ReplaceAllString(expr, `u("seconds") * $1`)
	expr = cangyuanKcharCeilRe.ReplaceAllString(expr, `u("characters") * $1 / 1000`)
	expr = cangyuanKcharRe.ReplaceAllString(expr, `u("characters") * $1 / 1000`)

	expr = cangyuanVsPlusIvsRe.ReplaceAllStringFunc(expr, func(match string) string {
		m := cangyuanVsPlusIvsRe.FindStringSubmatch(match)
		if len(m) != 2 {
			return match
		}
		if hasRefSec {
			return fmt.Sprintf(`u("seconds") * %s + u("reference_seconds") * %s`, m[1], m[1])
		}
		return fmt.Sprintf(`u("seconds") * %s`, m[1])
	})
	expr = cangyuanVsAndIvsRe.ReplaceAllStringFunc(expr, func(match string) string {
		m := cangyuanVsAndIvsRe.FindStringSubmatch(match)
		if len(m) != 3 {
			return match
		}
		if hasRefSec {
			return fmt.Sprintf(`u("seconds") * %s + u("reference_seconds") * %s`, m[1], m[2])
		}
		return fmt.Sprintf(`u("seconds") * %s`, m[1])
	})
	expr = cangyuanVsFallbackRe.ReplaceAllString(expr, `u("seconds") * $1`)

	if countKey != "" {
		expr = cangyuanCountVarRe.ReplaceAllString(expr, fmt.Sprintf(`u("%s")`, countKey))
	}
	return expr
}

func tryProbeNewAPIPricing(ctx context.Context, channel *model.Channel, baseURL string, review *listingCatalog) (map[string]dto.ChannelProbedCostPrice, []string, error) {
	endpoint := pricingAPIRootURL(baseURL) + "/api/pricing"
	headers := http.Header{}
	if strings.TrimSpace(channel.Key) != "" {
		headers.Set("Authorization", "Bearer "+strings.TrimSpace(channel.Key))
	}
	status, body, err := doChannelMaintenanceHTTP(ctx, channel, http.MethodGet, endpoint, headers, nil)
	if err != nil || status != http.StatusOK {
		return nil, nil, err
	}
	var payload struct {
		upstreamCatalogStatus
		Data       []newAPIPricingItem `json:"data"`
		GroupRatio map[string]float64  `json:"group_ratio"`
	}
	if err := common.Unmarshal(body, &payload); err != nil || !payload.complete() || len(payload.Data) == 0 {
		return nil, nil, nil
	}

	defaultGroupRatio := 1.0
	if r, ok := payload.GroupRatio["default"]; ok && r > 0 && !math.IsNaN(r) && !math.IsInf(r, 0) {
		defaultGroupRatio = r
	}

	modelMapping := ""
	if channel.ModelMapping != nil {
		modelMapping = *channel.ModelMapping
	}
	var listed []string
	now := common.GetTimestamp()

	itemsByModel := make(map[string]newAPIPricingItem, len(payload.Data))
	itemsByLower := make(map[string]newAPIPricingItem, len(payload.Data))
	for _, item := range payload.Data {
		name := strings.TrimSpace(item.ModelName)
		if name == "" {
			continue
		}
		itemsByModel[name] = item
		itemsByLower[strings.ToLower(name)] = item
	}
	lookupItem := func(modelName, target string) (newAPIPricingItem, bool) {
		if item, ok := itemsByModel[target]; ok {
			return item, true
		}
		if item, ok := itemsByModel[modelName]; ok {
			return item, true
		}
		if item, ok := itemsByLower[strings.ToLower(target)]; ok {
			return item, true
		}
		if item, ok := itemsByLower[strings.ToLower(modelName)]; ok {
			return item, true
		}
		return newAPIPricingItem{}, false
	}

	if channel.Type == constant.ChannelTypeTaskPlugin {
		plugin, ok := service.PluginOfChannel(channel)
		if !ok || plugin == nil {
			return nil, nil, errors.New("task plugin is not loaded for this channel")
		}
		var authorizedLower map[string]bool
		if authModels, authErr := fetchPricedModels(ctx, channel, baseURL); authErr == nil && len(authModels.Data) > 0 {
			authorizedLower = make(map[string]bool, len(authModels.Data))
			for _, m := range authModels.Data {
				if id := strings.ToLower(strings.TrimSpace(m.ID)); id != "" {
					authorizedLower[id] = true
				}
			}
		}
		isAuthorized := func(modelName, target string) bool {
			if authorizedLower == nil {
				return true
			}
			return authorizedLower[strings.ToLower(target)] || authorizedLower[strings.ToLower(modelName)]
		}
		listingCandidates := channel.GetModels()
		if authorizedLower != nil {
			listingCandidates = mergeModelNames(listingCandidates, plugin.Meta.Models)
		}
		for _, modelName := range listingCandidates {
			target := resolveMappedModelName(modelName, modelMapping)
			if _, found := lookupItem(modelName, target); !found {
				continue
			}
			if !isAuthorized(modelName, target) {
				continue
			}
			listed = append(listed, modelName)
		}

		matched := map[string]dto.ChannelProbedCostPrice{}
		currency := channel.GetOtherSettings().UpstreamCurrency
		for _, modelName := range channel.GetModels() {
			target := resolveMappedModelName(modelName, modelMapping)
			item, found := lookupItem(modelName, target)
			if !found || !isAuthorized(modelName, target) {
				continue
			}
			effectiveRatio := resolveNewAPIItemGroupRatio(item, payload.GroupRatio, defaultGroupRatio)
			schema, _ := plugin.Meta.UsageForModel(modelName)
			if len(schema) == 0 && target != modelName {
				schema, _ = plugin.Meta.UsageForModel(target)
			}
			var expr string
			if rawExpr := strings.TrimSpace(item.BillingExpr); rawExpr != "" {
				candidate := normalizeTaskUsageExprForSchema(rawExpr, schema)
				if effectiveRatio != 1.0 {
					candidate = scaleBillingExpr(candidate, effectiveRatio)
				}
				if billing_setting.SmokeTestTaskExpr(candidate, schema) == nil {
					expr = candidate
				} else if converted := convertCangyuanTaskExpr(rawExpr, schema); converted != "" {
					if effectiveRatio != 1.0 {
						converted = scaleBillingExpr(converted, effectiveRatio)
					}
					expr = converted
				}
			} else if item.QuotaType == 1 && item.ModelPrice > 0 {
				countKey := ""
				if _, hasCount := schema["count"]; hasCount {
					countKey = "count"
				} else if _, hasImgCount := schema["image_count"]; hasImgCount {
					countKey = "image_count"
				}
				if countKey != "" {
					expr = fmt.Sprintf(`tier("request", u("%s") * %s)`, countKey, precisePrice(item.ModelPrice*effectiveRatio))
				}
			}
			if expr == "" {
				continue
			}
			if billing_setting.SmokeTestTaskExpr(expr, schema) == nil {
				matched[modelName] = dto.ChannelProbedCostPrice{
					BillingExpr: expr,
					Source:      "api_pricing",
					UpdatedAt:   now,
				}
			} else {
				review.captureQuote(modelName, item.BillingExpr, currency)
			}
		}
		if len(matched) == 0 && len(listed) == 0 {
			return nil, nil, nil
		}
		return matched, listed, nil
	}

	matched := map[string]dto.ChannelProbedCostPrice{}
	group := billing_setting.GetUpstreamPricingGroup(channel.Id)
	for _, modelName := range channel.GetModels() {
		target := resolveMappedModelName(modelName, modelMapping)
		item, found := lookupItem(modelName, target)
		if !found {
			continue
		}
		if !review.accept(modelName, item.listingKind()) {
			continue
		}
		if !review.acceptEndpointTypes(modelName, item.SupportedEndpointTypes) {
			continue
		}
		if group != "" {
			selected, ok := item.GroupPrices[group]
			if group == "生图" && (target == "nano-banana" || target == "nano-banana-2-lite") {
				selected, ok = item.GroupPrices["官转香蕉"]
			}
			if !ok {
				if review.candidates[modelName] {
					review.excluded[modelName] = true
					continue
				}
				return nil, nil, fmt.Errorf("%w: %s has no %q price", errUpstreamPricingGroup, item.ModelName, group)
			}
			// Structured group prices already include the group's multiplier.
			item.Price, item.ModelPrice = &selected, 0
			cost, ok := buildNewAPIStructuredPriceCost(item, 1, now)
			if !ok {
				if review.candidates[modelName] {
					continue
				}
				return nil, nil, fmt.Errorf("%w: %s has no usable group price", errUpstreamPricingGroup, item.ModelName)
			}
			matched[modelName] = cost
			continue
		}
		effectiveRatio := resolveNewAPIItemGroupRatio(item, payload.GroupRatio, defaultGroupRatio)
		if rawExpr := strings.TrimSpace(item.BillingExpr); rawExpr != "" {
			expr := rawExpr
			if billing_setting.SmokeTestExpr(expr) != nil {
				expr = convertCangyuanOrdinaryExpr(rawExpr)
			}
			if effectiveRatio != 1.0 {
				expr = scaleBillingExpr(expr, effectiveRatio)
			}
			if billing_setting.SmokeTestExpr(expr) == nil {
				matched[modelName] = dto.ChannelProbedCostPrice{
					BillingExpr: expr,
					Source:      "api_pricing",
					UpdatedAt:   now,
				}
			} else {
				review.captureQuote(modelName, item.BillingExpr, channel.GetOtherSettings().UpstreamCurrency)
			}
			continue
		}
		if item.Price != nil {
			if cost, ok := buildNewAPIStructuredPriceCost(item, effectiveRatio, now); ok {
				matched[modelName] = cost
				continue
			}
		}
		if item.QuotaType == 1 && item.ModelPrice > 0 {
			matched[modelName] = dto.ChannelProbedCostPrice{
				BillingExpr: fmt.Sprintf(`tier("request", fixed(%s))`, precisePrice(item.ModelPrice*effectiveRatio)),
				Source:      "api_pricing",
				UpdatedAt:   now,
			}
			continue
		}
		if item.ModelRatio > 0 {
			inPerM := roundPrice12(item.ModelRatio * 2.0 * effectiveRatio)
			compRatio := item.CompletionRatio
			if compRatio <= 0 {
				compRatio = 1.0
			}
			outPerM := roundPrice12(inPerM * compRatio)
			cachePerM := 0.0
			if item.CacheRatio > 0 {
				cachePerM = roundPrice12(inPerM * item.CacheRatio)
			}
			var expr string
			if item.CreateCacheRatio > 0 {
				ccPerM := roundPrice12(inPerM * item.CreateCacheRatio)
				parts := []string{fmt.Sprintf("p * %s", precisePrice(inPerM))}
				if cachePerM > 0 {
					parts = append(parts, fmt.Sprintf("cr * %s", precisePrice(cachePerM)))
				}
				parts = append(parts, fmt.Sprintf("cc * %s", precisePrice(ccPerM)))
				parts = append(parts, fmt.Sprintf("c * %s", precisePrice(outPerM)))
				expr = fmt.Sprintf(`tier("standard", %s)`, strings.Join(parts, " + "))
			}
			matched[modelName] = dto.ChannelProbedCostPrice{
				InputPerM:     inPerM,
				OutputPerM:    outPerM,
				CacheReadPerM: cachePerM,
				BillingExpr:   expr,
				Source:        "api_pricing",
				UpdatedAt:     now,
			}
		}
	}

	if len(matched) == 0 {
		return nil, nil, nil
	}
	return matched, listed, nil
}

func parseFlexibleFloat(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0, false
		}
		parsed, err := strconv.ParseFloat(trimmed, 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

type upstreamPricedModels struct {
	upstreamCatalogStatus
	Data []struct {
		ID      string `json:"id"`
		Pricing *struct {
			Prompt         any `json:"prompt"`
			Completion     any `json:"completion"`
			InputCacheRead any `json:"input_cache_read"`
		} `json:"pricing"`
	} `json:"data"`
}

// OpenAI-compatible channels may return both the authorized models and
// their prices. Use one response for both decisions, including on OpenRouter.
func fetchPricedModels(ctx context.Context, channel *model.Channel, baseURL string) (upstreamPricedModels, error) {
	root := pricingAPIRootURL(baseURL)
	headers, err := buildFetchModelsHeaders(channel, channel.Key)
	if err != nil {
		return upstreamPricedModels{}, sanitizeFetchModelsError(err, channel.Key)
	}
	for _, endpoint := range []string{root + "/v1/models", root + "/api/v1/models"} {
		status, body, err := doChannelMaintenanceHTTP(ctx, channel, http.MethodGet, endpoint, headers, nil)
		if err != nil {
			return upstreamPricedModels{}, sanitizeAdvancedCustomRequestError(err, channel.Key, endpoint)
		}
		if status == http.StatusNotFound {
			continue
		}
		if status != http.StatusOK {
			return upstreamPricedModels{}, fmt.Errorf("upstream model list returned HTTP %d", status)
		}
		var payload upstreamPricedModels
		if err := common.Unmarshal(body, &payload); err != nil || !payload.complete() || len(payload.Data) == 0 {
			return upstreamPricedModels{}, errors.New("upstream did not return a complete model list")
		}
		return payload, nil
	}
	return upstreamPricedModels{}, errors.New("upstream model list returned HTTP 404")
}

func (payload upstreamPricedModels) costs(channel *model.Channel) map[string]dto.ChannelProbedCostPrice {
	now := common.GetTimestamp()
	upstreamByModel := map[string]dto.ChannelProbedCostPrice{}
	for _, item := range payload.Data {
		name := strings.TrimSpace(item.ID)
		if name == "" || item.Pricing == nil {
			continue
		}
		pVal, pOK := parseFlexibleFloat(item.Pricing.Prompt)
		cVal, cOK := parseFlexibleFloat(item.Pricing.Completion)
		if !pOK || !cOK || pVal < 0 || cVal < 0 {
			continue
		}
		if pVal == 0 && cVal == 0 {
			continue
		}
		cost := dto.ChannelProbedCostPrice{
			InputPerM:  roundPrice6(pVal * 1_000_000),
			OutputPerM: roundPrice6(cVal * 1_000_000),
			Source:     "models_pricing",
			UpdatedAt:  now,
		}
		if crVal, crOK := parseFlexibleFloat(item.Pricing.InputCacheRead); crOK && crVal > 0 {
			cost.CacheReadPerM = roundPrice6(crVal * 1_000_000)
		}
		upstreamByModel[name] = cost
	}
	if len(upstreamByModel) == 0 {
		return nil
	}

	modelMapping := ""
	if channel.ModelMapping != nil {
		modelMapping = *channel.ModelMapping
	}
	matched := map[string]dto.ChannelProbedCostPrice{}
	for _, modelName := range channel.GetModels() {
		target := resolveMappedModelName(modelName, modelMapping)
		if price, ok := upstreamByModel[target]; ok {
			matched[modelName] = price
		} else if price, ok := upstreamByModel[modelName]; ok {
			matched[modelName] = price
		}
	}
	return matched
}

func tryProbeRatioConfig(ctx context.Context, channel *model.Channel, baseURL string) (map[string]dto.ChannelProbedCostPrice, bool, error) {
	endpoint := pricingAPIRootURL(baseURL) + "/api/ratio_config"
	headers := http.Header{}
	if strings.TrimSpace(channel.Key) != "" {
		headers.Set("Authorization", "Bearer "+strings.TrimSpace(channel.Key))
	}
	status, body, err := doChannelMaintenanceHTTP(ctx, channel, http.MethodGet, endpoint, headers, nil)
	if err != nil || status != http.StatusOK {
		return nil, false, err
	}
	type ratioConfigMaps struct {
		ModelRatio      map[string]float64 `json:"model_ratio"`
		CompletionRatio map[string]float64 `json:"completion_ratio"`
		CacheRatio      map[string]float64 `json:"cache_ratio"`
		ModelPrice      map[string]float64 `json:"model_price"`
	}
	var wrapped struct {
		Data ratioConfigMaps `json:"data"`
	}
	maps := ratioConfigMaps{}
	if err := common.Unmarshal(body, &wrapped); err == nil && (len(wrapped.Data.ModelRatio) > 0 || len(wrapped.Data.ModelPrice) > 0) {
		maps = wrapped.Data
	} else if err := common.Unmarshal(body, &maps); err != nil {
		return nil, false, nil
	}
	if len(maps.ModelRatio) == 0 && len(maps.ModelPrice) == 0 {
		return nil, false, nil
	}

	now := common.GetTimestamp()
	upstreamByModel := map[string]dto.ChannelProbedCostPrice{}
	for name, price := range maps.ModelPrice {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" || price <= 0 || math.IsNaN(price) || math.IsInf(price, 0) {
			continue
		}
		upstreamByModel[trimmed] = dto.ChannelProbedCostPrice{
			BillingExpr: fmt.Sprintf(`tier("request", fixed(%s))`, formatPriceNumber(price)),
			Source:      "ratio_config",
			UpdatedAt:   now,
		}
	}
	for name, ratio := range maps.ModelRatio {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" || ratio <= 0 || math.IsNaN(ratio) || math.IsInf(ratio, 0) {
			continue
		}
		if _, exists := upstreamByModel[trimmed]; exists {
			continue
		}
		inPerM := roundPrice6(ratio * 2.0)
		compRatio := maps.CompletionRatio[name]
		if compRatio <= 0 {
			compRatio = 1.0
		}
		outPerM := roundPrice6(inPerM * compRatio)
		cachePerM := 0.0
		if cr := maps.CacheRatio[name]; cr > 0 {
			cachePerM = roundPrice6(inPerM * cr)
		}
		upstreamByModel[trimmed] = dto.ChannelProbedCostPrice{
			InputPerM:     inPerM,
			OutputPerM:    outPerM,
			CacheReadPerM: cachePerM,
			Source:        "ratio_config",
			UpdatedAt:     now,
		}
	}

	modelMapping := ""
	if channel.ModelMapping != nil {
		modelMapping = *channel.ModelMapping
	}
	matched := map[string]dto.ChannelProbedCostPrice{}
	for _, modelName := range channel.GetModels() {
		target := resolveMappedModelName(modelName, modelMapping)
		if price, ok := upstreamByModel[target]; ok {
			matched[modelName] = price
		} else if price, ok := upstreamByModel[modelName]; ok {
			matched[modelName] = price
		}
	}
	if len(matched) == 0 {
		return nil, false, nil
	}
	return matched, true, nil
}

type sub2APIUsageSnapshot struct {
	Balance    *float64 `json:"balance"`
	Remaining  *float64 `json:"remaining"`
	IsValid    *bool    `json:"isValid"`
	DailyUsage []struct {
		Date       string  `json:"date"`
		Requests   int     `json:"requests"`
		Cost       float64 `json:"cost"`
		ActualCost float64 `json:"actual_cost"`
	} `json:"daily_usage"`
	ModelStats []struct {
		Model           string  `json:"model"`
		Requests        int     `json:"requests"`
		InputTokens     int64   `json:"input_tokens"`
		OutputTokens    int64   `json:"output_tokens"`
		CacheReadTokens int64   `json:"cache_read_tokens"`
		Cost            float64 `json:"cost"`
		ActualCost      float64 `json:"actual_cost"`
	} `json:"model_stats"`
}

func fetchSub2APIUsageSnapshot(ctx context.Context, channel *model.Channel, baseURL string) (*sub2APIUsageSnapshot, error) {
	endpoint := strings.TrimRight(baseURL, "/") + "/v1/usage"
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+strings.TrimSpace(channel.Key))
	status, body, err := doChannelMaintenanceHTTP(ctx, channel, http.MethodGet, endpoint, headers, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("upstream /v1/usage returned HTTP %d", status)
	}
	snap := &sub2APIUsageSnapshot{}
	if err := common.Unmarshal(body, snap); err != nil {
		return nil, err
	}
	if snap.IsValid != nil && !*snap.IsValid {
		return nil, errors.New("upstream key is invalid (isValid=false)")
	}
	return snap, nil
}

// estimateSub2APIDiscountFactor estimates actual_cost / cost while excluding
// tiny request days dominated by the per-request $0.0005 minimum floor.
func estimateSub2APIDiscountFactor(snap *sub2APIUsageSnapshot) float64 {
	if snap == nil {
		return 1.0
	}
	var sumCost, sumActual float64
	for _, day := range snap.DailyUsage {
		if day.Cost <= 0 || day.ActualCost <= 0 {
			continue
		}
		avgCost := day.Cost / float64(max(day.Requests, 1))
		if avgCost < 0.01 {
			continue
		}
		sumCost += day.Cost
		sumActual += day.ActualCost
	}
	if sumCost > 0 && sumActual > 0 {
		ratio := sumActual / sumCost
		if ratio > 0 && !math.IsNaN(ratio) && !math.IsInf(ratio, 0) && ratio <= 10 {
			return roundPrice6(ratio)
		}
	}
	sumCost, sumActual = 0, 0
	for _, stat := range snap.ModelStats {
		if stat.Cost <= 0 || stat.ActualCost <= 0 {
			continue
		}
		floor := sub2APIMinCostFloorUSD * float64(max(stat.Requests, 1))
		if math.Abs(stat.ActualCost-floor) <= 1e-7 {
			continue
		}
		sumCost += stat.Cost
		sumActual += stat.ActualCost
	}
	if sumCost > 0 && sumActual > 0 {
		ratio := sumActual / sumCost
		if ratio > 0 && !math.IsNaN(ratio) && !math.IsInf(ratio, 0) && ratio <= 10 {
			return roundPrice6(ratio)
		}
	}
	return 1.0
}

func runSub2APIChatProbe(ctx context.Context, channel *model.Channel, baseURL string, modelName string, prompt string, maxTokens int) error {
	base := strings.TrimRight(baseURL, "/")
	key := strings.TrimSpace(channel.Key)
	headers := http.Header{}
	headers.Set("Content-Type", "application/json")

	var endpoint string
	var bodyMap map[string]any
	switch channel.Type {
	case constant.ChannelTypeAnthropic:
		endpoint = base + "/v1/messages"
		headers.Set("x-api-key", key)
		headers.Set("anthropic-version", "2023-06-01")
		bodyMap = map[string]any{
			"model":      modelName,
			"messages":   []map[string]string{{"role": "user", "content": prompt}},
			"max_tokens": maxTokens,
		}
	case constant.ChannelTypeGemini:
		endpoint = fmt.Sprintf("%s/v1beta/models/%s:generateContent", base, modelName)
		headers.Set("x-goog-api-key", key)
		bodyMap = map[string]any{
			"contents": []map[string]any{
				{"role": "user", "parts": []map[string]string{{"text": prompt}}},
			},
			"generationConfig": map[string]int{"maxOutputTokens": maxTokens},
		}
	default:
		endpoint = base + "/v1/chat/completions"
		headers.Set("Authorization", "Bearer "+key)
		bodyMap = map[string]any{
			"model":      modelName,
			"messages":   []map[string]string{{"role": "user", "content": prompt}},
			"max_tokens": maxTokens,
		}
	}
	payload, err := common.Marshal(bodyMap)
	if err != nil {
		return err
	}
	status, _, err := doChannelMaintenanceHTTP(ctx, channel, http.MethodPost, endpoint, headers, payload)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("probe HTTP %d", status)
	}
	return nil
}

func probeChannelCostPrices(ctx context.Context, channel *model.Channel, activeProbe bool) (probePricesResult, error) {
	if channel == nil {
		return probePricesResult{}, errors.New("channel is nil")
	}
	settings := channel.GetOtherSettings()
	probe := *channel
	var pending []string
	if !activeProbe {
		pending = subtractModelNames(settings.UpstreamModelUpdateLastDetectedModels, channel.GetModels())
		probe.Models = strings.Join(mergeModelNames(channel.GetModels(), pending), ",")
	}
	review := newListingCatalog(channel, pending)
	result, err := fetchChannelCostPrices(ctx, &probe, activeProbe, nil, review)
	if err == nil && len(pending) > 0 {
		settings.UpstreamModelUpdateLastDetectedModels = review.pending(pending, &settings, result.ProbedPrices)
	}
	result.apply(&settings, err, channel.Key)
	if saveErr := saveChannelSettingsAndModels(channel, settings, channel.GetModels()); saveErr != nil {
		return result, errors.Join(err, saveErr)
	}
	if result.balanceUSD != nil {
		channel.UpdateBalance(*result.balanceUSD)
		checkChannelLowBalanceAlert(channel, *result.balanceUSD)
	}
	return result, err
}

func (result *probePricesResult) apply(settings *dto.ChannelOtherSettings, probeErr error, key string) {
	if result.Source == "tkeapi_marketplace" {
		settings.UpstreamCurrency = "CNY"
	}
	if settings.ProbedCostPrices == nil {
		settings.ProbedCostPrices = make(map[string]dto.ChannelProbedCostPrice)
	}
	maps.Copy(settings.ProbedCostPrices, result.ProbedPrices)
	result.ProbedPrices = settings.ProbedCostPrices
	settings.PriceLastSyncTime = common.GetTimestamp()
	settings.PriceLastError = strings.Join(result.Errors, "; ")
	if probeErr != nil {
		settings.PriceLastError = balanceErrorText(probeErr, key)
	}
	if len(settings.PriceLastError) > 512 {
		settings.PriceLastError = settings.PriceLastError[:512]
	}
}

// Only fresh costs are returned here. Previously saved costs must never be
// taken as evidence that an upstream still offers a model.
func fetchChannelCostPrices(ctx context.Context, channel *model.Channel, activeProbe bool, catalog *upstreamPricedModels, review *listingCatalog) (probePricesResult, error) {
	var result probePricesResult
	baseURL := strings.TrimRight(strings.TrimSpace(channel.GetBaseURL()), "/")
	if baseURL == "" {
		return result, errors.New("channel base_url is empty")
	}
	if pricingAPIRootURL(baseURL) == "https://xcmapi.org" {
		return probeXCMPricing(ctx, channel)
	}
	settings := channel.GetOtherSettings()
	factor := upstreamToInternalUSDFactor(settings)
	prices, listed, probeErr := tryProbeNewAPIPricing(ctx, channel, baseURL, review)
	if errors.Is(probeErr, errUpstreamPricingGroup) {
		return result, probeErr
	}
	apiListed := listed
	source := "api_pricing"
	if len(prices) == 0 && channel.Type == constant.ChannelTypeTaskPlugin {
		var err error
		prices, listed, err = tryProbeMarketplacePricing(ctx, channel, baseURL)
		source = "api_marketplace"
		if probeErr == nil {
			probeErr = err
		}
	}
	if len(prices) == 0 {
		var err error
		prices, listed, err = tryProbeTkeAPIMarketplacePricing(ctx, channel, baseURL, review)
		source = "tkeapi_marketplace"
		if probeErr == nil {
			probeErr = err
		}
	}
	if len(prices) == 0 && channel.Type == constant.ChannelTypeTaskPlugin {
		if len(apiListed) > 0 && len(review.quotes) > 0 && len(apiListed) == len(channel.GetModels()) {
			return probePricesResult{Source: "api_pricing", listedPluginModels: apiListed}, nil
		}
		if probeErr == nil {
			probeErr = errors.New("upstream /api/pricing did not return compatible task-plugin pricing")
		}
		return result, probeErr
	}
	if len(prices) == 0 {
		if catalog == nil {
			payload, _ := fetchPricedModels(ctx, channel, baseURL)
			catalog = &payload
		}
		prices = catalog.costs(channel)
		source = "models_pricing"
	}
	if len(prices) == 0 {
		prices, _, _ = tryProbeRatioConfig(ctx, channel, baseURL)
		source = "ratio_config"
	}
	if source == "api_pricing" && channel.Type != constant.ChannelTypeTaskPlugin && len(review.candidates) > 0 && billing_setting.GetUpstreamPricingGroup(channel.Id) == "" {
		// A partial pricing API may omit a new model whose rates are embedded
		// directly in the listing. Never replace a live or group-specific cost.
		var embedded map[string]dto.ChannelProbedCostPrice
		for name := range review.candidates {
			if _, ok := prices[name]; ok || review.excluded[name] || review.quotes[name] != "" {
				continue
			}
			if catalog == nil {
				payload, err := fetchPricedModels(ctx, channel, baseURL)
				if err != nil {
					break
				}
				catalog = &payload
			}
			if embedded == nil {
				embedded = catalog.costs(channel)
				if len(embedded) == 0 {
					break
				}
			}
			if cost, ok := embedded[name]; ok {
				prices[name] = cost
			}
		}
	}
	if len(prices) > 0 {
		if source != "tkeapi_marketplace" {
			for name, cost := range prices {
				prices[name] = scaleProbedCostPrice(cost, factor)
			}
		}
		return probePricesResult{Source: source, ProbedCount: len(prices), ProbedPrices: prices, listedPluginModels: listed}, nil
	}

	// Sub2API /v1/usage (passive read + optional bounded 2-point probe)
	snap, err := fetchSub2APIUsageSnapshot(ctx, channel, baseURL)
	if err != nil {
		return result, err
	}
	result.ProbedPrices = make(map[string]dto.ChannelProbedCostPrice)
	result.Source = "sub2api_usage"
	result.DiscountFactor = estimateSub2APIDiscountFactor(snap)
	if snap.Remaining != nil && !math.IsNaN(*snap.Remaining) && !math.IsInf(*snap.Remaining, 0) {
		internalBalance := *snap.Remaining * factor
		result.balanceUSD = &internalBalance
	} else if snap.Balance != nil && !math.IsNaN(*snap.Balance) && !math.IsInf(*snap.Balance, 0) {
		internalBalance := *snap.Balance * factor
		result.balanceUSD = &internalBalance
	}

	if activeProbe {
		models := channel.GetModels()
		modelMapping := ""
		if channel.ModelMapping != nil {
			modelMapping = *channel.ModelMapping
		}
		probed := 0
		now := common.GetTimestamp()
		for _, modelName := range models {
			if ctx.Err() != nil || probed >= maxSub2APIActiveProbeModels {
				break
			}
			target := resolveMappedModelName(modelName, modelMapping)
			nonce := common.GetRandomString(8)
			p1 := fmt.Sprintf("Nonce %s-a. Reply OK.", nonce)
			var sb strings.Builder
			fmt.Fprintf(&sb, "Nonce %s-b. Write a short list of 40 nouns. ", nonce)
			for i := range 180 {
				fmt.Fprintf(&sb, "w%d ", i)
			}
			p2 := sb.String()

			before, err := fetchSub2APIUsageSnapshot(ctx, channel, baseURL)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %s", modelName, balanceErrorText(err, channel.Key)))
				continue
			}
			if err := runSub2APIChatProbe(ctx, channel, baseURL, target, p1, 8); err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %s", modelName, balanceErrorText(err, channel.Key)))
				continue
			}
			time.Sleep(1500 * time.Millisecond)
			mid, err := fetchSub2APIUsageSnapshot(ctx, channel, baseURL)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %s", modelName, balanceErrorText(err, channel.Key)))
				continue
			}
			if err := runSub2APIChatProbe(ctx, channel, baseURL, target, p2, 40); err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %s", modelName, balanceErrorText(err, channel.Key)))
				continue
			}
			time.Sleep(1500 * time.Millisecond)
			after, err := fetchSub2APIUsageSnapshot(ctx, channel, baseURL)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %s", modelName, balanceErrorText(err, channel.Key)))
				continue
			}

			solved, ok := solveSub2APITwoPointCost(before, mid, after, target, result.DiscountFactor)
			if !ok {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: unable to solve 2-point cost delta", modelName))
				continue
			}
			solved = scaleProbedCostPrice(solved, factor)
			solved.UpdatedAt = now
			result.ProbedPrices[modelName] = solved
			probed++
		}
		result.ProbedCount = probed
	} else {
		result.ProbedCount = len(settings.ProbedCostPrices)
	}
	return result, nil
}

func findModelStats(snap *sub2APIUsageSnapshot, modelName string) (inTok, outTok, crTok int64, cost, actual float64) {
	if snap == nil {
		return 0, 0, 0, 0, 0
	}
	for _, s := range snap.ModelStats {
		if s.Model == modelName {
			return s.InputTokens, s.OutputTokens, s.CacheReadTokens, s.Cost, s.ActualCost
		}
	}
	return 0, 0, 0, 0, 0
}

func solveSub2APITwoPointCost(before, mid, after *sub2APIUsageSnapshot, modelName string, discount float64) (dto.ChannelProbedCostPrice, bool) {
	in0, out0, cr0, cost0, _ := findModelStats(before, modelName)
	in1, out1, cr1, cost1, _ := findModelStats(mid, modelName)
	in2, out2, cr2, cost2, _ := findModelStats(after, modelName)
	dIn1, dOut1, dCr1, dCost1 := float64(in1-in0), float64(out1-out0), float64(cr1-cr0), (cost1-cost0)*1e6
	dIn2, dOut2, dCr2, dCost2 := float64(in2-in1), float64(out2-out1), float64(cr2-cr1), (cost2-cost1)*1e6
	if dCr1 != 0 || dCr2 != 0 || dCost1 <= 0 || dCost2 <= 0 {
		return dto.ChannelProbedCostPrice{}, false
	}
	det := dIn1*dOut2 - dIn2*dOut1
	if math.Abs(det) < 1e-6 {
		return dto.ChannelProbedCostPrice{}, false
	}
	nomIn := (dCost1*dOut2 - dCost2*dOut1) / det
	nomOut := (dIn1*dCost2 - dIn2*dCost1) / det
	if math.IsNaN(nomIn) || math.IsInf(nomIn, 0) || nomIn < 0 ||
		math.IsNaN(nomOut) || math.IsInf(nomOut, 0) || nomOut < 0 {
		return dto.ChannelProbedCostPrice{}, false
	}
	if discount <= 0 || math.IsNaN(discount) || math.IsInf(discount, 0) {
		discount = 1.0
	}
	return dto.ChannelProbedCostPrice{
		InputPerM:  roundPrice6(nomIn * discount),
		OutputPerM: roundPrice6(nomOut * discount),
		Source:     "sub2api_probe",
	}, true
}

type channelModelChange struct {
	ChannelID int      `json:"channel_id"`
	Added     []string `json:"added_models"`
	Removed   []string `json:"removed_models"`
}

type channelSellingPriceSyncSummary struct {
	ModelChanges  []channelModelChange `json:"model_changes,omitempty"`
	UpdatedModels []string             `json:"updated_models"`
	SkippedLocked []string             `json:"skipped_locked"`
	SkippedNoCost []string             `json:"skipped_no_cost"`
	ProbedCount   int                  `json:"probed_count,omitempty"`
	Errors        []string             `json:"errors,omitempty"`
}

func loadGlobalLockedModels() (map[string]bool, error) {
	locked := map[string]bool{}
	var opt model.Option
	if err := model.DB.Where(&model.Option{Key: "billing_setting.locked_models"}).Limit(1).Find(&opt).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(opt.Value) == "" {
		return locked, nil
	}
	var list []string
	if err := common.UnmarshalJsonStr(opt.Value, &list); err != nil {
		return nil, fmt.Errorf("invalid locked model list: %w", err)
	}
	for _, m := range list {
		if trimmed := strings.TrimSpace(m); trimmed != "" {
			locked[trimmed] = true
		}
	}
	return locked, nil
}

func syncChannelSellingPrices(ctx context.Context, onlyChannelID int) (channelSellingPriceSyncSummary, error) {
	channels, err := model.GetAllChannels(0, 0, true, false)
	if err != nil {
		return channelSellingPriceSyncSummary{}, err
	}
	return applyChannelSellingPrices(ctx, channels, onlyChannelID, nil, nil)
}

// Compute winners against the proposed model lists so new models receive a
// price in this run and a removed high-priority route cannot win.
func applyChannelSellingPrices(ctx context.Context, channels []*model.Channel, onlyChannelID int, updates []model.ChannelPriceUpdate, reviews []modelListing) (channelSellingPriceSyncSummary, error) {
	summary := channelSellingPriceSyncSummary{
		UpdatedModels: []string{},
		SkippedLocked: []string{},
		SkippedNoCost: []string{},
		Errors:        []string{},
	}
	enabled := make([]*model.Channel, 0, len(channels))
	for _, ch := range channels {
		if ch != nil && ch.Status == common.ChannelStatusEnabled {
			enabled = append(enabled, ch)
		}
	}
	sort.Slice(enabled, func(i, j int) bool {
		pi, pj := enabled[i].GetPriority(), enabled[j].GetPriority()
		if pi != pj {
			return pi > pj
		}
		return enabled[i].Id < enabled[j].Id
	})

	locked, err := loadGlobalLockedModels()
	if err != nil {
		return summary, err
	}
	prepared := make(map[int]*model.ChannelPriceUpdate, len(updates))
	for i := range updates {
		prepared[updates[i].Before.Id] = &updates[i]
	}

	// Multiple ordinary routes can inherit a single model-level price.
	// Keep the current price of unselected routes when a winner changes.
	reviewed := make(map[listingKey]string, len(reviews))
	ordinaryNames := make(map[string]bool)
	for _, row := range reviews {
		reviewed[listingKey{row.ChannelID, row.ModelName}] = row.SellingExpr
		if row.PluginKey == "" {
			ordinaryNames[row.ModelName] = true
		}
	}

	type winnerCandidate struct {
		channel    *model.Channel
		cost       dto.ChannelProbedCostPrice
		markup     float64
		pluginKey  string
		taskSchema map[string]jsplugin.UsageFieldSchema
	}
	ordinaryWinners := map[string]winnerCandidate{}
	ordinaryRoutes := map[string][]winnerCandidate{}
	pluginWinners := map[string]map[string]winnerCandidate{} // modelName -> pluginKey -> winner
	for _, ch := range enabled {
		var settings dto.ChannelOtherSettings
		var models []string
		if update := prepared[ch.Id]; update != nil {
			settings, models = update.Settings, update.Models
		} else {
			settings, models = ch.GetOtherSettings(), ch.GetModels()
		}
		for _, name := range settings.PriceLockedModels {
			if trimmed := strings.TrimSpace(name); trimmed != "" {
				locked[trimmed] = true
			}
		}
		eligible := settings.PriceAutoSyncEnabled || ch.Id == onlyChannelID
		isPlugin := ch.Type == constant.ChannelTypeTaskPlugin
		for _, modelName := range models {
			cost, hasCost := settings.ProbedCostPrices[modelName]
			markup, _ := listingMarkup(settings, modelName)
			override := settings.ListingPriceOverrides[modelName]
			if reviews != nil {
				if expr, selected := reviewed[listingKey{ch.Id, modelName}]; selected {
					override = expr
				} else {
					if isPlugin || !ordinaryNames[modelName] {
						continue
					}
					override = currentListingExpr(ch, modelName)
					if override == "" {
						// Changing the model billing mode would also replace a
						// sibling's legacy token or per-request price.
						if _, _, configured := ratio_setting.GetModelRatioOrPrice(modelName); configured {
							return summary, common.NewMessage("Price locked")
						}
						continue
					}
				}
			}
			if override != "" {
				cost, markup = dto.ChannelProbedCostPrice{BillingExpr: override}, 0
			} else if !eligible || !hasCost {
				continue
			}
			if isPlugin {
				pluginKey, schema, ok := taskPluginUsageSchemaForModel(ch, modelName)
				if !ok || pluginKey == "" {
					if reviews != nil {
						return summary, common.NewMessage("This listing has changed. Refresh and review it again.")
					}
					continue
				}
				if pluginWinners[modelName] == nil {
					pluginWinners[modelName] = map[string]winnerCandidate{}
				}
				if _, alreadyWon := pluginWinners[modelName][pluginKey]; alreadyWon {
					continue
				}
				pluginWinners[modelName][pluginKey] = winnerCandidate{
					channel:    ch,
					cost:       cost,
					markup:     markup,
					pluginKey:  pluginKey,
					taskSchema: schema,
				}
				continue
			}
			ordinaryRoutes[modelName] = append(ordinaryRoutes[modelName], winnerCandidate{channel: ch, cost: cost, markup: markup})
			if _, alreadyWon := ordinaryWinners[modelName]; alreadyWon {
				continue
			}
			ordinaryWinners[modelName] = winnerCandidate{
				channel: ch,
				cost:    cost,
				markup:  markup,
			}
		}
	}

	// A shared ordinary ID retains its primary list price. Each route
	// has its own validated tariff, including retries at equal group ratios.
	routePrices := make(map[string]map[string]string)
	for name, candidates := range ordinaryRoutes {
		if locked[name] {
			continue
		}
		for _, cand := range candidates {
			if onlyChannelID > 0 && cand.channel.Id != onlyChannelID {
				continue
			}
			id := strconv.Itoa(cand.channel.Id)
			previous, configured := billing_setting.GetChannelBillingExpr(cand.channel.Id, name)
			if !configured && len(candidates) < 2 {
				continue
			}
			price, err := applyMarkupToCostPrice(cand.cost, cand.markup)
			if err != nil {
				return summary, fmt.Errorf("channel %d price for %s: %w", cand.channel.Id, name, err)
			}
			if previous == price {
				continue
			}
			if routePrices[id] == nil {
				routePrices[id] = map[string]string{}
			}
			routePrices[id][name] = price
		}
	}

	if onlyChannelID > 0 {
		for modelName, cand := range ordinaryWinners {
			if cand.channel.Id != onlyChannelID {
				delete(ordinaryWinners, modelName)
			}
		}
		for modelName, byPlugin := range pluginWinners {
			for pluginKey, cand := range byPlugin {
				if cand.channel.Id != onlyChannelID {
					delete(byPlugin, pluginKey)
				}
			}
			if len(byPlugin) == 0 {
				delete(pluginWinners, modelName)
			}
		}
	}

	modelSet := map[string]bool{}
	for m := range ordinaryWinners {
		modelSet[m] = true
	}
	for m := range pluginWinners {
		modelSet[m] = true
	}
	modelNames := make([]string, 0, len(modelSet))
	for m := range modelSet {
		modelNames = append(modelNames, m)
	}
	slices.Sort(modelNames)

	entries := make(map[string]model.ModelPricingEntry, len(modelNames))
	if len(modelNames) > 0 {
		snapshot, err := model.GetModelPricingSnapshot(modelNames)
		if err != nil {
			return summary, err
		}
		for _, entry := range snapshot.Entries {
			entries[entry.ModelName] = entry
		}
	}

	changes := make([]model.ModelPricingChange, 0, len(modelNames))
	for _, modelName := range modelNames {
		if locked[modelName] {
			summary.SkippedLocked = append(summary.SkippedLocked, modelName)
			continue
		}
		entry, exists := entries[modelName]
		expectedVersion := model.ModelPricingVersion(model.PricingValues{})
		draft := model.PricingValues{}
		if exists {
			expectedVersion = entry.Version
			maps.Copy(draft, entry.Configured)
		}
		changed := false

		if cand, ok := ordinaryWinners[modelName]; ok {
			sellingExpr, err := applyMarkupToCostPrice(cand.cost, cand.markup)
			if err != nil {
				summary.Errors = append(summary.Errors, fmt.Sprintf("%s: %s", modelName, err.Error()))
			} else {
				currentMode, _ := entry.Effective["billing_setting.billing_mode"].(string)
				currentExpr, _ := entry.Effective["billing_setting.billing_expr"].(string)
				if currentMode != billing_setting.BillingModeTieredExpr || strings.TrimSpace(currentExpr) != strings.TrimSpace(sellingExpr) {
					draft["billing_setting.billing_mode"] = billing_setting.BillingModeTieredExpr
					draft["billing_setting.billing_expr"] = sellingExpr
					changed = true
				}
			}
		}

		if byPlugin := pluginWinners[modelName]; len(byPlugin) > 0 {
			variants := map[string]any{}
			if existing, ok := draft[billing_setting.PluginBillingExprOption].(map[string]any); ok {
				maps.Copy(variants, existing)
			}
			pluginKeys := make([]string, 0, len(byPlugin))
			for pk := range byPlugin {
				pluginKeys = append(pluginKeys, pk)
			}
			slices.Sort(pluginKeys)
			pluginChanged := false
			for _, pluginKey := range pluginKeys {
				cand := byPlugin[pluginKey]
				sellingExpr, err := applyMarkupToCostPriceWithSchema(cand.cost, cand.markup, cand.taskSchema)
				if err != nil {
					summary.Errors = append(summary.Errors, fmt.Sprintf("%s (%s): %s", modelName, pluginKey, err.Error()))
					continue
				}
				currentExpr, _ := billing_setting.GetPluginBillingExpr(pluginKey, modelName)
				if strings.TrimSpace(currentExpr) != strings.TrimSpace(sellingExpr) {
					variants[pluginKey] = sellingExpr
					pluginChanged = true
				}
			}
			if pluginChanged {
				draft[billing_setting.PluginBillingExprOption] = variants
				changed = true
			}
		}

		if !changed {
			continue
		}
		changes = append(changes, model.ModelPricingChange{
			ModelName:       modelName,
			ExpectedVersion: expectedVersion,
			Pricing:         draft,
		})
	}

	if len(changes) == 0 && len(updates) == 0 && len(routePrices) == 0 {
		return summary, nil
	}
	if err := ctx.Err(); err != nil {
		return summary, err
	}
	if reviews != nil && len(summary.SkippedLocked) > 0 {
		return summary, common.NewMessage("Price locked")
	}
	if reviews != nil && len(summary.Errors) > 0 {
		return summary, errors.New(summary.Errors[0])
	}
	modelChanges := summarizeChannelListings(updates, &summary)
	if err := model.UpdateModelPricingAndChannels(changes, updates, routePrices); err != nil {
		return summary, err
	}
	summary.ModelChanges = modelChanges
	for _, update := range updates {
		if update.BalanceUSD != nil {
			ch := *update.Before
			ch.Models = strings.Join(update.Models, ",")
			ch.SetOtherSettings(update.Settings)
			checkChannelLowBalanceAlert(&ch, *update.BalanceUSD)
		}
	}
	if len(modelChanges) > 0 {
		model.BumpSyncTopic(model.SyncTopicChannels)
		model.InitChannelCache()
	}
	for _, chg := range changes {
		summary.UpdatedModels = append(summary.UpdatedModels, chg.ModelName)
	}
	return summary, nil
}

func summarizeChannelListings(updates []model.ChannelPriceUpdate, summary *channelSellingPriceSyncSummary) []channelModelChange {
	var listings []channelModelChange
	for _, update := range updates {
		original := update.Before.GetModels()
		added := subtractModelNames(update.Models, original)
		removed := subtractModelNames(original, update.Models)
		for _, name := range update.Settings.UpstreamModelUpdateLastDetectedModels {
			if _, priced := update.Settings.ProbedCostPrices[name]; !priced {
				summary.SkippedNoCost = mergeModelNames(summary.SkippedNoCost, []string{name})
			}
		}
		if len(added)+len(removed) > 0 {
			listings = append(listings, channelModelChange{ChannelID: update.Before.Id, Added: added, Removed: removed})
		}
	}
	return listings
}

func validateUpstreamModelList(names []string) error {
	if len(names) == 0 {
		return errors.New("upstream returned an empty model list")
	}
	for _, name := range names {
		if name == "" || len(name) > 255 || strings.Contains(name, ",") {
			return errors.New("upstream returned an invalid model name")
		}
	}
	return nil
}

func prepareChannelPriceSync(ctx context.Context, ch *model.Channel, detectOnly bool) (model.ChannelPriceUpdate, int, error) {
	settings := ch.GetOtherSettings()
	original := ch.GetModels()
	probe := *ch
	var upstream []string
	var catalog *upstreamPricedModels
	var listErr error
	switch ch.Type {
	case constant.ChannelTypeOpenAI, constant.ChannelTypeNewAPI, constant.ChannelTypeOpenRouter, constant.ChannelTypeSub2API:
		key, _, apiErr := probe.GetNextEnabledKey()
		if apiErr != nil {
			settings.PriceLastError = balanceErrorText(apiErr, ch.Key)
			settings.PriceLastSyncTime = common.GetTimestamp()
			return model.ChannelPriceUpdate{Before: ch, Models: original, Settings: settings}, 0, apiErr
		}
		probe.Key = strings.TrimSpace(key)
		payload, err := fetchPricedModels(ctx, &probe, probe.GetBaseURL())
		catalog, listErr = &payload, err
		for _, item := range payload.Data {
			upstream = append(upstream, strings.TrimSpace(item.ID))
		}
	default:
		upstream, listErr = fetchChannelUpstreamModelIDs(&probe)
	}
	if listErr == nil {
		listErr = validateUpstreamModelList(upstream)
	}
	var added, removed []string
	mapping := normalizeChannelModelMapping(ch)
	plugin, isPlugin := service.PluginOfChannel(ch)
	next := original
	if listErr == nil {
		added, removed = collectPendingUpstreamModelChangesFromModels(original, upstream, settings.UpstreamModelUpdateIgnoredModels, mapping)
		if isPlugin {
			added = intersectModelNames(added, plugin.Meta.Models)
		}
		probe.Models = strings.Join(applySelectedModelChanges(original, added, removed), ",")
	}
	review := newListingCatalog(ch, added)
	var result probePricesResult
	var priceErr error
	// A manual check can inspect supported catalogues without applying any
	// changes to live prices, balances, or routes. Do not issue active probes.
	probePrices := !detectOnly || (listErr == nil && (settings.PriceAutoSyncEnabled || catalog != nil || isPlugin))
	if probePrices {
		result, priceErr = fetchChannelCostPrices(ctx, &probe, false, catalog, review)
	}
	if isPlugin && listErr == nil {
		// Without a live list route, plugin declarations are a capability
		// limit. Only models actually listed in the provider catalogue exist.
		if _, live := plugin.Meta.ModelListRoute(); !live {
			if len(result.listedPluginModels) == 0 {
				listErr = errors.New("upstream did not return a plugin model catalogue")
			} else {
				added, removed = collectPendingUpstreamModelChangesFromModels(original, result.listedPluginModels, settings.UpstreamModelUpdateIgnoredModels, mapping)
				upstream = result.listedPluginModels
			}
		}
	}
	if listErr == nil {
		if priceErr != nil && review.scope != "" {
			// A failed pricing endpoint cannot classify a mixed catalogue.
			added = intersectModelNames(added, settings.UpstreamModelUpdateLastDetectedModels)
		}
		if probePrices {
			added = review.pending(added, &settings, result.ProbedPrices)
			if result.Source == "tkeapi_marketplace" {
				settings.UpstreamCurrency = "CNY"
			}
		}
		settings.UpstreamModelUpdateLastCheckTime = common.GetTimestamp()
		known := mergeModelNames(settings.ListingHiddenModels, settings.UpstreamModelUpdateLastDetectedModels)
		_, missing := collectPendingUpstreamModelChangesFromModels(known, upstream, nil, mapping)
		if detectOnly {
			settings.UpstreamModelUpdateLastRemovedModels = removed
		} else {
			next = subtractModelNames(original, removed)
			missing = mergeModelNames(removed, missing)
			settings.UpstreamModelUpdateLastRemovedModels = nil
		}
		for _, name := range missing {
			delete(settings.ProbedCostPrices, name)
			delete(settings.ListingUpstreamQuotes, name)
		}
		setListingCandidates(&settings, added, missing)
	}
	if detectOnly {
		if priceErr != nil {
			settings.PriceLastError = balanceErrorText(priceErr, probe.Key)
		}
		return model.ChannelPriceUpdate{Before: ch, Models: original, Settings: settings}, result.ProbedCount, listErr
	}
	err := errors.Join(listErr, priceErr)
	result.apply(&settings, err, probe.Key)
	return model.ChannelPriceUpdate{Before: ch, Models: next, Settings: settings, BalanceUSD: result.balanceUSD}, result.ProbedCount, err
}

func runScheduledChannelPriceSync(ctx context.Context, report func(processed, total int)) (channelSellingPriceSyncSummary, error) {
	channels, err := model.GetAllChannels(0, 0, true, false)
	if err != nil {
		return channelSellingPriceSyncSummary{}, err
	}
	var targets []*model.Channel
	for _, ch := range channels {
		if ch != nil && ch.Status == common.ChannelStatusEnabled && ch.GetOtherSettings().PriceAutoSyncEnabled {
			targets = append(targets, ch)
		}
	}
	if report != nil {
		report(0, len(targets))
	}
	totalProbed := 0
	var errs []string
	updates := make([]model.ChannelPriceUpdate, 0, len(targets))
	for i, ch := range targets {
		if err := ctx.Err(); err != nil {
			return channelSellingPriceSyncSummary{}, err
		}
		update, count, err := prepareChannelPriceSync(ctx, ch, false)
		totalProbed += count
		if err != nil {
			errs = append(errs, fmt.Sprintf("#%d(%s): %s", ch.Id, ch.Name, update.Settings.PriceLastError))
		}
		updates = append(updates, update)
		if report != nil {
			report(i+1, len(targets))
		}
	}
	summary, err := applyChannelSellingPrices(ctx, channels, 0, updates, nil)
	summary.ProbedCount = totalProbed
	summary.Errors = append(errs, summary.Errors...)
	return summary, err
}

type channelPriceMaintenanceModelRow struct {
	ModelName        string                      `json:"model_name"`
	Locked           bool                        `json:"locked"`
	Cost             *dto.ChannelProbedCostPrice `json:"cost,omitempty"`
	SellingExpr      string                      `json:"selling_expr,omitempty"`
	CurrentMode      string                      `json:"current_mode,omitempty"`
	CurrentExpr      string                      `json:"current_expr,omitempty"`
	IsPriorityWinner bool                        `json:"is_priority_winner"`
	WinnerChannelID  int                         `json:"winner_channel_id,omitempty"`
	WinnerName       string                      `json:"winner_name,omitempty"`
	WinnerPriority   int64                       `json:"winner_priority,omitempty"`
	MarkupError      string                      `json:"markup_error,omitempty"`
	MarkupOverride   *float64                    `json:"markup_override,omitempty"`
	CustomPrice      bool                        `json:"custom_price,omitempty"`
}

func buildChannelPriceMaintenanceResponse(channel *model.Channel) (gin.H, error) {
	settings := channel.GetOtherSettings()
	models := channel.GetModels()
	lockedSet := map[string]bool{}
	for _, m := range settings.PriceLockedModels {
		lockedSet[strings.TrimSpace(m)] = true
	}

	allChannels, _ := model.GetAllChannels(0, 0, true, false)
	sort.Slice(allChannels, func(i, j int) bool {
		pi, pj := allChannels[i].GetPriority(), allChannels[j].GetPriority()
		if pi != pj {
			return pi > pj
		}
		return allChannels[i].Id < allChannels[j].Id
	})
	isPlugin := channel.Type == constant.ChannelTypeTaskPlugin
	pluginKey := ""
	if isPlugin {
		pluginKey = channel.GetSetting().TaskPluginKey
	}
	winnerByModel := map[string]*model.Channel{}
	for _, ch := range allChannels {
		if ch == nil || ch.Status != common.ChannelStatusEnabled {
			continue
		}
		if isPlugin {
			if ch.Type != constant.ChannelTypeTaskPlugin || ch.GetSetting().TaskPluginKey != pluginKey {
				continue
			}
		} else if ch.Type == constant.ChannelTypeTaskPlugin {
			continue
		}
		chSettings := ch.GetOtherSettings()
		if !chSettings.PriceAutoSyncEnabled && ch.Id != channel.Id {
			continue
		}
		for _, m := range ch.GetModels() {
			if _, ok := winnerByModel[m]; ok {
				continue
			}
			if _, hasCost := chSettings.ProbedCostPrices[m]; hasCost {
				winnerByModel[m] = ch
			}
		}
	}

	snapshot, err := model.GetModelPricingSnapshot(models)
	if err != nil {
		return nil, err
	}
	entries := make(map[string]model.ModelPricingEntry, len(snapshot.Entries))
	for _, entry := range snapshot.Entries {
		entries[entry.ModelName] = entry
	}

	rows := make([]channelPriceMaintenanceModelRow, 0, len(models))
	for _, modelName := range models {
		row := channelPriceMaintenanceModelRow{
			ModelName: modelName,
			Locked:    lockedSet[modelName],
		}
		var taskSchema map[string]jsplugin.UsageFieldSchema
		if isPlugin {
			_, taskSchema, _ = taskPluginUsageSchemaForModel(channel, modelName)
			if expr, ok := billing_setting.GetPluginBillingExpr(pluginKey, modelName); ok {
				row.CurrentMode = billing_setting.BillingModeTieredExpr
				row.CurrentExpr = expr
			}
		} else if price, ok := billing_setting.GetChannelBillingExpr(channel.Id, modelName); ok {
			row.CurrentMode = billing_setting.BillingModeTieredExpr
			row.CurrentExpr = price
		} else if entry, ok := entries[modelName]; ok {
			if mode, ok := entry.Effective["billing_setting.billing_mode"].(string); ok {
				row.CurrentMode = mode
			}
			if expr, ok := entry.Effective["billing_setting.billing_expr"].(string); ok {
				row.CurrentExpr = expr
			}
		}
		if cost, ok := settings.ProbedCostPrices[modelName]; ok {
			costCopy := cost
			row.Cost = &costCopy
			markup, custom := listingMarkup(settings, modelName)
			if custom {
				row.MarkupOverride = &markup
			}
			sellingExpr, markupErr := applyMarkupToCostPriceWithSchema(cost, markup, taskSchema)
			if markupErr != nil {
				row.MarkupError = markupErr.Error()
			} else {
				row.SellingExpr = sellingExpr
			}
		}
		if override := settings.ListingPriceOverrides[modelName]; override != "" {
			row.SellingExpr, row.MarkupError, row.CustomPrice = override, "", true
		}
		if winner, ok := winnerByModel[modelName]; ok {
			row.IsPriorityWinner = winner.Id == channel.Id
			row.WinnerChannelID = winner.Id
			row.WinnerName = winner.Name
			row.WinnerPriority = winner.GetPriority()
		}
		rows = append(rows, row)
	}

	upstreamCurrency := strings.ToUpper(strings.TrimSpace(settings.UpstreamCurrency))
	if upstreamCurrency == "" {
		upstreamCurrency = "USD"
	}
	return gin.H{
		"channel_id":              channel.Id,
		"channel_name":            channel.Name,
		"channel_priority":        channel.GetPriority(),
		"balance":                 channel.Balance,
		"balance_updated_time":    channel.BalanceUpdatedTime,
		"balance_alert_threshold": settings.BalanceAlertThreshold,
		"balance_last_alert_time": settings.BalanceLastAlertTime,
		"upstream_currency":       upstreamCurrency,
		"upstream_unit_cost_cny":  settings.UpstreamUnitCostCNY,
		"price_auto_sync_enabled": settings.PriceAutoSyncEnabled,
		"price_markup_percent":    settings.PriceMarkupPercent,
		"price_locked_models":     normalizeLockedModelList(settings.PriceLockedModels),
		"price_last_sync_time":    settings.PriceLastSyncTime,
		"price_last_error":        settings.PriceLastError,
		"models":                  rows,
	}, nil
}

func GetChannelPriceMaintenance(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	channel, err := model.GetChannelById(id, true)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorT(c, "Channel not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	data, err := buildChannelPriceMaintenanceResponse(channel)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

func UpdateChannelPriceMaintenance(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var req struct {
		PriceAutoSyncEnabled     *bool     `json:"price_auto_sync_enabled"`
		PriceMarkupPercent       *float64  `json:"price_markup_percent"`
		PriceLockedModels        *[]string `json:"price_locked_models"`
		UpstreamCurrency         *string   `json:"upstream_currency"`
		UpstreamUnitCostCNY      *float64  `json:"upstream_unit_cost_cny"`
		ClearUpstreamUnitCostCNY bool      `json:"clear_upstream_unit_cost_cny"`
		BalanceAlertThreshold    *float64  `json:"balance_alert_threshold"`
		ClearBalanceThreshold    bool      `json:"clear_balance_threshold"`
		ApplySellingPrices       bool      `json:"apply_selling_prices"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	if req.ApplySellingPrices && c.GetInt("role") < common.RoleRootUser {
		common.ApiErrorT(c, "Only root users can apply global model selling prices")
		return
	}
	channel, err := model.GetChannelById(id, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	settings := channel.GetOtherSettings()
	oldFactor := upstreamToInternalUSDFactor(settings)
	if req.PriceAutoSyncEnabled != nil {
		settings.PriceAutoSyncEnabled = *req.PriceAutoSyncEnabled
	}
	if req.PriceMarkupPercent != nil {
		settings.PriceMarkupPercent = *req.PriceMarkupPercent
	}
	if req.PriceLockedModels != nil {
		settings.PriceLockedModels = normalizeLockedModelList(*req.PriceLockedModels)
	}
	if req.UpstreamCurrency != nil {
		settings.UpstreamCurrency = strings.ToUpper(strings.TrimSpace(*req.UpstreamCurrency))
	}
	if req.ClearUpstreamUnitCostCNY {
		settings.UpstreamUnitCostCNY = nil
	} else if req.UpstreamUnitCostCNY != nil {
		v := *req.UpstreamUnitCostCNY
		settings.UpstreamUnitCostCNY = &v
	}
	if req.ClearBalanceThreshold {
		settings.BalanceAlertThreshold = nil
		settings.BalanceLastAlertTime = 0
	} else if req.BalanceAlertThreshold != nil {
		v := *req.BalanceAlertThreshold
		settings.BalanceAlertThreshold = &v
	}
	if err := validateChannelMaintenanceSettings(settings); err != nil {
		common.ApiError(c, err)
		return
	}
	newFactor := upstreamToInternalUSDFactor(settings)
	if oldFactor > 0 && newFactor > 0 && math.Abs(newFactor-oldFactor) > 1e-9 && len(settings.ProbedCostPrices) > 0 {
		rescale := newFactor / oldFactor
		rescaled := make(map[string]dto.ChannelProbedCostPrice, len(settings.ProbedCostPrices))
		for m, cost := range settings.ProbedCostPrices {
			rescaled[m] = scaleProbedCostPrice(cost, rescale)
		}
		settings.ProbedCostPrices = rescaled
	}
	if err := saveChannelSettingsAndModels(channel, settings, channel.GetModels()); err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()

	var syncSummary *channelSellingPriceSyncSummary
	if req.ApplySellingPrices {
		s, err := syncChannelSellingPrices(c.Request.Context(), channel.Id)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		syncSummary = &s
	}

	data, err := buildChannelPriceMaintenanceResponse(channel)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if syncSummary != nil {
		data["sync_summary"] = syncSummary
	}
	recordManageAudit(c, "channel.price_maintenance.update", map[string]any{"channel_id": channel.Id})
	common.ApiSuccess(c, data)
}

func ProbeChannelPrices(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var req struct {
		ActiveProbe        bool `json:"active_probe"`
		ApplySellingPrices bool `json:"apply_selling_prices"`
	}
	if c.Request.Body != nil {
		_ = common.DecodeJson(c.Request.Body, &req)
	}
	if req.ApplySellingPrices && c.GetInt("role") < common.RoleRootUser {
		common.ApiErrorT(c, "Only root users can apply global model selling prices")
		return
	}
	channel, err := model.GetChannelById(id, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	probeRes, err := probeChannelCostPrices(c.Request.Context(), channel, req.ActiveProbe)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var syncSummary *channelSellingPriceSyncSummary
	if req.ApplySellingPrices {
		s, syncErr := syncChannelSellingPrices(c.Request.Context(), channel.Id)
		if syncErr != nil {
			common.ApiError(c, syncErr)
			return
		}
		syncSummary = &s
	}
	refreshed, _ := model.GetChannelById(id, true)
	if refreshed == nil {
		refreshed = channel
	}
	data, err := buildChannelPriceMaintenanceResponse(refreshed)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	data["probe_result"] = probeRes
	if syncSummary != nil {
		data["sync_summary"] = syncSummary
	}
	common.ApiSuccess(c, data)
}

func SyncAllChannelPrices(c *gin.Context) {
	if c.GetInt("role") < common.RoleRootUser {
		common.ApiErrorT(c, "Only root users can apply global model selling prices")
		return
	}
	summary, err := runScheduledChannelPriceSync(c.Request.Context(), nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}
