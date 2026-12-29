package model

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

// ClientCloudConversation stores a user's direct cloud chat session for MouliMouli mobile/web clients.
type ClientCloudConversation struct {
	Id                 string `json:"id" gorm:"type:varchar(64);primaryKey"`
	UserId             int    `json:"user_id" gorm:"not null;index:idx_cloud_conv_user_updated,priority:1"`
	Title              string `json:"title" gorm:"type:varchar(255);not null;default:''"`
	Model              string `json:"model" gorm:"type:varchar(128);not null;default:''"`
	SystemPrompt       string `json:"system_prompt" gorm:"type:text"`
	Pinned             bool   `json:"pinned" gorm:"not null;default:false"`
	MessageCount       int    `json:"message_count" gorm:"not null;default:0"`
	LastMessagePreview string `json:"last_message_preview" gorm:"type:varchar(255);not null;default:''"`
	CreatedAt          int64  `json:"created_at" gorm:"bigint;not null"`
	UpdatedAt          int64  `json:"updated_at" gorm:"bigint;not null;index:idx_cloud_conv_user_updated,priority:2"`
}

func (ClientCloudConversation) TableName() string {
	return "client_cloud_conversations"
}

// ClientCloudMessage stores a single turn inside a ClientCloudConversation.
type ClientCloudMessage struct {
	Id              string `json:"id" gorm:"type:varchar(64);primaryKey"`
	ConversationId  string `json:"conversation_id" gorm:"type:varchar(64);not null;index:idx_cloud_msg_conv_created,priority:1"`
	UserId          int    `json:"user_id" gorm:"not null;index"`
	Role            string `json:"role" gorm:"type:varchar(32);not null"`
	Content         string `json:"content" gorm:"type:text;not null"`
	Reasoning       string `json:"reasoning" gorm:"type:text"`
	Model           string `json:"model" gorm:"type:varchar(128);not null;default:''"`
	AttachmentsJson string `json:"attachments_json,omitempty" gorm:"type:text"`
	ToolCallsJson   string `json:"tool_calls_json,omitempty" gorm:"type:text"`
	CreatedAt       int64  `json:"created_at" gorm:"bigint;not null;index:idx_cloud_msg_conv_created,priority:2"`
}

func (ClientCloudMessage) TableName() string {
	return "client_cloud_messages"
}

func NewClientCloudID(prefix string) string {
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	return prefix + "_" + hex.EncodeToString(buf)
}

func truncateRunes(s string, maxRunes int) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " "))
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes])
}

func ListClientCloudConversations(userID, limit, offset int) ([]ClientCloudConversation, error) {
	return SearchClientCloudConversations(userID, "", limit, offset)
}

func SearchClientCloudConversations(userID int, query string, limit, offset int) ([]ClientCloudConversation, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	tx := DB.Where("user_id = ?", userID)
	if trimmed := strings.ToLower(strings.TrimSpace(query)); trimmed != "" {
		like := "%" + trimmed + "%"
		tx = tx.Where("LOWER(title) LIKE ? OR LOWER(last_message_preview) LIKE ?", like, like)
	}
	var rows []ClientCloudConversation
	err := tx.Order("pinned desc, updated_at desc, id desc").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error
	return rows, err
}

func CreateClientCloudConversation(conv *ClientCloudConversation) error {
	if conv == nil {
		return errors.New("conversation is nil")
	}
	if conv.Id == "" {
		conv.Id = NewClientCloudID("cconv")
	}
	now := time.Now().UnixMilli()
	if conv.CreatedAt == 0 {
		conv.CreatedAt = now
	}
	if conv.UpdatedAt == 0 {
		conv.UpdatedAt = now
	}
	return DB.Create(conv).Error
}

func GetClientCloudConversationWithMessages(userID int, convID string) (*ClientCloudConversation, []ClientCloudMessage, error) {
	var conv ClientCloudConversation
	if err := DB.Where("id = ? AND user_id = ?", convID, userID).First(&conv).Error; err != nil {
		return nil, nil, err
	}
	var msgs []ClientCloudMessage
	if err := DB.Where("conversation_id = ? AND user_id = ?", convID, userID).
		Order("created_at asc, id asc").
		Find(&msgs).Error; err != nil {
		return nil, nil, err
	}
	return &conv, msgs, nil
}

