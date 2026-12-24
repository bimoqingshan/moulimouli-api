package controller

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupCustomerServiceTest(t *testing.T) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	originalDB := model.DB
	originalLogDB := model.LOG_DB
	originalRedisEnabled := common.RedisEnabled
	originalOptions := common.OptionMap
	originalImage := common.CustomerServiceImage
	originalHash := common.CustomerServiceImageHash

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.SystemTask{}, &model.User{}, &model.Log{}, &model.AuditLog{}))

	model.DB = db
	model.LOG_DB = db
	common.RedisEnabled = false
	common.OptionMap = map[string]string{
		common.CustomerServiceImageOptionKey: "",
	}
	common.SetCustomerServiceImage("")

	t.Cleanup(func() {
		model.DB = originalDB
		model.LOG_DB = originalLogDB
		common.RedisEnabled = originalRedisEnabled
		common.OptionMap = originalOptions
		common.CustomerServiceImage = originalImage
		common.CustomerServiceImageHash = originalHash
	})
}

func makeCustomerServiceTestImage(t *testing.T, format string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 120, G: 200, B: 60, A: 255})

	var buf bytes.Buffer
	switch format {
	case "png":
		require.NoError(t, png.Encode(&buf, img))
	case "jpeg":
		require.NoError(t, jpeg.Encode(&buf, img, nil))
	case "gif":
		require.NoError(t, gif.Encode(&buf, img, nil))
	default:
		t.Fatalf("unsupported format: %s", format)
	}
	return buf.Bytes()
}

