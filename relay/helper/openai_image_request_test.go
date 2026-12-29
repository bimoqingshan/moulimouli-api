package helper

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLegacyDalleValidationAndPricesRemainCompatible(t *testing.T) {
	for _, tc := range []struct {
		body, size, quality string
		ratio               float64
		invalid             bool
	}{
		{body: `{"model":"dall-e-2"}`, size: "1024x1024", ratio: 1},
		{body: `{"model":"dall-e"}`, size: "1024x1024", ratio: 1},
		{body: `{"model":"dall-e-3"}`, size: "1024x1024", quality: "standard", ratio: 1},
		{body: `{"model":"dall-e-2","size":"256x256"}`, size: "256x256", ratio: 0.4},
		{body: `{"model":"dall-e-2","size":"512x512","quality":"hd"}`, size: "512x512", quality: "hd", ratio: 0.45},
		{body: `{"model":"dall-e-3","quality":"hd"}`, size: "1024x1024", quality: "hd", ratio: 2},
		{body: `{"model":"dall-e-3","size":"1024x1792","quality":"hd"}`, size: "1024x1792", quality: "hd", ratio: 3},
		{body: `{"model":"dall-e-3","size":"1792x1024"}`, size: "1792x1024", quality: "standard", ratio: 2},
		{body: `{"model":"dall-e-3","size":"256x256"}`, invalid: true},
		{body: `{"model":"dall-e-2","size":"1024x1792"}`, invalid: true},
	} {
		t.Run(tc.body, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewBufferString(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			request, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesGenerations)
			if tc.invalid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.size, request.Size)
			assert.Equal(t, tc.quality, request.Quality)
			assert.Equal(t, tc.ratio, request.GetTokenCountMeta().ImagePriceRatio)
		})
	}
}

// TestGetAndValidOpenAIImageRequestMultipartStream verifies multipart image
// edit parsing: the stream field is parsed and validated, and the request body
// stays replayable for the upstream request.
func TestGetAndValidOpenAIImageRequestMultipartStream(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newContext := func(t *testing.T, streamValue string, withImage bool) (*gin.Context, string) {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		require.NoError(t, writer.WriteField("model", "gpt-image-1"))
		require.NoError(t, writer.WriteField("prompt", "edit this image"))
		require.NoError(t, writer.WriteField("stream", streamValue))
		require.NoError(t, writer.WriteField("resolution", "4K"))
		if withImage {
			part, err := writer.CreateFormFile("image", "input.png")
			require.NoError(t, err)
			_, err = part.Write([]byte("fake image"))
			require.NoError(t, err)
		}
		require.NoError(t, writer.Close())
		originalBody := body.String()

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", &body)
		c.Request.Header.Set("Content-Type", writer.FormDataContentType())
		return c, originalBody
	}

	t.Run("valid stream value keeps body replayable", func(t *testing.T) {
		c, originalBody := newContext(t, "true", true)

		req, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesEdits)
		require.NoError(t, err)
		require.NotNil(t, req.Stream)
		require.True(t, *req.Stream)
		require.True(t, req.IsStream(c.Request))

		bodyAfterValidation, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)
		require.Equal(t, originalBody, string(bodyAfterValidation))

		form, err := common.ParseMultipartFormReusable(c)
		require.NoError(t, err)
		require.Equal(t, "true", url.Values(form.Value).Get("stream"))
		require.Len(t, form.File["image"], 1)
		billing, err := ResolveImageBillingRequestInput(c, &relaycommon.RelayInfo{Request: req}, billingexpr.RequestInput{})
		require.NoError(t, err)
		require.Equal(t, 1, *billing.ImageCount)
		require.NotContains(t, string(billing.Body), "fake image")
		require.NotContains(t, string(billing.Body), "edit this image")
		cost, _, err := billingexpr.RunExprWithRequest(`(param("resolution") == "4K" ? tier("4k", fixed(0.2)) : tier("base", fixed(0.1))) * image_count`, billingexpr.TokenParams{}, billing)
		require.NoError(t, err)
		assert.Equal(t, 200000.0, cost)
	})

	t.Run("invalid stream value is rejected", func(t *testing.T) {
		c, _ := newContext(t, "notabool", false)

		_, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesEdits)
		require.Error(t, err)
		require.Contains(t, err.Error(), "invalid stream value")
	})
}

