package service

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
)

const (
	ClientV1OptionModelCatalog  = "ClientV1ModelCatalogConfig"
	ClientV1OptionProducts      = "ClientV1ProductsConfig"
	ClientV1OptionAnnouncements = "ClientV1AnnouncementsConfig"
)

type ClientV1ModelCost struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cacheRead"`
	CacheWrite float64 `json:"cacheWrite"`
}

type ClientV1ModelConfigEntry struct {
	ID                    string            `json:"id"`
	ModelID               string            `json:"modelId"`
	Name                  string            `json:"name"`
	API                   string            `json:"api"`
	Category              string            `json:"category,omitempty"`
	Vendor                string            `json:"vendor,omitempty"`
	Tags                  []string          `json:"tags,omitempty"`
	SupportedEndpoints    []string          `json:"supportedEndpoints,omitempty"`
	MediaModes            []string          `json:"mediaModes,omitempty"`
	Enabled               bool              `json:"enabled"`
	Reasoning             bool              `json:"reasoning"`
	ReasoningLevels       []string          `json:"reasoningLevels,omitempty"`
	DefaultReasoningLevel string            `json:"defaultReasoningLevel,omitempty"`
	Input                 []string          `json:"input"`
	ContextWindow         int               `json:"contextWindow"`
	MaxTokens             int               `json:"maxTokens,omitempty"`
	Cost                  ClientV1ModelCost `json:"cost"`
	AllowedGroups         []string          `json:"allowedGroups,omitempty"`
	RequireSubscription   bool              `json:"requireSubscription,omitempty"`
	SortOrder             int               `json:"sortOrder"`
}

type ClientV1ModelCatalogConfig struct {
	ProviderKey           string                     `json:"providerKey"`
	DisplayName           string                     `json:"displayName"`
	Icon                  string                     `json:"icon,omitempty"`
	PublicBaseURLOverride string                     `json:"publicBaseUrlOverride,omitempty"`
	SyncPricingEnabled    bool                       `json:"syncPricingEnabled"`
	FallbackModel         string                     `json:"fallbackModel"`
	Models                []ClientV1ModelConfigEntry `json:"models"`
}

type ClientV1ProductItem struct {
	ID            string `json:"id"`
	Slug          string `json:"slug"`
	Name          string `json:"name"`
	NameZh        string `json:"nameZh"`
	Description   string `json:"description"`
	DescriptionZh string `json:"descriptionZh"`
	Route         string `json:"route"`
	ExternalURL   string `json:"externalUrl,omitempty"`
	Icon          string `json:"icon"`
	Badge         string `json:"badge,omitempty"`
	Status        string `json:"status"`
	Enabled       bool   `json:"enabled"`
	SortOrder     int    `json:"sortOrder"`
}

type ClientV1DesktopDownloads struct {
	MacArm64      string `json:"macArm64"`
	MacX64        string `json:"macX64"`
	WinX64        string `json:"winX64"`
	LinuxAppImage string `json:"linuxAppImage"`
	AndroidApk    string `json:"androidApk,omitempty"`
	IosIpa        string `json:"iosIpa,omitempty"`
}

type ClientV1DesktopProductConfig struct {
	LatestVersion   string                   `json:"latestVersion"`
	ReleaseNotesURL string                   `json:"releaseNotesUrl"`
	Tagline         string                   `json:"tagline"`
	TaglineZh       string                   `json:"taglineZh"`
	Downloads       ClientV1DesktopDownloads `json:"downloads"`
	Highlights      []string                 `json:"highlights"`
	HighlightsZh    []string                 `json:"highlightsZh"`
}

type ClientV1ProductsConfig struct {
	Products []ClientV1ProductItem        `json:"products"`
	Desktop  ClientV1DesktopProductConfig `json:"desktop"`
}

type ClientV1Announcement struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Level     string `json:"level"`
	Active    bool   `json:"active"`
	CreatedAt string `json:"created_at"`
	ClosedAt  string `json:"closed_at,omitempty"`
}

