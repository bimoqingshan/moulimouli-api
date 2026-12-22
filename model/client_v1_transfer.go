package model

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

const (
	ClientV1TransferStatusPending   = "pending"
	ClientV1TransferStatusCompleted = "completed"
	ClientV1TransferStatusRefunded  = "refunded"
)

var (
	ErrClientV1InsufficientQuota = errors.New("insufficient quota balance")
	ErrClientV1TransferNotFound  = errors.New("quota transfer not found")
)

// ClientV1QuotaTransfer records one-way quota transfers from the MouliMouli
// main gateway wallet to a downstream product platform (e.g. MouliMouli AIGC).
type ClientV1QuotaTransfer struct {
	ID                 uint    `json:"id" gorm:"primaryKey"`
	TransferID         string  `json:"transfer_id" gorm:"type:varchar(64);uniqueIndex;not null"`
	UserID             int     `json:"user_id" gorm:"index;not null"`
	TargetProduct      string  `json:"target_product" gorm:"type:varchar(64);index;not null"`
	TargetUserSub      string  `json:"target_user_sub" gorm:"type:varchar(128);not null"`
	QuotaAmount        int     `json:"quota_amount" gorm:"not null"`
	USDAmount          float64 `json:"usd_amount" gorm:"not null"`
	TargetCredits      float64 `json:"target_credits" gorm:"not null"`
	TargetMicrocredits int64   `json:"target_microcredits" gorm:"not null"`
	Status             string  `json:"status" gorm:"type:varchar(32);index;not null"`
	RemoteRef          string  `json:"remote_ref,omitempty" gorm:"type:varchar(128)"`
	ErrorMessage       string  `json:"error_message,omitempty" gorm:"type:varchar(500)"`
	CreatedAt          int64   `json:"created_at" gorm:"index"`
	UpdatedAt          int64   `json:"updated_at"`
}

func (ClientV1QuotaTransfer) TableName() string {
	return "client_v1_quota_transfers"
}

// CreateClientV1QuotaTransferAndDeduct atomically locks the user row, verifies
// sufficient quota, deducts QuotaAmount, and persists the pending transfer record.
func CreateClientV1QuotaTransferAndDeduct(entry *ClientV1QuotaTransfer) error {
	if entry == nil || entry.UserID <= 0 || entry.QuotaAmount <= 0 || entry.TransferID == "" {
		return errors.New("invalid transfer parameters")
	}
	now := time.Now().Unix()
	entry.Status = ClientV1TransferStatusPending
	entry.CreatedAt = now
	entry.UpdatedAt = now

	return DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).Where("id = ?", entry.UserID).First(&user).Error; err != nil {
			return err
		}
		if user.Quota < entry.QuotaAmount {
			return ErrClientV1InsufficientQuota
		}
		res := tx.Model(&User{}).
			Where("id = ? AND quota >= ?", entry.UserID, entry.QuotaAmount).
			Update("quota", gorm.Expr("quota - ?", entry.QuotaAmount))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrClientV1InsufficientQuota
		}
		return tx.Create(entry).Error
	})
}

func CompleteClientV1QuotaTransfer(transferID, remoteRef string) (*ClientV1QuotaTransfer, error) {
	var updated ClientV1QuotaTransfer
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).Where("transfer_id = ?", transferID).First(&updated).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrClientV1TransferNotFound
			}
			return err
		}
		if updated.Status == ClientV1TransferStatusCompleted {
			return nil
		}
		if updated.Status != ClientV1TransferStatusPending {
			return errors.New("transfer is no longer pending")
		}
		updated.Status = ClientV1TransferStatusCompleted
		updated.RemoteRef = remoteRef
		updated.ErrorMessage = ""
		updated.UpdatedAt = time.Now().Unix()
		return tx.Save(&updated).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// RefundClientV1QuotaTransfer atomically refunds a pending transfer back to the
// user's wallet. Calling it more than once is a no-op (never double-refunds).
func RefundClientV1QuotaTransfer(transferID, errMsg string) (*ClientV1QuotaTransfer, error) {
	var updated ClientV1QuotaTransfer
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).Where("transfer_id = ?", transferID).First(&updated).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrClientV1TransferNotFound
			}
			return err
		}
		if updated.Status != ClientV1TransferStatusPending {
			return nil
		}
		if err := tx.Model(&User{}).
			Where("id = ?", updated.UserID).
			Update("quota", gorm.Expr("quota + ?", updated.QuotaAmount)).Error; err != nil {
			return err
		}
		if len(errMsg) > 480 {
			errMsg = errMsg[:480]
		}
		updated.Status = ClientV1TransferStatusRefunded
		updated.ErrorMessage = errMsg
		updated.UpdatedAt = time.Now().Unix()
		return tx.Save(&updated).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func GetClientV1QuotaTransferByIDForUser(transferID string, userID int) (*ClientV1QuotaTransfer, error) {
	var entry ClientV1QuotaTransfer
	err := DB.Where("transfer_id = ? AND user_id = ?", transferID, userID).First(&entry).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrClientV1TransferNotFound
	}
	if err != nil {
		return nil, err
	}
	return &entry, nil
}

func ListClientV1QuotaTransfersByUser(userID int, limit int) ([]ClientV1QuotaTransfer, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var items []ClientV1QuotaTransfer
	err := DB.Where("user_id = ?", userID).Order("id desc").Limit(limit).Find(&items).Error
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []ClientV1QuotaTransfer{}
	}
	return items, nil
}
