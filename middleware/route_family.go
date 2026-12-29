package middleware

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func RouteModelFamily() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodPost || common.GetContextKeyString(c, constant.ContextKeyUsingGroup) != "auto" {
			return
		}
		switch c.Request.URL.Path {
		case "/v1/chat/completions", "/v1/completions", "/v1/responses", "/v1/responses/compact", "/v1/messages", "/v1/images/generations", "/v1/images/edits", "/v1/videos", "/v1/video/generations", "/v1/audio/generations", "/v1/audio/speech":
		default:
			return
		}
		if _, pinned, _ := service.GetChannelConstraints(c).ResolvedPin(); pinned {
			return
		}
		contentType := c.ContentType()
		if contentType != "application/json" && contentType != "multipart/form-data" {
			return
		}
		request, err := getModelFromRequest(c)
		if err != nil {
			return
		} // The endpoint reports its own parse errors.
		routeFamilyRequest(c, request)
	}
}

func routeFamilyRequest(c *gin.Context, request *ModelRequest) bool {
	members := model.RouteFamily(request.Model)
	if len(members) == 0 {
		return true
	}
	limited := common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled)
	limit, _ := common.GetContextKeyType[map[string]bool](c, constant.ContextKeyTokenModelLimit)
	if limited && !TokenModelLimitAllows(limit, request.Model) {
		return true
	}
	var features familyRequestFeatures
	if c.ContentType() == "application/json" && (strings.HasPrefix(c.Request.URL.Path, "/v1/images/") || strings.HasPrefix(c.Request.URL.Path, "/v1/video")) {
		var err error
		features, err = readFamilyRequestFeatures(c)
		if err != nil {
			abortWithOpenAiMessage(c, http.StatusBadRequest, "Invalid model request")
			return false
		}
		if features.draftTask {
			return true
		}
	}
	allowed := make([]string, 0, len(members))
	for _, name := range members {
		if limited && !TokenModelLimitAllows(limit, name) {
			continue
		}
		switch model.RouteConstraint(name) {
		case "standard_image":
			if !features.standardImage {
				continue
			}
		case "text_video":
			if !features.textVideo {
				continue
			}
		case "long_video":
			if !features.textVideo || features.seconds < 10 {
				continue
			}
		case "min_five_seconds":
			if features.seconds < 5 {
				continue
			}
		}
		allowed = append(allowed, name)
	}
	name, err := service.SelectFamilyRoute(c, request.Model, allowed)
	if err != nil {
		logger.LogError(c, "Model route selection failed: "+err.Error())
		abortWithOpenAiMessage(c, http.StatusServiceUnavailable, "Model route selection failed")
		return false
	}
	if name == request.Model {
		return true
	}
	if c.ContentType() == "multipart/form-data" {
		err = rewriteFamilyFormModel(c, name)
	} else {
		err = rewriteTaskPluginJSONModel(c, name)
	}
	if err != nil {
		abortWithOpenAiMessage(c, http.StatusBadRequest, "Invalid model request")
		return false
	}
	request.Model = name
	c.Set(contextKeyTaskPluginEndpointModel, *request)
	return true
}

type familyRequestFeatures struct {
	standardImage, textVideo, draftTask bool
	seconds                             int
}

// These hints only narrow the route pool. The chosen endpoint still validates
// the original request, including duration, resolution and reference limits.
func readFamilyRequestFeatures(c *gin.Context) (familyRequestFeatures, error) {
	var f familyRequestFeatures
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return f, err
	}
	values, err := common.ReadBodyJSONFields(storage, "resolution", "size", "quality", "seconds", "draft_task_id", "videos", "first_frame", "last_frame", "images", "input_reference", "first_frame_image", "last_frame_image", "first_frame_url", "last_frame_url", "image_tail", "metadata", "reference_video")
	if err != nil {
		return f, err
	}
	res, size, quality := strings.ToLower(values[0].String()), strings.ToLower(values[1].String()), strings.ToLower(values[2].String())
	f.standardImage = (res == "1k" || res == "" && size == "1024x1024") && (quality == "" || quality == "medium" || quality == "low" || quality == "high")
	if seconds, err := strconv.Atoi(values[3].String()); err == nil {
		f.seconds = seconds
	}
	f.draftTask = values[4].Exists()
	f.textVideo = (res == "" || res == "720p") && (size == "" || size == "1280x720" || size == "720x1280")
	for _, field := range values[5:] {
		if field.Exists() {
			f.textVideo = false
			break
		}
	}
	return f, nil
}

// Preserve file bodies and the original boundary, including for later retries.
func rewriteFamilyFormModel(c *gin.Context, name string) error {
	_, params, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil {
		return err
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return err
	}
	src, err := storage.NewReader()
	if err != nil {
		return err
	}
	defer src.Close()
	reader := multipart.NewReader(src, params["boundary"])
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writer.SetBoundary(params["boundary"]); err != nil {
		return err
	}
	seen := false
	for {
		part, err := reader.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		out, err := writer.CreatePart(part.Header)
		if err != nil {
			return err
		}
		if part.FormName() == "model" {
			if seen || part.FileName() != "" {
				return errors.New("model must be provided once")
			}
			seen = true
			if _, err := io.WriteString(out, name); err != nil {
				return err
			}
		} else if _, err := io.Copy(out, part); err != nil {
			return err
		}
	}
	if !seen {
		return errors.New("missing model")
	}
	if err := writer.Close(); err != nil {
		return err
	}
	next, err := common.CreateBodyStorage(buf.Bytes())
	if err != nil {
		return err
	}
	_ = storage.Close()
	c.Set(common.KeyBodyStorage, next)
	c.Set(common.KeyRequestBody, nil)
	c.Request.Body = io.NopCloser(next)
	c.Request.ContentLength = int64(buf.Len())
	return nil
}
