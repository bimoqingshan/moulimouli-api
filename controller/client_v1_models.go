package controller

import (
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
)

const clientV1ManagedTokenName = "moulimouli-desktop-auto"

func inferClientV1ApiProtocol(modelID string, endpoints []constant.EndpointType) string {
	lower := strings.ToLower(modelID)
	if strings.HasPrefix(lower, "claude") || slices.Contains(endpoints, constant.EndpointTypeAnthropic) {
		return "anthropic-messages"
	}
	if strings.HasPrefix(lower, "gemini") || slices.Contains(endpoints, constant.EndpointTypeGemini) {
		return "google-generative-ai"
	}
	if strings.HasPrefix(lower, "gpt-5") ||
		strings.HasPrefix(lower, "o1") ||
		strings.HasPrefix(lower, "o3") ||
		strings.HasPrefix(lower, "o4") ||
		strings.Contains(lower, "codex") ||
		slices.Contains(endpoints, constant.EndpointTypeOpenAIResponse) {
		return "openai-responses"
	}
	return "openai-completions"
}

func clientV1GroupAllowed(allowedGroups []string, usableGroups map[string]string, isPreview bool) bool {
	if isPreview || len(allowedGroups) == 0 {
		return true
	}
	for _, g := range allowedGroups {
		trimmed := strings.TrimSpace(g)
		if trimmed == "" {
			continue
		}
		if _, ok := usableGroups[trimmed]; ok {
			return true
		}
	}
	return false
}