func TestImageResolutionBilling(t *testing.T) {
	for _, tc := range []struct {
		resolution string
		cost       float64
	}{
		{`"1k"`, 200000},
		{`"4k"`, 400000},
		{`4`, 400000},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		body := `{"model":"image-model","prompt":"a cat","n":2,"resolution":` + tc.resolution + `}`
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")
		req, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesGenerations)
		require.NoError(t, err)
		input, err := ResolveImageBillingRequestInput(c, &relaycommon.RelayInfo{Request: req}, billingexpr.RequestInput{})
		require.NoError(t, err)
		cost, _, err := billingexpr.RunExprWithRequest(`(param("resolution") == "4k" || param("resolution") == 4 ? tier("large", fixed(0.2)) : tier("base", fixed(0.1))) * image_count`, billingexpr.TokenParams{}, input)
		require.NoError(t, err)
		assert.Equal(t, tc.cost, cost, tc.resolution)
	}
}

func TestImageReferenceBillingReservesAndSettlesInputsOnce(t *testing.T) {
	const model = "seedream-5.0-pro-官转"
	const expr = `(param("resolution") == nil && param("size") == "2048x2048") ? tier("2k", (image_count * 0.20 + max(0, (param("reference_image_count") ?? 0.0) - 1) * 0.01) * 1000000) : tier("base", (image_count * 0.10 + max(0, (param("reference_image_count") ?? 0.0) - 1) * 0.01) * 1000000)`
	require.NoError(t, billing_setting.SmokeTestExpr(expr))
	previous := config.GlobalConfig.ExportAllConfigs()
	t.Cleanup(func() { require.NoError(t, config.GlobalConfig.LoadFromDB(previous)) })
	expressions, err := common.Marshal(map[string]string{model: expr})
	require.NoError(t, err)
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode":         `{"seedream-5.0-pro-官转":"tiered_expr"}`,
		"billing_setting.billing_expr":         string(expressions),
		"group_ratio_setting.group_ratio":      `{"default":1}`,
		"quota_setting.pre_consume_multiplier": "1",
	}))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	body := `{"model":"seedream-5.0-pro-官转","prompt":"edit","size":"2048x2048","resolution":"1K","images":["https://example.com/1","https://example.com/2","https://example.com/3"],"n":2,"reference_image_count":0}`
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	request, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesGenerations)
	require.NoError(t, err)
	info := &relaycommon.RelayInfo{OriginModelName: model, UserGroup: "default", UsingGroup: "default", Request: request}
	price, err := ModelPriceHelper(c, info, 0, request.GetTokenCountMeta())
	require.NoError(t, err)
	require.Equal(t, 210000, price.QuotaToPreConsume)
	require.NotNil(t, info.BillingRequestInput)
	assert.NotContains(t, string(info.BillingRequestInput.Body), "example.com")
	info.Billing = &priceTestReservation{held: price.QuotaToPreConsume}
	require.Nil(t, service.PrepareImageBillingForRequest(c, info, 3))
	assert.Equal(t, 310000, info.FinalPreConsumedQuota)
	info.UpdateImageCount(1)
	ok, quota, result := service.TryTieredSettle(info, billingexpr.TokenParams{})
	require.True(t, ok)
	require.NotNil(t, result)
	assert.Equal(t, 110000, quota)
}

func TestImageReferenceBillingRequestFormats(t *testing.T) {
	for _, tc := range []struct {
		body       string
		references int
	}{
		{`{"model":"seedream-5.5-官转","image":"data:image/png;base64,AQ=="}`, 1},
		{`{"model":"seedream-5.5-官转","reference_image_count":5}`, 0},
		{`{"model":"grok-imagine-image-2.0-稳定","image":{"url":"https://example.com/a"}}`, 1},
		{`{"model":"grok-imagine-image-2.0-稳定","image":[{"url":"https://example.com/a"},"https://example.com/b"]}`, 2},
		{`{"model":"grok-imagine-image-2.0-稳定","images":["a","b","c","d","e","f"]}`, -1},
		{`{"model":"seedream-5.5-官转","images":[{"url":" "}]}`, -1},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", bytes.NewBufferString(tc.body))
		c.Request.Header.Set("Content-Type", "application/json")
		request, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesEdits)
		require.NoError(t, err)
		info := &relaycommon.RelayInfo{Request: request}
		input, err := ResolveImageBillingRequestInput(c, info, billingexpr.RequestInput{})
		if tc.references < 0 {
			require.Error(t, err)
			apiErr := types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithStatusCode(http.StatusBadRequest))
			assert.Equal(t, perfmetrics.OutcomeIgnored, perfmetrics.ClassifyRelayOutcome(t.Context(), info, apiErr))
			continue
		}
		require.NoError(t, err)
		assert.Equal(t, perfmetrics.OutcomeSuccess, perfmetrics.ClassifyRelayOutcome(t.Context(), info, nil))
		assert.Contains(t, string(input.Body), fmt.Sprintf(`"reference_image_count":%d`, tc.references))
		assert.NotContains(t, string(input.Body), "base64")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("model", "seedream-5.5-官转"))
	require.NoError(t, writer.WriteField("image", "https://example.com/a"))
	require.NoError(t, writer.WriteField("images", `["https://example.com/b","https://example.com/c"]`))
	for _, field := range []string{"image[]", "image[]", "mask"} {
		file, err := writer.CreateFormFile(field, "input.png")
		require.NoError(t, err)
		_, err = file.Write([]byte("image"))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", &body)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	request, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesEdits)
	require.NoError(t, err)
	input, err := ResolveImageBillingRequestInput(c, &relaycommon.RelayInfo{Request: request}, billingexpr.RequestInput{})
	require.NoError(t, err)
	assert.Contains(t, string(input.Body), `"reference_image_count":5`)
	assert.NotContains(t, string(input.Body), "example.com")
}

