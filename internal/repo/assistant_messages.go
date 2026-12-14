package repo

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Positions are local to a session, including a branch. Keep the exact JSON
// bytes: MySQL's JSON type normalizes text, which would invalidate the digest.
// A message can include a compact activity preview and an immutable trace ref.
type assistantMessageRow struct {
	SessionID string `gorm:"primaryKey;size:64"`
	Position  int    `gorm:"primaryKey;autoIncrement:false"`
	Digest    []byte `gorm:"type:binary(32);not null"`
	Payload   []byte `gorm:"type:longblob;not null"`
}

func (assistantMessageRow) TableName() string { return "assistant_messages" }

// The session row must be locked or inserted first, in this same transaction.
// Compare small digests, never SELECT old bodies. Editing an earlier message
// need not rewrite the rest of the transcript. This also handles the first
// normal write of a legacy session and re-populates missing rows.
func syncAssistantMessages(tx *gorm.DB, id string, messages []domain.AssistantMessage, previous *int) error {
	var stored []assistantMessageRow
	if previous != nil {
		var err error
		stored, err = lockedAssistantDigests(tx, id, *previous)
		if err != nil {
			return err
		}
	} else if err := tx.Select("position, digest").Where("session_id = ?", id).Order("position").Find(&stored).Error; err != nil {
		return err
	}
	if len(stored) > 0 && stored[len(stored)-1].Position >= len(messages) {
		if err := tx.Where("session_id = ? AND position >= ?", id, len(messages)).Delete(&assistantMessageRow{}).Error; err != nil {
			return err
		}
	}

	return writeAssistantMessages(tx, id, messages, 0, stored)
}

func writeAssistantMessages(tx *gorm.DB, id string, messages []domain.AssistantMessage, start int, stored []assistantMessageRow) error {
	const maxBatchBytes = 1 << 20
	const maxBatchRows = 100
	var batch []assistantMessageRow
	var size int
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "session_id"}, {Name: "position"}},
			DoUpdates: clause.AssignmentColumns([]string{"digest", "payload"}),
		}).Create(&batch).Error
		batch, size = nil, 0
		return err
	}
	for i := start; i < len(messages); i++ {
		data, err := json.Marshal(&messages[i])
		if err != nil {
			return fmt.Errorf("encode message %d: %w", i, err)
		}
		digest := sha256.Sum256(data)
		if len(stored) > 0 && stored[0].Position == i {
			unchanged := bytes.Equal(stored[0].Digest, digest[:])
			stored = stored[1:]
			if unchanged {
				continue
			}
		}
		if size+len(data) > maxBatchBytes || len(batch) >= maxBatchRows {
			if err := flush(); err != nil {
				return err
			}
		}
		batch = append(batch, assistantMessageRow{SessionID: id, Position: i, Digest: digest[:], Payload: data})
		size += len(data)
	}
	return flush()
}

// Whole-payload replacements must update the projection too. JSON_SET of
// individual metadata fields leaves the message array and marker untouched.
func updateAssistantPayload(tx *gorm.DB, prior assistantSessionRow, item domain.AssistantSession, touch bool) error {
	count, err := prior.rowsOnlyCount()
	if err != nil {
		return err
	}
	var payload []byte
	if count != nil {
		payload, err = encodeAssistantHeader(item, *count)
	} else {
		payload, err = encodeAssistantSession(item)
	}
	if err != nil {
		return err
	}
	changes := map[string]any{"payload": payload}
	if touch {
		changes["updated_at"] = item.UpdatedAt
	}
	if err := tx.Model(&assistantSessionRow{}).Where("id = ? AND user_id = ?", item.ID, item.UserID).UpdateColumns(changes).Error; err != nil {
		return err
	}
	if count != nil {
		return nil
	}
	return syncAssistantMessages(tx, item.ID, item.Messages, nil)
}

