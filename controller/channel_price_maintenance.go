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
	Source         string                                `json:"source"`
	ProbedCount    int                                   `json:"probed_count"`
	DiscountFactor float64                               `json:"discount_factor,omitempty"`
	ProbedPrices   map[string]dto.ChannelProbedCostPrice `json:"probed_prices"`
	Errors         []string                              `json:"errors,omitempty"`
}

type newAPIPricingItem struct {
	ModelName        string   `json:"model_name"`
	QuotaType        int      `json:"quota_type"`
	ModelRatio       float64  `json:"model_ratio"`
	CompletionRatio  float64  `json:"completion_ratio"`
	CacheRatio       float64  `json:"cache_ratio"`
	CreateCacheRatio float64  `json:"create_cache_ratio"`
	ModelPrice       float64  `json:"model_price"`
	BillingMode      string   `json:"billing_mode"`
	BillingExpr      string   `json:"billing_expr"`
	EnableGroups     []string `json:"enable_groups"`
}

func tryProbeNewAPIPricing(ctx context.Context, channel *model.Channel, baseURL string) (map[string]dto.ChannelProbedCostPrice, bool, error) {
	endpoint := pricingAPIRootURL(baseURL) + "/api/pricing"
	headers := http.Header{}
	if strings.TrimSpace(channel.Key) != "" {
		headers.Set("Authorization", "Bearer "+strings.TrimSpace(channel.Key))
	}
	status, body, err := doChannelMaintenanceHTTP(ctx, channel, http.MethodGet, endpoint, headers, nil)
	if err != nil || status != http.StatusOK {
		return nil, false, err
	}
	var payload struct {
		Data       []newAPIPricingItem `json:"data"`
		GroupRatio map[string]float64  `json:"group_ratio"`
	}
	if err := common.Unmarshal(body, &payload); err != nil || len(payload.Data) == 0 {
		return nil, false, nil
	}

	defaultGroupRatio := 1.0
	if r, ok := payload.GroupRatio["default"]; ok && r > 0 && !math.IsNaN(r) && !math.IsInf(r, 0) {
		defaultGroupRatio = r
	}

	modelMapping := ""
	if channel.ModelMapping != nil {
		modelMapping = *channel.ModelMapping
	}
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
			return nil, false, errors.New("task plugin is not loaded for this channel")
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
			return nil, false, nil
		}
		return matched, true, nil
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
		return nil, false, nil
	}
	return matched, true, nil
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

