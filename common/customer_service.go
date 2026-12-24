package common

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"strings"

	_ "golang.org/x/image/webp"
)

const (
	CustomerServiceImageOptionKey    = "CustomerServiceImage"
	CustomerServiceImageURLOptionKey = "CustomerServiceImageURL"
	MaxCustomerServiceImageBytes     = 2 * 1024 * 1024
)

var customerServiceImageFormats = map[string]string{
	"image/png":  "png",
	"image/jpeg": "jpeg",
	"image/webp": "webp",
	"image/gif":  "gif",
}

// SetCustomerServiceImage updates the in-memory customer service image data URI
// and its content hash. Callers must hold OptionMapRWMutex.Lock().
func SetCustomerServiceImage(dataURI string) {
	CustomerServiceImage = dataURI
	if dataURI == "" {
		CustomerServiceImageHash = ""
		return
	}
	sum := sha256.Sum256([]byte(dataURI))
	CustomerServiceImageHash = hex.EncodeToString(sum[:6])
}

// CustomerServiceImageURL returns the lightweight versioned public endpoint URL
// for the configured customer service image, or empty when unconfigured.
// Callers must hold OptionMapRWMutex.RLock().
func CustomerServiceImageURL() string {
	if CustomerServiceImageHash == "" {
		return ""
	}
	return "/api/customer_service/image?v=" + CustomerServiceImageHash
}

// ValidateAndEncodeCustomerServiceImage verifies that raw is a valid raster
// image (PNG, JPEG, WebP, or GIF) within the size limit and returns it encoded
// as a base64 data URI.
func ValidateAndEncodeCustomerServiceImage(raw []byte) (string, error) {
	if len(raw) == 0 {
		return "", NewMessage("Please select an image file to upload")
	}
	if len(raw) > MaxCustomerServiceImageBytes {
		return "", NewMessage("Image file exceeds the 2 MiB limit")
	}
	mediaType, err := validateCustomerServiceImageBytes(raw)
	if err != nil {
		return "", err
	}
	return "data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}

// DecodeCustomerServiceImageDataURI parses and re-validates a stored customer
// service image data URI back into its media type and raw image bytes.
func DecodeCustomerServiceImageDataURI(dataURI string) (string, []byte, error) {
	rest, ok := strings.CutPrefix(dataURI, "data:")
	if !ok {
		return "", nil, NewMessage("Only PNG, JPEG, WebP, and GIF images are supported")
	}
	mediaType, encoded, ok := strings.Cut(rest, ";base64,")
	if !ok {
		return "", nil, NewMessage("Only PNG, JPEG, WebP, and GIF images are supported")
	}
	if _, allowed := customerServiceImageFormats[mediaType]; !allowed {
		return "", nil, NewMessage("Only PNG, JPEG, WebP, and GIF images are supported")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) == 0 {
		return "", nil, NewMessage("Only PNG, JPEG, WebP, and GIF images are supported")
	}
	if len(raw) > MaxCustomerServiceImageBytes {
		return "", nil, NewMessage("Image file exceeds the 2 MiB limit")
	}
	detected, err := validateCustomerServiceImageBytes(raw)
	if err != nil || detected != mediaType {
		return "", nil, NewMessage("Only PNG, JPEG, WebP, and GIF images are supported")
	}
	return mediaType, raw, nil
}

func validateCustomerServiceImageBytes(raw []byte) (string, error) {
	mediaType := http.DetectContentType(raw)
	expectedFormat, allowed := customerServiceImageFormats[mediaType]
	if !allowed {
		return "", NewMessage("Only PNG, JPEG, WebP, and GIF images are supported")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || format != expectedFormat {
		return "", NewMessage("Only PNG, JPEG, WebP, and GIF images are supported")
	}
	return mediaType, nil
}
