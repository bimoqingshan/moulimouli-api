package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	maxCloudAgentToolRounds   = 6
	maxCloudAgentInlineText   = 120_000
	maxCloudAgentFetchBytes   = 512 * 1024
	maxCloudAgentFetchChars   = 16_000
	defaultVideoPollInterval  = 3 * time.Second
	defaultVideoMaxPollWindow = 180 * time.Second
)

// ClientV1CloudAgentRunKey marks in-process relay requests whose lifetime
// belongs to the detached agent, independent of the mobile SSE connection.
type ClientV1CloudAgentRunKey struct{}

// ClientV1AgentMediaOptions carries explicit media generation preferences from mobile clients.
type ClientV1AgentMediaOptions struct {
	ImageModel      string `json:"image_model,omitempty"`
	VideoModel      string `json:"video_model,omitempty"`
	AspectRatio     string `json:"aspect_ratio,omitempty"`
	DurationSeconds int    `json:"duration_seconds,omitempty"`
}

// ClientV1AgentMessage is the normalized chat history passed into Cloud Agent runs.
type ClientV1AgentMessage struct {
	Role        string                    `json:"role"`
	Content     string                    `json:"content"`
	Attachments []ClientV1AgentAttachment `json:"attachments,omitempty"`
}

// ClientV1AgentAttachment mirrors clientV1CloudAttachment for the service layer.
type ClientV1AgentAttachment struct {
	Kind            string `json:"kind"`
	Name            string `json:"name"`
	MimeType        string `json:"mime_type"`
	DataURL         string `json:"data_url,omitempty"`
	TextContent     string `json:"text_content,omitempty"`
	TextStatus      string `json:"text_status,omitempty"`
	AssetID         string `json:"asset_id,omitempty"`
	AssetURL        string `json:"asset_url,omitempty"`
	Title           string `json:"title,omitempty"`
	TaskID          string `json:"task_id,omitempty"`
	Protocol        string `json:"protocol,omitempty"`
	Status          string `json:"status,omitempty"`
	Width           int    `json:"width,omitempty"`
	Height          int    `json:"height,omitempty"`
	DurationSeconds int    `json:"duration_seconds,omitempty"`
	PageCount       int    `json:"page_count,omitempty"`
	PreviewAssetID  string `json:"preview_asset_id,omitempty"`
	PreviewURL      string `json:"preview_url,omitempty"`
	SizeBytes       int64  `json:"size_bytes,omitempty"`
}

// ClientV1AgentRequest defines a single POST /api/v1/cloud-agent/runs invocation.
type ClientV1AgentRequest struct {
	UserID             int                       `json:"-"`
	ConversationID     string                    `json:"conversation_id,omitempty"`
	UserMessageID      string                    `json:"user_message_id,omitempty"`
	AssistantMessageID string                    `json:"assistant_message_id,omitempty"`
	Model              string                    `json:"model,omitempty"`
	Mode               string                    `json:"mode,omitempty"` // agent | image | video | slides
	SystemPrompt       string                    `json:"system_prompt,omitempty"`
	ReasoningEffort    string                    `json:"reasoning_effort,omitempty"`
	EnabledTools       []string                  `json:"enabled_tools,omitempty"`
	WebSearch          *bool                     `json:"web_search,omitempty"`
	MediaOptions       ClientV1AgentMediaOptions `json:"media_options,omitempty"`
	Messages           []ClientV1AgentMessage    `json:"messages"`
	// Optional overrides for deterministic tests.
	PollInterval    time.Duration `json:"-"`
	MaxPollDuration time.Duration `json:"-"`
	RetryDelay      time.Duration `json:"-"`
}

// ClientV1AgentEvent is emitted as a single SSE frame to mobile/web clients.
type ClientV1AgentEvent struct {
	Event string `json:"-"`
	Data  any    `json:"-"`
}

// ClientV1AgentToolCall represents an OpenAI-style function call from the model.
type ClientV1AgentToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// ClientV1AgentCompletionResult is returned by ChatCompletion calls during agent rounds.
type ClientV1AgentCompletionResult struct {
	Content      string
	Reasoning    string
	ToolCalls    []ClientV1AgentToolCall
	FinishReason string
}

// ClientV1AgentLLMRequest is passed to ClientV1AgentBackend.ChatCompletion.
type ClientV1AgentLLMRequest struct {
	Model           string
	Messages        []map[string]any
	Tools           []map[string]any
	ReasoningEffort string
	Stream          bool
	OnText          func(delta string)
	OnReasoning     func(delta string)
}

// ClientV1WebSearchResult is a single web search hit returned to the model.
type ClientV1WebSearchResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

// ClientV1VideoPollResult is returned by PollVideo.
type ClientV1VideoPollResult struct {
	Status     string
	Progress   float64
	VideoBytes []byte
	MimeType   string
	ErrorMsg   string
}

// ClientV1AgentHTTPError carries an upstream status code so RunClientV1CloudAgent
// can detect unsupported-tools 400 responses and fall back cleanly.
type ClientV1AgentHTTPError struct {
	StatusCode int
	Message    string
}

func (e *ClientV1AgentHTTPError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("upstream HTTP %d", e.StatusCode)
}

// ClientV1AgentBackend abstracts LLM, media, asset storage, and web tools so the
// agent loop is cleanly testable without external network calls.
type ClientV1AgentBackend interface {
	ChatCompletion(ctx context.Context, req ClientV1AgentLLMRequest) (*ClientV1AgentCompletionResult, error)
	GenerateImage(ctx context.Context, model, prompt, size string) (data []byte, mimeType string, err error)
	EditImage(ctx context.Context, model, prompt string, imageBytes []byte, imageMime, size string) (data []byte, mimeType string, err error)
	SubmitVideo(ctx context.Context, model, prompt, aspectRatio string, durationSec int, refImageBytes []byte, refImageMime, refImageURL string) (taskID, protocol string, err error)
	PollVideo(ctx context.Context, taskID, protocol string) (*ClientV1VideoPollResult, error)
	WebSearch(ctx context.Context, query string, maxResults int) ([]ClientV1WebSearchResult, error)
	WebFetch(ctx context.Context, rawURL string) (title string, text string, err error)
	SaveAsset(userID int, convID, kind, name, mimeType string, data []byte, meta map[string]any) (assetID, assetURL string, err error)
	LoadUserAsset(userID int, assetID string) (data []byte, mimeType string, err error)
	SignAssetURL(userID int, assetID string) string
	BuildDocument(ctx context.Context, req ClientV1DocumentRequest) (*ClientV1DocumentOutput, error)
	ListCatalogModels(userID int) (imageModels, videoModels []string)
}

const slidesSystemPromptAddon = `
When the user asks for a presentation, slides, deck, or PPT, call the create_pptx tool to produce a REAL editable .pptx file with a synchronized mobile swipeable preview:
- Pick a cohesive theme: midnight, corporate_blue, minimal_light, warm_editorial, or forest_green.
- Vary slide layouts using bullets, two-column comparisons (left_column/right_column), KPI metrics, tables, and speaker notes.
- If helpful, you may call generate_image first and pass its asset_id as cover_image_asset_id or slide image_asset_id to embed custom visuals.
- Keep each slide concise, executive-ready, and visually balanced.
- If the user later asks to revise a specific slide, call create_pptx again with the updated full deck.
- After calling create_pptx, briefly summarize the slides created.`

const agentSystemPromptAddon = `
You are MouliMouli, a pure agentic multimodal AI assistant. You autonomously decide when to answer directly and when to invoke tools so users never have to toggle modes manually.
- Use generate_image immediately when the user asks in natural language to create, draw, design, or illustrate an image (e.g. "帮我生成一张...", "画一只...", "generate an image of..."). Expand brief user requests into a vivid, detailed visual prompt yourself. NEVER say you cannot generate images directly and NEVER tell the user to go use Midjourney, DALL·E, Stable Diffusion, or other external tools when generate_image is available.
- Use edit_image immediately when the user wants to modify, restyle, add elements to, or edit an attached image or a previously generated image from the conversation history (pass reference_image_asset_id when referring to an earlier image). Unless the user asks to change the framing, preserve the original image's aspect ratio (e.g., pass aspect_ratio="9:16" if the original was 9:16).
- Use generate_video immediately when the user asks to generate or animate a video (e.g. "生成一个视频...", "让它动起来", "做成视频"). Expand brief requests into a clear motion and scene prompt. When animating an earlier image from history, pass reference_image_asset_id or set use_reference_image=true. NEVER claim you cannot generate videos when generate_video is available.
- Use create_pptx when the user asks for a presentation, slides, deck, or PPT:
  - Pick a cohesive theme: midnight, corporate_blue, minimal_light, warm_editorial, or forest_green.
  - Vary slide layouts using bullets, two-column comparisons (left_column/right_column), KPI metrics, tables, and speaker notes.
  - If helpful, call generate_image first and pass its asset_id as cover_image_asset_id or slide image_asset_id to embed custom visuals.
  - Keep each slide concise, executive-ready, and visually balanced; if revising a slide later, call create_pptx again with the updated full deck.
- Use create_docx when the user asks for a Word document, report, proposal, or contract.
- Use create_xlsx when the user asks for an Excel spreadsheet, budget, table, or data tracker.
- Use create_pdf when the user asks to export a formatted PDF document.
- Use web_search and web_fetch when asked for current facts, news, pricing, documentation, or live web pages.
- Use render_artifact for interactive HTML pages, SVG illustrations, or quick charts.
Always answer concisely in the user's language. When history messages include asset_id annotations like [Image asset_id=...], reuse those IDs naturally in follow-up edits, animations, or slide decks.`

const defaultAgentLLMRetryDelay = 1200 * time.Millisecond

