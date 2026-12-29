package helper

import (
	"fmt"
	"maps"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
)

// ResolveIncomingBillingExprRequestInput freezes the request context a billing
// expression reads. Only expressions that call param() read the body; for the
// others it is not loaded, so a disk-cached body never moves into memory and
// the snapshot does not keep the whole request alive until settlement.
func ResolveIncomingBillingExprRequestInput(c *gin.Context, info *relaycommon.RelayInfo, readsBody bool) (billingexpr.RequestInput, error) {
	if info != nil && info.BillingRequestInput != nil {
		input := cloneRequestInput(*info.BillingRequestInput)
		merged := cloneStringMap(info.RequestHeaders)
		maps.Copy(merged, input.Headers)
		input.Headers = merged
		// A later expression, such as compact repricing, may read a body the
		// first expression did not need.
		if readsBody && input.Body == nil {
			bodyBytes, err := readIncomingBillingExprBody(c)
			if err != nil {
				return billingexpr.RequestInput{}, err
			}
			input.Body = bodyBytes
		}
		return input, nil
	}

	input := billingexpr.RequestInput{}
	if info != nil {
		input.Headers = cloneStringMap(info.RequestHeaders)
	}
	if !readsBody {
		return input, nil
	}

	bodyBytes, err := readIncomingBillingExprBody(c)
	if err != nil {
		return billingexpr.RequestInput{}, err
	}
	input.Body = bodyBytes
	return input, nil
}

// ResolveImageBillingRequestInput freezes only the validated scalar image
// parameters needed by pricing. Image files, prompts and base64 payloads are
// deliberately excluded, including for multipart edits.
func ResolveImageBillingRequestInput(c *gin.Context, info *relaycommon.RelayInfo, input billingexpr.RequestInput) (billingexpr.RequestInput, error) {
	request, ok := info.Request.(*dto.ImageRequest)
	if !ok {
		return input, nil
	}
	count, err := request.ImageCount(false)
	if err != nil {
		info.PerformanceBusinessRejection = true
		return input, err
	}
	body := map[string]any{"model": request.Model, "n": count, "size": request.Size, "quality": request.Quality}
	if raw := request.Extra["resolution"]; raw != nil {
		switch common.GetJsonType(raw) {
		case "string", "number":
			body["resolution"] = raw
		}
	} else if c != nil && c.Request != nil && c.Request.MultipartForm != nil {
		if resolution := c.Request.PostForm.Get("resolution"); resolution != "" {
			body["resolution"] = resolution
		}
	}
	if request.BillingParameters != nil {
		body["parameters"] = request.BillingParameters
	}
	// Prompt Hubs charges references once per submission, independently of
	// the number of images returned. Never accept a count from the caller.
	switch request.Model {
	case "seedream-5.5-官转", "seedream-5.0-pro-官转", "grok-imagine-image-2.0-稳定":
		limit := 14
		if request.Model == "grok-imagine-image-2.0-稳定" {
			limit = 5
		} else if imagePixelSize.MatchString(request.Size) {
			// Explicit pixel dimensions override the Seedream resolution hint.
			delete(body, "resolution")
		}
		references, err := imageReferenceCount(c, request)
		if err != nil {
			info.PerformanceBusinessRejection = true
			return input, err
		}
		if references > limit {
			info.PerformanceBusinessRejection = true
			return input, fmt.Errorf("at most %d reference images are allowed", limit)
		}
		body["reference_image_count"] = references
	}
	encoded, err := common.Marshal(body)
	if err != nil {
		return input, err
	}
	input.Body = encoded
	input.ImageCount = &count
	return input, nil
}

var (
	imagePixelSize      = regexp.MustCompile(`^[0-9]+x[0-9]+$`)
	imageReferenceField = regexp.MustCompile(`^images?(\[[0-9]*\])?$`)
)

func imageReferenceCount(c *gin.Context, request *dto.ImageRequest) (int, error) {
	count := 0
	fields := [][]byte{request.Image, request.Images}
	if c != nil && c.Request != nil && c.Request.MultipartForm != nil {
		// The parsed DTO already mirrors the first form value. Count from
		// the original form only, including repeated fields but excluding masks.
		fields = nil
		for key, files := range c.Request.MultipartForm.File {
			if imageReferenceField.MatchString(key) {
				count += len(files)
			}
		}
		for key, values := range c.Request.MultipartForm.Value {
			if !imageReferenceField.MatchString(key) {
				continue
			}
			for _, value := range values {
				value = strings.TrimSpace(value)
				if strings.HasPrefix(value, "[") || strings.HasPrefix(value, "{") {
					fields = append(fields, []byte(value))
				} else if value != "" {
					count++
				}
			}
		}
	}
	for _, raw := range fields {
		if len(raw) == 0 {
			continue
		}
		var value any
		if err := common.UnmarshalNoCopy(raw, &value); err != nil {
			return 0, fmt.Errorf("invalid image references: %w", err)
		}
		if value == nil {
			continue
		}
		references, ok := value.([]any)
		if !ok {
			references = []any{value}
		}
		for _, reference := range references {
			if object, ok := reference.(map[string]any); ok {
				reference = object["url"]
			}
			address, ok := reference.(string)
			if !ok || strings.TrimSpace(address) == "" {
				return 0, fmt.Errorf("invalid reference image address")
			}
			count++
		}
	}
	return count, nil
}

func BuildBillingExprRequestInputFromRequest(request dto.Request, headers map[string]string) (billingexpr.RequestInput, error) {
	input := billingexpr.RequestInput{
		Headers: cloneStringMap(headers),
	}
	if request == nil {
		return input, nil
	}

	bodyBytes, err := common.Marshal(request)
	if err != nil {
		return billingexpr.RequestInput{}, err
	}
	input.Body = bodyBytes
	return input, nil
}

func readIncomingBillingExprBody(c *gin.Context) ([]byte, error) {
	if c == nil || c.Request == nil || !isJSONContentType(c.Request.Header.Get("Content-Type")) {
		return nil, nil
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nil, err
	}
	return storage.Bytes()
}

func cloneRequestInput(src billingexpr.RequestInput) billingexpr.RequestInput {
	input := billingexpr.RequestInput{
		Headers: cloneStringMap(src.Headers),
	}
	if src.ImageCount != nil {
		count := *src.ImageCount
		input.ImageCount = &count
	}
	if len(src.Body) > 0 {
		input.Body = append([]byte(nil), src.Body...)
	}
	return input
}

func isJSONContentType(contentType string) bool {
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	return strings.HasPrefix(contentType, "application/json")
}

func cloneStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return map[string]string{}
	}
	dst := make(map[string]string, len(src))
	for key, value := range src {
		if strings.TrimSpace(key) == "" {
			continue
		}
		dst[key] = value
	}
	return dst
}
