package controller

import (
	"errors"
	"io"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func decodeCloudScriptRequest(c *gin.Context, target any) bool {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10))
	return err == nil && utf8.Valid(body) && common.Unmarshal(body, target) == nil
}

func invalidCloudRun(c *gin.Context) {
	clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, i18n.T(c, i18n.MsgCloudRunInvalid))
}

func cloudRunFailure(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrCloudRunInvalid):
		invalidCloudRun(c)
	case errors.Is(err, service.ErrCloudRunBusy):
		clientV1Fail(c, http.StatusTooManyRequests, 42900, i18n.T(c, i18n.MsgCloudRunBusy))
	case errors.Is(err, service.ErrCloudRunUnavailable):
		clientV1Fail(c, http.StatusServiceUnavailable, 50300, i18n.T(c, i18n.MsgCloudRunUnavailable))
	case errors.Is(err, service.ErrCloudRunFailed):
		clientV1Fail(c, http.StatusInternalServerError, 50000, i18n.T(c, i18n.MsgCloudRunFailed))
	default:
		cloudWorkspaceFailure(c, err)
	}
}

func ClientV1CloudWorkspaceRun(c *gin.Context) {
	if !service.ClientCloudRunnerEnabled() {
		cloudRunFailure(c, service.ErrCloudRunUnavailable)
		return
	}
	var req struct {
		Revision int64                     `json:"revision"`
		Stdin    string                    `json:"stdin"`
		Files    []service.CloudScriptFile `json:"files"`
	}
	if !decodeCloudScriptRequest(c, &req) {
		invalidCloudRun(c)
		return
	}
	ctx, userID := c.Request.Context(), c.GetInt(clientV1CtxUserID)
	script := service.CloudScriptSelection{FileID: c.Param("fid"), FileRevision: req.Revision, Stdin: req.Stdin, Files: req.Files}
	input, err := script.Resolve(ctx, userID, c.Param("id"))
	if err != nil {
		cloudRunFailure(c, err)
		return
	}
	start := time.Now()
	result, err := service.ExecuteClientCloudScript(ctx, userID, input)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		cloudRunFailure(c, err)
		return
	}
	clientV1OK(c, gin.H{
		"file_id": script.FileID, "revision": script.FileRevision, "duration_ms": time.Since(start).Milliseconds(),
		"status": result.Status, "stdout": result.Stdout, "stderr": result.Stderr, "truncated": result.Truncated,
	})
}