func UpdateClientCloudConversation(userID int, convID string, updates map[string]any) (*ClientCloudConversation, error) {
	var conv ClientCloudConversation
	if err := DB.Where("id = ? AND user_id = ?", convID, userID).First(&conv).Error; err != nil {
		return nil, err
	}
	updates["updated_at"] = time.Now().UnixMilli()
	if err := DB.Model(&conv).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := DB.Where("id = ? AND user_id = ?", convID, userID).First(&conv).Error; err != nil {
		return nil, err
	}
	return &conv, nil
}

func DeleteClientCloudConversation(userID int, convID string) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var conv ClientCloudConversation
		if err := tx.Where("id = ? AND user_id = ?", convID, userID).First(&conv).Error; err != nil {
			return err
		}
		if err := tx.Where("conversation_id = ? AND user_id = ?", convID, userID).Delete(&ClientCloudMessage{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND user_id = ?", convID, userID).Delete(&ClientCloudConversation{}).Error
	})
}

// TruncateClientCloudMessages removes the target message and all subsequent messages
// in a conversation so clients can cleanly edit-and-resend or regenerate without duplicates.
func TruncateClientCloudMessages(userID int, convID, fromMessageID string) (*ClientCloudConversation, error) {
	var updatedConv ClientCloudConversation
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND user_id = ?", convID, userID).First(&updatedConv).Error; err != nil {
			return err
		}
		var target ClientCloudMessage
		if err := tx.Where("id = ? AND conversation_id = ? AND user_id = ?", fromMessageID, convID, userID).First(&target).Error; err != nil {
			return err
		}
		if err := tx.Where(
			"conversation_id = ? AND user_id = ? AND (created_at > ? OR (created_at = ? AND id >= ?))",
			convID, userID, target.CreatedAt, target.CreatedAt, target.Id,
		).Delete(&ClientCloudMessage{}).Error; err != nil {
			return err
		}
		var remainingCount int64
		if err := tx.Model(&ClientCloudMessage{}).
			Where("conversation_id = ? AND user_id = ?", convID, userID).
			Count(&remainingCount).Error; err != nil {
			return err
		}
		preview := ""
		var last ClientCloudMessage
		if err := tx.Where("conversation_id = ? AND user_id = ?", convID, userID).
			Order("created_at desc, id desc").
			First(&last).Error; err == nil {
			preview = truncateRunes(last.Content, 120)
		}
		now := time.Now().UnixMilli()
		updates := map[string]any{
			"message_count":        int(remainingCount),
			"last_message_preview": preview,
			"updated_at":           now,
		}
		if err := tx.Model(&ClientCloudConversation{}).
			Where("id = ? AND user_id = ?", convID, userID).
			Updates(updates).Error; err != nil {
			return err
		}
		updatedConv.MessageCount = int(remainingCount)
		updatedConv.LastMessagePreview = preview
		updatedConv.UpdatedAt = now
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &updatedConv, nil
}

func AppendClientCloudMessages(userID int, convID string, msgs []ClientCloudMessage) (*ClientCloudConversation, []ClientCloudMessage, error) {
	if len(msgs) == 0 {
		return GetClientCloudConversationWithMessages(userID, convID)
	}
	var updatedConv ClientCloudConversation
	saved := make([]ClientCloudMessage, len(msgs))
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND user_id = ?", convID, userID).First(&updatedConv).Error; err != nil {
			return err
		}
		ids := make([]string, 0, len(msgs))
		for _, m := range msgs {
			if id := strings.TrimSpace(m.Id); id != "" {
				ids = append(ids, id)
			}
		}
		existingByID := make(map[string]ClientCloudMessage, len(ids))
		if len(ids) > 0 {
			var existingRows []ClientCloudMessage
			if err := tx.Where("id IN ?", ids).Find(&existingRows).Error; err != nil {
				return err
			}
			for _, row := range existingRows {
				if row.UserId != userID || row.ConversationId != convID {
					return gorm.ErrRecordNotFound
				}
				existingByID[row.Id] = row
			}
		}

		baseTime := time.Now().UnixMilli()
		insertedCount := 0
		for i := range msgs {
			m := msgs[i]
			m.Id = strings.TrimSpace(m.Id)
			if m.Id == "" {
				m.Id = NewClientCloudID("cmsg")
			}
			m.ConversationId = convID
			m.UserId = userID
			if existing, ok := existingByID[m.Id]; ok {
				updates := map[string]any{
					"content":          m.Content,
					"reasoning":        m.Reasoning,
					"model":            m.Model,
					"attachments_json": m.AttachmentsJson,
					"tool_calls_json":  m.ToolCallsJson,
				}
				if err := tx.Model(&ClientCloudMessage{}).
					Where("id = ? AND user_id = ? AND conversation_id = ?", m.Id, userID, convID).
					Updates(updates).Error; err != nil {
					return err
				}
				m.CreatedAt = existing.CreatedAt
				saved[i] = m
			} else {
				if m.CreatedAt == 0 {
					m.CreatedAt = baseTime + int64(i)
				}
				if err := tx.Create(&m).Error; err != nil {
					return err
				}
				existingByID[m.Id] = m
				insertedCount++
				saved[i] = m
			}
		}

		updates := map[string]any{
			"updated_at": baseTime + int64(len(saved)),
		}
		if insertedCount > 0 {
			updates["message_count"] = gorm.Expr("message_count + ?", insertedCount)
		}
		if preview := truncateRunes(saved[len(saved)-1].Content, 120); preview != "" {
			updates["last_message_preview"] = preview
			updatedConv.LastMessagePreview = preview
		}
		if strings.TrimSpace(updatedConv.Title) == "" {
			for _, m := range saved {
				if m.Role == "user" && strings.TrimSpace(m.Content) != "" {
					title := truncateRunes(m.Content, 40)
					updates["title"] = title
					updatedConv.Title = title
					break
				}
			}
		}
		if err := tx.Model(&ClientCloudConversation{}).
			Where("id = ? AND user_id = ?", convID, userID).
			Updates(updates).Error; err != nil {
			return err
		}
		updatedConv.MessageCount += insertedCount
		updatedConv.UpdatedAt = baseTime + int64(len(saved))
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &updatedConv, saved, nil
}

