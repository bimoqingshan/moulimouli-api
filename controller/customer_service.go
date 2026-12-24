package controller

import (
	"errors"
	"io"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

const customerServiceImageETagVersion = "customer-service-image:v1"

// GetCustomerServiceImage serves the configured customer service contact image.
// Raw image bytes are stored as a validated data URI in options and served
// here with nosniff/sandbox headers and ETag revalidation.
func GetCustomerServiceImage(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	dataURI := common.CustomerServiceImage
	hash := common.CustomerServiceImageHash
	common.OptionMapRWMutex.RUnlock()

	if dataURI == "" {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	mediaType, data, err := common.DecodeCustomerServiceImageDataURI(dataURI)
	if err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}

	etag := common.ETagFor(customerServiceImageETagVersion, hash)
	c.Header("ETag", etag)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	if v := c.Query("v"); v != "" && v == hash {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		c.Header("Cache-Control", "no-cache")
	}

	if common.ETagMatches(c.GetHeader("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		c.Writer.WriteHeaderNow()
		return
	}
	c.Data(http.StatusOK, mediaType, data)
}

// UploadCustomerServiceImage validates and stores an uploaded raster image as
// the customer service contact image shown in the header dialog.
func UploadCustomerServiceImage(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, common.MaxCustomerServiceImageBytes+64*1024)
	fileHeader, err := c.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			common.ApiErrorStatus(c, http.StatusRequestEntityTooLarge, common.NewMessage("Image file exceeds the 2 MiB limit"))
			return
		}
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Please select an image file to upload"))
		return
	}
	if fileHeader.Size > common.MaxCustomerServiceImageBytes {
		common.ApiErrorStatus(c, http.StatusRequestEntityTooLarge, common.NewMessage("Image file exceeds the 2 MiB limit"))
		return
	}

	src, err := fileHeader.Open()
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Please select an image file to upload"))
		return
	}
	defer src.Close()

	raw, err := io.ReadAll(io.LimitReader(src, common.MaxCustomerServiceImageBytes+1))
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Please select an image file to upload"))
		return
	}
	if len(raw) > common.MaxCustomerServiceImageBytes {
		common.ApiErrorStatus(c, http.StatusRequestEntityTooLarge, common.NewMessage("Image file exceeds the 2 MiB limit"))
		return
	}

	dataURI, err := common.ValidateAndEncodeCustomerServiceImage(raw)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	if err := model.UpdateOption(common.CustomerServiceImageOptionKey, dataURI); err != nil {
		common.ApiError(c, err)
		return
	}

	recordManageAudit(c, "option.update", map[string]any{
		"key": common.CustomerServiceImageOptionKey,
	})
	common.OptionMapRWMutex.RLock()
	imageURL := common.CustomerServiceImageURL()
	common.OptionMapRWMutex.RUnlock()
	common.ApiSuccess(c, gin.H{"url": imageURL})
}

// DeleteCustomerServiceImage clears the stored customer service contact image.
func DeleteCustomerServiceImage(c *gin.Context) {
	if err := model.UpdateOption(common.CustomerServiceImageOptionKey, ""); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "option.update", map[string]any{
		"key": common.CustomerServiceImageOptionKey,
	})
	common.ApiSuccess(c, gin.H{"url": ""})
}