// Read header and selected positions in one consistent snapshot. A rollback
// to a previous writer drops the private marker on whole-payload replacement.
// Missing, corrupt or incompatible rows must never look like a shorter chat.
func (r *AssistantRepo) readAssistantMessageTail(ownerID int64, id string, limit int) (domain.AssistantSession, int, bool) {
	var item domain.AssistantSession
	var total int
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var row assistantSessionRow
		// Removing $.messages unconditionally would hide a corrupt mixed
		// header. Preserve a V2 payload intact so its markers can be checked.
		marker := "JSON_CONTAINS_PATH(payload, 'one', '$._messageRowsV2')"
		if tx.Dialector.Name() == "sqlite" {
			marker = "JSON_TYPE(payload, '$._messageRowsV2') IS NOT NULL"
		}
		columns := "id, user_id, project_id, title, model, source, task_id, created_at, updated_at, " +
			"CASE WHEN " + marker + " THEN payload ELSE JSON_SET(JSON_REMOVE(payload, '$.messages'), '$.executionMessageCount', " + r.assistantExecutionMessageCountSQL() + ") END AS payload"
		if err := tx.Select(columns).Where("id = ? AND user_id = ?", id, ownerID).Take(&row).Error; err != nil {
			return err
		}
		rowCount, err := row.rowsOnlyCount()
		if err != nil {
			return err
		}
		var header assistantSessionPayload
		if err := json.Unmarshal(row.Payload, &header); err != nil {
			return err
		}
		item = header.AssistantSession
		item.ProjectCredentialObservations = header.CredentialObservations
		total = header.ExecutionMessageCount
		if rowCount != nil {
			total = *rowCount
		}
		start := max(0, total-limit)
		// A pre-split media writer can JSON_SET the message array without
		// removing the marker. It advances the column clock but not the JSON
		// clock. Allow sub-millisecond differences from MySQL rounding.
		indexed := header.MessageRows != nil && *header.MessageRows == total &&
			(row.Updated == nil || row.Updated.Sub(item.UpdatedAt).Abs() < time.Millisecond)
		if rowCount != nil {
			indexed = true
		}
		if !indexed {
			messages, err := legacyAssistantMessageRange(tx, ownerID, row.ID, start, total)
			if err != nil {
				return err
			}
			item.Messages = messages
			item = applySessionRow(item, row, total, item.ParticipantsVersion != 1)
			return nil
		}
		var rows []assistantMessageRow
		if start < total || rowCount != nil {
			query := tx.Where("session_id = ? AND position >= ?", row.ID, start)
			if rowCount != nil {
				// One lookahead row catches an understated header, even when
				// the stored count says zero. Bound the extra read.
				query = query.Limit(min(total-start, math.MaxInt-1) + 1)
			} else {
				query = query.Where("position < ?", total)
			}
			if err := query.Order("position").Find(&rows).Error; err != nil {
				return err
			}
		}
		messages, err := decodeAssistantMessageRange(rows, start, total)
		if err != nil {
			return err
		}
		item.Messages = messages
		item = applySessionRow(item, row, total, item.ParticipantsVersion != 1)
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		if !errors.Is(err, errLegacyAssistantMessages) && !errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("assistant message range unavailable: %v", err)
		}
		return domain.AssistantSession{}, 0, false
	}
	return item, total, true
}

var errLegacyAssistantMessages = errors.New("legacy assistant transcript")

// Old sessions have no rows until their next ordinary save. Select just
// the requested window, including on servers without JSON_TABLE.
func legacyAssistantMessageRange(tx *gorm.DB, owner int64, id string, start, total int) ([]domain.AssistantMessage, error) {
	if start == total {
		return []domain.AssistantMessage{}, nil
	}
	var row struct{ Messages []byte }
	if tx.Dialector.Name() == "sqlite" {
		// SQLite searches the array from the beginning for each explicit
		// index. Walk the array once and aggregate only the selected values.
		if err := tx.Raw(`SELECT json_group_array(json(body)) AS messages FROM (
			SELECT m.value AS body FROM assistant_sessions AS s, json_each(s.payload,'$.messages') AS m
			WHERE s.id = ? AND s.user_id = ? AND m.key >= ? AND m.key < ?
			ORDER BY m.key)`, id, owner, start, total).Scan(&row).Error; err != nil {
			return nil, err
		}
	} else {
		// Bound SQL length for explicit history reads beyond a normal window.
		if total-start > 100 {
			return nil, errLegacyAssistantMessages
		}
		paths := make([]string, 0, total-start)
		for i := start; i < total; i++ {
			paths = append(paths, fmt.Sprintf("'$.messages[%d]'", i))
		}
		expr := "JSON_EXTRACT(payload, " + strings.Join(paths, ", ") + ")"
		if len(paths) == 1 {
			expr = "JSON_ARRAY(" + expr + ")"
		}
		if err := tx.Table("assistant_sessions").Select(expr+" AS messages").
			Where("id = ? AND user_id = ?", id, owner).Take(&row).Error; err != nil {
			return nil, err
		}
	}
	var messages []domain.AssistantMessage
	if err := json.Unmarshal(row.Messages, &messages); err != nil {
		return nil, err
	}
	if len(messages) != total-start {
		return nil, errLegacyAssistantMessages
	}
	return messages, nil
}
