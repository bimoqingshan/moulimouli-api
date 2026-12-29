package controller

import (
	"bytes"
	"cmp"
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type xunHuPayMerchant struct {
	appID, secret, gateway, mode, publicURL string
	displayName                             string
}

func xunHuPayConfig() (xunHuPayMerchant, bool) {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	s := operation_setting.GetPaymentSetting()
	merchant := xunHuPayMerchant{
		displayName: cmp.Or(s.XunHuPayDisplayName, "XunHuPay"),
		appID:       strings.TrimSpace(s.XunHuPayAppID), secret: strings.TrimSpace(s.XunHuPayAppSecret),
		gateway: s.XunHuPayGateway, mode: s.XunHuPayMode,
		publicURL: strings.TrimRight(cmp.Or(s.XunHuPayPublicURL, system_setting.ServerAddress), "/"),
	}
	return merchant, isPaymentComplianceConfirmed() && merchant.appID != "" && merchant.secret != "" && merchant.publicURL != "" && operation_setting.ValidXunHuPayGateway(merchant.gateway) && (merchant.mode == "qr_code" || merchant.mode == "redirect")
}

// XunHuPay 1.1 signs non-empty fields in lexical order, before URL encoding.
func (m xunHuPayMerchant) sign(fields map[string]string) string {
	parts := make([]string, 0, len(fields))
	keys := make([]string, 0, len(fields))
	for k, v := range fields {
		if k != "hash" && v != "" {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		parts = append(parts, k+"="+fields[k])
	}
	digest := md5.Sum([]byte(strings.Join(parts, "&") + m.secret))
	return hex.EncodeToString(digest[:])
}

func (m xunHuPayMerchant) verified(fields map[string]string) bool {
	return subtle.ConstantTimeCompare([]byte(m.sign(fields)), []byte(strings.ToLower(fields["hash"]))) == 1
}

// Keep the spelling of JSON numbers (including trailing zeroes) for signature verification.
func xunHuPayFields(body []byte) (map[string]string, common.RawMessage, error) {
	var raw map[string]common.RawMessage
	if err := common.Unmarshal(body, &raw); err != nil {
		return nil, nil, err
	}
	fields := make(map[string]string, len(raw))
	for k, v := range raw {
		switch common.GetJsonType(v) {
		case "string", "number", "boolean":
			fields[k] = common.JsonRawMessageToString(v)
		}
	}
	return fields, raw["data"], nil
}

var xunHuPayHTTP = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (m xunHuPayMerchant) call(ctx context.Context, path string, fields map[string]string) (map[string]string, error) {
	fields["appid"] = m.appID
	fields["time"] = strconv.FormatInt(time.Now().Unix(), 10)
	fields["nonce_str"] = common.GetUUID()
	fields["hash"] = m.sign(fields)
	body, err := common.Marshal(fields)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.gateway+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	res, err := xunHuPayHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("gateway HTTP %d", res.StatusCode)
	}
	body, err = io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	result, data, err := xunHuPayFields(body)
	if err != nil {
		return nil, err
	}
	if result["hash"] != "" && !m.verified(result) {
		return nil, errors.New("invalid gateway signature")
	}
	if result["errcode"] != "0" {
		return nil, fmt.Errorf("gateway error code %q", result["errcode"])
	}
	if path == "/payment/query.html" {
		order, _, err := xunHuPayFields(data)
		return order, err
	}
	return result, nil
}

func RequestXunHuPay(c *gin.Context) {
	merchant, enabled := xunHuPayConfig()
	if !enabled {
		paymentError(c, common.NewMessage("Payment information has not been configured by administrator"))
		return
	}
	var req AmountRequest
	if common.DecodeJson(c.Request.Body, &req) != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	id := c.GetInt("id")
	price, ok := onlineTopUpPrice(c, id, req.Amount)
	if !ok {
		return
	}
	fee := strconv.FormatFloat(price, 'f', 2, 64)
	money, err := strconv.ParseFloat(fee, 64)
	if err != nil || money <= 0 {
		paymentError(c, common.NewMessage("Invalid top-up amount"))
		return
	}
	order := model.TopUp{UserId: id, TradeNo: common.GetUUID(), Amount: storedTopUpAmount(req.Amount), Money: money, PaymentMethod: model.PaymentMethodXunHuPay, PaymentProvider: model.PaymentProviderXunHuPay, CreateTime: time.Now().Unix(), Status: common.TopUpStatusPending}
	returnURL := merchant.publicURL + "/wallet?show_history=true"
	result, err := merchant.call(c.Request.Context(), "/payment/do.html", map[string]string{
		"version": "1.1", "plugins": "yingce-xunhupay", "title": "余额充值", "trade_order_id": order.TradeNo, "total_fee": fee,
		"notify_url": merchant.publicURL + "/api/user/xunhupay/notify", "return_url": returnURL, "callback_url": returnURL,
	})
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("XunHuPay checkout failed trade_no=%s error=%v", order.TradeNo, err))
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}
	checkout := result["url_qrcode"]
	if merchant.mode == "redirect" {
		checkout = result["url"]
	}
	link, err := url.Parse(checkout)
	if err != nil || link.Scheme != "https" || link.Hostname() == "" || link.User != nil {
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}
	if err := order.Insert(); err != nil {
		logger.LogError(c.Request.Context(), common.LogText("XunHuPay order creation failed trade_no=%s error=%v", order.TradeNo, err))
		paymentError(c, common.NewMessage("Failed to create order"))
		return
	}
	common.ApiSuccess(c, gin.H{"mode": merchant.mode, "url": checkout, "trade_no": order.TradeNo, "expires_at": order.CreateTime + 300})
}

