package controller

import (
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

var schedulePushRoute = regexp.MustCompile(`^sp_[0-9a-f]{32}$`)

func invalidSchedulePush(c *gin.Context) {
	clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, i18n.T(c, i18n.MsgSchedulePushInvalid))
}

func ClientV1CloudSchedulePush(c *gin.Context) {
	userID, route, platform := c.GetInt(clientV1CtxUserID), c.Param("route"), c.Param("platform")
	if !schedulePushRoute.MatchString(route) || (platform != "ios" && platform != "android") {
		invalidSchedulePush(c)
		return
	}
	sender := service.ClientV1Push()
	enabled := sender.SupportsSchedule(platform)
	var err error
	registered := false
	switch c.Request.Method {
	case http.MethodGet:
		var target *model.ClientCloudSchedulePush
		target, err = model.FindClientCloudSchedulePush(userID, route, platform)
		registered = target != nil
	case http.MethodDelete:
		err = model.DeleteClientCloudSchedulePush(userID, route, platform)
	case http.MethodPut:
		var req struct {
			Token    string `json:"token"`
			Language string `json:"language"`
		}
		raw, readErr := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
		if readErr != nil || !utf8.Valid(raw) || common.Unmarshal(raw, &req) != nil || (req.Language != "en" && req.Language != "zh") || !service.ValidSchedulePushToken(platform, req.Token) {
			invalidSchedulePush(c)
			return
		}
		if !enabled {
			clientV1Fail(c, http.StatusServiceUnavailable, 50300, i18n.T(c, i18n.MsgSchedulePushUnavailable))
			return
		}
		if platform == "ios" {
			req.Token = strings.ToLower(req.Token)
		}
		err = model.RegisterClientCloudSchedulePush(&model.ClientCloudSchedulePush{UserId: userID, Route: route, Platform: platform, Language: req.Language, Token: req.Token})
		registered = err == nil
	}
	switch {
	case errors.Is(err, model.ErrCloudSchedulePushLimit):
		clientV1Fail(c, http.StatusConflict, 40907, i18n.T(c, i18n.MsgSchedulePushLimit))
	case errors.Is(err, model.ErrCloudSchedulePushConflict):
		clientV1Fail(c, http.StatusConflict, 40908, i18n.T(c, i18n.MsgSchedulePushConflict))
	case err != nil:
		cloudWorkspaceFailure(c, err)
	default:
		clientV1OK(c, gin.H{"registered": registered, "delivery_enabled": enabled})
	}
}
