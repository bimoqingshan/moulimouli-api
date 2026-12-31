package model

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// A workspace is owned by one cloud account. Its instructions are read at run start,
// never duplicated into the per-conversation prompt or the persisted messages.
type ClientCloudWorkspace struct {
	Id           string `json:"id" gorm:"type:varchar(64);primaryKey"`
	UserId       int    `json:"-" gorm:"not null;index:idx_cloud_workspace_user"`
	Name         string `json:"name" gorm:"type:varchar(80);not null"`
	Instructions string `json:"instructions" gorm:"type:text;not null"`
	Revision     int64  `json:"revision" gorm:"type:bigint;not null"`
	CreatedAt    int64  `json:"created_at" gorm:"type:bigint;not null"`
	UpdatedAt    int64  `json:"updated_at" gorm:"type:bigint;not null"`
}

func (ClientCloudWorkspace) TableName() string { return "client_cloud_workspaces" }

var ErrCloudWorkspaceConflict = errors.New("cloud workspace changed")

func ListClientCloudWorkspaces(userID int) ([]ClientCloudWorkspace, error) {
	var rows []ClientCloudWorkspace
	err := DB.Where("user_id = ?", userID).Order("updated_at desc, id desc").Find(&rows).Error
	return rows, err
}

func CreateClientCloudWorkspace(userID int, name, instructions string) (*ClientCloudWorkspace, error) {
	now := time.Now().UnixMilli()
	row := &ClientCloudWorkspace{Id: NewClientCloudID("cws"), UserId: userID, Name: name, Instructions: instructions, Revision: 1, CreatedAt: now, UpdatedAt: now}
	return row, DB.Create(row).Error
}

func ownedWorkspace(tx *gorm.DB, userID int, id string) (*ClientCloudWorkspace, error) {
	var row ClientCloudWorkspace
	err := tx.Where("id = ? AND user_id = ?", id, userID).First(&row).Error
	return &row, err
}

func UpdateClientCloudWorkspace(userID int, id string, revision int64, name, instructions string) (*ClientCloudWorkspace, error) {
	var updated *ClientCloudWorkspace
	err := DB.Transaction(func(tx *gorm.DB) error {
		row, err := ownedWorkspace(lockForUpdate(tx), userID, id)
		if err != nil {
			return err
		}
		if row.Revision != revision {
			return ErrCloudWorkspaceConflict
		}
		row.Name = name
		row.Instructions = instructions
		row.Revision++
		row.UpdatedAt = time.Now().UnixMilli()
		updated = row
		return tx.Model(row).Select("name", "instructions", "revision", "updated_at").Updates(row).Error
	})
	return updated, err
}

func DeleteClientCloudWorkspace(userID int, id string, revision int64, deleteFiles, deleteGit bool) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		row, err := ownedWorkspace(lockForUpdate(tx), userID, id)
		if err != nil {
			return err
		}
		if row.Revision != revision {
			return ErrCloudWorkspaceConflict
		}
		var scheduled int64
		if err := workspaceSchedules(tx, userID, row.Id).Count(&scheduled).Error; err != nil {
			return err
		}
		if scheduled > 0 {
			return ErrCloudSchedulesExist
		}
		for _, related := range []struct {
			table             any
			confirmed         bool
			confirmationError error
		}{
			{&ClientCloudWorkspaceFile{}, deleteFiles, ErrCloudWorkspaceNotEmpty},
			{&ClientCloudGitCommit{}, deleteGit, ErrCloudGitHistory},
		} {
			rows := tx.Where("user_id = ? AND workspace_id = ?", userID, row.Id)
			if related.confirmed {
				if err := rows.Delete(related.table).Error; err != nil {
					return err
				}
				continue
			}
			var count int64
			if err := rows.Model(related.table).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return related.confirmationError
			}
		}
		// Detach without changing the activity order or deleting any conversation content.
		if err := tx.Model(&ClientCloudConversation{}).Where("user_id = ? AND workspace_id = ?", userID, row.Id).UpdateColumn("workspace_id", "").Error; err != nil {
			return err
		}
		return tx.Delete(row).Error
	})
}

func MoveClientCloudConversation(userID int, convID, previous, target string) (*ClientCloudConversation, error) {
	var row ClientCloudConversation
	err := DB.Transaction(func(tx *gorm.DB) error {
		// Match the lock order of deletion. A new association must not outlive its target.
		if target != "" {
			space, err := ownedWorkspace(lockForUpdate(tx), userID, target)
			if err != nil {
				return err
			}
			target = space.Id
		}
		if err := lockForUpdate(tx).Where("user_id = ? AND id = ?", userID, convID).First(&row).Error; err != nil {
			return err
		}
		if row.WorkspaceId != previous {
			return ErrCloudWorkspaceConflict
		}
		row.WorkspaceId = target
		return tx.Model(&row).UpdateColumn("workspace_id", target).Error
	})
	return &row, err
}

// Resolve membership and instructions in a single snapshot before starting the detached run.
func ClientCloudRunInstructions(userID int, convID, expected string) (string, error) {
	var current struct {
		WorkspaceId  string
		Instructions *string
	}
	err := DB.Table("client_cloud_conversations AS c").
		Select("c.workspace_id, w.instructions").
		Joins("LEFT JOIN client_cloud_workspaces AS w ON w.id = c.workspace_id AND w.user_id = c.user_id").
		Where("c.id = ? AND c.user_id = ?", convID, userID).Take(&current).Error
	if err != nil {
		return "", err
	}
	if current.WorkspaceId != expected {
		return "", ErrCloudWorkspaceConflict
	}
	if expected == "" {
		return "", nil
	}
	if current.Instructions == nil {
		return "", gorm.ErrRecordNotFound
	}
	return *current.Instructions, nil
}
