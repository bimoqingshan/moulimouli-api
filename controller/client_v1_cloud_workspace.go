package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type cloudWorkspaceInput struct {
	Name         string  `json:"name"`
	Instructions *string `json:"instructions"`
	Revision     int64   `json:"revision"`
}

func invalidWorkspace(c *gin.Context) {
	clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, i18n.T(c, i18n.MsgCloudWorkspaceInvalid))
}

func cloudWorkspaceFailure(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, i18n.T(c, i18n.MsgCloudWorkspaceMissing))
	case errors.Is(err, model.ErrCloudAssetReadOnly):
		invalidWorkspaceFile(c)
	case errors.Is(err, model.ErrCloudFilePathConflict):
		clientV1Fail(c, http.StatusConflict, 40901, i18n.T(c, i18n.MsgCloudFilePathConflict))
	case errors.Is(err, model.ErrCloudSchedulesExist):
		clientV1Fail(c, http.StatusConflict, 40905, i18n.T(c, i18n.MsgCloudSchedulesExist))
	case errors.Is(err, model.ErrCloudScheduleLimit):
		clientV1Fail(c, http.StatusConflict, 40906, i18n.T(c, i18n.MsgCloudScheduleLimit))
	case errors.Is(err, model.ErrCloudGitHistory):
		clientV1Fail(c, http.StatusConflict, 40904, i18n.T(c, i18n.MsgCloudGitHistory))
	case errors.Is(err, model.ErrCloudWorkspaceNotEmpty):
		clientV1Fail(c, http.StatusConflict, 40902, i18n.T(c, i18n.MsgCloudWorkspaceNotEmpty))
	case errors.Is(err, model.ErrCloudWorkspaceConflict):
		clientV1Fail(c, http.StatusConflict, clientV1ErrConflict, i18n.T(c, i18n.MsgCloudWorkspaceConflict))
	default:
		clientV1Fail(c, http.StatusInternalServerError, 50000, i18n.T(c, i18n.MsgDatabaseError))
	}
}

func ClientV1SaveCloudWorkspace(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	id := c.Param("id")
	var req cloudWorkspaceInput
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		invalidWorkspace(c)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0 || (id != "" && (req.Revision < 1 || req.Instructions == nil)) {
		invalidWorkspace(c)
		return
	}
	instructions := ""
	if req.Instructions != nil {
		instructions = strings.TrimSpace(*req.Instructions)
		if utf8.RuneCountInString(instructions) > 8000 || strings.ContainsRune(instructions, 0) {
			invalidWorkspace(c)
			return
		}
	}
	var space *model.ClientCloudWorkspace
	var err error
	if id == "" {
		space, err = model.CreateClientCloudWorkspace(userID, name, instructions)
	} else {
		space, err = model.UpdateClientCloudWorkspace(userID, id, req.Revision, name, instructions)
	}
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, space)
}

func ClientV1DeleteCloudWorkspace(c *gin.Context) {
	revision, err := strconv.ParseInt(c.Query("revision"), 10, 64)
	if err != nil || revision < 1 {
		invalidWorkspace(c)
		return
	}
	if err := model.DeleteClientCloudWorkspace(c.GetInt(clientV1CtxUserID), c.Param("id"), revision, c.Query("delete_files") == "true", c.Query("delete_git") == "true"); err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, gin.H{"deleted": true})
}
