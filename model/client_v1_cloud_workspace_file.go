package model

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

type ClientCloudWorkspaceFile struct {
	Id          string   `json:"id" gorm:"type:varchar(64);primaryKey"`
	UserId      int      `json:"-" gorm:"not null;index:idx_cloud_file_workspace"`
	WorkspaceId string   `json:"workspace_id" gorm:"type:varchar(64);not null;index:idx_cloud_file_workspace"`
	Path        string   `json:"path" gorm:"type:varchar(240);not null"`
	Kind        string   `json:"kind" gorm:"type:varchar(16);not null"`
	AssetId     string   `json:"asset_id,omitempty" gorm:"type:varchar(64);not null;index"`
	MimeType    string   `json:"mime_type" gorm:"type:varchar(128);not null"`
	Content     LongText `json:"-" gorm:"not null"`
	SizeBytes   int64    `json:"size_bytes" gorm:"not null"`
	Revision    int64    `json:"revision" gorm:"type:bigint;not null"`
	CreatedAt   int64    `json:"created_at" gorm:"type:bigint;not null"`
	UpdatedAt   int64    `json:"updated_at" gorm:"type:bigint;not null"`
}

func (ClientCloudWorkspaceFile) TableName() string { return "client_cloud_workspace_files" }

var (
	ErrCloudFilePathConflict  = errors.New("file or directory already exists")
	ErrCloudWorkspaceNotEmpty = errors.New("workspace contains files")
	ErrCloudAssetReferenced   = errors.New("asset in use by workspace")
	ErrCloudAssetReadOnly     = errors.New("linked asset content is read-only")
)

func workspaceFiles(tx *gorm.DB, userID int, workspaceID string) *gorm.DB {
	return tx.Model(&ClientCloudWorkspaceFile{}).Where("user_id = ? AND workspace_id = ?", userID, workspaceID)
}

func ListClientCloudWorkspaceFiles(userID int, workspaceID string) ([]ClientCloudWorkspaceFile, error) {
	if _, err := ownedWorkspace(DB, userID, workspaceID); err != nil {
		return nil, err
	}
	var files []ClientCloudWorkspaceFile
	err := workspaceFiles(DB, userID, workspaceID).Omit("content").Find(&files).Error
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, err
}

func GetClientCloudWorkspaceFile(userID int, workspaceID, id string) (*ClientCloudWorkspaceFile, error) {
	var file ClientCloudWorkspaceFile
	err := workspaceFiles(DB, userID, workspaceID).Where("id = ?", id).First(&file).Error
	return &file, err
}

// Read only the approved versions in one database snapshot. No workspace
// lock or transaction is held while the script is running.
func ClientCloudWorkspaceRunFiles(ctx context.Context, userID int, workspaceID string, revisions map[string]int64) (map[string]ClientCloudWorkspaceFile, error) {
	ids := slices.Collect(maps.Keys(revisions))
	var rows []ClientCloudWorkspaceFile
	if err := workspaceFiles(DB.WithContext(ctx), userID, workspaceID).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) != len(revisions) {
		return nil, gorm.ErrRecordNotFound
	}
	files := make(map[string]ClientCloudWorkspaceFile, len(rows))
	for _, file := range rows {
		rev, ok := revisions[file.Id]
		if !ok {
			return nil, gorm.ErrRecordNotFound
		}
		if file.Revision != rev {
			return nil, ErrCloudWorkspaceConflict
		}
		files[file.Id] = file
	}
	return files, nil
}

// The caller holds the workspace lock. Compare logical paths in Go so database
// collations cannot change case sensitivity or the file/directory boundary.
func checkWorkspaceFilePath(tx *gorm.DB, file *ClientCloudWorkspaceFile) error {
	var paths []string
	if err := workspaceFiles(tx, file.UserId, file.WorkspaceId).Where("id <> ?", file.Id).Pluck("path", &paths).Error; err != nil {
		return err
	}
	for _, p := range paths {
		if p == file.Path || strings.HasPrefix(p, file.Path+"/") || strings.HasPrefix(file.Path, p+"/") {
			return ErrCloudFilePathConflict
		}
	}
	return nil
}

