package model

import (
	"errors"
	"slices"
	"strings"

	"gorm.io/gorm"
)

type ClientCloudGitCommit struct {
	Id          string   `json:"-" gorm:"type:varchar(64);primaryKey"`
	UserId      int      `json:"-" gorm:"not null;index"`
	WorkspaceId string   `json:"-" gorm:"type:varchar(64);not null;uniqueIndex:idx_cloud_git_workspace_sequence,priority:1"`
	Sequence    int64    `json:"sequence" gorm:"type:bigint;not null;uniqueIndex:idx_cloud_git_workspace_sequence,priority:2"`
	Oid         string   `json:"oid" gorm:"type:varchar(40);not null"`
	Parent      string   `json:"parent" gorm:"type:varchar(40);not null"`
	Message     string   `json:"message" gorm:"type:varchar(200);not null"`
	CreatedAt   int64    `json:"created_at" gorm:"type:bigint;not null"`
	Changed     int      `json:"changed" gorm:"not null"`
	Delta       LongText `json:"-" gorm:"not null"`
}

func (ClientCloudGitCommit) TableName() string { return "client_cloud_git_commits" }

var (
	ErrCloudGitHistory  = errors.New("workspace contains Git history")
	ErrCloudGitTooLarge = errors.New("workspace exceeds Git text limits")
)

func cloudGitHistory(tx *gorm.DB, space *ClientCloudWorkspace) ([]ClientCloudGitCommit, error) {
	var commits []ClientCloudGitCommit
	err := tx.Where("user_id = ? AND workspace_id = ?", space.UserId, space.Id).Order("sequence ASC").Find(&commits).Error
	return commits, err
}

func ListClientCloudGitCommits(userID int, workspaceID string) ([]ClientCloudGitCommit, error) {
	space, err := ownedWorkspace(DB, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	return cloudGitHistory(DB, space)
}

// File mutations use the same workspace lock. Check metadata before loading any bodies.
func cloudGitState(tx *gorm.DB, space *ClientCloudWorkspace) ([]ClientCloudGitCommit, []ClientCloudWorkspaceFile, error) {
	var totals struct {
		FileCount  int64
		TotalBytes int64
	}
	if err := workspaceFiles(tx, space.UserId, space.Id).Where("kind = ?", "text").
		Select("COUNT(*) AS file_count, COALESCE(SUM(size_bytes), 0) AS total_bytes").Scan(&totals).Error; err != nil {
		return nil, nil, err
	}
	if totals.FileCount > 1000 || totals.TotalBytes > 16<<20 {
		return nil, nil, ErrCloudGitTooLarge
	}
	commits, err := cloudGitHistory(tx, space)
	if err != nil {
		return nil, nil, err
	}
	var files []ClientCloudWorkspaceFile
	if err := workspaceFiles(tx, space.UserId, space.Id).Find(&files).Error; err != nil {
		return nil, nil, err
	}
	slices.SortFunc(files, func(a, b ClientCloudWorkspaceFile) int { return strings.Compare(a.Path, b.Path) })
	return commits, files, nil
}

// When the working tree exceeds Git limits, callers can still inspect and export
// existing commits. ErrCloudGitTooLarge accompanies history and asset metadata only.
func ReadClientCloudGitState(userID int, workspaceID string) ([]ClientCloudGitCommit, []ClientCloudWorkspaceFile, error) {
	var commits []ClientCloudGitCommit
	var files []ClientCloudWorkspaceFile
	var limitErr error
	err := DB.Transaction(func(tx *gorm.DB) error {
		space, err := ownedWorkspace(lockForUpdate(tx), userID, workspaceID)
		if err != nil {
			return err
		}
		commits, files, err = cloudGitState(tx, space)
		if !errors.Is(err, ErrCloudGitTooLarge) {
			return err
		}
		limitErr = err
		commits, err = cloudGitHistory(tx, space)
		if err != nil {
			return err
		}
		return workspaceFiles(tx, space.UserId, space.Id).Where("kind = ?", "asset").Omit("content").Find(&files).Error
	})
	if err != nil {
		return nil, nil, err
	}
	return commits, files, limitErr
}

func CreateClientCloudGitCommit(userID int, workspaceID string, build func([]ClientCloudGitCommit, []ClientCloudWorkspaceFile) (*ClientCloudGitCommit, error)) (*ClientCloudGitCommit, error) {
	var created *ClientCloudGitCommit
	err := DB.Transaction(func(tx *gorm.DB) error {
		space, err := ownedWorkspace(lockForUpdate(tx), userID, workspaceID)
		if err != nil {
			return err
		}
		commits, files, err := cloudGitState(tx, space)
		if err != nil {
			return err
		}
		commit, err := build(commits, files)
		if err != nil {
			return err
		}
		commit.Id = NewClientCloudID("cgit")
		commit.UserId = space.UserId
		commit.WorkspaceId = space.Id
		commit.Sequence = int64(len(commits)) + 1
		if err := tx.Create(commit).Error; err != nil {
			return err
		}
		created = commit
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}
