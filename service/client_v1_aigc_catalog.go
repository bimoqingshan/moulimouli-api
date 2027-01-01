package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"
)

const (
	aigcMicrocreditsPerUnit = 1_000_000
	aigcTransferTargetID    = "moulimouli-aigc"
	aigcSyncWebhookPath     = "/api/linghua/internal/catalog/sync"
)

type ClientV1AIGCCatalog struct {
	CatalogVersion    string                 `json:"catalogVersion"`
	GeneratedAt       string                 `json:"generatedAt"`
	USDExchangeRate   float64                `json:"usdExchangeRate"`
	DisplayGroupOrder []string               `json:"displayGroupOrder,omitempty"`
	Models            []ClientV1AIGCModelDTO `json:"models"`
}

type ClientV1AIGCImagePriceTier struct {
	MaxPixels             int64 `json:"maxPixels"`
	UnitPriceMicrocredits int64 `json:"unitPriceMicrocredits"`
}

type ClientV1AIGCImagePricing struct {
	InputPriceMicrocredits int64                        `json:"inputPriceMicrocredits"`
	FreeInputImages        int64                        `json:"freeInputImages"`
	OutputTiers            []ClientV1AIGCImagePriceTier `json:"outputTiers"`
}

type ClientV1AIGCModelTag struct {
	Text  string `json:"text"`
	Color string `json:"color"`
}

type ClientV1AIGCTokenPriceRule struct {
	Enabled                          bool   `json:"enabled"`
	Weekdays                         []int  `json:"weekdays"`
	Start                            string `json:"start"`
	End                              string `json:"end"`
	MinInputTokens                   int64  `json:"minInputTokens"`
	MaxInputTokens                   int64  `json:"maxInputTokens"`
	InputTokenPriceMicrocredits      int64  `json:"inputTokenPriceMicrocredits"`
	OutputTokenPriceMicrocredits     int64  `json:"outputTokenPriceMicrocredits"`
	CachedTokenPriceMicrocredits     int64  `json:"cachedTokenPriceMicrocredits"`
	CacheWriteTokenPriceMicrocredits int64  `json:"cacheWriteTokenPriceMicrocredits"`
}

type ClientV1AIGCPriceTier struct {
	ImagePricing                               *ClientV1AIGCImagePricing    `json:"imagePricing,omitempty"`
	Selector                                   map[string]string            `json:"selector"`
	Resolution                                 string                       `json:"resolution"`
	VideoSeconds                               int                          `json:"videoSeconds"`
	ProviderModelKey                           string                       `json:"providerModelKey"`
	BillingMode                                string                       `json:"billingMode"`
	UnitPriceMicrocredits                      int64                        `json:"unitPriceMicrocredits"`
	InputTokenPriceMicrocredits                int64                        `json:"inputTokenPriceMicrocredits"`
	OutputTokenPriceMicrocredits               int64                        `json:"outputTokenPriceMicrocredits"`
	CachedTokenPriceMicrocredits               int64                        `json:"cachedTokenPriceMicrocredits"`
	CacheWriteTokenPriceMicrocredits           int64                        `json:"cacheWriteTokenPriceMicrocredits"`
	TokenPriceRulesEnabled                     bool                         `json:"tokenPriceRulesEnabled,omitempty"`
	TokenPriceRules                            []ClientV1AIGCTokenPriceRule `json:"tokenPriceRules,omitempty"`
	ReferenceVideoUnitPriceMicrocredits        int64                        `json:"referenceVideoUnitPriceMicrocredits,omitempty"`
	ReferenceVideoOutputTokenPriceMicrocredits int64                        `json:"referenceVideoOutputTokenPriceMicrocredits,omitempty"`
}

type ClientV1AIGCModelDTO struct {
	ModelKey              string                  `json:"modelKey"`
	ProviderModelKey      string                  `json:"providerModelKey"`
	DisplayName           string                  `json:"displayName"`
	ChannelLabel          string                  `json:"channelLabel"`
	Description           string                  `json:"description"`
	Icon                  string                  `json:"icon"`
	Tags                  []ClientV1AIGCModelTag  `json:"tags"`
	SortOrder             int                     `json:"sortOrder"`
	Capability            string                  `json:"capability"`
	Protocol              string                  `json:"protocol"`
	BillingMode           string                  `json:"billingMode"`
	PriceCurrency         string                  `json:"priceCurrency"`
	ReferenceVideoBilling bool                    `json:"referenceVideoBilling"`
	CapabilityConfig      map[string]any          `json:"capabilityConfig"`
	PriceTiers            []ClientV1AIGCPriceTier `json:"priceTiers"`
	SourceExpr            string                  `json:"sourceExpr,omitempty"`
}

// GetClientV1AIGCSyncConfig returns the HMAC secret and derived webhook URL
// configured for the MouliMouli AIGC target in ClientV1TransferConfig.
func GetClientV1AIGCSyncConfig() (webhookURL, hmacSecret string) {
	cfg := GetClientV1TransferConfig()
	for _, target := range cfg.Targets {
		if target.ID != aigcTransferTargetID {
			continue
		}
		hmacSecret = strings.TrimSpace(target.HMACSecret)
		if envURL := strings.TrimSpace(os.Getenv("AIGC_CATALOG_SYNC_URL")); envURL != "" {
			webhookURL = envURL
		} else if ep := strings.TrimSpace(target.EndpointURL); ep != "" {
			if parsed, err := url.Parse(ep); err == nil && parsed.Scheme != "" && parsed.Host != "" {
				webhookURL = parsed.Scheme + "://" + parsed.Host + aigcSyncWebhookPath
			}
		}
		return webhookURL, hmacSecret
	}
	if envURL := strings.TrimSpace(os.Getenv("AIGC_CATALOG_SYNC_URL")); envURL != "" {
		webhookURL = envURL
	}
	return webhookURL, ""
}

// ComputeClientV1TransferSignature computes hex(HMAC-SHA256(secret, "<timestamp>.<payload>")).
func ComputeClientV1TransferSignature(secret, timestamp string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyClientV1BridgeRequestSignature verifies X-Mouli-Timestamp and
// X-Mouli-Signature (HMAC-SHA256 of "<timestamp>.<payload>") with a 300s window.
func VerifyClientV1BridgeRequestSignature(secret, timestamp, signature string, payload []byte, now time.Time) bool {
	if len(strings.TrimSpace(secret)) < 16 {
		return false
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(timestamp), 10, 64)
	if err != nil {
		return false
	}
	if math.Abs(float64(now.Unix()-ts)) > 300 {
		return false
	}
	expected := ComputeClientV1TransferSignature(secret, strings.TrimSpace(timestamp), payload)
	got := strings.ToLower(strings.TrimSpace(signature))
	return got != "" && hmac.Equal([]byte(expected), []byte(got))
}

var (
	aigcNotifyMu    sync.Mutex
	aigcNotifyTimer *time.Timer
)

// NotifyClientV1AIGCCatalogChanged schedules a debounced HMAC-signed push to
// MouliMouli AIGC whenever pricing, channels, or model listings change.
func NotifyClientV1AIGCCatalogChanged() {
	aigcNotifyMu.Lock()
	defer aigcNotifyMu.Unlock()
	if aigcNotifyTimer != nil {
		aigcNotifyTimer.Stop()
	}
	aigcNotifyTimer = time.AfterFunc(2*time.Second, func() {
		webhookURL, secret := GetClientV1AIGCSyncConfig()
		if webhookURL == "" || len(secret) < 16 {
			return
		}
		payload, err := common.Marshal(map[string]any{
			"reason":       "pricing_cache_invalidated",
			"triggered_at": time.Now().UTC().Format(time.RFC3339),
		})
		if err != nil {
			return
		}
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		sig := ComputeClientV1TransferSignature(secret, ts, payload)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(payload))
		if err != nil {
			common.SysError(common.LogText("build AIGC catalog sync webhook failed: %v", err))
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(ClientV1BridgeHeaderTimestamp, ts)
		req.Header.Set(ClientV1BridgeHeaderSignature, sig)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			common.SysError(common.LogText("push AIGC catalog sync webhook failed: %v", err))
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if resp.StatusCode >= 300 {
			common.SysError(common.LogText("AIGC catalog sync webhook returned HTTP %d", resp.StatusCode))
		}
	})
}

func BuildClientV1AIGCCatalog() (*ClientV1AIGCCatalog, error) {
	rate := operation_setting.USDExchangeRate
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		rate = 7.0
	}
	vendors := make(map[int]string)
	for _, v := range model.GetVendors() {
		vendors[v.ID] = v.Name
	}
	var abilityPriorities map[string]map[int]int64
	if model.DB != nil {
		if abilities, err := model.GetAllEnableAbilityWithChannels(); err == nil {
			abilityPriorities = make(map[string]map[int]int64)
			for _, ab := range abilities {
				if ab.Group != "default" {
					continue
				}
				prio := int64(0)
				if ab.Priority != nil {
					prio = *ab.Priority
				}
				if abilityPriorities[ab.Model] == nil {
					abilityPriorities[ab.Model] = make(map[int]int64)
				}
				if existing, ok := abilityPriorities[ab.Model][ab.ChannelId]; !ok || prio > existing {
					abilityPriorities[ab.Model][ab.ChannelId] = prio
				}
			}
		}
	}
	items := model.GetPricing()
	models := make([]ClientV1AIGCModelDTO, 0, len(items))
	for _, item := range items {
		dto, ok := convertPricingItemToAIGC(item, vendors[item.VendorID], rate, abilityPriorities[item.ModelName])
		if !ok {
			continue
		}
		models = append(models, dto)
	}
	displayGroupOrder := assignAIGCPriceSorting(models)

	versionPayload, err := common.Marshal(struct {
		USDExchangeRate   float64                `json:"usdExchangeRate"`
		DisplayGroupOrder []string               `json:"displayGroupOrder,omitempty"`
		Models            []ClientV1AIGCModelDTO `json:"models"`
	}{
		USDExchangeRate:   rate,
		DisplayGroupOrder: displayGroupOrder,
		Models:            models,
	})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(versionPayload)
	return &ClientV1AIGCCatalog{
		CatalogVersion:    hex.EncodeToString(sum[:16]),
		GeneratedAt:       time.Now().UTC().Format(time.RFC3339),
		USDExchangeRate:   rate,
		DisplayGroupOrder: displayGroupOrder,
		Models:            models,
	}, nil
}

func aigcModelSortPrice(m ClientV1AIGCModelDTO) int64 {
	var best int64
	consider := func(v int64) {
		if v <= 0 {
			return
		}
		if best == 0 || v < best {
			best = v
		}
	}
	switch m.Capability {
	case "image":
		for _, t := range m.PriceTiers {
			if t.BillingMode == "image_usage" && t.ImagePricing != nil {
				for _, ot := range t.ImagePricing.OutputTiers {
					consider(ot.UnitPriceMicrocredits)
				}
			} else {
				consider(t.UnitPriceMicrocredits)
			}
		}
	case "video":
		tokensForRes := func(res string) int64 {
			switch strings.ToLower(res) {
			case "480p":
				return 48_000
			case "720p":
				return 108_000
			case "768p":
				return 115_000
			case "1080p":
				return 243_000
			case "2k":
				return 432_000
			case "4k":
				return 972_000
			default:
				return 108_000
			}
		}
		for _, t := range m.PriceTiers {
			switch t.BillingMode {
			case "per_second":
				consider(t.UnitPriceMicrocredits * 5)
			case "token":
				if t.OutputTokenPriceMicrocredits > 0 {
					consider(t.OutputTokenPriceMicrocredits * tokensForRes(t.Resolution) / 1_000_000)
				}
			default:
				consider(t.UnitPriceMicrocredits)
			}
		}
	case "audio":
		for _, t := range m.PriceTiers {
			switch t.BillingMode {
			case "per_second":
				consider(t.UnitPriceMicrocredits * 10)
			case "token":
				if t.InputTokenPriceMicrocredits > 0 {
					consider(t.InputTokenPriceMicrocredits * 100 / 1_000_000)
				}
			default:
				consider(t.UnitPriceMicrocredits)
			}
		}
	case "3d":
		for _, t := range m.PriceTiers {
			consider(t.UnitPriceMicrocredits)
		}
	case "text":
		for _, t := range m.PriceTiers {
			consider(t.InputTokenPriceMicrocredits + t.OutputTokenPriceMicrocredits)
			for _, r := range t.TokenPriceRules {
				consider(r.InputTokenPriceMicrocredits + r.OutputTokenPriceMicrocredits)
			}
		}
	}
	if best == 0 {
		return math.MaxInt64
	}
	return best
}

func isAIGCUpscaleModel(m ClientV1AIGCModelDTO) bool {
	lower := strings.ToLower(m.ModelKey)
	return strings.HasPrefix(lower, "relayvsr-") || strings.HasPrefix(lower, "topaz-") ||
		m.DisplayName == "图片超分" || m.DisplayName == "视频超分"
}

// assignAIGCPriceSorting sorts models by (capability, upscale-last, sortPrice ASC, modelKey ASC),
// assigns sequential SortOrder (10, 20, ...) per capability, and returns the vendor-grouped
// price-ascending DisplayGroupOrder with upscale groups pinned last in each capability.
func assignAIGCPriceSorting(models []ClientV1AIGCModelDTO) []string {
	sort.Slice(models, func(i, j int) bool {
		if models[i].Capability != models[j].Capability {
			return models[i].Capability < models[j].Capability
		}
		ui, uj := isAIGCUpscaleModel(models[i]), isAIGCUpscaleModel(models[j])
		if ui != uj {
			return !ui
		}
		pi, pj := aigcModelSortPrice(models[i]), aigcModelSortPrice(models[j])
		if pi != pj {
			return pi < pj
		}
		return models[i].ModelKey < models[j].ModelKey
	})

	capRank := make(map[string]int)
	for i := range models {
		capName := models[i].Capability
		capRank[capName]++
		models[i].SortOrder = capRank[capName] * 10
	}

	type groupEntry struct {
		capName   string
		name      string
		isUpscale bool
		minPrice  int64
	}
	groupMin := make(map[string]*groupEntry)
	for _, m := range models {
		name := strings.TrimSpace(m.DisplayName)
		if name == "" {
			continue
		}
		price := aigcModelSortPrice(m)
		up := isAIGCUpscaleModel(m)
		key := m.Capability + "\x00" + name
		if existing, ok := groupMin[key]; ok {
			if price < existing.minPrice {
				existing.minPrice = price
			}
			if up {
				existing.isUpscale = true
			}
		} else {
			groupMin[key] = &groupEntry{capName: m.Capability, name: name, isUpscale: up, minPrice: price}
		}
	}

	capOrder := map[string]int{"image": 0, "video": 1, "text": 2, "audio": 3, "3d": 4}
	groups := make([]*groupEntry, 0, len(groupMin))
	for _, g := range groupMin {
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		ci, cj := capOrder[groups[i].capName], capOrder[groups[j].capName]
		if ci != cj {
			return ci < cj
		}
		if groups[i].isUpscale != groups[j].isUpscale {
			return !groups[i].isUpscale
		}
		if groups[i].minPrice != groups[j].minPrice {
			return groups[i].minPrice < groups[j].minPrice
		}
		return groups[i].name < groups[j].name
	})

	seen := make(map[string]bool, len(groups))
	order := make([]string, 0, len(groups))
	for _, g := range groups {
		if seen[g.name] {
			continue
		}
		seen[g.name] = true
		order = append(order, g.name)
	}
	return order
}

func aigcUSDToMicrocredits(usd, exchangeRate float64) int64 {
	if usd <= 0 || math.IsNaN(usd) || math.IsInf(usd, 0) {
		return 0
	}
	return int64(math.Round(usd * exchangeRate * aigcMicrocreditsPerUnit))
}

func stripAIGCExprMain(expr string) string {
	expr = strings.TrimSpace(expr)
	if before, _, found := strings.Cut(expr, "|||"); found {
		return strings.TrimSpace(before)
	}
	return expr
}

