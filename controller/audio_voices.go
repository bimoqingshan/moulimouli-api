package controller

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	hosttypes "github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

//go:embed audio_voices_catalog.json
var embeddedAudioVoicesCatalogJSON []byte

const (
	cangyuanMiniMaxCloneModel      = "minimax-voice-clone"
	cangyuanVoicePreviewBaseURL    = "https://tmp.cangyuansuanli.cn/docs/minimax-audio/"
	audioVoicesCacheTTL            = 10 * time.Minute
	audioVoiceCreateBodyLimitBytes = 64 << 10
	audioVoiceCreateTimeout        = 180 * time.Second
	audioVoiceListTimeout          = 20 * time.Second
	audioVoicePreviewTimeout       = 30 * time.Second
)

var (
	numericVoiceIDPattern = regexp.MustCompile(`^[0-9]{6,32}$`)

	audioVoicesCatalogOnce sync.Once
	audioVoicesCatalogMap  map[string]audioVoiceCatalogMeta

	audioVoicesCacheMu sync.Mutex
	audioVoicesCache   = make(map[string]audioVoicesCacheEntry)

	audioVoicesHTTPClient = &http.Client{Timeout: audioVoiceListTimeout}
	audioVoiceCloneClient = &http.Client{Timeout: audioVoiceCreateTimeout}
	audioPreviewClient    = &http.Client{Timeout: audioVoicePreviewTimeout}
)

type audioVoiceCatalogMeta struct {
	ZHName   string `json:"zhName"`
	Language string `json:"language"`
}

type audioVoicesCacheEntry struct {
	expiresAt time.Time
	voices    []AudioVoiceItem
}

type AudioVoiceItem struct {
	VoiceID    string `json:"voice_id"`
	Name       string `json:"name"`
	NameEN     string `json:"name_en,omitempty"`
	Language   string `json:"language"`
	Status     string `json:"status"`
	PreviewURL string `json:"preview_url,omitempty"`
}

type AudioVoiceCreateRequest struct {
	Model              string `json:"model"`
	Name               string `json:"name"`
	URL                string `json:"url"`
	Consent            bool   `json:"consent"`
	PreviewText        string `json:"preview_text,omitempty"`
	LanguageTag        string `json:"language_tag,omitempty"`
	NeedNoiseReduction *bool  `json:"need_noise_reduction,omitempty"`
}

func loadAudioVoicesCatalog() map[string]audioVoiceCatalogMeta {
	audioVoicesCatalogOnce.Do(func() {
		var parsed map[string]audioVoiceCatalogMeta
		if err := json.Unmarshal(embeddedAudioVoicesCatalogJSON, &parsed); err != nil {
			audioVoicesCatalogMap = map[string]audioVoiceCatalogMeta{}
			return
		}
		audioVoicesCatalogMap = parsed
	})
	return audioVoicesCatalogMap
}

func normalizeMiniMaxAudioVoiceModel(raw string) (upstreamModel string, cloneModel string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "minimax-speech-2.8-hd",
		"minimax-speech-2.8-turbo",
		"minimax-audio-speech-2.8-hd",
		"minimax-audio-speech-2.8-turbo",
		"minimax-voice-clone",
		"minimax-audio-voice-clone":
		return cangyuanMiniMaxCloneModel, cangyuanMiniMaxCloneModel, true
	default:
		return "", "", false
	}
}

func audioVoiceLanguageRank(lang string) int {
	switch lang {
	case "普通话":
		return 0
	case "粤语":
		return 1
	case "英语":
		return 2
	case "日语":
		return 3
	case "韩语":
		return 4
	case "其他":
		return 100
	default:
		return 50
	}
}