type ClientV1AnnouncementsConfig struct {
	Items []ClientV1Announcement `json:"items"`
}

var (
	clientV1ConfigMu sync.RWMutex
	clientV1Cache    = map[string]string{}
)

// InvalidateClientV1ConfigCache clears in-memory cached client_v1 option JSON.
func InvalidateClientV1ConfigCache() {
	clientV1ConfigMu.Lock()
	clear(clientV1Cache)
	clientV1ConfigMu.Unlock()
}

func readClientV1OptionJSON(key string) (string, bool) {
	clientV1ConfigMu.RLock()
	cached, ok := clientV1Cache[key]
	clientV1ConfigMu.RUnlock()
	if ok {
		return cached, cached != ""
	}
	if model.DB == nil {
		return "", false
	}
	var opt model.Option
	err := model.DB.Where("key = ?", key).First(&opt).Error
	if err != nil {
		return "", false
	}
	clientV1ConfigMu.Lock()
	clientV1Cache[key] = opt.Value
	clientV1ConfigMu.Unlock()
	return opt.Value, opt.Value != ""
}

func writeClientV1OptionJSON(key string, payload any) error {
	raw, err := common.Marshal(payload)
	if err != nil {
		return err
	}
	str := string(raw)
	if err := model.UpdateOption(key, str); err != nil {
		return err
	}
	clientV1ConfigMu.Lock()
	clientV1Cache[key] = str
	clientV1ConfigMu.Unlock()
	return nil
}

func DefaultClientV1ModelCatalogConfig() ClientV1ModelCatalogConfig {
	return ClientV1ModelCatalogConfig{
		ProviderKey:        "moulimouli-cloud",
		DisplayName:        "MouliMouli Cloud",
		SyncPricingEnabled: true,
		FallbackModel:      "deepseek-chat",
		Models:             []ClientV1ModelConfigEntry{},
	}
}

// InferClientV1ContextWindow returns a sensible default context window for a model
// when the curated catalog does not explicitly specify one (or when syncing from pricing).
func InferClientV1ContextWindow(modelID string) int {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	switch {
	case strings.Contains(lower, "gemini-1.5"),
		strings.Contains(lower, "gemini-2"),
		strings.Contains(lower, "gemini-3"),
		strings.Contains(lower, "gpt-4.1"):
		return 1000000
	case strings.Contains(lower, "gpt-5"):
		return 400000
	case strings.Contains(lower, "deepseek-v4"),
		strings.Contains(lower, "deepseek-v3.2"),
		strings.Contains(lower, "deepseek-v3.1"),
		strings.Contains(lower, "kimi-k2"),
		strings.Contains(lower, "moonshot"),
		strings.Contains(lower, "qwen3"),
		strings.Contains(lower, "qwen-plus"),
		strings.Contains(lower, "qwen-max"):
		return 256000
	case strings.HasPrefix(lower, "o3"),
		strings.HasPrefix(lower, "o4"),
		strings.Contains(lower, "claude"),
		strings.Contains(lower, "glm-4.5"),
		strings.Contains(lower, "glm-4.6"),
		strings.Contains(lower, "glm-4.7"),
		strings.Contains(lower, "glm-5"),
		strings.Contains(lower, "minimax"):
		return 200000
	default:
		return 128000
	}
}

