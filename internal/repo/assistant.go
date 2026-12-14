package repo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrAssistantPersonalWorkspaceProject = errors.New("此会话已有个人工作区，请在项目中新建对话")
var ErrAssistantSessionNotFound = errors.New("会话不存在")
var ErrAssistantSessionTitleLocked = errors.New("共享流程运行会话不能重命名")

func assistantRecordID(id string) string {
	id = filepath.Base(strings.TrimSpace(id))
	if id == "" || id == "." || id == ".." {
		return ""
	}
	return id
}

// assistantJSONArgument turns arg, a JSON text literal or placeholder, into a
// JSON value for JSON_SET. MySQL's CAST(... AS JSON) is not understood by
// MariaDB, whose JSON functions parse a JSON text argument themselves;
// JSON_EXTRACT(arg, '$') is the form both servers accept.
func assistantJSONArgument(dialector, arg string) string {
	if dialector == "sqlite" {
		return "json(" + arg + ")"
	}
	return "JSON_EXTRACT(" + arg + ", '$')"
}

func (r *AssistantRepo) AssistantSession(userID int64, id string) (domain.AssistantSession, bool) {
	id = assistantRecordID(id)
	if userID <= 0 || id == "" {
		return domain.AssistantSession{}, false
	}
	var row assistantSessionRow
	if err := r.DB.Table("assistant_sessions").Where("id = ? AND user_id = ?", id, userID).Take(&row).Error; err != nil {
		return domain.AssistantSession{}, false
	}
	return r.readStoredAssistantSession(row)
}

func (r *AssistantRepo) ListAssistantSessions(userID int64) []domain.AssistantSession {
	if userID <= 0 {
		return []domain.AssistantSession{}
	}
	rows, err := r.findAssistantSessionSummaries("user_id = ?", userID)
	if err != nil {
		log.Printf("assistant session list failed user=%d: %v", userID, err)
		return []domain.AssistantSession{}
	}
	out := make([]domain.AssistantSession, 0, len(rows))
	for _, row := range rows {
		item := decodeAssistantSession(row)
		item.Messages = nil
		out = append(out, item)
	}
	return out
}

// Remove transcripts in SQL so list and permission checks never transfer or
// decode chat history. Retain all other metadata, including legacy fallbacks.
func (r *AssistantRepo) assistantSessionSummaries() *gorm.DB {
	summary := "json(" + r.assistantParticipantSummarySQL() + ")"
	if r.DB.Dialector.Name() != "sqlite" {
		summary = assistantJSONArgument(r.DB.Dialector.Name(), "("+r.assistantParticipantSummarySQL()+")")
	}
	return r.DB.Table("assistant_sessions").Select("id, user_id, project_id, title, model, source, task_id, created_at, updated_at, JSON_SET(JSON_REMOVE(payload, '$.messages'), '$.executionMessageCount', " + r.assistantExecutionMessageCountSQL() + ", '$.participantSummaryMessages', " + summary + ") AS payload")
}

func (r *AssistantRepo) assistantExecutionMessageCountSQL() string {
	if r.DB.Dialector.Name() == "sqlite" {
		return "COALESCE(JSON_EXTRACT(payload, '$._messageRowsV2'), JSON_ARRAY_LENGTH(payload, '$.messages'), 0)"
	}
	return "COALESCE(CAST(JSON_EXTRACT(payload, '$._messageRowsV2') AS UNSIGNED), JSON_LENGTH(payload, '$.messages'), 0)"
}

// noSummaryProjection is process-wide: production has a single datasource.
var noSummaryProjection atomic.Bool

// The legacy participant projection relies on newer JSON functions. If the
// database rejects it, keep the history list available with cached metadata.
// A syntax/function error means the server lacks JSON_TABLE (MySQL 5.7,
// TDSQL-C 5.7): remember it and stop sending the query, so every history list
// does not log the same failure.
// Rows are ordered in Go: MySQL 8 may run out of sort memory when filesorting
// rows that carry large JSON payloads.
func (r *AssistantRepo) findAssistantSessionSummaries(where string, args ...any) ([]assistantSessionRow, error) {
	var rows []assistantSessionRow
	if !noSummaryProjection.Load() {
		err := r.assistantSessionSummaries().Where(where, args...).Find(&rows).Error
		if err == nil {
			sortAssistantSessionRows(rows)
			r.backfillAssistantTitles(rows)
			return rows, nil
		}
		if summaryProjectionUnsupported(err) {
			if noSummaryProjection.CompareAndSwap(false, true) {
				log.Printf("assistant session summary projection unsupported by this database, using metadata fallback from now on: %v", err)
			}
		} else {
			log.Printf("assistant session summary projection failed, using metadata fallback: %v", err)
		}
	}
	var err error
	fallback := func() ([]assistantSessionRow, error) {
		var out []assistantSessionRow
		err := r.DB.Table("assistant_sessions").Select("id, user_id, project_id, title, model, source, task_id, created_at, updated_at, JSON_SET(JSON_REMOVE(payload, '$.messages'), '$.executionMessageCount', "+r.assistantExecutionMessageCountSQL()+") AS payload").Where(where, args...).Find(&out).Error
		sortAssistantSessionRows(out)
		return out, err
	}
	if rows, err = fallback(); err != nil {
		return rows, err
	}
	if r.backfillAssistantParticipants(rows) > 0 {
		if rows, err = fallback(); err != nil {
			return rows, err
		}
	}
	r.backfillAssistantTitles(rows)
	return rows, nil
}

