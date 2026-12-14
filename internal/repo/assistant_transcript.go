package repo

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"os"

	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The mode is sticky per session. Disabling the switch affects new sessions
// only. Restoring old binaries requires an offline rehydration first.
func newAssistantRowsOnly() bool { return os.Getenv("AGENTFLOW_ASSISTANT_STORAGE") == "rows" }

var errAssistantTranscript = errors.New("会话消息校验失败，请先检查存储并恢复备份")

func (row assistantSessionRow) rowsOnlyCount() (*int, error) {
	if !bytes.Contains(row.Payload, []byte(`"_messageRowsV2"`)) {
		return nil, nil
	}
	var meta struct {
		Count  json.RawMessage `json:"_messageRowsV2"`
		Legacy json.RawMessage `json:"_messageRowsV1"`
		Body   json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(row.Payload, &meta); err != nil {
		return nil, errAssistantTranscript
	}
	// A nested object may use the same key.
	if meta.Count == nil {
		return nil, nil
	}
	var count *int
	if err := json.Unmarshal(meta.Count, &count); err != nil || count == nil || *count < 0 || meta.Body != nil || meta.Legacy != nil {
		return nil, errAssistantTranscript
	}
	return count, nil
}

func encodeAssistantHeader(item domain.AssistantSession, count int) ([]byte, error) {
	item.Messages = nil
	return json.Marshal(assistantSessionPayload{AssistantSession: item, RowCount: &count, CredentialObservations: item.ProjectCredentialObservations})
}

// A full read outside a writer must obtain the header and the body from a
// single consistent snapshot. Re-read the authorised header in the range
// reader, including ownership checks, rather than mixing two revisions.
func (r *AssistantRepo) readStoredAssistantSession(row assistantSessionRow) (domain.AssistantSession, bool) {
	count, err := row.rowsOnlyCount()
	if err != nil {
		return domain.AssistantSession{}, false
	}
	if count == nil {
		return decodeAssistantSession(row), true
	}
	item, _, ok := r.readAssistantMessageTail(row.UserID, row.ID, math.MaxInt)
	return item, ok
}

// The session is already locked. Use a current read, not a potentially
// earlier InnoDB snapshot. A missing body is never interpreted as empty.
func decodeLockedAssistantTranscript(tx *gorm.DB, row assistantSessionRow) (domain.AssistantSession, error) {
	count, err := row.rowsOnlyCount()
	if err != nil {
		return domain.AssistantSession{}, err
	}
	item := decodeAssistantSession(row)
	if count == nil {
		return item, nil
	}
	var rows []assistantMessageRow
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("session_id = ?", row.ID).Order("position").Find(&rows).Error; err != nil {
		return domain.AssistantSession{}, err
	}
	item.Messages, err = decodeAssistantMessageRange(rows, 0, *count)
	if err != nil {
		return domain.AssistantSession{}, err
	}
	deriveAssistantParticipants(&item, item.Messages)
	return item, nil
}

func decodeAssistantMessageRange(rows []assistantMessageRow, start, end int) ([]domain.AssistantMessage, error) {
	if start < 0 || end < start || len(rows) != end-start {
		return nil, errAssistantTranscript
	}
	messages := make([]domain.AssistantMessage, len(rows))
	for i, msg := range rows {
		digest := sha256.Sum256(msg.Payload)
		if msg.Position != start+i || !bytes.Equal(msg.Digest, digest[:]) || !validAssistantMessageJSON(msg.Payload) {
			return nil, errAssistantTranscript
		}
		if err := json.Unmarshal(msg.Payload, &messages[i]); err != nil {
			return nil, errAssistantTranscript
		}
	}
	return messages, nil
}

func validAssistantMessageJSON(raw []byte) bool {
	body := bytes.TrimSpace(raw)
	return len(body) > 0 && body[0] == '{'
}

// Compare one digest per position under the session lock. On MySQL a
// canonical transcript transfers no previous bodies. SQL-backfilled JSON may
// have different whitespace/key order; compare its decoded domain value too.
func assistantPrefixEqual(tx *gorm.DB, id string, count *int, previous, next []domain.AssistantMessage) (bool, error) {
	if count == nil {
		if len(previous) > len(next) {
			return false, nil
		}
		for i := range previous {
			a, err := json.Marshal(previous[i])
			if err != nil {
				return false, err
			}
			b, err := json.Marshal(next[i])
			if err != nil || !bytes.Equal(a, b) {
				return false, err
			}
		}
		return true, nil
	}
	if *count > len(next) {
		return false, nil
	}
	rows, err := lockedAssistantDigests(tx, id, *count)
	if err != nil {
		return false, err
	}
	// SQL backfills can normalize object order or whitespace. Recheck
	// only mismatches in bounded batches and retain their original bytes.
	var mismatches []int
	for i, row := range rows {
		data, err := json.Marshal(&next[i])
		if err != nil {
			return false, err
		}
		sum := sha256.Sum256(data)
		if !bytes.Equal(row.Digest, sum[:]) {
			mismatches = append(mismatches, i)
		}
	}
	for len(mismatches) > 0 {
		positions := mismatches[:min(len(mismatches), 100)]
		mismatches = mismatches[len(positions):]
		var batch []assistantMessageRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("session_id = ? AND position IN ?", id, positions).Order("position").Find(&batch).Error; err != nil {
			return false, err
		}
		if len(batch) != len(positions) {
			return false, errAssistantTranscript
		}
		for j, pos := range positions {
			body, err := decodeAssistantMessageRange(batch[j:j+1], pos, pos+1)
			if err != nil {
				return false, err
			}
			if ok, err := assistantPrefixEqual(tx, id, nil, body, next[pos:pos+1]); err != nil || !ok {
				return false, err
			}
		}
	}
	return true, nil
}

// Validate the source of truth under the session lock before any rows-only
// rewrite, including edits and truncations. The MySQL path returns no bodies.
func lockedAssistantDigests(tx *gorm.DB, id string, count int) ([]assistantMessageRow, error) {
	var rows []struct {
		Position                int
		Digest, Actual, Payload []byte
	}
	columns := "position, digest, payload"
	mysql := tx.Dialector.Name() == "mysql"
	if mysql {
		columns = "position, digest, UNHEX(SHA2(payload, 256)) AS actual"
	}
	locked := tx.Model(&assistantMessageRow{}).Clauses(clause.Locking{Strength: "UPDATE"}).Where("session_id = ?", id)
	if err := locked.Select(columns).Order("position").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) != count {
		return nil, errAssistantTranscript
	}
	digests := make([]assistantMessageRow, len(rows))
	for i, row := range rows {
		if !mysql {
			sum := sha256.Sum256(row.Payload)
			row.Actual = sum[:]
		}
		if row.Position != i || !bytes.Equal(row.Digest, row.Actual) {
			return nil, errAssistantTranscript
		}
		digests[i] = assistantMessageRow{Position: i, Digest: row.Digest}
	}
	return digests, nil
}
