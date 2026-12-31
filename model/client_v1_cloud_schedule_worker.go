package model

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// Claim with a conditional update, including on SQLite where FOR UPDATE is
// unavailable. Losing a race means another worker advanced this candidate.
func ClaimClientCloudSchedule(now int64) (*ClientCloudSchedule, error) {
	for {
		var task ClientCloudSchedule
		candidate := DB.Where("state = ? AND next_at <= ?", "active", now).Order("next_at, id").Limit(1).Find(&task)
		if candidate.Error != nil || candidate.RowsAffected == 0 {
			return nil, candidate.Error
		}
		previous := task.Revision
		task.State, task.StartedAt, task.Revision = "running", now, previous+1
		res := DB.Model(&task).Where("state = ? AND revision = ?", "active", previous).
			Select("state", "started_at", "revision").Updates(&task)
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected == 1 {
			return &task, nil
		}
	}
}

func nextCloudSchedule(task *ClientCloudSchedule, status string, now int64) (string, int64) {
	switch status {
	case "stale", "unavailable", "interrupted":
		return "paused", task.NextAt
	}
	if task.Cycle == "once" {
		return "completed", task.NextAt
	}
	step := (24 * time.Hour).Milliseconds()
	if task.Cycle == "weekly" {
		step *= 7
	}
	// Keep the original phase, skipping missed ticks even after a long outage.
	ticks := max(now-task.NextAt, 0)/step + 1
	return "active", task.NextAt + ticks*step
}

// The claim revision is the execution token. Recovery and the original worker
// race on the same transition, so only one of them can publish this result.
func CompleteClientCloudSchedule(task *ClientCloudSchedule, run *ClientCloudScheduleRun, now int64) error {
	state, nextAt := nextCloudSchedule(task, run.Status, now)
	return DB.Transaction(func(tx *gorm.DB) error {
		result := workspaceSchedules(tx, task.UserId, task.WorkspaceId).
			Where("id = ? AND state = ? AND revision = ?", task.Id, "running", task.Revision).
			Updates(map[string]any{"state": state, "next_at": nextAt, "started_at": 0, "revision": task.Revision + 1})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrCloudWorkspaceConflict
		}

		run.Id = NewClientCloudID("crun")
		run.UserId, run.WorkspaceId, run.ScheduleId = task.UserId, task.WorkspaceId, task.Id
		run.DueAt, run.StartedAt, run.ClaimRevision = task.NextAt, task.StartedAt, task.Revision
		run.Unread = true
		if err := tx.Create(run).Error; err != nil {
			return err
		}

		var expired []string
		if err := scheduleRuns(tx, task.UserId, task.WorkspaceId, task.Id).
			Order("claim_revision DESC").Offset(20).Limit(1).Pluck("id", &expired).Error; err != nil {
			return err
		}
		if len(expired) == 0 {
			return nil
		}
		return tx.Where("id = ?", expired[0]).Delete(&ClientCloudScheduleRun{}).Error
	})
}

func RecoverClientCloudSchedules(now int64) error {
	return recoverCloudScheduleClaims(DB, now)
}

// A stopped scheduler cannot reap its expired claims. A workspace owner can
// still open the list and manage those tasks without touching any other space.
func RecoverClientCloudWorkspaceSchedules(userID int, workspaceID string, now int64) error {
	return recoverCloudScheduleClaims(workspaceSchedules(DB, userID, workspaceID), now)
}

func recoverCloudScheduleClaims(query *gorm.DB, now int64) error {
	const batchSize = 100
	for {
		var expired []ClientCloudSchedule
		err := query.Session(&gorm.Session{}).Omit("stdin", "inputs").Where("state = ? AND started_at < ?", "running", now-time.Minute.Milliseconds()).
			Order("started_at, id").Limit(batchSize).Find(&expired).Error
		if err != nil {
			return err
		}
		for i := range expired {
			task := &expired[i]
			run := &ClientCloudScheduleRun{Status: "interrupted", DurationMs: now - task.StartedAt}
			if err := CompleteClientCloudSchedule(task, run, now); err != nil && !errors.Is(err, ErrCloudWorkspaceConflict) {
				return err
			}
		}
		if len(expired) < batchSize {
			return nil
		}
	}
}