// AssistantTitleFromMessages names a conversation after its first user message.
func AssistantTitleFromMessages(messages []domain.AssistantMessage) string {
	for _, m := range messages {
		if m.Role != "user" {
			continue
		}
		if title := []rune(strings.TrimSpace(m.Content)); len(title) > 0 {
			if len(title) > 36 {
				return string(title[:36]) + "…"
			}
			return string(title)
		}
	}
	return ""
}

// Project conversation replies once blanked their stored title, so the history
// list showed "新对话". Name those rows after their first user message, once.
// LOOP run sessions are always titled by their workflow and are left alone.
func (r *AssistantRepo) backfillAssistantTitles(rows []assistantSessionRow) {
	index := map[string]int{}
	var ids []string
	for i, row := range rows {
		if strings.TrimSpace(row.Title) == "" && !strings.HasPrefix(row.ID, "sop-") {
			index[row.ID] = i
			ids = append(ids, row.ID)
		}
	}
	for start := 0; start < len(ids); start += 50 {
		chunk := ids[start:min(start+50, len(ids))]
		titles, err := r.assistantMissingTitles(chunk)
		if err != nil {
			log.Printf("assistant title backfill read failed: %v", err)
			return
		}
		var cases []string
		var args []any
		var matched []string
		for _, id := range chunk {
			title, ok := titles[id]
			if !ok {
				continue
			}
			if title == "" {
				title = "新对话"
			}
			rows[index[id]].Title = title
			cases = append(cases, "WHEN ? THEN ?")
			args = append(args, id, title)
			matched = append(matched, id)
		}
		if len(matched) == 0 {
			continue
		}
		// Do not overwrite a simultaneous rename or issue an UPDATE for
		// every conversation on the first list of an old account.
		query := "UPDATE assistant_sessions SET title = CASE id " + strings.Join(cases, " ") + " ELSE title END WHERE id IN ? AND (title = '' OR title IS NULL)"
		if err := r.DB.Exec(query, append(args, matched)...).Error; err != nil {
			log.Printf("assistant title backfill write failed: %v", err)
		}
	}
}

// Most legacy conversations start with a user's prompt. Transfer only its
// leading characters. Unusual transcripts (system preambles, empty turns or
// long leading whitespace) keep the complete first-nonempty-prompt semantics.
func (r *AssistantRepo) assistantMissingTitles(ids []string) (map[string]string, error) {
	var rows []struct {
		ID, Title, Role, Content string
		Total                    int
	}
	columns := "id, " + r.sqlPayloadJSONText("title") + " AS title, " +
		r.sqlPayloadJSONText("messages[0].role") + " AS role, " +
		"SUBSTR(" + r.sqlPayloadJSONText("messages[0].content") + ", 1, 128) AS content, " +
		r.assistantExecutionMessageCountSQL() + " AS total"
	if err := r.DB.Table("assistant_sessions").Select(columns).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	titles := make(map[string]string, len(rows))
	var other []string
	for _, row := range rows {
		title := strings.TrimSpace(row.Title)
		if title == "" && row.Total > 0 {
			title = AssistantTitleFromMessages([]domain.AssistantMessage{{Role: row.Role, Content: row.Content}})
			if title == "" || (len([]rune(row.Content)) == 128 && len([]rune(title)) <= 36) {
				other = append(other, row.ID)
				continue
			}
		}
		titles[row.ID] = title
	}
	if len(other) > 0 {
		var full []assistantSessionRow
		if err := r.DB.Table("assistant_sessions").Where("id IN ?", other).Find(&full).Error; err != nil {
			return nil, err
		}
		for _, row := range full {
			item, ok := r.readStoredAssistantSession(row)
			if !ok {
				return nil, errAssistantTranscript
			}
			titles[row.ID] = AssistantTitleFromMessages(item.Messages)
		}
	}
	return titles, nil
}

func sortAssistantSessionRows(rows []assistantSessionRow) {
	at := func(row assistantSessionRow) time.Time {
		if row.Updated == nil {
			return time.Time{}
		}
		return *row.Updated
	}
	sort.SliceStable(rows, func(i, j int) bool { return at(rows[i]).After(at(rows[j])) })
}

// Persist the participant summary for rows written before it was cached, so
// later list requests need neither JSON_TABLE nor transcript transfer.
func (r *AssistantRepo) backfillAssistantParticipants(rows []assistantSessionRow) int {
	var ids []string
	for _, row := range rows {
		var meta struct {
			Version int `json:"participantsVersion"`
		}
		if json.Unmarshal(row.Payload, &meta) == nil && meta.Version != 1 {
			ids = append(ids, row.ID)
		}
	}
	jsonArg := assistantJSONArgument(r.DB.Dialector.Name(), "?")
	updated := 0
	for start := 0; start < len(ids); start += 50 {
		end := min(start+50, len(ids))
		var full []assistantSessionRow
		if err := r.DB.Table("assistant_sessions").Where("id IN ?", ids[start:end]).Find(&full).Error; err != nil {
			log.Printf("assistant participant backfill read failed: %v", err)
			return updated
		}
		for _, row := range full {
			item, ok := r.readStoredAssistantSession(row)
			if !ok {
				continue
			}
			unknown := "false"
			if item.UnknownParticipants {
				unknown = "true"
			}
			res := r.DB.Exec("UPDATE assistant_sessions SET payload = JSON_SET(payload, '$.participants', "+jsonArg+", '$.participantsVersion', 1, '$.unknownParticipants', "+jsonArg+") WHERE id = ? AND updated_at = ?",
				string(mustJSON(item.Participants)), unknown, row.ID, row.Updated)
			if res.Error != nil {
				log.Printf("assistant participant backfill write failed id=%s: %v", row.ID, res.Error)
				continue
			}
			updated += int(res.RowsAffected)
		}
	}
	return updated
}