func ParseClientV1Tags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	replacer := strings.NewReplacer("，", ",", ";", ",", "；", ",")
	parts := strings.Split(replacer.Replace(raw), ",")
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func containsAny(s string, patterns ...string) bool {
	for _, p := range patterns {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

func NormalizeClientV1Category(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "text", "image", "video", "audio", "embedding":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func isWanVideoModel(lower string) bool {
	if strings.Contains(lower, "happywan") || strings.Contains(lower, "wan-video") {
		return true
	}
	if strings.Contains(lower, "wan2.") || strings.Contains(lower, "wanx") {
		return containsAny(lower, "-i2v", "-t2v", "-kf2v", "-v2v", "_i2v", "_t2v", "_kf2v", "video")
	}
	return false
}

// InferClientV1ModelCategory classifies a model into text | image | video | audio | embedding.
// Endpoint types take precedence over naming heuristics because New API channel routing
// declares authoritative endpoint support (with ImageGeneration prepended when applicable).
func InferClientV1ModelCategory(modelID string, endpoints []constant.EndpointType, tags string, hasImageRatio, hasAudioRatio bool) string {
	hasVideoEP := false
	hasImageEP := false
	hasEmbeddingEP := false
	hasAudioEP := false
	has3DEP := false
	for _, ep := range endpoints {
		switch ep {
		case constant.EndpointTypeOpenAIVideo:
			hasVideoEP = true
		case constant.EndpointTypeImageGeneration:
			hasImageEP = true
		case constant.EndpointTypeEmbeddings, constant.EndpointTypeJinaRerank:
			hasEmbeddingEP = true
		case constant.EndpointTypeOpenAIAudio, constant.EndpointTypeOpenAIMusic:
			hasAudioEP = true
		case constant.EndpointTypeOpenAI3D:
			has3DEP = true
		}
	}
	if hasVideoEP {
		return "video"
	}
	if hasImageEP {
		return "image"
	}
	if hasEmbeddingEP {
		return "embedding"
	}
	if hasAudioEP {
		return "audio"
	}
	if has3DEP {
		return "3d"
	}

	lower := strings.ToLower(strings.TrimSpace(modelID))
	tagLower := strings.ToLower(tags)

	if containsAny(lower,
		"seedance",
		"happywan",
		"kling",
		"sora",
		"veo-",
		"veo2",
		"veo3",
		"hailuo",
		"vidu",
		"jimeng",
		"runway",
		"luma",
		"pika",
		"cogvideo",
		"pixverse",
		"minimax-video",
		"-video",
		"_video",
		"-t2v",
		"-i2v",
		"-v2v",
		"-kf2v",
		"t2v-",
		"i2v-",
	) || isWanVideoModel(lower) || containsAny(tagLower, "视频生成", "video-gen", "text-to-video", "image-to-video") {
		return "video"
	}

	if common.IsImageGenerationModel(lower) ||
		containsAny(lower,
			"seedream",
			"nano-banana",
			"midjourney",
			"mj_",
			"recraft",
			"ideogram",
			"kolors",
			"sdxl",
			"stable-diffusion",
			"flux",
			"imagen",
			"-t2i",
			"-i2i",
			"t2i-",
			"i2i-",
		) ||
		(strings.Contains(lower, "gemini") && strings.Contains(lower, "-image")) ||
		(strings.HasSuffix(lower, "-image") && !strings.Contains(lower, "vision")) ||
		containsAny(tagLower, "图片生成", "图像生成", "image-gen", "text-to-image", "image-to-image") {
		return "image"
	}

	if containsAny(lower,
		"whisper",
		"tts-",
		"gpt-4o-audio",
		"gpt-4o-transcribe",
		"gpt-4o-mini-tts",
		"suno",
		"udio",
		"music-",
		"cosyvoice",
		"sensevoice",
		"paraformer",
	) || hasAudioRatio {
		return "audio"
	}

	if containsAny(lower, "embedding", "bge-", "rerank", "bce-reranker") {
		return "embedding"
	}

	_ = hasImageRatio
	return "text"
}

func normalizeVendorLabel(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case lower == "":
		return ""
	case containsAny(lower, "anthropic", "claude"):
		return "Anthropic"
	case containsAny(lower, "openai", "gpt", "sora", "dall-e", "whisper"):
		return "OpenAI"
	case containsAny(lower, "google", "gemini", "veo", "imagen", "gemma"):
		return "Google"
	case containsAny(lower, "deepseek"):
		return "DeepSeek"
	case containsAny(lower, "qwen", "alibaba", "dashscope", "tongyi", "qwq", "wan"):
		return "Qwen"
	case containsAny(lower, "zhipu", "glm", "chatglm", "cogvideo", "bigmodel"):
		return "Zhipu"
	case containsAny(lower, "moonshot", "kimi"):
		return "Moonshot"
	case containsAny(lower, "minimax", "hailuo", "abab"):
		return "MiniMax"
	case containsAny(lower, "bytedance", "doubao", "seedance", "seedream", "volcengine", "ark", "jimeng"):
		return "ByteDance"
	case containsAny(lower, "xai", "x.ai", "grok"):
		return "xAI"
	case containsAny(lower, "meta", "llama"):
		return "Meta"
	case containsAny(lower, "mistral", "codestral", "pixtral"):
		return "Mistral"
	case containsAny(lower, "kuaishou", "kling", "kwaivgi", "kolors"):
		return "Kuaishou"
	default:
		return strings.TrimSpace(raw)
	}
}

func InferClientV1ModelVendor(modelID, ownerBy, vendorName string) string {
	if v := normalizeVendorLabel(vendorName); v != "" {
		return v
	}
	if v := normalizeVendorLabel(ownerBy); v != "" {
		return v
	}
	lower := strings.ToLower(strings.TrimSpace(modelID))
	if idx := strings.LastIndex(lower, "/"); idx >= 0 {
		prefix := lower[:idx]
		if v := normalizeVendorLabel(prefix); v != "" && v != prefix {
			return v
		}
		lower = lower[idx+1:]
	}
	switch {
	case strings.HasPrefix(lower, "claude"):
		return "Anthropic"
	case strings.HasPrefix(lower, "gpt-"),
		strings.HasPrefix(lower, "chatgpt-"),
		strings.HasPrefix(lower, "o1"),
		strings.HasPrefix(lower, "o3"),
		strings.HasPrefix(lower, "o4"),
		strings.HasPrefix(lower, "sora"),
		strings.HasPrefix(lower, "dall-e"),
		strings.HasPrefix(lower, "whisper"),
		strings.HasPrefix(lower, "tts-"),
		strings.HasPrefix(lower, "text-embedding"):
		return "OpenAI"
	case strings.HasPrefix(lower, "gemini"),
		strings.HasPrefix(lower, "veo"),
		strings.HasPrefix(lower, "imagen"),
		strings.HasPrefix(lower, "gemma"),
		strings.Contains(lower, "nano-banana"):
		return "Google"
	case strings.HasPrefix(lower, "deepseek"):
		return "DeepSeek"
	case strings.HasPrefix(lower, "qwen"),
		strings.HasPrefix(lower, "qwq"),
		strings.HasPrefix(lower, "wan"),
		strings.HasPrefix(lower, "happywan"):
		return "Qwen"
	case strings.HasPrefix(lower, "glm"),
		strings.HasPrefix(lower, "chatglm"),
		strings.HasPrefix(lower, "cogvideo"),
		strings.HasPrefix(lower, "z-image"):
		return "Zhipu"
	case strings.HasPrefix(lower, "kimi"), strings.HasPrefix(lower, "moonshot"):
		return "Moonshot"
	case strings.HasPrefix(lower, "minimax"),
		strings.HasPrefix(lower, "hailuo"),
		strings.HasPrefix(lower, "abab"):
		return "MiniMax"
	case strings.HasPrefix(lower, "seedance"),
		strings.HasPrefix(lower, "seedream"),
		strings.HasPrefix(lower, "doubao"),
		strings.HasPrefix(lower, "jimeng"):
		return "ByteDance"
	case strings.HasPrefix(lower, "grok"):
		return "xAI"
	case strings.HasPrefix(lower, "llama"):
		return "Meta"
	case strings.HasPrefix(lower, "mistral"),
		strings.HasPrefix(lower, "codestral"),
		strings.HasPrefix(lower, "pixtral"):
		return "Mistral"
	case strings.HasPrefix(lower, "kling"), strings.HasPrefix(lower, "kolors"):
		return "Kuaishou"
	default:
		return "Other"
	}
}

func InferClientV1ModelInput(modelID, category string) []string {
	if category != "text" {
		return []string{"text"}
	}
	lower := strings.ToLower(strings.TrimSpace(modelID))
	if containsAny(lower,
		"claude-3", "claude-4", "claude-sonnet", "claude-opus", "claude-haiku",
		"gpt-4o", "gpt-4.1", "gpt-4-turbo", "gpt-4-vision", "gpt-5", "gpt-6",
		"o1", "o3", "o4",
		"gemini",
		"qwen-vl", "qwen2.5-vl", "qwen3",
		"glm-4v", "glm-4.5", "glm-4.6", "glm-5",
		"kimi-k2.5",
		"doubao-1.5-vision",
		"grok-2-vision", "grok-3", "grok-4",
	) {
		return []string{"text", "image"}
	}
	return []string{"text"}
}

func InferClientV1ModelReasoning(modelID, category string) bool {
	if category != "text" {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(modelID))
	return containsAny(lower,
		"o1", "o3", "o4",
		"gpt-5",
		"deepseek-r1", "deepseek-reasoner",
		"qwq",
		"claude-3-7", "claude-3.7", "claude-sonnet-4", "claude-opus-4",
		"gemini-2.5", "gemini-3",
		"glm-4.5", "glm-4.6", "glm-5",
		"kimi-k2-thinking",
		"grok-3-mini",
	)
}

func InferClientV1MediaModes(modelID, category string) []string {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	switch category {
	case "image":
		if containsAny(lower, "-t2i", "t2i-") && !containsAny(lower, "-i2i", "i2i-", "edit") {
			return []string{"text-to-image"}
		}
		if containsAny(lower, "-i2i", "i2i-") && !containsAny(lower, "-t2i", "t2i-") {
			return []string{"image-to-image"}
		}
		return []string{"text-to-image", "image-to-image"}
	case "video":
		if containsAny(lower, "-t2v", "t2v-") && !containsAny(lower, "-i2v", "i2v-", "omni") {
			return []string{"text-to-video"}
		}
		if containsAny(lower, "-i2v", "i2v-") && !containsAny(lower, "-t2v", "t2v-", "omni") {
			return []string{"image-to-video"}
		}
		return []string{"text-to-video", "image-to-video", "reference-to-video"}
	default:
		return nil
	}
}

func NormalizeClientV1ModelCatalogConfig(cfg ClientV1ModelCatalogConfig) ClientV1ModelCatalogConfig {
	cfg.ProviderKey = strings.TrimSpace(cfg.ProviderKey)
	if cfg.ProviderKey == "" {
		cfg.ProviderKey = "moulimouli-cloud"
	}
	cfg.DisplayName = strings.TrimSpace(cfg.DisplayName)
	if cfg.DisplayName == "" {
		cfg.DisplayName = "MouliMouli Cloud"
	}
	cfg.Icon = strings.TrimSpace(cfg.Icon)
	cfg.PublicBaseURLOverride = strings.TrimRight(strings.TrimSpace(cfg.PublicBaseURLOverride), "/")
	cfg.FallbackModel = strings.TrimSpace(cfg.FallbackModel)
	if cfg.FallbackModel == "" {
		cfg.FallbackModel = "deepseek-chat"
	}
	if cfg.Models == nil {
		cfg.Models = []ClientV1ModelConfigEntry{}
	}
	out := make([]ClientV1ModelConfigEntry, 0, len(cfg.Models))
	for i, m := range cfg.Models {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		m.ID = id
		if strings.TrimSpace(m.ModelID) == "" {
			m.ModelID = id
		} else {
			m.ModelID = strings.TrimSpace(m.ModelID)
		}
		if strings.TrimSpace(m.Name) == "" {
			m.Name = id
		} else {
			m.Name = strings.TrimSpace(m.Name)
		}
		if strings.TrimSpace(m.API) == "" {
			m.API = "openai-completions"
		} else {
			m.API = strings.TrimSpace(m.API)
		}
		m.Category = NormalizeClientV1Category(m.Category)
		if m.Category == "" {
			m.Category = InferClientV1ModelCategory(m.ModelID, nil, strings.Join(m.Tags, ","), false, false)
		}
		m.Vendor = strings.TrimSpace(m.Vendor)
		if m.Vendor == "" {
			m.Vendor = InferClientV1ModelVendor(m.ModelID, "", "")
		}
		if len(m.MediaModes) == 0 {
			m.MediaModes = InferClientV1MediaModes(m.ModelID, m.Category)
		}
		if len(m.Input) == 0 {
			m.Input = InferClientV1ModelInput(m.ModelID, m.Category)
		}
		if m.ContextWindow <= 0 {
			m.ContextWindow = InferClientV1ContextWindow(m.ModelID)
		}
		if m.SortOrder == 0 {
			m.SortOrder = (i + 1) * 10
		}
		out = append(out, m)
	}
	cfg.Models = out
	return cfg
}

func GetClientV1ModelCatalogConfig() ClientV1ModelCatalogConfig {
	raw, ok := readClientV1OptionJSON(ClientV1OptionModelCatalog)
	if !ok {
		return DefaultClientV1ModelCatalogConfig()
	}
	var cfg ClientV1ModelCatalogConfig
	if err := common.UnmarshalJsonStr(raw, &cfg); err != nil {
		return DefaultClientV1ModelCatalogConfig()
	}
	return NormalizeClientV1ModelCatalogConfig(cfg)
}

func SaveClientV1ModelCatalogConfig(cfg ClientV1ModelCatalogConfig) (ClientV1ModelCatalogConfig, error) {
	normalized := NormalizeClientV1ModelCatalogConfig(cfg)
	if normalized.PublicBaseURLOverride != "" && !IsSafeClientV1HTTPURL(normalized.PublicBaseURLOverride) {
		return ClientV1ModelCatalogConfig{}, errors.New("publicBaseUrlOverride must be an http or https URL")
	}
	if err := writeClientV1OptionJSON(ClientV1OptionModelCatalog, normalized); err != nil {
		return ClientV1ModelCatalogConfig{}, err
	}
	return normalized, nil
}

func DefaultClientV1ProductsConfig() ClientV1ProductsConfig {
	return ClientV1ProductsConfig{
		Products: []ClientV1ProductItem{
			{
				ID:            "moulimouli-desktop",
				Slug:          "desktop",
				Name:          "MouliMouli Agent",
				NameZh:        "MouliMouli Agent",
				Description:   "Local-first AI agent desktop workspace for macOS, Windows, and Linux",
				DescriptionZh: "支持 macOS、Windows 与 Linux 的本地优先 AI Agent 桌面工作台",
				Route:         "/products/desktop",
				Icon:          "desktop",
				Badge:         "Desktop",
				Status:        "available",
				Enabled:       true,
				SortOrder:     10,
			},
			{
				ID:            "moulimouli-aigc",
				Slug:          "aigc",
				Name:          "MouliMouli AIGC",
				NameZh:        "MouliMouli AIGC",
				Description:   "AI storyboard, video, image, and infinite canvas creative studio",
				DescriptionZh: "AI 影视短剧、图片视频与无限画布创作工作台",
				Route:         "/products/aigc",
				Icon:          "aigc",
				Badge:         "AIGC",
				Status:        "coming-soon",
				Enabled:       true,
				SortOrder:     20,
			},
		},
		Desktop: ClientV1DesktopProductConfig{
			LatestVersion:   "0.6.53",
			ReleaseNotesURL: "",
			Tagline:         "One account, unified subscriptions, instant models inside your desktop AI workspace.",
			TaglineZh:       "一个账号、统一订阅、模型即时下发到桌面端 AI 工作台。",
			Downloads: ClientV1DesktopDownloads{
				MacArm64:      "",
				MacX64:        "",
				WinX64:        "",
				LinuxAppImage: "",
			},
			Highlights: []string{
				"One-click browser OAuth PKCE sign-in with zero plaintext token leaks",
				"Live subscription & quota sync via SSE with automatic model catalog delivery",
				"Built-in multi-protocol relay supporting OpenAI, Responses, and Anthropic Claude",
				"Hosted Skills, MCP tools, Plugins, and Bundles marketplace",
			},
			HighlightsZh: []string{
				"浏览器 OAuth PKCE 一键授权登录，零明文 Token 泄露",
				"SSE 实时同步订阅与配额状态，模型清单自动下发到客户端",
				"内置多协议中继，无缝兼容 OpenAI、Responses 与 Anthropic Claude",
				"托管 Skills、MCP 工具、插件与扩展包市场",
			},
		},
	}
}

func IsSafeClientV1HTTPURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != ""
}

func IsSafeClientV1Route(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") && !strings.Contains(trimmed, "\\") {
		return true
	}
	return false
}

