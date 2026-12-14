package repo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"agentflow/internal/domain"
	"gorm.io/gorm/clause"
)

const assistantActivityChunkBytes = 128 << 10

type assistantActivityChunkRow struct {
	SessionID   string `gorm:"primaryKey;size:64"`
	TraceRef    string `gorm:"primaryKey;size:64"`
	ChunkNo     int    `gorm:"primaryKey;autoIncrement:false"`
	Payload     []byte `gorm:"type:longblob;not null"`
	DispatchIDs []byte `gorm:"type:json;not null"`
}

func (assistantActivityChunkRow) TableName() string { return "assistant_activity_chunks" }

// AssistantActivityMessage resolves the revision and inline preview without
// reading the rest of the conversation on every page request.
func (r *AssistantRepo) AssistantActivityMessage(ownerID int64, sessionID string, index int) (domain.AssistantMessage, bool) {
	if index < 0 {
		return domain.AssistantMessage{}, false
	}
	var row struct{ Message, Body, Digest []byte }
	path := fmt.Sprintf("$.messages[%d]", index)
	err := r.DB.Table("assistant_sessions s").Select("JSON_EXTRACT(s.payload, ?) AS message, m.payload AS body, m.digest AS digest", path).
		Joins("LEFT JOIN assistant_messages m ON m.session_id=s.id AND m.position=? AND JSON_EXTRACT(s.payload,'$._messageRowsV2')>?", index, index).
		Where("s.id = ? AND s.user_id = ?", sessionID, ownerID).Take(&row).Error
	if row.Body != nil {
		digest := sha256.Sum256(row.Body)
		if !bytes.Equal(digest[:], row.Digest) {
			return domain.AssistantMessage{}, false
		}
		row.Message = row.Body
	}
	var message *domain.AssistantMessage
	if err != nil || json.Unmarshal(row.Message, &message) != nil || message == nil {
		return domain.AssistantMessage{}, false
	}
	if message.Role != "assistant" {
		// A valid message index can now point to a user message after the
		// history changes. The empty trace has a different revision.
		return domain.AssistantMessage{Role: message.Role}, true
	}
	return *message, true
}

// Keep page boundaries between events. A single larger event is stored in its
// own page so inputs and reports do not lose their endings.
func splitAssistantActivity(events []domain.AssistantActivityEvent) ([]assistantActivityChunkRow, string, error) {
	dispatches := make(map[string]bool)
	for _, event := range events {
		if event.Parent != "" {
			dispatches[event.Parent] = true
		}
		if event.IsDispatch() && event.ID != "" {
			dispatches[event.ID] = true
		}
	}
	var chunks []assistantActivityChunkRow
	payload := []byte{'['}
	ids := make(map[string]bool)
	flush := func() {
		chunks = append(chunks, assistantActivityChunkRow{
			ChunkNo: len(chunks), Payload: append(payload, ']'), DispatchIDs: mustJSON(slices.Sorted(maps.Keys(ids))),
		})
		payload = []byte{'['}
		clear(ids)
	}
	for _, event := range events {
		data, err := json.Marshal(event)
		if err != nil {
			return nil, "", err
		}
		if len(payload) > 1 && len(payload)+len(data)+2 > assistantActivityChunkBytes {
			flush()
		}
		if len(payload) > 1 {
			payload = append(payload, ',')
		}
		payload = append(payload, data...)
		if event.Parent != "" {
			ids[event.Parent] = true
		}
		if dispatches[event.ID] && (event.Kind == "tool" || event.Kind == "toolDone") {
			ids[event.ID] = true
		}
	}
	flush()
	if len(chunks) == 1 && len(chunks[0].Payload) <= assistantActivityChunkBytes {
		return nil, "", nil
	}
	// Use the same revision hash as an equivalent legacy inline trace.
	hash := sha256.New()
	hash.Write([]byte{'['})
	for i, chunk := range chunks {
		if i > 0 {
			hash.Write([]byte{','})
		}
		hash.Write(chunk.Payload[1 : len(chunk.Payload)-1])
	}
	hash.Write([]byte{']'})
	return chunks, hex.EncodeToString(hash.Sum(nil)), nil
}