// SetAssistantSessionMedia writes back legacy attachments discovered when a
// complete transcript is opened. Preserve concurrent edits and running turns.
func (r *AssistantRepo) SetAssistantSessionMedia(userID int64, id string, expected time.Time, messages []domain.AssistantMessage) (bool, error) {
	updated := time.Now().UTC().Truncate(time.Millisecond)
	if !updated.After(expected) {
		updated = expected.Add(time.Millisecond)
	}
	arg := assistantJSONArgument(r.DB.Dialector.Name(), "?")
	if messages == nil {
		messages = []domain.AssistantMessage{}
	}
	var changed bool
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var row assistantSessionRow
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select(assistantSessionMetadataColumns).Where("id = ? AND user_id = ? AND updated_at = ?", id, userID, expected).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		count, err := row.rowsOnlyCount()
		if err != nil {
			return err
		}
		payload := gorm.Expr("JSON_SET(payload, '$._messageRowsV2', ?, '$.updatedAt', ?)", len(messages), updated.Format(time.RFC3339Nano))
		if count == nil {
			body, err := json.Marshal(messages)
			if err != nil {
				return err
			}
			payload = gorm.Expr("JSON_SET(payload, '$.messages', "+arg+", '$._messageRowsV1', ?, '$.updatedAt', ?)", string(body), len(messages), updated.Format(time.RFC3339Nano))
		}
		result := tx.Model(&assistantSessionRow{}).
			Where("id = ? AND user_id = ? AND updated_at = ?", id, userID, expected).
			Where("NOT EXISTS (SELECT 1 FROM assistant_generations WHERE session_id = ? AND status = 'running')", id).
			UpdateColumns(map[string]any{
				"payload":    payload,
				"updated_at": updated,
			})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		changed = true
		return syncAssistantMessages(tx, id, messages, count)
	})
	return changed && err == nil, err
}

func (r *AssistantRepo) PutAssistantSession(userID int64, v domain.AssistantSession) error {
	return r.retryAssistantDeadlock(func() error {
		return r.DB.Transaction(func(tx *gorm.DB) error {
			scoped := *r
			base := *r.deps
			base.DB = tx
			scoped.deps = &base
			return scoped.putAssistantSession(userID, v)
		})
	})
}

// retryAssistantDeadlock runs a transaction that locks a possibly missing
// session row. Locking two missing IDs can deadlock their shared InnoDB index
// gap. MySQL has rolled back the entire victim transaction, so retry only that
// explicit error; unknown commit/connection failures are not replayed.
func (r *AssistantRepo) retryAssistantDeadlock(transaction func() error) error {
	var err error
	for attempt := 0; attempt < 6; attempt++ {
		err = transaction()
		var sqlErr *mysqldriver.MySQLError
		if !errors.As(err, &sqlErr) || sqlErr.Number != 1213 || attempt == 5 {
			return err
		}
		select {
		case <-r.DB.Statement.Context.Done():
			return r.DB.Statement.Context.Err()
		case <-time.After(time.Duration(1<<attempt) * 5 * time.Millisecond):
		}
	}
	return err
}

// SetAssistantSessionGeneratedTitle replaces a new session's prompt title
// with a model summary. A user rename, a fork, or an earlier summary wins.
func (r *AssistantRepo) SetAssistantSessionGeneratedTitle(userID int64, id, title string) error {
	title = strings.TrimSpace(title)
	id = assistantRecordID(id)
	if userID <= 0 || id == "" {
		return errors.New("assistant session id is required")
	}
	if runes := []rune(title); len(runes) == 0 || len(runes) > 36 {
		return errors.New("assistant title is invalid")
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row assistantSessionRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select(assistantSessionMetadataColumns).Where("id = ?", id).Take(&row).Error; err != nil {
			return err
		}
		if row.UserID != userID {
			return errors.New("assistant session belongs to another user")
		}
		item := decodeAssistantSession(row)
		if item.TitleEdited || item.TitleGenerated || item.ParentSessionID != "" {
			return nil
		}
		// A title change never changes the transcript revision or message rows.
		source := item.Source
		if source == "" {
			source = inferredAssistantSessionSource(item)
		}
		generated := assistantJSONArgument(tx.Dialector.Name(), "'true'")
		return tx.Model(&row).UpdateColumns(map[string]any{
			"title":   title,
			"source":  source,
			"payload": gorm.Expr("JSON_SET(payload, '$.title', ?, '$.source', ?, '$.titleGenerated', "+generated+")", title, source),
		}).Error
	})
}