// resolveEffectiveAIGCExprs returns all distinct pricing expressions across the
// highest-priority enabled default-group routes for a model. When chanPriorities
// is empty (for example in unit tests without DB state), all default-group routes
// are included so multi-route pricing is always aggregated conservatively.
func resolveEffectiveAIGCExprs(item model.Pricing, chanPriorities map[int]int64) []string {
	var routes []model.PricingChannelRoute
	for _, route := range item.ChannelRoutes {
		if route.Group == "default" {
			routes = append(routes, route)
		}
	}
	if len(routes) == 0 {
		routes = item.ChannelRoutes
	}
	if len(routes) > 0 && len(chanPriorities) > 0 {
		foundPrio := false
		var maxPrio int64
		for _, route := range routes {
			if prio, ok := chanPriorities[route.ChannelID]; ok {
				if !foundPrio || prio > maxPrio {
					maxPrio = prio
					foundPrio = true
				}
			}
		}
		if foundPrio {
			filtered := make([]model.PricingChannelRoute, 0, len(routes))
			for _, route := range routes {
				if prio, ok := chanPriorities[route.ChannelID]; ok && prio == maxPrio {
					filtered = append(filtered, route)
				}
			}
			routes = filtered
		}
	}

	topExpr := strings.TrimSpace(item.BillingExpr)
	var out []string
	seen := make(map[string]bool)
	add := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || seen[trimmed] {
			return
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	for _, route := range routes {
		if strings.TrimSpace(route.BillingExpr) != "" {
			add(route.BillingExpr)
		} else if topExpr != "" {
			add(topExpr)
		}
	}
	if len(out) == 0 && topExpr != "" {
		add(topExpr)
	}
	return out
}

func detectAIGCCapability(item model.Pricing, expr string) (capability, protocol string, ok bool) {
	has := func(target constant.EndpointType) bool {
		return slices.Contains(item.SupportedEndpointTypes, target)
	}
	tagsLower := strings.ToLower(item.Tags)
	lowerName := strings.ToLower(item.ModelName)
	switch {
	case has(constant.EndpointTypeOpenAIVideo):
		return "video", "moulimouli-video", true
	case has(constant.EndpointTypeOpenAIMusic):
		return "audio", "moulimouli-music", true
	case has(constant.EndpointTypeOpenAIAudio) || strings.Contains(tagsLower, "audio"):
		if strings.Contains(lowerName, "tts") || strings.Contains(lowerName, "speech") || strings.Contains(lowerName, "voice") || strings.Contains(lowerName, "elevenlabs") || strings.Contains(expr, `u("characters")`) || (strings.Contains(expr, `tier("characters"`) && !strings.Contains(expr, `u(`)) {
			return "audio", "moulimouli-tts", true
		}
		return "audio", "moulimouli-audio", true
	case has(constant.EndpointTypeOpenAI3D):
		return "3d", "moulimouli-3d", true
	case has(constant.EndpointTypeImageGeneration):
		return "image", "moulimouli-image", true
	case has(constant.EndpointTypeEmbeddings) && !has(constant.EndpointTypeOpenAI):
		return "", "", false
	case has(constant.EndpointTypeEmbeddings) && strings.Contains(lowerName, "embedding"):
		return "", "", false
	case has(constant.EndpointTypeOpenAI) || has(constant.EndpointTypeAnthropic) || has(constant.EndpointTypeGemini) || has(constant.EndpointTypeOpenAIResponse):
		return "text", "newapi-chat", true
	default:
		return "", "", false
	}
}

func convertPricingItemToAIGC(item model.Pricing, vendorName string, exchangeRate float64, chanPriorities ...map[int]int64) (ClientV1AIGCModelDTO, bool) {
	modelKey := strings.TrimSpace(item.ModelName)
	if modelKey == "" {
		return ClientV1AIGCModelDTO{}, false
	}
	var prios map[int]int64
	if len(chanPriorities) > 0 {
		prios = chanPriorities[0]
	}
	exprs := resolveEffectiveAIGCExprs(item, prios)
	capability, protocol, ok := detectAIGCCapability(item, strings.Join(exprs, "\n"))
	if !ok {
		return ClientV1AIGCModelDTO{}, false
	}
	// Strip request-level suffix after ||| so AST parsing sees only the pricing tree.
	exprMains := make([]string, 0, len(exprs))
	for _, ex := range exprs {
		if main := stripAIGCExprMain(ex); main != "" {
			exprMains = append(exprMains, main)
		}
	}

	dto := ClientV1AIGCModelDTO{
		ModelKey:         modelKey,
		ProviderModelKey: modelKey,
		DisplayName:      deriveAIGCDisplayName(capability, modelKey, item.RouteRoot, vendorName),
		ChannelLabel:     deriveAIGCChannelLabel(capability, modelKey),
		Description:      truncateRunesAIGC(strings.TrimSpace(item.Description), 500),
		Icon:             deriveAIGCIcon(item.Icon, modelKey, vendorName),
		Tags:             convertAIGCTags(item.Tags),
		SortOrder:        item.RouteOrder,
		Capability:       capability,
		Protocol:         protocol,
		PriceCurrency:    "credits",
		SourceExpr:       strings.Join(exprs, " ; "),
	}

	schemaRes := aigcSchemaResolutions(item)
	schemaQuals := aigcSchemaQualities(item)
	switch capability {
	case "text":
		dto.BillingMode = "token"
		dto.PriceTiers = buildAIGCTextPriceTiers(modelKey, exprMains, item, exchangeRate)
		dto.CapabilityConfig = buildAIGCTextCapabilityConfig(modelKey, item.Description)
	case "image":
		imgMode, tiers, priceRes, priceQuals := buildAIGCImagePriceTiers(modelKey, exprMains, item, schemaRes, schemaQuals, exchangeRate)
		dto.BillingMode = imgMode
		dto.PriceTiers = tiers
		dto.CapabilityConfig = buildAIGCImageCapabilityConfig(modelKey, item.Description, item.Tags, schemaRes, schemaQuals, priceRes, priceQuals)
	case "video":
		billingMode, refBilling, tiers, resolutions := buildAIGCVideoPriceTiers(modelKey, exprMains, item, schemaRes, exchangeRate)
		dto.BillingMode = billingMode
		dto.ReferenceVideoBilling = refBilling
		dto.PriceTiers = tiers
		dto.CapabilityConfig = buildAIGCVideoCapabilityConfig(modelKey, item.Description, item.RouteConstraint, resolutions, refBilling)
	case "audio":
		billingMode, tiers := buildAIGCAudioPriceTiers(modelKey, protocol, exprMains, item, exchangeRate)
		dto.BillingMode = billingMode
		dto.PriceTiers = tiers
		dto.CapabilityConfig = buildAIGCAudioCapabilityConfig(modelKey, protocol, item.Description)
	case "3d":
		billingMode, tiers := buildAIGC3DPriceTiers(modelKey, exprMains, item, exchangeRate)
		dto.BillingMode = billingMode
		dto.PriceTiers = tiers
		dto.CapabilityConfig = buildAIGC3DCapabilityConfig(modelKey, item.Description)
	}
	if len(dto.PriceTiers) == 0 {
		return ClientV1AIGCModelDTO{}, false
	}
	dto.Description = sanitizeAIGCOverseasCopy(deriveAIGCDescription(dto.Capability, dto.Protocol, modelKey, item.Description, dto.BillingMode, dto.ReferenceVideoBilling, dto.CapabilityConfig))
	return dto, true
}

func truncateRunesAIGC(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

var (
	reOverseasTagDrop = regexp.MustCompile(`(?i)^(openai|gpt|anthropic|claude|google|gemini|midjourney|mj|grok|xai|veo|topaz|meta)$`)
	aigcBrandReplaces = []struct {
		re   *regexp.Regexp
		repl string
	}{
		{regexp.MustCompile(`(?i)\bAnthropic\s+Claude\b`), "Mouli C"},
		{regexp.MustCompile(`(?i)\bOpenAI\s+GPT\b`), "Mouli AI"},
		{regexp.MustCompile(`(?i)\bGoogle\s+Gemini\b`), "Mouli G"},
		{regexp.MustCompile(`(?i)\bOpenAI\b`), "Mouli AI"},
		{regexp.MustCompile(`(?i)\bAnthropic\b`), "Mouli C"},
		{regexp.MustCompile(`(?i)\bClaude\b`), "Mouli C"},
		{regexp.MustCompile(`(?i)\bGemini\b`), "Mouli G"},
		{regexp.MustCompile(`(?i)\bGoogle\b`), "Mouli G"},
		{regexp.MustCompile(`(?i)\bMidjourney\b`), "Mouli MJ"},
		{regexp.MustCompile(`(?i)\bGrok\b`), "Mouli X"},
		{regexp.MustCompile(`(?i)\bxAI\b`), "Mouli X"},
		{regexp.MustCompile(`(?i)\bVeo\b`), "Mouli V"},
		{regexp.MustCompile(`(?i)\bTopaz\b`), "超分引擎"},
		{regexp.MustCompile(`(?i)\bMeta\b`), "Mouli Muse"},
		{regexp.MustCompile(`(?i)GPT-`), "Mouli "},
		{regexp.MustCompile(`(?i)\bGPT\b`), "Mouli"},
	}
)

func sanitizeAIGCOverseasCopy(s string) string {
	out := strings.TrimSpace(s)
	if out == "" {
		return ""
	}
	for _, pair := range aigcBrandReplaces {
		out = pair.re.ReplaceAllString(out, pair.repl)
	}
	return truncateRunesAIGC(out, 500)
}

func convertAIGCTags(raw string) []ClientV1AIGCModelTag {
	if strings.TrimSpace(raw) == "" {
		return []ClientV1AIGCModelTag{}
	}
	colorCycle := []string{"blue", "green", "violet", "amber"}
	out := make([]ClientV1AIGCModelTag, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		tag := strings.TrimSpace(part)
		if tag == "" || len([]rune(tag)) > 16 || reOverseasTagDrop.MatchString(tag) {
			continue
		}
		tag = sanitizeAIGCOverseasCopy(tag)
		if tag == "" || len([]rune(tag)) > 16 {
			continue
		}
		out = append(out, ClientV1AIGCModelTag{Text: tag, Color: colorCycle[len(out)%len(colorCycle)]})
		if len(out) >= 4 {
			break
		}
	}
	return out
}

var validAIGCLobeIcons = map[string]bool{
	"OpenAI": true, "Claude": true, "Gemini": true, "NanoBanana": true, "DeepSeek": true,
	"Doubao": true, "Jimeng": true, "Coze": true, "Qwen": true, "HappyHorse": true,
	"Kling": true, "Minimax": true, "Kimi": true, "Zhipu": true, "Midjourney": true,
	"Grok": true, "PixVerse": true, "Vidu": true, "Hunyuan": true, "Meta": true,
	"Krea": true, "TopazLabs": true, "Magic": true, "ByteDance": true, "Alibaba": true,
	"Google": true, "Anthropic": true, "Tencent": true, "XAI": true, "Hailuo": true,
	"Flux": true, "Suno": true, "ElevenLabs": true, "Microsoft": true, "Tripo": true,
}

func deriveAIGCIcon(rawIcon, modelKey, vendorName string) string {
	stripped := strings.TrimSpace(rawIcon)
	stripped, _ = strings.CutSuffix(stripped, ".Color")
	stripped, _ = strings.CutSuffix(stripped, ".Mono")
	stripped = strings.TrimSpace(stripped)
	rawLower := strings.ToLower(stripped)
	keyLower := strings.ToLower(strings.TrimSpace(modelKey))
	lower := strings.ToLower(modelKey + " " + vendorName)

	switch {
	case strings.Contains(lower, "claude") || strings.Contains(lower, "anthropic"):
		return "Claude"
	case strings.Contains(keyLower, "banana"):
		return "NanoBanana"
	case strings.Contains(keyLower, "gemini") || strings.Contains(keyLower, "veo"):
		return "Gemini"
	case strings.Contains(keyLower, "gpt") || strings.Contains(keyLower, "openai") || strings.Contains(keyLower, "image2."):
		return "OpenAI"
	case strings.Contains(keyLower, "deepseek"):
		return "DeepSeek"
	case strings.Contains(keyLower, "coze"):
		return "Coze"
	case strings.Contains(keyLower, "seedance") || strings.Contains(keyLower, "seedream") || strings.Contains(keyLower, "seed-audio") || strings.Contains(keyLower, "seed-tts") || strings.Contains(keyLower, "doubao") || strings.Contains(keyLower, "artsdance") || strings.Contains(keyLower, "qqdance"):
		if strings.Contains(keyLower, " jm") || strings.HasSuffix(keyLower, "-jm") || strings.Contains(rawLower, "jimeng") {
			return "Jimeng"
		}
		return "Doubao"
	case strings.Contains(keyLower, "happywan"):
		return "HappyHorse"
	case strings.Contains(keyLower, "wan") || strings.Contains(keyLower, "qwen"):
		return "Qwen"
	case strings.Contains(keyLower, "kling"):
		return "Kling"
	case strings.Contains(keyLower, "minimax"):
		return "Minimax"
	case strings.Contains(keyLower, "kimi") || strings.Contains(keyLower, "moonshot"):
		return "Kimi"
	case strings.Contains(keyLower, "glm") || strings.Contains(keyLower, "zhipu"):
		return "Zhipu"
	case strings.Contains(keyLower, "midjourney") || strings.Contains(keyLower, "mj-") || strings.Contains(keyLower, "niji"):
		return "Midjourney"
	case strings.Contains(keyLower, "grok") || strings.Contains(keyLower, "xai"):
		return "Grok"
	case strings.Contains(keyLower, "flux"):
		return "Flux"
	case strings.Contains(keyLower, "suno"):
		return "Suno"
	case strings.Contains(keyLower, "elevenlabs"):
		return "ElevenLabs"
	case strings.Contains(keyLower, "mai-image"):
		return "Microsoft"
	case strings.Contains(keyLower, "pixverse"):
		return "PixVerse"
	case strings.Contains(keyLower, "vidu"):
		return "Vidu"
	case strings.HasPrefix(keyLower, "hy4") || strings.HasPrefix(keyLower, "hy-") || strings.Contains(keyLower, "hunyuan") || strings.Contains(lower, "tencent"):
		return "Hunyuan"
	case strings.Contains(keyLower, "muse") || strings.Contains(lower, "meta"):
		return "Meta"
	case strings.Contains(keyLower, "krea"):
		return "Krea"
	case strings.Contains(keyLower, "topaz") || strings.Contains(keyLower, "relayvsr"):
		return "TopazLabs"
	case strings.Contains(keyLower, "magi"):
		return "Magic"
	case strings.Contains(keyLower, "tripo"):
		return "Tripo"
	case strings.Contains(keyLower, "trellis"):
		return "Microsoft"
	case validAIGCLobeIcons[stripped]:
		return stripped
	default:
		return "OpenAI"
	}
}

func deriveAIGCDescription(capability, protocol, modelKey, rawDesc, billingMode string, refBilling bool, capCfg map[string]any) string {
	if trimmed := strings.TrimSpace(rawDesc); trimmed != "" {
		return truncateRunesAIGC(trimmed, 500)
	}
	lower := strings.ToLower(strings.TrimSpace(modelKey))
	switch capability {
	case "image":
		var parts []string
		img, _ := capCfg["image"].(map[string]any)
		if resMap, ok := img["resolution"].(map[string]any); ok {
			if sup, _ := resMap["supported"].(bool); sup {
				if vals, ok := resMap["values"].([]string); ok && len(vals) > 0 {
					upper := make([]string, len(vals))
					for i, v := range vals {
						upper[i] = strings.ToUpper(v)
					}
					parts = append(parts, strings.Join(upper, "/"))
				}
			} else {
				parts = append(parts, "单档")
			}
		}
		if strings.HasPrefix(lower, "relayvsr-") {
			parts = append(parts, "图片超分")
		} else if sizeMap, ok := img["size"].(map[string]any); ok {
			if vals, ok := sizeMap["values"].([]string); ok && len(vals) > 0 {
				parts = append(parts, fmt.Sprintf("%d种画幅", len(vals)))
			}
		}
		if qMap, ok := img["quality"].(map[string]any); ok {
			if sup, _ := qMap["supported"].(bool); sup {
				if vals, ok := qMap["values"].([]string); ok && len(vals) > 0 {
					parts = append(parts, "质量 "+strings.Join(vals, "/"))
				}
			}
		}
		if refs, ok := img["references"].(map[string]any); ok {
			if maxImg, ok := refs["maxImages"].(int); ok && maxImg > 0 {
				parts = append(parts, fmt.Sprintf("参考图≤%d", maxImg))
			}
		}
		if billingMode == "image_usage" {
			parts = append(parts, "按输入图张数及输出像素计费")
		} else {
			parts = append(parts, "按张计费")
		}
		return truncateRunesAIGC(strings.Join(parts, " | "), 500)

	case "video":
		var parts []string
		vid, _ := capCfg["video"].(map[string]any)
		if vals, ok := vid["resolutions"].([]string); ok && len(vals) > 0 {
			parts = append(parts, strings.Join(vals, "/"))
		}
		if dur, ok := vid["duration"].(map[string]any); ok {
			if sel, _ := dur["selection"].(string); sel == "enum" {
				if vals, ok := dur["values"].([]int); ok && len(vals) > 0 {
					strs := make([]string, len(vals))
					for i, v := range vals {
						strs[i] = strconv.Itoa(v)
					}
					parts = append(parts, strings.Join(strs, "/")+"秒")
				}
			} else {
				lo, _ := dur["min"].(int)
				hi, _ := dur["max"].(int)
				if hi > 0 {
					parts = append(parts, fmt.Sprintf("%d–%d秒", lo, hi))
				}
			}
		}
		if ops, ok := vid["operations"].([]string); ok && slices.Contains(ops, "image_to_video") {
			parts = append(parts, "支持首尾帧")
		}
		if refs, ok := vid["references"].(map[string]any); ok {
			maxImg, _ := refs["maxImages"].(int)
			maxAud, _ := refs["maxAudios"].(int)
			maxVid, _ := refs["maxVideos"].(int)
			var limits []string
			if maxImg > 0 {
				limits = append(limits, fmt.Sprintf("%d图", maxImg))
			}
			if maxAud > 0 {
				limits = append(limits, fmt.Sprintf("%d音", maxAud))
			}
			if maxVid > 0 {
				limits = append(limits, fmt.Sprintf("%d视", maxVid))
			}
			if len(limits) > 0 {
				parts = append(parts, "最多"+strings.Join(limits, "、"))
			}
			if maxVid == 0 {
				parts = append(parts, "不支持参考视频")
			}
		}
		if ga, ok := vid["generateAudio"].(map[string]any); ok {
			if sup, _ := ga["supported"].(bool); sup {
				parts = append(parts, "支持原生音频")
			}
		}
		bill := "按条计费"
		switch billingMode {
		case "token":
			bill = "按Token计费"
		case "per_second":
			bill = "按秒计费"
		}
		if refBilling {
			bill += "（参考视频另计费）"
		}
		parts = append(parts, bill)
		return truncateRunesAIGC(strings.Join(parts, " · "), 500)

	case "audio":
		if protocol == "moulimouli-tts" {
			prefix := ""
			if strings.Contains(lower, "seed") || strings.Contains(lower, "doubao") {
				prefix = "豆包 "
			}
			return prefix + "语音合成（TTS）| 支持 MP3/WAV/OGG/PCM 与语速调节 | 按字符数计费"
		}
		bill := "按秒计费"
		if billingMode == "fixed_request" {
			bill = "按次计费"
		}
		return "视频配音与音效生成 | 支持文本生音与视频配音 | " + bill

	case "text":
		role := "通用对话与推理模型"
		switch {
		case strings.HasPrefix(lower, "doubao-seed-2-") || strings.HasPrefix(lower, "doubao-seed-"):
			role = "豆包 Seed 多模态对话与推理模型"
		case strings.HasPrefix(lower, "coze-"):
			role = "扣子 Coze 对话与智能体模型"
		case strings.HasPrefix(lower, "deepseek-"):
			role = "DeepSeek 深度推理与编程模型"
		case strings.HasPrefix(lower, "qwen") && strings.Contains(lower, "omni"):
			role = "通义千问全模态理解与对话模型"
		case strings.HasPrefix(lower, "qwen"):
			role = "通义千问对话与推理模型"
		case strings.HasPrefix(lower, "glm-"):
			role = "智谱 GLM 对话与推理模型"
		case strings.HasPrefix(lower, "kimi-"):
			role = "Kimi 长文本对话与推理模型"
		case strings.HasPrefix(lower, "minimax-"):
			role = "MiniMax 高效对话与编程模型"
		case strings.HasPrefix(lower, "hy4") || strings.HasPrefix(lower, "hy-"):
			role = "腾讯混元对话与推理模型"
		case strings.HasPrefix(lower, "gemini-"):
			role = "Mouli G 多模态高速对话模型"
		case strings.HasPrefix(lower, "claude-"):
			role = "Mouli C 编程与推理模型"
		case strings.HasPrefix(lower, "gpt-"):
			role = "Mouli AI 对话与推理模型"
		}
		parts := []string{role}
		txt, _ := capCfg["text"].(map[string]any)
		if cw, ok := txt["contextWindowTokens"].(int); ok && cw > 0 {
			if cw >= 1_000_000 {
				parts = append(parts, fmt.Sprintf("%dM 上下文", cw/1_000_000))
			} else {
				parts = append(parts, fmt.Sprintf("%dK 上下文", cw/1000))
			}
		}
		if _, ok := txt["thinking"]; ok {
			parts = append(parts, "支持思考模式")
		}
		if refs, ok := txt["references"].(map[string]any); ok {
			maxImg, _ := refs["maxImages"].(int)
			maxVid, _ := refs["maxVideos"].(int)
			if maxImg > 0 && maxVid > 0 {
				parts = append(parts, "支持图像与视频理解")
			} else if maxImg > 0 {
				parts = append(parts, "支持图像理解")
			}
		}
		return truncateRunesAIGC(strings.Join(parts, " · "), 500)
	case "3d":
		if strings.Contains(lower, "trellis") {
			return "图生 3D 网格模型生成，输出 GLB 格式"
		}
		if strings.Contains(lower, "tripo") {
			return "文本或参考图生成高精度 3D 模型，支持贴图与 PBR 材质"
		}
		return "3D 网格模型生成，输出 GLB 格式"
	}
	return modelKey
}

func deriveAIGCChannelLabel(capability, modelKey string) string {
	key := strings.TrimSpace(modelKey)
	lower := strings.ToLower(key)

	// Upscale models
	switch lower {
	case "relayvsr-图片超分-2k":
		return "图片超分 2K"
	case "relayvsr-图片超分-4k":
		return "图片超分 4K"
	case "relayvsr-图片超分-8k":
		return "图片超分 8K"
	case "topaz-starlight2.6":
		return "Starlight 2.6 超分"
	}

	// Exact overseas protocol-word aliases
	exact := map[string]string{
		"gpt-image2":                  "Mouli Image 2 (B)",
		"gpt-image2-1k2k4k":           "Mouli Image 2-1k2k4k",
		"gemini-2.5-flash-image":      "Mouli G2.5 Flash Image",
		"gemini-3.1-flash-lite-image": "Mouli G3.1 Flash Lite Image",
		"nano-banana":                 "Mouli Banana",
		"nano-banana-2":               "Mouli Banana 2",
		"nano-banana-2-lite":          "Mouli Banana 2 Lite",
		"banana2":                     "Mouli Banana 2 (B)",
		"banana-2 async":              "Mouli Banana 2 Async",
		"nano-banana-2.1":             "Mouli Banana 2.1",
		"banana-2.1":                  "Mouli Banana 2.1 (B)",
		"banana-2.1 async":            "Mouli Banana 2.1 Async",
		"nano-banana-pro":             "Mouli Banana Pro",
		"banana-pro":                  "Mouli Banana Pro (B)",
		"nano-banana-3":               "Mouli Banana 3",
		"banana-3":                    "Mouli Banana 3 (B)",
		"gemini-nano-banana-3":        "Mouli Banana 3 (G)",
		"midjourney-全系列":              "Mouli MJ 全系列",
		"midjourney全系列-x":             "Mouli MJ 全系列-X",
		"midjourney-niji-8":           "Mouli MJ Niji 8",
		"mj-niji_8":                   "Mouli MJ Niji 8 (S)",
		"mj-niji8":                    "Mouli MJ Niji 8 (F)",
		"meta-muse-image-2":           "Mouli Muse Image 2",
		"muse-image-2.0":              "Mouli Muse Image 2.0",
		"muse-image-2-稳定":             "Mouli Muse Image 2-稳定",
		"muse-image":                  "Mouli Muse Image",
		"krea-3":                      "Mouli Krea 3",
		"veo3.1-lite":                 "Mouli V3.1 Lite",
		"veo3.1-lite-hd":              "Mouli V3.1 Lite HD",
		"gemini omni flash":           "Mouli G-Omni Flash",
		"gemini omni 1.2 flash":       "Mouli G-Omni 1.2 Flash",
		"muse-2.0":                    "Mouli Muse 2.0",
		"muse-video":                  "Mouli Muse Video",
		"muse-video 2.0":              "Mouli Muse Video 2.0",
		"muse-video-2.0-y":            "Mouli Muse Video 2.0-Y",
		"muse-video-2-tj":             "Mouli Muse Video 2-tj",
		"muse-video-2":                "Mouli Muse Video 2",
	}
	if alias, ok := exact[lower]; ok {
		return alias
	}

	titleWords := func(s string) string {
		s = strings.ReplaceAll(s, "-official", "-官方")
		parts := strings.Split(s, "-")
		for i, p := range parts {
			switch strings.ToLower(p) {
			case "flare", "sunburst", "vol", "async", "haiku", "sonnet", "opus", "fable", "sol", "astra", "terra", "hydrogen", "neon", "flash", "pro", "lite":
				if len(p) > 0 {
					parts[i] = strings.ToUpper(p[:1]) + p[1:]
				}
			}
		}
		return strings.Join(parts, " ")
	}

	switch {
	case strings.HasPrefix(lower, "gpt-image-"):
		rest := key[len("gpt-image-"):]
		rest = strings.ReplaceAll(rest, "-official", "-官方")
		rest = strings.ReplaceAll(rest, "-flare", " Flare")
		rest = strings.ReplaceAll(rest, "-sunburst", " Sunburst")
		rest = strings.ReplaceAll(rest, "sunburst1k2k4k", "Sunburst-1k2k4k")
		return "Mouli Image " + rest
	case strings.HasPrefix(lower, "image2."):
		rest := key[len("image"):]
		rest = strings.ReplaceAll(rest, "-flare", " Flare")
		rest = strings.ReplaceAll(rest, "-sunburst", " Sunburst")
		rest = strings.ReplaceAll(rest, " vol", " Vol")
		return "Mouli Image " + rest
	case strings.HasPrefix(lower, "grok-imagine-image"):
		rest := key[len("grok-imagine-image"):]
		if strings.HasPrefix(rest, "-") {
			rest = " " + rest[1:]
		}
		return "Mouli X-Image" + rest
	case strings.HasPrefix(lower, "grok-imagine-video"):
		rest := key[len("grok-imagine-video"):]
		if strings.HasPrefix(rest, "-") {
			rest = " " + rest[1:]
		}
		return "Mouli X-Video" + rest
	case strings.HasPrefix(lower, "grok-imagine"):
		rest := key[len("grok-imagine"):]
		return "Mouli X-Imagine" + rest
	case strings.HasPrefix(lower, "grok-voice"):
		return "Mouli X-Voice"
	case strings.HasPrefix(lower, "grok-"):
		return "Mouli X " + key[len("grok-"):]
	case lower == "topaz-denoise":
		return "图片降噪"
	case lower == "topaz-sharpen":
		return "图片锐化"
	case lower == "topaz-upscale-generative":
		return "图片超分 生成式"
	case lower == "topaz-upscale-precision":
		return "图片超分 精准"
	case lower == "topaz-video-upscale":
		return "视频超分 精准"
	case strings.HasPrefix(lower, "gpt-") && capability == "text":
		return "Mouli " + titleWords(key[len("gpt-"):])
	case strings.HasPrefix(lower, "claude-") && capability == "text":
		rest := titleWords(key[len("claude-"):])
		rest = strings.ReplaceAll(rest, " 5 5", " 5.5")
		rest = strings.ReplaceAll(rest, " 4 8", " 4.8")
		return "Mouli C-" + rest
	case strings.HasPrefix(lower, "gemini-") && capability == "text":
		return "Mouli G" + titleWords(key[len("gemini-"):])
	default:
		return sanitizeAIGCOverseasCopy(key)
	}
}

func deriveAIGCDisplayName(capability, modelKey, routeRoot, vendorName string) string {
	key := strings.ToLower(strings.TrimSpace(routeRoot))
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(modelKey))
	}
	switch capability {
	case "video":
		switch {
		case strings.Contains(key, "topaz"):
			return "视频超分"
		case strings.Contains(key, "seedance") || strings.Contains(key, "artsdance") || strings.Contains(key, "qqdance"):
			return "Seedance"
		case strings.Contains(key, "wan") || strings.Contains(key, "happywan"):
			return "Wan"
		case strings.Contains(key, "kling"):
			return "Kling"
		case strings.Contains(key, "minimax"):
			return "MiniMax Video"
		case strings.Contains(key, "magi"):
			return "Magi-2"
		case strings.Contains(key, "pixverse"):
			return "PixVerse"
		case strings.Contains(key, "vidu"):
			return "Vidu"
		case strings.Contains(key, "veo") || strings.Contains(key, "gemini"):
			return "Mouli G-Video"
		case strings.Contains(key, "grok"):
			return "Mouli X-Video"
		case strings.Contains(key, "enhance-video"):
			return "视频超分"
		case strings.Contains(key, "muse"):
			return "Mouli Muse Video"
		}
	case "image":
		switch {
		case strings.Contains(key, "relayvsr") || strings.Contains(key, "topaz"):
			return "图片超分"
		case strings.Contains(key, "seedream"):
			return "Seedream"
		case strings.Contains(key, "banana") || strings.Contains(key, "gemini"):
			return "Mouli Banana"
		case strings.Contains(key, "gpt-image") || strings.Contains(key, "image2."):
			return "Mouli Image"
		case strings.Contains(key, "midjourney") || strings.HasPrefix(key, "mj-") || strings.Contains(key, "niji"):
			return "Mouli MJ"
		case strings.Contains(key, "flux"):
			return "Flux"
		case strings.Contains(key, "mai-image"):
			return "MAI Image"
		case strings.Contains(key, "z-image"):
			return "Z-Image"
		case strings.Contains(key, "grok"):
			return "Mouli X-Image"
		case strings.Contains(key, "krea"):
			return "Mouli Krea"
		case strings.Contains(key, "muse"):
			return "Mouli Muse Image"
		case strings.Contains(key, "qwen"):
			return "Qwen Image"
		case strings.Contains(key, "hy-image"):
			return "Hunyuan Image"
		case strings.Contains(key, "minimax"):
			return "MiniMax Image"
		}
	case "audio":
		switch {
		case strings.Contains(key, "suno"):
			return "Suno Music"
		case strings.Contains(key, "minimax-music") || strings.Contains(key, "mureka") || strings.Contains(key, "ace-step") || strings.Contains(key, "sonauto"):
			return "AI Music"
		case strings.Contains(key, "elevenlabs-music"):
			return "Mouli E-Music"
		case strings.Contains(key, "elevenlabs"):
			return "Mouli E-Voice"
		case strings.Contains(key, "minimax-speech") || strings.Contains(key, "minimax-voice"):
			return "MiniMax Audio"
		case strings.Contains(key, "qwen"):
			return "Qwen Audio"
		case strings.Contains(key, "gemini"):
			return "Mouli G-Audio"
		case strings.Contains(key, "grok"):
			return "Mouli X-Audio"
		case strings.Contains(key, "muse"):
			return "Mouli Muse Audio"
		default:
			return "Doubao Audio"
		}
	case "3d":
		switch {
		case strings.Contains(key, "tripo"):
			return "Tripo3D"
		case strings.Contains(key, "trellis"):
			return "Trellis 3D"
		default:
			return "3D 模型"
		}
	case "text":
		switch {
		case strings.Contains(key, "claude"):
			return "Mouli C"
		case strings.Contains(key, "gpt"):
			return "Mouli AI"
		case strings.Contains(key, "gemini"):
			return "Mouli G"
		case strings.Contains(key, "grok"):
			return "Mouli X"
		case strings.Contains(key, "deepseek"):
			return "DeepSeek"
		case strings.Contains(key, "kimi"):
			return "Kimi"
		case strings.Contains(key, "minimax"):
			return "MiniMax"
		case strings.Contains(key, "qwen"):
			return "Qwen"
		case strings.Contains(key, "glm"):
			return "GLM"
		case strings.Contains(key, "doubao") || strings.Contains(key, "coze"):
			return "Doubao"
		case strings.Contains(key, "hy"):
			return "Hunyuan"
		}
	}
	if strings.TrimSpace(vendorName) != "" {
		return sanitizeAIGCOverseasCopy(strings.TrimSpace(vendorName))
	}
	return sanitizeAIGCOverseasCopy(modelKey)
}

