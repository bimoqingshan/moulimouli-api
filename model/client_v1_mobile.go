package model

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	MaxClientCloudMemoryRunes = 16000
	MaxClientReportReasonLen  = 128
	MaxClientReportDetailLen  = 2000
)

// ClientCloudMemory stores a user's synced personal memory instructions across devices.
type ClientCloudMemory struct {
	UserId    int    `json:"user_id" gorm:"primaryKey;autoIncrement:false"`
	Enabled   bool   `json:"enabled" gorm:"not null;default:false"`
	Content   string `json:"content" gorm:"type:text"`
	UpdatedAt int64  `json:"updated_at" gorm:"bigint;not null"`
}

func (ClientCloudMemory) TableName() string {
	return "client_cloud_memories"
}

// ClientContentReport stores AI generated content reports and user feedback/bug reports.
type ClientContentReport struct {
	Id             string `json:"id" gorm:"type:varchar(64);primaryKey"`
	UserId         int    `json:"user_id" gorm:"not null;index"`
	Category       string `json:"category" gorm:"type:varchar(32);not null;index"`
	ConversationId string `json:"conversation_id,omitempty" gorm:"type:varchar(64)"`
	MessageId      string `json:"message_id,omitempty" gorm:"type:varchar(64)"`
	Reason         string `json:"reason" gorm:"type:varchar(128);not null"`
	Detail         string `json:"detail" gorm:"type:text"`
	Platform       string `json:"platform" gorm:"type:varchar(32);not null;default:''"`
	Status         string `json:"status" gorm:"type:varchar(32);not null;default:'open'"`
	CreatedAt      int64  `json:"created_at" gorm:"bigint;not null;index"`
}

func (ClientContentReport) TableName() string {
	return "client_content_reports"
}

// ClientPushToken stores APNs/FCM/HMS push tokens registered by mobile clients.
type ClientPushToken struct {
	Id        string `json:"id" gorm:"type:varchar(64);primaryKey"`
	UserId    int    `json:"user_id" gorm:"not null;uniqueIndex:idx_client_push_user_dev_plat,priority:1"`
	DeviceId  string `json:"device_id" gorm:"type:varchar(128);not null;uniqueIndex:idx_client_push_user_dev_plat,priority:2"`
	Platform  string `json:"platform" gorm:"type:varchar(16);not null;uniqueIndex:idx_client_push_user_dev_plat,priority:3"`
	Provider  string `json:"provider" gorm:"type:varchar(16);not null;default:''"`
	Token     string `json:"token" gorm:"type:varchar(512);not null"`
	UpdatedAt int64  `json:"updated_at" gorm:"bigint;not null"`
}

func (ClientPushToken) TableName() string {
	return "client_push_tokens"
}

func GetClientCloudMemory(userID int) (*ClientCloudMemory, error) {
	var mem ClientCloudMemory
	err := DB.Where("user_id = ?", userID).First(&mem).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &ClientCloudMemory{
			UserId:    userID,
			Enabled:   false,
			Content:   "",
			UpdatedAt: 0,
		}, nil
	}
	if err != nil {
		return nil, err
	}
	return &mem, nil
}

func UpsertClientCloudMemory(userID int, enabled bool, content string) (*ClientCloudMemory, error) {
	trimmed := strings.TrimSpace(content)
	if utf8.RuneCountInString(trimmed) > MaxClientCloudMemoryRunes {
		runes := []rune(trimmed)
		trimmed = string(runes[:MaxClientCloudMemoryRunes])
	}
	now := time.Now().UnixMilli()
	mem := &ClientCloudMemory{
		UserId:    userID,
		Enabled:   enabled,
		Content:   trimmed,
		UpdatedAt: now,
	}
	if err := DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"enabled", "content", "updated_at"}),
	}).Create(mem).Error; err != nil {
		return nil, err
	}
	return mem, nil
}

func CreateClientContentReport(report *ClientContentReport) error {
	if report.Id == "" {
		report.Id = NewClientCloudID("rpt")
	}
	if report.Status == "" {
		report.Status = "open"
	}
	if report.CreatedAt == 0 {
		report.CreatedAt = time.Now().UnixMilli()
	}
	report.Reason = truncateRunes(report.Reason, MaxClientReportReasonLen)
	report.Detail = strings.TrimSpace(report.Detail)
	if utf8.RuneCountInString(report.Detail) > MaxClientReportDetailLen {
		runes := []rune(report.Detail)
		report.Detail = string(runes[:MaxClientReportDetailLen])
	}
	return DB.Create(report).Error
}

func UpsertClientPushToken(userID int, deviceID, platform, provider, token string) (*ClientPushToken, error) {
	now := time.Now().UnixMilli()
	rec := &ClientPushToken{
		Id:        NewClientCloudID("ptk"),
		UserId:    userID,
		DeviceId:  strings.TrimSpace(deviceID),
		Platform:  strings.ToLower(strings.TrimSpace(platform)),
		Provider:  strings.ToLower(strings.TrimSpace(provider)),
		Token:     strings.TrimSpace(token),
		UpdatedAt: now,
	}
	if err := DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "user_id"},
			{Name: "device_id"},
			{Name: "platform"},
		},
		DoUpdates: clause.AssignmentColumns([]string{"provider", "token", "updated_at"}),
	}).Create(rec).Error; err != nil {
		return nil, err
	}
	return rec, nil
}

// FindClientPushTarget never enumerates an account's devices or uses an unscoped device ID.
func FindClientPushTarget(userID int, deviceID, platform string) (*ClientPushToken, error) {
	var target ClientPushToken
	err := DB.Where("user_id = ? AND device_id = ? AND platform = ?", userID, deviceID, platform).Take(&target).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &target, nil
}

// A provider may invalidate a token after the phone has already registered a replacement.
func RetireClientPushTarget(target *ClientPushToken) error {
	return DB.Where("user_id = ? AND id = ? AND updated_at = ? AND token = ?", target.UserId, target.Id, target.UpdatedAt, target.Token).Delete(&ClientPushToken{}).Error
}

func DeleteClientPushToken(userID int, deviceID, platform string) error {
	q := DB.Where("user_id = ?", userID)
	if d := strings.TrimSpace(deviceID); d != "" {
		q = q.Where("device_id = ?", d)
	}
	if p := strings.ToLower(strings.TrimSpace(platform)); p != "" {
		q = q.Where("platform = ?", p)
	}
	return q.Delete(&ClientPushToken{}).Error
}

// PurgeClientV1UserMobileData removes user-owned client_v1 workspaces, chats, asset metadata,
// synced memory, and push tokens during self-service account deletion.
func PurgeClientV1UserMobileData(userID int) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		// Serialize with commits and file writes before removing their parent workspaces.
		var workspaceIDs []string
		if err := lockForUpdate(tx).Model(&ClientCloudWorkspace{}).Where("user_id = ?", userID).Order("id").Pluck("id", &workspaceIDs).Error; err != nil {
			return err
		}
		// Settlement updates its schedule before inserting history, in this same order.
		if err := tx.Where("user_id = ?", userID).Delete(&ClientCloudSchedule{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&ClientCloudScheduleRun{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&ClientCloudSchedulePush{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&ClientCloudGitCommit{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&ClientCloudMessage{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&ClientCloudConversation{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&ClientCloudWorkspaceFile{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&ClientCloudWorkspace{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&ClientCloudAsset{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&ClientCloudMemory{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&ClientPushToken{}).Error; err != nil {
			return err
		}
		return nil
	})
}
