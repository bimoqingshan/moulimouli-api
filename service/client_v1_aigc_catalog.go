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
	CatalogVersion  string                 `json:"catalogVersion"`
	GeneratedAt     string                 `json:"generatedAt"`
	USDExchangeRate float64                `json:"usdExchangeRate"`
	Models          []ClientV1AIGCModelDTO `json:"models"`
}

type ClientV1AIGCModelTag struct {
	Text  string `json:"text"`
	Color string `json:"color"`
}

type ClientV1AIGCTokenPriceRule struct {
	Enabled                          bool  `json:"enabled"`
	Weekdays                         []int `json:"weekdays"`
	Start                            string `json:"start"`
	End                              string `json:"end"`
	MinInputTokens                   int64 `json:"minInputTokens"`
	MaxInputTokens                   int64 `json:"maxInputTokens"`
	InputTokenPriceMicrocredits      int64 `json:"inputTokenPriceMicrocredits"`
	OutputTokenPriceMicrocredits     int64 `json:"outputTokenPriceMicrocredits"`
	CachedTokenPriceMicrocredits     int64 `json:"cachedTokenPriceMicrocredits"`
	CacheWriteTokenPriceMicrocredits int64 `json:"cacheWriteTokenPriceMicrocredits"`
}

type ClientV1AIGCPriceTier struct {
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
	items := model.GetPricing()
	models := make([]ClientV1AIGCModelDTO, 0, len(items))
	for _, item := range items {
		dto, ok := convertPricingItemToAIGC(item, vendors[item.VendorID], rate)
		if !ok {
			continue
		}
		models = append(models, dto)
	}
	sort.Slice(models, func(i, j int) bool {
		if models[i].Capability != models[j].Capability {
			return models[i].Capability < models[j].Capability
		}
		if models[i].DisplayName != models[j].DisplayName {
			return models[i].DisplayName < models[j].DisplayName
		}
		if models[i].SortOrder != models[j].SortOrder {
			return models[i].SortOrder < models[j].SortOrder
		}
		return models[i].ModelKey < models[j].ModelKey
	})

	versionPayload, err := common.Marshal(struct {
		USDExchangeRate float64                `json:"usdExchangeRate"`
		Models          []ClientV1AIGCModelDTO `json:"models"`
	}{
		USDExchangeRate: rate,
		Models:          models,
	})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(versionPayload)
	return &ClientV1AIGCCatalog{
		CatalogVersion:  hex.EncodeToString(sum[:16]),
		GeneratedAt:     time.Now().UTC().Format(time.RFC3339),
		USDExchangeRate: rate,
		Models:          models,
	}, nil
}

func aigcUSDToMicrocredits(usd, exchangeRate float64) int64 {
	if usd <= 0 || math.IsNaN(usd) || math.IsInf(usd, 0) {
		return 0
	}
	return int64(math.Round(usd * exchangeRate * aigcMicrocreditsPerUnit))
}

