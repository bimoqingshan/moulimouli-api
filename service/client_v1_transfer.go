package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/shopspring/decimal"
)

const ClientV1OptionTransferConfig = "ClientV1TransferConfig"

const (
	ClientV1BridgeHeaderTimestamp  = "X-Mouli-Timestamp"
	ClientV1BridgeHeaderTransferID = "X-Mouli-Transfer-Id"
	ClientV1BridgeHeaderSignature  = "X-Mouli-Signature"
)

type ClientV1TransferTarget struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	NameZh        string  `json:"nameZh"`
	EndpointURL   string  `json:"endpointUrl"`
	HMACSecret    string  `json:"hmacSecret,omitempty"`
	CreditsPerUSD float64 `json:"creditsPerUsd"`
	UnitLabel     string  `json:"unitLabel"`
	UnitLabelZh   string  `json:"unitLabelZh"`
	MinUSD        float64 `json:"minUsd"`
	MaxUSD        float64 `json:"maxUsd"`
	Enabled       bool    `json:"enabled"`
}

// ClientV1TransferTargetAdminView hides raw HMAC secrets from admin GET responses.
type ClientV1TransferTargetAdminView struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	NameZh        string  `json:"nameZh"`
	EndpointURL   string  `json:"endpointUrl"`
	HasSecret     bool    `json:"hasSecret"`
	CreditsPerUSD float64 `json:"creditsPerUsd"`
	UnitLabel     string  `json:"unitLabel"`
	UnitLabelZh   string  `json:"unitLabelZh"`
	MinUSD        float64 `json:"minUsd"`
	MaxUSD        float64 `json:"maxUsd"`
	Enabled       bool    `json:"enabled"`
}

// ClientV1TransferTargetPublicView exposes only safe display fields to end users.
type ClientV1TransferTargetPublicView struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	NameZh        string  `json:"nameZh"`
	CreditsPerUSD float64 `json:"creditsPerUsd"`
	UnitLabel     string  `json:"unitLabel"`
	UnitLabelZh   string  `json:"unitLabelZh"`
	MinUSD        float64 `json:"minUsd"`
	MaxUSD        float64 `json:"maxUsd"`
}

type ClientV1TransferConfig struct {
	Targets []ClientV1TransferTarget `json:"targets"`
}

type ClientV1TransferConfigAdminView struct {
	Targets []ClientV1TransferTargetAdminView `json:"targets"`
}

func DefaultClientV1TransferConfig() ClientV1TransferConfig {
	return ClientV1TransferConfig{
		Targets: []ClientV1TransferTarget{
			{
				ID:            "moulimouli-aigc",
				Name:          "MouliMouli AIGC",
				NameZh:        "MouliMouli AIGC",
				EndpointURL:   "",
				CreditsPerUSD: 7.0,
				UnitLabel:     "Credits",
				UnitLabelZh:   "积分",
				MinUSD:        1.0,
				MaxUSD:        1000.0,
				Enabled:       false,
			},
		},
	}
}

func GetClientV1TransferConfig() ClientV1TransferConfig {
	raw, ok := readClientV1OptionJSON(ClientV1OptionTransferConfig)
	if !ok {
		return DefaultClientV1TransferConfig()
	}
	var cfg ClientV1TransferConfig
	if err := common.UnmarshalJsonStr(raw, &cfg); err != nil {
		return DefaultClientV1TransferConfig()
	}
	if cfg.Targets == nil {
		cfg.Targets = []ClientV1TransferTarget{}
	}
	return cfg
}

func RedactClientV1TransferConfig(cfg ClientV1TransferConfig) ClientV1TransferConfigAdminView {
	views := make([]ClientV1TransferTargetAdminView, 0, len(cfg.Targets))
	for _, t := range cfg.Targets {
		views = append(views, ClientV1TransferTargetAdminView{
			ID:            t.ID,
			Name:          t.Name,
			NameZh:        t.NameZh,
			EndpointURL:   t.EndpointURL,
			HasSecret:     t.HMACSecret != "",
			CreditsPerUSD: t.CreditsPerUSD,
			UnitLabel:     t.UnitLabel,
			UnitLabelZh:   t.UnitLabelZh,
			MinUSD:        t.MinUSD,
			MaxUSD:        t.MaxUSD,
			Enabled:       t.Enabled,
		})
	}
	return ClientV1TransferConfigAdminView{Targets: views}
}

