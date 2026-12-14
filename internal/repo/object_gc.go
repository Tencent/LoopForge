package repo

import (
	"context"
	"errors"
	"strings"
	"time"

	"agentflow/internal/objectstore"
	"gorm.io/gorm"
)

type pendingObjectRow struct {
	Token    string    `gorm:"primaryKey;size:64"`
	Identity string    `gorm:"size:96;not null"`
	Due      time.Time `gorm:"not null;index:idx_object_gc_due"`
}

func (pendingObjectRow) TableName() string { return "object_gc" }

// Upload outside SQL transactions. The durable provisional deletion record
// covers failed uploads, losing insert races and rollbacks. Claiming a new
// object and clearing this record commit atomically.
func stageObject(ctx context.Context, db *gorm.DB, s *objectstore.Store, identity, digest string, data []byte) (string, error) {
	token := s.NewToken()
	row := pendingObjectRow{Token: token, Identity: identity, Due: time.Now().UTC().Add(24 * time.Hour)}
	if err := db.WithContext(ctx).Create(&row).Error; err != nil {
		return "", err
	}
	if err := s.Upload(ctx, identity, token, data, digest); err != nil {
		return "", err
	}
	return token, nil
}
func claimObject(tx *gorm.DB, token string) error {
	claim := tx.Where("token = ? AND due > ?", token, time.Now().UTC()).Delete(&pendingObjectRow{})
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected != 1 {
		return objectstore.ErrUnavailable
	}
	return nil
}
func queueObject(tx *gorm.DB, identity, token string) error {
	if token == "" {
		return nil
	}
	return tx.Create(&pendingObjectRow{Token: token, Identity: identity, Due: time.Now().UTC()}).Error
}

// CollectObjects retries only explicitly scheduled, expired generations. It
// never lists the bucket or infers ownership from object names.
func CollectObjects(ctx context.Context, db *gorm.DB, apply bool) (int, error) {
	s, err := objectstore.Required()
	if err != nil {
		return 0, err
	}
	var entries []pendingObjectRow
	now := time.Now().UTC()
	batch := func() *gorm.DB { return db.WithContext(ctx).Where("due <= ?", now).Order("due").Limit(100) }
	if err := batch().Find(&entries).Error; err != nil {
		return 0, err
	}
	if !apply {
		return len(entries), nil
	}
	n := 0
	var failure error
	// During a bucket or prefix cutover, old destinations must stay queued
	// and visible to operations. Do not let a full batch for another target
	// permanently block the current one. Keep the common path to one query.
	for _, v := range entries {
		if strings.HasPrefix(v.Token, s.TokenPrefix()) {
			continue
		}
		failure = objectstore.ErrUnavailable
		entries = nil
		if err := batch().Where("token LIKE ?", s.TokenPrefix()+"%").Find(&entries).Error; err != nil {
			return 0, err
		}
		break
	}
	for _, v := range entries {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		if err := s.Delete(ctx, v.Identity, v.Token); err != nil {
			failure = err
			if errors.Is(err, objectstore.ErrUnavailable) {
				break
			}
			continue
		}
		if err := db.WithContext(ctx).Where("token = ?", v.Token).Delete(&pendingObjectRow{}).Error; err != nil {
			return n, err
		}
		n++
	}
	return n, failure
}