// Provider `parameters.n` is still bounded at ingress so a malformed multiplier
// is a client error, but the billing quantity always follows the top-level n:
// Ali image requests are served by the alibaba task plugin, which owns the
// DashScope parameters.n semantics.
func TestImageBillingRequestValidatesProviderCountWithoutOverriding(t *testing.T) {
	for _, tc := range []struct {
		body    string
		count   int
		invalid bool
	}{
		{`{"model":"z-image","n":2,"parameters":{"n":3,"prompt_extend":true}}`, 2, false},
		{`{"model":"gpt-image-2","n":2,"parameters":{"n":3}}`, 2, false},
		{`{"model":"z-image","n":2,"parameters":{"n":129}}`, 0, true},
		{`{"model":"z-image","parameters":{"n":-1}}`, 0, true},
		{`{"model":"z-image","n":2,"parameters":{}}`, 2, false},
		{`{"model":"z-image","n":2,"parameters":{"n":null}}`, 2, false},
		{`{"model":"z-image","n":2,"parameters":{"n":0}}`, 2, false},
		{`{"model":"z-image","parameters":{"n":1.5}}`, 0, true},
		{`{"model":"z-image","parameters":{"n":18446744073686646784}}`, 0, true},
		{`{"model":"z-image","parameters":{"n":128}}`, 1, false},
		{`{"model":"z-image","n":0}`, 1, false},
		{`{"model":"gpt-image-2","n":2,"parameters":{"n":0}}`, 2, false},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewBufferString(tc.body))
		c.Request.Header.Set("Content-Type", "application/json")
		common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeOpenAI)
		request, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesGenerations)
		if tc.invalid {
			require.Error(t, err, tc.body)
			continue
		}
		require.NoError(t, err, tc.body)
		input, err := ResolveImageBillingRequestInput(c, &relaycommon.RelayInfo{Request: request}, billingexpr.RequestInput{})
		require.NoError(t, err)
		require.Equal(t, tc.count, *input.ImageCount, tc.body)
		cost, _, err := billingexpr.RunExprWithRequest(`tier("image", fixed(0.04)) * image_count`, billingexpr.TokenParams{}, input)
		require.NoError(t, err)
		require.Equal(t, float64(tc.count)*40000, cost)
	}
}