func uploadCustomerServiceMultipart(t *testing.T, fieldName, fileName string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if fieldName != "" {
		part, err := writer.CreateFormFile(fieldName, fileName)
		require.NoError(t, err)
		_, err = part.Write(content)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Set("id", 1)
	c.Set("role", common.RoleRootUser)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/option/customer_service_image", &body)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	UploadCustomerServiceImage(c)
	return recorder
}

func TestCustomerServiceImageUploadServeAndDelete(t *testing.T) {
	setupCustomerServiceTest(t)

	// Initially empty: endpoint returns 404 and status URL is empty.
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/customer_service/image", nil)
	GetCustomerServiceImage(c)
	assert.Equal(t, http.StatusNotFound, rec.Code)

	formats := []struct {
		format    string
		fileName  string
		mediaType string
	}{
		{format: "png", fileName: "cs.png", mediaType: "image/png"},
		{format: "jpeg", fileName: "cs.jpg", mediaType: "image/jpeg"},
		{format: "gif", fileName: "cs.gif", mediaType: "image/gif"},
	}

	for _, tc := range formats {
		t.Run("upload_"+tc.format, func(t *testing.T) {
			raw := makeCustomerServiceTestImage(t, tc.format)
			uploadRec := uploadCustomerServiceMultipart(t, "file", tc.fileName, raw)
			require.Equal(t, http.StatusOK, uploadRec.Code)

			var uploadResp struct {
				Success bool              `json:"success"`
				Data    map[string]string `json:"data"`
			}
			require.NoError(t, common.Unmarshal(uploadRec.Body.Bytes(), &uploadResp))
			require.True(t, uploadResp.Success)
			imageURL := uploadResp.Data["url"]
			assert.True(t, strings.HasPrefix(imageURL, "/api/customer_service/image?v="), "got url=%q", imageURL)

			// Verify DB persisted data URI.
			var stored model.Option
			require.NoError(t, model.DB.Where("key = ?", common.CustomerServiceImageOptionKey).Take(&stored).Error)
			assert.True(t, strings.HasPrefix(stored.Value, "data:"+tc.mediaType+";base64,"))

			// Serve without ?v= uses no-cache.
			getRec := httptest.NewRecorder()
			getCtx, _ := gin.CreateTestContext(getRec)
			getCtx.Request = httptest.NewRequest(http.MethodGet, "/api/customer_service/image", nil)
			GetCustomerServiceImage(getCtx)
			require.Equal(t, http.StatusOK, getRec.Code)
			assert.Equal(t, tc.mediaType, getRec.Header().Get("Content-Type"))
			assert.Equal(t, "nosniff", getRec.Header().Get("X-Content-Type-Options"))
			assert.Equal(t, "default-src 'none'; sandbox", getRec.Header().Get("Content-Security-Policy"))
			assert.Equal(t, "no-cache", getRec.Header().Get("Cache-Control"))
			assert.Equal(t, raw, getRec.Body.Bytes())
			etag := getRec.Header().Get("ETag")
			require.NotEmpty(t, etag)

			// Serve with matching ?v= uses immutable caching.
			versionedRec := httptest.NewRecorder()
			versionedCtx, _ := gin.CreateTestContext(versionedRec)
			versionedCtx.Request = httptest.NewRequest(http.MethodGet, imageURL, nil)
			GetCustomerServiceImage(versionedCtx)
			require.Equal(t, http.StatusOK, versionedRec.Code)
			assert.Equal(t, "public, max-age=31536000, immutable", versionedRec.Header().Get("Cache-Control"))

			// Matching If-None-Match returns 304 Not Modified.
			condRec := httptest.NewRecorder()
			condCtx, _ := gin.CreateTestContext(condRec)
			condCtx.Request = httptest.NewRequest(http.MethodGet, imageURL, nil)
			condCtx.Request.Header.Set("If-None-Match", etag)
			GetCustomerServiceImage(condCtx)
			assert.Equal(t, http.StatusNotModified, condRec.Code)

			// GET /api/status exposes lightweight URL only (no base64).
			statusRec := httptest.NewRecorder()
			statusCtx, _ := gin.CreateTestContext(statusRec)
			statusCtx.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)
			GetStatus(statusCtx)
			require.Equal(t, http.StatusOK, statusRec.Code)
			var statusResp struct {
				Success bool           `json:"success"`
				Data    map[string]any `json:"data"`
			}
			require.NoError(t, common.Unmarshal(statusRec.Body.Bytes(), &statusResp))
			require.True(t, statusResp.Success)
			assert.Equal(t, imageURL, statusResp.Data["customer_service_image_url"])

			// GET /api/option/ exposes CustomerServiceImageURL and omits CustomerServiceImage.
			optRec := httptest.NewRecorder()
			optCtx, _ := gin.CreateTestContext(optRec)
			optCtx.Request = httptest.NewRequest(http.MethodGet, "/api/option/", nil)
			GetOptions(optCtx)
			require.Equal(t, http.StatusOK, optRec.Code)
			var optResp struct {
				Success bool           `json:"success"`
				Data    []model.Option `json:"data"`
			}
			require.NoError(t, common.Unmarshal(optRec.Body.Bytes(), &optResp))
			require.True(t, optResp.Success)
			foundURL := ""
			foundRaw := false
			for _, opt := range optResp.Data {
				if opt.Key == common.CustomerServiceImageURLOptionKey {
					foundURL = opt.Value
				}
				if opt.Key == common.CustomerServiceImageOptionKey {
					foundRaw = true
				}
			}
			assert.Equal(t, imageURL, foundURL)
			assert.False(t, foundRaw, "raw base64 image must not be returned by GET /api/option/")
		})
	}

	// Delete clears option, serves 404, and clears status URL.
	delRec := httptest.NewRecorder()
	delCtx, _ := gin.CreateTestContext(delRec)
	delCtx.Set("id", 1)
	delCtx.Set("role", common.RoleRootUser)
	delCtx.Request = httptest.NewRequest(http.MethodDelete, "/api/option/customer_service_image", nil)
	DeleteCustomerServiceImage(delCtx)
	require.Equal(t, http.StatusOK, delRec.Code)
	assert.Empty(t, common.CustomerServiceImage)
	assert.Empty(t, common.CustomerServiceImageHash)

	afterDelRec := httptest.NewRecorder()
	afterDelCtx, _ := gin.CreateTestContext(afterDelRec)
	afterDelCtx.Request = httptest.NewRequest(http.MethodGet, "/api/customer_service/image", nil)
	GetCustomerServiceImage(afterDelCtx)
	assert.Equal(t, http.StatusNotFound, afterDelRec.Code)

	afterStatusRec := httptest.NewRecorder()
	afterStatusCtx, _ := gin.CreateTestContext(afterStatusRec)
	afterStatusCtx.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)
	GetStatus(afterStatusCtx)
	var afterStatusResp struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(afterStatusRec.Body.Bytes(), &afterStatusResp))
	assert.Equal(t, "", afterStatusResp.Data["customer_service_image_url"])
}

func TestCustomerServiceImageValidationRejections(t *testing.T) {
	setupCustomerServiceTest(t)

	tests := []struct {
		name       string
		fieldName  string
		fileName   string
		content    []byte
		wantStatus int
	}{
		{
			name:       "missing file",
			fieldName:  "",
			fileName:   "",
			content:    nil,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "empty file",
			fieldName:  "file",
			fileName:   "empty.png",
			content:    []byte{},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "svg rejected",
			fieldName:  "file",
			fileName:   "contact.svg",
			content:    []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "plain text renamed to png rejected",
			fieldName:  "file",
			fileName:   "fake.png",
			content:    []byte("not a real png"),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "oversized file rejected",
			fieldName:  "file",
			fileName:   "huge.png",
			content:    bytes.Repeat([]byte("A"), common.MaxCustomerServiceImageBytes+1),
			wantStatus: http.StatusRequestEntityTooLarge,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := uploadCustomerServiceMultipart(t, tc.fieldName, tc.fileName, tc.content)
			assert.Equal(t, tc.wantStatus, rec.Code)
			assert.Contains(t, rec.Body.String(), `"success":false`)
		})
	}

	// Direct write to read-only CustomerServiceImageURL option is rejected.
	err := model.UpdateOption(common.CustomerServiceImageURLOptionKey, "/custom")
	require.Error(t, err)
}