func enrichAudioVoices(rawVoices []struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	VoiceID string `json:"voice_id"`
}) []AudioVoiceItem {
	catalog := loadAudioVoicesCatalog()
	out := make([]AudioVoiceItem, 0, len(rawVoices))
	seen := make(map[string]bool, len(rawVoices))
	for _, rv := range rawVoices {
		vid := strings.TrimSpace(rv.VoiceID)
		if vid == "" || seen[vid] {
			continue
		}
		seen[vid] = true
		nameEN := strings.TrimSpace(rv.Name)
		item := AudioVoiceItem{
			VoiceID:  vid,
			Name:     nameEN,
			NameEN:   nameEN,
			Language: "其他",
			Status:   strings.TrimSpace(rv.Status),
		}
		if item.Status == "" {
			item.Status = "completed"
		}
		if meta, ok := catalog[vid]; ok {
			if strings.TrimSpace(meta.ZHName) != "" {
				item.Name = strings.TrimSpace(meta.ZHName)
			}
			if strings.TrimSpace(meta.Language) != "" {
				item.Language = strings.TrimSpace(meta.Language)
			}
		}
		if item.Name == "" {
			item.Name = vid
		}
		if numericVoiceIDPattern.MatchString(vid) {
			item.PreviewURL = "/v1/audio/voices/preview/" + vid
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := audioVoiceLanguageRank(out[i].Language), audioVoiceLanguageRank(out[j].Language)
		if ri != rj {
			return ri < rj
		}
		if out[i].Language != out[j].Language {
			return out[i].Language < out[j].Language
		}
		return out[i].VoiceID < out[j].VoiceID
	})
	return out
}

func sanitizeVoiceUpstreamError(msg string) string {
	cleaned := strings.TrimSpace(msg)
	for _, host := range []string{
		"https://direct-api.cangyuansuanli.cn",
		"http://direct-api.cangyuansuanli.cn",
		"direct-api.cangyuansuanli.cn",
		"https://tmp.cangyuansuanli.cn",
		"http://tmp.cangyuansuanli.cn",
		"tmp.cangyuansuanli.cn",
	} {
		cleaned = strings.ReplaceAll(cleaned, host, "upstream")
	}
	return cleaned
}

func audioVoiceJSONError(c *gin.Context, status int, errType, code, msg string) {
	c.JSON(status, gin.H{"error": gin.H{
		"message": common.MessageWithRequestId(sanitizeVoiceUpstreamError(msg), c.GetString(common.RequestIdKey)),
		"type":    errType,
		"code":    code,
	}})
}

func selectAudioVoiceChannel(c *gin.Context, modelName string) (*model.Channel, string, string, error) {
	usingGroup := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	if usingGroup == "" {
		usingGroup = common.GetContextKeyString(c, constant.ContextKeyTokenGroup)
	}
	if usingGroup == "" {
		usingGroup = common.GetContextKeyString(c, constant.ContextKeyUserGroup)
	}
	if usingGroup == "" {
		usingGroup = "default"
	}
	channel, selectedGroup, selectErr := service.SelectChannelForRequest(c, modelName, &service.RetryParam{
		Ctx:        c,
		TokenGroup: usingGroup,
		ModelName:  modelName,
	})
	if selectedGroup != "" {
		usingGroup = selectedGroup
	}
	if selectErr != nil || channel == nil {
		return nil, "", "", fmt.Errorf("no available voice channel for model %s", modelName)
	}
	key, _, keyErr := channel.GetNextEnabledKey()
	if keyErr != nil || strings.TrimSpace(key) == "" {
		return nil, "", "", errors.New("voice channel has no enabled API key")
	}
	return channel, usingGroup, strings.TrimSpace(key), nil
}