func tryProbeModelsPricing(ctx context.Context, channel *model.Channel, baseURL string) (map[string]dto.ChannelProbedCostPrice, bool, error) {
	root := pricingAPIRootURL(baseURL)
	candidates := []string{root + "/v1/models", root + "/api/v1/models"}
	headers := http.Header{}
	if strings.TrimSpace(channel.Key) != "" {
		headers.Set("Authorization", "Bearer "+strings.TrimSpace(channel.Key))
	}
	var payload struct {
		Data []struct {
			ID      string `json:"id"`
			Pricing *struct {
				Prompt         any `json:"prompt"`
				Completion     any `json:"completion"`
				InputCacheRead any `json:"input_cache_read"`
			} `json:"pricing"`
		} `json:"data"`
	}
	parsedAny := false
	for _, endpoint := range candidates {
		status, body, err := doChannelMaintenanceHTTP(ctx, channel, http.MethodGet, endpoint, headers, nil)
		if err != nil || status != http.StatusOK {
			continue
		}
		payload.Data = nil
		if err := common.Unmarshal(body, &payload); err != nil || len(payload.Data) == 0 {
			continue
		}
		parsedAny = true
		break
	}
	if !parsedAny {
		return nil, false, nil
	}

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
		return nil, false, nil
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
	result := probePricesResult{
		ProbedPrices: map[string]dto.ChannelProbedCostPrice{},
	}
	if channel == nil {
		return result, errors.New("channel is nil")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(channel.GetBaseURL()), "/")
	if baseURL == "" {
		return result, errors.New("channel base_url is empty")
	}
	settings := channel.GetOtherSettings()
	if settings.ProbedCostPrices != nil {
		maps.Copy(result.ProbedPrices, settings.ProbedCostPrices)
	}

	// Strategy 1: /api/pricing (New API / One API / compatible, ordinary & Type-61)
	factor := upstreamToInternalUSDFactor(settings)
	if matched, ok, probeErr := tryProbeNewAPIPricing(ctx, channel, baseURL); ok {
		for k, v := range matched {
			result.ProbedPrices[k] = scaleProbedCostPrice(v, factor)
		}
		result.Source = "api_pricing"
		result.ProbedCount = len(matched)
		settings.ProbedCostPrices = result.ProbedPrices
		settings.PriceLastSyncTime = common.GetTimestamp()
		settings.PriceLastError = ""
		persistChannelOtherSettings(channel.Id, settings)
		return result, nil
	} else if channel.Type == constant.ChannelTypeTaskPlugin {
		err := probeErr
		if err == nil {
			err = errors.New("upstream /api/pricing did not return compatible task-plugin pricing")
		}
		msg := balanceErrorText(err, channel.Key)
		settings.PriceLastSyncTime = common.GetTimestamp()
		settings.PriceLastError = msg
		persistChannelOtherSettings(channel.Id, settings)
		return result, err
	}

	// Strategy 2: OpenRouter / OpenAI-compatible /v1/models embedded pricing
	if matched, ok, _ := tryProbeModelsPricing(ctx, channel, baseURL); ok {
		for k, v := range matched {
			result.ProbedPrices[k] = scaleProbedCostPrice(v, factor)
		}
		result.Source = "models_pricing"
		result.ProbedCount = len(matched)
		settings.ProbedCostPrices = result.ProbedPrices
		settings.PriceLastSyncTime = common.GetTimestamp()
		settings.PriceLastError = ""
		persistChannelOtherSettings(channel.Id, settings)
		return result, nil
	}

	// Strategy 3: legacy One API /api/ratio_config
	if matched, ok, _ := tryProbeRatioConfig(ctx, channel, baseURL); ok {
		for k, v := range matched {
			result.ProbedPrices[k] = scaleProbedCostPrice(v, factor)
		}
		result.Source = "ratio_config"
		result.ProbedCount = len(matched)
		settings.ProbedCostPrices = result.ProbedPrices
		settings.PriceLastSyncTime = common.GetTimestamp()
		settings.PriceLastError = ""
		persistChannelOtherSettings(channel.Id, settings)
		return result, nil
	}

	// Strategy 4: Sub2API /v1/usage (passive read + optional bounded 2-point probe)
	snap, err := fetchSub2APIUsageSnapshot(ctx, channel, baseURL)
	if err != nil {
		msg := balanceErrorText(err, channel.Key)
		settings.PriceLastSyncTime = common.GetTimestamp()
		settings.PriceLastError = msg
		persistChannelOtherSettings(channel.Id, settings)
		return result, err
	}

	result.Source = "sub2api_usage"
	result.DiscountFactor = estimateSub2APIDiscountFactor(snap)
	if snap.Remaining != nil && !math.IsNaN(*snap.Remaining) && !math.IsInf(*snap.Remaining, 0) {
		internalBalance := *snap.Remaining * factor
		channel.UpdateBalance(internalBalance)
		checkChannelLowBalanceAlert(channel, internalBalance)
	} else if snap.Balance != nil && !math.IsNaN(*snap.Balance) && !math.IsInf(*snap.Balance, 0) {
		internalBalance := *snap.Balance * factor
		channel.UpdateBalance(internalBalance)
		checkChannelLowBalanceAlert(channel, internalBalance)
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
		result.ProbedCount = len(result.ProbedPrices)
	}

	settings.ProbedCostPrices = result.ProbedPrices
	settings.PriceLastSyncTime = common.GetTimestamp()
	if len(result.Errors) > 0 {
		settings.PriceLastError = strings.Join(result.Errors, "; ")
		if len(settings.PriceLastError) > 512 {
			settings.PriceLastError = settings.PriceLastError[:512]
		}
	} else {
		settings.PriceLastError = ""
	}
	persistChannelOtherSettings(channel.Id, settings)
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

type channelSellingPriceSyncSummary struct {
	UpdatedModels []string `json:"updated_models"`
	SkippedLocked []string `json:"skipped_locked"`
	SkippedNoCost []string `json:"skipped_no_cost"`
	ProbedCount   int      `json:"probed_count,omitempty"`
	Errors        []string `json:"errors,omitempty"`
}

func loadGlobalLockedModels() map[string]bool {
	locked := map[string]bool{}
	var opt model.Option
	if err := model.DB.Where("key = ?", "billing_setting.locked_models").First(&opt).Error; err != nil || strings.TrimSpace(opt.Value) == "" {
		return locked
	}
	var list []string
	if err := common.UnmarshalJsonStr(opt.Value, &list); err != nil {
		return locked
	}
	for _, m := range list {
		if trimmed := strings.TrimSpace(m); trimmed != "" {
			locked[trimmed] = true
		}
	}
	return locked
}

// syncChannelSellingPrices computes winning selling prices for models across
// all enabled channels using highest priority (tie-break: lowest channel ID),
// skipping locked models, and commits changes atomically via model.UpdateModelPricing.
// Type-61 task plugin channels write to billing_setting.plugin_billing_expr
// while preserving ordinary pricing and other plugins' overrides on the same model.
func syncChannelSellingPrices(_ context.Context, onlyChannelID int) (channelSellingPriceSyncSummary, error) {
	summary := channelSellingPriceSyncSummary{
		UpdatedModels: []string{},
		SkippedLocked: []string{},
		SkippedNoCost: []string{},
		Errors:        []string{},
	}
	channels, err := model.GetAllChannels(0, 0, true, false)
	if err != nil {
		return summary, err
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

	locked := loadGlobalLockedModels()
	for _, ch := range enabled {
		for _, m := range ch.GetOtherSettings().PriceLockedModels {
			if trimmed := strings.TrimSpace(m); trimmed != "" {
				locked[trimmed] = true
			}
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
	pluginWinners := map[string]map[string]winnerCandidate{} // modelName -> pluginKey -> winner
	for _, ch := range enabled {
		settings := ch.GetOtherSettings()
		eligible := settings.PriceAutoSyncEnabled || (onlyChannelID > 0 && ch.Id == onlyChannelID)
		if !eligible || len(settings.ProbedCostPrices) == 0 {
			continue
		}
		isPlugin := ch.Type == constant.ChannelTypeTaskPlugin
		for _, modelName := range ch.GetModels() {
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
	if len(modelSet) == 0 {
		return summary, nil
	}

	modelNames := make([]string, 0, len(modelSet))
	for m := range modelSet {
		modelNames = append(modelNames, m)
	}
	slices.Sort(modelNames)

	snapshot, err := model.GetModelPricingSnapshot(modelNames)
	if err != nil {
		return summary, err
	}
	entries := make(map[string]model.ModelPricingEntry, len(snapshot.Entries))
	for _, entry := range snapshot.Entries {
		entries[entry.ModelName] = entry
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

	if len(changes) == 0 {
		return summary, nil
	}
	if err := model.UpdateModelPricing(changes); err != nil {
		return summary, err
	}
	for _, chg := range changes {
		summary.UpdatedModels = append(summary.UpdatedModels, chg.ModelName)
	}
	return summary, nil
}

func runScheduledChannelPriceSync(ctx context.Context, report func(processed, total int)) (channelSellingPriceSyncSummary, error) {
	channels, err := model.GetAllChannels(0, 0, true, false)
	if err != nil {
		return channelSellingPriceSyncSummary{}, err
	}
	targets := make([]*model.Channel, 0)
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
	for i, ch := range targets {
		if ctx != nil && ctx.Err() != nil {
			break
		}
		res, err := probeChannelCostPrices(ctx, ch, false)
		totalProbed += res.ProbedCount
		if err != nil {
			errs = append(errs, fmt.Sprintf("#%d(%s): %s", ch.Id, ch.Name, balanceErrorText(err, ch.Key)))
		}
		if report != nil {
			report(i+1, len(targets))
		}
	}
	summary, err := syncChannelSellingPrices(ctx, 0)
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
