package service

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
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
		if len(m.Input) == 0 {
			m.Input = []string{"text"}
		}
		if m.ContextWindow <= 0 {
			m.ContextWindow = 128000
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