func endpointTypesToStrings(endpoints []constant.EndpointType) []string {
	if len(endpoints) == 0 {
		return nil
	}
	out := make([]string, 0, len(endpoints))
	for _, ep := range endpoints {
		s := strings.TrimSpace(string(ep))
		if s == "" || slices.Contains(out, s) {
			continue
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func formatClientV1CuratedModel(m service.ClientV1ModelConfigEntry) gin.H {
	category := service.NormalizeClientV1Category(m.Category)
	if category == "" {
		category = service.InferClientV1ModelCategory(m.ModelID, nil, strings.Join(m.Tags, ","), false, false)
	}
	vendor := strings.TrimSpace(m.Vendor)
	if vendor == "" {
		vendor = service.InferClientV1ModelVendor(m.ModelID, "", "")
	}
	input := m.Input
	if len(input) == 0 {
		input = service.InferClientV1ModelInput(m.ModelID, category)
	}
	contextWindow := m.ContextWindow
	if contextWindow <= 0 {
		contextWindow = service.InferClientV1ContextWindow(m.ModelID)
	}
	reasoning := m.Reasoning
	if !reasoning && category == "text" {
		reasoning = service.InferClientV1ModelReasoning(m.ModelID, category)
	}
	out := gin.H{
		"id":            m.ID,
		"modelId":       m.ModelID,
		"name":          m.Name,
		"api":           m.API,
		"category":      category,
		"vendor":        vendor,
		"reasoning":     reasoning,
		"input":         input,
		"cost":          gin.H{"input": m.Cost.Input, "output": m.Cost.Output, "cacheRead": m.Cost.CacheRead, "cacheWrite": m.Cost.CacheWrite},
		"contextWindow": contextWindow,
	}
	if len(m.Tags) > 0 {
		out["tags"] = m.Tags
	}
	if len(m.SupportedEndpoints) > 0 {
		out["supportedEndpoints"] = m.SupportedEndpoints
	}
	mediaModes := m.MediaModes
	if len(mediaModes) == 0 {
		mediaModes = service.InferClientV1MediaModes(m.ModelID, category)
	}
	if len(mediaModes) > 0 {
		out["mediaModes"] = mediaModes
	}
	if len(m.ReasoningLevels) > 0 {
		out["reasoningLevels"] = m.ReasoningLevels
	}
	if strings.TrimSpace(m.DefaultReasoningLevel) != "" {
		out["defaultReasoningLevel"] = strings.TrimSpace(m.DefaultReasoningLevel)
	}
	if m.MaxTokens > 0 {
		out["maxTokens"] = m.MaxTokens
	}
	return out
}

func buildClientV1ProvidersPayload(
	c *gin.Context,
	cfg service.ClientV1ModelCatalogConfig,
	usableGroups map[string]string,
	hasActiveSub bool,
	isPreview bool,
) gin.H {
	curated := make([]service.ClientV1ModelConfigEntry, len(cfg.Models))
	copy(curated, cfg.Models)
	sort.SliceStable(curated, func(i, j int) bool {
		return curated[i].SortOrder < curated[j].SortOrder
	})

	suppressedOrSeen := make(map[string]struct{}, len(curated))
	models := make([]gin.H, 0, len(curated))

	for _, entry := range curated {
		suppressedOrSeen[entry.ID] = struct{}{}
		if !entry.Enabled {
			continue
		}
		if !isPreview && entry.RequireSubscription && !hasActiveSub {
			continue
		}
		if !clientV1GroupAllowed(entry.AllowedGroups, usableGroups, isPreview) {
			continue
		}
		models = append(models, formatClientV1CuratedModel(entry))
	}

	if cfg.SyncPricingEnabled {
		vendorNames := make(map[int]string)
		for _, v := range model.GetVendors() {
			vendorNames[v.ID] = v.Name
		}
		pricingList := model.GetPricing()
		for _, item := range pricingList {
			if _, exists := suppressedOrSeen[item.ModelName]; exists {
				continue
			}
			if !clientV1GroupAllowed(item.EnableGroup, usableGroups, isPreview) {
				continue
			}
			inputCost := item.ModelRatio * 2
			outputCost := inputCost * item.CompletionRatio
			if item.CompletionRatio <= 0 {
				outputCost = inputCost
			}
			category := service.InferClientV1ModelCategory(
				item.ModelName,
				item.SupportedEndpointTypes,
				item.Tags,
				item.ImageRatio != nil,
				item.AudioRatio != nil,
			)
			vendor := service.InferClientV1ModelVendor(item.ModelName, item.OwnerBy, vendorNames[item.VendorID])
			tags := service.ParseClientV1Tags(item.Tags)
			endpoints := endpointTypesToStrings(item.SupportedEndpointTypes)
			mediaModes := service.InferClientV1MediaModes(item.ModelName, category)
			entry := gin.H{
				"id":            item.ModelName,
				"modelId":       item.ModelName,
				"name":          item.ModelName,
				"api":           inferClientV1ApiProtocol(item.ModelName, item.SupportedEndpointTypes),
				"category":      category,
				"vendor":        vendor,
				"reasoning":     service.InferClientV1ModelReasoning(item.ModelName, category),
				"input":         service.InferClientV1ModelInput(item.ModelName, category),
				"cost":          gin.H{"input": inputCost, "output": outputCost, "cacheRead": 0, "cacheWrite": 0},
				"contextWindow": service.InferClientV1ContextWindow(item.ModelName),
			}
			if len(tags) > 0 {
				entry["tags"] = tags
			}
			if len(endpoints) > 0 {
				entry["supportedEndpoints"] = endpoints
			}
			if len(mediaModes) > 0 {
				entry["mediaModes"] = mediaModes
			}
			models = append(models, entry)
		}
	}

	if len(models) == 0 && len(curated) == 0 {
		fallback := strings.TrimSpace(cfg.FallbackModel)
		if fallback == "" {
			fallback = strings.TrimSpace(os.Getenv("CLIENT_V1_FALLBACK_MODEL"))
		}
		if fallback == "" {
			fallback = "deepseek-chat"
		}
		fallbackCategory := service.InferClientV1ModelCategory(fallback, nil, "", false, false)
		models = append(models, gin.H{
			"id":            fallback,
			"modelId":       fallback,
			"name":          fallback,
			"api":           "openai-completions",
			"category":      fallbackCategory,
			"vendor":        service.InferClientV1ModelVendor(fallback, "", ""),
			"reasoning":     service.InferClientV1ModelReasoning(fallback, fallbackCategory),
			"input":         service.InferClientV1ModelInput(fallback, fallbackCategory),
			"cost":          gin.H{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0},
			"contextWindow": service.InferClientV1ContextWindow(fallback),
		})
	}

	baseURL := cfg.PublicBaseURLOverride
	if baseURL == "" {
		baseURL = resolveClientV1Origin(c) + "/llm/v1"
	} else if !strings.HasSuffix(baseURL, "/llm/v1") {
		baseURL = strings.TrimRight(baseURL, "/") + "/llm/v1"
	}

	providerEntry := gin.H{
		"displayName": cfg.DisplayName,
		"api":         "openai-completions",
		"baseUrl":     baseURL,
		"headers":     gin.H{},
		"models":      models,
	}
	if cfg.Icon != "" {
		providerEntry["icon"] = cfg.Icon
	}

	return gin.H{
		"providers": gin.H{
			cfg.ProviderKey: providerEntry,
		},
	}
}

func ClientV1ProvidersModels(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	user, err := model.GetUserById(userID, false)
	if err != nil {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "user not found")
		return
	}
	usableGroups := service.GetUserUsableGroups(user.Group)
	activeSubs, subErr := model.GetAllActiveUserSubscriptions(userID)
	hasActiveSub := subErr == nil && len(activeSubs) > 0
	cfg := service.GetClientV1ModelCatalogConfig()
	clientV1OK(c, buildClientV1ProvidersPayload(c, cfg, usableGroups, hasActiveSub, false))
}

func getOrCreateClientV1Token(userID int, userGroup string) (*model.Token, error) {
	var token model.Token
	err := model.DB.
		Where("user_id = ? AND name = ? AND status = ?", userID, clientV1ManagedTokenName, common.TokenStatusEnabled).
		First(&token).Error
	if err == nil && token.Id > 0 {
		return &token, nil
	}

	key, err := common.GenerateKey()
	if err != nil {
		return nil, err
	}
	now := common.GetTimestamp()
	group := ""
	crossGroupRetry := false
	if setting.DefaultUseAutoGroup && service.GroupInUserUsableGroups(userGroup, "auto") {
		group = "auto"
		crossGroupRetry = true
	}
	newToken := &model.Token{
		UserId:              userID,
		Name:                clientV1ManagedTokenName,
		Key:                 key,
		Status:              common.TokenStatusEnabled,
		CreatedTime:         now,
		AccessedTime:        now,
		ExpiredTime:         -1,
		RemainQuota:         0,
		UnlimitedQuota:      true,
		Group:               group,
		CrossGroupRetry:     crossGroupRetry,
		AllowUserQuotaQuery: true,
	}
	if err := newToken.Insert(); err != nil {
		return nil, err
	}
	return newToken, nil
}

// ClientV1RelayBridgeMiddleware authenticates a MouliMouli Desktop JWT, resolves
// (or lazily provisions) the user's managed API Token, and rewrites the request
// headers in-process so standard middleware.TokenAuth + controller.Relay handle
// routing, rate limiting, and billing natively.
func ClientV1RelayBridgeMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := clientV1BearerToken(c)
		if raw == "" {
			raw = strings.TrimSpace(c.GetHeader("x-api-key"))
		}
		_, user, ok := clientV1AuthenticateJWT(raw)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    clientV1ErrUnauthorized,
				"message": "unauthorized",
				"data":    nil,
				"error": gin.H{
					"message": "MouliMouli Cloud session expired or unauthorized",
					"type":    "authentication_error",
					"code":    "unauthorized",
				},
			})
			return
		}
		token, err := getOrCreateClientV1Token(user.Id, user.Group)
		if err != nil {
			clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to provision client token")
			return
		}
		fullKey := token.GetFullKey()
		if !strings.HasPrefix(fullKey, "sk-") {
			fullKey = "sk-" + fullKey
		}
		c.Request.Header.Set("Authorization", "Bearer "+fullKey)
		if strings.HasPrefix(c.Request.URL.Path, "/llm/v1/messages") || c.GetHeader("x-api-key") != "" {
			c.Request.Header.Set("x-api-key", fullKey)
		}
		if stripped, cut := strings.CutPrefix(c.Request.URL.Path, "/llm"); cut {
			c.Request.URL.Path = stripped
			if c.Request.URL.RawPath != "" {
				if rawStripped, rawCut := strings.CutPrefix(c.Request.URL.RawPath, "/llm"); rawCut {
					c.Request.URL.RawPath = rawStripped
				}
			}
			c.Request.RequestURI = strings.TrimPrefix(c.Request.RequestURI, "/llm")
		}
		c.Next()
	}
}