// SetAssistantSessionTitle shares the session lock with generation writes.
// updated_at still tracks the transcript.
func (r *AssistantRepo) SetAssistantSessionTitle(userID int64, id, projectID, title string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row assistantSessionRow
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select(assistantSessionMetadataColumns).
			Where("id = ? AND user_id = ?", assistantRecordID(id), userID).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrAssistantSessionNotFound
		}
		if err != nil {
			return err
		}
		session := decodeAssistantSession(row)
		if session.Shared {
			return ErrAssistantSessionTitleLocked
		}
		if session.ProjectID != projectID {
			return ErrAssistantSessionProjectChanged
		}
		edited := assistantJSONArgument(tx.Dialector.Name(), "'true'")
		payload := "JSON_SET(JSON_REMOVE(payload, '$.titleGenerated'), '$.title', ?, '$.titleEdited', " + edited + ")"
		updates := map[string]any{
			"title":   title,
			"payload": gorm.Expr(payload, title),
		}
		// Legacy scheduled conversations identify their source by the old title.
		if session.Source == "" {
			source := inferredAssistantSessionSource(session)
			updates["source"] = source
			updates["payload"] = gorm.Expr("JSON_SET("+payload+", '$.source', ?)", title, source)
		}
		return tx.Model(&row).UpdateColumns(updates).Error
	})
}

func (r *AssistantRepo) putAssistantSession(userID int64, v domain.AssistantSession) error {
	return r.saveAssistantSession(userID, v, false, nil)
}

// Generation writes must prove that the incoming history starts with the
// exact stored transcript before appending. Keep that check under the lock.
func (r *AssistantRepo) saveAssistantSession(userID int64, v domain.AssistantSession, appendOnly bool, admission *domain.AssistantGeneration) error {
	if userID <= 0 {
		return errors.New("assistant session user is required")
	}
	v.ID = assistantRecordID(v.ID)
	if v.ID == "" {
		return errors.New("assistant session id is required")
	}
	var prior assistantSessionRow
	err := r.DB.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", v.ID).Take(&prior).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	exists := err == nil
	var old domain.AssistantSession
	if exists && prior.UserID != userID {
		return errors.New("assistant session belongs to another user")
	}
	if exists {
		old = decodeAssistantSession(prior)
		if old.ProjectID == "" && strings.TrimSpace(v.ProjectID) != "" && (old.WorkspaceRunID != "" || len(old.OwnWorkspaceRunIDs) != 0) {
			return ErrAssistantPersonalWorkspaceProject
		}
		target := old.Execution()
		if old.ExecutionLocked() && v.ExecutionTarget != nil && *v.ExecutionTarget != target {
			return ErrAssistantExecutionLocked
		}
		if old.ExecutionLocked() || v.ExecutionTarget == nil {
			v.ExecutionTarget = &target
		}
		v.ExecutionTargetLocked = old.ExecutionLocked() || v.ExecutionTargetLocked
		v.RuntimeMode = old.Mode()
	} else {
		if v.ExecutionTarget == nil {
			v.ExecutionTarget = &domain.AssistantExecutionTarget{Pool: domain.ExecutionModeCloud}
		}
		v.RuntimeMode = domain.AssistantModePlatform
	}

	if admission != nil && v.IssueID != old.IssueID {
		return fmt.Errorf("关联需求已更新，请重新发送")
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	if exists && !old.CreatedAt.IsZero() {
		v.CreatedAt = old.CreatedAt
		if !now.After(old.UpdatedAt) {
			now = old.UpdatedAt.Add(time.Millisecond)
		}
		// Shared project replies are written without a title; keep the
		// one set when the conversation started instead of blanking it.
		if (old.TitleEdited && !v.TitleEdited) || strings.TrimSpace(v.Title) == "" {
			v.Title = old.Title
		}
		// A background summary is not a user rename. Later saves that still
		// carry the original prompt must not put that prompt back.
		if old.TitleGenerated && !v.TitleGenerated && !v.TitleEdited {
			v.Title = old.Title
		}
		v.TitleEdited = old.TitleEdited || v.TitleEdited
		if v.TitleEdited {
			v.TitleGenerated = false
		} else {
			v.TitleGenerated = old.TitleGenerated || v.TitleGenerated
		}
		v.HistoryRevision = old.HistoryRevision
		v.ParentSessionID = old.ParentSessionID
		v.RootSessionID = old.RootSessionID
		v.ForkMessageIndex = old.ForkMessageIndex
		v.RunNodeReview = old.RunNodeReview
		if old.ParentSessionID != "" && !v.TitleEdited {
			v.Title = old.Title
		}
		v.IssueID = old.IssueID
		v.Archived = old.Archived
		v.Shared = old.Shared
		// Environment preferences are changed only by the dedicated, locked setter.
		v.KnowledgeRestricted = old.KnowledgeRestricted || len(old.KnowledgeRefs) > 0
		v.KnowledgeRefs = old.KnowledgeRefs
		v.SandboxProfileID = old.SandboxProfileID
		v.ProjectCredentialObservations = mergeAssistantCredentialObservations(old, v)
		v.ProjectCredentialIDs = old.ProjectCredentialIDs
		if v.WorkspaceRunID == "" {
			v.WorkspaceRunID = old.WorkspaceRunID
		}
		v.OwnWorkspaceRunIDs = old.OwnWorkspaceRunIDs
		if v.Source == "" {
			v.Source = old.Source
			if v.Source == "" {
				v.Source = inferredAssistantSessionSource(old)
			}
		}
		if v.TaskID == "" {
			v.TaskID = old.TaskID
		}
		if v.WorkflowID == "" {
			v.WorkflowID = old.WorkflowID
		}
		if old.Shared {
			v.RunID = old.RunID
			v.ProjectID = old.ProjectID
			// The first generated title may replace a shared LOOP label.
			// Every other write keeps the title already stored.
			if !(v.TitleGenerated && !old.TitleGenerated && !old.TitleEdited) {
				v.Title = old.Title
			}
		}
	} else {
		v.OwnWorkspaceRunIDs = nil
		v.RunNodeReview = nil
		if v.CreatedAt.IsZero() {
			v.CreatedAt = now
		}
	}
	if v.UpdatedAt.IsZero() {
		v.UpdatedAt = now
	}
	if v.Source == "" {
		if v.Shared && v.RunID != "" {
			v.Source = domain.AssistantSourceSOP
		} else {
			v.Source = domain.AssistantSourceChat
		}
	}
	// Admission receipts are server-owned and survive later transcript writes.
	v.RecentClientRequestIDs = old.RecentClientRequestIDs
	if admission != nil && admission.ClientRequestID != "" {
		const maxReceipts = 32
		receipts := v.RecentClientRequestIDs
		if len(receipts) >= maxReceipts {
			receipts = receipts[len(receipts)-maxReceipts+1:]
		}
		v.RecentClientRequestIDs = append(receipts, admission.ClientRequestID)
	}
	v.UserID = userID
	// The latest reply and its read state are projections for the history
	// list, recomputed on every listing; a saved transcript never stores them.
	v.GenerationID, v.Unread = "", false
	v.ExecutionTargetLocked = v.ExecutionLocked()
	deriveAssistantParticipants(&v, v.Messages)
	count, err := prior.rowsOnlyCount()
	if err != nil {
		return err
	}
	if appendOnly {
		ok, err := assistantPrefixEqual(r.DB, prior.ID, count, old.Messages, v.Messages)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("会话已更新，请重新打开后发送")
		}
	}
	if err := r.saveAssistantActivity(&v, old.Messages, count); err != nil {
		return err
	}
	var payload []byte
	if count != nil || !exists && newAssistantRowsOnly() {
		payload, err = encodeAssistantHeader(v, len(v.Messages))
	} else {
		payload, err = encodeAssistantSession(v)
	}
	if err != nil {
		return err
	}
	if err := upsert(r.DB, "assistant_sessions", map[string]any{
		"id":         v.ID,
		"user_id":    userID,
		"project_id": strings.TrimSpace(v.ProjectID),
		"title":      strings.TrimSpace(v.Title),
		"model":      strings.TrimSpace(v.Model),
		"source":     strings.TrimSpace(v.Source),
		"task_id":    strings.TrimSpace(v.TaskID),
		"payload":    payload,
		"created_at": timePtr(v.CreatedAt),
		"updated_at": timePtr(v.UpdatedAt),
	}); err != nil {
		return err
	}
	if appendOnly && count != nil {
		return writeAssistantMessages(r.DB, v.ID, v.Messages, *count, nil)
	}
	return syncAssistantMessages(r.DB, v.ID, v.Messages, count)
}

