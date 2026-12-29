package controller

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/billing_setting"
)

type xcmGroupPrice struct {
	Name        string         `json:"name"`
	Enabled     bool           `json:"enabled"`
	Multiplier  string         `json:"multiplier"`
	BillingMode string         `json:"billing_mode"`
	LocalPrice  map[string]any `json:"local_price"`
	FinalPrice  map[string]any `json:"final_price"`
	FinalTiers  []any          `json:"final_price_tiers"`
}

type xcmPublicPrices struct {
	Status string `json:"status"`
	Models []struct {
		Model   string          `json:"model"`
		Enabled bool            `json:"enabled"`
		Groups  []xcmGroupPrice `json:"groups"`
	} `json:"models"`
}

func probeXCMPricing(ctx context.Context, channel *model.Channel) (probePricesResult, error) {
	const catalogURL = "https://xcmapi.org/api/public/prices"
	status, body, err := doChannelMaintenanceHTTP(ctx, channel, http.MethodGet, catalogURL, nil, nil)
	if err != nil {
		return probePricesResult{}, err
	}
	if status != http.StatusOK {
		return probePricesResult{}, fmt.Errorf("XCM public prices returned HTTP %d", status)
	}
	var catalog xcmPublicPrices
	if err := common.Unmarshal(body, &catalog); err != nil {
		return probePricesResult{}, err
	}
	settings := channel.GetOtherSettings()
	if !strings.EqualFold(settings.UpstreamCurrency, "CNY") {
		return probePricesResult{}, fmt.Errorf("XCM public prices require CNY")
	}
	return catalog.costs(channel.GetModels(), channel.GetModelMapping(), billing_setting.GetUpstreamPricingGroup(channel.Id), upstreamToInternalUSDFactor(settings))
}

func (catalog xcmPublicPrices) costs(models []string, mapping, profile string, cnyToUSD float64) (probePricesResult, error) {
	if catalog.Status != "ok" || len(models) == 0 {
		return probePricesResult{}, fmt.Errorf("incomplete XCM public prices")
	}
	// A multiplier alone is ambiguous. In particular Gemini has two 0.38
	// pools, and only the Antigravity pool matches the observed cache rate.
	var prefixes []string
	var multiplier float64
	switch profile {
	case "xcm:domestic:0.08":
		prefixes, multiplier = []string{"国模【稳定全模型】"}, 0.08
	case "xcm:gpt:0.12":
		// Usage identifies these two free-Fast groups only by their shared
		// rate. Require both catalog entries to agree before replacing prices.
		prefixes, multiplier = []string{"GPT【免费Fast】【Pro大客户组】", "GPT【免费Fast】【精养不降智】"}, 0.12
	case "xcm:claude:0.35":
		prefixes, multiplier = []string{"Claude【Kiro企业正价】"}, 0.35
	case "xcm:gemini:0.38":
		prefixes, multiplier = []string{"Gemini【反重力原生】Ultra池·0缓存"}, 0.38
	default:
		return probePricesResult{}, fmt.Errorf("unknown XCM pricing group %q", profile)
	}
	byModel := make(map[string][]xcmGroupPrice, len(catalog.Models))
	for _, row := range catalog.Models {
		if row.Enabled {
			byModel[row.Model] = append(byModel[row.Model], row.Groups...)
		}
	}
	now := common.GetTimestamp()
	prices := make(map[string]dto.ChannelProbedCostPrice, len(models))
	for _, name := range models {
		target := resolveMappedModelName(name, mapping)
		var cost dto.ChannelProbedCostPrice
		for _, prefix := range prefixes {
			var matched bool
			for _, g := range byModel[target] {
				if !strings.HasPrefix(g.Name, prefix) {
					continue
				}
				if matched || !g.Enabled || g.Multiplier != precisePrice(multiplier) || g.BillingMode != "token" || len(g.FinalTiers) != 0 {
					return probePricesResult{}, fmt.Errorf("XCM group or billing changed for %s in %s", target, prefix)
				}
				matched = true
				next, err := g.cost(profile, multiplier, cnyToUSD)
				if err != nil {
					return probePricesResult{}, fmt.Errorf("XCM %s: %w", target, err)
				}
				if cost.BillingExpr != "" && next.BillingExpr != cost.BillingExpr {
					return probePricesResult{}, fmt.Errorf("ambiguous XCM group price for %s", target)
				}
				cost = next
			}
			if !matched {
				return probePricesResult{}, fmt.Errorf("XCM missing %s in %s", target, prefix)
			}
		}
		cost.Source, cost.UpdatedAt = "xcm_public_prices", now
		prices[name] = cost
	}
	return probePricesResult{Source: "xcm_public_prices", ProbedCount: len(prices), ProbedPrices: prices}, nil
}

func (g xcmGroupPrice) cost(profile string, multiplier, cnyToUSD float64) (dto.ChannelProbedCostPrice, error) {
	var cost dto.ChannelProbedCostPrice
	if g.FinalPrice["per_request_price"] != nil || len(g.FinalPrice) != 6 {
		return cost, fmt.Errorf("unexpected XCM price fields")
	}
	keys := []string{"input_price", "output_price", "cache_read_price", "cache_write_price", "cache_write_1h_price"}
	var prices [5]float64
	for i, key := range keys {
		raw, exists := g.FinalPrice[key]
		required := i < 3 || profile == "xcm:gpt:0.12" || profile == "xcm:claude:0.35"
		if !required && exists && raw == nil && g.LocalPrice[key] == nil {
			continue
		}
		final, ok := raw.(float64)
		local, localOK := g.LocalPrice[key].(float64)
		if !localOK || !ok || final < 0 || required && final == 0 || math.Abs(local*multiplier-final) > 1e-10 {
			return cost, fmt.Errorf("inconsistent XCM %s", key)
		}
		prices[i] = final * cnyToUSD
	}
	cost.InputPerM, cost.OutputPerM, cost.CacheReadPerM = prices[0], prices[1], prices[2]
	base := xcmTokenExpr(prices, profile)
	switch profile {
	case "xcm:domestic:0.08":
		// The observed 0.0005 CNY minimum applies per request, after the group discount.
		base = fmt.Sprintf("max(%s, %s)", precisePrice(0.0005*1e6*cnyToUSD), base)
	case "xcm:gpt:0.12":
		// XCM /price doubles input and cache above 272k and charges 1.5x output.
		for i := range prices {
			if i == 1 {
				prices[i] *= 1.5
			} else {
				prices[i] *= 2
			}
		}
		long := xcmTokenExpr(prices, profile)
		cost.BillingExpr = `len <= 272000 ? tier("standard", ` + base + `) : tier("long_context", ` + long + `)`
	}
	if cost.BillingExpr == "" {
		cost.BillingExpr = `tier("standard", ` + base + `)`
	}
	return cost, billing_setting.SmokeTestExpr(cost.BillingExpr)
}

func xcmTokenExpr(prices [5]float64, profile string) string {
	base := fmt.Sprintf("p * %s + c * %s + cr * %s", precisePrice(prices[0]), precisePrice(prices[1]), precisePrice(prices[2]))
	if prices[3] > 0 {
		base += " + cc * " + precisePrice(prices[3])
	}
	if prices[4] > 0 {
		cacheVar := "cc1h"
		if profile == "xcm:gpt:0.12" {
			cacheVar = "cc12h"
		}
		base += " + " + cacheVar + " * " + precisePrice(prices[4])
	}
	return base
}