func resolveEffectiveAIGCExpr(item model.Pricing) string {
	if expr := strings.TrimSpace(item.BillingExpr); expr != "" {
		return expr
	}
	for _, route := range item.ChannelRoutes {
		if route.Group == "default" && strings.TrimSpace(route.BillingExpr) != "" {
			return strings.TrimSpace(route.BillingExpr)
		}
	}
	for _, route := range item.ChannelRoutes {
		if strings.TrimSpace(route.BillingExpr) != "" {
			return strings.TrimSpace(route.BillingExpr)
		}
	}
	return ""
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
	case has(constant.EndpointTypeOpenAIAudio) || strings.Contains(tagsLower, "audio"):
		if strings.Contains(lowerName, "tts") || (strings.Contains(expr, `tier("characters"`) && !strings.Contains(expr, `u(`)) {
			return "audio", "moulimouli-tts", true
		}
		return "audio", "moulimouli-audio", true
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

func convertPricingItemToAIGC(item model.Pricing, vendorName string, exchangeRate float64) (ClientV1AIGCModelDTO, bool) {
	modelKey := strings.TrimSpace(item.ModelName)
	if modelKey == "" {
		return ClientV1AIGCModelDTO{}, false
	}
	expr := resolveEffectiveAIGCExpr(item)
	capability, protocol, ok := detectAIGCCapability(item, expr)
	if !ok {
		return ClientV1AIGCModelDTO{}, false
	}
	// Strip request-level suffix after ||| so AST parsing sees only the pricing tree.
	exprMain := expr
	if before, _, found := strings.Cut(expr, "|||"); found {
		exprMain = strings.TrimSpace(before)
	}

	dto := ClientV1AIGCModelDTO{
		ModelKey:         modelKey,
		ProviderModelKey: modelKey,
		DisplayName:      deriveAIGCDisplayName(capability, modelKey, item.RouteRoot, vendorName),
		ChannelLabel:     modelKey,
		Description:      truncateRunesAIGC(strings.TrimSpace(item.Description), 500),
		Icon:             deriveAIGCIcon(item.Icon, modelKey, vendorName),
		Tags:             convertAIGCTags(item.Tags),
		SortOrder:        item.RouteOrder,
		Capability:       capability,
		Protocol:         protocol,
		PriceCurrency:    "credits",
		SourceExpr:       expr,
	}

	schemaRes := aigcSchemaResolutions(item)
	switch capability {
	case "text":
		dto.BillingMode = "token"
		dto.PriceTiers = buildAIGCTextPriceTiers(modelKey, exprMain, item, exchangeRate)
		dto.CapabilityConfig = buildAIGCTextCapabilityConfig(modelKey, item.Description)
	case "image":
		dto.BillingMode = "fixed_request"
		tiers, resolutions := buildAIGCImagePriceTiers(modelKey, exprMain, item, schemaRes, exchangeRate)
		dto.PriceTiers = tiers
		dto.CapabilityConfig = buildAIGCImageCapabilityConfig(modelKey, item.Description, resolutions)
	case "video":
		billingMode, refBilling, tiers, resolutions := buildAIGCVideoPriceTiers(modelKey, exprMain, item, schemaRes, exchangeRate)
		dto.BillingMode = billingMode
		dto.ReferenceVideoBilling = refBilling
		dto.PriceTiers = tiers
		dto.CapabilityConfig = buildAIGCVideoCapabilityConfig(modelKey, item.Description, item.RouteConstraint, resolutions, refBilling)
	case "audio":
		billingMode, tiers := buildAIGCAudioPriceTiers(modelKey, protocol, exprMain, item, exchangeRate)
		dto.BillingMode = billingMode
		dto.PriceTiers = tiers
		dto.CapabilityConfig = buildAIGCAudioCapabilityConfig(modelKey, protocol, item.Description)
	}
	if len(dto.PriceTiers) == 0 {
		return ClientV1AIGCModelDTO{}, false
	}
	return dto, true
}

func truncateRunesAIGC(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

func convertAIGCTags(raw string) []ClientV1AIGCModelTag {
	if strings.TrimSpace(raw) == "" {
		return []ClientV1AIGCModelTag{}
	}
	colorCycle := []string{"blue", "green", "violet", "amber"}
	out := make([]ClientV1AIGCModelTag, 0, 4)
	for i, part := range strings.Split(raw, ",") {
		tag := strings.TrimSpace(part)
		if tag == "" || len([]rune(tag)) > 16 {
			continue
		}
		out = append(out, ClientV1AIGCModelTag{Text: tag, Color: colorCycle[i%len(colorCycle)]})
		if len(out) >= 4 {
			break
		}
	}
	return out
}

func deriveAIGCIcon(rawIcon, modelKey, vendorName string) string {
	icon := strings.TrimSpace(rawIcon)
	if icon != "" {
		return icon
	}
	lower := strings.ToLower(modelKey + " " + vendorName)
	switch {
	case strings.Contains(lower, "claude") || strings.Contains(lower, "anthropic"):
		return "Claude"
	case strings.Contains(lower, "gpt") || strings.Contains(lower, "openai"):
		return "OpenAI"
	case strings.Contains(lower, "gemini") || strings.Contains(lower, "veo") || strings.Contains(lower, "banana") || strings.Contains(lower, "google"):
		return "Gemini"
	case strings.Contains(lower, "deepseek"):
		return "DeepSeek"
	case strings.Contains(lower, "seedream") || strings.Contains(lower, "seedance") || strings.Contains(lower, "seed-audio") || strings.Contains(lower, "seed-tts") || strings.Contains(lower, "doubao"):
		return "Doubao"
	case strings.Contains(lower, "qwen"):
		return "Qwen"
	case strings.Contains(lower, "wan"):
		return "Wan"
	case strings.Contains(lower, "kling"):
		return "Kling"
	case strings.Contains(lower, "minimax"):
		return "Minimax"
	case strings.Contains(lower, "kimi") || strings.Contains(lower, "moonshot"):
		return "Moonshot"
	case strings.Contains(lower, "glm") || strings.Contains(lower, "zhipu"):
		return "Zhipu"
	case strings.Contains(lower, "midjourney") || strings.Contains(lower, "mj-"):
		return "Midjourney"
	case strings.Contains(lower, "grok") || strings.Contains(lower, "xai"):
		return "Grok"
	case strings.Contains(lower, "pixverse"):
		return "PixVerse"
	case strings.Contains(lower, "vidu"):
		return "Vidu"
	case strings.Contains(lower, "hy"):
		return "Tencent"
	default:
		return "OpenAI"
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
		case strings.Contains(key, "seedance-2-6-flash") || strings.Contains(key, "seedance-2.6-flash") || strings.Contains(key, "seedance2.6-flash"):
			return "Seedance 2.6 Flash"
		case strings.Contains(key, "seedance-2-6") || strings.Contains(key, "seedance-2.6") || strings.Contains(key, "seedance2.6"):
			return "Seedance 2.6"
		case strings.Contains(key, "seedance-2-5-flash") || strings.Contains(key, "seedance-2.5-flash") || strings.Contains(key, "seedance2.5-flash"):
			return "Seedance 2.5 Flash"
		case strings.Contains(key, "seedance-2-5") || strings.Contains(key, "seedance-2.5") || strings.Contains(key, "seedance2.5"):
			return "Seedance 2.5"
		case strings.Contains(key, "seedance-2-0-fast") || strings.Contains(key, "seedance-2.0-fast") || strings.Contains(key, "seedance2.0-fast"):
			return "Seedance 2.0 Fast"
		case strings.Contains(key, "seedance-2-0-mini") || strings.Contains(key, "seedance-2.0-mini") || strings.Contains(key, "seedance2.0-mini"):
			return "Seedance 2.0 Mini"
		case strings.Contains(key, "seedance"):
			return "Seedance 2.0"
		case strings.Contains(key, "artsdance"):
			return "ArtsDance"
		case strings.Contains(key, "qqdance"):
			return "QQDance"
		case strings.Contains(key, "wan3.0-video-prime"):
			return "Wan 3.0 Prime"
		case strings.Contains(key, "wan"):
			return "Wan 3.0"
		case strings.Contains(key, "happywan"):
			return "HappyWan"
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
		case strings.Contains(key, "veo"):
			return "Veo"
		case strings.Contains(key, "gemini"):
			return "Gemini Video"
		case strings.Contains(key, "muse"):
			return "Muse Video"
		case strings.Contains(key, "topaz"):
			return "Topaz Video"
		}
	case "image":
		switch {
		case strings.Contains(key, "seedream-5-5") || strings.Contains(key, "seedream-5.5"):
			return "Seedream 5.5"
		case strings.Contains(key, "seedream-5-0-pro") || strings.Contains(key, "seedream-5.0-pro"):
			return "Seedream 5.0 Pro"
		case strings.Contains(key, "seedream-5-0-flash") || strings.Contains(key, "seedream-5.0-flash"):
			return "Seedream 5.0 Flash"
		case strings.Contains(key, "seedream"):
			return "Seedream"
		case strings.Contains(key, "banana-3") || strings.Contains(key, "banana3"):
			return "Nano Banana 3"
		case strings.Contains(key, "banana-2.1"):
			return "Nano Banana 2.1"
		case strings.Contains(key, "banana-pro"):
			return "Nano Banana Pro"
		case strings.Contains(key, "banana"):
			return "Nano Banana 2"
		case strings.Contains(key, "gpt-image-2.6") || strings.Contains(key, "image2.6"):
			return "GPT Image 2.6"
		case strings.Contains(key, "gpt-image-2.5") || strings.Contains(key, "image2.5"):
			return "GPT Image 2.5"
		case strings.Contains(key, "gpt-image"):
			return "GPT Image 2"
		case strings.Contains(key, "midjourney") || strings.HasPrefix(key, "mj-"):
			return "Midjourney"
		case strings.Contains(key, "grok"):
			return "Grok Image"
		case strings.Contains(key, "krea"):
			return "Krea Image"
		case strings.Contains(key, "muse"):
			return "Muse Image"
		case strings.Contains(key, "gemini"):
			return "Gemini Image"
		case strings.Contains(key, "qwen"):
			return "Qwen Image"
		case strings.Contains(key, "hy-image"):
			return "Hunyuan Image"
		}
	case "audio":
		if strings.Contains(key, "tts") {
			return "Seed TTS"
		}
		if strings.Contains(key, "seed-audio") {
			return "Seed Audio"
		}
		return "Audio"
	case "text":
		switch {
		case strings.Contains(key, "claude"):
			return "Claude"
		case strings.Contains(key, "gpt"):
			return "GPT"
		case strings.Contains(key, "gemini"):
			return "Gemini"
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
		return strings.TrimSpace(vendorName)
	}
	return modelKey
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
	return "", 0, false
}

func parseCondInfo(conds []ast.Node) (
	resolutions []string,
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

func normalizeAIGCRes(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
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
	case "4k", "2160p", "4096x4096", "3840x2160", "2160x3840":
		return "4k"
	case "8k", "8192x8192":
		return "8k"
	default:
		return ""
	}
}

func aigcSchemaResolutions(item model.Pricing) []string {
	if item.BillingUsageSchema == nil {
		return nil
	}
	field, ok := item.BillingUsageSchema["resolution"]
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

func buildAIGCTextPriceTiers(modelKey, exprMain string, item model.Pricing, rate float64) []ClientV1AIGCPriceTier {
	branches := parseAIGCExprBranches(exprMain)
	if len(branches) == 0 {
		inUSD := item.ModelRatio * 2
		outUSD := inUSD * max(item.CompletionRatio, 1)
		crUSD := inUSD
		if item.CacheRatio != nil {
			crUSD = inUSD * *item.CacheRatio
		}
		return []ClientV1AIGCPriceTier{{
			Selector:                     map[string]string{},
			Resolution:                   "*",
			ProviderModelKey:             modelKey,
			BillingMode:                  "token",
			InputTokenPriceMicrocredits:  aigcUSDToMicrocredits(inUSD, rate),
			OutputTokenPriceMicrocredits: aigcUSDToMicrocredits(outUSD, rate),
			CachedTokenPriceMicrocredits: aigcUSDToMicrocredits(crUSD, rate),
		}}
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
		_, _, _, _, _, _, maxLen, hasMaxLen, weekdays, hourStart, hourEnd, hasHour := parseCondInfo(b.conds)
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

	return []ClientV1AIGCPriceTier{tier}
}

func buildAIGCImagePriceTiers(modelKey, exprMain string, item model.Pricing, schemaRes []string, rate float64) ([]ClientV1AIGCPriceTier, []string) {
	branches := parseAIGCExprBranches(exprMain)
	resPrices := map[string]int64{}
	var defaultPrice int64
	hasDefault := false

	for _, b := range branches {
		coeffs := map[string]float64{}
		extractLinearCoeffs(b.value, coeffs)
		resList, _, _, mode, _, _, _, _, _, _, _, _ := parseCondInfo(b.conds)
		if mode == "layer" {
			continue
		}

		// Handle Seedream pixel-band pricing (image_count_261 / 463 / 830 / 3600)
		if p261, ok := coeffs["u:image_count_261"]; ok {
			resPrices["1k"] = max(resPrices["1k"], aigcUSDToMicrocredits(p261, rate))
			resPrices["1.5k"] = max(resPrices["1.5k"], aigcUSDToMicrocredits(p261, rate))
			if p463, ok := coeffs["u:image_count_463"]; ok {
				resPrices["2k"] = max(resPrices["2k"], aigcUSDToMicrocredits(p463, rate))
			}
			if p3600, ok := coeffs["u:image_count_3600"]; ok {
				resPrices["2k"] = max(resPrices["2k"], aigcUSDToMicrocredits(p3600, rate))
			}
			if p830, ok := coeffs["u:image_count_830"]; ok {
				resPrices["4k"] = max(resPrices["4k"], aigcUSDToMicrocredits(p830, rate))
			}
			continue
		}

		// Handle token-priced official image models via standard output token budgets
		if cRate, hasC := coeffs["c"]; hasC && coeffs["fixed"] == 0 && coeffs["u:image_count"] == 0 && coeffs["u:count"] == 0 {
			pRate := coeffs["p"]
			resPrices["1k"] = aigcUSDToMicrocredits((cRate*4160+pRate*200)/1_000_000, rate)
			resPrices["2k"] = aigcUSDToMicrocredits((cRate*6240+pRate*200)/1_000_000, rate)
			resPrices["4k"] = aigcUSDToMicrocredits((cRate*10000+pRate*200)/1_000_000, rate)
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
		if len(resList) > 0 {
			for _, r := range resList {
				resPrices[r] = max(resPrices[r], mc)
			}
		} else {
			defaultPrice = max(defaultPrice, mc)
			hasDefault = true
		}
	}

	if len(resPrices) == 0 {
		if !hasDefault && item.ModelPrice > 0 {
			defaultPrice = aigcUSDToMicrocredits(item.ModelPrice, rate)
		}
		return []ClientV1AIGCPriceTier{{
			Selector:              map[string]string{},
			Resolution:            "*",
			ProviderModelKey:      modelKey,
			BillingMode:           "fixed_request",
			UnitPriceMicrocredits: defaultPrice,
		}}, schemaRes
	}

	// Fill any schema resolution or implicit base 1k tier not explicitly branched using defaultPrice.
	if hasDefault && defaultPrice > 0 && resPrices["1k"] == 0 {
		resPrices["1k"] = defaultPrice
	}

	// Fill any schema resolution not explicitly matched by the expression using the default (else) branch.
	allRes := make([]string, 0, len(resPrices)+len(schemaRes))
	for _, r := range []string{"1k", "1.5k", "2k", "4k", "8k"} {
		if _, ok := resPrices[r]; ok {
			allRes = append(allRes, r)
		} else if hasDefault && slices.Contains(schemaRes, r) {
			resPrices[r] = defaultPrice
			allRes = append(allRes, r)
		}
	}
	// If single fallback price exists for an unlisted resolution, ensure any extra schemaRes get it.
	for _, r := range schemaRes {
		if !slices.Contains(allRes, r) && hasDefault {
			resPrices[r] = defaultPrice
			allRes = append(allRes, r)
		}
	}
	tiers := make([]ClientV1AIGCPriceTier, 0, len(allRes))
	for _, r := range allRes {
		tiers = append(tiers, ClientV1AIGCPriceTier{
			Selector:              map[string]string{"imageResolution": r},
			Resolution:            "*",
			ProviderModelKey:      modelKey,
			BillingMode:           "fixed_request",
			UnitPriceMicrocredits: resPrices[r],
		})
	}
	return tiers, allRes
}

type aigcVideoResSlot struct {
	base int64
	ref  int64
}

func buildAIGCVideoPriceTiers(modelKey, exprMain string, item model.Pricing, schemaRes []string, rate float64) (billingMode string, refBilling bool, tiers []ClientV1AIGCPriceTier, resolutions []string) {
	branches := parseAIGCExprBranches(exprMain)
	// Determine primary billing mode across all branches.
	hasTokens := strings.Contains(exprMain, `u("tokens")`)
	hasSeconds := strings.Contains(exprMain, `u("seconds")`)
	switch {
	case hasTokens:
		billingMode = "token"
	case hasSeconds:
		billingMode = "per_second"
	default:
		billingMode = "fixed_request"
	}

	byRes := map[string]*aigcVideoResSlot{}
	var defaultSlot aigcVideoResSlot
	hasDefault := false

	getSlot := func(r string) *aigcVideoResSlot {
		if byRes[r] == nil {
			byRes[r] = &aigcVideoResSlot{}
		}
		return byRes[r]
	}

	for _, b := range branches {
		coeffs := map[string]float64{}
		extractLinearCoeffs(b.value, coeffs)
		resList, condVideoRef, _, _, billingPeriod, dynamicRange, _, _, _, _, _, _ := parseCondInfo(b.conds)
		if billingPeriod == "off_peak" || dynamicRange == "hdr" {
			// Skip off-peak / HDR variants so default prices reflect standard peak rates.
			if len(byRes) > 0 || hasDefault {
				continue
			}
		}
		var unitMC, refMC int64
		switch billingMode {
		case "token":
			// Expression is u("tokens") * pricePerMillion / 1000000, so extractLinearCoeffs yields pricePerMillion / 1e6.
			if raw, ok := coeffs["u:tokens"]; ok {
				usdPerM := raw * 1_000_000
				if usdPerM < 0.001 && raw > 0 {
					// Already un-divided per-million fallback
					usdPerM = raw
				}
				mc := aigcUSDToMicrocredits(usdPerM, rate)
				if condVideoRef {
					refMC = mc
					refBilling = true
				} else {
					unitMC = mc
				}
			}
		case "per_second":
			secUSD := coeffs["u:seconds"]
			refSecUSD := coeffs["u:reference_seconds"]
			mc := aigcUSDToMicrocredits(secUSD, rate)
			if refSecUSD > 0 {
				refBilling = true
				refMC = aigcUSDToMicrocredits(refSecUSD, rate)
				unitMC = mc
			} else if condVideoRef {
				refBilling = true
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
			if unitMC > defaultSlot.base {
				defaultSlot.base = unitMC
			}
			if refMC > defaultSlot.ref {
				defaultSlot.ref = refMC
			}
			hasDefault = true
		}
	}

	// Ensure any branch-only ref video model has a usable base rate, and vice versa.
	if len(byRes) == 0 {
		if !hasDefault && item.ModelPrice > 0 {
			defaultSlot.base = aigcUSDToMicrocredits(item.ModelPrice, rate)
		}
		if defaultSlot.base == 0 && defaultSlot.ref > 0 {
			defaultSlot.base = defaultSlot.ref
		}
		if refBilling && defaultSlot.ref == 0 {
			defaultSlot.ref = defaultSlot.base
		}
		tier := ClientV1AIGCPriceTier{
			Selector:         map[string]string{},
			Resolution:       "*",
			ProviderModelKey: modelKey,
			BillingMode:      billingMode,
		}
		if billingMode == "token" {
			tier.OutputTokenPriceMicrocredits = defaultSlot.base
			if refBilling {
				tier.ReferenceVideoOutputTokenPriceMicrocredits = defaultSlot.ref
			}
		} else {
			tier.UnitPriceMicrocredits = defaultSlot.base
			if refBilling && billingMode == "per_second" {
				tier.ReferenceVideoUnitPriceMicrocredits = defaultSlot.ref
			}
		}
		if billingMode != "per_second" && billingMode != "token" {
			refBilling = false
		}
		return billingMode, refBilling, []ClientV1AIGCPriceTier{tier}, ensureVideoResolutions(schemaRes)
	}

	// Assign the else branch to any schema resolution not explicitly branched.
	if hasDefault {
		for _, r := range schemaRes {
			if _, ok := byRes[r]; !ok && defaultSlot.base > 0 {
				// Avoid inflating 480p/720p/1080p tiers from an unrelated else branch when we already have explicit resolutions.
				if len(byRes) == 0 {
					cp := defaultSlot
					byRes[r] = &cp
				}
			}
		}
		// Always fill the most natural fallback resolution when an expression uses else for e.g. 720p/1080p/4k.
		if defaultSlot.base > 0 {
			fallbackRes := pickFallbackVideoRes(byRes, schemaRes)
			if fallbackRes != "" {
				s := getSlot(fallbackRes)
				if defaultSlot.base > s.base {
					s.base = defaultSlot.base
				}
				if defaultSlot.ref > s.ref {
					s.ref = defaultSlot.ref
				}
			}
		}
	}

	if billingMode != "per_second" && billingMode != "token" {
		refBilling = false
	}
	order := []string{"480p", "720p", "768p", "1080p", "2k", "4k"}
	resolutions = make([]string, 0, len(byRes))
	for _, r := range order {
		s := byRes[r]
		if s == nil {
			continue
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
	return billingMode, refBilling, tiers, ensureVideoResolutions(resolutions)
}

func pickFallbackVideoRes(existing map[string]*aigcVideoResSlot, schemaRes []string) string {
	// Prefer the first resolution declared in usageSchema that isn't already explicitly keyed.
	for _, r := range []string{"720p", "768p", "1080p", "4k", "480p", "2k"} {
		if slices.Contains(schemaRes, r) && existing[r] == nil {
			return r
		}
	}
	// If all schemaRes are covered or empty, fall back to the highest common tier not present.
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

func buildAIGCAudioPriceTiers(modelKey, protocol, exprMain string, item model.Pricing, rate float64) (string, []ClientV1AIGCPriceTier) {
	branches := parseAIGCExprBranches(exprMain)
	if protocol == "moulimouli-tts" {
		var pUSD float64
		for _, b := range branches {
			coeffs := map[string]float64{}
			extractLinearCoeffs(b.value, coeffs)
			if coeffs["p"] > pUSD {
				pUSD = coeffs["p"]
			}
		}
		if pUSD <= 0 && item.ModelRatio > 0 {
			pUSD = item.ModelRatio * 2
		}
		return "token", []ClientV1AIGCPriceTier{{
			Selector:                    map[string]string{},
			Resolution:                  "*",
			ProviderModelKey:            modelKey,
			BillingMode:                 "token",
			InputTokenPriceMicrocredits: aigcUSDToMicrocredits(pUSD, rate),
		}}
	}

	billingMode := "per_second"
	if !strings.Contains(exprMain, `u("seconds")`) && (strings.Contains(exprMain, `u("count")`) || strings.Contains(exprMain, `fixed(`)) {
		billingMode = "fixed_request"
	}
	var bestMC int64
	for _, b := range branches {
		coeffs := map[string]float64{}
		extractLinearCoeffs(b.value, coeffs)
		_, _, _, mode, _, _, _, _, _, _, _, _ := parseCondInfo(b.conds)
		var usd float64
		if billingMode == "per_second" {
			usd = coeffs["u:seconds"]
		} else {
			usd = coeffs["u:count"]
			if usd <= 0 {
				usd = coeffs["fixed"]
			}
		}
		mc := aigcUSDToMicrocredits(usd, rate)
		if mode == "text" || mode == "audio_generation" || mode == "" {
			if mc > bestMC {
				bestMC = mc
			}
		} else if bestMC == 0 && mc > 0 {
			bestMC = mc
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
	reMaxImagesDesc = regexp.MustCompile(`(?:参考图[^\d]{0,4}|最多[^\d]{0,4}|≤\s*)(\d{1,2})\s*张`)
	reMaxVideosDesc = regexp.MustCompile(`(\d{1,2})\s*(?:段视频|视)`)
	reMaxAudiosDesc = regexp.MustCompile(`(\d{1,2})\s*(?:段音频|音)`)
)

func buildAIGCTextCapabilityConfig(modelKey, desc string) map[string]any {
	ctxWin := InferClientV1ContextWindow(modelKey)
	if ctxWin <= 0 {
		ctxWin = 128000
	}
	maxOut := min(65536, ctxWin/4)
	if maxOut < 4096 {
		maxOut = 4096
	}
	streaming := true
	maxImg := 0
	if slices.Contains(InferClientV1ModelInput(modelKey, "text"), "image") {
		maxImg = 10
	}
	return map[string]any{
		"version": 1,
		"text": map[string]any{
			"streaming":           streaming,
			"contextWindowTokens": ctxWin,
			"maxOutputTokens":     maxOut,
			"references": map[string]any{
				"promptMaxChars": 200000,
				"maxImages":      maxImg,
				"maxImageBytes":  20 * 1024 * 1024,
				"maxVideos":      0,
				"maxVideoBytes":  0,
			},
		},
	}
}

func buildAIGCImageCapabilityConfig(modelKey, desc string, resolutions []string) map[string]any {
	ratios := []string{"auto", "1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "4:5", "5:4", "21:9"}
	defaultRatio := "16:9"
	resSupported := len(resolutions) > 0
	resValues := resolutions
	defaultRes := ""
	if resSupported {
		defaultRes = resValues[0]
	}

	maxOutputs := 4
	maxImages := 10
	lower := strings.ToLower(modelKey)
	if strings.Contains(lower, "seedream") {
		maxOutputs = 1
	}
	if m := reMaxImagesDesc.FindStringSubmatch(desc); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 30 {
			maxImages = n
		}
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
			"enabled":  true,
		},
	}
	if resSupported {
		params = append(params, map[string]any{
			"name":    "imageResolution",
			"label":   "分辨率",
			"type":    "string",
			"values":  resValues,
			"default": defaultRes,
			"pricing": true,
			"binding": "resolution",
			"enabled": true,
		})
	}
	params = append(params, map[string]any{
		"name":    "count",
		"label":   "生成数量",
		"type":    "integer",
		"min":     1,
		"max":     maxOutputs,
		"step":    1,
		"default": 1,
		"binding": "imageCount",
		"enabled": maxOutputs > 1,
	})

	return map[string]any{
		"version": 1,
		"image": map[string]any{
			"parameters": params,
			"references": map[string]any{
				"promptMaxChars": 32000,
				"maxImages":      maxImages,
				"maxImageBytes":  30 * 1024 * 1024,
				"maskSupported":  false,
			},
			"size": map[string]any{
				"parameter":   "aspect_ratio",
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
				"supported": false,
				"values":    []string{},
				"default":   "",
			},
			"transparentBackground": map[string]any{
				"supported": strings.Contains(desc, "透明底"),
				"default":   false,
			},
			"responseFormat": map[string]any{"supported": false},
			"outputFormat":   map[string]any{"supported": false},
			"maxOutputs":     maxOutputs,
		},
	}
}

func buildAIGCVideoCapabilityConfig(modelKey, desc, routeConstraint string, resolutions []string, refBilling bool) map[string]any {
	lower := strings.ToLower(modelKey)
	minSec := 4
	maxSec := 30
	if routeConstraint == "min_five_seconds" {
		minSec = 5
	}
	if strings.Contains(lower, "2-0") || strings.Contains(lower, "2.0") {
		maxSec = 15
	} else if strings.HasPrefix(lower, "happywan") {
		maxSec = 45
	}

	maxImages := 10
	maxVideos := 5
	maxAudios := 5
	if strings.Contains(lower, "seedance-2.5") || strings.Contains(lower, "seedance2.5") || strings.Contains(lower, "seedance-2.6") || strings.Contains(lower, "seedance2.6") || strings.Contains(lower, "seedance-2-5") || strings.Contains(lower, "seedance-2-6") {
		if !strings.Contains(lower, "flash") {
			maxImages = 30
			maxVideos = 10
			maxAudios = 10
		}
	}
	if routeConstraint == "text_video" {
		maxImages = 0
		maxVideos = 0
		maxAudios = 0
	}
	if m := reMaxImagesDesc.FindStringSubmatch(desc); len(m) == 2 && routeConstraint != "text_video" {
		if n, err := strconv.Atoi(m[1]); err == nil && n >= 0 && n <= 30 {
			maxImages = n
		}
	}
	if m := reMaxVideosDesc.FindStringSubmatch(desc); len(m) == 2 && routeConstraint != "text_video" {
		if n, err := strconv.Atoi(m[1]); err == nil && n >= 0 && n <= 10 {
			maxVideos = n
		}
	}
	if m := reMaxAudiosDesc.FindStringSubmatch(desc); len(m) == 2 && routeConstraint != "text_video" {
		if n, err := strconv.Atoi(m[1]); err == nil && n >= 0 && n <= 10 {
			maxAudios = n
		}
	}
	_ = refBilling

	resolutions = ensureVideoResolutions(resolutions)
	defaultRes := resolutions[0]
	if slices.Contains(resolutions, "720p") {
		defaultRes = "720p"
	}

	ops := []string{"text_to_video"}
	if maxImages > 0 {
		ops = append(ops, "image_to_video", "first_last_frame")
	}
	if maxVideos > 0 || maxAudios > 0 {
		ops = append(ops, "reference_to_video")
	}

	return map[string]any{
		"version": 1,
		"video": map[string]any{
			"references": map[string]any{
				"promptMaxChars": 8000,
				"minImages":      0,
				"maxImages":      maxImages,
				"maxImageBytes":  30 * 1024 * 1024,
				"maxVideos":      maxVideos,
				"maxVideoBytes":  200 * 1024 * 1024,
				"maxAudios":      maxAudios,
				"maxAudioBytes":  15 * 1024 * 1024,
			},
			"duration": map[string]any{
				"selection": "range",
				"min":       minSec,
				"max":       maxSec,
				"step":      1,
				"default":   max(minSec, 5),
			},
			"ratios":            []string{"16:9", "9:16", "1:1", "4:3", "3:4", "21:9"},
			"defaultRatio":      "16:9",
			"resolutions":       resolutions,
			"defaultResolution": defaultRes,
			"generateAudio":     map[string]any{"supported": true, "default": true},
			"watermark":         map[string]any{"supported": false, "default": false},
			"operations":        ops,
			"defaultOperation":  "text_to_video",
		},
	}
}

func buildAIGCAudioCapabilityConfig(modelKey, protocol, desc string) map[string]any {
	_ = modelKey
	_ = desc
	if protocol == "moulimouli-tts" {
		return map[string]any{
			"version": 1,
			"audio": map[string]any{
				"promptMaxChars": 10000,
				"options": map[string]any{
					"audioFormat": map[string]any{
						"values":  []string{"mp3", "wav", "ogg_opus"},
						"default": "mp3",
					},
				},
			},
		}
	}
	return map[string]any{
		"version": 1,
		"audio": map[string]any{
			"promptMaxChars": 10000,
			"options": map[string]any{
				"audioFormat": map[string]any{
					"values":  []string{"mp3", "wav", "ogg_opus"},
					"default": "mp3",
				},
			},
		},
	}
}