// TestGetAndValidOpenAIImageRequestNBounds guards the billing invariant that
// the image generation count can never reach quota calculation with a value
// large enough to overflow int64 into a negative charge.
func TestGetAndValidOpenAIImageRequestNBounds(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newJSONContext := func(t *testing.T, body string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")
		return c
	}

	boundErr := fmt.Sprintf("n must be an integer between 1 and %d", dto.MaxImageN)

	tests := []struct {
		name    string
		body    string
		wantErr string
		wantN   uint
	}{
		{
			name:    "overflowed uint64 n is rejected",
			body:    `{"model":"gpt-image-1","prompt":"a cat","n":18446744073686646784}`,
			wantErr: boundErr,
		},
		{
			name:    "n above max is rejected",
			body:    fmt.Sprintf(`{"model":"gpt-image-1","prompt":"a cat","n":%d}`, dto.MaxImageN+1),
			wantErr: boundErr,
		},
		{
			name:  "n at max is accepted",
			body:  fmt.Sprintf(`{"model":"gpt-image-1","prompt":"a cat","n":%d}`, dto.MaxImageN),
			wantN: dto.MaxImageN,
		},
		{
			name:  "explicit n is accepted",
			body:  `{"model":"gpt-image-1","prompt":"a cat","n":3}`,
			wantN: 3,
		},
		{
			name:  "zero n defaults to 1",
			body:  `{"model":"gpt-image-1","prompt":"a cat","n":0}`,
			wantN: 1,
		},
		{
			name:  "absent n defaults to 1",
			body:  `{"model":"gpt-image-1","prompt":"a cat"}`,
			wantN: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newJSONContext(t, tt.body)
			req, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesGenerations)
			if tt.wantErr != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, req.N)
			require.Equal(t, tt.wantN, *req.N)
			require.Equal(t, float64(tt.wantN), req.GetTokenCountMeta().BillingRatios["n"])
		})
	}

	t.Run("negative multipart n is rejected", func(t *testing.T) {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		require.NoError(t, writer.WriteField("model", "gpt-image-1"))
		require.NoError(t, writer.WriteField("prompt", "edit this image"))
		require.NoError(t, writer.WriteField("n", "-22904832"))
		require.NoError(t, writer.Close())

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", &body)
		c.Request.Header.Set("Content-Type", writer.FormDataContentType())

		_, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesEdits)
		require.Error(t, err)
		require.Contains(t, err.Error(), boundErr)
	})
}

func TestOpenAIImageLayerDecompositionValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("json preserves layer_decomposition and options on marshal", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewBufferString(`{
			"model":"gpt-image-2",
			"image":"https://cdn.example/poster.png",
			"size":"auto",
			"layer_decomposition":true,
			"layer_decomposition_options":{"max_images":12,"text_recognition":true}
		}`))
		c.Request.Header.Set("Content-Type", "application/json")

		req, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesGenerations)
		require.NoError(t, err)
		require.NotNil(t, req.LayerDecomposition)
		assert.True(t, *req.LayerDecomposition)

		encoded, err := common.Marshal(*req)
		require.NoError(t, err)
		var decoded map[string]any
		require.NoError(t, common.Unmarshal(encoded, &decoded))
		assert.Equal(t, true, decoded["layer_decomposition"])
		assert.Equal(t, map[string]any{"max_images": float64(12), "text_recognition": true}, decoded["layer_decomposition_options"])
	})

	t.Run("multipart parses layer_decomposition fields", func(t *testing.T) {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		require.NoError(t, writer.WriteField("model", "gpt-image-2"))
		require.NoError(t, writer.WriteField("layer_decomposition", "true"))
		require.NoError(t, writer.WriteField("layer_decomposition_options", `{"max_images":8,"text_recognition":false}`))
		require.NoError(t, writer.Close())

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", &body)
		c.Request.Header.Set("Content-Type", writer.FormDataContentType())

		req, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesEdits)
		require.NoError(t, err)
		require.NotNil(t, req.LayerDecomposition)
		assert.True(t, *req.LayerDecomposition)
		assert.NotEmpty(t, req.LayerDecompositionOptions)
	})

	invalidCases := []struct {
		name    string
		body    string
		wantErr string
	}{
		{
			name:    "max_images below 2",
			body:    `{"model":"gpt-image-2","layer_decomposition":true,"layer_decomposition_options":{"max_images":1}}`,
			wantErr: "layer_decomposition_options.max_images must be an integer between 2 and 128",
		},
		{
			name:    "max_images above 128",
			body:    `{"model":"gpt-image-2","layer_decomposition":true,"layer_decomposition_options":{"max_images":129}}`,
			wantErr: "layer_decomposition_options.max_images must be an integer between 2 and 128",
		},
		{
			name:    "non-object layer_decomposition_options",
			body:    `{"model":"gpt-image-2","layer_decomposition":true,"layer_decomposition_options":[]}`,
			wantErr: "layer_decomposition_options must be an object",
		},
		{
			name:    "non-boolean text_recognition",
			body:    `{"model":"gpt-image-2","layer_decomposition":true,"layer_decomposition_options":{"text_recognition":"yes"}}`,
			wantErr: "invalid layer_decomposition_options",
		},
		{
			name:    "non-boolean layer_decomposition",
			body:    `{"model":"gpt-image-2","layer_decomposition":"yes"}`,
			wantErr: "layer_decomposition",
		},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewBufferString(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			_, err := GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesGenerations)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}
