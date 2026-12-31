package model

import (
	"errors"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	clientV1SubscriptionHookMu sync.RWMutex
	clientV1SubscriptionHook   func(userID int)
	clientV1PricingHookMu      sync.RWMutex
	clientV1PricingHook        func()
)

// SetClientV1PricingChangedHook registers a callback invoked after the pricing
// cache is invalidated so downstream consumers (e.g. MouliMouli AIGC) can sync.
func SetClientV1PricingChangedHook(fn func()) {
	clientV1PricingHookMu.Lock()
	clientV1PricingHook = fn
	clientV1PricingHookMu.Unlock()
}

// NotifyClientV1PricingChanged triggers the registered pricing-change hook.
func NotifyClientV1PricingChanged() {
	clientV1PricingHookMu.RLock()
	fn := clientV1PricingHook
	clientV1PricingHookMu.RUnlock()
	if fn != nil {
		fn()
	}
}

// SetClientV1SubscriptionChangedHook registers a callback invoked after a
// user's subscription changes so the SSE hub can push updates without an
// import cycle between model and service.
func SetClientV1SubscriptionChangedHook(fn func(userID int)) {
	clientV1SubscriptionHookMu.Lock()
	clientV1SubscriptionHook = fn
	clientV1SubscriptionHookMu.Unlock()
}

// NotifyClientV1SubscriptionChanged triggers the registered SSE hook if set.
func NotifyClientV1SubscriptionChanged(userID int) {
	if userID <= 0 {
		return
	}
	clientV1SubscriptionHookMu.RLock()
	fn := clientV1SubscriptionHook
	clientV1SubscriptionHookMu.RUnlock()
	if fn != nil {
		fn(userID)
	}
}

// ClientAbility stores marketplace abilities served to MouliMouli Desktop
// (/api/v1/abilities/*). Named separately from Ability to avoid colliding with
// channel-model routing abilities.
type ClientAbility struct {
	Id               int    `json:"id"`
	Slug             string `json:"slug" gorm:"type:varchar(128);not null;uniqueIndex:idx_client_ability_type_slug,priority:2"`
	Type             string `json:"type" gorm:"type:varchar(32);not null;uniqueIndex:idx_client_ability_type_slug,priority:1"`
	Name             string `json:"name" gorm:"type:varchar(255);not null"`
	Description      string `json:"description" gorm:"type:text"`
	License          string `json:"license" gorm:"type:varchar(64)"`
	Version          string `json:"version" gorm:"type:varchar(64);not null"`
	Author           string `json:"author" gorm:"type:varchar(128)"`
	Icon             string `json:"icon" gorm:"type:varchar(512)"`
	Category         string `json:"category" gorm:"type:varchar(128)"`
	CategoryI18nJSON string `json:"category_i18n_json" gorm:"type:text"`
	TagsJSON         string `json:"tags_json" gorm:"type:text"`
	SHA256           string `json:"sha256" gorm:"type:varchar(64)"`
	DownloadCount    int    `json:"download_count" gorm:"not null;default:0"`
	ConfigJSON       string `json:"config_json" gorm:"type:text"`
	DetailJSON       string `json:"detail_json" gorm:"type:text"`
	FilePath         string `json:"file_path" gorm:"type:varchar(512)"`
	Published        int    `json:"published" gorm:"not null"`
	UpdatedAt        int64  `json:"updated_at" gorm:"bigint;not null"`
}

func (ClientAbility) TableName() string {
	return "client_abilities"
}

func ListPublishedClientAbilities() ([]ClientAbility, error) {
	var rows []ClientAbility
	err := DB.Where("published = ?", 1).Order("updated_at desc, id desc").Find(&rows).Error
	return rows, err
}

func GetClientAbility(abilityType, slug string) (*ClientAbility, error) {
	var row ClientAbility
	err := DB.Where("type = ? AND slug = ? AND published = ?", abilityType, slug, 1).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func UpsertClientAbility(item *ClientAbility) error {
	if item == nil {
		return errors.New("ability is nil")
	}
	if item.UpdatedAt == 0 {
		item.UpdatedAt = common.GetTimestamp()
	}
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "type"}, {Name: "slug"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"name", "description", "license", "version", "author", "icon",
			"category", "category_i18n_json", "tags_json", "sha256",
			"config_json", "detail_json", "file_path", "published", "updated_at",
		}),
	}).Create(item).Error
}

func ListAllClientAbilities() ([]ClientAbility, error) {
	var rows []ClientAbility
	err := DB.Order("updated_at desc, id desc").Find(&rows).Error
	return rows, err
}

func GetClientAbilityAny(abilityType, slug string) (*ClientAbility, error) {
	var row ClientAbility
	err := DB.Where("type = ? AND slug = ?", abilityType, slug).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func DeleteClientAbility(abilityType, slug string) error {
	return DB.Where("type = ? AND slug = ?", abilityType, slug).Delete(&ClientAbility{}).Error
}

func IncrementClientAbilityDownload(abilityType, slug string) error {
	return DB.Model(&ClientAbility{}).
		Where("type = ? AND slug = ?", abilityType, slug).
		UpdateColumn("download_count", gorm.Expr("download_count + 1")).Error
}
