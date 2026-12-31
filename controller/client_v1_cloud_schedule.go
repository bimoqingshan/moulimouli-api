package controller

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type cloudScheduleView struct {
	*model.ClientCloudSchedule
	Stdin  string                    `json:"stdin"`
	Files  []service.CloudScriptFile `json:"files"`
	Unread int64                     `json:"unread"`
}

func cloudScheduleDirectory(userID int, data gin.H) error {
	enabled := service.ClientCloudSchedulesEnabled()
	if !enabled {
		// Even with the worker stopped the owner can read results, pause and delete.
		exists, err := model.ClientCloudScheduleHasTasks(userID)
		if err != nil || !exists {
			return err
		}
	}
	counts, err := model.ClientCloudScheduleUnread(userID)
	if err != nil {
		return err
	}
	data["workspace_schedules"] = true
	data["schedule_enabled"] = enabled
	data["schedule_unread"] = counts
	return nil
}

// Foreground refreshes must not load conversation history or workspace instructions.
func ClientV1CloudScheduleReminders(c *gin.Context) {
	data := gin.H{"workspace_schedules": false, "schedule_enabled": false, "schedule_unread": gin.H{}}
	if err := cloudScheduleDirectory(c.GetInt(clientV1CtxUserID), data); err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, data)
}

func invalidSchedule(c *gin.Context) {
	clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, i18n.T(c, i18n.MsgCloudScheduleInvalid))
}

func scheduleOff(c *gin.Context) {
	clientV1Fail(c, http.StatusServiceUnavailable, 50300, i18n.T(c, i18n.MsgCloudScheduleOff))
}

func ClientV1CloudScheduleList(c *gin.Context) {
	userID, space := c.GetInt(clientV1CtxUserID), c.Param("id")
	if !service.ClientCloudSchedulesEnabled() {
		if err := model.RecoverClientCloudWorkspaceSchedules(userID, space, time.Now().UnixMilli()); err != nil {
			cloudWorkspaceFailure(c, err)
			return
		}
	}
	rows, err := model.ListClientCloudSchedules(userID, space)
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	counts, err := model.ClientCloudScheduleUnreadByTask(userID, space)
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	items := make([]cloudScheduleView, 0, len(rows))
	for i := range rows {
		task := &rows[i]
		selection, err := service.CloudScheduleSelection(task)
		if err != nil {
			cloudWorkspaceFailure(c, err)
			return
		}
		items = append(items, cloudScheduleView{ClientCloudSchedule: task, Stdin: task.Stdin, Files: selection.Files, Unread: counts[task.Id]})
	}
	clientV1OK(c, gin.H{"items": items})
}

func validScheduleTime(next int64) bool {
	return next > time.Now().UnixMilli() && next <= 253402300799999 // UTC year 9999
}

func ClientV1CloudScheduleCreate(c *gin.Context) {
	if !service.ClientCloudSchedulesEnabled() {
		scheduleOff(c)
		return
	}
	var req struct {
		service.CloudScriptSelection
		Name   string `json:"name"`
		Cycle  string `json:"cycle"`
		NextAt int64  `json:"next_at"`
	}
	if !decodeCloudScriptRequest(c, &req) {
		invalidSchedule(c)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0 ||
		(req.Cycle != "once" && req.Cycle != "daily" && req.Cycle != "weekly") || !validScheduleTime(req.NextAt) {
		invalidSchedule(c)
		return
	}
	userID, space := c.GetInt(clientV1CtxUserID), c.Param("id")
	input, err := req.Resolve(c.Request.Context(), userID, space)
	if err != nil {
		cloudRunFailure(c, err)
		return
	}
	if req.Files == nil {
		req.Files = []service.CloudScriptFile{}
	}
	refs, err := common.Marshal(req.Files)
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	task := &model.ClientCloudSchedule{
		UserId: userID, WorkspaceId: space, Name: name, Path: input.Path, FileId: req.FileID, FileRevision: req.FileRevision,
		Cycle: req.Cycle, NextAt: req.NextAt, Stdin: req.Stdin, Inputs: string(refs),
	}
	if err := model.CreateClientCloudSchedule(task); err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, cloudScheduleView{ClientCloudSchedule: task, Stdin: task.Stdin, Files: req.Files})
}

func ClientV1CloudScheduleUpdate(c *gin.Context) {
	var req struct {
		Revision int64  `json:"revision"`
		State    string `json:"state"`
		NextAt   int64  `json:"next_at"`
	}
	if !decodeCloudScriptRequest(c, &req) || req.Revision < 1 || (req.State != "active" && req.State != "paused") {
		invalidSchedule(c)
		return
	}
	userID, space, id := c.GetInt(clientV1CtxUserID), c.Param("id"), c.Param("sid")
	task, err := model.GetClientCloudSchedule(userID, space, id)
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	if task.Revision != req.Revision || task.State == "running" {
		cloudWorkspaceFailure(c, model.ErrCloudWorkspaceConflict)
		return
	}
	selection, err := service.CloudScheduleSelection(task)
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	next := task.NextAt
	if req.State == "active" {
		if !service.ClientCloudSchedulesEnabled() {
			scheduleOff(c)
			return
		}
		if !validScheduleTime(req.NextAt) {
			invalidSchedule(c)
			return
		}
		if _, err := selection.Resolve(c.Request.Context(), userID, space); err != nil {
			cloudRunFailure(c, err)
			return
		}
		next = req.NextAt
	} else if task.State != "active" {
		cloudWorkspaceFailure(c, model.ErrCloudWorkspaceConflict)
		return
	}
	counts, err := model.ClientCloudScheduleUnreadByTask(userID, space)
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	edited, err := model.UpdateClientCloudSchedule(userID, space, id, req.Revision, req.State, next)
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, cloudScheduleView{ClientCloudSchedule: edited, Stdin: edited.Stdin, Files: selection.Files, Unread: counts[edited.Id]})
}

func ClientV1CloudScheduleDelete(c *gin.Context) {
	revision, err := strconv.ParseInt(c.Query("revision"), 10, 64)
	if err != nil || revision < 1 {
		invalidSchedule(c)
		return
	}
	if err := model.DeleteClientCloudSchedule(c.GetInt(clientV1CtxUserID), c.Param("id"), c.Param("sid"), revision); err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, gin.H{"deleted": true})
}

func ClientV1CloudScheduleHistory(c *gin.Context) {
	rows, err := model.ListClientCloudScheduleRuns(c.GetInt(clientV1CtxUserID), c.Param("id"), c.Param("sid"))
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, gin.H{"items": rows})
}

func ClientV1CloudScheduleRead(c *gin.Context) {
	err := model.ReadClientCloudScheduleRun(c.GetInt(clientV1CtxUserID), c.Param("id"), c.Param("sid"), c.Param("rid"))
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, gin.H{"read": true})
}
