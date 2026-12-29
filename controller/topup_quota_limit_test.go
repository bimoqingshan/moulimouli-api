package controller

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestTopUpQuotaValidation(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	testCases := []struct {
		name        string
		displayType string
		amount      int64
		wantQuota   int
		wantErr     bool
	}{
		{
			name:        "currency amount below limit",
			displayType: operation_setting.QuotaDisplayTypeUSD,
			amount:      4294,
			wantQuota:   2_147_000_000,
		},
		{
			name:        "currency amount above limit",
			displayType: operation_setting.QuotaDisplayTypeUSD,
			amount:      4295,
			wantQuota:   2_147_500_000,
		},
		{
			name:        "token amount preserves settlement truncation",
			displayType: operation_setting.QuotaDisplayTypeTokens,
			amount:      2_147_500_000,
			wantQuota:   2_147_500_000,
		},
		{
			name:        "token amount above legacy int32 range",
			displayType: operation_setting.QuotaDisplayTypeTokens,
			amount:      4_294_500_000,
			wantQuota:   4_294_500_000,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			operation_setting.GetGeneralSetting().QuotaDisplayType = tc.displayType
			quota, err := getTopUpQuota(tc.amount)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantQuota, quota)
		})
	}
}

func TestValidateTopUpQuotaReturnsMaximumAmount(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	maxAmount := decimal.NewFromInt(common.MaxWalletQuota).
		Div(decimal.NewFromFloat(common.QuotaPerUnit)).
		Floor().IntPart()

	_, err := validateTopUpQuota(maxAmount)
	require.NoError(t, err)
	_, err = validateTopUpQuota(maxAmount + 1)
	require.EqualError(t, err, fmt.Sprintf("Top-up amount cannot exceed %d", maxAmount))
}

func TestRequestAmountRejectsTopUpThatCannotBeSettled(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	maxAmount := decimal.NewFromInt(common.MaxWalletQuota).
		Div(decimal.NewFromFloat(common.QuotaPerUnit)).
		Floor().IntPart()
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/api/user/amount",
		strings.NewReader(fmt.Sprintf(`{"amount":%d}`, maxAmount+1)),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	RequestAmount(ctx)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, fmt.Sprintf(`{"message":"error","data":"Top-up amount cannot exceed %d","message_key":"Top-up amount cannot exceed {{max}}","message_params":{"max":%d}}`, maxAmount, maxAmount), recorder.Body.String())
}

func TestRequestAmountRejectsTopUpThatWouldOverflowWallet(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	oldDB := model.DB
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}))
	model.DB = db
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
		model.DB = oldDB
		sqlDB, dbErr := db.DB()
		if dbErr == nil {
			require.NoError(t, sqlDB.Close())
		}
	})

	require.NoError(t, model.DB.Create(&model.User{
		Id:       42,
		Username: "topup_capacity_user",
		Quota:    common.MaxWalletQuota - 100_000,
		Status:   common.UserStatusEnabled,
	}).Error)

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", 42)
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/api/user/amount",
		strings.NewReader(`{"amount":1}`),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	RequestAmount(ctx)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, `{"message":"error","data":"Top-up quota limit exceeded","message_key":"Top-up quota limit exceeded"}`, recorder.Body.String())
}

func TestValidateCreditedQuotaRejectsOverflow(t *testing.T) {
	_, err := validateCreditedQuota(decimal.NewFromInt(int64(common.MaxWalletQuota / 2)))
	require.NoError(t, err)
	_, err = validateCreditedQuota(decimal.Zero)
	require.EqualError(t, err, "Top-up quota must be greater than 0")
	_, err = validateCreditedQuota(decimal.NewFromInt(common.MaxWalletQuota + 1))
	require.EqualError(
		t,
		err,
		"Top-up quota exceeds the range the system can represent",
	)
}