func (r *AssistantRepo) SetAssistantSessionArchived(userID int64, id string, archived bool) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row assistantSessionRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", assistantRecordID(id), userID).Take(&row).Error; err != nil {
			return fmt.Errorf("会话不存在")
		}
		item := decodeAssistantSession(row)
		item.Archived = archived
		return updateAssistantPayload(tx, row, item, false)
	})
}

// SetAssistantSessionWorkspaceRun binds the workspace Main Bot chose for an
// ordinary conversation, recording it among the conversation's own when the
// conversation opened it. Like archiving it leaves updated_at alone, so a
// generation that is still writing this session does not see a conflict.
// projectID is checked under the lock to keep a workspace in its own scope.
func (r *AssistantRepo) SetAssistantSessionWorkspaceRun(userID int64, id, projectID, runID string, own bool) error {
	return r.updateAssistantSessionWorkspace(userID, id, projectID, func(item *domain.AssistantSession) {
		item.WorkspaceRunID = strings.TrimSpace(runID)
		if own && item.WorkspaceRunID != "" && !slices.Contains(item.OwnWorkspaceRunIDs, item.WorkspaceRunID) {
			item.OwnWorkspaceRunIDs = append(item.OwnWorkspaceRunIDs, item.WorkspaceRunID)
		}
	})
}

// RollbackAssistantSessionWorkspaceRun restores the previous binding if the
// failed workspace is still active, and removes it from history if it was
// created by this failed attempt. The two changes share one session lock.
func (r *AssistantRepo) RollbackAssistantSessionWorkspaceRun(userID int64, id, projectID, failedRunID, previousRunID string, discardFailedRun bool) (string, error) {
	var activeRunID string
	err := r.updateAssistantSessionWorkspace(userID, id, projectID, func(item *domain.AssistantSession) {
		if item.WorkspaceRunID == failedRunID {
			item.WorkspaceRunID = previousRunID
		}
		if discardFailedRun {
			item.OwnWorkspaceRunIDs = slices.DeleteFunc(item.OwnWorkspaceRunIDs, func(runID string) bool {
				return runID == failedRunID
			})
		}
		activeRunID = item.WorkspaceRunID
	})
	return activeRunID, err
}

