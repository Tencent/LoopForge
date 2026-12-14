package repo

import (
	"bytes"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"agentflow/internal/domain"
)

var ErrAssistantTranscriptChanged = errors.New("会话已更新，请重新打开后保存")
var ErrAssistantTranscriptBusy = errors.New("生成期间不能改写会话")

// PutAssistantSessionIfUnchanged saves a transcript against the snapshot on
// which the caller based its changes. An empty expected session means create.
func (r *AssistantRepo) PutAssistantSessionIfUnchanged(userID int64, next, expected domain.AssistantSession) error {
	return r.putAssistantTranscript(userID, next, expected, false)
}

func (r *AssistantRepo) putAssistantTranscript(userID int64, next, expected domain.AssistantSession, sharedOnly bool) error {
	id := assistantRecordID(next.ID)
	original := next
	return r.retryAssistantDeadlock(func() error {
		return r.DB.Transaction(func(tx *gorm.DB) error {
			next := original
			var row assistantSessionRow
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&row).Error
			switch {
			case errors.Is(err, gorm.ErrRecordNotFound):
				if expected.ID != "" || sharedOnly {
					return ErrAssistantTranscriptChanged
				}
			case err != nil:
				return err
			default:
				old, err := decodeLockedAssistantTranscript(tx, row)
				if err != nil {
					return err
				}
				if row.UserID != userID || expected.ID != id || !old.UpdatedAt.Equal(expected.UpdatedAt) ||
					(sharedOnly && !old.Shared && !ProjectSharedAssistantSession(old)) {
					return ErrAssistantTranscriptChanged
				}
				a, _ := json.Marshal(old.Messages)
				b, _ := json.Marshal(expected.Messages)
				if !bytes.Equal(a, b) {
					return ErrAssistantTranscriptChanged
				}
				// A rename keeps updated_at. A transcript carrying the title it
				// originally read must preserve a concurrent rename.
				if next.Title == expected.Title || old.Title != expected.Title {
					next.Title, next.TitleEdited = old.Title, false
				}
			}
			var active int64
			if err := tx.Model(&assistantGenerationRow{}).Where("session_id = ? AND status = ?", id, "running").Count(&active).Error; err != nil {
				return err
			}
			if active > 0 {
				return ErrAssistantTranscriptBusy
			}
			scoped := *r
			base := *r.deps
			base.DB = tx
			scoped.deps = &base
			next.UpdatedAt = time.Time{}
			return scoped.putAssistantSession(userID, next)
		})
	})
}
