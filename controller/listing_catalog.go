package controller

import (
	"strings"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
)

// Upstream model lists can cover the entire account. Only narrow additions,
// never the live inventory used to decide whether a model disappeared.
type listingCatalog struct {
	scope         string
	protocolScope string
	candidates    map[string]bool
	excluded      map[string]bool
	quotes        map[string]string
}

func newListingCatalog(ch *model.Channel, added []string) *listingCatalog {
	catalog := &listingCatalog{
		candidates: make(map[string]bool, len(added)),
		excluded:   make(map[string]bool),
		quotes:     make(map[string]string),
	}
	// Plugin declarations already constrain which models can run. Ordinary
	// New API channels may be mixed or split into explicitly named categories.
	name := strings.TrimSpace(ch.Name)
	switch ch.Type {
	case constant.ChannelTypeNewAPI, constant.ChannelTypeOpenAI:
		switch {
		case billing_setting.GetUpstreamPricingGroup(ch.Id) == "生图", strings.HasSuffix(name, "生图"), strings.HasSuffix(name, "图片"):
			catalog.scope = "image"
		case strings.HasSuffix(name, "文本"), strings.Contains(name, "文本"):
			catalog.scope = "text"
			if ch.Type == constant.ChannelTypeOpenAI && strings.Contains(name, "(OpenAI)") {
				catalog.protocolScope = "openai_only"
			}
		case strings.HasSuffix(name, "音频"), strings.HasSuffix(name, "音频（TTS）"):
			catalog.scope = "audio"
		case strings.HasSuffix(name, "视频"):
			catalog.scope = "video"
		}
	case constant.ChannelTypeAnthropic:
		if strings.Contains(name, "文本") {
			catalog.scope = "text"
			catalog.protocolScope = "anthropic"
		}
	case constant.ChannelTypeGemini:
		if strings.Contains(name, "文本") {
			catalog.scope = "text"
			catalog.protocolScope = "gemini"
		}
	}
	for _, name := range added {
		catalog.candidates[name] = true
		if catalog.scope != "" {
			kind := service.InferClientV1ModelCategory(name, nil, "", false, false)
			// Names without a known modality default to text. Keep unknowns for review.
			if kind != "text" {
				catalog.accept(name, kind)
			}
		}
	}
	return catalog
}

func (c *listingCatalog) acceptEndpointTypes(name string, endpointTypes []string) bool {
	if !c.candidates[name] || c.protocolScope == "" || len(endpointTypes) == 0 {
		return !c.excluded[name]
	}
	hasAnthropic := false
	hasGemini := false
	for _, raw := range endpointTypes {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "anthropic":
			hasAnthropic = true
		case "gemini":
			hasGemini = true
		}
	}
	switch c.protocolScope {
	case "anthropic":
		if !hasAnthropic {
			c.excluded[name] = true
			return false
		}
	case "gemini":
		if !hasGemini {
			c.excluded[name] = true
			return false
		}
	case "openai_only":
		if hasAnthropic || hasGemini {
			c.excluded[name] = true
			return false
		}
	}
	return !c.excluded[name]
}

func (c *listingCatalog) accept(name, kind string) bool {
	if !c.candidates[name] || c.scope == "" {
		return true
	}
	if kind == "" {
		return !c.excluded[name]
	}
	// An explicit provider category takes precedence over a name heuristic.
	delete(c.excluded, name)
	if kind == "embedding" {
		kind = "text"
	}
	if kind != c.scope {
		c.excluded[name] = true
		return false
	}
	return true
}

func (item newAPIPricingItem) listingKind() string {
	var tags []string
	switch raw := item.Tags.(type) {
	case string:
		tags = strings.Split(raw, ",")
	case []any:
		for _, label := range raw {
			if tag, ok := label.(string); ok {
				tags = append(tags, tag)
			}
		}
	}
	for _, labels := range [][]string{item.SupportedEndpointTypes, tags} {
		for _, label := range labels {
			switch strings.ToLower(strings.TrimSpace(label)) {
			case "openai-video", "openai_video", "video", "视频":
				return "video"
			case "openai-image", "image-generation", "openai_image", "image", "图片模型", "图片":
				return "image"
			case "openai-speech", "audio", "openai_audio", "audio-speech", "音频":
				return "audio"
			case "openai-music", "music", "音乐":
				return "music"
			case "openai-threed", "3d", "threed":
				return "3d"
			case "text", "文本":
				return "text"
			}
		}
	}
	if item.BillingMode == "per_image" || (item.Price != nil && item.Price.Unit == "image") || strings.Contains(item.BillingExpr, `u("image_count")`) {
		return "image"
	}
	if item.VideoSecondsBasis != "" || strings.Contains(item.BillingExpr, `u("video_count")`) {
		return "video"
	}
	return ""
}

// The original vendor expression is display-only. In particular, an unknown
// task usage field must never be dropped or reinterpreted as a billable one.
func (c *listingCatalog) captureQuote(name, expr, currency string) {
	if !c.candidates[name] || strings.TrimSpace(expr) == "" {
		return
	}
	if currency == "" {
		currency = "USD"
	}
	c.quotes[name] = strings.ToUpper(currency) + " · " + strings.TrimSpace(expr)
}

func (c *listingCatalog) pending(added []string, settings *dto.ChannelOtherSettings, prices map[string]dto.ChannelProbedCostPrice) []string {
	var pending []string
	for _, name := range added {
		delete(settings.ListingUpstreamQuotes, name)
		delete(settings.ProbedCostPrices, name)
		if c.excluded[name] {
			delete(prices, name)
			continue
		}
		pending = append(pending, name)
		if cost, priced := prices[name]; priced {
			if settings.ProbedCostPrices == nil {
				settings.ProbedCostPrices = make(map[string]dto.ChannelProbedCostPrice)
			}
			settings.ProbedCostPrices[name] = cost
		} else if c.quotes[name] != "" {
			if settings.ListingUpstreamQuotes == nil {
				settings.ListingUpstreamQuotes = make(map[string]string)
			}
			settings.ListingUpstreamQuotes[name] = c.quotes[name]
		}
	}
	return pending
}