func (r *AssistantRepo) updateAssistantSessionWorkspace(userID int64, id, projectID string, update func(*domain.AssistantSession)) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row assistantSessionRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", assistantRecordID(id), userID).Take(&row).Error; err != nil {
			return fmt.Errorf("会话不存在")
		}
		item := decodeAssistantSession(row)
		if item.ProjectID != projectID {
			return ErrAssistantSessionProjectChanged
		}
		if item.RunID != "" {
			return fmt.Errorf("任务会话直接使用任务工作区")
		}
		update(&item)
		return updateAssistantPayload(tx, row, item, false)
	})
}

func (r *AssistantRepo) DeleteAssistantSession(userID int64, id string) error {
	id = assistantRecordID(id)
	if userID <= 0 || id == "" {
		return fmt.Errorf("assistant session not found")
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var job assistantGenerationRow
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("session_id = ? AND user_id = ?", id, userID).Take(&job).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil && job.Status == "running" {
			return fmt.Errorf("请先停止生成再删除会话")
		}
		res := tx.Table("assistant_sessions").Where("id = ? AND user_id = ?", id, userID).Delete(nil)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("assistant session not found")
		}
		if err := tx.Where("session_id = ?", id).Delete(&assistantMessageRow{}).Error; err != nil {
			return err
		}
		if err := tx.Where("session_id = ?", id).Delete(&assistantSessionReadRow{}).Error; err != nil {
			return err
		}
		if err := tx.Where("session_id = ?", id).Delete(&assistantActivityChunkRow{}).Error; err != nil {
			return err
		}
		if err := tx.Where("session_id = ? AND user_id = ?", id, userID).Delete(&assistantDiagnosticsRow{}).Error; err != nil {
			return err
		}
		return tx.Where("session_id = ? AND user_id = ?", id, userID).Delete(&assistantGenerationRow{}).Error
	})
}

func (r *AssistantRepo) AssistantTask(userID int64, id string) (domain.AssistantTask, bool) {
	id = assistantRecordID(id)
	if userID <= 0 || id == "" {
		return domain.AssistantTask{}, false
	}
	var row assistantTaskRow
	if err := r.DB.Table("assistant_tasks").Where("id = ? AND user_id = ?", id, userID).Take(&row).Error; err != nil {
		return domain.AssistantTask{}, false
	}
	return decodeAssistantTask(row), true
}

func (r *AssistantRepo) ListAssistantTasks(userID int64) []domain.AssistantTask {
	if userID <= 0 {
		return []domain.AssistantTask{}
	}
	var rows []assistantTaskRow
	if err := r.DB.Table("assistant_tasks").Where("user_id = ?", userID).Find(&rows).Error; err != nil {
		return []domain.AssistantTask{}
	}
	out := make([]domain.AssistantTask, 0, len(rows))
	for _, row := range rows {
		out = append(out, decodeAssistantTask(row))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

func (r *AssistantRepo) EnabledAssistantTasks() []domain.AssistantTask {
	var rows []assistantTaskRow
	if err := r.DB.Table("assistant_tasks").Where("enabled = ?", 1).Find(&rows).Error; err != nil {
		return []domain.AssistantTask{}
	}
	out := make([]domain.AssistantTask, 0, len(rows))
	for _, row := range rows {
		out = append(out, decodeAssistantTask(row))
	}
	return out
}

func (r *AssistantRepo) PutAssistantTask(userID int64, v domain.AssistantTask) error {
	if userID <= 0 {
		return errors.New("assistant task user is required")
	}
	v.ID = assistantRecordID(v.ID)
	if v.ID == "" {
		return errors.New("assistant task id is required")
	}
	if existing, ok := r.taskByID(v.ID); ok && existing.UserID != userID {
		return errors.New("assistant task belongs to another user")
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row assistantTaskRow
		var prior domain.AssistantTask
		err := r.locking(tx).Where("id = ?", v.ID).First(&row).Error
		if err == nil {
			prior = decodeAssistantTask(row)
			if prior.UserID != userID {
				return errors.New("assistant task belongs to another user")
			}
		} else if err != gorm.ErrRecordNotFound {
			return err
		}
		if !(prior.LastStatus == "running" && v.LastStatus != "running") {
			if err := r.notifications.validateNotificationBindings(tx, v.ProjectID, v.Notifications, true); err != nil {
				return err
			}
		}
		v = stampAssistantTask(v, prior, userID, time.Now().UTC())
		enabled := 0
		if v.Enabled {
			enabled = 1
		}
		if err := upsert(tx, "assistant_tasks", map[string]any{
			"id":           v.ID,
			"user_id":      userID,
			"project_id":   strings.TrimSpace(v.ProjectID),
			"name":         strings.TrimSpace(v.Name),
			"enabled":      enabled,
			"interval_sec": v.IntervalSec,
			"last_run_at":  timePtr(v.LastRunAt),
			"payload":      mustJSON(v),
			"created_at":   timePtr(v.CreatedAt),
			"updated_at":   timePtr(v.UpdatedAt),
		}); err != nil {
			return err
		}
		if trigger, result, ok := assistantTaskCompletion(prior, v); ok {
			return r.notifications.enqueueTaskNotifications(tx, "assistant_task", v.ID, v.ProjectID, v.Name, trigger, v.LastRunAt, prior.NotificationSnapshot, result, v.LastError, locale.Language(v.Language))
		}
		return nil
	})
}

// stampAssistantTask fills the server-owned fields of a task about to be
// written: creation time is inherited from the stored row (or defaulted to
// now), the notification snapshot is carried over and refreshed whenever a
// new run starts, the update time defaults to now and the owner is pinned.
func stampAssistantTask(v, prior domain.AssistantTask, userID int64, now time.Time) domain.AssistantTask {
	if prior.ID != "" {
		v.CreatedAt = prior.CreatedAt
	} else if v.CreatedAt.IsZero() {
		v.CreatedAt = now
	}
	v.NotificationSnapshot = domain.CloneNotificationBindings(prior.NotificationSnapshot)
	if v.LastStatus == "running" && (prior.LastStatus != "running" || prior.LastRunAt.UnixMilli() != v.LastRunAt.UnixMilli()) {
		v.NotificationSnapshot = domain.CloneNotificationBindings(v.Notifications)
	}
	if v.UpdatedAt.IsZero() {
		v.UpdatedAt = now
	}
	v.UserID = userID
	return v
}

// assistantTaskCompletion reports whether writing v over prior finishes a
// running task, returning the notification trigger and the result text.
func assistantTaskCompletion(prior, v domain.AssistantTask) (trigger, result string, ok bool) {
	trigger = map[string]string{"ok": "succeeded", "error": "failed"}[v.LastStatus]
	if prior.ID == "" || prior.LastStatus != "running" || trigger == "" || v.LastRunAt.IsZero() {
		return "", "", false
	}
	result = v.NotificationResult
	if result == "" {
		result = v.LastMessage
	}
	return trigger, result, true
}

func (r *AssistantRepo) DeleteAssistantTask(userID int64, id string) error {
	id = assistantRecordID(id)
	if userID <= 0 || id == "" {
		return fmt.Errorf("assistant task not found")
	}
	res := r.DB.Table("assistant_tasks").Where("id = ? AND user_id = ?", id, userID).Delete(nil)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("assistant task not found")
	}
	return nil
}