func isRetryableAgentLLMError(err error) bool {
	var httpErr *ClientV1AgentHTTPError
	if !errors.As(err, &httpErr) {
		return false
	}
	switch httpErr.StatusCode {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func isUnsupportedToolsError(err error) bool {
	var httpErr *ClientV1AgentHTTPError
	if !errors.As(err, &httpErr) {
		return false
	}
	if httpErr.StatusCode != http.StatusBadRequest && httpErr.StatusCode != http.StatusUnprocessableEntity {
		return false
	}
	lower := strings.ToLower(httpErr.Message)
	return strings.Contains(lower, "tool") ||
		strings.Contains(lower, "function") ||
		strings.Contains(lower, "unsupported") ||
		strings.Contains(lower, "not support")
}

func aspectRatioToImageSize(aspect string) string {
	switch strings.TrimSpace(aspect) {
	case "16:9":
		return "1536x1024"
	case "9:16":
		return "1024x1536"
	case "4:3":
		return "1024x768"
	case "3:4":
		return "768x1024"
	default:
		return "1024x1024"
	}
}

func normalizeAgentMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "image":
		return "image"
	case "video":
		return "video"
	case "slides":
		return "slides"
	default:
		return "agent"
	}
}

func latestUserMessage(messages []ClientV1AgentMessage) (ClientV1AgentMessage, bool) {
	for i := len(messages) - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(messages[i].Role), "user") {
			return messages[i], true
		}
	}
	return ClientV1AgentMessage{}, false
}

func extractImageBytesFromAttachment(backend ClientV1AgentBackend, userID int, att ClientV1AgentAttachment) ([]byte, string, error) {
	raw := strings.TrimSpace(att.DataURL)
	if strings.HasPrefix(raw, "data:") {
		comma := strings.Index(raw, ",")
		if comma > 0 {
			header := raw[5:comma]
			mimeType := att.MimeType
			if semi := strings.Index(header, ";"); semi >= 0 {
				mimeType = strings.TrimSpace(header[:semi])
			} else if strings.TrimSpace(header) != "" {
				mimeType = strings.TrimSpace(header)
			}
			if strings.Contains(header, ";base64") {
				decoded, err := base64.StdEncoding.DecodeString(raw[comma+1:])
				if err != nil {
					return nil, "", err
				}
				return decoded, mimeType, nil
			}
		}
	}
	if att.AssetID != "" {
		return backend.LoadUserAsset(userID, att.AssetID)
	}
	return nil, "", errors.New("no image data available")
}

func isImageAttachment(att ClientV1AgentAttachment) bool {
	return strings.EqualFold(strings.TrimSpace(att.Kind), "image") ||
		strings.HasPrefix(strings.ToLower(strings.TrimSpace(att.MimeType)), "image/")
}

func findReferenceImage(
	backend ClientV1AgentBackend,
	userID int,
	messages []ClientV1AgentMessage,
	preferredAssetID string,
	allowHistoryFallback bool,
) ([]byte, string, string, bool) {
	if assetID := strings.TrimSpace(preferredAssetID); assetID != "" {
		if data, mimeType, err := backend.LoadUserAsset(userID, assetID); err == nil && len(data) > 0 {
			if mimeType == "" {
				mimeType = "image/png"
			}
			return data, mimeType, assetID, true
		}
	}
	if userMsg, ok := latestUserMessage(messages); ok {
		for _, att := range userMsg.Attachments {
			if isImageAttachment(att) {
				if data, mimeType, err := extractImageBytesFromAttachment(backend, userID, att); err == nil && len(data) > 0 {
					if mimeType == "" {
						mimeType = "image/png"
					}
					return data, mimeType, strings.TrimSpace(att.AssetID), true
				}
			}
		}
	}
	if !allowHistoryFallback {
		return nil, "", "", false
	}
	for i := len(messages) - 1; i >= 0; i-- {
		for j := len(messages[i].Attachments) - 1; j >= 0; j-- {
			att := messages[i].Attachments[j]
			if !isImageAttachment(att) {
				continue
			}
			if data, mimeType, err := extractImageBytesFromAttachment(backend, userID, att); err == nil && len(data) > 0 {
				if mimeType == "" {
					mimeType = "image/png"
				}
				return data, mimeType, strings.TrimSpace(att.AssetID), true
			}
		}
	}
	return nil, "", "", false
}

func resolveVideoReferenceImage(
	backend ClientV1AgentBackend,
	req ClientV1AgentRequest,
	preferredAssetID string,
	allowHistoryFallback bool,
) (refBytes []byte, refMime string, refURL string) {
	data, mimeType, assetID, ok := findReferenceImage(backend, req.UserID, req.Messages, preferredAssetID, allowHistoryFallback)
	if !ok {
		return nil, "", ""
	}
	if mimeType == "" {
		mimeType = "image/png"
	}
	if assetID != "" {
		if signed := strings.TrimSpace(backend.SignAssetURL(req.UserID, assetID)); signed != "" {
			return data, mimeType, signed
		}
	}
	if len(data) > 0 {
		name := "video-ref" + imageExtension(mimeType)
		if _, savedURL, err := backend.SaveAsset(req.UserID, req.ConversationID, "image", name, mimeType, data, map[string]any{
			"purpose": "video_reference",
		}); err == nil && strings.TrimSpace(savedURL) != "" {
			return data, mimeType, strings.TrimSpace(savedURL)
		}
	}
	return data, mimeType, ""
}

type mediaVendorAlias struct {
	key      string
	triggers []string
	tokens   []string
}

var videoVendorAliases = []mediaVendorAlias{
	{key: "minimax", triggers: []string{"minimax", "海螺", "hailuo"}, tokens: []string{"minimax", "hailuo"}},
	{key: "kling", triggers: []string{"kling", "可灵"}, tokens: []string{"kling"}},
	{key: "seedance", triggers: []string{"seedance", "即梦", "豆包", "jimeng"}, tokens: []string{"seedance", "jimeng"}},
	{key: "vidu", triggers: []string{"vidu"}, tokens: []string{"vidu"}},
	{key: "wan", triggers: []string{"happywan", "wan", "万相", "通义"}, tokens: []string{"wan", "happywan"}},
	{key: "pixverse", triggers: []string{"pixverse"}, tokens: []string{"pixverse"}},
	{key: "muse", triggers: []string{"muse"}, tokens: []string{"muse"}},
	{key: "sora", triggers: []string{"sora"}, tokens: []string{"sora"}},
	{key: "veo", triggers: []string{"veo"}, tokens: []string{"veo"}},
	{key: "magi", triggers: []string{"magi"}, tokens: []string{"magi"}},
}

var imageVendorAliases = []mediaVendorAlias{
	{key: "nano-banana", triggers: []string{"nano-banana", "nanobanana", "nano banana", "banana", "香蕉", "gemini"}, tokens: []string{"nanobanana", "banana", "gemini"}},
	{key: "gpt-image", triggers: []string{"gpt-image", "gptimage", "gpt image", "openai", "gpt"}, tokens: []string{"gptimage", "gpt"}},
	{key: "seedream", triggers: []string{"seedream", "即梦"}, tokens: []string{"seedream"}},
	{key: "flux", triggers: []string{"flux"}, tokens: []string{"flux"}},
	{key: "midjourney", triggers: []string{"midjourney", "mj"}, tokens: []string{"midjourney", "mj"}},
}

