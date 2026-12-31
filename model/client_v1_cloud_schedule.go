package model

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

var (
	ErrCloudSchedulesExist = errors.New("workspace contains scheduled tasks")
	ErrCloudScheduleLimit  = errors.New("workspace schedule limit reached")
)

type ClientCloudSchedule struct {
	Id           string `json:"id" gorm:"type:varchar(64);primaryKey"`
	UserId       int    `json:"-" gorm:"not null;index:idx_cloud_schedule_space,priority:1"`
	WorkspaceId  string `json:"workspace_id" gorm:"type:varchar(64);not null;index:idx_cloud_schedule_space,priority:2"`
	Name         string `json:"name" gorm:"type:varchar(255);not null"`
	FileId       string `json:"file_id" gorm:"type:varchar(64);not null"`
	FileRevision int64  `json:"file_revision" gorm:"type:bigint;not null"`
	Path         string `json:"path" gorm:"type:varchar(240);not null"`
	Stdin        string `json:"-" gorm:"type:text;not null"`
	Inputs       string `json:"-" gorm:"type:text;not null"`
	Cycle        string `json:"cycle" gorm:"type:varchar(16);not null"`
	State        string `json:"state" gorm:"type:varchar(16);not null;index:idx_cloud_schedule_due,priority:1;index:idx_cloud_schedule_expiry,priority:1"`
	NextAt       int64  `json:"next_at" gorm:"type:bigint;not null;index:idx_cloud_schedule_due,priority:2"`
	Revision     int64  `json:"revision" gorm:"type:bigint;not null"`
	StartedAt    int64  `json:"started_at" gorm:"type:bigint;not null;index:idx_cloud_schedule_expiry,priority:2"`
	CreatedAt    int64  `json:"created_at" gorm:"type:bigint;not null;index:idx_cloud_schedule_space,priority:3"`
}

func (ClientCloudSchedule) TableName() string { return "client_cloud_schedules" }

type ClientCloudScheduleRun struct {
	Id            string `json:"id" gorm:"type:varchar(64);primaryKey"`
	UserId        int    `json:"-" gorm:"not null;index:idx_cloud_run_unread,priority:1"`
	WorkspaceId   string `json:"workspace_id" gorm:"type:varchar(64);not null;index:idx_cloud_run_unread,priority:3"`
	ScheduleId    string `json:"schedule_id" gorm:"type:varchar(64);not null;uniqueIndex:idx_cloud_run_claim,priority:1"`
	ClaimRevision int64  `json:"-" gorm:"type:bigint;not null;uniqueIndex:idx_cloud_run_claim,priority:2"`
	Status        string `json:"status" gorm:"type:varchar(32);not null"`
	DueAt         int64  `json:"due_at" gorm:"type:bigint;not null"`
	StartedAt     int64  `json:"started_at" gorm:"type:bigint;not null"`
	DurationMs    int64  `json:"duration_ms" gorm:"type:bigint;not null"`
	// PostgreSQL TEXT cannot store a literal NUL emitted by a script.
	Stdout    LongText `json:"stdout" gorm:"serializer:json;not null"`
	Stderr    LongText `json:"stderr" gorm:"serializer:json;not null"`
	Truncated bool     `json:"truncated" gorm:"not null"`
	Unread    bool     `json:"unread" gorm:"not null;index:idx_cloud_run_unread,priority:2"`
}

func (ClientCloudScheduleRun) TableName() string { return "client_cloud_schedule_runs" }

func workspaceSchedules(tx *gorm.DB, userID int, workspaceID string) *gorm.DB {
	return tx.Model(&ClientCloudSchedule{}).Where("user_id = ? AND workspace_id = ?", userID, workspaceID)
}

func CreateClientCloudSchedule(row *ClientCloudSchedule) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		space, err := ownedWorkspace(lockForUpdate(tx), row.UserId, row.WorkspaceId)
		if err != nil {
			return err
		}
		var count int64
		if err := workspaceSchedules(tx, row.UserId, space.Id).Count(&count).Error; err != nil {
			return err
		}
		if count >= 20 {
			return ErrCloudScheduleLimit
		}
		row.Id = NewClientCloudID("csched")
		row.WorkspaceId = space.Id
		row.State = "active"
		row.Revision = 1
		row.StartedAt = 0
		row.CreatedAt = time.Now().UnixMilli()
		return tx.Create(row).Error
	})
}