func ListEnabledClientV1TransferTargets() []ClientV1TransferTargetPublicView {
	cfg := GetClientV1TransferConfig()
	out := make([]ClientV1TransferTargetPublicView, 0, len(cfg.Targets))
	for _, t := range cfg.Targets {
		if !t.Enabled || t.EndpointURL == "" || t.HMACSecret == "" {
			continue
		}
		out = append(out, ClientV1TransferTargetPublicView{
			ID:            t.ID,
			Name:          t.Name,
			NameZh:        t.NameZh,
			CreditsPerUSD: t.CreditsPerUSD,
			UnitLabel:     t.UnitLabel,
			UnitLabelZh:   t.UnitLabelZh,
			MinUSD:        t.MinUSD,
			MaxUSD:        t.MaxUSD,
		})
	}
	return out
}

func SaveClientV1TransferConfig(input ClientV1TransferConfig) (ClientV1TransferConfigAdminView, error) {
	existing := GetClientV1TransferConfig()
	existingByID := make(map[string]ClientV1TransferTarget, len(existing.Targets))
	for _, t := range existing.Targets {
		existingByID[t.ID] = t
	}

	seen := make(map[string]struct{}, len(input.Targets))
	targets := make([]ClientV1TransferTarget, 0, len(input.Targets))
	for _, item := range input.Targets {
		id := strings.TrimSpace(item.ID)
		name := strings.TrimSpace(item.Name)
		if id == "" || name == "" {
			return ClientV1TransferConfigAdminView{}, errors.New("each transfer target requires id and name")
		}
		if _, dup := seen[id]; dup {
			return ClientV1TransferConfigAdminView{}, errors.New("duplicate transfer target id: " + id)
		}
		seen[id] = struct{}{}

		endpoint := strings.TrimSpace(item.EndpointURL)
		if endpoint != "" {
			if !IsSafeClientV1HTTPURL(endpoint) {
				return ClientV1TransferConfigAdminView{}, errors.New("endpointUrl must be a valid http or https URL")
			}
			if err := ValidateSSRFProtectedFetchURL(endpoint); err != nil {
				return ClientV1TransferConfigAdminView{}, fmt.Errorf("endpointUrl rejected by SSRF policy: %w", err)
			}
		}
		secret := strings.TrimSpace(item.HMACSecret)
		if secret == "" {
			secret = existingByID[id].HMACSecret
		} else if len(secret) < 16 {
			return ClientV1TransferConfigAdminView{}, errors.New("hmacSecret must be at least 16 characters")
		}
		if item.Enabled && (endpoint == "" || secret == "") {
			return ClientV1TransferConfigAdminView{}, errors.New("enabled transfer target requires endpointUrl and hmacSecret")
		}
		rate := item.CreditsPerUSD
		if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
			return ClientV1TransferConfigAdminView{}, errors.New("creditsPerUsd must be positive")
		}
		minUSD := item.MinUSD
		if minUSD <= 0 {
			minUSD = 1.0
		}
		maxUSD := item.MaxUSD
		if maxUSD < minUSD || maxUSD > 100000 {
			maxUSD = max(minUSD, 1000.0)
		}
		nameZh := strings.TrimSpace(item.NameZh)
		if nameZh == "" {
			nameZh = name
		}
		unitLabel := strings.TrimSpace(item.UnitLabel)
		if unitLabel == "" {
			unitLabel = "Credits"
		}
		unitLabelZh := strings.TrimSpace(item.UnitLabelZh)
		if unitLabelZh == "" {
			unitLabelZh = "积分"
		}
		targets = append(targets, ClientV1TransferTarget{
			ID:            id,
			Name:          name,
			NameZh:        nameZh,
			EndpointURL:   endpoint,
			HMACSecret:    secret,
			CreditsPerUSD: rate,
			UnitLabel:     unitLabel,
			UnitLabelZh:   unitLabelZh,
			MinUSD:        minUSD,
			MaxUSD:        maxUSD,
			Enabled:       item.Enabled,
		})
	}

	next := ClientV1TransferConfig{Targets: targets}
	if err := writeClientV1OptionJSON(ClientV1OptionTransferConfig, next); err != nil {
		return ClientV1TransferConfigAdminView{}, err
	}
	return RedactClientV1TransferConfig(next), nil
}