func CreateClientCloudWorkspaceFile(userID int, workspaceID, path, content, assetID string) (*ClientCloudWorkspaceFile, error) {
	file := &ClientCloudWorkspaceFile{Id: NewClientCloudID("cfile"), UserId: userID, Path: path, Kind: "text", MimeType: "text/plain; charset=utf-8", Content: LongText(content), SizeBytes: int64(len(content)), Revision: 1}
	err := DB.Transaction(func(tx *gorm.DB) error {
		space, err := ownedWorkspace(lockForUpdate(tx), userID, workspaceID)
		if err != nil {
			return err
		}
		file.WorkspaceId = space.Id
		if assetID != "" {
			var asset ClientCloudAsset
			if err := lockForUpdate(tx).Where("user_id = ? AND id = ?", userID, assetID).First(&asset).Error; err != nil {
				return err
			}
			file.Kind = "asset"
			file.AssetId = asset.Id
			file.MimeType = asset.MimeType
			file.SizeBytes = asset.SizeBytes
			file.Content = ""
		}
		if err := checkWorkspaceFilePath(tx, file); err != nil {
			return err
		}
		file.CreatedAt = time.Now().UnixMilli()
		file.UpdatedAt = file.CreatedAt
		return tx.Create(file).Error
	})
	return file, err
}

func lockedWorkspaceFile(tx *gorm.DB, userID int, workspaceID, id string, revision int64) (*ClientCloudWorkspaceFile, error) {
	if _, err := ownedWorkspace(lockForUpdate(tx), userID, workspaceID); err != nil {
		return nil, err
	}
	var file ClientCloudWorkspaceFile
	if err := workspaceFiles(lockForUpdate(tx), userID, workspaceID).Where("id = ?", id).First(&file).Error; err != nil {
		return nil, err
	}
	if file.Revision != revision {
		return nil, ErrCloudWorkspaceConflict
	}
	return &file, nil
}

func UpdateClientCloudWorkspaceFile(userID int, workspaceID, id string, revision int64, path, content *string) (*ClientCloudWorkspaceFile, error) {
	var updated *ClientCloudWorkspaceFile
	err := DB.Transaction(func(tx *gorm.DB) error {
		file, err := lockedWorkspaceFile(tx, userID, workspaceID, id, revision)
		if err != nil {
			return err
		}
		if content != nil {
			if file.Kind != "text" {
				return ErrCloudAssetReadOnly
			}
			file.Content = LongText(*content)
			file.SizeBytes = int64(len(*content))
		}
		if path != nil && *path != file.Path {
			file.Path = *path
			if err := checkWorkspaceFilePath(tx, file); err != nil {
				return err
			}
		}
		file.Revision++
		file.UpdatedAt = time.Now().UnixMilli()
		updated = file
		return tx.Model(file).Select("path", "content", "size_bytes", "revision", "updated_at").Updates(file).Error
	})
	return updated, err
}

func DeleteClientCloudWorkspaceFile(userID int, workspaceID, id string, revision int64) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		file, err := lockedWorkspaceFile(tx, userID, workspaceID, id, revision)
		if err != nil {
			return err
		}
		return tx.Delete(file).Error
	})
}

func ReferencedClientCloudAssets(userID int, assets []ClientCloudAsset) (map[string]bool, error) {
	refs := make(map[string]bool)
	if len(assets) == 0 {
		return refs, nil
	}
	ids := make([]string, len(assets))
	for i, asset := range assets {
		ids[i] = asset.Id
	}
	var linked []string
	err := DB.Model(&ClientCloudWorkspaceFile{}).Where("user_id = ? AND asset_id IN ?", userID, ids).Distinct().Pluck("asset_id", &linked).Error
	for _, id := range linked {
		refs[id] = true
	}
	return refs, err
}