var xunHuPayYuan = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,2})?$`)

func settleXunHuPay(fields map[string]string, tradeNo, ip string) error {
	fee := cmp.Or(fields["total_fee"], fields["total_amount"])
	if tradeNo == "" || fields["status"] != "OD" || !xunHuPayYuan.MatchString(fee) {
		return errors.New("invalid payment result")
	}
	paid, err := decimal.NewFromString(fee)
	if err != nil {
		return err
	}
	LockOrder(tradeNo)
	defer UnlockOrder(tradeNo)
	_, err = model.RechargeXunHuPay(tradeNo, paid, ip)
	return err
}

func XunHuPayNotify(c *gin.Context) {
	merchant, enabled := xunHuPayConfig()
	body, err := io.ReadAll(c.Request.Body)
	body = bytes.TrimSpace(body)
	if !enabled || err != nil || len(body) == 0 {
		c.String(http.StatusBadRequest, "failure")
		return
	}
	fields := map[string]string{}
	if body[0] == '{' {
		fields, _, err = xunHuPayFields(body)
	} else {
		var form url.Values
		form, err = url.ParseQuery(string(body))
		for k, items := range form {
			if len(items) != 1 {
				c.String(http.StatusBadRequest, "failure")
				return
			}
			fields[k] = items[0]
		}
	}
	if err != nil || fields["appid"] != merchant.appID || !merchant.verified(fields) {
		c.String(http.StatusBadRequest, "failure")
		return
	}
	tradeNo := cmp.Or(fields["trade_order_id"], fields["out_trade_order"])
	if err := settleXunHuPay(fields, tradeNo, c.ClientIP()); err != nil {
		c.String(http.StatusBadRequest, "failure")
		return
	}
	c.String(http.StatusOK, "success")
}

func QueryXunHuPay(c *gin.Context) {
	merchant, enabled := xunHuPayConfig()
	var req struct {
		TradeNo string `json:"trade_no"`
	}
	if !enabled || common.DecodeJson(c.Request.Body, &req) != nil || req.TradeNo == "" {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	order := model.GetTopUpByTradeNo(req.TradeNo)
	if order == nil || order.UserId != c.GetInt("id") || order.PaymentProvider != model.PaymentProviderXunHuPay || order.TradeNo != req.TradeNo {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	if order.Status != common.TopUpStatusPending {
		common.ApiSuccess(c, order.Status)
		return
	}
	result, err := merchant.call(c.Request.Context(), "/payment/query.html", map[string]string{"out_trade_order": order.TradeNo})
	if err != nil || cmp.Or(result["out_trade_order"], result["trade_order_id"]) != order.TradeNo || (result["appid"] != "" && result["appid"] != merchant.appID) {
		paymentError(c, common.NewMessage("Payment request failed"))
		return
	}
	switch result["status"] {
	case "OD":
		if err := settleXunHuPay(result, order.TradeNo, c.ClientIP()); err != nil {
			paymentError(c, common.NewMessage("Payment request failed"))
			return
		}
		common.ApiSuccess(c, common.TopUpStatusSuccess)
	case "WP":
		common.ApiSuccess(c, common.TopUpStatusPending)
	case "CD":
		common.ApiSuccess(c, common.TopUpStatusExpired)
	default:
		paymentError(c, common.NewMessage("Payment request failed"))
	}
}
