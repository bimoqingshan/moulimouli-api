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
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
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
	// Matches `p * 1.23`, `cr * 0.044`, `c * 3.96`, `cc * 2`, `cc1h * 4`, `cc12h * 4`, `img * 8`, `img_cr * 2`, `ai * 1`, `ao * 2`.
	billingTokenCoeffRe = regexp.MustCompile(`\b(p|cr|cc12h|cc1h|cc|img_cr|img_o|img|ai|ao|c)(\s*\*\s*)([0-9]+(?:\.[0-9]+)?)`)
	// Matches `fixed(0.01)`.
	billingFixedCoeffRe = regexp.MustCompile(`\bfixed(\s*\(\s*)([0-9]+(?:\.[0-9]+)?)(\s*\))`)
	// Matches `u("seconds") * 0.06` or `0.06 * u("seconds")`.
	billingUsageCoeffRe       = regexp.MustCompile(`(u\(\s*"[^"]+"\s*\)\s*\*\s*)([0-9]+(?:\.[0-9]+)?)`)
	billingUsagePrefixCoeffRe = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)(\s*\*\s*u\(\s*"[^"]+"\s*\))`)
)

func scaleBillingExpr(raw string, factor float64) string {
	scaled := billingTokenCoeffRe.ReplaceAllStringFunc(raw, func(match string) string {
		groups := billingTokenCoeffRe.FindStringSubmatch(match)
		if len(groups) != 4 {
			return match
		}
		val, err := strconv.ParseFloat(groups[3], 64)
		if err != nil {
			return match
		}
		return groups[1] + groups[2] + formatPriceNumber(val*factor)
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
		return "fixed" + groups[1] + formatPriceNumber(val*factor) + groups[3]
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
		return groups[1] + formatPriceNumber(val*factor)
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
		return formatPriceNumber(val*factor) + groups[2]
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
	out.InputPerM = roundPrice6(cost.InputPerM * factor)
	out.OutputPerM = roundPrice6(cost.OutputPerM * factor)
	out.CacheReadPerM = roundPrice6(cost.CacheReadPerM * factor)
	if strings.TrimSpace(cost.BillingExpr) != "" {
		out.BillingExpr = scaleBillingExpr(cost.BillingExpr, factor)
	}
	return out
}

func validateChannelMaintenanceSettings(settings dto.ChannelOtherSettings) error {
	if math.IsNaN(settings.PriceMarkupPercent) || math.IsInf(settings.PriceMarkupPercent, 0) ||
		settings.PriceMarkupPercent <= minChannelMarkupPercent || settings.PriceMarkupPercent > maxChannelMarkupPercent {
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
	parts = append(parts, fmt.Sprintf("p * %s", formatPriceNumber(max(cost.InputPerM, 0))))
	if cost.CacheReadPerM > 0 {
		parts = append(parts, fmt.Sprintf("cr * %s", formatPriceNumber(cost.CacheReadPerM)))
	}
	parts = append(parts, fmt.Sprintf("c * %s", formatPriceNumber(max(cost.OutputPerM, 0))))
	return fmt.Sprintf(`tier("standard", %s)`, strings.Join(parts, " + "))
}

// applyMarkupToCostPrice returns a validated billing expression with
// markupPercent applied to cost. It preserves conditional tier expressions
// (such as peak/off_peak) by scaling their numeric coefficients directly.
func applyMarkupToCostPrice(cost dto.ChannelProbedCostPrice, markupPercent float64) (string, error) {
	return applyMarkupToCostPriceWithSchema(cost, markupPercent, nil)
}

func applyMarkupToCostPriceWithSchema(cost dto.ChannelProbedCostPrice, markupPercent float64, taskSchema map[string]jsplugin.UsageFieldSchema) (string, error) {
	if math.IsNaN(markupPercent) || math.IsInf(markupPercent, 0) ||
		markupPercent <= minChannelMarkupPercent || markupPercent > maxChannelMarkupPercent {
		return "", fmt.Errorf("markup percentage must be greater than -100 and at most %d", maxChannelMarkupPercent)
	}
	factor := 1.0 + markupPercent/100.0
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return "", errors.New("invalid markup factor")
	}

	var expr string
	if raw := strings.TrimSpace(cost.BillingExpr); raw != "" {
		expr = scaleBillingExpr(raw, factor)
	} else {
		if math.IsNaN(cost.InputPerM) || math.IsInf(cost.InputPerM, 0) || cost.InputPerM < 0 ||
			math.IsNaN(cost.OutputPerM) || math.IsInf(cost.OutputPerM, 0) || cost.OutputPerM < 0 ||
			math.IsNaN(cost.CacheReadPerM) || math.IsInf(cost.CacheReadPerM, 0) || cost.CacheReadPerM < 0 {
			return "", errors.New("cost prices must be finite and non-negative")
		}
		scaledCost := dto.ChannelProbedCostPrice{
			InputPerM:     roundPrice6(cost.InputPerM * factor),
			OutputPerM:    roundPrice6(cost.OutputPerM * factor),
			CacheReadPerM: roundPrice6(cost.CacheReadPerM * factor),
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
	ModelName        string                 `json:"model_name"`
	QuotaType        int                    `json:"quota_type"`
	ModelRatio       float64                `json:"model_ratio"`
	CompletionRatio  float64                `json:"completion_ratio"`
	CacheRatio       float64                `json:"cache_ratio"`
	CreateCacheRatio float64                `json:"create_cache_ratio"`
	ModelPrice       float64                `json:"model_price"`
	BillingMode      string                 `json:"billing_mode"`
	BillingUnit      string                 `json:"billing_unit"`
	BillingExpr      string                 `json:"billing_expr"`
	EnableGroups     []string               `json:"enable_groups"`
	Price            *newAPIStructuredPrice `json:"price"`
}

var (
	marketplaceResSimpleRe    = regexp.MustCompile(`lower\(u\("resolution"\)\)\s*==\s*"([^"]+)"\s*\?\s*tier\("[^"]+",\s*(?:\(u\("input_video_seconds"\)\s*\+\s*u\("seconds"\)\)\s*\*\s*|u\("seconds"\)\s*\*\s*)?([0-9]+(?:\.[0-9]+)?)\)`)
	marketplaceResFallbackRe  = regexp.MustCompile(`:\s*tier\("(?:[^"/]+/)?([0-9a-zA-Z]+)"[^,]*,\s*(?:\(u\("input_video_seconds"\)\s*\+\s*u\("seconds"\)\)\s*\*\s*|u\("seconds"\)\s*\*\s*)?([0-9]+(?:\.[0-9]+)?)\)?\s*$`)
	marketplaceResRefRe       = regexp.MustCompile(`lower\(u\("resolution"\)\)\s*==\s*"([^"]+)"\s*&&\s*u\("video_count"\)\s*(==\s*0|>\s*0)\s*\?\s*tier\("[^"]+",\s*([0-9]+(?:\.[0-9]+)?)\)`)
	marketplaceSizePairRe     = regexp.MustCompile(`param\("size"\)\s*==\s*"([^"]+)"\s*\?\s*tier\("[^"]+",\s*([0-9]+(?:\.[0-9]+)?)\)`)
	marketplaceAudioDubRe     = regexp.MustCompile(`u\("video_count"\)\s*>\s*0\s*\?\s*tier\("[^"]+",[^*]+\*\s*([0-9]+(?:\.[0-9]+)?)\)\s*:\s*tier\("[^"]+",[^*]+\*\s*([0-9]+(?:\.[0-9]+)?)\)`)
	marketplaceAudioModeRe    = regexp.MustCompile(`u\("mode"\)\s*==\s*"([^"]+)"\s*\?\s*tier\("[^"]+",[^*]+\*\s*([0-9]+(?:\.[0-9]+)?)\)`)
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
	// 5. Total seconds: input_video_seconds + seconds
	if strings.Contains(expr, `u("input_video_seconds")`) && hasSeconds {
		rmap := parseMarketplaceResMap(expr)
		if hasRefSeconds {
			return formatMarketplaceResChain(rmap, []string{"480p", "720p", "768p", "1080p", "2k", "4k"}, func(p float64) string {
				s := formatPriceNumber(p)
				return fmt.Sprintf(`u("seconds") * %s + u("reference_seconds") * %s`, s, s)
			})
		}
		return formatMarketplaceResChain(rmap, []string{"480p", "720p", "768p", "1080p", "2k", "4k"}, func(p float64) string {
			return fmt.Sprintf(`u("seconds") * %s`, formatPriceNumber(p))
		})
	}
	// 6. Image size matrix: param("size")
	if strings.Contains(expr, `param("size")`) && hasImgCount {
		pairs := marketplaceSizePairRe.FindAllStringSubmatch(expr, -1)
		if len(pairs) > 0 {
			tierMap := map[string]float64{}
			allTiers := true
			priceSet := map[float64]bool{}
			for _, m := range pairs {
				val, err := strconv.ParseFloat(m[2], 64)
				if err != nil || val < 0 {
					continue
				}
				sz := strings.ToLower(strings.TrimSpace(m[1]))
				priceSet[val] = true
				switch sz {
				case "1k", "2k", "4k", "8k":
					tierMap[sz] = val
				default:
					allTiers = false
				}
			}
			if allTiers && len(tierMap) > 0 {
				return formatMarketplaceResChain(tierMap, []string{"1k", "2k", "4k", "8k"}, func(p float64) string {
					return fmt.Sprintf(`u("image_count") * %s`, formatPriceNumber(p))
				})
			}
			prices := make([]float64, 0, len(priceSet))
			for p := range priceSet {
				prices = append(prices, p)
			}
			slices.Sort(prices)
			switch len(prices) {
			case 1:
				return fmt.Sprintf(`tier("image", u("image_count") * %s)`, formatPriceNumber(prices[0]))
			case 2:
				return fmt.Sprintf(`u("resolution") == "1k" ? tier("1k", u("image_count") * %s) : tier("2k", u("image_count") * %s)`,
					formatPriceNumber(prices[0]), formatPriceNumber(prices[1]))
			default:
				return fmt.Sprintf(`u("resolution") == "4k" ? tier("4k", u("image_count") * %s) : u("resolution") == "2k" ? tier("2k", u("image_count") * %s) : tier("1k", u("image_count") * %s)`,
					formatPriceNumber(prices[len(prices)-1]), formatPriceNumber(prices[1]), formatPriceNumber(prices[0]))
			}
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
	ModelID               string  `json:"model_id"`
	Name                  string  `json:"name"`
	GlobalDiscount        float64 `json:"global_discount"`
	GlobalDiscountEnabled int     `json:"global_discount_enabled"`
	Billing               struct {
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
	Enabled         *bool   `json:"enabled"`
	Resolution      string  `json:"resolution"`
	MaxPixelsWan    float64 `json:"max_pixels_wan"`
	MaxPromptTokens float64 `json:"max_prompt_tokens"`
	Rate            float64 `json:"rate"`
	InputRate       float64 `json:"input_rate"`
	RateNoRef       float64 `json:"rate_no_ref"`
	RateRef         float64 `json:"rate_ref"`
	InputRateRef    float64 `json:"input_rate_ref"`
	PromptRate      float64 `json:"prompt_rate"`
	CompletionRate  float64 `json:"completion_rate"`
	CachedRate      float64 `json:"cached_rate"`
	CacheWriteRate  float64 `json:"cache_write_rate"`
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
	return formatPriceNumber(roundPrice6(cny * mult))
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
				parts = append(parts, fmt.Sprintf(`u("resolution") == %q && u("video_input") == "video" ? tier("%s_v2v", u("seconds") * %s)`, r, r, tkeAPIFormatPrice(wi, mult)))
			}
			if ni := rv["no_input"]; ni > 0 {
				parts = append(parts, fmt.Sprintf(`u("resolution") == %q ? tier("%s", u("seconds") * %s)`, r, r, tkeAPIFormatPrice(ni, mult)))
			}
		}
		base := rates[defaultRes]
		if wi := base["with_input"]; wi > 0 {
			parts = append(parts, fmt.Sprintf(`u("video_input") == "video" ? tier("%s_v2v", u("seconds") * %s)`, defaultRes, tkeAPIFormatPrice(wi, mult)))
		}
		if ni := base["no_input"]; ni > 0 {
			parts = append(parts, fmt.Sprintf(`tier("%s", u("seconds") * %s)`, defaultRes, tkeAPIFormatPrice(ni, mult)))
		}
		return strings.Join(parts, " : ")

	case "duration:video_seconds_io":
		byRes := map[string]tkeAPIPricingTier{}
		for _, t := range enabledTiers {
			r := strings.ToLower(strings.TrimSpace(t.Resolution))
			if r != "" && t.Rate > 0 {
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
			if inRate <= 0 || inRate == t.Rate {
				return fmt.Sprintf(`tier(%q, (u("seconds") + u("reference_seconds")) * %s)`, label, tkeAPIFormatPrice(t.Rate, mult))
			}
			return fmt.Sprintf(`tier(%q, u("seconds") * %s + u("reference_seconds") * %s)`, label, tkeAPIFormatPrice(t.Rate, mult), tkeAPIFormatPrice(inRate, mult))
		}
		parts := make([]string, 0, len(byRes))
		for _, r := range resOrder {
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
					out = append(out, fmt.Sprintf(`%s && u("video_input") == "video" ? tier("%s_v2v", (u("seconds") + u("reference_seconds")) * %s)`, condPrefix, r, tkeAPIFormatPrice(withRef, mult)))
					out = append(out, fmt.Sprintf(`%s ? tier("%s", u("seconds") * %s)`, condPrefix, r, tkeAPIFormatPrice(noRef, mult)))
				} else {
					out = append(out, fmt.Sprintf(`u("video_input") == "video" ? tier("%s_v2v", (u("seconds") + u("reference_seconds")) * %s)`, r, tkeAPIFormatPrice(withRef, mult)))
					out = append(out, fmt.Sprintf(`tier("%s", u("seconds") * %s)`, r, tkeAPIFormatPrice(noRef, mult)))
				}
			} else if condPrefix != "" {
				out = append(out, fmt.Sprintf(`%s ? tier("%s", (u("seconds") + u("reference_seconds")) * %s)`, condPrefix, r, tkeAPIFormatPrice(noRef, mult)))
			} else {
				out = append(out, fmt.Sprintf(`tier("%s", (u("seconds") + u("reference_seconds")) * %s)`, r, tkeAPIFormatPrice(noRef, mult)))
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
			parts = append(parts, fmt.Sprintf(`u("resolution") == %q ? tier("%s", u("seconds") * %s)`, r, r, tkeAPIFormatPrice(rate, mult)))
		}
		parts = append(parts, fmt.Sprintf(`tier("base", u("seconds") * %s)`, tkeAPIFormatPrice(byRes[defaultRes], mult)))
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
			parts = append(parts, fmt.Sprintf(`u("resolution") == %q ? tier("%s", u("%s") * %s)`, r, r, countField, tkeAPIFormatPrice(rate, mult)))
		}
		parts = append(parts, fmt.Sprintf(`tier("%s", u("%s") * %s)`, baseRes, countField, tkeAPIFormatPrice(byRes[baseRes], mult)))
		return strings.Join(parts, " : ")
	}
	return ""
}

func convertTkeAPIItemToOrdinaryCost(item tkeAPIMarketplaceItem, mult float64, now int64) (dto.ChannelProbedCostPrice, bool) {
	b := item.Billing
	switch b.BillingType + ":" + b.BillingRule {
	case "tokens:standard", "tokens:glm_5_3", "tokens:kimi_chat", "tokens:claude":
		if b.PromptRate <= 0 && b.CompletionRate <= 0 {
			return dto.ChannelProbedCostPrice{}, false
		}
		cacheRead := b.CachedRate
		if cacheRead <= 0 {
			cacheRead = b.ClaudeCacheReadRate
		}
		cost := dto.ChannelProbedCostPrice{
			InputPerM:     roundPrice6(b.PromptRate * mult),
			OutputPerM:    roundPrice6(b.CompletionRate * mult),
			CacheReadPerM: roundPrice6(cacheRead * mult),
			Source:        "tkeapi_marketplace",
			UpdatedAt:     now,
		}
		if b.ClaudeCacheCreationRate > 0 {
			terms := []string{
				fmt.Sprintf(`p * %s`, formatPriceNumber(cost.InputPerM)),
				fmt.Sprintf(`c * %s`, formatPriceNumber(cost.OutputPerM)),
			}
			if cost.CacheReadPerM > 0 {
				terms = append(terms, fmt.Sprintf(`cr * %s`, formatPriceNumber(cost.CacheReadPerM)))
			}
			terms = append(terms, fmt.Sprintf(`cc * %s`, tkeAPIFormatPrice(b.ClaudeCacheCreationRate, mult)))
			expr := fmt.Sprintf(`tier("base", %s)`, strings.Join(terms, " + "))
			if _, err := billingexpr.CompileFromCache(expr); err == nil {
				cost.BillingExpr = expr
			}
		}
		return cost, true

	case "tokens:multimodal":
		if b.PromptRate <= 0 {
			return dto.ChannelProbedCostPrice{}, false
		}
		return dto.ChannelProbedCostPrice{
			InputPerM: roundPrice6(b.PromptRate * mult),
			Source:    "tkeapi_marketplace",
			UpdatedAt: now,
		}, true

	case "tokens:tiered", "tokens:doubao_chat", "tokens:gpt_chat":
		var rawTiers []tkeAPIPricingTier
		if strings.TrimSpace(b.PricingTiers) != "" {
			_ = common.UnmarshalJsonStr(b.PricingTiers, &rawTiers)
		}
		tiers := make([]tkeAPIPricingTier, 0, len(rawTiers))
		for _, t := range rawTiers {
			if t.Enabled != nil && !*t.Enabled {
				continue
			}
			if t.PromptRate > 0 || t.CompletionRate > 0 {
				tiers = append(tiers, t)
			}
		}
		if len(tiers) == 0 {
			if b.PromptRate <= 0 && b.CompletionRate <= 0 {
				return dto.ChannelProbedCostPrice{}, false
			}
			return dto.ChannelProbedCostPrice{
				InputPerM:     roundPrice6(b.PromptRate * mult),
				OutputPerM:    roundPrice6(b.CompletionRate * mult),
				CacheReadPerM: roundPrice6(b.CachedRate * mult),
				Source:        "tkeapi_marketplace",
				UpdatedAt:     now,
			}, true
		}
		sort.SliceStable(tiers, func(i, j int) bool {
			return tiers[i].MaxPromptTokens < tiers[j].MaxPromptTokens
		})
		cost := dto.ChannelProbedCostPrice{
			InputPerM:     roundPrice6(tiers[0].PromptRate * mult),
			OutputPerM:    roundPrice6(tiers[0].CompletionRate * mult),
			CacheReadPerM: roundPrice6(tiers[0].CachedRate * mult),
			Source:        "tkeapi_marketplace",
			UpdatedAt:     now,
		}
		if len(tiers) > 1 {
			parts := make([]string, 0, len(tiers))
			for idx, t := range tiers {
				terms := []string{
					fmt.Sprintf(`p * %s`, tkeAPIFormatPrice(t.PromptRate, mult)),
					fmt.Sprintf(`c * %s`, tkeAPIFormatPrice(t.CompletionRate, mult)),
				}
				if t.CachedRate > 0 {
					terms = append(terms, fmt.Sprintf(`cr * %s`, tkeAPIFormatPrice(t.CachedRate, mult)))
				}
				label := fmt.Sprintf("tier_%d", idx+1)
				if idx < len(tiers)-1 && t.MaxPromptTokens > 0 {
					maxTokens := int64(math.Round(t.MaxPromptTokens * 1000))
					parts = append(parts, fmt.Sprintf(`len <= %d ? tier(%q, %s)`, maxTokens, label, strings.Join(terms, " + ")))
				} else {
					parts = append(parts, fmt.Sprintf(`tier(%q, %s)`, label, strings.Join(terms, " + ")))
				}
			}
			expr := strings.Join(parts, " : ")
			if _, err := billingexpr.CompileFromCache(expr); err == nil {
				cost.BillingExpr = expr
			}
		}
		return cost, true

	case "requests:characters":
		if b.FixedRate <= 0 {
			return dto.ChannelProbedCostPrice{}, false
		}
		// fixed_rate is CNY per 10k chars -> *100 converts to CNY per 1M chars
		return dto.ChannelProbedCostPrice{
			InputPerM: roundPrice6(b.FixedRate * 100.0 * mult),
			Source:    "tkeapi_marketplace",
			UpdatedAt: now,
		}, true
	}
	return dto.ChannelProbedCostPrice{}, false
}

func tryProbeTkeAPIMarketplacePricing(ctx context.Context, channel *model.Channel, baseURL string) (map[string]dto.ChannelProbedCostPrice, []string, error) {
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
	cnyToUSD := tkeAPICNYToUSDFactor(channel.GetOtherSettings())
	itemsByModel := make(map[string]tkeAPIMarketplaceItem, len(payload.Models)*2)
	itemsByLower := make(map[string]tkeAPIMarketplaceItem, len(payload.Models)*2)
	for _, item := range payload.Models {
		for _, rawName := range []string{item.ModelID, item.Name} {
			name := strings.TrimSpace(rawName)
			if name == "" {
				continue
			}
			if _, exists := itemsByModel[name]; !exists {
				itemsByModel[name] = item
			}
			low := strings.ToLower(name)
			if _, exists := itemsByLower[low]; !exists {
				itemsByLower[low] = item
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
				continue
			}
			if billing_setting.SmokeTestTaskExpr(expr, schema) == nil {
				matched[modelName] = dto.ChannelProbedCostPrice{
					BillingExpr: expr,
					Source:      "tkeapi_marketplace",
					UpdatedAt:   now,
				}
			}
		}
	} else {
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
			disc := 1.0
			if item.GlobalDiscountEnabled == 1 && item.GlobalDiscount > 0 && !math.IsNaN(item.GlobalDiscount) && !math.IsInf(item.GlobalDiscount, 0) {
				disc = item.GlobalDiscount
			}
			if cost, ok := convertTkeAPIItemToOrdinaryCost(item, disc*cnyToUSD, now); ok {
				matched[modelName] = cost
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
	case "1k":
		return `param("resolution") == "1024x1024" || (param("resolution") == nil && param("size") == "1024x1024") || param("resolution") == "1K" || (param("resolution") == nil && param("size") == "1K") || param("resolution") == "1k" || (param("resolution") == nil && param("size") == "1k")`, true
	case "1.5k":
		return `param("resolution") == "1.5K" || (param("resolution") == nil && param("size") == "1.5K") || param("resolution") == "1.5k" || (param("resolution") == nil && param("size") == "1.5k")`, true
	case "2k":
		return `param("resolution") == "2048x2048" || (param("resolution") == nil && param("size") == "2048x2048") || param("resolution") == "2K" || (param("resolution") == nil && param("size") == "2K") || param("resolution") == "2k" || (param("resolution") == nil && param("size") == "2k")`, true
	case "3k":
		return `param("resolution") == "3072x3072" || (param("resolution") == nil && param("size") == "3072x3072") || param("resolution") == "3K" || (param("resolution") == nil && param("size") == "3K") || param("resolution") == "3k" || (param("resolution") == nil && param("size") == "3k")`, true
	case "4k":
		return `param("resolution") == "4096x4096" || (param("resolution") == nil && param("size") == "4096x4096") || param("resolution") == "4K" || (param("resolution") == nil && param("size") == "4K") || param("resolution") == "4k" || (param("resolution") == nil && param("size") == "4k")`, true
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
		expr := fmt.Sprintf(`tier(%q, fixed(%s))`, fallbackTierName, formatPriceNumber(basePrice))
		for i := len(branches) - 1; i >= 0; i-- {
			b := branches[i]
			expr = fmt.Sprintf(`%s ? tier(%q, fixed(%s)) : %s`, b.cond, b.key, formatPriceNumber(b.price), expr)
		}
		if isImage {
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

func tryProbeNewAPIPricing(ctx context.Context, channel *model.Channel, baseURL string) (map[string]dto.ChannelProbedCostPrice, []string, error) {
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
	for _, item := range payload.Data {
		name := strings.TrimSpace(item.ModelName)
		if name == "" {
			continue
		}
		itemsByModel[name] = item
	}

	if channel.Type == constant.ChannelTypeTaskPlugin {
		plugin, ok := service.PluginOfChannel(channel)
		if !ok || plugin == nil {
			return nil, nil, errors.New("task plugin is not loaded for this channel")
		}
		matched := map[string]dto.ChannelProbedCostPrice{}
		for _, modelName := range channel.GetModels() {
			target := resolveMappedModelName(modelName, modelMapping)
			item, found := itemsByModel[target]
			if !found {
				item, found = itemsByModel[modelName]
			}
			if !found {
				continue
			}
			listed = append(listed, modelName)
			schema, _ := plugin.Meta.UsageForModel(modelName)
			if len(schema) == 0 && target != modelName {
				schema, _ = plugin.Meta.UsageForModel(target)
			}
			var expr string
			if item.BillingMode == billing_setting.BillingModeTieredExpr && strings.TrimSpace(item.BillingExpr) != "" {
				expr = normalizeTaskUsageExprForSchema(strings.TrimSpace(item.BillingExpr), schema)
				if defaultGroupRatio != 1.0 {
					expr = scaleBillingExpr(expr, defaultGroupRatio)
				}
			} else if item.QuotaType == 1 && item.ModelPrice > 0 {
				countKey := ""
				if _, hasCount := schema["count"]; hasCount {
					countKey = "count"
				} else if _, hasImgCount := schema["image_count"]; hasImgCount {
					countKey = "image_count"
				}
				if countKey != "" {
					expr = fmt.Sprintf(`tier("request", u("%s") * %s)`, countKey, formatPriceNumber(item.ModelPrice*defaultGroupRatio))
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
			}
		}
		if len(matched) == 0 {
			return nil, nil, nil
		}
		return matched, listed, nil
	}

	upstreamByModel := make(map[string]dto.ChannelProbedCostPrice, len(itemsByModel))
	for name, item := range itemsByModel {
		if item.BillingMode == billing_setting.BillingModeTieredExpr && strings.TrimSpace(item.BillingExpr) != "" {
			expr := strings.TrimSpace(item.BillingExpr)
			if defaultGroupRatio != 1.0 {
				expr = scaleBillingExpr(expr, defaultGroupRatio)
			}
			if billing_setting.SmokeTestExpr(expr) == nil {
				upstreamByModel[name] = dto.ChannelProbedCostPrice{
					BillingExpr: expr,
					Source:      "api_pricing",
					UpdatedAt:   now,
				}
			}
			continue
		}
		if item.Price != nil {
			if cost, ok := buildNewAPIStructuredPriceCost(item, defaultGroupRatio, now); ok {
				upstreamByModel[name] = cost
				continue
			}
		}
		if item.QuotaType == 1 && item.ModelPrice > 0 {
			upstreamByModel[name] = dto.ChannelProbedCostPrice{
				BillingExpr: fmt.Sprintf(`tier("request", fixed(%s))`, formatPriceNumber(item.ModelPrice*defaultGroupRatio)),
				Source:      "api_pricing",
				UpdatedAt:   now,
			}
			continue
		}
		if item.ModelRatio > 0 {
			inPerM := roundPrice6(item.ModelRatio * 2.0 * defaultGroupRatio)
			compRatio := item.CompletionRatio
			if compRatio <= 0 {
				compRatio = 1.0
			}
			outPerM := roundPrice6(inPerM * compRatio)
			cachePerM := 0.0
			if item.CacheRatio > 0 {
				cachePerM = roundPrice6(inPerM * item.CacheRatio)
			}
			var expr string
			if item.CreateCacheRatio > 0 {
				ccPerM := roundPrice6(inPerM * item.CreateCacheRatio)
				parts := []string{fmt.Sprintf("p * %s", formatPriceNumber(inPerM))}
				if cachePerM > 0 {
					parts = append(parts, fmt.Sprintf("cr * %s", formatPriceNumber(cachePerM)))
				}
				parts = append(parts, fmt.Sprintf("cc * %s", formatPriceNumber(ccPerM)))
				parts = append(parts, fmt.Sprintf("c * %s", formatPriceNumber(outPerM)))
				expr = fmt.Sprintf(`tier("standard", %s)`, strings.Join(parts, " + "))
			}
			upstreamByModel[name] = dto.ChannelProbedCostPrice{
				InputPerM:     inPerM,
				OutputPerM:    outPerM,
				CacheReadPerM: cachePerM,
				BillingExpr:   expr,
				Source:        "api_pricing",
				UpdatedAt:     now,
			}
		}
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
	result, err := fetchChannelCostPrices(ctx, channel, activeProbe, nil)
	settings := channel.GetOtherSettings()
	result.apply(&settings, err, channel.Key)
	persistChannelOtherSettings(channel.Id, settings)
	if result.balanceUSD != nil {
		channel.SetOtherSettings(settings)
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
func fetchChannelCostPrices(ctx context.Context, channel *model.Channel, activeProbe bool, catalog *upstreamPricedModels) (probePricesResult, error) {
	var result probePricesResult
	baseURL := strings.TrimRight(strings.TrimSpace(channel.GetBaseURL()), "/")
	if baseURL == "" {
		return result, errors.New("channel base_url is empty")
	}
	settings := channel.GetOtherSettings()
	factor := upstreamToInternalUSDFactor(settings)
	prices, listed, probeErr := tryProbeNewAPIPricing(ctx, channel, baseURL)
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
		prices, listed, err = tryProbeTkeAPIMarketplacePricing(ctx, channel, baseURL)
		source = "tkeapi_marketplace"
		if probeErr == nil {
			probeErr = err
		}
	}
	if len(prices) == 0 && channel.Type == constant.ChannelTypeTaskPlugin {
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
	return applyChannelSellingPrices(ctx, channels, onlyChannelID, nil)
}

// Compute winners against the proposed model lists so new models receive a
// price in this run and a removed high-priority route cannot win.
func applyChannelSellingPrices(ctx context.Context, channels []*model.Channel, onlyChannelID int, updates []model.ChannelPriceUpdate) (channelSellingPriceSyncSummary, error) {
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

	type winnerCandidate struct {
		channel    *model.Channel
		cost       dto.ChannelProbedCostPrice
		markup     float64
		pluginKey  string
		taskSchema map[string]jsplugin.UsageFieldSchema
	}
	ordinaryWinners := map[string]winnerCandidate{}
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
		eligible := settings.PriceAutoSyncEnabled || (onlyChannelID > 0 && ch.Id == onlyChannelID)
		if !eligible || len(settings.ProbedCostPrices) == 0 {
			continue
		}
		isPlugin := ch.Type == constant.ChannelTypeTaskPlugin
		for _, modelName := range models {
			cost, hasCost := settings.ProbedCostPrices[modelName]
			if !hasCost {
				continue
			}
			if isPlugin {
				pluginKey, schema, ok := taskPluginUsageSchemaForModel(ch, modelName)
				if !ok || pluginKey == "" {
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
					markup:     settings.PriceMarkupPercent,
					pluginKey:  pluginKey,
					taskSchema: schema,
				}
				continue
			}
			if _, alreadyWon := ordinaryWinners[modelName]; alreadyWon {
				continue
			}
			ordinaryWinners[modelName] = winnerCandidate{
				channel: ch,
				cost:    cost,
				markup:  settings.PriceMarkupPercent,
			}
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

	if len(changes) == 0 && len(updates) == 0 {
		return summary, nil
	}
	if err := ctx.Err(); err != nil {
		return summary, err
	}
	modelChanges := finalizeChannelListings(updates, changes, &summary)
	if err := model.UpdateModelPricingAndChannels(changes, updates); err != nil {
		return summary, err
	}
	summary.ModelChanges = modelChanges
	for _, update := range updates {
		if update.BalanceUSD != nil {
			ch := *update.Before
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

// A price lock only protects the selling price. A new route can still use
// an existing price, including a price supplied by another eligible channel.
func finalizeChannelListings(updates []model.ChannelPriceUpdate, changes []model.ModelPricingChange, summary *channelSellingPriceSyncSummary) []channelModelChange {
	pricing := make(map[string]model.PricingValues, len(changes))
	for _, change := range changes {
		pricing[change.ModelName] = change.Pricing
	}
	var listings []channelModelChange
	for i := range updates {
		update := &updates[i]
		ch := update.Before
		original := ch.GetModels()
		projected := update.Models
		added := subtractModelNames(projected, original)
		removed := subtractModelNames(original, projected)
		var pending []string
		for _, name := range added {
			if !hasListingPrice(ch, name, pricing[name]) {
				pending = append(pending, name)
			}
		}
		if len(pending) > 0 {
			update.Models = subtractModelNames(projected, pending)
			update.Settings.UpstreamModelUpdateLastDetectedModels = pending
			summary.SkippedNoCost = mergeModelNames(summary.SkippedNoCost, pending)
			added = subtractModelNames(added, pending)
		}
		if len(added)+len(removed) > 0 {
			listings = append(listings, channelModelChange{ChannelID: ch.Id, Added: added, Removed: removed})
		}
	}
	return listings
}

func hasListingPrice(ch *model.Channel, name string, draft model.PricingValues) bool {
	if ch.Type != constant.ChannelTypeTaskPlugin {
		return draft["billing_setting.billing_mode"] == billing_setting.BillingModeTieredExpr || helper.HasPriceOrRatioEntry(name)
	}
	plugin, ok := service.PluginOfChannel(ch)
	if !ok {
		return false
	}
	variants, _ := draft[billing_setting.PluginBillingExprOption].(map[string]any)
	expr, overridden := variants[plugin.Meta.Key].(string)
	if !overridden {
		expr, overridden, _ = billing_setting.ResolveTaskBillingExpr(plugin.Meta.Key, name, "")
	}
	schema, _ := plugin.Meta.UsageForModel(name)
	return billing_setting.TaskExprCompatible(expr, schema) && billing_setting.TaskPriceExpr(expr, overridden, plugin.Meta.RelaysModel(name))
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

func prepareChannelPriceSync(ctx context.Context, ch *model.Channel) (model.ChannelPriceUpdate, int, error) {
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
		next = applySelectedModelChanges(original, added, removed)
		probe.Models = strings.Join(next, ",")
	}
	result, priceErr := fetchChannelCostPrices(ctx, &probe, false, catalog)
	if isPlugin && listErr == nil {
		// Without a live list route, plugin declarations are a capability
		// limit. Only models actually listed in the provider catalogue exist.
		if _, live := plugin.Meta.ModelListRoute(); !live {
			if len(result.listedPluginModels) == 0 {
				listErr = errors.New("upstream did not return a plugin model catalogue")
				next = original
			} else {
				added, removed = collectPendingUpstreamModelChangesFromModels(original, result.listedPluginModels, settings.UpstreamModelUpdateIgnoredModels, mapping)
				next = applySelectedModelChanges(original, added, removed)
			}
		}
	}
	if listErr == nil {
		for _, name := range added {
			delete(settings.ProbedCostPrices, name)
		}
		for _, name := range removed {
			delete(settings.ProbedCostPrices, name)
		}
		settings.UpstreamModelUpdateLastCheckTime = common.GetTimestamp()
		settings.UpstreamModelUpdateLastDetectedModels = nil
		settings.UpstreamModelUpdateLastRemovedModels = nil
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
		update, count, err := prepareChannelPriceSync(ctx, ch)
		totalProbed += count
		if err != nil {
			errs = append(errs, fmt.Sprintf("#%d(%s): %s", ch.Id, ch.Name, update.Settings.PriceLastError))
		}
		updates = append(updates, update)
		if report != nil {
			report(i+1, len(targets))
		}
	}
	summary, err := applyChannelSellingPrices(ctx, channels, 0, updates)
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
			var sellingExpr string
			var markupErr error
			if isPlugin {
				sellingExpr, markupErr = applyMarkupToCostPriceWithSchema(cost, settings.PriceMarkupPercent, taskSchema)
			} else {
				sellingExpr, markupErr = applyMarkupToCostPrice(cost, settings.PriceMarkupPercent)
			}
			if markupErr != nil {
				row.MarkupError = markupErr.Error()
			} else {
				row.SellingExpr = sellingExpr
			}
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
	persistChannelOtherSettings(channel.Id, settings)
	channel.SetOtherSettings(settings)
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