// --- AST Billing Expression Decomposition ---

type exprBranch struct {
	conds []ast.Node
	value ast.Node
}

func flattenExprBranches(node ast.Node, conds []ast.Node) []exprBranch {
	if node == nil {
		return nil
	}
	if cond, ok := node.(*ast.ConditionalNode); ok {
		yesConds := append(slices.Clone(conds), cond.Cond)
		noConds := append(slices.Clone(conds), &ast.UnaryNode{Operator: "!", Node: cond.Cond})
		out := flattenExprBranches(cond.Exp1, yesConds)
		return append(out, flattenExprBranches(cond.Exp2, noConds)...)
	}
	return []exprBranch{{conds: conds, value: node}}
}

func unwrapTierValue(node ast.Node) ast.Node {
	if node == nil {
		return nil
	}
	if call, ok := node.(*ast.CallNode); ok {
		if id, ok := call.Callee.(*ast.IdentifierNode); ok && id.Value == "tier" && len(call.Arguments) == 2 {
			return call.Arguments[1]
		}
	}
	if bin, ok := node.(*ast.BinaryNode); ok && bin.Operator == "*" {
		if left := unwrapTierValue(bin.Left); left != bin.Left {
			// e.g. tier("image", fixed(0.02)) * image_count
			return left
		}
		if call, ok := bin.Left.(*ast.CallNode); ok {
			if id, ok := call.Callee.(*ast.IdentifierNode); ok && id.Value == "tier" && len(call.Arguments) == 2 {
				return call.Arguments[1]
			}
		}
	}
	return node
}

func extractTierLabel(node ast.Node) string {
	if node == nil {
		return ""
	}
	if call, ok := node.(*ast.CallNode); ok {
		if id, ok := call.Callee.(*ast.IdentifierNode); ok && id.Value == "tier" && len(call.Arguments) == 2 {
			if s, ok := nodeString(call.Arguments[0]); ok {
				return s
			}
		}
	}
	if bin, ok := node.(*ast.BinaryNode); ok && bin.Operator == "*" {
		if lbl := extractTierLabel(bin.Left); lbl != "" {
			return lbl
		}
		return extractTierLabel(bin.Right)
	}
	return ""
}

func parseTierLabelInfo(label string) (res string, qual string, isRef bool, isNoRef bool, isOffPeak bool, isHDR bool) {
	lower := strings.ToLower(strings.TrimSpace(label))
	if lower == "" {
		return
	}
	if strings.Contains(lower, "off_peak") || strings.Contains(lower, "offpeak") {
		isOffPeak = true
	}
	for tok := range strings.FieldsFuncSeq(lower, func(r rune) bool {
		return r == '·' || r == '_' || r == '-' || r == '/' || r == ' '
	}) {
		if r := normalizeAIGCRes(tok); r != "" && res == "" {
			res = r
			continue
		}
		switch tok {
		case "low", "medium", "high", "xhigh", "max":
			if qual == "" {
				qual = tok
			}
		case "yes", "ref", "v2v":
			isRef = true
		case "no":
			isNoRef = true
		case "hdr":
			isHDR = true
		}
	}
	return
}

func nodeNumber(node ast.Node) (float64, bool) {
	switch n := node.(type) {
	case *ast.IntegerNode:
		return float64(n.Value), true
	case *ast.FloatNode:
		return n.Value, true
	case *ast.UnaryNode:
		if v, ok := nodeNumber(n.Node); ok {
			if n.Operator == "-" {
				return -v, true
			}
			return v, true
		}
	}
	return 0, false
}

func nodeString(node ast.Node) (string, bool) {
	if s, ok := node.(*ast.StringNode); ok {
		return s.Value, true
	}
	return "", false
}

func isCallNamed(node ast.Node, fnName string, argVal string) bool {
	call, ok := node.(*ast.CallNode)
	if !ok {
		return false
	}
	id, ok := call.Callee.(*ast.IdentifierNode)
	if !ok || id.Value != fnName {
		return false
	}
	if argVal == "" {
		return true
	}
	if len(call.Arguments) == 1 {
		if s, ok := nodeString(call.Arguments[0]); ok && s == argVal {
			return true
		}
	}
	return false
}

// extractLinearCoeffs extracts coefficients for variables like p, c, cr, cc
// and usage calls like u("seconds"), u("image_count"), u("tokens"), etc.
func extractLinearCoeffs(node ast.Node, out map[string]float64) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.BuiltinNode:
		if n.Name == "max" || n.Name == "min" || n.Name == "abs" || n.Name == "ceil" || n.Name == "floor" {
			for _, arg := range n.Arguments {
				if _, isNum := nodeNumber(arg); !isNum {
					extractLinearCoeffs(arg, out)
				}
			}
		}
		return
	case *ast.CallNode:
		if id, ok := n.Callee.(*ast.IdentifierNode); ok {
			switch id.Value {
			case "tier":
				if len(n.Arguments) == 2 {
					extractLinearCoeffs(n.Arguments[1], out)
				}
				return
			case "fixed":
				if len(n.Arguments) == 1 {
					if v, ok := nodeNumber(n.Arguments[0]); ok {
						out["fixed"] = v
					}
				}
				return
			case "max":
				// e.g. max(114.2857, p * 0.16 + c * 0.49 + cr * 0.005)
				for _, arg := range n.Arguments {
					if _, isNum := nodeNumber(arg); !isNum {
						extractLinearCoeffs(arg, out)
					}
				}
				return
			}
		}
	case *ast.BinaryNode:
		if n.Operator == "+" {
			extractLinearCoeffs(n.Left, out)
			extractLinearCoeffs(n.Right, out)
			return
		}
		if n.Operator == "*" {
			if k, v, ok := extractTermCoeff(n.Left, n.Right); ok {
				out[k] = v
				return
			}
			if k, v, ok := extractTermCoeff(n.Right, n.Left); ok {
				out[k] = v
				return
			}
			// Handle tier(...) * (param("service_tier") == "fast" ? 2 : 1)
			extractLinearCoeffs(n.Left, out)
			return
		}
		if n.Operator == "/" {
			if denom, ok := nodeNumber(n.Right); ok && denom != 0 {
				sub := make(map[string]float64)
				extractLinearCoeffs(n.Left, sub)
				for k, v := range sub {
					out[k] = v / denom
				}
				return
			}
		}
	}
}

func extractTermCoeff(varNode, numNode ast.Node) (string, float64, bool) {
	v, ok := nodeNumber(numNode)
	if !ok {
		return "", 0, false
	}
	if id, ok := varNode.(*ast.IdentifierNode); ok {
		return id.Value, v, true
	}
	if call, ok := varNode.(*ast.CallNode); ok {
		if id, ok := call.Callee.(*ast.IdentifierNode); ok && id.Value == "u" && len(call.Arguments) == 1 {
			if name, ok := nodeString(call.Arguments[0]); ok {
				return "u:" + name, v, true
			}
		}
	}
	if bin, ok := varNode.(*ast.BinaryNode); ok && bin.Operator == "/" {
		if denom, ok := nodeNumber(bin.Right); ok && denom != 0 {
			if k, inner, ok := extractTermCoeff(bin.Left, &ast.FloatNode{Value: v / denom}); ok {
				return k, inner, true
			}
		}
	}
	return "", 0, false
}