// ListClientCloudMessagesWithAttachments returns recent messages containing
// persisted attachment metadata so the resource library can surface inline
// attachments alongside records stored in client_cloud_assets.
func ListClientCloudMessagesWithAttachments(userID int, conversationID string, limit int) ([]ClientCloudMessage, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	tx := DB.Where("user_id = ? AND attachments_json <> '' AND attachments_json <> '[]'", userID)
	if trimmed := strings.TrimSpace(conversationID); trimmed != "" {
		tx = tx.Where("conversation_id = ?", trimmed)
	}
	var rows []ClientCloudMessage
	err := tx.Order("created_at desc, id desc").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// GetClientCloudConversationTitles returns a map of conversation ID -> title for the user.
func GetClientCloudConversationTitles(userID int, convIDs []string) (map[string]string, error) {
	result := make(map[string]string, len(convIDs))
	unique := make([]string, 0, len(convIDs))
	seen := make(map[string]struct{}, len(convIDs))
	for _, id := range convIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		unique = append(unique, trimmed)
	}
	if len(unique) == 0 {
		return result, nil
	}
	var rows []struct {
		Id    string
		Title string
	}
	if err := DB.Model(&ClientCloudConversation{}).
		Select("id, title").
		Where("user_id = ? AND id IN ?", userID, unique).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.Id] = row.Title
	}
	return result, nil
}

// UpdateClientCloudMessageByMediaTask updates persisted assistant message attachments
// and tool calls referencing taskID inside the user's conversation.
func UpdateClientCloudMessageByMediaTask(
	userID int,
	convID string,
	taskID string,
	updateFn func(attachmentsJSON, toolCallsJSON string) (nextAttJSON, nextTCJSON string, changed bool),
) error {
	tid := strings.TrimSpace(taskID)
	if userID <= 0 || tid == "" || updateFn == nil || DB == nil {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		q := tx.Where("user_id = ? AND role = ? AND attachments_json LIKE ?", userID, "assistant", "%"+tid+"%")
		if strings.TrimSpace(convID) != "" {
			q = q.Where("conversation_id = ?", strings.TrimSpace(convID))
		}
		var rows []ClientCloudMessage
		if err := q.Order("created_at DESC").Limit(5).Find(&rows).Error; err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		touchedConvs := make(map[string]struct{})
		for _, row := range rows {
			nextAtt, nextTC, changed := updateFn(row.AttachmentsJson, row.ToolCallsJson)
			if !changed {
				continue
			}
			if err := tx.Model(&ClientCloudMessage{}).
				Where("id = ? AND user_id = ?", row.Id, userID).
				Updates(map[string]any{
					"attachments_json": nextAtt,
					"tool_calls_json":  nextTC,
				}).Error; err != nil {
				return err
			}
			touchedConvs[row.ConversationId] = struct{}{}
		}
		for cid := range touchedConvs {
			_ = tx.Model(&ClientCloudConversation{}).
				Where("id = ? AND user_id = ?", cid, userID).
				Update("updated_at", now).Error
		}
		return nil
	})
}