func normalizeModelToken(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if r == '-' || r == '_' || r == ' ' || r == '\t' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func containsAliasTrigger(lowerText, normText, trigger string) bool {
	t := strings.ToLower(strings.TrimSpace(trigger))
	if t == "" {
		return false
	}
	allASCII := true
	for i := 0; i < len(t); i++ {
		if t[i] >= 128 {
			allASCII = false
			break
		}
	}
	if !allASCII {
		return strings.Contains(lowerText, t)
	}
	// Short ASCII aliases like "mj", "wan", "veo", "gpt" require word boundaries to avoid false hits.
	if len(t) <= 3 {
		start := 0
		for {
			idx := strings.Index(lowerText[start:], t)
			if idx < 0 {
				return false
			}
			abs := start + idx
			leftOK := abs == 0 || !isASCIIAlphaNum(lowerText[abs-1])
			end := abs + len(t)
			rightOK := end == len(lowerText) || !isASCIIAlphaNum(lowerText[end])
			if leftOK && rightOK {
				return true
			}
			start = abs + len(t)
		}
	}
	if strings.Contains(lowerText, t) {
		return true
	}
	return strings.Contains(normText, normalizeModelToken(t))
}

func scoreMediaCandidate(candidate, cue string) int {
	lowerCand := strings.ToLower(candidate)
	lowerCue := strings.ToLower(cue)
	wants15s := containsAny(lowerCue, "15s", "15秒", "15 sec", "15 second")
	wantsQuality := containsAny(lowerCue, "quality", "高清", "高质量", "高画质", "精品", "pro")
	wantsFast := containsAny(lowerCue, "fast", "快速", "极速", "flash", "lite")

	score := 0
	if wants15s {
		if strings.Contains(lowerCand, "15s") {
			score += 50
		}
	} else if strings.Contains(lowerCand, "15s") {
		score -= 20
	}

	if wantsQuality {
		if containsAny(lowerCand, "quality", "pro") {
			score += 40
		}
		if containsAny(lowerCand, "fast", "flash", "lite") {
			score -= 10
		}
	} else if wantsFast {
		if containsAny(lowerCand, "fast", "flash", "lite") {
			score += 40
		}
	} else {
		if containsAny(lowerCand, "fast", "flash") {
			score += 15
		}
	}
	return score
}

func matchMediaModelInText(kind, query, variantCue string, available []string) string {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" || len(available) == 0 {
		return ""
	}
	lowerQ := strings.ToLower(trimmed)
	normQ := normalizeModelToken(trimmed)

	// 1. Exact or normalized exact match
	for _, cand := range available {
		c := strings.TrimSpace(cand)
		if c != "" && (strings.EqualFold(c, trimmed) || (normQ != "" && normalizeModelToken(c) == normQ)) {
			return c
		}
	}

	// 2. Direct model ID mentioned in text (prefer longest matching ID)
	bestDirect := ""
	bestLen := 0
	for _, cand := range available {
		c := strings.TrimSpace(cand)
		if c == "" {
			continue
		}
		lc := strings.ToLower(c)
		nc := normalizeModelToken(c)
		if (len(lc) >= 4 && strings.Contains(lowerQ, lc)) || (len(nc) >= 5 && strings.Contains(normQ, nc)) {
			if len(c) > bestLen {
				bestDirect = c
				bestLen = len(c)
			}
		}
	}
	if bestDirect != "" {
		return bestDirect
	}

	// 3. Vendor alias table + multi-candidate scoring
	aliases := imageVendorAliases
	if kind == "video" {
		aliases = videoVendorAliases
	}
	var matched []string
	seen := make(map[string]struct{})
	for _, alias := range aliases {
		hit := false
		for _, trig := range alias.triggers {
			if containsAliasTrigger(lowerQ, normQ, trig) {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		for _, cand := range available {
			c := strings.TrimSpace(cand)
			if c == "" {
				continue
			}
			nc := normalizeModelToken(c)
			for _, tok := range alias.tokens {
				if strings.Contains(nc, normalizeModelToken(tok)) {
					if _, dup := seen[c]; !dup {
						seen[c] = struct{}{}
						matched = append(matched, c)
					}
					break
				}
			}
		}
	}
	if len(matched) == 0 {
		// 4. Generic substring fallback for single-token requested model names (e.g. "flux", "seedance")
		if len(normQ) >= 3 && !strings.Contains(trimmed, " ") {
			for _, cand := range available {
				c := strings.TrimSpace(cand)
				if c != "" && strings.Contains(normalizeModelToken(c), normQ) {
					matched = append(matched, c)
				}
			}
		}
	}
	if len(matched) == 0 {
		return ""
	}
	cue := strings.TrimSpace(trimmed + " " + variantCue)
	best := matched[0]
	bestScore := scoreMediaCandidate(best, cue)
	for _, cand := range matched[1:] {
		s := scoreMediaCandidate(cand, cue)
		if s > bestScore {
			best = cand
			bestScore = s
		}
	}
	return best
}

func resolveMediaModel(kind, requested, userText, explicitDefault string, available []string) string {
	if reqModel := strings.TrimSpace(requested); reqModel != "" {
		if m := matchMediaModelInText(kind, reqModel, userText, available); m != "" {
			return m
		}
		if len(available) == 0 {
			return reqModel
		}
	}
	if strings.TrimSpace(userText) != "" {
		if m := matchMediaModelInText(kind, userText, userText, available); m != "" {
			return m
		}
	}
	return pickMediaModel(explicitDefault, available, "")
}

func pickMediaModel(explicit string, available []string, fallback string) string {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return trimmed
	}
	if len(available) > 0 && strings.TrimSpace(available[0]) != "" {
		return strings.TrimSpace(available[0])
	}
	return fallback
}

func formatMediaModelCatalogPrompt(imageModels, videoModels []string, opts ClientV1AgentMediaOptions) string {
	var lines []string
	capList := func(models []string) string {
		if len(models) > 30 {
			return strings.Join(models[:30], ", ")
		}
		return strings.Join(models, ", ")
	}
	if len(imageModels) > 0 {
		def := pickMediaModel(opts.ImageModel, imageModels, "")
		lines = append(lines, fmt.Sprintf("- Image models (default: %s): %s", def, capList(imageModels)))
	}
	if len(videoModels) > 0 {
		def := pickMediaModel(opts.VideoModel, videoModels, "")
		lines = append(lines, fmt.Sprintf("- Video models (default: %s): %s", def, capList(videoModels)))
	}
	if len(lines) == 0 {
		return ""
	}
	return "Available media models on this server:\n" +
		strings.Join(lines, "\n") +
		"\nWhen the user explicitly asks for a specific model or vendor (e.g. minimax/海螺, kling/可灵, seedance, nano-banana, gpt-image), pass the matching exact model ID in the tool's `model` parameter. Otherwise omit `model` to use the configured default."
}

func imageExtension(mimeType string) string {
	lower := strings.ToLower(mimeType)
	switch {
	case strings.Contains(lower, "jpeg"), strings.Contains(lower, "jpg"):
		return ".jpg"
	case strings.Contains(lower, "webp"):
		return ".webp"
	default:
		return ".png"
	}
}

func toolCallID(prefix string, seq int) string {
	return fmt.Sprintf("call_%s_%d_%d", prefix, time.Now().UnixMilli(), seq)
}

func buildEnabledToolSet(req ClientV1AgentRequest, hasImageModel, hasVideoModel bool) map[string]bool {
	all := map[string]bool{
		"generate_image":  hasImageModel || strings.TrimSpace(req.MediaOptions.ImageModel) != "",
		"edit_image":      hasImageModel || strings.TrimSpace(req.MediaOptions.ImageModel) != "",
		"generate_video":  hasVideoModel || strings.TrimSpace(req.MediaOptions.VideoModel) != "",
		"web_search":      true,
		"web_fetch":       true,
		"render_artifact": true,
		"create_pptx":     true,
		"create_docx":     true,
		"create_xlsx":     true,
		"create_pdf":      true,
	}
	if len(req.EnabledTools) > 0 {
		filtered := make(map[string]bool, len(req.EnabledTools))
		for _, name := range req.EnabledTools {
			n := strings.ToLower(strings.TrimSpace(name))
			if n != "" {
				filtered[n] = true
			}
		}
		all = filtered
	}
	if req.WebSearch != nil && !*req.WebSearch {
		all["web_search"] = false
		all["web_fetch"] = false
	}
	return all
}

func openAIToolDefinitions(enabled map[string]bool) []map[string]any {
	var tools []map[string]any
	add := func(name, desc string, props map[string]any, required []string) {
		if !enabled[name] {
			return
		}
		schema := map[string]any{
			"type":       "object",
			"properties": props,
		}
		if len(required) > 0 {
			schema["required"] = required
		}
		tools = append(tools, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        name,
				"description": desc,
				"parameters":  schema,
			},
		})
	}
	add("generate_image", "Generate a new image from a detailed visual prompt.", map[string]any{
		"prompt":       map[string]any{"type": "string", "description": "Detailed image generation prompt."},
		"aspect_ratio": map[string]any{"type": "string", "enum": []string{"1:1", "16:9", "9:16", "4:3", "3:4"}},
		"model":        map[string]any{"type": "string", "description": "Optional image model ID only when explicitly requested by the user."},
	}, []string{"prompt"})
	add("edit_image", "Edit or restyle an image attached by the user or previously generated in this conversation.", map[string]any{
		"prompt":                   map[string]any{"type": "string", "description": "Clear edit instruction."},
		"aspect_ratio":             map[string]any{"type": "string", "enum": []string{"1:1", "16:9", "9:16", "4:3", "3:4"}},
		"reference_image_asset_id": map[string]any{"type": "string", "description": "Optional asset_id of an earlier image in chat history to edit."},
		"model":                    map[string]any{"type": "string", "description": "Optional image model ID only when explicitly requested by the user."},
	}, []string{"prompt"})
	add("generate_video", "Generate a short AI video clip from a prompt (and optional reference image attached by the user or referenced from chat history).", map[string]any{
		"prompt":                   map[string]any{"type": "string", "description": "Detailed video motion and scene prompt."},
		"aspect_ratio":             map[string]any{"type": "string", "enum": []string{"16:9", "9:16", "1:1"}},
		"duration_seconds":         map[string]any{"type": "integer", "enum": []int{5, 10, 15}},
		"reference_image_asset_id": map[string]any{"type": "string", "description": "Optional asset_id of an earlier image in chat history to animate."},
		"use_reference_image":      map[string]any{"type": "boolean", "description": "Set true when animating the most recent image from the conversation."},
		"model":                    map[string]any{"type": "string", "description": "Optional video model ID only when explicitly requested by the user."},
	}, []string{"prompt"})
	add("web_search", "Search the live web for recent facts, news, documentation, or product info.", map[string]any{
		"query":       map[string]any{"type": "string", "description": "Search query."},
		"max_results": map[string]any{"type": "integer", "description": "Max results (1-8)."},
	}, []string{"query"})
	add("web_fetch", "Fetch and extract readable text from a public http/https URL.", map[string]any{
		"url": map[string]any{"type": "string", "description": "Public http or https URL."},
	}, []string{"url"})
	add("render_artifact", "Render a rich interactive visual artifact in chat: html page, slides deck, svg graphic, or chart.", map[string]any{
		"artifact_type": map[string]any{"type": "string", "enum": []string{"html", "slides", "svg", "chart", "mermaid"}},
		"title":         map[string]any{"type": "string", "description": "Short human-readable title."},
		"content":       map[string]any{"type": "string", "description": "Complete self-contained HTML, SVG, Mermaid, or chart JSON spec."},
	}, []string{"artifact_type", "title", "content"})
	add("create_pptx", "Create a real editable PowerPoint (.pptx) presentation with a synchronized mobile preview.", map[string]any{
		"title":                map[string]any{"type": "string", "description": "Deck title."},
		"subtitle":             map[string]any{"type": "string", "description": "Cover subtitle."},
		"author":               map[string]any{"type": "string", "description": "Optional author label."},
		"theme":                map[string]any{"type": "string", "enum": []string{"midnight", "corporate_blue", "minimal_light", "warm_editorial", "forest_green"}},
		"cover_image_asset_id": map[string]any{"type": "string", "description": "Optional image asset_id from generate_image to embed on cover."},
		"slides": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":          map[string]any{"type": "string"},
					"subtitle":       map[string]any{"type": "string"},
					"bullets":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"left_column":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"right_column":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"metrics":        map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"label": map[string]any{"type": "string"}, "value": map[string]any{"type": "string"}, "note": map[string]any{"type": "string"}}}},
					"table":          map[string]any{"type": "object", "properties": map[string]any{"headers": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "rows": map[string]any{"type": "array", "items": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}}},
					"image_asset_id": map[string]any{"type": "string"},
					"notes":          map[string]any{"type": "string"},
				},
			},
		},
	}, []string{"title", "slides"})
	add("create_docx", "Create a real editable Word (.docx) document with a mobile reading preview.", map[string]any{
		"title":    map[string]any{"type": "string"},
		"subtitle": map[string]any{"type": "string"},
		"author":   map[string]any{"type": "string"},
		"sections": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"heading":    map[string]any{"type": "string"},
					"level":      map[string]any{"type": "integer"},
					"paragraphs": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"bullets":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"table":      map[string]any{"type": "object", "properties": map[string]any{"headers": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "rows": map[string]any{"type": "array", "items": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}}},
				},
			},
		},
	}, []string{"title", "sections"})
	add("create_xlsx", "Create a real Excel (.xlsx) workbook with styled headers, formulas, and a tabbed mobile preview.", map[string]any{
		"title": map[string]any{"type": "string"},
		"sheets": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":          map[string]any{"type": "string"},
					"headers":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"rows":          map[string]any{"type": "array", "items": map[string]any{"type": "array"}},
					"summary_row":   map[string]any{"type": "array"},
					"freeze_header": map[string]any{"type": "boolean"},
				},
			},
		},
	}, []string{"title", "sheets"})
	add("create_pdf", "Create a real formatted PDF (.pdf) document with CJK font support and mobile preview.", map[string]any{
		"title":    map[string]any{"type": "string"},
		"subtitle": map[string]any{"type": "string"},
		"html":     map[string]any{"type": "string", "description": "Optional complete HTML document."},
		"sections": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"heading":    map[string]any{"type": "string"},
					"paragraphs": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"bullets":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
			},
		},
	}, []string{"title"})
	return tools
}