func parseCondInfo(conds []ast.Node) (
	resolutions []string,
	qualities []string,
	hasVideoRef bool,
	videoRefNo bool,
	mode string,
	billingPeriod string,
	dynamicRange string,
	maxLen int64,
	hasMaxLen bool,
	weekdays []int,
	hourStart int,
	hourEnd int,
	hasHour bool,
) {
	hourStart, hourEnd = 0, 24
	var walk func(ast.Node, bool)
	walk = func(n ast.Node, negated bool) {
		if n == nil {
			return
		}
		if un, ok := n.(*ast.UnaryNode); ok && un.Operator == "!" {
			walk(un.Node, !negated)
			return
		}
		bin, ok := n.(*ast.BinaryNode)
		if !ok {
			return
		}
		switch bin.Operator {
		case "&&":
			if !negated {
				walk(bin.Left, false)
				walk(bin.Right, false)
			}
		case "||":
			if negated {
				walk(bin.Left, true)
				walk(bin.Right, true)
			} else {
				// Collect OR-ed weekdays or resolutions.
				walk(bin.Left, false)
				walk(bin.Right, false)
			}
		case "==":
			if negated {
				return
			}
			// u("resolution") == "720p"
			if isCallNamed(bin.Left, "u", "resolution") {
				if s, ok := nodeString(bin.Right); ok {
					r := normalizeAIGCRes(s)
					if r != "" && !slices.Contains(resolutions, r) {
						resolutions = append(resolutions, r)
					}
				}
			}
			if isCallNamed(bin.Left, "param", "resolution") || isCallNamed(bin.Left, "param", "size") {
				if s, ok := nodeString(bin.Right); ok {
					r := normalizeAIGCRes(s)
					if r != "" && !slices.Contains(resolutions, r) {
						resolutions = append(resolutions, r)
					}
				}
			}
			if isCallNamed(bin.Left, "param", "quality") || isCallNamed(bin.Left, "u", "quality") {
				if s, ok := nodeString(bin.Right); ok {
					q := normalizeAIGCQuality(s)
					if q != "" && !slices.Contains(qualities, q) {
						qualities = append(qualities, q)
					}
				}
			}
			if isCallNamed(bin.Left, "u", "video_input") {
				if s, ok := nodeString(bin.Right); ok {
					if s == "video" {
						hasVideoRef = true
					} else if s == "none" {
						videoRefNo = true
					}
				}
			}
			if isCallNamed(bin.Left, "u", "reference_video") {
				if s, ok := nodeString(bin.Right); ok {
					if s == "yes" {
						hasVideoRef = true
					} else if s == "no" {
						videoRefNo = true
					}
				}
			}
			if isCallNamed(bin.Left, "u", "mode") {
				if s, ok := nodeString(bin.Right); ok {
					mode = s
				}
			}
			if isCallNamed(bin.Left, "u", "billing_period") {
				if s, ok := nodeString(bin.Right); ok {
					billingPeriod = s
				}
			}
			if isCallNamed(bin.Left, "u", "dynamic_range") {
				if s, ok := nodeString(bin.Right); ok {
					dynamicRange = s
				}
			}
			if isCallNamed(bin.Left, "weekday", "") {
				if v, ok := nodeNumber(bin.Right); ok {
					d := int(v)
					if d == 0 {
						d = 7 // expr 0=Sunday -> ISO 7=Sunday
					}
					if d >= 1 && d <= 7 && !slices.Contains(weekdays, d) {
						weekdays = append(weekdays, d)
					}
				}
			}
		case "in":
			if negated {
				return
			}
			if isCallNamed(bin.Left, "param", "resolution") || isCallNamed(bin.Left, "param", "size") || isCallNamed(bin.Left, "u", "resolution") {
				if arr, ok := bin.Right.(*ast.ArrayNode); ok {
					for _, el := range arr.Nodes {
						if s, ok := nodeString(el); ok {
							r := normalizeAIGCRes(s)
							if r != "" && !slices.Contains(resolutions, r) {
								resolutions = append(resolutions, r)
							}
						}
					}
				}
			}
			if isCallNamed(bin.Left, "param", "quality") || isCallNamed(bin.Left, "u", "quality") {
				if arr, ok := bin.Right.(*ast.ArrayNode); ok {
					for _, el := range arr.Nodes {
						if s, ok := nodeString(el); ok {
							q := normalizeAIGCQuality(s)
							if q != "" && !slices.Contains(qualities, q) {
								qualities = append(qualities, q)
							}
						}
					}
				}
			}
		case "<=", "<":
			if !negated {
				if id, ok := bin.Left.(*ast.IdentifierNode); ok && id.Value == "len" {
					if v, ok := nodeNumber(bin.Right); ok {
						maxLen = int64(v)
						hasMaxLen = true
					}
				}
				if isCallNamed(bin.Left, "hour", "") {
					if v, ok := nodeNumber(bin.Right); ok {
						hourEnd = int(v)
						hasHour = true
					}
				}
			}
		case ">=", ">":
			if !negated {
				if isCallNamed(bin.Left, "hour", "") {
					if v, ok := nodeNumber(bin.Right); ok {
						hourStart = int(v)
						hasHour = true
					}
				}
			}
		}
	}
	for _, c := range conds {
		walk(c, false)
	}
	sort.Ints(weekdays)
	return
}

func normalizeAIGCQuality(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "auto", "low", "medium", "high", "xhigh", "max":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func normalizeAIGCRes(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "0.5k", "512", "512x512":
		return "0.5k"
	case "480p", "854x480", "480x854":
		return "480p"
	case "720p", "1280x720", "720x1280":
		return "720p"
	case "768p":
		return "768p"
	case "1080p", "1920x1080", "1080x1920":
		return "1080p"
	case "1k", "1024x1024":
		return "1k"
	case "1.5k":
		return "1.5k"
	case "2k", "1440p", "2048x2048", "2560x1440", "1440x2560":
		return "2k"
	case "3k", "3072x3072":
		return "3k"
	case "4k", "2160p", "4096x4096", "3840x2160", "2160x3840":
		return "4k"
	case "8k", "8192x8192":
		return "8k"
	default:
		return ""
	}
}

func aigcEffectiveUsageSchema(item model.Pricing) map[string]jsplugin.UsageFieldSchema {
	if len(item.BillingUsageSchema) > 0 {
		return item.BillingUsageSchema
	}
	for _, v := range item.BillingPluginVariants {
		if len(v.BillingUsageSchema) > 0 {
			return v.BillingUsageSchema
		}
	}
	return nil
}

