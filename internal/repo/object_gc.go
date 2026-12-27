package repo

import (
	"context"
	"errors"
	"time"

	"agentflow/internal/objectstore"
	"gorm.io/gorm"
)

const checkpointObjectGrace = 7 * 24 * time.Hour

type pendingObjectRow struct {
	Token    string    `gorm:"primaryKey;size:64"`
	RunID    string    `gorm:"size:64;not null"`
	Identity string    `gorm:"size:96;not null"`
	Due      time.Time `gorm:"not null;index:idx_checkpoint_gc_due"`
	Retired  bool      `gorm:"not null"`
}

func (pendingObjectRow) TableName() string { return "checkpoint_object_gc" }

// Every provisional upload has a unique token and a durable cleanup record.
// Publication must remove that record in the same transaction as the manifest.
func stageObject(ctx context.Context, db *gorm.DB, s *objectstore.Store, runID, identity, digest string, data []byte) (string, error) {
	token := s.NewToken()
	row := pendingObjectRow{Token: token, RunID: runID, Identity: identity, Due: time.Now().UTC().Add(24 * time.Hour)}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := checkpointWriteDB(ctx, db).Create(&row).Error; err != nil {
		return "", err
	}
	if err := s.Upload(ctx, identity, token, data, digest); err != nil {
		return "", err
	}
	return token, nil
}

func claimObjects(tx *gorm.DB, tokens []string) error {
	if len(tokens) == 0 {
		return nil
	}
	claim := tx.Where("token IN ? AND retired = ? AND due > ?", tokens, false, time.Now().UTC()).Delete(&pendingObjectRow{})
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected != int64(len(tokens)) {
		return objectstore.ErrUnavailable
	}
	return nil
}

func queueObject(tx *gorm.DB, runID, identity, token string) error {
	if token == "" {
		return nil
	}
	return tx.Create(&pendingObjectRow{Token: token, RunID: runID, Identity: identity, Due: time.Now().UTC().Add(checkpointObjectGrace), Retired: true}).Error
}

var errObjectReferenced = errors.New("cannot collect a referenced checkpoint object")

// CollectCheckpointObjects never lists a bucket. Only this destination's
// expired cleanup records are eligible. Reserve before network I/O, fencing
// even a slow publisher and allowing another collector to retry after a crash.
func (r *RunsRepo) CollectCheckpointObjects(ctx context.Context, limit int, apply bool) (int, error) {
	if limit < 1 || limit > 100 {
		return 0, errors.New("limit must be between 1 and 100")
	}
	s, err := objectstore.Required()
	if err != nil {
		return 0, err
	}
	db := r.DB.WithContext(ctx)
	now := time.Now().UTC()
	var entries []pendingObjectRow
	if err := db.Where("due <= ? AND token LIKE ?", now, s.TokenPrefix()+"%").Order("due, token").Limit(limit).Find(&entries).Error; err != nil {
		return 0, err
	}
	n := 0
	for _, v := range entries {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		if apply {
			claim := db.Model(&pendingObjectRow{}).Where("token = ? AND due <= ?", v.Token, now).Updates(map[string]any{"retired": true, "due": time.Now().UTC().Add(10 * time.Minute)})
			if claim.Error != nil {
				return n, claim.Error
			}
			if claim.RowsAffected != 1 {
				continue
			}
		}
		// Recheck the live manifest even if a cleanup record is present.
		var count int64
		if err := publishedParts(db).Where("c.run_id = ? AND c.object_token = ?", v.RunID, v.Token).Count(&count).Error; err != nil {
			return n, err
		}
		if count != 0 {
			return n, errObjectReferenced
		}
		if apply {
			if err := s.Delete(ctx, v.Identity, v.Token); err != nil {
				return n, err
			}
			if err := db.Where("token = ? AND retired = ?", v.Token, true).Delete(&pendingObjectRow{}).Error; err != nil {
				return n, err
			}
		}
		n++
	}
	return n, nil
}