func ListClientCloudSchedules(userID int, workspaceID string) ([]ClientCloudSchedule, error) {
	space, err := ownedWorkspace(DB, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	var rows []ClientCloudSchedule
	err = workspaceSchedules(DB, userID, space.Id).Order("created_at DESC, id DESC").Find(&rows).Error
	return rows, err
}

func GetClientCloudSchedule(userID int, workspaceID, id string) (*ClientCloudSchedule, error) {
	var row ClientCloudSchedule
	err := workspaceSchedules(DB, userID, workspaceID).Where("id = ?", id).Take(&row).Error
	return &row, err
}

func editableCloudSchedule(tx *gorm.DB, userID int, workspaceID, id string, revision int64) (*ClientCloudSchedule, error) {
	var row ClientCloudSchedule
	if err := workspaceSchedules(lockForUpdate(tx), userID, workspaceID).Where("id = ?", id).Take(&row).Error; err != nil {
		return nil, err
	}
	if row.State == "running" || row.Revision != revision {
		return nil, ErrCloudWorkspaceConflict
	}
	return &row, nil
}

func UpdateClientCloudSchedule(userID int, workspaceID, id string, revision int64, state string, nextAt int64) (*ClientCloudSchedule, error) {
	var edited *ClientCloudSchedule
	err := DB.Transaction(func(tx *gorm.DB) error {
		row, err := editableCloudSchedule(tx, userID, workspaceID, id, revision)
		if err != nil {
			return err
		}
		row.State, row.NextAt = state, nextAt
		row.Revision++
		if err := tx.Model(row).Select("state", "next_at", "revision").Updates(row).Error; err != nil {
			return err
		}
		edited = row
		return nil
	})
	return edited, err
}

func DeleteClientCloudSchedule(userID int, workspaceID, id string, revision int64) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		row, err := editableCloudSchedule(tx, userID, workspaceID, id, revision)
		if err != nil {
			return err
		}
		if err := scheduleRuns(tx, userID, row.WorkspaceId, row.Id).Delete(&ClientCloudScheduleRun{}).Error; err != nil {
			return err
		}
		return tx.Delete(row).Error
	})
}

func scheduleRuns(tx *gorm.DB, userID int, workspaceID, id string) *gorm.DB {
	return tx.Model(&ClientCloudScheduleRun{}).Where("user_id = ? AND workspace_id = ? AND schedule_id = ?", userID, workspaceID, id)
}

func ListClientCloudScheduleRuns(userID int, workspaceID, id string) ([]ClientCloudScheduleRun, error) {
	if _, err := GetClientCloudSchedule(userID, workspaceID, id); err != nil {
		return nil, err
	}
	var rows []ClientCloudScheduleRun
	err := scheduleRuns(DB, userID, workspaceID, id).Order("claim_revision DESC").Find(&rows).Error
	return rows, err
}

func ReadClientCloudScheduleRun(userID int, workspaceID, id, runID string) error {
	result := scheduleRuns(DB, userID, workspaceID, id).Where("id = ?", runID).Update("unread", false)
	if result.Error != nil || result.RowsAffected != 0 {
		return result.Error
	}
	// MySQL reports zero changes for an already-read entry.
	return scheduleRuns(DB, userID, workspaceID, id).Select("id").Where("id = ?", runID).Take(&ClientCloudScheduleRun{}).Error
}

func ClientCloudScheduleHasTasks(userID int) (bool, error) {
	var row ClientCloudSchedule
	result := DB.Select("id").Where("user_id = ?", userID).Limit(1).Find(&row)
	return result.RowsAffected > 0, result.Error
}

func ClientCloudScheduleUnread(userID int) (map[string]int64, error) {
	return cloudUnreadCounts(DB.Where("user_id = ?", userID), "workspace_id")
}

func ClientCloudScheduleUnreadByTask(userID int, workspaceID string) (map[string]int64, error) {
	return cloudUnreadCounts(DB.Where("user_id = ? AND workspace_id = ?", userID, workspaceID), "schedule_id")
}

func cloudUnreadCounts(query *gorm.DB, group string) (map[string]int64, error) {
	var rows []struct {
		Bucket string
		Total  int64
	}
	err := query.Model(&ClientCloudScheduleRun{}).Where("unread = ?", true).Select(group + " AS bucket, COUNT(*) AS total").Group(group).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.Bucket] = row.Total
	}
	return counts, nil
}
