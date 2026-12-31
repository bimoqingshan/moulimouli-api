package service

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/internal/client_v1_runner"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/bytedance/gopkg/util/gopool"
	"gorm.io/gorm"
)

var ErrCloudRunInvalid = errors.New("invalid workspace script or inputs")

type CloudScriptFile struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Path     string `json:"path"`
}

type CloudScriptSelection struct {
	FileID       string            `json:"file_id"`
	FileRevision int64             `json:"file_revision"`
	Stdin        string            `json:"stdin"`
	Files        []CloudScriptFile `json:"files"`
}

// Manual runs, schedule creation, rescheduling and dispatch all read the exact
// saved versions. Paths in a client request never select files.
func (s *CloudScriptSelection) Resolve(ctx context.Context, userID int, space string) (runner.Request, error) {
	if s.FileID == "" || len(s.FileID) > 64 || s.FileRevision < 1 || len(s.Files) > 4 || len(s.Stdin) > 16<<10 || strings.ContainsRune(s.Stdin, 0) {
		return runner.Request{}, ErrCloudRunInvalid
	}
	versions := map[string]int64{s.FileID: s.FileRevision}
	for _, ref := range s.Files {
		if ref.ID == "" || len(ref.ID) > 64 || ref.Revision < 1 || versions[ref.ID] != 0 {
			return runner.Request{}, ErrCloudRunInvalid
		}
		versions[ref.ID] = ref.Revision
	}
	files, err := model.ClientCloudWorkspaceRunFiles(ctx, userID, space, versions)
	if err != nil {
		return runner.Request{}, err
	}
	main := files[s.FileID]
	name := strings.ToLower(main.Path)
	if main.Kind != "text" || !(strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".ts")) || strings.HasSuffix(name, ".d.ts") {
		return runner.Request{}, ErrCloudRunInvalid
	}
	input := runner.Request{Path: main.Path, Source: string(main.Content), Stdin: s.Stdin, Files: make(map[string]string, len(s.Files))}
	for i, ref := range s.Files {
		file := files[ref.ID]
		if file.Kind != "text" {
			return runner.Request{}, ErrCloudRunInvalid
		}
		s.Files[i].Path = file.Path
		input.Files[file.Path] = string(file.Content)
	}
	return input, nil
}

func CloudScheduleSelection(task *model.ClientCloudSchedule) (CloudScriptSelection, error) {
	s := CloudScriptSelection{FileID: task.FileId, FileRevision: task.FileRevision, Stdin: task.Stdin}
	err := common.UnmarshalJsonStr(task.Inputs, &s.Files)
	return s, err
}

func ClientCloudSchedulesEnabled() bool {
	return os.Getenv("CLIENT_V1_WORKSPACE_SCHEDULER") == "true" && ClientCloudRunnerEnabled()
}

var cloudSchedulerOnce sync.Once

func StartClientCloudScheduler() {
	if !common.IsMasterNode || os.Getenv("CLIENT_V1_WORKSPACE_SCHEDULER") != "true" {
		return
	}
	cloudSchedulerOnce.Do(func() {
		gopool.Go(func() {
			ctx := context.Background()
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			for {
				if err := DispatchClientCloudSchedules(ctx, time.Now); err != nil {
					logger.LogWarn(ctx, common.LogText("cloud workspace scheduler failed to dispatch or record a task"))
				}
				<-ticker.C
			}
		})
	})
}

// Claims are durable before a worker starts. A crashed attempt is recorded as
// interrupted, never silently replayed. No database lock spans execution.
func DispatchClientCloudSchedules(ctx context.Context, now func() time.Time) error {
	if !ClientCloudSchedulesEnabled() {
		return nil
	}
	if err := model.RecoverClientCloudSchedules(now().UnixMilli()); err != nil {
		return err
	}
	// Process a bounded batch sequentially so two schedules due for one account
	// here do not compete for its single execution slot.
	for range 20 {
		if err := ctx.Err(); err != nil {
			return err
		}
		task, err := model.ClaimClientCloudSchedule(now().UnixMilli())
		if err != nil || task == nil {
			return err
		}
		run := executeScheduledScript(ctx, task)
		if err = model.CompleteClientCloudSchedule(task, &run, now().UnixMilli()); err != nil {
			return err
		}
		notifyCloudSchedule(&run)
	}
	return nil
}

func executeScheduledScript(ctx context.Context, task *model.ClientCloudSchedule) model.ClientCloudScheduleRun {
	run := model.ClientCloudScheduleRun{Status: "unavailable"}
	user, err := model.GetUserById(task.UserId, false)
	if err != nil || user.Status != common.UserStatusEnabled {
		return run
	}
	selection, err := CloudScheduleSelection(task)
	if err != nil {
		return run
	}
	input, err := selection.Resolve(ctx, task.UserId, task.WorkspaceId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, model.ErrCloudWorkspaceConflict) || errors.Is(err, ErrCloudRunInvalid) {
			run.Status = "stale"
		}
		return run
	}
	start := time.Now()
	result, err := ExecuteClientCloudScript(ctx, task.UserId, input)
	run.DurationMs = time.Since(start).Milliseconds()
	switch {
	case err == nil:
		run.Status = result.Status
		run.Stdout = model.LongText(result.Stdout)
		run.Stderr = model.LongText(result.Stderr)
		run.Truncated = result.Truncated
	case errors.Is(err, ErrCloudRunBusy):
		run.Status = "busy"
	case ctx.Err() != nil:
		run.Status = "interrupted"
	}
	return run
}