// Save the archive and its transcript reference in the same session write
// transaction. Earlier messages already refer to their own immutable pages.
func (r *AssistantRepo) saveAssistantActivity(next *domain.AssistantSession, old []domain.AssistantMessage, storedCount *int) error {
	previousCount := len(old)
	previous := assistantActivityRefs(old)
	if storedCount != nil {
		previousCount = *storedCount
		var refs []string
		if err := r.DB.Model(&assistantActivityChunkRow{}).Where("session_id = ?", next.ID).Distinct().Pluck("trace_ref", &refs).Error; err != nil {
			return err
		}
		for _, ref := range refs {
			previous[ref] = true
		}
	}
	// Most turns have no large activity. Avoid copying every historical
	// message solely to append a question or short reply.
	cloned := false
	for i := previousCount; i < len(next.Messages); i++ {
		message := &next.Messages[i]
		if message.Role != "assistant" || message.ActivityRef != "" || len(message.Activity) == 0 {
			continue
		}
		chunks, ref, err := splitAssistantActivity(message.Activity)
		if err != nil {
			return err
		}
		if len(chunks) == 0 {
			continue
		}
		if !cloned {
			next.Messages = slices.Clone(next.Messages)
			message = &next.Messages[i]
			cloned = true
		}
		for _, chunk := range chunks {
			chunk.SessionID, chunk.TraceRef = next.ID, ref
			if err := r.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&chunk).Error; err != nil {
				return err
			}
		}
		message.ActivityRef = ref
		recentTools := 0
		if message.Unfinished != "" {
			recentTools = domain.AssistantUnfinishedToolLimit
		}
		message.Activity = domain.CompactAssistantActivity(message.Activity, recentTools)
	}
	for ref := range assistantActivityRefs(next.Messages) {
		delete(previous, ref)
	}
	if len(previous) == 0 {
		return nil
	}
	return r.DB.Where("session_id = ? AND trace_ref IN ?", next.ID, slices.Collect(maps.Keys(previous))).Delete(&assistantActivityChunkRow{}).Error
}

func assistantActivityRefs(messages []domain.AssistantMessage) map[string]bool {
	refs := make(map[string]bool)
	for _, message := range messages {
		if message.ActivityRef != "" {
			refs[message.ActivityRef] = true
		}
	}
	return refs
}

// Copy the referenced pages of a branch prefix without reading their bodies.
// Conversation creation and replacement already lock the source and target.
func (r *AssistantRepo) copyAssistantActivity(sourceID string, target domain.AssistantSession) error {
	refs := assistantActivityRefs(target.Messages)
	if sourceID == target.ID || len(refs) == 0 {
		return nil
	}
	var existing []string
	if err := r.DB.Model(&assistantActivityChunkRow{}).Where("session_id = ? AND trace_ref IN ?", target.ID, slices.Collect(maps.Keys(refs))).Distinct().Pluck("trace_ref", &existing).Error; err != nil {
		return err
	}
	for _, ref := range existing {
		delete(refs, ref)
	}
	if len(refs) == 0 {
		return nil
	}
	return r.DB.Exec(`INSERT INTO assistant_activity_chunks (session_id, trace_ref, chunk_no, payload, dispatch_ids)
		SELECT ?, trace_ref, chunk_no, payload, dispatch_ids FROM assistant_activity_chunks WHERE session_id = ? AND trace_ref IN ?`,
		target.ID, sourceID, slices.Collect(maps.Keys(refs))).Error
}

// AssistantActivityPage reads one page of a trace already resolved from an
// authorized transcript. A dispatch lookup skips chunks without that ID.
func (r *AssistantRepo) AssistantActivityPage(sessionID, ref string, start int, dispatch string) (domain.AssistantActivityPage, error) {
	page := domain.AssistantActivityPage{Events: []domain.AssistantActivityEvent{}}
	query := r.DB.Model(&assistantActivityChunkRow{}).Where("session_id = ? AND trace_ref = ? AND chunk_no >= ?", sessionID, ref, start)
	if dispatch != "" {
		if r.DB.Dialector.Name() == "sqlite" {
			query = query.Where("EXISTS (SELECT 1 FROM json_each(dispatch_ids) WHERE value = ?)", dispatch)
		} else {
			query = query.Where("JSON_CONTAINS(dispatch_ids, JSON_QUOTE(?))", dispatch)
		}
	}
	var chunkNumbers []int
	if err := query.Order("chunk_no").Limit(2).Pluck("chunk_no", &chunkNumbers).Error; err != nil || len(chunkNumbers) == 0 {
		return page, err
	}
	var row assistantActivityChunkRow
	if err := r.DB.Select("payload").Where("session_id = ? AND trace_ref = ? AND chunk_no = ?", sessionID, ref, chunkNumbers[0]).Take(&row).Error; err != nil {
		return page, err
	}
	if err := json.Unmarshal(row.Payload, &page.Events); err != nil {
		return page, err
	}
	if dispatch != "" {
		page.Events = slices.DeleteFunc(page.Events, func(event domain.AssistantActivityEvent) bool {
			return !event.BelongsToDispatch(dispatch)
		})
	}
	if len(chunkNumbers) > 1 {
		page.Next = &chunkNumbers[1]
	}
	return page, nil
}