func fetchUpstreamAudioVoices(ctx context.Context, baseURL, apiKey, upstreamModel string) ([]AudioVoiceItem, error) {
	endpoint := strings.TrimRight(baseURL, "/") + "/v1/audio/voices?model=" + url.QueryEscape(upstreamModel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")
	resp, err := audioVoicesHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("upstream voice list request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("upstream voice list returned HTTP %d: %s", resp.StatusCode, sanitizeVoiceUpstreamError(string(body)))
	}
	var payload struct {
		Voices []struct {
			Name    string `json:"name"`
			Status  string `json:"status"`
			VoiceID string `json:"voice_id"`
		} `json:"voices"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode upstream voice list failed: %w", err)
	}
	return enrichAudioVoices(payload.Voices), nil
}

// AudioListVoices handles GET /v1/audio/voices?model=...
// Free endpoint authenticated by API token; enriches upstream voices with Chinese labels and preview URLs.
func AudioListVoices(c *gin.Context) {
	reqModel := strings.TrimSpace(c.Query("model"))
	if reqModel == "" {
		audioVoiceJSONError(c, http.StatusBadRequest, "invalid_request_error", "missing_model", "query parameter model is required")
		return
	}
	upstreamModel, cloneModel, ok := normalizeMiniMaxAudioVoiceModel(reqModel)
	if !ok {
		audioVoiceJSONError(c, http.StatusBadRequest, "invalid_request_error", "unsupported_voice_model", fmt.Sprintf("model %q does not support voice listing", reqModel))
		return
	}

	channel, _, apiKey, err := selectAudioVoiceChannel(c, upstreamModel)
	if err != nil {
		audioVoiceJSONError(c, http.StatusServiceUnavailable, "new_api_error", "voice_channel_unavailable", err.Error())
		return
	}

	cacheKey := fmt.Sprintf("%d::%s", channel.Id, upstreamModel)
	now := time.Now()
	audioVoicesCacheMu.Lock()
	if cached, found := audioVoicesCache[cacheKey]; found && now.Before(cached.expiresAt) {
		voices := cached.voices
		audioVoicesCacheMu.Unlock()
		c.JSON(http.StatusOK, gin.H{
			"model":       reqModel,
			"clone_model": cloneModel,
			"voices":      voices,
		})
		return
	}
	audioVoicesCacheMu.Unlock()

	voices, err := fetchUpstreamAudioVoices(c.Request.Context(), channel.GetBaseURL(), apiKey, upstreamModel)
	if err != nil {
		audioVoiceJSONError(c, http.StatusBadGateway, "upstream_error", "voice_list_failed", err.Error())
		return
	}

	audioVoicesCacheMu.Lock()
	audioVoicesCache[cacheKey] = audioVoicesCacheEntry{
		expiresAt: time.Now().Add(audioVoicesCacheTTL),
		voices:    voices,
	}
	audioVoicesCacheMu.Unlock()

	c.JSON(http.StatusOK, gin.H{
		"model":       reqModel,
		"clone_model": cloneModel,
		"voices":      voices,
	})
}

// AudioVoicePreview handles GET /v1/audio/voices/preview/:voice_id
// Streams the built-in preview MP3 with Range support; strictly validates numeric voice_id.
func AudioVoicePreview(c *gin.Context) {
	voiceID := strings.TrimSpace(c.Param("voice_id"))
	if !numericVoiceIDPattern.MatchString(voiceID) {
		audioVoiceJSONError(c, http.StatusBadRequest, "invalid_request_error", "invalid_voice_id", "voice_id must be a numeric built-in voice ID")
		return
	}
	targetURL := cangyuanVoicePreviewBaseURL + voiceID + ".mp3"
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, targetURL, nil)
	if err != nil {
		audioVoiceJSONError(c, http.StatusInternalServerError, "server_error", "preview_request_error", "failed to build preview request")
		return
	}
	if rng := strings.TrimSpace(c.GetHeader("Range")); rng != "" {
		req.Header.Set("Range", rng)
	}
	resp, err := audioPreviewClient.Do(req)
	if err != nil {
		audioVoiceJSONError(c, http.StatusBadGateway, "upstream_error", "preview_fetch_failed", "failed to fetch voice preview")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		audioVoiceJSONError(c, http.StatusNotFound, "not_found_error", "preview_not_found", "voice preview not found")
		return
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "audio/mpeg"
	}
	c.Header("Content-Type", contentType)
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		c.Header("Content-Length", cl)
	}
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		c.Header("Content-Range", cr)
	}
	c.Header("Accept-Ranges", "bytes")
	c.Header("Cache-Control", "public, max-age=86400")
	c.Status(resp.StatusCode)
	_, _ = io.Copy(c.Writer, resp.Body)
}

func validateAudioVoiceCreateRequest(req *AudioVoiceCreateRequest) (string, error) {
	upstreamModel, _, ok := normalizeMiniMaxAudioVoiceModel(req.Model)
	if !ok || (strings.ToLower(strings.TrimSpace(req.Model)) != "minimax-voice-clone" && strings.ToLower(strings.TrimSpace(req.Model)) != "minimax-audio-voice-clone") {
		return "", fmt.Errorf("model %q does not support voice cloning", strings.TrimSpace(req.Model))
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || utf8.RuneCountInString(req.Name) > 80 {
		return "", errors.New("name must be between 1 and 80 characters")
	}
	req.URL = strings.TrimSpace(req.URL)
	parsedURL, err := url.Parse(req.URL)
	if err != nil || parsedURL.Host == "" || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
		return "", errors.New("url must be a valid public http or https audio URL")
	}
	if !req.Consent {
		return "", errors.New("consent must be true")
	}
	req.PreviewText = strings.TrimSpace(req.PreviewText)
	req.LanguageTag = strings.TrimSpace(req.LanguageTag)
	return upstreamModel, nil
}

func resolveAudioVoiceClonePrice(c *gin.Context, info *relaycommon.RelayInfo) (hosttypes.PriceData, error) {
	pluginKey := ""
	if channelID := common.GetContextKeyInt(c, constant.ContextKeyChannelId); channelID > 0 {
		if ch, err := model.CacheGetChannel(channelID); err == nil && ch != nil {
			pluginKey = strings.TrimSpace(ch.GetSetting().TaskPluginKey)
		}
	}
	if pluginKey == "" {
		pluginKey = strings.TrimSpace(c.GetString("task_plugin_key"))
	}
	exprStr, _, exists := billing_setting.ResolveTaskBillingExpr(pluginKey, info.OriginModelName, info.UpstreamModelName)
	if exists && strings.TrimSpace(exprStr) != "" {
		facts := map[string]any{"count": 1}
		cost, trace, err := billingexpr.RunExprWithRequest(exprStr, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: facts})
		if err != nil || cost < 0 {
			if err == nil {
				err = errors.New("negative voice clone price expression result")
			}
			return hosttypes.PriceData{}, err
		}
		groupRatioInfo := helper.HandleGroupRatio(c, info)
		quota, _ := common.QuotaRoundChecked(cost * common.QuotaPerUnit * groupRatioInfo.GroupRatio)
		info.TieredBillingSnapshot = &billingexpr.BillingSnapshot{
			BillingMode:               billing_setting.BillingModeTieredExpr,
			ModelName:                 info.OriginModelName,
			ExprString:                exprStr,
			ExprHash:                  billingexpr.ExprHashString(exprStr),
			GroupRatio:                groupRatioInfo.GroupRatio,
			EstimatedQuotaBeforeGroup: cost * common.QuotaPerUnit,
			EstimatedQuotaAfterGroup:  quota,
			EstimatedTier:             trace.MatchedTier,
			QuotaPerUnit:              common.QuotaPerUnit,
			ExprVersion:               billingexpr.ExprVersion(exprStr),
			TaskUsageBilling:          true,
			UsageFacts:                facts,
		}
		return hosttypes.PriceData{
			Quota:             quota,
			QuotaToPreConsume: quota,
			GroupRatioInfo:    groupRatioInfo,
		}, nil
	}
	return helper.ModelPriceHelperPerCall(c, info)
}

// AudioCreateVoice handles POST /v1/audio/voices
// Pre-consumes per-request quota for minimax-voice-clone, forwards to upstream, settles on 2xx with voice_id, refunds on failure.
func AudioCreateVoice(c *gin.Context) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, audioVoiceCreateBodyLimitBytes+1))
	if err != nil {
		audioVoiceJSONError(c, http.StatusBadRequest, "invalid_request_error", "invalid_body", "failed to read request body")
		return
	}
	if len(rawBody) > audioVoiceCreateBodyLimitBytes {
		audioVoiceJSONError(c, http.StatusRequestEntityTooLarge, "invalid_request_error", "body_too_large", "request body exceeds 64KB")
		return
	}
	var req AudioVoiceCreateRequest
	if err := json.Unmarshal(rawBody, &req); err != nil {
		audioVoiceJSONError(c, http.StatusBadRequest, "invalid_request_error", "invalid_json", "invalid JSON request body")
		return
	}
	upstreamModel, err := validateAudioVoiceCreateRequest(&req)
	if err != nil {
		audioVoiceJSONError(c, http.StatusBadRequest, "invalid_request_error", "invalid_request", err.Error())
		return
	}

	channel, usingGroup, selectedKey, err := selectAudioVoiceChannel(c, upstreamModel)
	if err != nil {
		audioVoiceJSONError(c, http.StatusServiceUnavailable, "new_api_error", "voice_channel_unavailable", err.Error())
		return
	}
	common.SetContextKey(c, constant.ContextKeyOriginalModel, upstreamModel)
	common.SetContextKey(c, constant.ContextKeyUsingGroup, usingGroup)
	common.SetContextKey(c, constant.ContextKeyChannelId, channel.Id)
	common.SetContextKey(c, constant.ContextKeyChannelType, channel.Type)
	common.SetContextKey(c, constant.ContextKeyChannelKey, selectedKey)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, channel.GetBaseURL())
	common.SetContextKey(c, constant.ContextKeyChannelSetting, channel.GetSetting())
	common.SetContextKey(c, constant.ContextKeyChannelOtherSetting, channel.GetOtherSettings())

	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		audioVoiceJSONError(c, http.StatusInternalServerError, "server_error", "relay_info_failed", err.Error())
		return
	}
	relayInfo.InitChannelMeta(c)
	relayInfo.OriginModelName = upstreamModel
	relayInfo.UpstreamModelName = upstreamModel

	priceData, err := resolveAudioVoiceClonePrice(c, relayInfo)
	if err != nil {
		audioVoiceJSONError(c, http.StatusBadRequest, "billing_error", "model_price_error", err.Error())
		return
	}
	relayInfo.PriceData = priceData
	relayInfo.ForcePreConsume = true

	if priceData.Quota > 0 || !priceData.FreeModel {
		if apiErr := service.PreConsumeBilling(c, priceData.Quota, relayInfo); apiErr != nil {
			c.JSON(apiErr.StatusCode, gin.H{"error": apiErr.Error})
			return
		}
	}

	settled := false
	defer func() {
		if !settled && relayInfo.Billing != nil && relayInfo.Billing.NeedsRefund() {
			relayInfo.Billing.Refund(c)
		}
	}()

	upstreamPayload := map[string]any{
		"model":   upstreamModel,
		"name":    req.Name,
		"url":     req.URL,
		"consent": true,
	}
	if req.PreviewText != "" {
		upstreamPayload["preview_text"] = req.PreviewText
	}
	if req.LanguageTag != "" {
		upstreamPayload["language_tag"] = req.LanguageTag
	}
	if req.NeedNoiseReduction != nil {
		upstreamPayload["need_noise_reduction"] = *req.NeedNoiseReduction
	}
	encodedPayload, err := json.Marshal(upstreamPayload)
	if err != nil {
		audioVoiceJSONError(c, http.StatusInternalServerError, "server_error", "encode_failed", "failed to encode upstream request")
		return
	}

	baseURL := strings.TrimRight(relayInfo.ChannelBaseUrl, "/")
	apiKey := strings.TrimSpace(relayInfo.ApiKey)
	if baseURL == "" || apiKey == "" {
		audioVoiceJSONError(c, http.StatusServiceUnavailable, "new_api_error", "voice_channel_unavailable", "voice channel is missing base URL or API key")
		return
	}

	upReq, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, baseURL+"/v1/audio/voices", bytes.NewReader(encodedPayload))
	if err != nil {
		audioVoiceJSONError(c, http.StatusInternalServerError, "server_error", "upstream_request_error", "failed to build upstream request")
		return
	}
	upReq.Header.Set("Authorization", "Bearer "+apiKey)
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("Accept", "application/json")

	resp, err := audioVoiceCloneClient.Do(upReq)
	if err != nil {
		logger.LogError(c, fmt.Sprintf("audio voice clone upstream error: %s", sanitizeVoiceUpstreamError(err.Error())))
		audioVoiceJSONError(c, http.StatusBadGateway, "upstream_error", "voice_clone_failed", "upstream voice clone request failed")
		return
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		audioVoiceJSONError(c, http.StatusBadGateway, "upstream_error", "voice_clone_read_failed", "failed to read upstream voice clone response")
		return
	}
	if resp.StatusCode/100 != 2 {
		msg := sanitizeVoiceUpstreamError(string(respBody))
		var parsedErr struct {
			Error struct {
				Message string `json:"message"`
				Type    string `json:"type"`
			} `json:"error"`
		}
		if json.Unmarshal(respBody, &parsedErr) == nil && strings.TrimSpace(parsedErr.Error.Message) != "" {
			msg = sanitizeVoiceUpstreamError(parsedErr.Error.Message)
		}
		status := resp.StatusCode
		if status < 400 || status > 599 {
			status = http.StatusBadGateway
		}
		audioVoiceJSONError(c, status, "invalid_request_error", "voice_clone_rejected", msg)
		return
	}

	var created struct {
		VoiceID string `json:"voice_id"`
		Name    string `json:"name"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(respBody, &created); err != nil || strings.TrimSpace(created.VoiceID) == "" {
		audioVoiceJSONError(c, http.StatusBadGateway, "upstream_error", "voice_clone_invalid_response", "upstream did not return a valid voice_id")
		return
	}

	if err := service.SettleBilling(c, relayInfo, priceData.Quota); err != nil {
		logger.LogError(c, fmt.Sprintf("failed to settle audio voice clone quota: %s", err.Error()))
	}
	settled = true

	other := model.NewLogOther()
	other.SetPublic("group_ratio", relayInfo.PriceData.GroupRatioInfo.GroupRatio)
	other.SetPublic("voice_id", created.VoiceID)
	if snap := relayInfo.TieredBillingSnapshot; snap != nil {
		other.SetPublic("billing_mode", "tiered_expr")
		other.SetPublic("expr_b64", base64.StdEncoding.EncodeToString([]byte(snap.ExprString)))
		other.SetPublic("matched_tier", snap.EstimatedTier)
	}
	model.RecordConsumeLog(c, relayInfo.UserId, model.RecordConsumeLogParams{
		ChannelId: relayInfo.ChannelId,
		ModelName: relayInfo.OriginModelName,
		TokenName: c.GetString("token_name"),
		Quota:     priceData.Quota,
		Content:   []*common.Message{common.NewMessage("Voice clone: {{name}}", map[string]any{"name": req.Name})},
		TokenId:   relayInfo.TokenId,
		Group:     relayInfo.UsingGroup,
		Other:     other,
	})
	model.UpdateUserUsedQuotaAndRequestCount(relayInfo.UserId, priceData.Quota)
	model.UpdateChannelUsedQuota(relayInfo.ChannelId, priceData.Quota)

	if strings.TrimSpace(created.Name) == "" {
		created.Name = req.Name
	}
	if strings.TrimSpace(created.Status) == "" {
		created.Status = "completed"
	}
	c.JSON(http.StatusCreated, gin.H{
		"voice_id": strings.TrimSpace(created.VoiceID),
		"name":     strings.TrimSpace(created.Name),
		"status":   strings.TrimSpace(created.Status),
	})
}