func TestStripeCreditedQuotaIncludesGroupRatio(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldTopupGroupRatio := common.TopupGroupRatio2JSONString()
	common.QuotaPerUnit = 500000
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"vip":2}`))
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(oldTopupGroupRatio))
	})

	_, err := validateCreditedQuota(getStripeCreditedQuota(2147, "vip"))
	require.NoError(t, err)
	_, err = validateCreditedQuota(getStripeCreditedQuota(2148, "vip"))
	require.NoError(t, err)
	_, err = validateCreditedQuota(getStripeCreditedQuota(int64(common.MaxWalletQuota), "vip"))
	require.Error(t, err)

	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"free":0}`))
	assert.True(t, decimal.NewFromInt(500000).Equal(getStripeCreditedQuota(1, "free")))
}

func TestCNYTopUpPricingQuotaAndSettlement(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	oldPrice := operation_setting.Price
	oldExchangeRate := operation_setting.USDExchangeRate
	oldDiscount := operation_setting.GetPaymentSetting().AmountDiscount
	oldTopupGroupRatio := common.TopupGroupRatio2JSONString()

	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
	operation_setting.Price = 7
	operation_setting.USDExchangeRate = 7
	operation_setting.GetPaymentSetting().AmountDiscount = map[int]float64{100: 0.9}
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"default":1}`))

	db := modelManagementDB(t, "sqlite", "")
	require.NoError(t, db.AutoMigrate(&model.TopUp{}, &model.Log{}))

	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
		operation_setting.Price = oldPrice
		operation_setting.USDExchangeRate = oldExchangeRate
		operation_setting.GetPaymentSetting().AmountDiscount = oldDiscount
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(oldTopupGroupRatio))
	})

	assert.Equal(t, 10.0, getPayMoney(10, "default"))
	assert.Equal(t, 1.0, getPayMoney(1, "default"))
	assert.Equal(t, 39.0, getPayMoney(39, "default"))
	assert.Equal(t, 90.0, getPayMoney(100, "default"))

	operation_setting.Price = 6.5
	assert.Equal(t, 65.0, getPayMoney(70, "default"))

	operation_setting.Price = 7
	operation_setting.USDExchangeRate = 0
	assert.Equal(t, 0.0, getPayMoney(10, "default"))
	_, err := getTopUpQuota(10)
	require.Error(t, err)

	operation_setting.USDExchangeRate = 7
	quota10, err := getTopUpQuota(10)
	require.NoError(t, err)
	assert.Equal(t, 714286, quota10)

	quota1, err := getTopUpQuota(1)
	require.NoError(t, err)
	assert.Equal(t, 71429, quota1)

	maxAmount := getMaxTopUpAmount()
	_, err = validateTopUpQuota(maxAmount)
	require.NoError(t, err)
	_, err = validateTopUpQuota(maxAmount + 1)
	require.EqualError(t, err, fmt.Sprintf("Top-up amount cannot exceed %d", maxAmount))

	user := model.User{Username: "cny_wallet_user", Group: "default", Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&user).Error)

	epayOrder := model.TopUp{
		UserId:          user.Id,
		Amount:          10,
		Money:           10,
		TradeNo:         "EPAY_CNY_10",
		PaymentMethod:   "alipay",
		PaymentProvider: model.PaymentProviderEpay,
		Status:          common.TopUpStatusPending,
	}
	require.NoError(t, db.Create(&epayOrder).Error)

	alreadyDone, err := model.RechargeEpay(epayOrder.TradeNo, "alipay", "127.0.0.1")
	require.NoError(t, err)
	assert.False(t, alreadyDone)
	require.NoError(t, db.First(&user, user.Id).Error)
	assert.Equal(t, 714286, user.Quota)

	alreadyDone, err = model.RechargeEpay(epayOrder.TradeNo, "alipay", "127.0.0.1")
	require.NoError(t, err)
	assert.True(t, alreadyDone)
	require.NoError(t, db.First(&user, user.Id).Error)
	assert.Equal(t, 714286, user.Quota)

	manualOrder := model.TopUp{
		UserId:          user.Id,
		Amount:          10,
		Money:           10,
		TradeNo:         "MANUAL_CNY_10",
		PaymentMethod:   "wxpay",
		PaymentProvider: model.PaymentProviderEpay,
		Status:          common.TopUpStatusPending,
	}
	require.NoError(t, db.Create(&manualOrder).Error)
	require.NoError(t, model.ManualCompleteTopUp(manualOrder.TradeNo, "127.0.0.1"))
	require.NoError(t, db.First(&user, user.Id).Error)
	assert.Equal(t, 714286*2, user.Quota)
}

func TestClientV1QuotaTransferCNYMode(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	oldExchangeRate := operation_setting.USDExchangeRate

	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
	operation_setting.USDExchangeRate = 7

	db := modelManagementDB(t, "sqlite", "")
	require.NoError(t, db.AutoMigrate(&model.ClientV1QuotaTransfer{}, &model.Option{}))

	var lastPayload map[string]any
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, common.Unmarshal(body, &lastPayload))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"granted":true,"ledger_entry_id":"led_test_1"}`))
	}))
	defer bridge.Close()

	fetchSetting := system_setting.GetFetchSetting()
	oldSSRF := fetchSetting.EnableSSRFProtection
	fetchSetting.EnableSSRFProtection = false
	common.OptionMapRWMutex.Lock()
	common.OptionMap[service.ClientV1OptionTransferConfig] = ""
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		fetchSetting.EnableSSRFProtection = oldSSRF
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
		operation_setting.USDExchangeRate = oldExchangeRate
		common.OptionMapRWMutex.Lock()
		delete(common.OptionMap, service.ClientV1OptionTransferConfig)
		common.OptionMapRWMutex.Unlock()
	})

	_, err := service.SaveClientV1TransferConfig(service.ClientV1TransferConfig{
		Targets: []service.ClientV1TransferTarget{
			{
				ID:            "moulimouli-aigc",
				Name:          "MouliMouli AIGC",
				NameZh:        "MouliMouli AIGC",
				EndpointURL:   bridge.URL + "/grant",
				HMACSecret:    "0123456789abcdef0123456789abcdef",
				CreditsPerUSD: 1,
				UnitLabel:     "Credits",
				UnitLabelZh:   "积分",
				MinUSD:        1,
				MaxUSD:        1000,
				Enabled:       true,
			},
		},
	})
	require.NoError(t, err)

	user := model.User{
		Username: "cny_transfer_user",
		Group:    "default",
		Quota:    2_000_000,
		Status:   common.UserStatusEnabled,
	}
	require.NoError(t, db.Create(&user).Error)

	entry10, err := service.ExecuteClientV1QuotaTransfer(
		httptest.NewRequest(http.MethodPost, "/", nil).Context(),
		user.Id,
		"moulimouli-aigc",
		10,
		"https://api.moulimouli.com",
	)
	require.NoError(t, err)
	assert.Equal(t, model.ClientV1TransferStatusCompleted, entry10.Status)
	assert.Equal(t, 714286, entry10.QuotaAmount)
	assert.Equal(t, 1.43, entry10.USDAmount)
	assert.Equal(t, 10.0, entry10.TargetCredits)
	assert.Equal(t, int64(10_000_000), entry10.TargetMicrocredits)
	assert.Equal(t, float64(10_000_000), lastPayload["amount_microcredits"])
	assert.Contains(t, lastPayload["note"], "¥10.00 -> 10.00 积分")
	require.NoError(t, db.First(&user, user.Id).Error)
	assert.Equal(t, 2_000_000-714286, user.Quota)

	entry1, err := service.ExecuteClientV1QuotaTransfer(
		httptest.NewRequest(http.MethodPost, "/", nil).Context(),
		user.Id,
		"moulimouli-aigc",
		1,
		"https://api.moulimouli.com",
	)
	require.NoError(t, err)
	assert.Equal(t, 71429, entry1.QuotaAmount)
	assert.Equal(t, 1.0, entry1.TargetCredits)
	require.NoError(t, db.First(&user, user.Id).Error)
	assert.Equal(t, 2_000_000-714286-71429, user.Quota)

	operation_setting.USDExchangeRate = 0
	_, err = service.ExecuteClientV1QuotaTransfer(
		httptest.NewRequest(http.MethodPost, "/", nil).Context(),
		user.Id,
		"moulimouli-aigc",
		5,
		"https://api.moulimouli.com",
	)
	require.Error(t, err)
	require.NoError(t, db.First(&user, user.Id).Error)
	assert.Equal(t, 2_000_000-714286-71429, user.Quota)
}