func aigcSchemaResolutions(item model.Pricing) []string {
	schema := aigcEffectiveUsageSchema(item)
	if schema == nil {
		return nil
	}
	field, ok := schema["resolution"]
	if !ok || len(field.Enum) == 0 {
		return nil
	}
	out := make([]string, 0, len(field.Enum))
	for _, val := range field.Enum {
		r := normalizeAIGCRes(val)
		if r != "" && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

func aigcSchemaQualities(item model.Pricing) []string {
	schema := aigcEffectiveUsageSchema(item)
	if schema == nil {
		return nil
	}
	field, ok := schema["quality"]
	if !ok || len(field.Enum) == 0 {
		return nil
	}
	out := make([]string, 0, len(field.Enum))
	for _, val := range field.Enum {
		q := normalizeAIGCQuality(val)
		if q != "" && !slices.Contains(out, q) {
			out = append(out, q)
		}
	}
	return out
}

func parseAIGCExprBranches(exprMain string) []exprBranch {
	if strings.TrimSpace(exprMain) == "" {
		return nil
	}
	tree, err := parser.Parse(exprMain)
	if err != nil {
		return nil
	}
	root := tree.Node
	// Unwrap outer multiplier such as `(cond ? tier(...) : tier(...)) * image_count`
	// or `(len <= 32000 ? ... : ...) * (param("service_tier") == "fast" ? 2 : 1)`.
	for {
		bin, ok := root.(*ast.BinaryNode)
		if !ok || bin.Operator != "*" {
			break
		}
		if _, isCond := bin.Left.(*ast.ConditionalNode); isCond {
			root = bin.Left
			continue
		}
		if _, isCall := bin.Left.(*ast.CallNode); isCall {
			root = bin.Left
			continue
		}
		if _, isCond := bin.Right.(*ast.ConditionalNode); isCond {
			root = bin.Right
			continue
		}
		break
	}
	return flattenExprBranches(root, nil)
}

func buildAIGCTextPriceTiers(modelKey string, exprMains []string, item model.Pricing, rate float64) []ClientV1AIGCPriceTier {
	if len(exprMains) == 0 {
		return []ClientV1AIGCPriceTier{buildSingleAIGCTextPriceTier(modelKey, "", item, rate)}
	}
	parsed := make([]ClientV1AIGCPriceTier, 0, len(exprMains))
	for _, ex := range exprMains {
		parsed = append(parsed, buildSingleAIGCTextPriceTier(modelKey, ex, item, rate))
	}
	if len(parsed) == 1 {
		return parsed
	}

	maxStats := func(t ClientV1AIGCPriceTier) (maxIn, maxOut, maxCr, maxCc int64) {
		maxIn = t.InputTokenPriceMicrocredits
		maxOut = t.OutputTokenPriceMicrocredits
		maxCr = t.CachedTokenPriceMicrocredits
		maxCc = t.CacheWriteTokenPriceMicrocredits
		for _, r := range t.TokenPriceRules {
			maxIn = max(maxIn, r.InputTokenPriceMicrocredits)
			maxOut = max(maxOut, r.OutputTokenPriceMicrocredits)
			maxCr = max(maxCr, r.CachedTokenPriceMicrocredits)
			maxCc = max(maxCc, r.CacheWriteTokenPriceMicrocredits)
		}
		return
	}

	bestIdx := 0
	bestIn, bestOut, _, _ := maxStats(parsed[0])
	bestScore := bestIn + bestOut
	for i := 1; i < len(parsed); i++ {
		mi, mo, _, _ := maxStats(parsed[i])
		if score := mi + mo; score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}

	best := parsed[bestIdx]
	best.TokenPriceRules = slices.Clone(best.TokenPriceRules)
	for i, other := range parsed {
		if i == bestIdx {
			continue
		}
		oi, oo, ocr, occ := maxStats(other)
		best.InputTokenPriceMicrocredits = max(best.InputTokenPriceMicrocredits, oi)
		best.OutputTokenPriceMicrocredits = max(best.OutputTokenPriceMicrocredits, oo)
		best.CachedTokenPriceMicrocredits = max(best.CachedTokenPriceMicrocredits, ocr)
		best.CacheWriteTokenPriceMicrocredits = max(best.CacheWriteTokenPriceMicrocredits, occ)
		for j := range best.TokenPriceRules {
			best.TokenPriceRules[j].InputTokenPriceMicrocredits = max(best.TokenPriceRules[j].InputTokenPriceMicrocredits, oi)
			best.TokenPriceRules[j].OutputTokenPriceMicrocredits = max(best.TokenPriceRules[j].OutputTokenPriceMicrocredits, oo)
			best.TokenPriceRules[j].CachedTokenPriceMicrocredits = max(best.TokenPriceRules[j].CachedTokenPriceMicrocredits, ocr)
			best.TokenPriceRules[j].CacheWriteTokenPriceMicrocredits = max(best.TokenPriceRules[j].CacheWriteTokenPriceMicrocredits, occ)
		}
	}
	return []ClientV1AIGCPriceTier{best}
}

func buildSingleAIGCTextPriceTier(modelKey, exprMain string, item model.Pricing, rate float64) ClientV1AIGCPriceTier {
	branches := parseAIGCExprBranches(exprMain)
	if len(branches) == 0 {
		inUSD := item.ModelRatio * 2
		outUSD := inUSD * max(item.CompletionRatio, 1)
		crUSD := inUSD
		if item.CacheRatio != nil {
			crUSD = inUSD * *item.CacheRatio
		}
		return ClientV1AIGCPriceTier{
			Selector:                     map[string]string{},
			Resolution:                   "*",
			ProviderModelKey:             modelKey,
			BillingMode:                  "token",
			InputTokenPriceMicrocredits:  aigcUSDToMicrocredits(inUSD, rate),
			OutputTokenPriceMicrocredits: aigcUSDToMicrocredits(outUSD, rate),
			CachedTokenPriceMicrocredits: aigcUSDToMicrocredits(crUSD, rate),
		}
	}

	type parsedText struct {
		in, out, cr, cc int64
		maxLen          int64
		hasMaxLen       bool
		weekdays        []int
		hourStart       int
		hourEnd         int
		hasHour         bool
	}
	parsed := make([]parsedText, 0, len(branches))
	for _, b := range branches {
		coeffs := map[string]float64{}
		extractLinearCoeffs(b.value, coeffs)
		_, _, _, _, _, _, _, maxLen, hasMaxLen, weekdays, hourStart, hourEnd, hasHour := parseCondInfo(b.conds)
		parsed = append(parsed, parsedText{
			in:        aigcUSDToMicrocredits(coeffs["p"], rate),
			out:       aigcUSDToMicrocredits(coeffs["c"], rate),
			cr:        aigcUSDToMicrocredits(coeffs["cr"], rate),
			cc:        aigcUSDToMicrocredits(coeffs["cc"], rate),
			maxLen:    maxLen,
			hasMaxLen: hasMaxLen,
			weekdays:  weekdays,
			hourStart: hourStart,
			hourEnd:   hourEnd,
			hasHour:   hasHour,
		})
	}

	// Base tier is the last (else) branch, falling back to first.
	base := parsed[len(parsed)-1]
	if parsed[0].hasMaxLen {
		base = parsed[0]
	}

	tier := ClientV1AIGCPriceTier{
		Selector:                         map[string]string{},
		Resolution:                       "*",
		ProviderModelKey:                 modelKey,
		BillingMode:                      "token",
		InputTokenPriceMicrocredits:      base.in,
		OutputTokenPriceMicrocredits:     base.out,
		CachedTokenPriceMicrocredits:     base.cr,
		CacheWriteTokenPriceMicrocredits: base.cc,
	}

	// Emit token price rules if there are context-length or time-of-day tiers.
	if len(parsed) > 1 {
		rules := make([]ClientV1AIGCTokenPriceRule, 0, len(parsed))
		allWeek := []int{1, 2, 3, 4, 5, 6, 7}
		hasContext := false
		for _, p := range parsed {
			if p.hasMaxLen {
				hasContext = true
				break
			}
		}
		if hasContext {
			var prevMax int64
			for _, p := range parsed {
				if p.hasMaxLen {
					rules = append(rules, ClientV1AIGCTokenPriceRule{
						Enabled:                          true,
						Weekdays:                         allWeek,
						Start:                            "00:00",
						End:                              "24:00",
						MinInputTokens:                   prevMax,
						MaxInputTokens:                   p.maxLen,
						InputTokenPriceMicrocredits:      p.in,
						OutputTokenPriceMicrocredits:     p.out,
						CachedTokenPriceMicrocredits:     p.cr,
						CacheWriteTokenPriceMicrocredits: p.cc,
					})
					if p.maxLen > prevMax {
						prevMax = p.maxLen
					}
				} else {
					rules = append(rules, ClientV1AIGCTokenPriceRule{
						Enabled:                          true,
						Weekdays:                         allWeek,
						Start:                            "00:00",
						End:                              "24:00",
						MinInputTokens:                   prevMax,
						MaxInputTokens:                   0,
						InputTokenPriceMicrocredits:      p.in,
						OutputTokenPriceMicrocredits:     p.out,
						CachedTokenPriceMicrocredits:     p.cr,
						CacheWriteTokenPriceMicrocredits: p.cc,
					})
				}
			}
		} else {
			for _, p := range parsed {
				if !p.hasHour && len(p.weekdays) == 0 {
					continue
				}
				days := p.weekdays
				if len(days) == 0 {
					days = allWeek
				}
				start := fmt.Sprintf("%02d:00", max(0, min(23, p.hourStart)))
				end := fmt.Sprintf("%02d:00", max(1, min(24, p.hourEnd)))
				if p.hourStart >= p.hourEnd {
					continue
				}
				rules = append(rules, ClientV1AIGCTokenPriceRule{
					Enabled:                          true,
					Weekdays:                         days,
					Start:                            start,
					End:                              end,
					InputTokenPriceMicrocredits:      p.in,
					OutputTokenPriceMicrocredits:     p.out,
					CachedTokenPriceMicrocredits:     p.cr,
					CacheWriteTokenPriceMicrocredits: p.cc,
				})
			}
		}
		if len(rules) > 0 && len(rules) <= 16 {
			tier.TokenPriceRulesEnabled = true
			tier.TokenPriceRules = rules
		}
	}

	return tier
}

type parsedImageRoute struct {
	grid           map[string]map[string]int64
	resPrices      map[string]int64
	seenRes        map[string]bool
	seenQual       map[string]bool
	hasQualityCond bool
	defaultPrice   int64
	hasDefault     bool
	flatPrice      int64
	skipSchema4k   bool
	inputImageMC   int64
	pixelBands     map[string]int64
}

func parseSingleAIGCImageRoute(modelKey, exprMain string, schemaRes []string, rate float64) parsedImageRoute {
	res := parsedImageRoute{
		grid:       map[string]map[string]int64{},
		resPrices:  map[string]int64{},
		seenRes:    map[string]bool{},
		seenQual:   map[string]bool{},
		pixelBands: map[string]int64{},
	}
	resOrder := []string{"0.5k", "1k", "1.5k", "2k", "3k", "4k", "8k"}
	setGrid := func(r, q string, mc int64) {
		if mc <= 0 {
			return
		}
		if res.grid[r] == nil {
			res.grid[r] = map[string]int64{}
		}
		if mc > res.grid[r][q] {
			res.grid[r][q] = mc
		}
	}

	for _, b := range parseAIGCExprBranches(exprMain) {
		coeffs := map[string]float64{}
		extractLinearCoeffs(b.value, coeffs)
		resList, qualList, _, _, mode, _, _, _, _, _, _, _, _ := parseCondInfo(b.conds)
		if mode == "layer" {
			continue
		}
		if inpUSD, ok := coeffs["u:input_images"]; ok && inpUSD > 0 {
			if mc := aigcUSDToMicrocredits(inpUSD, rate); mc > res.inputImageMC {
				res.inputImageMC = mc
			}
		}
		labelRes, labelQual, _, _, _, _ := parseTierLabelInfo(extractTierLabel(b.value))
		if len(resList) == 0 && labelRes != "" {
			resList = []string{labelRes}
		}
		if len(qualList) == 0 && labelQual != "" {
			qualList = []string{labelQual}
		}

		// Handle Seedream pixel-band pricing (image_count_261 / 463 / 830 / 3600)
		if p261, ok := coeffs["u:image_count_261"]; ok {
			mc261 := aigcUSDToMicrocredits(p261, rate)
			res.pixelBands["261"] = max(res.pixelBands["261"], mc261)
			setGrid("1k", "", mc261)
			setGrid("1.5k", "", mc261)
			res.seenRes["1k"] = true
			res.seenRes["1.5k"] = true
			if p463, ok := coeffs["u:image_count_463"]; ok {
				mc463 := aigcUSDToMicrocredits(p463, rate)
				res.pixelBands["463"] = max(res.pixelBands["463"], mc463)
				setGrid("2k", "", mc463)
				res.seenRes["2k"] = true
			}
			if p3600, ok := coeffs["u:image_count_3600"]; ok {
				mc3600 := aigcUSDToMicrocredits(p3600, rate)
				res.pixelBands["3600"] = max(res.pixelBands["3600"], mc3600)
				setGrid("2k", "", mc3600)
				res.seenRes["2k"] = true
			}
			if p830, ok := coeffs["u:image_count_830"]; ok {
				mc830 := aigcUSDToMicrocredits(p830, rate)
				res.pixelBands["830"] = max(res.pixelBands["830"], mc830)
				setGrid("4k", "", mc830)
				res.seenRes["4k"] = true
			}
			continue
		}

		// Handle token-priced official image models via standard output token budgets
		if cRate, hasC := coeffs["c"]; hasC && coeffs["fixed"] == 0 && coeffs["u:image_count"] == 0 && coeffs["u:count"] == 0 {
			pRate := coeffs["p"]
			setGrid("1k", "", aigcUSDToMicrocredits((cRate*4160+pRate*200)/1_000_000, rate))
			setGrid("2k", "", aigcUSDToMicrocredits((cRate*6240+pRate*200)/1_000_000, rate))
			setGrid("4k", "", aigcUSDToMicrocredits((cRate*10000+pRate*200)/1_000_000, rate))
			res.seenRes["1k"] = true
			res.seenRes["2k"] = true
			res.seenRes["4k"] = true
			continue
		}

		var usd float64
		switch {
		case coeffs["u:image_count"] > 0:
			usd = coeffs["u:image_count"]
		case coeffs["image_count"] > 0:
			usd = coeffs["image_count"]
		case coeffs["u:count"] > 0:
			usd = coeffs["u:count"]
		case coeffs["fixed"] > 0:
			usd = coeffs["fixed"]
		}
		mc := aigcUSDToMicrocredits(usd, rate)
		if len(qualList) > 0 {
			res.hasQualityCond = true
			for _, q := range qualList {
				res.seenQual[q] = true
			}
		}
		if len(resList) > 0 {
			for _, r := range resList {
				res.seenRes[r] = true
				if len(qualList) > 0 {
					for _, q := range qualList {
						setGrid(r, q, mc)
					}
				} else {
					setGrid(r, "", mc)
				}
			}
		} else if len(qualList) > 0 {
			// Quality-only branch (e.g. default 1k resolution with explicit quality in gpt-image-2.6-*-official)
			for _, q := range qualList {
				setGrid("", q, mc)
			}
		} else {
			res.defaultPrice = max(res.defaultPrice, mc)
			res.hasDefault = true
		}
	}

	if len(res.grid) == 0 {
		res.flatPrice = res.defaultPrice
		return res
	}
	if res.hasQualityCond {
		return res
	}

	for r, qmap := range res.grid {
		if r == "" {
			continue
		}
		for _, mc := range qmap {
			if mc > res.resPrices[r] {
				res.resPrices[r] = mc
			}
		}
	}

	lower := strings.ToLower(modelKey)
	if res.hasDefault && res.defaultPrice > 0 {
		switch {
		case strings.Contains(lower, "seedream-5.5-3k"):
			for _, r := range []string{"1.5k", "2k"} {
				if res.resPrices[r] == 0 {
					res.resPrices[r] = res.defaultPrice
				}
			}
		case lower == "doubao-seedream-5-0-pro" || lower == "doubao-seedream-5-5" || lower == "seedream-5.5":
			if res.resPrices["2k"] == 0 {
				res.resPrices["2k"] = res.defaultPrice
			}
			res.skipSchema4k = true
		case strings.Contains(lower, "nano-banana-3"):
			for _, r := range []string{"1k", "2k", "4k"} {
				if res.resPrices[r] == 0 {
					res.resPrices[r] = res.defaultPrice
				}
			}
		case strings.Contains(lower, "midjourney全系列-x"):
			for _, r := range []string{"1k", "2k"} {
				if res.resPrices[r] == 0 {
					res.resPrices[r] = res.defaultPrice
				}
			}
		default:
			if res.resPrices["1k"] == 0 {
				res.resPrices["1k"] = res.defaultPrice
			}
		}
	}
	for _, r := range resOrder {
		if res.resPrices[r] == 0 && res.hasDefault && res.defaultPrice > 0 && slices.Contains(schemaRes, r) && !(res.skipSchema4k && r == "4k") {
			res.resPrices[r] = res.defaultPrice
		}
	}
	return res
}

func buildAIGCImagePriceTiers(modelKey string, exprMains []string, item model.Pricing, schemaRes, schemaQuals []string, rate float64) (string, []ClientV1AIGCPriceTier, []string, []string) {
	resOrder := []string{"0.5k", "1k", "1.5k", "2k", "3k", "4k", "8k"}
	qualOrder := []string{"auto", "low", "medium", "high", "xhigh", "max"}

	routes := make([]parsedImageRoute, 0, len(exprMains))
	for _, ex := range exprMains {
		routes = append(routes, parseSingleAIGCImageRoute(modelKey, ex, schemaRes, rate))
	}

	// Detect per-reference-image fee (image_usage mode).
	var maxInputMC int64
	mergedBands := map[string]int64{}
	for _, rt := range routes {
		if rt.inputImageMC > maxInputMC {
			maxInputMC = rt.inputImageMC
		}
		for k, v := range rt.pixelBands {
			if v > mergedBands[k] {
				mergedBands[k] = v
			}
		}
	}
	if maxInputMC > 0 && len(mergedBands) > 0 {
		var outTiers []ClientV1AIGCImagePriceTier
		if mc261 := mergedBands["261"]; mc261 > 0 {
			outTiers = append(outTiers, ClientV1AIGCImagePriceTier{MaxPixels: 2_610_000, UnitPriceMicrocredits: mc261})
		}
		if mc463 := mergedBands["463"]; mc463 > 0 {
			outTiers = append(outTiers, ClientV1AIGCImagePriceTier{MaxPixels: 4_630_000, UnitPriceMicrocredits: mc463})
		}
		if mc830 := mergedBands["830"]; mc830 > 0 {
			outTiers = append(outTiers, ClientV1AIGCImagePriceTier{MaxPixels: 0, UnitPriceMicrocredits: mc830})
		} else if mc3600 := mergedBands["3600"]; mc3600 > 0 {
			outTiers = append(outTiers, ClientV1AIGCImagePriceTier{MaxPixels: 0, UnitPriceMicrocredits: mc3600})
		} else if len(outTiers) > 0 {
			outTiers[len(outTiers)-1].MaxPixels = 0
		}
		if len(outTiers) > 0 {
			return "image_usage", []ClientV1AIGCPriceTier{{
				Selector:         map[string]string{},
				Resolution:       "*",
				ProviderModelKey: modelKey,
				BillingMode:      "image_usage",
				ImagePricing: &ClientV1AIGCImagePricing{
					InputPriceMicrocredits: maxInputMC,
					FreeInputImages:        0,
					OutputTiers:            outTiers,
				},
			}}, nil, nil
		}
	}

	anyQuality := false
	var flatFloor int64
	hasAnyDefault := false
	for _, rt := range routes {
		if rt.hasQualityCond {
			anyQuality = true
		}
		if rt.flatPrice > flatFloor {
			flatFloor = rt.flatPrice
		}
		if rt.hasDefault {
			hasAnyDefault = true
		}
	}

	// 2D resolution x quality pricing (e.g. gpt-image-2.6-flare-official / sunburst-official)
	if anyQuality {
		grid := map[string]map[string]int64{}
		seenRes := map[string]bool{}
		seenQual := map[string]bool{}
		setGrid := func(r, q string, mc int64) {
			if mc <= 0 {
				return
			}
			if grid[r] == nil {
				grid[r] = map[string]int64{}
			}
			if mc > grid[r][q] {
				grid[r][q] = mc
			}
		}
		var defaultPrice int64
		for _, rt := range routes {
			defaultPrice = max(defaultPrice, rt.defaultPrice)
			for r := range rt.seenRes {
				seenRes[r] = true
			}
			for q := range rt.seenQual {
				seenQual[q] = true
			}
			for r, qmap := range rt.grid {
				for q, mc := range qmap {
					setGrid(r, q, mc)
				}
			}
		}

		resList := make([]string, 0, len(resOrder))
		for _, r := range resOrder {
			if seenRes[r] || (r == "1k" && (len(grid[""]) > 0 || hasAnyDefault)) {
				resList = append(resList, r)
			}
		}
		qualSet := map[string]bool{}
		for q := range seenQual {
			qualSet[q] = true
		}
		if hasAnyDefault || grid["2k"][""] > 0 || grid["4k"][""] > 0 {
			qualSet["low"] = true
		}
		qualList := make([]string, 0, len(qualOrder))
		for _, q := range qualOrder {
			if qualSet[q] {
				qualList = append(qualList, q)
			}
		}

		var tiers []ClientV1AIGCPriceTier
		for _, r := range resList {
			for _, q := range qualList {
				mc := grid[r][q]
				if mc == 0 && r == "1k" && grid[""] != nil {
					mc = grid[""][q]
				}
				if mc == 0 && q == "low" && grid[r] != nil {
					mc = grid[r][""]
				}
				if mc == 0 && r == "1k" && q == "low" && hasAnyDefault {
					mc = defaultPrice
				}
				mc = max(mc, flatFloor)
				if mc == 0 {
					continue
				}
				tiers = append(tiers, ClientV1AIGCPriceTier{
					Selector:              map[string]string{"imageResolution": r, "quality": q},
					Resolution:            "*",
					ProviderModelKey:      modelKey,
					BillingMode:           "fixed_request",
					UnitPriceMicrocredits: mc,
				})
			}
		}
		if len(tiers) > 0 {
			return "fixed_request", tiers, resList, qualList
		}
	}

	// 1D per-resolution or flat pricing across all highest-priority routes.
	mergedRes := map[string]int64{}
	for _, rt := range routes {
		for r, mc := range rt.resPrices {
			if mc > mergedRes[r] {
				mergedRes[r] = mc
			}
		}
	}

	if len(mergedRes) == 0 {
		if flatFloor <= 0 && item.ModelPrice > 0 {
			flatFloor = aigcUSDToMicrocredits(item.ModelPrice, rate)
		}
		if maxInputMC > 0 {
			return "image_usage", []ClientV1AIGCPriceTier{{
				Selector:         map[string]string{},
				Resolution:       "*",
				ProviderModelKey: modelKey,
				BillingMode:      "image_usage",
				ImagePricing: &ClientV1AIGCImagePricing{
					InputPriceMicrocredits: maxInputMC,
					FreeInputImages:        0,
					OutputTiers:            []ClientV1AIGCImagePriceTier{{MaxPixels: 0, UnitPriceMicrocredits: flatFloor}},
				},
			}}, nil, nil
		}
		return "fixed_request", []ClientV1AIGCPriceTier{{
			Selector:              map[string]string{},
			Resolution:            "*",
			ProviderModelKey:      modelKey,
			BillingMode:           "fixed_request",
			UnitPriceMicrocredits: flatFloor,
		}}, nil, nil
	}

	// Apply flat route floor and each resolution-priced route's default fallback across the union.
	allRes := make([]string, 0, len(mergedRes)+len(schemaRes))
	for _, r := range resOrder {
		mc := max(mergedRes[r], flatFloor)
		for _, rt := range routes {
			if len(rt.resPrices) > 0 && rt.resPrices[r] == 0 && rt.hasDefault && rt.defaultPrice > 0 && !(rt.skipSchema4k && r == "4k") {
				mc = max(mc, rt.defaultPrice)
			}
		}
		if mergedRes[r] > 0 {
			mergedRes[r] = mc
			allRes = append(allRes, r)
		}
	}
	for _, r := range schemaRes {
		if mergedRes[r] > 0 && !slices.Contains(allRes, r) {
			allRes = append(allRes, r)
		}
	}

	// If a flat route strictly dominates every resolution tier (e.g. CH#22 0.192 > CH#26 0.080/0.096/0.128),
	// emit a single wildcard tier so all capability resolutions (including 0.5k on nano-banana-2) match cleanly.
	if flatFloor > 0 && maxInputMC == 0 {
		allEqualToFlat := true
		for _, r := range allRes {
			if mergedRes[r] != flatFloor {
				allEqualToFlat = false
				break
			}
		}
		if allEqualToFlat {
			return "fixed_request", []ClientV1AIGCPriceTier{{
				Selector:              map[string]string{},
				Resolution:            "*",
				ProviderModelKey:      modelKey,
				BillingMode:           "fixed_request",
				UnitPriceMicrocredits: flatFloor,
			}}, nil, nil
		}
	}

	tiers := make([]ClientV1AIGCPriceTier, 0, len(allRes))
	mode := "fixed_request"
	if maxInputMC > 0 {
		mode = "image_usage"
	}
	for _, r := range allRes {
		tier := ClientV1AIGCPriceTier{
			Selector:         map[string]string{"imageResolution": r},
			Resolution:       "*",
			ProviderModelKey: modelKey,
			BillingMode:      mode,
		}
		if maxInputMC > 0 {
			tier.ImagePricing = &ClientV1AIGCImagePricing{
				InputPriceMicrocredits: maxInputMC,
				FreeInputImages:        0,
				OutputTiers:            []ClientV1AIGCImagePriceTier{{MaxPixels: 0, UnitPriceMicrocredits: mergedRes[r]}},
			}
		} else {
			tier.UnitPriceMicrocredits = mergedRes[r]
		}
		tiers = append(tiers, tier)
	}
	_ = schemaQuals
	return mode, tiers, allRes, nil
}

type aigcVideoResSlot struct {
	base int64
	ref  int64
}

type parsedVideoRoute struct {
	billingMode string
	refBilling  bool
	byRes       map[string]*aigcVideoResSlot
	defaultSlot aigcVideoResSlot
	hasDefault  bool
}

func parseSingleAIGCVideoRoute(modelKey, exprMain string, schemaRes []string, rate float64) parsedVideoRoute {
	rt := parsedVideoRoute{
		byRes: map[string]*aigcVideoResSlot{},
	}
	hasTokens := strings.Contains(exprMain, `u("tokens")`)
	hasSeconds := strings.Contains(exprMain, `u("seconds")`)
	switch {
	case hasTokens:
		rt.billingMode = "token"
	case hasSeconds:
		rt.billingMode = "per_second"
	default:
		rt.billingMode = "fixed_request"
	}

	getSlot := func(r string) *aigcVideoResSlot {
		if rt.byRes[r] == nil {
			rt.byRes[r] = &aigcVideoResSlot{}
		}
		return rt.byRes[r]
	}

	branches := parseAIGCExprBranches(exprMain)
	// First pass: check whether any non-off-peak/non-HDR branch exists so an off-peak
	// else branch (e.g. minimax-h3-fast "off_peak·768p") never overrides peak pricing.
	hasPeakOrSDR := false
	for _, b := range branches {
		_, _, _, _, _, bp, dr, _, _, _, _, _, _ := parseCondInfo(b.conds)
		_, _, _, _, lblOffPeak, lblHDR := parseTierLabelInfo(extractTierLabel(b.value))
		if bp == "" && lblOffPeak {
			bp = "off_peak"
		}
		if dr == "" && lblHDR {
			dr = "hdr"
		}
		if bp != "off_peak" && dr != "hdr" {
			hasPeakOrSDR = true
			break
		}
	}

	for _, b := range branches {
		coeffs := map[string]float64{}
		extractLinearCoeffs(b.value, coeffs)
		resList, _, condVideoRef, videoRefNo, _, billingPeriod, dynamicRange, _, _, _, _, _, _ := parseCondInfo(b.conds)
		labelRes, _, lblRef, _, lblOffPeak, lblHDR := parseTierLabelInfo(extractTierLabel(b.value))
		if billingPeriod == "" && lblOffPeak {
			billingPeriod = "off_peak"
		}
		if dynamicRange == "" && lblHDR {
			dynamicRange = "hdr"
		}
		if !condVideoRef && !videoRefNo && lblRef {
			condVideoRef = true
		}
		if len(resList) == 0 && labelRes != "" {
			resList = []string{labelRes}
		}
		if (billingPeriod == "off_peak" || dynamicRange == "hdr") && hasPeakOrSDR {
			continue
		}

		var unitMC, refMC int64
		switch rt.billingMode {
		case "token":
			if raw, ok := coeffs["u:tokens"]; ok {
				usdPerM := raw * 1_000_000
				if usdPerM < 0.001 && raw > 0 {
					usdPerM = raw
				}
				mc := aigcUSDToMicrocredits(usdPerM, rate)
				if condVideoRef {
					refMC = mc
					rt.refBilling = true
				} else {
					unitMC = mc
				}
			}
		case "per_second":
			secUSD := coeffs["u:seconds"]
			refSecUSD := coeffs["u:reference_seconds"]
			mc := aigcUSDToMicrocredits(secUSD, rate)
			if refSecUSD > 0 {
				rt.refBilling = true
				// AIGC replaces UnitPrice with ReferenceVideoUnitPrice for (output + ref) seconds,
				// so the ref rate must be at least the output-second rate to avoid undercharging short refs.
				refMC = max(mc, aigcUSDToMicrocredits(refSecUSD, rate))
				unitMC = mc
			} else if condVideoRef {
				rt.refBilling = true
				refMC = mc
			} else {
				unitMC = mc
			}
		default:
			cntUSD := coeffs["u:count"]
			if cntUSD <= 0 {
				cntUSD = coeffs["fixed"]
			}
			unitMC = aigcUSDToMicrocredits(cntUSD, rate)
		}

		if len(resList) > 0 {
			for _, r := range resList {
				s := getSlot(r)
				if unitMC > s.base {
					s.base = unitMC
				}
				if refMC > s.ref {
					s.ref = refMC
				}
			}
		} else {
			if unitMC > rt.defaultSlot.base {
				rt.defaultSlot.base = unitMC
			}
			if refMC > rt.defaultSlot.ref {
				rt.defaultSlot.ref = refMC
			}
			rt.hasDefault = true
		}
	}

	if len(rt.byRes) > 0 && rt.hasDefault && (rt.defaultSlot.base > 0 || rt.defaultSlot.ref > 0) {
		if fallbackRes := pickFallbackVideoRes(modelKey, rt.byRes, schemaRes); fallbackRes != "" {
			s := getSlot(fallbackRes)
			if rt.defaultSlot.base > s.base {
				s.base = rt.defaultSlot.base
			}
			if rt.defaultSlot.ref > s.ref {
				s.ref = rt.defaultSlot.ref
			}
			rt.defaultSlot = aigcVideoResSlot{}
			rt.hasDefault = false
		}
	}
	return rt
}

func buildAIGCVideoPriceTiers(modelKey string, exprMains []string, item model.Pricing, schemaRes []string, rate float64) (billingMode string, refBilling bool, tiers []ClientV1AIGCPriceTier, resolutions []string) {
	routes := make([]parsedVideoRoute, 0, len(exprMains))
	for _, ex := range exprMains {
		routes = append(routes, parseSingleAIGCVideoRoute(modelKey, ex, schemaRes, rate))
	}

	hasToken, hasSecond := false, false
	for _, rt := range routes {
		switch rt.billingMode {
		case "token":
			hasToken = true
		case "per_second":
			hasSecond = true
		}
	}
	switch {
	case hasToken:
		billingMode = "token"
	case hasSecond:
		billingMode = "per_second"
	default:
		billingMode = "fixed_request"
	}

	byRes := map[string]*aigcVideoResSlot{}
	getSlot := func(r string) *aigcVideoResSlot {
		if byRes[r] == nil {
			byRes[r] = &aigcVideoResSlot{}
		}
		return byRes[r]
	}
	var flatSlot aigcVideoResSlot
	hasFlat := false
	var fixedCountFloor int64

	for _, rt := range routes {
		if rt.billingMode != billingMode {
			// When a model mixes per-count (e.g. magi-2 CH#23 ¥4/条) with per-second routes,
			// convert the per-count ceiling using the minimum video duration (4s) so AIGC >= API
			// for every valid duration.
			if billingMode == "per_second" && rt.billingMode == "fixed_request" {
				if rt.defaultSlot.base > fixedCountFloor {
					fixedCountFloor = rt.defaultSlot.base
				}
				for _, s := range rt.byRes {
					if s.base > fixedCountFloor {
						fixedCountFloor = s.base
					}
				}
			}
			continue
		}
		if rt.refBilling {
			refBilling = true
		}
		if len(rt.byRes) == 0 {
			if rt.defaultSlot.base > flatSlot.base {
				flatSlot.base = rt.defaultSlot.base
			}
			if rt.defaultSlot.ref > flatSlot.ref {
				flatSlot.ref = rt.defaultSlot.ref
			}
			hasFlat = true
			continue
		}
		for r, s := range rt.byRes {
			dst := getSlot(r)
			if s.base > dst.base {
				dst.base = s.base
			}
			if s.ref > dst.ref {
				dst.ref = s.ref
			}
		}
	}

	if billingMode == "per_second" && fixedCountFloor > 0 {
		minDur := int64(4)
		perSecFloor := (fixedCountFloor + minDur - 1) / minDur
		if perSecFloor > flatSlot.base {
			flatSlot.base = perSecFloor
			hasFlat = true
		}
	}

	if billingMode != "per_second" && billingMode != "token" {
		refBilling = false
	}

	if len(byRes) == 0 {
		if !hasFlat && item.ModelPrice > 0 {
			flatSlot.base = aigcUSDToMicrocredits(item.ModelPrice, rate)
		}
		if flatSlot.base == 0 && flatSlot.ref > 0 {
			flatSlot.base = flatSlot.ref
		}
		if refBilling && flatSlot.ref == 0 {
			flatSlot.ref = flatSlot.base
		}
		tier := ClientV1AIGCPriceTier{
			Selector:         map[string]string{},
			Resolution:       "*",
			ProviderModelKey: modelKey,
			BillingMode:      billingMode,
		}
		if billingMode == "token" {
			tier.OutputTokenPriceMicrocredits = flatSlot.base
			if refBilling {
				tier.ReferenceVideoOutputTokenPriceMicrocredits = flatSlot.ref
			}
		} else {
			tier.UnitPriceMicrocredits = flatSlot.base
			if refBilling && billingMode == "per_second" {
				tier.ReferenceVideoUnitPriceMicrocredits = flatSlot.ref
			}
		}
		// Return nil resolutions for flat-priced models so capability builder selects accurate per-family resolutions.
		return billingMode, refBilling, []ClientV1AIGCPriceTier{tier}, nil
	}

	order := []string{"480p", "720p", "768p", "1080p", "2k", "4k"}
	resolutions = make([]string, 0, len(byRes))
	for _, r := range order {
		s := byRes[r]
		if s == nil {
			continue
		}
		if hasFlat {
			s.base = max(s.base, flatSlot.base)
			s.ref = max(s.ref, flatSlot.ref)
		}
		if s.base == 0 && s.ref > 0 {
			s.base = s.ref
		}
		if refBilling && s.ref == 0 && s.base > 0 {
			s.ref = s.base
		}
		resolutions = append(resolutions, r)
		tier := ClientV1AIGCPriceTier{
			Selector:         map[string]string{"vquality": r},
			Resolution:       r,
			ProviderModelKey: modelKey,
			BillingMode:      billingMode,
		}
		if billingMode == "token" {
			tier.OutputTokenPriceMicrocredits = s.base
			if refBilling {
				tier.ReferenceVideoOutputTokenPriceMicrocredits = s.ref
			}
		} else {
			tier.UnitPriceMicrocredits = s.base
			if refBilling && billingMode == "per_second" {
				tier.ReferenceVideoUnitPriceMicrocredits = s.ref
			}
		}
		tiers = append(tiers, tier)
	}
	return billingMode, refBilling, tiers, resolutions
}

func pickFallbackVideoRes(modelKey string, existing map[string]*aigcVideoResSlot, schemaRes []string) string {
	lower := strings.ToLower(modelKey)
	switch {
	case strings.Contains(lower, "minimax-h3") || strings.Contains(lower, "minimax h3"):
		if existing["768p"] == nil {
			return "768p"
		}
		return ""
	case strings.Contains(lower, "kling-4-5") || strings.Contains(lower, "kling-4.5"):
		if existing["1080p"] == nil {
			return "1080p"
		}
		return ""
	case strings.Contains(lower, "pixverse-v7"):
		if existing["480p"] != nil && existing["720p"] != nil && existing["1080p"] != nil && existing["2k"] == nil {
			return "2k"
		}
	case strings.Contains(lower, "happywan"):
		if existing["720p"] == nil {
			return "720p"
		}
		if existing["1080p"] == nil {
			return "1080p"
		}
	case strings.Contains(lower, "muse-video 2.0"):
		if existing["720p"] != nil && existing["1080p"] == nil {
			return "1080p"
		}
	case strings.Contains(lower, "seedance-2-6") || strings.Contains(lower, "seedance-2.6") || strings.Contains(lower, "seedance2.6"):
		if strings.Contains(lower, "flash") {
			if existing["720p"] == nil {
				return "720p"
			}
			if existing["1080p"] == nil {
				return "1080p"
			}
			return ""
		}
		if existing["720p"] == nil {
			return "720p"
		}
		if existing["1080p"] != nil && existing["4k"] == nil {
			return "4k"
		}
		return ""
	}
	// Never infer 768p for non-MiniMax models from generic schema enums.
	for _, r := range []string{"720p", "1080p", "2k", "4k", "480p"} {
		if slices.Contains(schemaRes, r) && existing[r] == nil {
			return r
		}
	}
	if existing["480p"] != nil && existing["720p"] == nil {
		return "720p"
	}
	if existing["720p"] != nil && existing["1080p"] == nil {
		return "1080p"
	}
	if existing["1080p"] != nil && existing["4k"] == nil {
		return "4k"
	}
	return ""
}

func ensureVideoResolutions(res []string) []string {
	if len(res) == 0 {
		return []string{"720p", "1080p"}
	}
	return res
}

func buildAIGCAudioPriceTiers(modelKey, protocol string, exprMains []string, item model.Pricing, rate float64) (string, []ClientV1AIGCPriceTier) {
	if protocol == "moulimouli-tts" {
		var pUSD float64
		for _, exprMain := range exprMains {
			for _, b := range parseAIGCExprBranches(exprMain) {
				coeffs := map[string]float64{}
				extractLinearCoeffs(b.value, coeffs)
				if coeffs["p"] > pUSD {
					pUSD = coeffs["p"]
				}
				// Task-plugin character pricing returns USD per character (or per 1k chars already divided).
				if coeffs["u:characters"] > 0 && coeffs["u:characters"]*1_000_000 > pUSD {
					pUSD = coeffs["u:characters"] * 1_000_000
				}
			}
		}
		joined := strings.Join(exprMains, "\n")
		if pUSD <= 0 && !strings.Contains(joined, `u("count")`) && item.ModelRatio > 0 {
			pUSD = item.ModelRatio * 2
		}
		if pUSD > 0 {
			return "token", []ClientV1AIGCPriceTier{{
				Selector:                    map[string]string{},
				Resolution:                  "*",
				ProviderModelKey:            modelKey,
				BillingMode:                 "token",
				InputTokenPriceMicrocredits: aigcUSDToMicrocredits(pUSD, rate),
			}}
		}
		var bestMC int64
		for _, exprMain := range exprMains {
			for _, b := range parseAIGCExprBranches(exprMain) {
				coeffs := map[string]float64{}
				extractLinearCoeffs(b.value, coeffs)
				usd := coeffs["u:count"]
				if usd <= 0 {
					usd = coeffs["fixed"]
				}
				if mc := aigcUSDToMicrocredits(usd, rate); mc > bestMC {
					bestMC = mc
				}
			}
		}
		return "fixed_request", []ClientV1AIGCPriceTier{{
			Selector:              map[string]string{},
			Resolution:            "*",
			ProviderModelKey:      modelKey,
			BillingMode:           "fixed_request",
			UnitPriceMicrocredits: bestMC,
		}}
	}

	joined := strings.Join(exprMains, "\n")
	billingMode := "per_second"
	if !strings.Contains(joined, `u("seconds")`) && (strings.Contains(joined, `u("count")`) || strings.Contains(joined, `fixed(`)) {
		billingMode = "fixed_request"
	}
	// Take the maximum price across all modes and routes so dubbing/video_ref never undercharge.
	var bestMC int64
	for _, exprMain := range exprMains {
		for _, b := range parseAIGCExprBranches(exprMain) {
			coeffs := map[string]float64{}
			extractLinearCoeffs(b.value, coeffs)
			var usd float64
			if billingMode == "per_second" {
				usd = coeffs["u:seconds"]
			} else {
				usd = coeffs["u:count"]
				if usd <= 0 {
					usd = coeffs["fixed"]
				}
			}
			if mc := aigcUSDToMicrocredits(usd, rate); mc > bestMC {
				bestMC = mc
			}
		}
	}
	return billingMode, []ClientV1AIGCPriceTier{{
		Selector:              map[string]string{},
		Resolution:            "*",
		ProviderModelKey:      modelKey,
		BillingMode:           billingMode,
		UnitPriceMicrocredits: bestMC,
	}}
}

// --- Capability Config Builders (Strictly Aligned with moulimouli-canvas Validation) ---

var (
	reMaxImagesDesc  = regexp.MustCompile(`(?:参考图\s*[≤<]\s*|图\s*[≤<]\s*|最多\s*)(\d{1,2})\s*(?:张|图|参考图)?|(\d{1,2})\s*(?:张参考图|参考图|图)`)
	reMaxVideosDesc2 = regexp.MustCompile(`(\d{1,2})\s*(?:段视频|视)|视频\s*[≤<]\s*(\d{1,2})`)
	reMaxAudiosDesc  = regexp.MustCompile(`(\d{1,2})\s*(?:段音频|音)|音频\s*[≤<]\s*(\d{1,2})`)
	reDurationRange  = regexp.MustCompile(`(\d{1,2})\s*[–\-~]\s*(\d{1,2})\s*秒`)
	reResTokenDesc   = regexp.MustCompile(`(?i)\b(0\.5k|1\.5k|1k|2k|3k|4k|8k)\b`)
	reResDefaultDesc = regexp.MustCompile(`(?i)默认\s*(0\.5k|1\.5k|1k|2k|3k|4k|8k)`)
)

func buildAIGCTextCapabilityConfig(modelKey, desc string) map[string]any {
	_ = desc
	lower := strings.ToLower(modelKey)
	ctxWin := InferClientV1ContextWindow(modelKey)
	maxOut := 32768
	maxImg := 0
	maxVid := 0
	var thinking map[string]any

	switch {
	case strings.HasPrefix(lower, "gemini-4-neon"):
		ctxWin, maxOut, maxImg, maxVid = 1000000, 65536, 10, 1
		thinking = map[string]any{
			"mode":      "always",
			"levels":    []string{"low", "medium", "high"},
			"default":   "high",
			"switch":    map[string]any{"kind": "none"},
			"intensity": map[string]any{"kind": "effort", "field": "reasoning_effort"},
		}
	case strings.HasPrefix(lower, "gemini-4-") || strings.HasPrefix(lower, "gemini-3.7-"):
		ctxWin, maxOut, maxImg, maxVid = 1000000, 65536, 10, 1
		thinking = map[string]any{
			"mode":      "levels",
			"levels":    []string{"off", "minimal", "low", "medium", "high"},
			"default":   "medium",
			"switch":    map[string]any{"kind": "effort-none"},
			"intensity": map[string]any{"kind": "effort", "field": "reasoning_effort"},
		}
	case strings.HasPrefix(lower, "gpt-5.6") || strings.HasPrefix(lower, "gpt-6"):
		ctxWin, maxOut, maxImg, maxVid = 400000, 128000, 10, 0
		thinking = map[string]any{
			"preset":    "openai-gpt5",
			"mode":      "levels",
			"levels":    []string{"off", "minimal", "low", "medium", "high", "max"},
			"default":   "medium",
			"switch":    map[string]any{"kind": "effort-none"},
			"intensity": map[string]any{"kind": "effort", "field": "reasoning_effort", "values": map[string]string{"max": "xhigh"}},
		}
	case strings.HasPrefix(lower, "claude-haiku-"):
		ctxWin, maxOut, maxImg, maxVid = 200000, 16384, 10, 0
		thinking = map[string]any{
			"mode":      "levels",
			"levels":    []string{"off", "low", "medium", "high"},
			"default":   "off",
			"switch":    map[string]any{"kind": "thinking-type", "onValue": "enabled"},
			"intensity": map[string]any{"kind": "effort", "field": "reasoning_effort"},
		}
	case strings.HasPrefix(lower, "claude-"):
		ctxWin, maxOut, maxImg, maxVid = 200000, 64000, 10, 0
		thinking = map[string]any{
			"mode":      "levels",
			"levels":    []string{"off", "low", "medium", "high", "max"},
			"default":   "medium",
			"switch":    map[string]any{"kind": "thinking-type", "onValue": "enabled"},
			"intensity": map[string]any{"kind": "effort", "field": "reasoning_effort"},
		}
	case strings.HasPrefix(lower, "deepseek-v4-pro"):
		ctxWin, maxOut, maxImg, maxVid = 256000, 64000, 0, 0
		thinking = map[string]any{
			"preset":    "deepseek",
			"mode":      "levels",
			"levels":    []string{"off", "low", "high", "max"},
			"default":   "high",
			"switch":    map[string]any{"kind": "thinking-type"},
			"intensity": map[string]any{"kind": "effort", "field": "reasoning_effort"},
		}
	case strings.HasPrefix(lower, "deepseek-"):
		ctxWin, maxOut, maxImg, maxVid = 128000, 32768, 0, 0
		if strings.Contains(lower, "v4") {
			ctxWin = 256000
		}
		thinking = map[string]any{
			"preset":    "deepseek",
			"mode":      "levels",
			"levels":    []string{"off", "low", "high", "max"},
			"default":   "off",
			"switch":    map[string]any{"kind": "thinking-type"},
			"intensity": map[string]any{"kind": "effort", "field": "reasoning_effort"},
		}
	case strings.HasPrefix(lower, "qwen"):
		ctxWin, maxOut, maxImg = 256000, 32768, 10
		if strings.Contains(lower, "flash") {
			ctxWin = 1000000
		}
		if strings.Contains(lower, "omni") {
			maxVid = 1
		}
		thinking = map[string]any{
			"preset":    "qwen-budget",
			"mode":      "levels",
			"levels":    []string{"off", "low", "medium", "high"},
			"default":   "off",
			"switch":    map[string]any{"kind": "enable-flag"},
			"intensity": map[string]any{"kind": "budget", "field": "thinking_budget"},
		}
	case strings.HasPrefix(lower, "doubao-seed-") || strings.HasPrefix(lower, "coze-"):
		ctxWin, maxOut, maxImg, maxVid = 256000, 32768, 10, 1
		thinking = map[string]any{
			"mode":      "levels",
			"levels":    []string{"off", "low", "medium", "high"},
			"default":   "medium",
			"switch":    map[string]any{"kind": "thinking-type", "onValue": "enabled"},
			"intensity": map[string]any{"kind": "effort", "field": "reasoning_effort"},
		}
	case strings.HasPrefix(lower, "minimax-m3") && !strings.Contains(lower, "m3.1"):
		ctxWin, maxOut, maxImg, maxVid = 1000000, 32768, 0, 0
		thinking = map[string]any{
			"preset":    "thinking-type-toggle",
			"mode":      "toggle",
			"levels":    []string{"off", "medium"},
			"default":   "off",
			"switch":    map[string]any{"kind": "thinking-type"},
			"intensity": map[string]any{"kind": "none"},
		}
	case strings.HasPrefix(lower, "minimax-m4"):
		ctxWin, maxOut, maxImg, maxVid = 200000, 32768, 10, 0
		thinking = map[string]any{
			"preset":    "thinking-type-toggle",
			"mode":      "toggle",
			"levels":    []string{"off", "medium"},
			"default":   "off",
			"switch":    map[string]any{"kind": "thinking-type"},
			"intensity": map[string]any{"kind": "none"},
		}
	case strings.HasPrefix(lower, "minimax-"):
		ctxWin, maxOut, maxImg, maxVid = 200000, 32768, 0, 0
		thinking = map[string]any{
			"preset":    "thinking-type-toggle",
			"mode":      "toggle",
			"levels":    []string{"off", "medium"},
			"default":   "off",
			"switch":    map[string]any{"kind": "thinking-type"},
			"intensity": map[string]any{"kind": "none"},
		}
	case strings.HasPrefix(lower, "kimi-k3.1"):
		ctxWin, maxOut, maxImg, maxVid = 256000, 32768, 10, 1
		thinking = map[string]any{
			"preset":    "thinking-type-toggle",
			"mode":      "toggle",
			"levels":    []string{"off", "medium"},
			"default":   "off",
			"switch":    map[string]any{"kind": "thinking-type"},
			"intensity": map[string]any{"kind": "none"},
		}
	case strings.HasPrefix(lower, "kimi-"), strings.HasPrefix(lower, "glm-"), strings.HasPrefix(lower, "hy"):
		ctxWin, maxOut, maxImg, maxVid = 200000, 32768, 10, 0
		if strings.HasPrefix(lower, "kimi-") {
			ctxWin = 256000
		}
		thinking = map[string]any{
			"preset":    "thinking-type-toggle",
			"mode":      "toggle",
			"levels":    []string{"off", "medium"},
			"default":   "off",
			"switch":    map[string]any{"kind": "thinking-type"},
			"intensity": map[string]any{"kind": "none"},
		}
	default:
		if ctxWin <= 0 {
			ctxWin = 128000
		}
		maxOut = min(65536, ctxWin/4)
		if maxOut < 4096 {
			maxOut = 4096
		}
		if slices.Contains(InferClientV1ModelInput(modelKey, "text"), "image") {
			maxImg = 10
		}
	}

	if ctxWin < 4096 {
		ctxWin = 128000
	}
	if maxOut >= ctxWin {
		maxOut = ctxWin / 4
	}
	var maxImgBytes int64
	if maxImg > 0 {
		maxImgBytes = 30 * 1024 * 1024
	}
	var maxVidBytes int64
	if maxVid > 0 {
		maxVidBytes = 200 * 1024 * 1024
	}
	textCfg := map[string]any{
		"streaming":           true,
		"contextWindowTokens": ctxWin,
		"maxOutputTokens":     maxOut,
		"references": map[string]any{
			"promptMaxChars": 200000,
			"maxImages":      maxImg,
			"maxImageBytes":  maxImgBytes,
			"maxVideos":      maxVid,
			"maxVideoBytes":  maxVidBytes,
		},
	}
	if thinking != nil {
		textCfg["thinking"] = thinking
	}
	return map[string]any{
		"version": 1,
		"text":    textCfg,
	}
}

func buildAIGCImageCapabilityConfig(modelKey, desc, tags string, schemaRes, schemaQuals, priceRes, priceQuals []string) map[string]any {
	_ = tags
	lower := strings.ToLower(modelKey)
	isUpscale := strings.HasPrefix(lower, "relayvsr-")

	ratios16 := []string{"auto", "1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "5:4", "4:5", "21:9", "9:21", "2:1", "1:2", "3:1", "1:3"}
	ratios15 := []string{"auto", "1:1", "3:2", "2:3", "4:3", "3:4", "5:4", "4:5", "16:9", "9:16", "21:9", "8:1", "4:1", "1:4", "1:8"}
	ratios12 := []string{"auto", "1:1", "3:2", "2:3", "4:3", "3:4", "5:4", "4:5", "16:9", "9:16", "21:9", "9:21"}
	ratios11 := []string{"auto", "1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "5:4", "4:5", "21:9"}
	ratios10 := []string{"auto", "1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "4:5", "21:9"}
	ratios9 := []string{"auto", "1:1", "3:2", "2:3", "4:3", "3:4", "16:9", "9:16", "21:9"}
	ratios8 := []string{"1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "21:9"}
	ratios5 := []string{"16:9", "9:16", "4:3", "3:4", "1:1"}

	ratios := ratios11
	defaultRatio := "1:1"
	sizeEnabled := true
	sizeParam := "aspect_ratio"
	switch {
	case isUpscale:
		sizeEnabled = false
		sizeParam = "none"
		ratios = []string{}
		defaultRatio = "auto"
	case strings.Contains(lower, "gpt-image-2.5-稳定") || strings.Contains(lower, "gpt-image-2.6-稳定") || strings.Contains(lower, "gemini-2.5-flash-image") || lower == "midjourney-全系列" || lower == "midjourney全系列-x":
		ratios = ratios11
	case strings.Contains(lower, "gpt-image") || strings.Contains(lower, "image2.5") || strings.Contains(lower, "image2.6") || strings.HasPrefix(lower, "grok-imagine-image"):
		ratios = ratios16
	case strings.Contains(lower, "banana") || strings.Contains(lower, "gemini-3.1-flash-lite-image"):
		ratios = ratios15
	case strings.Contains(lower, "seedream-5.5-稳定"):
		ratios = ratios12
	case strings.Contains(lower, "seedream"):
		ratios = ratios9
	case strings.Contains(lower, "minimax-h3-image"):
		ratios = ratios8
	case lower == "muse-image-2.0":
		ratios = ratios5
		defaultRatio = "16:9"
	case strings.Contains(lower, "muse-image") || strings.Contains(lower, "niji"):
		if lower == "midjourney-niji-8" {
			ratios = []string{"1:1", "16:9", "9:16", "4:3", "3:4"}
			defaultRatio = "1:1"
		} else {
			ratios = ratios10
		}
	}
	if lower == "doubao-seedream-5-5" || lower == "doubao-seedream-5-0-pro" || lower == "seedream-5.5" {
		ratios = []string{"1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "21:9"}
		defaultRatio = "1:1"
	}

	// Resolutions
	resOrder := []string{"0.5k", "1k", "1.5k", "2k", "3k", "4k", "8k"}
	resSet := map[string]bool{}
	addRes := func(vals ...string) {
		for _, v := range vals {
			if n := normalizeAIGCRes(v); n != "" {
				resSet[n] = true
			}
		}
	}
	resSupported := true
	defaultRes := "1k"
	switch {
	case lower == "gemini-2.5-flash-image" || lower == "muse-image-2.0" || lower == "midjourney-全系列":
		resSupported = false
	case lower == "relayvsr-图片超分-2k":
		addRes("2k")
		defaultRes = "2k"
	case lower == "relayvsr-图片超分-4k":
		addRes("4k")
		defaultRes = "4k"
	case lower == "relayvsr-图片超分-8k":
		addRes("8k")
		defaultRes = "8k"
	case lower == "nano-banana-2":
		addRes("0.5k", "1k", "2k", "4k")
	case strings.Contains(lower, "nano-banana-3") || lower == "banana-3":
		addRes("1k", "2k", "4k", "8k")
	case lower == "nano-banana" || lower == "nano-banana-2-lite" || lower == "gemini-3.1-flash-lite-image":
		addRes("1k")
	case strings.Contains(lower, "banana") || strings.Contains(lower, "gpt-image") || strings.Contains(lower, "image2.") || lower == "hy-image-v3.5-preview":
		addRes("1k", "2k", "4k")
	case lower == "minimax-h3-image":
		addRes("1k", "2k", "4k")
		defaultRes = "2k"
	case lower == "seedream-5.0-lite":
		addRes("2k", "3k", "4k")
		defaultRes = "2k"
	case strings.Contains(lower, "seedream-5.5-3k"):
		addRes("1k", "1.5k", "2k", "3k")
		defaultRes = "2k"
	case lower == "doubao-seedream-5-5-261028":
		addRes("1k", "1.5k", "2k", "4k")
		defaultRes = "2k"
	case strings.Contains(lower, "seedream-5.5-稳定"):
		addRes("2k")
		defaultRes = "2k"
	case strings.Contains(lower, "seedream-5.5-官转") || strings.Contains(lower, "seedream-5.0-pro-官转"):
		addRes("1k", "1.5k", "2k")
		defaultRes = "1k"
	case lower == "doubao-seedream-5-5" || lower == "doubao-seedream-5-0-pro" || lower == "seedream-5.5":
		addRes("1k", "2k")
		defaultRes = "1k"
	case strings.Contains(lower, "seedream"):
		addRes("1k", "1.5k", "2k")
		defaultRes = "2k"
	case lower == "grok-imagine-image-2.0-稳定":
		addRes("1k", "1.5k", "2k")
	case strings.HasPrefix(lower, "grok-imagine-image") || lower == "muse-image-2-稳定" || strings.Contains(lower, "niji") || strings.Contains(lower, "qwen-image-3.0"):
		addRes("1k", "2k")
	case lower == "meta-muse-image-2":
		addRes("2k", "3k")
		defaultRes = "2k"
	case lower == "midjourney全系列-x":
		addRes("1k", "2k", "4k")
	default:
		addRes(schemaRes...)
		if m := reResTokenDesc.FindAllString(desc, -1); len(m) > 0 {
			addRes(m...)
		}
		if len(resSet) == 0 {
			resSupported = false
		}
	}
	// CRITICAL: every resolution used in priceTiers MUST be enabled and listed.
	if len(priceRes) > 0 {
		resSupported = true
		addRes(priceRes...)
	}
	resValues := []string{}
	if resSupported {
		for _, r := range resOrder {
			if resSet[r] {
				resValues = append(resValues, r)
			}
		}
		if m := reResDefaultDesc.FindStringSubmatch(desc); len(m) == 2 {
			if dr := normalizeAIGCRes(m[1]); slices.Contains(resValues, dr) {
				defaultRes = dr
			}
		}
		if len(resValues) == 0 {
			resSupported = false
		} else if !slices.Contains(resValues, defaultRes) {
			defaultRes = resValues[0]
		}
	}
	if !resSupported {
		defaultRes = "auto"
	}

	// Quality
	qualOrder := []string{"auto", "low", "medium", "high", "xhigh", "max"}
	qualSet := map[string]bool{}
	qualSupported := false
	defaultQual := "auto"
	noQualDesc := strings.Contains(desc, "无质量参数") || strings.Contains(desc, "无质量档") || strings.Contains(desc, "无画质档")
	if !noQualDesc {
		switch {
		case lower == "gpt-image-2-official" || lower == "gpt-image2" || lower == "gpt-image2-1k2k4k":
			qualSupported = true
			for _, q := range []string{"low", "medium", "high"} {
				qualSet[q] = true
			}
			defaultQual = "medium"
		case strings.Contains(lower, "gpt-image-2") || strings.Contains(lower, "image2.5") || strings.Contains(lower, "image2.6"):
			qualSupported = true
			for _, q := range []string{"low", "medium", "high", "xhigh", "max"} {
				qualSet[q] = true
			}
			defaultQual = "medium"
		case lower == "grok-imagine-image-2.0" || lower == "grok-imagine-image-2.0-稳定":
			qualSupported = true
			for _, q := range []string{"auto", "low", "medium"} {
				qualSet[q] = true
			}
			defaultQual = "auto"
		}
	}
	if len(priceQuals) > 0 {
		qualSupported = true
		for _, q := range priceQuals {
			qualSet[q] = true
		}
	}
	qualValues := []string{}
	if qualSupported {
		for _, q := range qualOrder {
			if qualSet[q] {
				qualValues = append(qualValues, q)
			}
		}
		if len(qualValues) == 0 {
			qualSupported = false
		} else if !slices.Contains(qualValues, defaultQual) {
			defaultQual = qualValues[0]
		}
	}
	if !qualSupported {
		defaultQual = "auto"
	}

	// Transparent background
	tbSupported := (strings.Contains(desc, "透明底") && !strings.Contains(desc, "不支持图层拆解与透明底")) ||
		lower == "doubao-seedream-5-5-261028" || lower == "doubao-seedream-5-0-pro-260628" || lower == "doubao-seedream-5-0-flash-260915"

	// Output format
	outFmtSupported := false
	outFmtValues := []string{}
	outFmtDefault := "png"
	switch {
	case strings.HasPrefix(lower, "image2.5-") || strings.HasPrefix(lower, "image2.6-"):
		outFmtSupported = true
		outFmtValues = []string{"png"}
	case strings.HasPrefix(lower, "gpt-image-2.6-flare") || strings.HasPrefix(lower, "gpt-image-2.6-sunburst") || lower == "gpt-image-2.6-1k2k4k" || lower == "gpt-image-2.6-稳定":
		outFmtSupported = true
		outFmtValues = []string{"png", "webp", "jpeg", "gif"}
	case strings.Contains(lower, "gpt-image") || strings.Contains(lower, "image2.5") || strings.Contains(lower, "image2.6"):
		outFmtSupported = true
		outFmtValues = []string{"png", "webp", "jpeg"}
	case isUpscale:
		outFmtSupported = true
		outFmtValues = []string{"auto", "webp", "jpeg", "png"}
		outFmtDefault = "auto"
	case strings.Contains(lower, "seedream-5.5-3k"):
		outFmtSupported = true
		outFmtValues = []string{"png", "jpeg"}
	}

	// Extended plugin parameters
	thinkingSupported := lower == "nano-banana-2.1" || strings.Contains(lower, "nano-banana-3")
	layerSupported := lower == "doubao-seedream-5-5-261028" || lower == "doubao-seedream-5-0-pro-260628" || lower == "doubao-seedream-5-0-flash-260915" ||
		strings.Contains(lower, "seedream-5.5-官转") || strings.Contains(lower, "seedream-5.0-pro-官转") || lower == "seedream-5.5" ||
		strings.Contains(lower, "nano-banana-3")

	// References & Outputs
	maxImages := 10
	switch {
	case isUpscale:
		maxImages = 1
	case strings.Contains(lower, "gpt-image-2.5") && !strings.Contains(lower, "1k2k4k") || lower == "gpt-image-2-official" || lower == "gpt-image2":
		maxImages = 16
	case strings.Contains(lower, "gpt-image-2.6") || strings.Contains(lower, "banana-2") || strings.Contains(lower, "banana-3") || strings.Contains(lower, "banana-pro") || lower == "gemini-3.1-flash-lite-image" || lower == "seedream-5.0-lite" || strings.Contains(lower, "seedream-5.5-官转") || strings.Contains(lower, "seedream-5.0-pro-官转"):
		maxImages = 14
	case lower == "gemini-2.5-flash-image":
		maxImages = 3
	case strings.HasPrefix(lower, "grok-imagine-image"):
		maxImages = 5
	case strings.Contains(lower, "midjourney") || strings.Contains(lower, "niji"):
		if lower == "midjourney-niji-8" {
			maxImages = 14
		} else {
			maxImages = 5
		}
	}
	if m := reMaxImagesDesc.FindStringSubmatch(desc); len(m) == 3 && !isUpscale {
		raw := m[1]
		if raw == "" {
			raw = m[2]
		}
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 30 {
			maxImages = n
		}
	}
	maxImageBytes := int64(30 * 1024 * 1024)
	if isUpscale {
		maxImageBytes = 50 * 1024 * 1024
	}
	promptMaxChars := 32000
	if lower == "mj-niji8" {
		promptMaxChars = 1024
	}

	maxOutputs := 4
	switch {
	case strings.Contains(lower, "seedream-5.0-pro-官转") || strings.Contains(lower, "seedream-5.5-官转"):
		maxOutputs = 16
	case lower == "grok-imagine-image-2.0":
		maxOutputs = 10
	case isUpscale || strings.Contains(lower, "midjourney") || strings.Contains(lower, "niji") ||
		strings.Contains(lower, "minimax-h3-image") || strings.Contains(lower, "muse-image") ||
		strings.Contains(lower, "seedream") || lower == "grok-imagine-image" || lower == "grok-imagine-image-2.0-稳定" ||
		lower == "gpt-image-2.6-flare" || lower == "gpt-image-2.6-sunburst":
		maxOutputs = 1
	}

	params := []map[string]any{
		{
			"name":     "size",
			"label":    "画幅 / 尺寸",
			"type":     "string",
			"values":   ratios,
			"default":  defaultRatio,
			"pricing":  true,
			"binding":  "aspectRatio",
			"encoding": "ratio",
			"enabled":  sizeEnabled,
		},
		{
			"name":    "imageResolution",
			"label":   "分辨率",
			"type":    "string",
			"values":  resValues,
			"default": defaultRes,
			"pricing": true,
			"binding": "resolution",
			"enabled": resSupported,
		},
		{
			"name":    "quality",
			"label":   "图片质量",
			"type":    "string",
			"values":  qualValues,
			"default": defaultQual,
			"pricing": true,
			"binding": "quality",
			"enabled": qualSupported,
		},
		{
			"name":    "count",
			"label":   "生成数量",
			"type":    "integer",
			"min":     1,
			"max":     maxOutputs,
			"step":    1,
			"default": 1,
			"binding": "imageCount",
			"enabled": maxOutputs > 1,
		},
		{
			"name":    "transparentBackground",
			"label":   "透明背景",
			"type":    "boolean",
			"default": false,
			"binding": "transparentBackground",
			"enabled": tbSupported,
		},
	}
	if outFmtSupported {
		params = append(params, map[string]any{
			"name":    "outputFormat",
			"label":   "输出格式",
			"type":    "string",
			"values":  outFmtValues,
			"default": outFmtDefault,
			"binding": "providerOptions.moulimouli-image.output_format",
			"enabled": true,
		})
	}
	if thinkingSupported {
		params = append(params, map[string]any{
			"name":    "thinkingLevel",
			"label":   "思考强度",
			"type":    "string",
			"values":  []string{"minimal", "medium", "high"},
			"default": "minimal",
			"binding": "providerOptions.moulimouli-image.thinking_level",
			"enabled": true,
		})
	}
	if layerSupported {
		params = append(params, map[string]any{
			"name":    "layerDecomposition",
			"label":   "图层拆分",
			"type":    "boolean",
			"default": false,
			"binding": "providerOptions.moulimouli-image.layer_decomposition",
			"enabled": true,
		})
	}
	if isUpscale {
		params = append(params, map[string]any{
			"name":    "upscaleStyle",
			"label":   "超分风格",
			"type":    "string",
			"values":  []string{"photo", "anime"},
			"default": "photo",
			"binding": "providerOptions.moulimouli-image.style",
			"enabled": true,
		})
	}

	outFmtLegacy := map[string]any{"supported": outFmtSupported}
	if outFmtSupported {
		outFmtLegacy["default"] = outFmtDefault
	}
	return map[string]any{
		"version": 1,
		"image": map[string]any{
			"parameters": params,
			"references": map[string]any{
				"promptMaxChars": promptMaxChars,
				"maxImages":      maxImages,
				"maxImageBytes":  maxImageBytes,
				"maskSupported":  false,
			},
			"size": map[string]any{
				"parameter":   sizeParam,
				"values":      ratios,
				"default":     defaultRatio,
				"allowCustom": false,
			},
			"resolution": map[string]any{
				"supported": resSupported,
				"values":    resValues,
				"default":   defaultRes,
			},
			"quality": map[string]any{
				"supported": qualSupported,
				"values":    qualValues,
				"default":   defaultQual,
			},
			"transparentBackground": map[string]any{
				"supported": tbSupported,
				"default":   false,
			},
			"responseFormat": map[string]any{"supported": false},
			"outputFormat":   outFmtLegacy,
			"maxOutputs":     maxOutputs,
		},
	}
}

func buildAIGCVideoCapabilityConfig(modelKey, desc, routeConstraint string, tierResolutions []string, refBilling bool) map[string]any {
	_ = refBilling
	lower := strings.ToLower(modelKey)

	ratios7 := []string{"adaptive", "21:9", "16:9", "4:3", "1:1", "3:4", "9:16"}
	ratios6 := []string{"21:9", "16:9", "4:3", "1:1", "3:4", "9:16"}
	ratios9 := []string{"adaptive", "21:9", "16:9", "3:2", "4:3", "1:1", "3:4", "2:3", "9:16"}
	ratios2 := []string{"16:9", "9:16"}

	minSec, maxSec, defaultSec := 4, 30, 5
	minImages := 0
	var durationEnum []int
	ratios := ratios7
	defaultRatio := "adaptive"
	resolutions := []string{"720p", "1080p"}
	defaultRes := "720p"
	maxImages, maxVideos, maxAudios := 10, 5, 5
	maxTotalVidDur, maxTotalAudDur := 30, 30
	promptMaxChars := 15000
	genAudioSupported, genAudioDefault := true, true
	watermarkSupported := false
	ops := []string{"text_to_video", "image_to_video", "reference_to_video"}
	defaultOp := "text_to_video"
	var combinations []map[string]any

	switch {
	case strings.HasPrefix(lower, "topaz-"):
		minSec, maxSec, defaultSec = 1, 120, 5
		ratios, defaultRatio = []string{}, ""
		resolutions, defaultRes = []string{"1080p", "4k"}, "1080p"
		maxImages, maxVideos, maxAudios = 0, 1, 0
		maxTotalVidDur, maxTotalAudDur = 120, 0
		genAudioSupported, genAudioDefault = false, false
		ops, defaultOp = []string{"reference_to_video"}, "reference_to_video"
	case strings.HasPrefix(lower, "veo3.1-lite-hd"):
		durationEnum, defaultSec = []int{8}, 8
		ratios, defaultRatio = ratios2, "16:9"
		resolutions, defaultRes = []string{"1080p"}, "1080p"
		maxImages, maxVideos, maxAudios = 3, 0, 0
		maxTotalVidDur, maxTotalAudDur = 0, 0
		promptMaxChars = 8000
		genAudioSupported, genAudioDefault = false, false
		ops = []string{"text_to_video", "image_to_video"}
	case strings.HasPrefix(lower, "veo3.1-lite"):
		durationEnum, defaultSec = []int{8}, 8
		ratios, defaultRatio = ratios2, "16:9"
		resolutions, defaultRes = []string{"720p"}, "720p"
		maxImages, maxVideos, maxAudios = 3, 0, 0
		maxTotalVidDur, maxTotalAudDur = 0, 0
		promptMaxChars = 8000
		genAudioSupported, genAudioDefault = false, false
		ops = []string{"text_to_video", "image_to_video"}
	case lower == "gemini omni flash":
		durationEnum, defaultSec = []int{10}, 10
		ratios, defaultRatio = ratios2, "16:9"
		resolutions, defaultRes = []string{"720p"}, "720p"
		maxImages, maxVideos, maxAudios = 6, 0, 0
		maxTotalVidDur, maxTotalAudDur = 0, 0
		genAudioSupported, genAudioDefault = false, false
		ops = []string{"text_to_video", "image_to_video"}
	case lower == "gemini omni 1.2 flash":
		durationEnum, defaultSec = []int{10, 15}, 10
		ratios, defaultRatio = ratios2, "16:9"
		resolutions, defaultRes = []string{"720p"}, "720p"
		maxImages, maxVideos, maxAudios = 6, 0, 0
		maxTotalVidDur, maxTotalAudDur = 0, 0
		genAudioSupported, genAudioDefault = false, false
		ops = []string{"text_to_video", "reference_to_video"}
	case strings.HasPrefix(lower, "gemini omni"):
		minSec, maxSec, defaultSec = 3, 15, 5
		ratios, defaultRatio = ratios2, "16:9"
		resolutions, defaultRes = []string{"720p", "1080p"}, "720p"
		maxImages, maxVideos, maxAudios = 6, 0, 0
		maxTotalVidDur, maxTotalAudDur = 0, 0
		ops = []string{"text_to_video", "image_to_video"}
	case strings.HasPrefix(lower, "vidu-q4"):
		minSec, maxSec, defaultSec = 2, 16, 5
		ratios, defaultRatio = ratios6, "16:9"
		resolutions, defaultRes = []string{"720p", "1080p"}, "720p"
		maxImages, maxVideos, maxAudios = 10, 0, 3
		maxTotalVidDur, maxTotalAudDur = 0, 15
	case strings.HasPrefix(lower, "happywan"):
		minSec, maxSec, defaultSec = 4, 45, 5
		if lower == "happywan or" {
			ratios, defaultRatio = ratios6, "16:9"
		} else {
			ratios, defaultRatio = ratios7, "adaptive"
		}
		resolutions, defaultRes = []string{"480p", "720p", "1080p"}, "720p"
		maxImages, maxVideos, maxAudios = 50, 10, 10
		maxTotalVidDur, maxTotalAudDur = 45, 45
		promptMaxChars = 25000
		watermarkSupported = lower != "happywan or"
		if lower == "happywan-deal" {
			maxSec = 40
			resolutions = []string{"480p", "720p"}
			secs480 := make([]int, 0, 37)
			for s := 4; s <= 40; s++ {
				secs480 = append(secs480, s)
			}
			secs720 := make([]int, 0, 17)
			for s := 4; s <= 20; s++ {
				secs720 = append(secs720, s)
			}
			combinations = []map[string]any{
				{"resolutions": []string{"480p"}, "seconds": secs480, "maxImages": 50, "maxVideos": 10, "maxAudios": 10, "allowsMute": true},
				{"resolutions": []string{"720p"}, "seconds": secs720, "maxImages": 50, "maxVideos": 10, "maxAudios": 10, "allowsMute": true},
			}
		}
	case strings.HasPrefix(lower, "wan3.0"):
		minSec, maxSec, defaultSec = 2, 30, 5
		ratios, defaultRatio = ratios7, "adaptive"
		resolutions, defaultRes = []string{"480p", "720p", "1080p"}, "720p"
		maxImages, maxVideos, maxAudios = 10, 5, 5
		maxTotalVidDur, maxTotalAudDur = 15, 15
		promptMaxChars = 20000
		if lower == "wan3.0-video-prime" {
			genAudioSupported, genAudioDefault = false, false
			watermarkSupported = false
		} else {
			watermarkSupported = true
		}
	case strings.HasPrefix(lower, "kling-4.5") || strings.HasPrefix(lower, "kling-4-5") || strings.HasPrefix(lower, "kling4.5"):
		minSec, maxSec, defaultSec = 4, 45, 5
		ratios, defaultRatio = ratios6, "16:9"
		resolutions, defaultRes = []string{"480p", "1080p"}, "1080p"
		maxImages, maxVideos, maxAudios = 2, 0, 0
		maxTotalVidDur, maxTotalAudDur = 0, 0
		promptMaxChars = 22000
		ops = []string{"text_to_video", "image_to_video"}
		if lower == "kling4.5-deal" {
			maxSec = 29
			resolutions, defaultRes = []string{"480p"}, "480p"
		}
	case strings.HasPrefix(lower, "kling-4.0"):
		minSec, maxSec, defaultSec = 3, 30, 5
		if strings.Contains(lower, "flash") {
			maxSec = 20
			maxTotalVidDur = 20
			resolutions, defaultRes = []string{"720p"}, "720p"
		} else {
			maxTotalVidDur = 30
			resolutions, defaultRes = []string{"720p", "1080p"}, "720p"
		}
		ratios, defaultRatio = ratios7, "adaptive"
		maxImages, maxVideos, maxAudios = 10, 5, 0
		maxTotalAudDur = 0
		promptMaxChars = 25000
		watermarkSupported = true
	case strings.HasPrefix(lower, "minimax-h3-") || lower == "minimax h3":
		minSec, maxSec, defaultSec = 4, 15, 5
		ratios, defaultRatio = ratios6, "16:9"
		resolutions, defaultRes = []string{"480p", "768p"}, "768p"
		maxImages, maxVideos, maxAudios = 9, 0, 3
		maxTotalVidDur, maxTotalAudDur = 0, 15
		genAudioSupported, genAudioDefault = false, false
		if lower == "minimax-h3-fast" {
			minImages = 1
			ops, defaultOp = []string{"reference_to_video"}, "reference_to_video"
		} else if lower == "minimax h3" {
			ops = []string{"text_to_video", "reference_to_video"}
		}
	case strings.HasPrefix(lower, "minimax-h3"):
		minSec, maxSec, defaultSec = 4, 30, 5
		ratios, defaultRatio = ratios7, "adaptive"
		resolutions, defaultRes = []string{"768p", "1080p", "2k", "4k"}, "768p"
		if strings.Contains(lower, "max") {
			resolutions = []string{"480p", "768p", "1080p", "2k", "4k"}
		}
		// kemei-video bills extra_images = max(0, images.length - 5) on MiniMax-H3 / MiniMax-H3-Max.
		maxImages, maxVideos, maxAudios = 5, 3, 3
		maxTotalVidDur, maxTotalAudDur = 15, 15
	case strings.HasPrefix(lower, "pixverse-v7"):
		minSec, maxSec, defaultSec = 4, 60, 5
		ratios, defaultRatio = ratios6, "16:9"
		resolutions, defaultRes = []string{"480p", "720p", "1080p", "2k"}, "720p"
		maxImages, maxVideos, maxAudios = 30, 5, 5
		maxTotalVidDur, maxTotalAudDur = 30, 30
		promptMaxChars = 20000
		ops = []string{"text_to_video", "reference_to_video"}
	case strings.HasPrefix(lower, "magi-2"):
		minSec, maxSec, defaultSec = 4, 28, 5
		ratios, defaultRatio = ratios6, "16:9"
		resolutions, defaultRes = []string{"1080p"}, "1080p"
		maxImages, maxVideos, maxAudios = 10, 3, 3
		maxTotalVidDur, maxTotalAudDur = 30, 30
		promptMaxChars = 15000
		ops = []string{"text_to_video", "reference_to_video"}
	case lower == "muse-video":
		durationEnum, defaultSec = []int{10, 20, 30, 40, 50, 60}, 10
		ratios, defaultRatio = []string{"16:9", "1:1", "3:4", "4:3", "9:16"}, "16:9"
		resolutions, defaultRes = []string{"720p"}, "720p"
		maxImages, maxVideos, maxAudios = 20, 0, 0
		maxTotalVidDur, maxTotalAudDur = 0, 0
		promptMaxChars = 10000
		genAudioSupported, genAudioDefault = false, false
	case lower == "muse-video 2.0":
		durationEnum, defaultSec = []int{5, 10, 15, 20, 30, 40, 50, 60}, 5
		ratios, defaultRatio = ratios6, "16:9"
		resolutions, defaultRes = []string{"720p"}, "720p"
		maxImages, maxVideos, maxAudios = 20, 5, 5
		maxTotalVidDur, maxTotalAudDur = 30, 30
		promptMaxChars = 10000
		genAudioSupported, genAudioDefault = false, false
	case lower == "muse-2.0":
		minSec, maxSec, defaultSec = 4, 15, 5
		ratios, defaultRatio = ratios6, "16:9"
		resolutions, defaultRes = []string{"720p"}, "720p"
		maxImages, maxVideos, maxAudios = 20, 5, 0
		maxTotalVidDur, maxTotalAudDur = 30, 0
		promptMaxChars = 10000
		genAudioSupported, genAudioDefault = false, false
	case strings.HasPrefix(lower, "muse-"):
		minSec, maxSec, defaultSec = 4, 30, 5
		ratios, defaultRatio = ratios6, "16:9"
		resolutions, defaultRes = []string{"720p"}, "720p"
		maxImages, maxVideos, maxAudios = 20, 5, 5
		maxTotalVidDur, maxTotalAudDur = 30, 30
		promptMaxChars = 10000
		genAudioSupported, genAudioDefault = false, false
	case strings.Contains(lower, "seedance-2-0") || strings.Contains(lower, "seedance-2.0") || strings.Contains(lower, "seedance2.0"):
		minSec, maxSec, defaultSec = 4, 15, 5
		ratios, defaultRatio = ratios7, "adaptive"
		if strings.Contains(lower, "fast") || strings.Contains(lower, "mini") {
			resolutions = []string{"480p", "720p"}
		} else {
			resolutions = []string{"480p", "720p", "1080p", "4k"}
		}
		maxImages, maxVideos, maxAudios = 9, 3, 3
		maxTotalVidDur, maxTotalAudDur = 15, 15
		watermarkSupported = true
	case strings.Contains(lower, "seedance-2-5") || strings.Contains(lower, "seedance-2.5") || strings.Contains(lower, "seedance2.5") ||
		strings.Contains(lower, "seedance-2-6") || strings.Contains(lower, "seedance-2.6") || strings.Contains(lower, "seedance2.6"):
		minSec, maxSec, defaultSec = 4, 30, 5
		ratios, defaultRatio = ratios7, "adaptive"
		if strings.Contains(lower, "flash") {
			maxImages, maxVideos, maxAudios = 10, 5, 5
			if strings.Contains(lower, "2-6") || strings.Contains(lower, "2.6") {
				resolutions = []string{"480p", "720p", "1080p"}
			} else {
				resolutions = []string{"480p", "720p"}
			}
		} else {
			maxImages, maxVideos, maxAudios = 30, 10, 10
			if lower == "seedance-2.5" || lower == "seedance-2.6" || lower == "seedance2.5-yx-ml" || lower == "seedance2.6-sss" {
				resolutions = []string{"720p"}
			} else if strings.Contains(lower, "2-6") || strings.Contains(lower, "2.6") {
				resolutions = []string{"720p", "1080p", "4k"}
			} else {
				resolutions = []string{"480p", "720p", "1080p", "4k"}
			}
		}
		maxTotalVidDur, maxTotalAudDur = 30, 30
		ops = []string{"text_to_video", "image_to_video", "reference_to_video", "audio_to_video"}
		if lower == "doubao-seedance-2-6-261215" || lower == "doubao-seedance-2-6-flash-261215" {
			watermarkSupported = true
			genAudioSupported, genAudioDefault = true, true
		} else if lower == "seedance-2.6 jm" || lower == "seedance-2.6-flash jm" {
			ratios, defaultRatio = ratios6, "16:9"
			genAudioSupported, genAudioDefault = false, false
			watermarkSupported = false
		} else if lower == "seedance-2.6 special" {
			minSec, maxSec, defaultSec = 10, 30, 10
			genAudioSupported, genAudioDefault = false, false
			watermarkSupported = false
			ops = []string{"text_to_video", "reference_to_video", "audio_to_video"}
		} else if lower == "seedance-2.6-flash-w" || lower == "seedance-2.6-flash or-t" || lower == "seedance-2.5-flash single" {
			ops = []string{"text_to_video", "reference_to_video", "audio_to_video"}
			if lower == "seedance-2.6-flash or-t" || lower == "seedance-2.5-flash single" {
				ratios, defaultRatio = ratios6, "16:9"
				genAudioSupported, genAudioDefault = false, false
			}
		} else if lower == "seedance-2.0-fast or-t" {
			ratios, defaultRatio = ratios6, "16:9"
			genAudioSupported, genAudioDefault = false, false
			ops = []string{"text_to_video", "reference_to_video", "audio_to_video"}
		}
	}

	if lower == "minimax-h3" || lower == "minimax-h3-max" {
		// kemei-video charges extra_images surcharge above 5 reference images.
		maxImages = 5
	}
	// Overlay explicit duration ranges and ref counts from API description
	if len(durationEnum) == 0 {
		if m := reDurationRange.FindStringSubmatch(desc); len(m) == 3 {
			lo, err1 := strconv.Atoi(m[1])
			hi, err2 := strconv.Atoi(m[2])
			if err1 == nil && err2 == nil && lo >= 1 && hi >= lo && hi <= 120 {
				minSec, maxSec = lo, hi
			}
		}
	}
	if m := reMaxImagesDesc.FindStringSubmatch(desc); len(m) == 3 {
		raw := m[1]
		if raw == "" {
			raw = m[2]
		}
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 && n <= 50 {
			maxImages = n
		}
	}
	if m := reMaxVideosDesc2.FindStringSubmatch(desc); len(m) == 3 {
		raw := m[1]
		if raw == "" {
			raw = m[2]
		}
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 && n <= 10 {
			maxVideos = n
		}
	}
	if m := reMaxAudiosDesc.FindStringSubmatch(desc); len(m) == 3 {
		raw := m[1]
		if raw == "" {
			raw = m[2]
		}
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 && n <= 10 {
			maxAudios = n
		}
	}

	// Apply route_constraint accurately (text_video ONLY disables reference videos!)
	switch routeConstraint {
	case "text_video":
		maxVideos = 0
		maxTotalVidDur = 0
	case "min_five_seconds":
		if minSec < 5 {
			minSec = 5
		}
	case "long_video":
		if minSec < 10 {
			minSec = 10
		}
		if maxSec < 30 {
			maxSec = 30
		}
	}
	if strings.Contains(desc, "不支持首尾帧") {
		ops = slices.DeleteFunc(slices.Clone(ops), func(op string) bool { return op == "image_to_video" })
	}
	if strings.Contains(desc, "不支持参考视频") {
		maxVideos = 0
		maxTotalVidDur = 0
	}
	if maxImages == 0 && maxVideos == 0 && maxAudios == 0 {
		ops = []string{"text_to_video"}
	} else if maxAudios == 0 {
		ops = slices.DeleteFunc(slices.Clone(ops), func(op string) bool { return op == "audio_to_video" })
	}
	if len(ops) == 0 {
		ops = []string{"text_to_video"}
	}
	if !slices.Contains(ops, defaultOp) {
		defaultOp = ops[0]
	}

	// CRITICAL: If priceTiers specify resolutions, video.resolutions MUST match them so every tier validates!
	if len(tierResolutions) > 0 {
		resolutions = ensureVideoResolutions(tierResolutions)
	} else {
		resolutions = ensureVideoResolutions(resolutions)
	}
	if !slices.Contains(resolutions, defaultRes) {
		if slices.Contains(resolutions, "720p") {
			defaultRes = "720p"
		} else {
			defaultRes = resolutions[0]
		}
	}

	durationCfg := map[string]any{}
	if len(durationEnum) > 0 {
		durationCfg = map[string]any{
			"selection": "enum",
			"values":    durationEnum,
			"default":   defaultSec,
		}
	} else {
		if defaultSec < minSec {
			defaultSec = minSec
		}
		if defaultSec > maxSec {
			defaultSec = maxSec
		}
		durationCfg = map[string]any{
			"selection": "range",
			"min":       minSec,
			"max":       maxSec,
			"step":      1,
			"default":   defaultSec,
		}
	}

	_ = ratios9
	refs := map[string]any{
		"promptMaxChars": promptMaxChars,
		"minImages":      minImages,
		"maxImages":      maxImages,
		"maxImageBytes":  30 * 1024 * 1024,
		"maxVideos":      maxVideos,
		"maxVideoBytes":  200 * 1024 * 1024,
		"maxAudios":      maxAudios,
		"maxAudioBytes":  15 * 1024 * 1024,
	}
	if maxVideos > 0 && maxTotalVidDur > 0 {
		refs["maxTotalVideoDurationSeconds"] = maxTotalVidDur
	}
	if maxAudios > 0 && maxTotalAudDur > 0 {
		refs["maxTotalAudioDurationSeconds"] = maxTotalAudDur
	}

	videoCfg := map[string]any{
		"references":        refs,
		"duration":          durationCfg,
		"ratios":            ratios,
		"defaultRatio":      defaultRatio,
		"resolutions":       resolutions,
		"defaultResolution": defaultRes,
		"generateAudio":     map[string]any{"supported": genAudioSupported, "default": genAudioDefault},
		"watermark":         map[string]any{"supported": watermarkSupported, "default": false},
		"operations":        ops,
		"defaultOperation":  defaultOp,
	}
	if len(combinations) > 0 {
		videoCfg["combinations"] = combinations
	}
	return map[string]any{
		"version": 1,
		"video":   videoCfg,
	}
}

func buildAIGCAudioCapabilityConfig(modelKey, protocol, desc string) map[string]any {
	_ = desc
	lower := strings.ToLower(modelKey)
	formats := []string{"mp3", "wav", "ogg_opus", "pcm"}
	if protocol == "moulimouli-music" {
		return map[string]any{
			"version": 1,
			"audio": map[string]any{
				"promptMaxChars":       5000,
				"instructionsMaxChars": 2000,
				"options": map[string]any{
					"audioFormat": map[string]any{
						"values": []string{"mp3", "wav"},
					},
				},
			},
		}
	}
	if protocol != "moulimouli-tts" && (strings.Contains(lower, "1.5") || strings.Contains(lower, "1-5")) {
		formats = []string{"mp3", "wav", "ogg_opus"}
	} else if protocol == "moulimouli-tts" && strings.HasPrefix(lower, "minimax-speech") {
		formats = []string{"mp3", "wav", "flac"}
	}
	return map[string]any{
		"version": 1,
		"audio": map[string]any{
			"promptMaxChars":       10000,
			"instructionsMaxChars": 500,
			"options": map[string]any{
				"audioFormat": map[string]any{
					"values": formats,
				},
				"audioSpeed": map[string]any{
					"min":  0.5,
					"max":  2.0,
					"step": 0.1,
				},
				"audioVoice": map[string]any{
					"values": []string{"*"},
				},
				"audioInstructions": map[string]any{
					"values": []string{"*"},
				},
			},
		},
	}
}

func buildAIGC3DPriceTiers(modelKey string, exprMains []string, item model.Pricing, rate float64) (string, []ClientV1AIGCPriceTier) {
	lower := strings.ToLower(strings.TrimSpace(modelKey))
	defaultPoints := 70.0
	if strings.Contains(lower, "tripo3d-p2") {
		defaultPoints = 130.0
	}
	var bestMC int64
	for _, exprMain := range exprMains {
		for _, b := range parseAIGCExprBranches(exprMain) {
			coeffs := map[string]float64{}
			extractLinearCoeffs(b.value, coeffs)
			var usd float64
			switch {
			case coeffs["u:points"] > 0:
				usd = coeffs["u:points"] * defaultPoints
			case coeffs["u:count"] > 0:
				usd = coeffs["u:count"]
			case coeffs["fixed"] > 0:
				usd = coeffs["fixed"]
			}
			if mc := aigcUSDToMicrocredits(usd, rate); mc > bestMC {
				bestMC = mc
			}
		}
	}
	if bestMC <= 0 && item.ModelPrice > 0 {
		bestMC = aigcUSDToMicrocredits(item.ModelPrice, rate)
	}
	if bestMC <= 0 {
		return "fixed_request", nil
	}
	return "fixed_request", []ClientV1AIGCPriceTier{{
		Selector:              map[string]string{},
		Resolution:            "*",
		ProviderModelKey:      modelKey,
		BillingMode:           "fixed_request",
		UnitPriceMicrocredits: bestMC,
	}}
}

func buildAIGC3DCapabilityConfig(modelKey, desc string) map[string]any {
	_ = desc
	lower := strings.ToLower(strings.TrimSpace(modelKey))
	cfg := map[string]any{
		"imageOnly":               false,
		"promptSupported":         true,
		"imageMin":                0,
		"imageMax":                4,
		"supportsTexture":         true,
		"supportsPbr":             true,
		"supportsQuad":            false,
		"supportsGeometryQuality": false,
		"supportsFaceLimit":       true,
		"maxFaceLimit":            50000,
		"outputFormats":           []string{"glb"},
	}
	switch {
	case strings.Contains(lower, "trellis"):
		cfg["imageOnly"] = true
		cfg["promptSupported"] = false
		cfg["imageMin"] = 1
		cfg["imageMax"] = 1
		cfg["supportsTexture"] = false
		cfg["supportsPbr"] = false
		cfg["supportsFaceLimit"] = false
		cfg["maxFaceLimit"] = 0
	case strings.Contains(lower, "tripo3d-p2"):
		cfg["supportsQuad"] = true
		cfg["maxFaceLimit"] = 50000
	case strings.Contains(lower, "tripo3d-v3.1"):
		cfg["supportsQuad"] = true
		cfg["supportsGeometryQuality"] = true
		cfg["maxFaceLimit"] = 2000000
	}
	return map[string]any{
		"version": 1,
		"threeD":  cfg,
	}
}