func (r *AssistantRepo) taskByID(id string) (domain.AssistantTask, bool) {
	var row assistantTaskRow
	if err := r.DB.Table("assistant_tasks").Where("id = ?", id).Take(&row).Error; err != nil {
		return domain.AssistantTask{}, false
	}
	return decodeAssistantTask(row), true
}

type assistantSessionPayload struct {
	domain.AssistantSession
	// Private to persistence. Older binaries drop this marker when they
	// replace a transcript, so stale split rows cannot mask a legacy write.
	MessageRows            *int                                                    `json:"_messageRowsV1,omitempty"`
	RowCount               *int                                                    `json:"_messageRowsV2,omitempty"`
	ExecutionMessageCount  int                                                     `json:"executionMessageCount,omitempty"`
	CredentialObservations map[string]domain.AssistantProjectCredentialObservation `json:"projectCredentialObservations,omitempty"`
}

func encodeAssistantSession(item domain.AssistantSession) ([]byte, error) {
	count := len(item.Messages)
	return json.Marshal(assistantSessionPayload{AssistantSession: item, MessageRows: &count, CredentialObservations: item.ProjectCredentialObservations})
}

func decodeAssistantSession(row assistantSessionRow) domain.AssistantSession {
	var payload assistantSessionPayload
	_ = json.Unmarshal(row.Payload, &payload)
	item := payload.AssistantSession
	item.ProjectCredentialObservations = payload.CredentialObservations
	if payload.RowCount != nil {
		payload.ExecutionMessageCount = *payload.RowCount
	}
	return applySessionRow(item, row, payload.ExecutionMessageCount, true)
}

// AssistantSessionRecent returns the conversation with only its last limit
// messages decoded. total is the stored transcript length. Callers use it to
// paint a long conversation before the rest of the transcript is read.
func (r *AssistantRepo) AssistantSessionRecent(userID int64, id string, limit int) (domain.AssistantSession, int, bool) {
	id = assistantRecordID(id)
	if userID <= 0 || id == "" {
		return domain.AssistantSession{}, 0, false
	}
	limit = max(0, limit)
	if item, total, ok := r.readAssistantMessageTail(userID, id, limit); ok {
		return item, total, true
	}
	var row assistantSessionRow
	if err := r.DB.Table("assistant_sessions").Where("id = ? AND user_id = ?", id, userID).Take(&row).Error; err != nil {
		return domain.AssistantSession{}, 0, false
	}
	if count, err := row.rowsOnlyCount(); err != nil || count != nil {
		return domain.AssistantSession{}, 0, false
	}
	item, total, err := decodeAssistantSessionTail(row, limit)
	if err != nil {
		full := decodeAssistantSession(row)
		return full, len(full.Messages), true
	}
	return item, total, true
}