func buildLLMMessages(systemPrompt string, messages []ClientV1AgentMessage) []map[string]any {
	out := make([]map[string]any, 0, len(messages)+1)
	if strings.TrimSpace(systemPrompt) != "" {
		out = append(out, map[string]any{"role": "system", "content": strings.TrimSpace(systemPrompt)})
	}
	for _, msg := range messages {
		role := strings.ToLower(strings.TrimSpace(msg.Role))
		if role != "user" && role != "assistant" && role != "system" {
			continue
		}
		text := msg.Content
		var textAtts []string
		var imgURLs []string
		seenAssets := make(map[string]struct{})
		for _, att := range msg.Attachments {
			if strings.TrimSpace(att.TextContent) != "" {
				label := "Attachment"
				if att.TextStatus == "partial" {
					label = "Partial attachment text"
				}
				textAtts = append(textAtts, fmt.Sprintf("[%s: %s]\n%s", label, att.Name, att.TextContent))
			} else if att.TextStatus != "" {
				textAtts = append(textAtts, fmt.Sprintf("[Attachment: %s, no readable text supplied]", att.Name))
			}
			if aid := strings.TrimSpace(att.AssetID); aid != "" {
				if _, dup := seenAssets[aid]; !dup {
					seenAssets[aid] = struct{}{}
					label := strings.TrimSpace(att.Kind)
					if label == "" {
						label = "asset"
					}
					label = strings.ToUpper(label[:1]) + label[1:]
					title := strings.TrimSpace(att.Title)
					if title == "" {
						title = strings.TrimSpace(att.Name)
					}
					if title != "" {
						textAtts = append(textAtts, fmt.Sprintf("[%s asset_id=%s, title=%q]", label, aid, title))
					} else {
						textAtts = append(textAtts, fmt.Sprintf("[%s asset_id=%s]", label, aid))
					}
				}
			}
			if role == "user" && strings.HasPrefix(strings.TrimSpace(att.DataURL), "data:image/") {
				imgURLs = append(imgURLs, strings.TrimSpace(att.DataURL))
			}
		}
		if len(textAtts) > 0 {
			joined := strings.Join(textAtts, "\n\n")
			if strings.TrimSpace(text) == "" {
				text = joined
			} else {
				text = text + "\n\n" + joined
			}
		}
		if role == "user" && len(imgURLs) > 0 {
			parts := []map[string]any{
				{"type": "text", "text": func() string {
					if strings.TrimSpace(text) == "" {
						return "Please inspect the attached image."
					}
					return text
				}()},
			}
			for _, u := range imgURLs {
				parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": u}})
			}
			out = append(out, map[string]any{"role": role, "content": parts})
			continue
		}
		out = append(out, map[string]any{"role": role, "content": text})
	}
	return out
}

var (
	reVideoDurationSec = regexp.MustCompile(`(?i)(\d{1,2})\s*(?:秒|s\b|sec\b|seconds?\b)`)
)

func detectAspectRatioFromText(text string) string {
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "9:16"), strings.Contains(lower, "9：16"), strings.Contains(lower, "竖屏"), strings.Contains(lower, "竖版"), strings.Contains(lower, "portrait"):
		return "9:16"
	case strings.Contains(lower, "16:9"), strings.Contains(lower, "16：9"), strings.Contains(lower, "横屏"), strings.Contains(lower, "横版"), strings.Contains(lower, "landscape"):
		return "16:9"
	case strings.Contains(lower, "4:3"), strings.Contains(lower, "4：3"):
		return "4:3"
	case strings.Contains(lower, "3:4"), strings.Contains(lower, "3：4"):
		return "3:4"
	case strings.Contains(lower, "1:1"), strings.Contains(lower, "1：1"), strings.Contains(lower, "方形"), strings.Contains(lower, "正方形"), strings.Contains(lower, "头像"):
		return "1:1"
	default:
		return ""
	}
}

func detectDurationFromText(text string) int {
	if m := reVideoDurationSec.FindStringSubmatch(text); len(m) > 1 {
		n := 0
		for _, ch := range m[1] {
			n = n*10 + int(ch-'0')
		}
		if n >= 13 {
			return 15
		}
		if n >= 8 {
			return 10
		}
		if n > 0 {
			return 5
		}
	}
	return 0
}

func containsPriorImageCue(text string) bool {
	lower := strings.ToLower(text)
	return containsAny(lower, "这张图", "那张图", "刚才", "上一张", "它", "动起来", "this image", "that image", "animate")
}

// detectDirectMediaIntent detects explicit image/video generation or edit requests
// in natural language so pure-agent chats still work when a relay drops or rejects tools.
func detectDirectMediaIntent(text string) (kind string, aspectRatio string, durationSec int, wantsPriorImage bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", "", 0, false
	}
	lower := strings.ToLower(trimmed)
	ratio := detectAspectRatioFromText(trimmed)
	prior := containsPriorImageCue(trimmed)

	// Check video first so "把这张图做成视频" routes to video instead of image.
	videoPhrases := []string{
		"生成视频", "生成一段视频", "生成一个视频", "做一个视频", "做一段视频",
		"制作视频", "拍一段视频", "视频生成", "让它动起来", "让这张图动起来",
		"变成视频", "转成视频", "做成视频", "动画视频",
		"generate a video", "generate video", "make a video", "create a video", "animate this",
	}
	if containsAny(lower, videoPhrases...) {
		return "video", ratio, detectDurationFromText(trimmed), prior
	}
	if strings.Contains(lower, "视频") && containsAny(lower, "帮我生成", "给我生成", "生成", "制作", "做一个", "做一段", "合成") &&
		!containsAny(lower, "什么是", "怎么理解", "原理", "教程", "推荐", "工具") {
		return "video", ratio, detectDurationFromText(trimmed), prior
	}

	imagePhrases := []string{
		"生图", "生成图片", "生成一张", "生成图像", "生成插画", "生成海报", "生成壁纸",
		"画一张", "画一只", "画一个", "画一幅", "帮我画", "给我画", "绘制一张", "绘制一幅",
		"改一下这张图", "把这张图改成", "给它戴上", "把背景换成", "换成",
		"generate an image", "generate image", "draw a", "draw an", "create an image", "edit this image",
	}
	if containsAny(lower, imagePhrases...) {
		// Avoid false triggers on pure Q&A about "什么是生图".
		if containsAny(lower, "什么是", "原理", "怎么用", "有哪些") && !containsAny(lower, "帮我", "给我", "生成一张", "画一", "绘制", "generate an image", "draw a") {
			return "", "", 0, false
		}
		if strings.Contains(lower, "换成") && !containsAny(lower, "背景", "风格", "图", "照片", "戴上") {
			return "", "", 0, false
		}
		return "image", ratio, 0, prior
	}
	return "", "", 0, false
}

func looksLikeMediaCapabilityRefusal(content string) bool {
	lower := strings.ToLower(strings.TrimSpace(content))
	if lower == "" {
		return false
	}
	return containsAny(
		lower,
		"无法直接生成图片", "不能直接生成图片", "无法生成图片", "不能生成图片",
		"无法直接生成视频", "不能直接生成视频", "无法生成视频", "不能生成视频",
		"作为文本模型", "作为ai文本", "不支持直接生成图片", "不支持直接生成视频",
		"cannot generate images", "can't generate images", "unable to generate images",
		"cannot create images", "can't create images", "unable to create images",
		"cannot generate videos", "can't generate videos", "unable to generate videos",
	)
}

func tryFallbackMediaIntent(
	ctx context.Context,
	backend ClientV1AgentBackend,
	req ClientV1AgentRequest,
	imageModels, videoModels []string,
	emit func(ClientV1AgentEvent),
) (bool, error) {
	userMsg, ok := latestUserMessage(req.Messages)
	if !ok {
		return false, nil
	}
	kind, ratio, duration, wantsPrior := detectDirectMediaIntent(userMsg.Content)
	if kind == "image" && (len(imageModels) > 0 || strings.TrimSpace(req.MediaOptions.ImageModel) != "") {
		nextReq := req
		if ratio != "" {
			nextReq.MediaOptions.AspectRatio = ratio
		}
		return true, runDirectImageMode(ctx, backend, nextReq, imageModels, emit, wantsPrior)
	}
	if kind == "video" && (len(videoModels) > 0 || strings.TrimSpace(req.MediaOptions.VideoModel) != "") {
		nextReq := req
		if ratio != "" {
			nextReq.MediaOptions.AspectRatio = ratio
		}
		if duration > 0 {
			nextReq.MediaOptions.DurationSeconds = duration
		}
		return true, runDirectVideoMode(ctx, backend, nextReq, videoModels, emit, wantsPrior)
	}
	return false, nil
}

