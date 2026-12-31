package controller

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func cloudGitFailure(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidCloudGit):
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, i18n.T(c, i18n.MsgCloudGitInvalid))
	case errors.Is(err, model.ErrCloudGitTooLarge):
		clientV1Fail(c, http.StatusRequestEntityTooLarge, 41300, i18n.T(c, i18n.MsgCloudGitLarge))
	default:
		cloudWorkspaceFailure(c, err)
	}
}

func ClientV1CloudGitStatus(c *gin.Context) {
	review, err := service.ReadClientCloudGitReview(c.GetInt(clientV1CtxUserID), c.Param("id"))
	if err != nil {
		cloudGitFailure(c, err)
		return
	}
	clientV1OK(c, review.Status)
}

func validCloudGitID(id string, length int) bool {
	if len(id) != length {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'f' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func ClientV1CloudGitCommit(c *gin.Context) {
	var req struct {
		Message  string `json:"message"`
		Snapshot string `json:"snapshot"`
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	if err != nil || !utf8.Valid(body) || common.Unmarshal(body, &req) != nil {
		cloudGitFailure(c, service.ErrInvalidCloudGit)
		return
	}
	message := strings.TrimSpace(req.Message)
	if !validCloudGitID(req.Snapshot, 64) || message == "" || utf8.RuneCountInString(message) > 200 || strings.IndexFunc(message, unicode.IsControl) >= 0 {
		cloudGitFailure(c, service.ErrInvalidCloudGit)
		return
	}
	id := c.Param("id")
	row, err := model.CreateClientCloudGitCommit(c.GetInt(clientV1CtxUserID), id, func(commits []model.ClientCloudGitCommit, files []model.ClientCloudWorkspaceFile) (*model.ClientCloudGitCommit, error) {
		review, err := service.ReviewClientCloudGit(id, commits, files)
		if err != nil {
			return nil, err
		}
		return review.Commit(req.Snapshot, message)
	})
	if err != nil {
		cloudGitFailure(c, err)
		return
	}
	clientV1OK(c, row)
}

func ClientV1CloudGitChange(c *gin.Context) {
	path, oid, snapshot := c.Query("path"), c.Query("oid"), c.Query("snapshot")
	if !validCloudFilePath(path) || (oid == "") == (snapshot == "") {
		cloudGitFailure(c, service.ErrInvalidCloudGit)
		return
	}
	if oid != "" {
		cloudGitHistorical(c, oid, path)
		return
	}
	if !validCloudGitID(snapshot, 64) {
		cloudGitFailure(c, service.ErrInvalidCloudGit)
		return
	}
	review, err := service.ReadClientCloudGitReview(c.GetInt(clientV1CtxUserID), c.Param("id"))
	if err != nil {
		cloudGitFailure(c, err)
		return
	}
	preview, err := review.Preview(snapshot, path)
	if err != nil {
		cloudGitFailure(c, err)
		return
	}
	clientV1OK(c, preview)
}

func ClientV1CloudGitRevision(c *gin.Context) {
	cloudGitHistorical(c, c.Param("oid"), "")
}

func cloudGitHistorical(c *gin.Context, oid, path string) {
	if !validCloudGitID(oid, 40) {
		cloudGitFailure(c, service.ErrInvalidCloudGit)
		return
	}
	commits, err := model.ListClientCloudGitCommits(c.GetInt(clientV1CtxUserID), c.Param("id"))
	if err != nil {
		cloudGitFailure(c, err)
		return
	}
	revision, err := service.ClientCloudGitHistorical(commits, oid, path)
	if err != nil {
		cloudGitFailure(c, err)
		return
	}
	clientV1OK(c, revision)
}

func ClientV1CloudGitBundle(c *gin.Context) {
	head := c.Query("head")
	if !validCloudGitID(head, 40) {
		cloudGitFailure(c, service.ErrInvalidCloudGit)
		return
	}
	commits, err := model.ListClientCloudGitCommits(c.GetInt(clientV1CtxUserID), c.Param("id"))
	if err != nil {
		cloudGitFailure(c, err)
		return
	}
	bundle, err := service.ClientCloudGitBundle(commits, head)
	if err != nil {
		cloudGitFailure(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("Content-Disposition", `attachment; filename="workspace.bundle"`)
	c.Data(http.StatusOK, "application/x-git-bundle", bundle)
}