func FindEnabledClientV1TransferTarget(targetID string) (*ClientV1TransferTarget, error) {
	id := strings.TrimSpace(targetID)
	cfg := GetClientV1TransferConfig()
	for i := range cfg.Targets {
		t := cfg.Targets[i]
		if t.ID == id && t.Enabled && t.EndpointURL != "" && t.HMACSecret != "" {
			copied := t
			return &copied, nil
		}
	}
	return nil, errors.New("transfer target is not available")
}

// ComputeClientV1BridgeHMAC signs timestamp + "." + rawBody with HMAC-SHA256.
func ComputeClientV1BridgeHMAC(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

type clientV1BridgeGrantPayload struct {
	TransferID         string  `json:"transfer_id"`
	Issuer             string  `json:"issuer"`
	ExternalUserID     string  `json:"external_user_id"`
	AmountMicrocredits int64   `json:"amount_microcredits"`
	USDAmount          float64 `json:"usd_amount"`
	Note               string  `json:"note"`
}

type clientV1BridgeGrantResponse struct {
	Granted       bool   `json:"granted"`
	Idempotent    bool   `json:"idempotent"`
	LedgerEntryID string `json:"ledger_entry_id"`
	Code          string `json:"code"`
	Error         string `json:"error"`
}

func newClientV1BridgeHTTPClient() *http.Client {
	base := GetSSRFProtectedHTTPClient()
	if base != nil {
		cloned := *base
		cloned.Timeout = 15 * time.Second
		cloned.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		return &cloned
	}
	return &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// ExecuteClientV1QuotaTransfer deducts quota from the user's main wallet and
// delivers an HMAC-signed idempotent credit grant to the target product.
// In CNY display mode, amount and target limits/rate are denominated in CNY yuan.
func ExecuteClientV1QuotaTransfer(ctx context.Context, userID int, targetID string, amount float64, issuer string) (*model.ClientV1QuotaTransfer, error) {
	target, err := FindEnabledClientV1TransferTarget(targetID)
	if err != nil {
		return nil, err
	}
	isCNY := operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeCNY
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < target.MinUSD || amount > target.MaxUSD {
		currencyUnit := "USD"
		if isCNY {
			currencyUnit = "CNY"
		}
		return nil, fmt.Errorf("amount must be between %.2f and %.2f %s", target.MinUSD, target.MaxUSD, currencyUnit)
	}

	var (
		quotaAmount int
		clamp       *common.QuotaClamp
		storedUSD   float64
	)
	if isCNY {
		exchangeRate := operation_setting.USDExchangeRate
		if exchangeRate <= 0 || math.IsNaN(exchangeRate) || math.IsInf(exchangeRate, 0) {
			return nil, errors.New("invalid exchange rate configuration")
		}
		quotaDecimal := decimal.NewFromFloat(amount).
			Mul(decimal.NewFromFloat(common.QuotaPerUnit)).
			Div(decimal.NewFromFloat(exchangeRate))
		quotaAmount, clamp = common.QuotaFromDecimalChecked(quotaDecimal)
		storedUSD = math.Round((amount/exchangeRate)*100) / 100
	} else {
		rawQuota := amount * common.QuotaPerUnit
		quotaAmount, clamp = common.QuotaRoundChecked(rawQuota)
		storedUSD = math.Round(amount*100) / 100
	}
	if clamp != nil || quotaAmount <= 0 {
		return nil, errors.New("transfer amount is out of safe quota range")
	}

	targetCredits := math.Round(amount*target.CreditsPerUSD*100) / 100
	targetMicro := int64(math.Round(targetCredits * 1_000_000))
	if targetMicro <= 0 {
		return nil, errors.New("converted target credits must be positive")
	}

	tok, err := generateClientV1OpaqueToken()
	if err != nil {
		return nil, err
	}
	transferID := "tr_" + tok[:24]
	entry := &model.ClientV1QuotaTransfer{
		TransferID:         transferID,
		UserID:             userID,
		TargetProduct:      target.ID,
		TargetUserSub:      strconv.Itoa(userID),
		QuotaAmount:        quotaAmount,
		USDAmount:          storedUSD,
		TargetCredits:      targetCredits,
		TargetMicrocredits: targetMicro,
	}
	if err := model.CreateClientV1QuotaTransferAndDeduct(entry); err != nil {
		return nil, err
	}
	return DispatchClientV1QuotaTransfer(ctx, entry, target, issuer)
}

// DispatchClientV1QuotaTransfer delivers (or idempotently retries) a pending
// transfer to the downstream platform. Deterministic 4xx rejections trigger an
// immediate atomic refund; 5xx/network failures keep the record pending for retry.
func DispatchClientV1QuotaTransfer(ctx context.Context, entry *model.ClientV1QuotaTransfer, target *ClientV1TransferTarget, issuer string) (*model.ClientV1QuotaTransfer, error) {
	if err := ValidateSSRFProtectedFetchURL(target.EndpointURL); err != nil {
		return entry, fmt.Errorf("target endpoint rejected by SSRF policy: %w", err)
	}
	note := fmt.Sprintf("MouliMouli 主站算力划转 ($%.2f -> %.2f %s)", entry.USDAmount, entry.TargetCredits, target.UnitLabelZh)
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeCNY && operation_setting.USDExchangeRate > 0 && common.QuotaPerUnit > 0 {
		cnyAmount := math.Round((float64(entry.QuotaAmount)/common.QuotaPerUnit)*operation_setting.USDExchangeRate*100) / 100
		note = fmt.Sprintf("MouliMouli 主站算力划转 (¥%.2f -> %.2f %s)", cnyAmount, entry.TargetCredits, target.UnitLabelZh)
	}
	payload := clientV1BridgeGrantPayload{
		TransferID:         entry.TransferID,
		Issuer:             strings.TrimRight(strings.TrimSpace(issuer), "/"),
		ExternalUserID:     entry.TargetUserSub,
		AmountMicrocredits: entry.TargetMicrocredits,
		USDAmount:          entry.USDAmount,
		Note:               note,
	}
	bodyBytes, err := common.Marshal(payload)
	if err != nil {
		return entry, err
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := ComputeClientV1BridgeHMAC(target.HMACSecret, ts, bodyBytes)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.EndpointURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return entry, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(ClientV1BridgeHeaderTimestamp, ts)
	req.Header.Set(ClientV1BridgeHeaderTransferID, entry.TransferID)
	req.Header.Set(ClientV1BridgeHeaderSignature, sig)

	resp, err := newClientV1BridgeHTTPClient().Do(req)
	if err != nil {
		return entry, errors.New("target platform unreachable; transfer kept pending for safe retry")
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var parsed clientV1BridgeGrantResponse
	_ = common.Unmarshal(respBytes, &parsed)

	if resp.StatusCode >= 200 && resp.StatusCode < 300 && parsed.Granted {
		completed, cerr := model.CompleteClientV1QuotaTransfer(entry.TransferID, parsed.LedgerEntryID)
		if cerr != nil {
			return entry, cerr
		}
		return completed, nil
	}

	// Deterministic client-side / binding failure -> refund immediately.
	if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusRequestTimeout {
		reason := strings.TrimSpace(parsed.Error)
		if reason == "" {
			reason = fmt.Sprintf("target platform rejected transfer (HTTP %d)", resp.StatusCode)
		}
		refunded, rerr := model.RefundClientV1QuotaTransfer(entry.TransferID, reason)
		if rerr != nil {
			return entry, rerr
		}
		return refunded, errors.New(reason)
	}

	// 5xx or 429 -> keep pending so user/system can retry with identical transfer_id.
	return entry, fmt.Errorf("target platform temporarily unavailable (HTTP %d); transfer kept pending for retry", resp.StatusCode)
}
