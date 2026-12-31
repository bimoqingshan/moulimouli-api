package model

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

var (
	ErrCloudSchedulePushLimit      = errors.New("scheduled notification device limit reached")
	ErrCloudSchedulePushConflict   = errors.New("scheduled notification route already registered")
	sqliteSchedulePushRegistration sync.Mutex
)

// ClientCloudSchedulePush belongs solely to cloud task notifications. One
// registration generation has one ID, even if the provider reuses a token.
type ClientCloudSchedulePush struct {
	Id          string `json:"id" gorm:"type:varchar(64);primaryKey"`
	UserId      int    `json:"-" gorm:"not null;index"`
	Route       string `json:"route" gorm:"type:varchar(35);not null;uniqueIndex:idx_cloud_push_route,priority:2"`
	Platform    string `json:"platform" gorm:"type:varchar(16);not null;uniqueIndex:idx_cloud_push_route,priority:1;uniqueIndex:idx_cloud_push_token,priority:1"`
	Language    string `json:"language" gorm:"type:varchar(8);not null"`
	Token       string `json:"-" gorm:"type:varchar(512);not null"`
	TokenDigest string `json:"-" gorm:"type:varchar(64);not null;uniqueIndex:idx_cloud_push_token,priority:2"`
	UpdatedAt   int64  `json:"updated_at" gorm:"type:bigint;not null;autoUpdateTime:milli"`
}

func (ClientCloudSchedulePush) TableName() string { return "client_cloud_schedule_pushes" }

func RegisterClientCloudSchedulePush(row *ClientCloudSchedulePush) error {
	// An empty account has no push row to lock. Serialize on the owning user,
	// using the same local writer guard as other SQLite registrations.
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		sqliteSchedulePushRegistration.Lock()
		defer sqliteSchedulePushRegistration.Unlock()
	}
	next := *row
	next.Id = NewClientCloudID("cspush")
	next.UpdatedAt = time.Now().UnixMilli()
	// The provider token is case-sensitive regardless of the DB collation.
	digest := sha256.Sum256([]byte(next.Token))
	next.TokenDigest = hex.EncodeToString(digest[:])

	// Debug SQL can include bound values. Do not send enrollment data to it.
	err := DB.Session(&gorm.Session{Logger: logger.Discard}).Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).Select("id").Where("id = ?", next.UserId).Take(&User{}).Error; err != nil {
			return err
		}
		var previous []string
		// Explicit enrollment can move this token to a different account, but
		// only the current account can rotate the token for an existing route.
		if err := tx.Model(&ClientCloudSchedulePush{}).
			Where("platform = ? AND (token_digest = ? OR (user_id = ? AND route = ?))", next.Platform, next.TokenDigest, next.UserId, next.Route).
			Pluck("id", &previous).Error; err != nil {
			return err
		}
		if len(previous) > 0 {
			if err := tx.Where("id IN ?", previous).Delete(&ClientCloudSchedulePush{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&next).Error; err != nil {
			return err
		}

		// Duplicate-key RowsAffected semantics differ across drivers. Read
		// back the generation and enforce the quota in this same transaction.
		var current []string
		if err := tx.Model(&ClientCloudSchedulePush{}).Where("user_id = ?", next.UserId).Pluck("id", &current).Error; err != nil {
			return err
		}
		if !slices.Contains(current, next.Id) {
			return ErrCloudSchedulePushConflict
		}
		if len(current) > 10 {
			return ErrCloudSchedulePushLimit
		}
		return nil
	})
	if err != nil {
		return sanitizeDBError(err)
	}
	*row = next
	return nil
}

func ListClientCloudSchedulePushes(userID int) ([]ClientCloudSchedulePush, error) {
	var rows []ClientCloudSchedulePush
	err := DB.Where("user_id = ?", userID).Order("updated_at DESC, id DESC").Find(&rows).Error
	return rows, err
}

// Check the queued registration generation and its enabled, non-deleted
// account in a single snapshot without reading the token again.
func ClientCloudSchedulePushActive(target *ClientCloudSchedulePush) (bool, error) {
	owner := DB.Model(&User{}).Select("id").Where("id = ? AND status = ?", target.UserId, common.UserStatusEnabled)
	var count int64
	err := DB.Model(&ClientCloudSchedulePush{}).Where("id = ? AND user_id IN (?)", target.Id, owner).Count(&count).Error
	return count != 0, err
}

func FindClientCloudSchedulePush(userID int, route, platform string) (*ClientCloudSchedulePush, error) {
	var row ClientCloudSchedulePush
	err := DB.Where("user_id = ? AND route = ? AND platform = ?", userID, route, platform).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func DeleteClientCloudSchedulePush(userID int, route, platform string) error {
	return DB.Where("user_id = ? AND route = ? AND platform = ?", userID, route, platform).Delete(&ClientCloudSchedulePush{}).Error
}

// A registration can commit between the mobile purge and account deletion.
// If deletion rolled back, the still-existing account keeps its registration.
func PurgeDeletedClientCloudSchedulePushes(userID int) error {
	owner := DB.Model(&User{}).Select("id").Where("id = ?", userID)
	return DB.Where("user_id = ? AND NOT EXISTS (?)", userID, owner).Delete(&ClientCloudSchedulePush{}).Error
}

func RetireClientCloudSchedulePush(target *ClientCloudSchedulePush) error {
	return DB.Where("user_id = ? AND id = ?", target.UserId, target.Id).Delete(&ClientCloudSchedulePush{}).Error
}