func ValidateClientV1ProductsConfig(cfg *ClientV1ProductsConfig) error {
	if cfg == nil {
		return errors.New("products config is nil")
	}
	allowedStatus := []string{"available", "beta", "coming-soon"}
	for i := range cfg.Products {
		p := &cfg.Products[i]
		p.ID = strings.TrimSpace(p.ID)
		p.Slug = strings.TrimSpace(p.Slug)
		p.Name = strings.TrimSpace(p.Name)
		p.NameZh = strings.TrimSpace(p.NameZh)
		p.Route = strings.TrimSpace(p.Route)
		p.ExternalURL = strings.TrimSpace(p.ExternalURL)
		if p.ID == "" || p.Name == "" {
			return errors.New("each product requires id and name")
		}
		if p.Slug == "" {
			p.Slug = p.ID
		}
		if p.NameZh == "" {
			p.NameZh = p.Name
		}
		if !IsSafeClientV1Route(p.Route) {
			return errors.New("product route must be a safe relative path starting with /")
		}
		if !IsSafeClientV1HTTPURL(p.ExternalURL) {
			return errors.New("product externalUrl must use http or https scheme")
		}
		if p.Route == "" && p.ExternalURL == "" {
			return errors.New("each product requires either route or externalUrl")
		}
		if p.Status == "" {
			p.Status = "available"
		}
		if !slices.Contains(allowedStatus, p.Status) {
			return errors.New("product status must be available, beta, or coming-soon")
		}
		if p.Icon == "" {
			p.Icon = "desktop"
		}
	}
	d := &cfg.Desktop
	d.LatestVersion = strings.TrimSpace(d.LatestVersion)
	d.ReleaseNotesURL = strings.TrimSpace(d.ReleaseNotesURL)
	urls := []string{
		d.ReleaseNotesURL,
		d.Downloads.MacArm64,
		d.Downloads.MacX64,
		d.Downloads.WinX64,
		d.Downloads.LinuxAppImage,
		d.Downloads.AndroidApk,
		d.Downloads.IosIpa,
	}
	for _, u := range urls {
		if !IsSafeClientV1HTTPURL(u) {
			return errors.New("desktop download and release notes URLs must use http or https scheme")
		}
	}
	if d.Highlights == nil {
		d.Highlights = []string{}
	}
	if d.HighlightsZh == nil {
		d.HighlightsZh = []string{}
	}
	return nil
}