// RunClientV1CloudAgent executes an explicit media/slides action or an L1 multi-turn
// OpenAI tool-calling loop, streaming structured events via emit.
func RunClientV1CloudAgent(
	ctx context.Context,
	backend ClientV1AgentBackend,
	req ClientV1AgentRequest,
	emit func(ClientV1AgentEvent),
) error {
	mode := normalizeAgentMode(req.Mode)
	imageModels, videoModels := backend.ListCatalogModels(req.UserID)

	if mode == "image" {
		return runDirectImageMode(ctx, backend, req, imageModels, emit, false)
	}
	if mode == "video" {
		return runDirectVideoMode(ctx, backend, req, videoModels, emit, false)
	}

	systemPrompt := strings.TrimSpace(req.SystemPrompt)
	if mode == "slides" {
		if systemPrompt == "" {
			systemPrompt = strings.TrimSpace(slidesSystemPromptAddon)
		} else {
			systemPrompt = systemPrompt + "\n\n" + strings.TrimSpace(slidesSystemPromptAddon)
		}
	} else {
		if systemPrompt == "" {
			systemPrompt = strings.TrimSpace(agentSystemPromptAddon)
		} else {
			systemPrompt = systemPrompt + "\n\n" + strings.TrimSpace(agentSystemPromptAddon)
		}
	}
	if catalogPrompt := formatMediaModelCatalogPrompt(imageModels, videoModels, req.MediaOptions); catalogPrompt != "" {
		systemPrompt = systemPrompt + "\n\n" + catalogPrompt
	}

	enabledTools := buildEnabledToolSet(req, len(imageModels) > 0, len(videoModels) > 0)
	if mode == "slides" {
		enabledTools["render_artifact"] = true
	}
	tools := openAIToolDefinitions(enabledTools)
	llmMessages := buildLLMMessages(systemPrompt, req.Messages)

	emittedArtifact := false
	wrappedEmit := func(ev ClientV1AgentEvent) {
		if ev.Event == "artifact" {
			emittedArtifact = true
		}
		emit(ev)
	}
	retryDelay := req.RetryDelay
	if retryDelay <= 0 {
		retryDelay = defaultAgentLLMRetryDelay
	}

	toolSeq := 0
	for round := 0; round < maxCloudAgentToolRounds; round++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		var (
			res *ClientV1AgentCompletionResult
			err error
		)
		for attempt := 0; attempt < 2; attempt++ {
			res, err = backend.ChatCompletion(ctx, ClientV1AgentLLMRequest{
				Model:           req.Model,
				Messages:        llmMessages,
				Tools:           tools,
				ReasoningEffort: req.ReasoningEffort,
				Stream:          true,
				OnText: func(delta string) {
					if delta != "" {
						wrappedEmit(ClientV1AgentEvent{Event: "text", Data: map[string]any{"delta": delta}})
					}
				},
				OnReasoning: func(delta string) {
					if delta != "" {
						wrappedEmit(ClientV1AgentEvent{Event: "thinking", Data: map[string]any{"delta": delta}})
					}
				},
			})
			if err == nil || attempt == 1 || !isRetryableAgentLLMError(err) {
				break
			}
			timer := time.NewTimer(retryDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		if err != nil {
			if round == 0 && len(tools) > 0 && isUnsupportedToolsError(err) {
				if handled, fallbackErr := tryFallbackMediaIntent(ctx, backend, req, imageModels, videoModels, wrappedEmit); handled {
					return fallbackErr
				}
				tools = nil
				round--
				continue
			}
			if round > 0 && emittedArtifact {
				wrappedEmit(ClientV1AgentEvent{Event: "done", Data: map[string]any{"finish_reason": "stop"}})
				return nil
			}
			wrappedEmit(ClientV1AgentEvent{Event: "error", Data: map[string]any{"code": 50000, "message": err.Error()}})
			return err
		}
		if len(res.ToolCalls) == 0 {
			if round == 0 && len(tools) > 0 && looksLikeMediaCapabilityRefusal(res.Content) {
				if handled, fallbackErr := tryFallbackMediaIntent(ctx, backend, req, imageModels, videoModels, wrappedEmit); handled {
					return fallbackErr
				}
			}
			wrappedEmit(ClientV1AgentEvent{Event: "done", Data: map[string]any{"finish_reason": firstNonEmpty(res.FinishReason, "stop")}})
			return nil
		}

		assistantToolCalls := make([]map[string]any, 0, len(res.ToolCalls))
		resolvedIDs := make([]string, 0, len(res.ToolCalls))
		for _, tc := range res.ToolCalls {
			toolSeq++
			callID := firstNonEmpty(tc.ID, toolCallID(tc.Name, toolSeq))
			resolvedIDs = append(resolvedIDs, callID)
			assistantToolCalls = append(assistantToolCalls, map[string]any{
				"id":   callID,
				"type": "function",
				"function": map[string]any{
					"name":      tc.Name,
					"arguments": tc.Arguments,
				},
			})
		}
		llmMessages = append(llmMessages, map[string]any{
			"role":       "assistant",
			"content":    res.Content,
			"tool_calls": assistantToolCalls,
		})

		for i, tc := range res.ToolCalls {
			callID := resolvedIDs[i]
			toolJSON := executeAgentTool(ctx, backend, req, callID, tc.Name, tc.Arguments, imageModels, videoModels, wrappedEmit)
			llmMessages = append(llmMessages, map[string]any{
				"role":         "tool",
				"tool_call_id": callID,
				"content":      toolJSON,
			})
		}
	}

	wrappedEmit(ClientV1AgentEvent{Event: "done", Data: map[string]any{"finish_reason": "max_rounds"}})
	return nil
}

func runDirectImageMode(
	ctx context.Context,
	backend ClientV1AgentBackend,
	req ClientV1AgentRequest,
	imageModels []string,
	emit func(ClientV1AgentEvent),
	allowHistoryRef bool,
) error {
	userMsg, ok := latestUserMessage(req.Messages)
	if !ok {
		return errors.New("prompt is required")
	}
	prompt := strings.TrimSpace(userMsg.Content)
	if prompt == "" {
		prompt = "Generate a high-quality image"
	}
	size := aspectRatioToImageSize(req.MediaOptions.AspectRatio)
	model := resolveMediaModel("image", "", userMsg.Content, req.MediaOptions.ImageModel, imageModels)
	if model == "" {
		err := errors.New("no image model available")
		emit(ClientV1AgentEvent{Event: "error", Data: map[string]any{"code": 40001, "message": err.Error()}})
		return err
	}

	refBytes, refMime, _, hasRef := findReferenceImage(backend, req.UserID, req.Messages, "", allowHistoryRef)
	toolName := "generate_image"
	label := "Generating image"
	if hasRef {
		toolName = "edit_image"
		label = "Editing image"
	}
	callID := toolCallID(toolName, 1)
	emit(ClientV1AgentEvent{Event: "tool_call", Data: map[string]any{
		"id":        callID,
		"name":      toolName,
		"label":     label,
		"arguments": map[string]any{"prompt": prompt, "model": model, "size": size},
	}})

	var (
		data     []byte
		mimeType string
		err      error
	)
	if hasRef {
		data, mimeType, err = backend.EditImage(ctx, model, prompt, refBytes, refMime, size)
	} else {
		data, mimeType, err = backend.GenerateImage(ctx, model, prompt, size)
	}
	if err != nil {
		emit(ClientV1AgentEvent{Event: "tool_result", Data: map[string]any{
			"id": callID, "name": toolName, "ok": false, "summary": "", "error": err.Error(),
		}})
		emit(ClientV1AgentEvent{Event: "error", Data: map[string]any{"code": 50000, "message": err.Error()}})
		return err
	}
	if mimeType == "" {
		mimeType = "image/png"
	}
	name := "generated" + imageExtension(mimeType)
	assetID, assetURL, saveErr := backend.SaveAsset(req.UserID, req.ConversationID, "image", name, mimeType, data, map[string]any{
		"model":  model,
		"prompt": prompt,
		"size":   size,
	})
	if saveErr != nil {
		emit(ClientV1AgentEvent{Event: "error", Data: map[string]any{"code": 50000, "message": saveErr.Error()}})
		return saveErr
	}
	emit(ClientV1AgentEvent{Event: "artifact", Data: ClientV1AgentAttachment{
		Kind:     "image",
		Name:     name,
		MimeType: mimeType,
		AssetID:  assetID,
		AssetURL: assetURL,
		Title:    prompt,
		Status:   "succeeded",
	}})
	emit(ClientV1AgentEvent{Event: "tool_result", Data: map[string]any{
		"id": callID, "name": toolName, "ok": true, "summary": fmt.Sprintf("Image generated (%s)", model), "error": "",
	}})
	emit(ClientV1AgentEvent{Event: "done", Data: map[string]any{"finish_reason": "stop"}})
	return nil
}

func runDirectVideoMode(
	ctx context.Context,
	backend ClientV1AgentBackend,
	req ClientV1AgentRequest,
	videoModels []string,
	emit func(ClientV1AgentEvent),
	allowHistoryRef bool,
) error {
	userMsg, ok := latestUserMessage(req.Messages)
	if !ok {
		return errors.New("prompt is required")
	}
	prompt := strings.TrimSpace(userMsg.Content)
	if prompt == "" {
		prompt = "Generate a cinematic short video"
	}
	aspectRatio := firstNonEmpty(strings.TrimSpace(req.MediaOptions.AspectRatio), "16:9")
	duration := req.MediaOptions.DurationSeconds
	if duration <= 0 {
		duration = 5
	}
	model := resolveMediaModel("video", "", userMsg.Content, req.MediaOptions.VideoModel, videoModels)
	if model == "" {
		err := errors.New("no video model available")
		emit(ClientV1AgentEvent{Event: "error", Data: map[string]any{"code": 40001, "message": err.Error()}})
		return err
	}

	callID := toolCallID("generate_video", 1)
	emit(ClientV1AgentEvent{Event: "tool_call", Data: map[string]any{
		"id":        callID,
		"name":      "generate_video",
		"label":     "Generating video",
		"arguments": map[string]any{"prompt": prompt, "model": model, "aspect_ratio": aspectRatio, "duration_seconds": duration},
	}})

	refBytes, refMime, refURL := resolveVideoReferenceImage(backend, req, "", allowHistoryRef)
	taskID, protocol, err := backend.SubmitVideo(ctx, model, prompt, aspectRatio, duration, refBytes, refMime, refURL)
	if err != nil {
		emit(ClientV1AgentEvent{Event: "tool_result", Data: map[string]any{
			"id": callID, "name": "generate_video", "ok": false, "summary": "", "error": err.Error(),
		}})
		emit(ClientV1AgentEvent{Event: "error", Data: map[string]any{"code": 50000, "message": err.Error()}})
		return err
	}

	emit(ClientV1AgentEvent{Event: "artifact", Data: ClientV1AgentAttachment{
		Kind:            "video",
		Name:            "generated.mp4",
		MimeType:        "video/mp4",
		Title:           prompt,
		TaskID:          taskID,
		Protocol:        protocol,
		Status:          "running",
		DurationSeconds: duration,
	}})

	att, err := waitForVideoTask(ctx, backend, req, callID, taskID, protocol, prompt, duration, emit)
	if err != nil {
		emit(ClientV1AgentEvent{Event: "tool_result", Data: map[string]any{
			"id": callID, "name": "generate_video", "ok": false, "summary": "", "error": err.Error(),
		}})
		emit(ClientV1AgentEvent{Event: "error", Data: map[string]any{"code": 50000, "message": err.Error()}})
		return err
	}
	if att != nil && att.Status == "succeeded" {
		emit(ClientV1AgentEvent{Event: "artifact", Data: *att})
		emit(ClientV1AgentEvent{Event: "tool_result", Data: map[string]any{
			"id": callID, "name": "generate_video", "ok": true, "summary": fmt.Sprintf("Video generated (%s)", model), "error": "",
		}})
	} else {
		emit(ClientV1AgentEvent{Event: "tool_result", Data: map[string]any{
			"id": callID, "name": "generate_video", "ok": true, "summary": fmt.Sprintf("Video generation still in progress (%s)", model), "error": "",
		}})
	}
	emit(ClientV1AgentEvent{Event: "done", Data: map[string]any{"finish_reason": "stop"}})
	return nil
}

func waitForVideoTask(
	ctx context.Context,
	backend ClientV1AgentBackend,
	req ClientV1AgentRequest,
	callID, taskID, protocol, title string,
	duration int,
	emit func(ClientV1AgentEvent),
) (*ClientV1AgentAttachment, error) {
	interval := req.PollInterval
	if interval <= 0 {
		interval = defaultVideoPollInterval
	}
	maxWindow := req.MaxPollDuration
	if maxWindow <= 0 {
		maxWindow = defaultVideoMaxPollWindow
	}
	deadline := time.Now().Add(maxWindow)
	for {
		pollRes, err := backend.PollVideo(ctx, taskID, protocol)
		if err != nil {
			return nil, err
		}
		status := strings.ToLower(strings.TrimSpace(pollRes.Status))
		if status == "failed" || status == "error" || status == "cancelled" {
			return nil, errors.New(firstNonEmpty(pollRes.ErrorMsg, "video generation failed"))
		}
		if (status == "succeeded" || status == "completed" || status == "done") && len(pollRes.VideoBytes) > 0 {
			mimeType := firstNonEmpty(pollRes.MimeType, "video/mp4")
			ext := ".mp4"
			if strings.Contains(strings.ToLower(mimeType), "webm") {
				ext = ".webm"
			}
			name := "generated" + ext
			assetID, assetURL, saveErr := backend.SaveAsset(req.UserID, req.ConversationID, "video", name, mimeType, pollRes.VideoBytes, map[string]any{
				"task_id":          taskID,
				"protocol":         protocol,
				"duration_seconds": duration,
			})
			if saveErr != nil {
				return nil, saveErr
			}
			return &ClientV1AgentAttachment{
				Kind:            "video",
				Name:            name,
				MimeType:        mimeType,
				AssetID:         assetID,
				AssetURL:        assetURL,
				Title:           title,
				TaskID:          taskID,
				Protocol:        protocol,
				Status:          "succeeded",
				DurationSeconds: duration,
			}, nil
		}
		emit(ClientV1AgentEvent{Event: "tool_progress", Data: map[string]any{
			"id":       callID,
			"name":     "generate_video",
			"status":   "running",
			"progress": pollRes.Progress,
			"task_id":  taskID,
			"protocol": protocol,
			"detail":   firstNonEmpty(status, "running"),
		}})
		if time.Now().After(deadline) {
			return &ClientV1AgentAttachment{
				Kind:            "video",
				Name:            "generated.mp4",
				MimeType:        "video/mp4",
				Title:           title,
				TaskID:          taskID,
				Protocol:        protocol,
				Status:          "running",
				DurationSeconds: duration,
			}, nil
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func executeAgentTool(
	ctx context.Context,
	backend ClientV1AgentBackend,
	req ClientV1AgentRequest,
	callID, name, rawArgs string,
	imageModels, videoModels []string,
	emit func(ClientV1AgentEvent),
) string {
	args := make(map[string]any)
	_ = json.Unmarshal([]byte(rawArgs), &args)
	emit(ClientV1AgentEvent{Event: "tool_call", Data: map[string]any{
		"id":        callID,
		"name":      name,
		"label":     name,
		"arguments": args,
	}})

	fail := func(msg string) string {
		emit(ClientV1AgentEvent{Event: "tool_result", Data: map[string]any{
			"id": callID, "name": name, "ok": false, "summary": "", "error": msg,
		}})
		out, _ := json.Marshal(map[string]any{"ok": false, "error": msg})
		return string(out)
	}
	ok := func(summary string, payload map[string]any) string {
		emit(ClientV1AgentEvent{Event: "tool_result", Data: map[string]any{
			"id": callID, "name": name, "ok": true, "summary": summary, "error": "",
		}})
		payload["ok"] = true
		out, _ := json.Marshal(payload)
		return string(out)
	}

	userText := ""
	if msg, okMsg := latestUserMessage(req.Messages); okMsg {
		userText = msg.Content
	}
	switch name {
	case "generate_image":
		prompt := strings.TrimSpace(strFromMap(args, "prompt"))
		if prompt == "" {
			return fail("prompt is required")
		}
		size := aspectRatioToImageSize(firstNonEmpty(strFromMap(args, "aspect_ratio"), req.MediaOptions.AspectRatio))
		model := resolveMediaModel("image", strFromMap(args, "model"), userText, req.MediaOptions.ImageModel, imageModels)
		if model == "" {
			return fail("no image model available")
		}
		data, mimeType, err := backend.GenerateImage(ctx, model, prompt, size)
		if err != nil {
			return fail(err.Error())
		}
		mimeType = firstNonEmpty(mimeType, "image/png")
		fileName := "generated" + imageExtension(mimeType)
		assetID, assetURL, err := backend.SaveAsset(req.UserID, req.ConversationID, "image", fileName, mimeType, data, map[string]any{
			"model": model, "prompt": prompt, "size": size,
		})
		if err != nil {
			return fail(err.Error())
		}
		emit(ClientV1AgentEvent{Event: "artifact", Data: ClientV1AgentAttachment{
			Kind: "image", Name: fileName, MimeType: mimeType, AssetID: assetID, AssetURL: assetURL, Title: prompt, Status: "succeeded",
		}})
		return ok(fmt.Sprintf("Generated image (%s)", model), map[string]any{"asset_id": assetID, "name": fileName, "model": model, "status": "succeeded"})

	case "edit_image":
		prompt := strings.TrimSpace(strFromMap(args, "prompt"))
		if prompt == "" {
			return fail("prompt is required")
		}
		preferredAssetID := strings.TrimSpace(strFromMap(args, "reference_image_asset_id"))
		refBytes, refMime, _, hasRef := findReferenceImage(backend, req.UserID, req.Messages, preferredAssetID, true)
		if !hasRef {
			return fail("no reference image found in this conversation")
		}
		size := aspectRatioToImageSize(firstNonEmpty(strFromMap(args, "aspect_ratio"), req.MediaOptions.AspectRatio))
		model := resolveMediaModel("image", strFromMap(args, "model"), userText, req.MediaOptions.ImageModel, imageModels)
		if model == "" {
			return fail("no image model available")
		}
		data, mimeType, err := backend.EditImage(ctx, model, prompt, refBytes, refMime, size)
		if err != nil {
			return fail(err.Error())
		}
		mimeType = firstNonEmpty(mimeType, "image/png")
		fileName := "edited" + imageExtension(mimeType)
		assetID, assetURL, err := backend.SaveAsset(req.UserID, req.ConversationID, "image", fileName, mimeType, data, map[string]any{
			"model": model, "prompt": prompt, "size": size,
		})
		if err != nil {
			return fail(err.Error())
		}
		emit(ClientV1AgentEvent{Event: "artifact", Data: ClientV1AgentAttachment{
			Kind: "image", Name: fileName, MimeType: mimeType, AssetID: assetID, AssetURL: assetURL, Title: prompt, Status: "succeeded",
		}})
		return ok(fmt.Sprintf("Edited image (%s)", model), map[string]any{"asset_id": assetID, "name": fileName, "model": model, "status": "succeeded"})

	case "generate_video":
		prompt := strings.TrimSpace(strFromMap(args, "prompt"))
		if prompt == "" {
			return fail("prompt is required")
		}
		aspect := firstNonEmpty(strFromMap(args, "aspect_ratio"), req.MediaOptions.AspectRatio, "16:9")
		duration := intFromMap(args, "duration_seconds")
		if duration <= 0 {
			duration = req.MediaOptions.DurationSeconds
		}
		if duration <= 0 {
			duration = 5
		}
		model := resolveMediaModel("video", strFromMap(args, "model"), userText, req.MediaOptions.VideoModel, videoModels)
		if model == "" {
			return fail("no video model available")
		}
		preferredAssetID := strings.TrimSpace(strFromMap(args, "reference_image_asset_id"))
		useHistoryRef, _ := args["use_reference_image"].(bool)
		refBytes, refMime, refURL := resolveVideoReferenceImage(backend, req, preferredAssetID, preferredAssetID != "" || useHistoryRef)
		taskID, protocol, err := backend.SubmitVideo(ctx, model, prompt, aspect, duration, refBytes, refMime, refURL)
		if err != nil {
			msg := err.Error()
			lowerMsg := strings.ToLower(msg)
			if containsAny(lowerMsg, "不支持首尾帧", "未开放首尾帧", "首尾帧", "first_frame", "reference image") {
				msg += " (Hint: this video model does not support reference images; retry with use_reference_image=false for text-to-video, or choose an image-to-video model such as seedance2.6-stable.)"
			}
			return fail(msg)
		}
		emit(ClientV1AgentEvent{Event: "artifact", Data: ClientV1AgentAttachment{
			Kind: "video", Name: "generated.mp4", MimeType: "video/mp4", Title: prompt, TaskID: taskID, Protocol: protocol, Status: "running", DurationSeconds: duration,
		}})
		att, err := waitForVideoTask(ctx, backend, req, callID, taskID, protocol, prompt, duration, emit)
		if err != nil {
			return fail(err.Error())
		}
		if att != nil && att.Status == "succeeded" {
			emit(ClientV1AgentEvent{Event: "artifact", Data: *att})
			return ok(fmt.Sprintf("Generated video (%s)", model), map[string]any{"asset_id": att.AssetID, "task_id": taskID, "model": model, "status": "succeeded"})
		}
		return ok(fmt.Sprintf("Video task still running (%s)", model), map[string]any{"task_id": taskID, "protocol": protocol, "model": model, "status": "running"})

	case "web_search":
		query := strings.TrimSpace(strFromMap(args, "query"))
		if query == "" {
			return fail("query is required")
		}
		maxResults := intFromMap(args, "max_results")
		if maxResults <= 0 || maxResults > 8 {
			maxResults = 5
		}
		results, err := backend.WebSearch(ctx, query, maxResults)
		if err != nil {
			return fail(err.Error())
		}
		return ok(fmt.Sprintf("Found %d results", len(results)), map[string]any{"results": results})

	case "web_fetch":
		rawURL := strings.TrimSpace(strFromMap(args, "url"))
		if rawURL == "" {
			return fail("url is required")
		}
		title, text, err := backend.WebFetch(ctx, rawURL)
		if err != nil {
			return fail(err.Error())
		}
		return ok(firstNonEmpty(title, rawURL), map[string]any{"url": rawURL, "title": title, "content": text})

	case "render_artifact":
		artifactType := strings.ToLower(strings.TrimSpace(strFromMap(args, "artifact_type")))
		title := firstNonEmpty(strings.TrimSpace(strFromMap(args, "title")), "Artifact")
		content := strFromMap(args, "content")
		if strings.TrimSpace(content) == "" {
			return fail("content is required")
		}
		htmlDoc, kind, fileName := buildRenderableArtifact(artifactType, title, content)
		assetID, assetURL, err := backend.SaveAsset(req.UserID, req.ConversationID, kind, fileName, "text/html; charset=utf-8", []byte(htmlDoc), map[string]any{
			"title": title, "artifact_type": artifactType,
		})
		if err != nil {
			return fail(err.Error())
		}
		inline := htmlDoc
		if len(inline) > maxCloudAgentInlineText {
			inline = ""
		}
		emit(ClientV1AgentEvent{Event: "artifact", Data: ClientV1AgentAttachment{
			Kind:        kind,
			Name:        fileName,
			MimeType:    "text/html",
			AssetID:     assetID,
			AssetURL:    assetURL,
			Title:       title,
			TextContent: inline,
			Status:      "succeeded",
		}})
		return ok("Rendered "+kind+" artifact: "+title, map[string]any{"asset_id": assetID, "kind": kind, "title": title})

	case "create_pptx", "create_docx", "create_xlsx", "create_pdf":
		docKind := strings.TrimPrefix(name, "create_")
		title := firstNonEmpty(strings.TrimSpace(strFromMap(args, "title")), strings.ToUpper(docKind)+" Document")
		imageFiles := make(map[string][]byte)
		spec := make(map[string]any, len(args))
		for k, v := range args {
			spec[k] = v
		}
		if docKind == "pptx" {
			if coverAssetID := strings.TrimSpace(strFromMap(args, "cover_image_asset_id")); coverAssetID != "" {
				if imgBytes, imgMime, err := backend.LoadUserAsset(req.UserID, coverAssetID); err == nil && len(imgBytes) > 0 {
					fname := "cover" + imageExtension(imgMime)
					imageFiles[fname] = imgBytes
					spec["cover_image_path"] = fname
				}
			}
			if rawSlides, okSlice := spec["slides"].([]any); okSlice {
				for i, item := range rawSlides {
					sl, okMap := item.(map[string]any)
					if !okMap {
						continue
					}
					imgAssetID := strings.TrimSpace(strFromMap(sl, "image_asset_id"))
					if imgAssetID == "" {
						continue
					}
					if imgBytes, imgMime, err := backend.LoadUserAsset(req.UserID, imgAssetID); err == nil && len(imgBytes) > 0 {
						fname := fmt.Sprintf("slide_%d%s", i+1, imageExtension(imgMime))
						imageFiles[fname] = imgBytes
						sl["image_path"] = fname
					}
				}
			}
		}
		docOut, err := backend.BuildDocument(ctx, ClientV1DocumentRequest{
			Kind:       docKind,
			Title:      title,
			Spec:       spec,
			ImageFiles: imageFiles,
		})
		if err != nil {
			return fail(err.Error())
		}
		assetID, assetURL, err := backend.SaveAsset(req.UserID, req.ConversationID, docOut.Kind, docOut.FileName, docOut.MimeType, docOut.Data, map[string]any{
			"title":      title,
			"page_count": docOut.PageCount,
		})
		if err != nil {
			return fail(err.Error())
		}
		previewAssetID, previewURL := "", ""
		inlineHTML := ""
		if strings.TrimSpace(docOut.PreviewHTML) != "" {
			if pid, purl, pErr := backend.SaveAsset(req.UserID, req.ConversationID, "html", docOut.Kind+"-preview.html", "text/html; charset=utf-8", []byte(docOut.PreviewHTML), map[string]any{
				"title":     title,
				"parent_id": assetID,
			}); pErr == nil {
				previewAssetID = pid
				previewURL = purl
			}
			if len(docOut.PreviewHTML) <= maxCloudAgentInlineText {
				inlineHTML = docOut.PreviewHTML
			}
		}
		emit(ClientV1AgentEvent{Event: "artifact", Data: ClientV1AgentAttachment{
			Kind:           docOut.Kind,
			Name:           docOut.FileName,
			MimeType:       docOut.MimeType,
			AssetID:        assetID,
			AssetURL:       assetURL,
			PreviewAssetID: previewAssetID,
			PreviewURL:     previewURL,
			TextContent:    inlineHTML,
			Title:          title,
			Status:         "succeeded",
			PageCount:      docOut.PageCount,
			SizeBytes:      int64(len(docOut.Data)),
		}})
		return ok(fmt.Sprintf("Created %s (%d pages)", docOut.FileName, docOut.PageCount), map[string]any{
			"asset_id":   assetID,
			"kind":       docOut.Kind,
			"file_name":  docOut.FileName,
			"page_count": docOut.PageCount,
			"size_bytes": len(docOut.Data),
		})

	default:
		return fail("unknown tool: " + name)
	}
}

func buildRenderableArtifact(artifactType, title, content string) (htmlDoc, kind, fileName string) {
	switch artifactType {
	case "slides":
		kind = "slides"
		fileName = "slides.html"
		if looksLikeFullHTML(content) {
			htmlDoc = content
		} else {
			htmlDoc = wrapSimpleFragmentHTML(title, content)
		}
	case "svg":
		kind = "svg"
		fileName = "graphic.html"
		htmlDoc = WrapSVGArtifactHTML(title, content)
	case "chart":
		kind = "chart"
		fileName = "chart.html"
		if looksLikeFullHTML(content) {
			htmlDoc = content
		} else {
			htmlDoc = WrapChartArtifactHTML(title, content)
		}
	case "mermaid":
		kind = "html"
		fileName = "diagram.html"
		if looksLikeFullHTML(content) {
			htmlDoc = content
		} else {
			htmlDoc = wrapSimpleFragmentHTML(title, "<pre style='white-space:pre-wrap;font-family:ui-monospace,monospace'>"+html.EscapeString(content)+"</pre>")
		}
	default:
		kind = "html"
		fileName = "artifact.html"
		if looksLikeFullHTML(content) {
			htmlDoc = content
		} else {
			htmlDoc = wrapSimpleFragmentHTML(title, content)
		}
	}
	return htmlDoc, kind, fileName
}

func looksLikeFullHTML(s string) bool {
	lower := strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(lower, "<!doctype") || strings.HasPrefix(lower, "<html")
}

func wrapSimpleFragmentHTML(title, body string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>%s</title>
<style>
  body { margin: 0; padding: 20px; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; color: #18181b; background: #ffffff; line-height: 1.5; }
  @media (prefers-color-scheme: dark) { body { color: #f4f4f5; background: #111113; } }
</style>
</head>
<body>%s</body>
</html>`, html.EscapeString(title), body)
}

// WrapSVGArtifactHTML wraps raw SVG markup in a responsive mobile preview shell.
func WrapSVGArtifactHTML(title, svg string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>%s</title>
<style>
  html, body { margin: 0; padding: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center; background: #fafafa; }
  .wrap { width: 100%%; max-width: 960px; padding: 16px; box-sizing: border-box; }
  svg { width: 100%%; height: auto; display: block; border-radius: 12px; }
  @media (prefers-color-scheme: dark) { html, body { background: #111113; } }
</style>
</head>
<body><div class="wrap">%s</div></body>
</html>`, html.EscapeString(title), svg)
}

// WrapChartArtifactHTML wraps a JSON chart spec in a zero-CDN responsive SVG chart viewer.
func WrapChartArtifactHTML(title, specJSON string) string {
	escapedJSON := strings.ReplaceAll(specJSON, "</script", "<\\/script")
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>%s</title>
<style>
  body { margin: 0; padding: 20px; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; background: #ffffff; color: #18181b; }
  h1 { font-size: 18px; margin: 0 0 16px; }
  .card { background: #f4f4f5; border-radius: 16px; padding: 16px; }
  .bar-row { display: flex; align-items: center; gap: 10px; margin: 10px 0; }
  .bar-label { width: 96px; font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .bar-track { flex: 1; height: 22px; background: rgba(128,128,128,0.18); border-radius: 8px; overflow: hidden; }
  .bar-fill { height: 100%%; background: #2563eb; border-radius: 8px; }
  .bar-val { width: 64px; text-align: right; font-size: 13px; font-variant-numeric: tabular-nums; }
  pre { white-space: pre-wrap; font-size: 12px; }
  @media (prefers-color-scheme: dark) { body { background: #111113; color: #f4f4f5; } .card { background: #1c1c20; } .bar-fill { background: #60a5fa; } }
</style>
</head>
<body>
<h1>%s</h1>
<div id="root" class="card"></div>
<script id="spec" type="application/json">%s</script>
<script>
(function(){
  var root = document.getElementById('root');
  var raw = document.getElementById('spec').textContent || '{}';
  try {
    var spec = JSON.parse(raw);
    var labels = spec.labels || (spec.data && spec.data.labels) || [];
    var ds = (spec.datasets && spec.datasets[0]) || (spec.data && spec.data.datasets && spec.data.datasets[0]) || {};
    var vals = ds.data || spec.values || [];
    if (!labels.length || !vals.length) {
      root.innerHTML = '<pre></pre>';
      root.querySelector('pre').textContent = JSON.stringify(spec, null, 2);
      return;
    }
    var max = Math.max.apply(null, vals.map(function(v){ return Math.abs(Number(v) || 0); })) || 1;
    var palette = ['#2563eb','#10b981','#f59e0b','#ef4444','#8b5cf6','#06b6d4'];
    labels.forEach(function(lbl, i){
      var v = Number(vals[i] || 0);
      var row = document.createElement('div'); row.className = 'bar-row';
      var l = document.createElement('div'); l.className = 'bar-label'; l.textContent = String(lbl);
      var t = document.createElement('div'); t.className = 'bar-track';
      var f = document.createElement('div'); f.className = 'bar-fill';
      f.style.width = Math.max(2, Math.round((Math.abs(v) / max) * 100)) + '%%';
      f.style.background = palette[i %% palette.length];
      t.appendChild(f);
      var val = document.createElement('div'); val.className = 'bar-val'; val.textContent = String(v);
      row.appendChild(l); row.appendChild(t); row.appendChild(val);
      root.appendChild(row);
    });
  } catch (e) {
    root.innerHTML = '<pre></pre>';
    root.querySelector('pre').textContent = raw;
  }
})();
</script>
</body>
</html>`, html.EscapeString(title), html.EscapeString(title), escapedJSON)
}

// ValidateClientV1FetchURL enforces SSRF protection for web_fetch:
// only public http/https hosts are permitted.
func ValidateClientV1FetchURL(ctx context.Context, rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, errors.New("invalid url")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, errors.New("only http and https URLs are allowed")
	}
	host := parsed.Hostname()
	if host == "" {
		return nil, errors.New("url host is required")
	}
	lowerHost := strings.ToLower(host)
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") || strings.HasSuffix(lowerHost, ".local") {
		return nil, errors.New("private or local host is not allowed")
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if isBlockedIP(addr) {
			return nil, errors.New("private or reserved IP is not allowed")
		}
		return parsed, nil
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("failed to resolve host")
	}
	for _, ip := range ips {
		if isBlockedIP(ip) {
			return nil, errors.New("resolved to a private or reserved IP")
		}
	}
	return parsed, nil
}

func isBlockedIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	// Block CGNAT 100.64.0.0/10
	if addr.Is4() {
		b := addr.As4()
		if b[0] == 100 && b[1] >= 64 && b[1] <= 127 {
			return true
		}
	}
	return false
}

var (
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style|noscript)[^>]*>.*?</(script|style|noscript)>`)
	reHTMLTags    = regexp.MustCompile(`(?s)<[^>]+>`)
	reHTMLTitle   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reMultiSpace  = regexp.MustCompile(`\s+`)
	reDDGLink     = regexp.MustCompile(`(?is)<a[^>]*class="[^"]*result-link[^"]*"[^>]*href="([^"]+)"[^>]*>(.*?)</a>`)
	reDDGSnippet  = regexp.MustCompile(`(?is)<td[^>]*class="[^"]*result-snippet[^"]*"[^>]*>(.*?)</td>`)
)

// ExtractReadableTextFromHTML extracts the page title and plain text from HTML.
func ExtractReadableTextFromHTML(rawHTML string) (title, text string) {
	if m := reHTMLTitle.FindStringSubmatch(rawHTML); len(m) > 1 {
		title = strings.TrimSpace(html.UnescapeString(reHTMLTags.ReplaceAllString(m[1], "")))
	}
	cleaned := reScriptStyle.ReplaceAllString(rawHTML, " ")
	cleaned = reHTMLTags.ReplaceAllString(cleaned, " ")
	cleaned = html.UnescapeString(cleaned)
	cleaned = strings.TrimSpace(reMultiSpace.ReplaceAllString(cleaned, " "))
	if len([]rune(cleaned)) > maxCloudAgentFetchChars {
		cleaned = string([]rune(cleaned)[:maxCloudAgentFetchChars])
	}
	return title, cleaned
}

// DefaultClientV1WebFetch performs a safe SSRF-guarded HTTP GET and extracts readable text.
func DefaultClientV1WebFetch(ctx context.Context, rawURL string) (string, string, error) {
	parsed, err := ValidateClientV1FetchURL(ctx, rawURL)
	if err != nil {
		return "", "", err
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			_, checkErr := ValidateClientV1FetchURL(req.Context(), req.URL.String())
			return checkErr
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "MouliMouliCloudBot/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("fetch failed with HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCloudAgentFetchBytes))
	if err != nil {
		return "", "", err
	}
	title, text := ExtractReadableTextFromHTML(string(body))
	return title, text, nil
}

// DefaultClientV1WebSearch queries Tavily/Serper/Brave if configured, else DuckDuckGo Lite.
func DefaultClientV1WebSearch(ctx context.Context, query string, maxResults int) ([]ClientV1WebSearchResult, error) {
	if maxResults <= 0 || maxResults > 8 {
		maxResults = 5
	}
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("CLIENT_V1_WEB_SEARCH_PROVIDER")))
	apiKey := strings.TrimSpace(os.Getenv("CLIENT_V1_WEB_SEARCH_API_KEY"))
	httpClient := &http.Client{Timeout: 10 * time.Second}

	if provider == "tavily" && apiKey != "" {
		payload, _ := json.Marshal(map[string]any{
			"api_key":     apiKey,
			"query":       query,
			"max_results": maxResults,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.tavily.com/search", bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var decoded struct {
			Results []struct {
				Title   string `json:"title"`
				URL     string `json:"url"`
				Content string `json:"content"`
			} `json:"results"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
			return nil, err
		}
		out := make([]ClientV1WebSearchResult, 0, len(decoded.Results))
		for _, r := range decoded.Results {
			out = append(out, ClientV1WebSearchResult{Title: r.Title, URL: r.URL, Snippet: r.Content})
		}
		return out, nil
	}

	if provider == "serper" && apiKey != "" {
		payload, _ := json.Marshal(map[string]any{"q": query, "num": maxResults})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://google.serper.dev/search", bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-KEY", apiKey)
		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var decoded struct {
			Organic []struct {
				Title   string `json:"title"`
				Link    string `json:"link"`
				Snippet string `json:"snippet"`
			} `json:"organic"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
			return nil, err
		}
		out := make([]ClientV1WebSearchResult, 0, len(decoded.Organic))
		for _, r := range decoded.Organic {
			out = append(out, ClientV1WebSearchResult{Title: r.Title, URL: r.Link, Snippet: r.Snippet})
		}
		return out, nil
	}

	if provider == "brave" && apiKey != "" {
		u := "https://api.search.brave.com/res/v1/web/search?q=" + url.QueryEscape(query) + fmt.Sprintf("&count=%d", maxResults)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-Subscription-Token", apiKey)
		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var decoded struct {
			Web struct {
				Results []struct {
					Title       string `json:"title"`
					URL         string `json:"url"`
					Description string `json:"description"`
				} `json:"results"`
			} `json:"web"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
			return nil, err
		}
		out := make([]ClientV1WebSearchResult, 0, len(decoded.Web.Results))
		for _, r := range decoded.Web.Results {
			out = append(out, ClientV1WebSearchResult{Title: r.Title, URL: r.URL, Snippet: r.Description})
		}
		return out, nil
	}

	// Fallback: DuckDuckGo Lite HTML search.
	u := "https://lite.duckduckgo.com/lite/?q=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; MouliMouliCloudBot/1.0)")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, err
	}
	links := reDDGLink.FindAllStringSubmatch(string(raw), maxResults)
	snippets := reDDGSnippet.FindAllStringSubmatch(string(raw), maxResults)
	out := make([]ClientV1WebSearchResult, 0, len(links))
	for i, m := range links {
		if len(m) < 3 {
			continue
		}
		snippet := ""
		if i < len(snippets) && len(snippets[i]) > 1 {
			snippet = strings.TrimSpace(html.UnescapeString(reHTMLTags.ReplaceAllString(snippets[i][1], "")))
		}
		out = append(out, ClientV1WebSearchResult{
			Title:   strings.TrimSpace(html.UnescapeString(reHTMLTags.ReplaceAllString(m[2], ""))),
			URL:     strings.TrimSpace(html.UnescapeString(m[1])),
			Snippet: snippet,
		})
	}
	return out, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func strFromMap(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func intFromMap(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	default:
		return 0
	}
}
