package controller

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type xunHuPayTestTransport func(*http.Request) (*http.Response, error)

func (f xunHuPayTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestXunHuPayTopUp(t *testing.T) {
	for _, dialect := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.kind, func(t *testing.T) {
			dsn := os.Getenv(dialect.env)
			if dialect.env != "" && dsn == "" {
				t.Skipf("%s not configured", dialect.env)
			}
			db := modelManagementDB(t, dialect.kind, dsn)
			require.NoError(t, db.AutoMigrate(&model.TopUp{}, &model.Log{}, &model.SystemTask{}))
			user := model.User{Username: "wallet", Group: "default", Quota: 5}
			require.NoError(t, db.Create(&user).Error)
			settings := operation_setting.GetPaymentSetting()
			oldSettings, oldClient := *settings, xunHuPayHTTP
			oldDisplay, oldUnit := operation_setting.GetGeneralSetting().QuotaDisplayType, common.QuotaPerUnit
			oldPrice, oldMin := operation_setting.Price, operation_setting.MinTopUp
			t.Cleanup(func() {
				*settings = oldSettings
				xunHuPayHTTP = oldClient
				operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplay
				common.QuotaPerUnit = oldUnit
				operation_setting.Price, operation_setting.MinTopUp = oldPrice, oldMin
			})
			operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
			common.QuotaPerUnit = 500000
			operation_setting.Price, operation_setting.MinTopUp = 7.3, 1
			settings.ComplianceConfirmed = false
			settings.ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
			settings.AmountDiscount = map[int]float64{10: 0.9}
			settings.XunHuPayAppID = "merchant"
			settings.XunHuPayAppSecret = "test-only"
			settings.XunHuPayGateway = "https://api.xunhupay.com"
			settings.XunHuPayPublicURL = "https://shop.example.com"
			settings.XunHuPayMode = "qr_code"
			request := func(handler gin.HandlerFunc, id int, body string) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Set("id", id)
				c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
				handler(c)
				return w
			}
			assert.Contains(t, request(RequestXunHuPay, user.Id, `{"amount":10}`).Body.String(), `"message":"error"`)
			settings.ComplianceConfirmed = true
			merchant, enabled := xunHuPayConfig()
			require.True(t, enabled)
			assert.Contains(t, request(GetTopUpInfo, user.Id, "").Body.String(), `"enable_xunhupay_topup":true`)
			require.Error(t, model.UpdateOption("payment_setting.xunhupay_gateway", "https://example.com"))
			t.Run("wallet display name", func(t *testing.T) {
				const key = "payment_setting.xunhupay_display_name"
				saveName := func(value any) bool {
					t.Helper()
					body, err := common.Marshal(gin.H{"key": key, "value": value})
					require.NoError(t, err)
					return decodeAPIResponse(t, request(UpdateOption, user.Id, string(body))).Success
				}
				walletMethod := func() map[string]string {
					t.Helper()
					var info struct {
						Data struct {
							Methods []map[string]string `json:"pay_methods"`
						} `json:"data"`
					}
					require.NoError(t, common.DecodeJson(request(GetTopUpInfo, user.Id, "").Body, &info))
					for _, method := range info.Data.Methods {
						if method["type"] == model.PaymentMethodXunHuPay {
							return method
						}
					}
					t.Fatal("missing XunHuPay method")
					return nil
				}
				method := walletMethod()
				require.Equal(t, "XunHuPay", method["name"])
				name := strings.Repeat("支", 31) + "💳"
				require.True(t, saveName("  "+name+"  "))
				method["name"] = name
				require.Equal(t, method, walletMethod())
				assert.False(t, saveName(name+"付"))
				assert.False(t, saveName(42))
				assert.False(t, saveName("收款\n方式"))
				require.NoError(t, model.LoadOptionsFromDatabase())
				assert.Equal(t, method, walletMethod())
				assert.Equal(t, name, common.OptionMap[key])
				require.True(t, saveName("  "))
				assert.Equal(t, "XunHuPay", walletMethod()["name"])
			})
			var tradeNo string
			xunHuPayHTTP = &http.Client{Transport: xunHuPayTestTransport(func(r *http.Request) (*http.Response, error) {
				var params map[string]string
				require.NoError(t, common.DecodeJson(r.Body, &params))
				assert.Equal(t, "api.xunhupay.com", r.URL.Host)
				assert.True(t, merchant.verified(params))
				assert.Equal(t, "merchant", params["appid"])
				var body string
				switch r.URL.Path {
				case "/payment/do.html":
					tradeNo = params["trade_order_id"]
					assert.NotEmpty(t, tradeNo)
					assert.Equal(t, "65.70", params["total_fee"])
					assert.Equal(t, "https://shop.example.com/api/user/xunhupay/notify", params["notify_url"])
					body = `{"errcode":"0","url_qrcode":"https://example.com/qr.png","url":"https://example.com/checkout"}`
				case "/payment/query.html":
					assert.Equal(t, tradeNo, params["out_trade_order"])
					body = fmt.Sprintf(`{"errcode":0,"data":{"out_trade_order":%q,"status":"OD","total_amount":"65.7"}}`, tradeNo)
				default:
					t.Fatalf("unexpected path: %s", r.URL.Path)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			assert.Contains(t, request(RequestXunHuPay, user.Id, `{"amount":10}`).Body.String(), "https://example.com/qr.png")
			require.NotEmpty(t, tradeNo)
			fields := map[string]string{"appid": "merchant", "trade_order_id": tradeNo, "total_fee": "65.70", "status": "OD"}
			for key, value := range map[string]string{"appid": "wrong", "status": "WP", "total_fee": "65.71", "trade_order_id": "missing", "hash": "invalid"} {
				original := fields[key]
				fields[key] = value
				if key != "hash" {
					fields["hash"] = merchant.sign(fields)
				}
				payload, err := common.Marshal(fields)
				require.NoError(t, err)
				assert.Equal(t, 400, request(XunHuPayNotify, 0, string(payload)).Code, key)
				fields[key] = original
			}
			require.NoError(t, db.First(&user, user.Id).Error)
			assert.Equal(t, 5, user.Quota)
			fields["hash"] = merchant.sign(fields)
			form := url.Values{}
			for key, value := range fields {
				form.Set(key, value)
			}
			for range 2 {
				w := request(XunHuPayNotify, 0, form.Encode())
				assert.Equal(t, 200, w.Code)
				assert.Equal(t, "success", w.Body.String())
			}
			require.NoError(t, db.First(&user, user.Id).Error)
			assert.Equal(t, 5000005, user.Quota)
			settings.XunHuPayMode = "redirect"
			assert.Contains(t, request(RequestXunHuPay, user.Id, `{"amount":10}`).Body.String(), "https://example.com/checkout")
			query := fmt.Sprintf(`{"trade_no":%q}`, tradeNo)
			assert.Contains(t, request(QueryXunHuPay, user.Id+1, query).Body.String(), `"message":"error"`)
			assert.Contains(t, request(QueryXunHuPay, user.Id, query).Body.String(), `"data":"success"`)
			fields["trade_order_id"] = tradeNo
			fields["hash"] = merchant.sign(fields)
			payload, err := common.Marshal(fields)
			require.NoError(t, err)
			assert.Equal(t, 200, request(XunHuPayNotify, 0, string(payload)).Code)
			require.NoError(t, db.First(&user, user.Id).Error)
			assert.Equal(t, 10000005, user.Quota)
		})
	}
}