func GetClientV1ProductsConfig() ClientV1ProductsConfig {
	raw, ok := readClientV1OptionJSON(ClientV1OptionProducts)
	if !ok {
		return DefaultClientV1ProductsConfig()
	}
	var cfg ClientV1ProductsConfig
	if err := common.UnmarshalJsonStr(raw, &cfg); err != nil {
		return DefaultClientV1ProductsConfig()
	}
	if cfg.Products == nil {
		cfg.Products = DefaultClientV1ProductsConfig().Products
	}
	for i := range cfg.Products {
		if cfg.Products[i].ID == "moulimouli-desktop" || cfg.Products[i].Slug == "desktop" {
			if cfg.Products[i].Name == "MouliMouli Desktop" {
				cfg.Products[i].Name = "MouliMouli Agent"
			}
			if cfg.Products[i].NameZh == "MouliMouli 桌面端" {
				cfg.Products[i].NameZh = "MouliMouli Agent"
			}
		}
	}
	if cfg.Desktop.Highlights == nil {
		cfg.Desktop.Highlights = []string{}
	}
	if cfg.Desktop.HighlightsZh == nil {
		cfg.Desktop.HighlightsZh = []string{}
	}
	return cfg
}

func SaveClientV1ProductsConfig(cfg ClientV1ProductsConfig) (ClientV1ProductsConfig, error) {
	if err := ValidateClientV1ProductsConfig(&cfg); err != nil {
		return ClientV1ProductsConfig{}, err
	}
	if err := writeClientV1OptionJSON(ClientV1OptionProducts, cfg); err != nil {
		return ClientV1ProductsConfig{}, err
	}
	return cfg, nil
}