// decodeAssistantSessionTail keeps session metadata but decodes only the last
// limit messages, so opening a long transcript does not build every turn.
func decodeAssistantSessionTail(row assistantSessionRow, limit int) (domain.AssistantSession, int, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(row.Payload, &fields); err != nil {
		return domain.AssistantSession{}, 0, err
	}
	messagesRaw := fields["messages"]
	delete(fields, "messages")
	meta, err := json.Marshal(fields)
	if err != nil {
		return domain.AssistantSession{}, 0, err
	}
	var payload assistantSessionPayload
	if err := json.Unmarshal(meta, &payload); err != nil {
		return domain.AssistantSession{}, 0, err
	}
	rawTail, total, err := tailJSONArray(messagesRaw, limit)
	if err != nil {
		return domain.AssistantSession{}, 0, err
	}
	messages := make([]domain.AssistantMessage, 0, len(rawTail))
	for _, raw := range rawTail {
		var message domain.AssistantMessage
		if err := json.Unmarshal(raw, &message); err != nil {
			return domain.AssistantSession{}, 0, err
		}
		messages = append(messages, message)
	}
	item := payload.AssistantSession
	item.Messages = messages
	item.ProjectCredentialObservations = payload.CredentialObservations
	// A cached participant list already covers turns outside this tail.
	return applySessionRow(item, row, total, item.ParticipantsVersion != 1), total, nil
}

func tailJSONArray(raw json.RawMessage, limit int) ([]json.RawMessage, int, error) {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, 0, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, 0, err
	}
	if tok != json.Delim('[') {
		return nil, 0, fmt.Errorf("messages are not an array")
	}
	var ring []json.RawMessage
	total := 0
	for dec.More() {
		var item json.RawMessage
		if err := dec.Decode(&item); err != nil {
			return nil, total, err
		}
		total++
		if limit <= 0 {
			continue
		}
		if len(ring) < limit {
			ring = append(ring, item)
			continue
		}
		copy(ring, ring[1:])
		ring[limit-1] = item
	}
	return ring, total, nil
}

func applySessionRow(item domain.AssistantSession, row assistantSessionRow, executionCount int, deriveParticipants bool) domain.AssistantSession {
	item.ExecutionTargetLocked = item.ExecutionLocked() || executionCount > 0
	item.ID = row.ID
	item.UserID = row.UserID
	if item.ExecutionTarget == nil {
		item.ExecutionTarget = &domain.AssistantExecutionTarget{Pool: domain.ExecutionModeCloud}
	}
	if item.RuntimeMode == "" {
		item.RuntimeMode = domain.AssistantModePlatform
	}
	if item.ProjectID == "" {
		item.ProjectID = row.ProjectID
	}
	if item.Title == "" {
		item.Title = row.Title
	}
	if item.Model == "" {
		item.Model = row.Model
	}
	if item.Source == "" {
		item.Source = row.Source
	}
	if item.TaskID == "" {
		item.TaskID = row.TaskID
	}
	if item.CreatedAt.IsZero() && row.Created != nil {
		item.CreatedAt = row.Created.UTC()
	}
	if row.Updated != nil {
		item.UpdatedAt = row.Updated.UTC()
	}
	if deriveParticipants && item.Messages != nil {
		deriveAssistantParticipants(&item, item.Messages)
	} else if deriveParticipants && item.ParticipantsVersion != 1 {
		var summary struct {
			Messages []domain.AssistantMessage `json:"participantSummaryMessages"`
		}
		_ = json.Unmarshal(row.Payload, &summary)
		deriveAssistantParticipants(&item, summary.Messages)
	}
	return item
}

func decodeAssistantTask(row assistantTaskRow) domain.AssistantTask {
	var item domain.AssistantTask
	_ = json.Unmarshal(row.Payload, &item)
	item.ID = row.ID
	item.UserID = row.UserID
	if item.ProjectID == "" {
		item.ProjectID = row.ProjectID
	}
	if item.Name == "" {
		item.Name = row.Name
	}
	if item.IntervalSec == 0 {
		item.IntervalSec = row.IntervalSec
	}
	item.Enabled = row.Enabled == 1
	if item.LastRunAt.IsZero() && row.LastRunAt != nil {
		item.LastRunAt = row.LastRunAt.UTC()
	}
	if item.CreatedAt.IsZero() && row.Created != nil {
		item.CreatedAt = row.Created.UTC()
	}
	if row.Updated != nil {
		item.UpdatedAt = row.Updated.UTC()
	}
	return item
}

func (r *AssistantRepo) AssistantTaskExists(projectID, id string) bool {
	var count int64
	return r.DB.Model(&assistantTaskRow{}).Where("id = ? AND project_id = ?", id, projectID).Count(&count).Error == nil && count > 0
}

func (r *AssistantRepo) SetAssistantSessionKnowledge(userID int64, id string, refs []domain.KnowledgeRef) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row assistantSessionRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", assistantRecordID(id), userID).Take(&row).Error; err != nil {
			return fmt.Errorf("会话不存在")
		}
		item := decodeAssistantSession(row)
		item.KnowledgeRestricted = item.KnowledgeRestricted || len(item.KnowledgeRefs) > 0 || len(refs) > 0
		item.KnowledgeRefs = refs
		return updateAssistantPayload(tx, row, item, false)
	})
}