func GetClientV1AnnouncementsConfig() ClientV1AnnouncementsConfig {
	raw, ok := readClientV1OptionJSON(ClientV1OptionAnnouncements)
	if !ok {
		return ClientV1AnnouncementsConfig{Items: []ClientV1Announcement{}}
	}
	var cfg ClientV1AnnouncementsConfig
	if err := common.UnmarshalJsonStr(raw, &cfg); err != nil {
		return ClientV1AnnouncementsConfig{Items: []ClientV1Announcement{}}
	}
	if cfg.Items == nil {
		cfg.Items = []ClientV1Announcement{}
	}
	return cfg
}

func AddClientV1Announcement(title, content, level string) (*ClientV1Announcement, error) {
	title = strings.TrimSpace(title)
	content = strings.TrimSpace(content)
	if title == "" {
		return nil, errors.New("title is required")
	}
	level = strings.ToLower(strings.TrimSpace(level))
	if level != "warning" && level != "critical" {
		level = "info"
	}
	id, err := generateClientV1OpaqueToken()
	if err != nil {
		return nil, err
	}
	if len(id) > 16 {
		id = id[:16]
	}
	item := ClientV1Announcement{
		ID:        id,
		Title:     title,
		Content:   content,
		Level:     level,
		Active:    true,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	cfg := GetClientV1AnnouncementsConfig()
	cfg.Items = append([]ClientV1Announcement{item}, cfg.Items...)
	if err := writeClientV1OptionJSON(ClientV1OptionAnnouncements, cfg); err != nil {
		return nil, err
	}
	return &item, nil
}

func CloseClientV1Announcement(id string) (*ClientV1Announcement, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("announcement id is required")
	}
	cfg := GetClientV1AnnouncementsConfig()
	var found *ClientV1Announcement
	for i := range cfg.Items {
		if cfg.Items[i].ID == id {
			cfg.Items[i].Active = false
			cfg.Items[i].ClosedAt = time.Now().UTC().Format(time.RFC3339)
			copied := cfg.Items[i]
			found = &copied
			break
		}
	}
	if found == nil {
		return nil, errors.New("announcement not found")
	}
	if err := writeClientV1OptionJSON(ClientV1OptionAnnouncements, cfg); err != nil {
		return nil, err
	}
	return found, nil
}
