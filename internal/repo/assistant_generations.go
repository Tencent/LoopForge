package repo

import (
	"agentflow/internal/domain"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type assistantGenerationRow struct {
	SessionID       string `gorm:"primaryKey;size:64"`
	UserID          int64  `gorm:"index"`
	GenerationID    string `gorm:"size:64"`
	Status          string `gorm:"size:24"`
	CancelRequested bool
	Payload         []byte `gorm:"type:json"`
	UpdatedAt       time.Time
	// FinishedAt is set when a turn ends through a checkpoint and cleared when
	// the next turn starts. Rows that ended before the column existed keep
	// NULL, which is how read tracking leaves older history unmarked.
	FinishedAt *time.Time
	// WorkspaceRunID and WorkspaceLease name the foreground workspace lease
	// this turn holds. Only that exact token is released when the turn is
	// reaped; a lease another turn took in the meantime never matches.
	WorkspaceRunID string `gorm:"size:64"`
	WorkspaceLease string `gorm:"size:64"`
}

// Keep private control state alongside the public generation snapshot.
type assistantGenerationPayload struct {
	domain.AssistantGeneration
	NativeApprovals []assistantNativeApprovalState `json:"nativeApprovals,omitempty"`
	SteeringClosed  bool                           `json:"steeringClosed,omitempty"`
}

// assistantHeartbeatTimeout is how long a running turn may go without a
// durable heartbeat before a reader that does not own it declares it dead.
const assistantHeartbeatTimeout = 45 * time.Second

var errAssistantGenerationEnded = errors.New("生成已结束或不存在")

// AssistantGenerationLease is the workspace lease a reaped turn held.
type AssistantGenerationLease struct {
	RunID string
	Token string
}

func (assistantGenerationRow) TableName() string { return "assistant_generations" }

func generationPayload(row assistantGenerationRow) assistantGenerationPayload {
	var payload assistantGenerationPayload
	_ = json.Unmarshal(row.Payload, &payload)
	return payload
}

func decodeGeneration(row assistantGenerationRow) domain.AssistantGeneration {
	var g domain.AssistantGeneration
	_ = json.Unmarshal(row.Payload, &g)
	g.UserID = row.UserID
	g.Status = row.Status
	g.CancelRequested = row.CancelRequested
	g.UpdatedAt = row.UpdatedAt
	return g
}

// PeekAssistantGeneration reads the latest turn without declaring it dead.
// The owner of a live turn must use this. AssistantGeneration also reaps a
// turn whose heartbeat is older than 45 seconds, which is only safe once the
// owning process is gone: a slow commit stores an old updated_at and the next
// read would otherwise cancel a CLI that is still working.
func (r *AssistantRepo) PeekAssistantGeneration(userID int64, sessionID string) (domain.AssistantGeneration, bool) {
	row, ok := r.loadAssistantGeneration(userID, sessionID)
	if !ok {
		return domain.AssistantGeneration{}, false
	}
	return decodeGeneration(row), true
}

// RunningSessionVersion returns the transcript version for this exact turn.
// A concurrent replacement or a failed read must force normal recovery.
func (r *AssistantRepo) RunningSessionVersion(owner int64, session, turn string) (time.Time, bool) {
	if owner <= 0 || session == "" || turn == "" {
		return time.Time{}, false
	}
	var index struct{ UpdatedAt time.Time }
	err := r.DB.Table("assistant_sessions AS s").
		Select("s.updated_at").
		Joins("JOIN assistant_generations AS g ON g.session_id = s.id AND g.user_id = s.user_id").
		Where("s.id = ? AND s.user_id = ? AND g.generation_id = ? AND g.status = ?", session, owner, turn, "running").
		Take(&index).Error
	return index.UpdatedAt.UTC(), err == nil && !index.UpdatedAt.IsZero()
}

// CompletedAssistantGeneration returns the small status response for a reply
// the client already has. A new or running turn must use the normal recovery path.
func (r *AssistantRepo) CompletedAssistantGeneration(userID int64, sessionID, generationID string) (domain.AssistantGeneration, time.Time, bool) {
	var row struct {
		Generation       assistantGenerationRow `gorm:"embedded"`
		SessionUpdatedAt time.Time
	}
	err := r.DB.Table("assistant_generations AS g").Joins("JOIN assistant_sessions AS s ON s.id = g.session_id AND s.user_id = g.user_id").
		Select("g.user_id, g.status, g.cancel_requested, g.updated_at, JSON_REMOVE(g.payload, '$.events', '$.stream', '$.reply') AS payload, s.updated_at AS session_updated_at").
		Where("g.session_id = ? AND g.user_id = ? AND g.generation_id = ? AND g.status = 'completed'", sessionID, userID, generationID).
		Take(&row).Error
	if err != nil {
		return domain.AssistantGeneration{}, time.Time{}, false
	}
	g := decodeGeneration(row.Generation)
	g.Events = []domain.AssistantGenerationEvent{}
	return g, row.SessionUpdatedAt.UTC(), true
}

func (r *AssistantRepo) loadAssistantGeneration(userID int64, sessionID string) (assistantGenerationRow, bool) {
	var row assistantGenerationRow
	if err := r.DB.Where("session_id = ? AND user_id = ?", sessionID, userID).Take(&row).Error; err != nil {
		return assistantGenerationRow{}, false
	}
	return row, true
}

func (r *AssistantRepo) AssistantGeneration(userID int64, sessionID string) (domain.AssistantGeneration, bool) {
	g, _, ok := r.ReapAssistantGeneration(userID, sessionID)
	return g, ok
}

// ReapAssistantGeneration reads a turn and, when its heartbeat is late,
// records it as interrupted. The lease is returned only to the caller whose
// update actually reaped the turn, so the lease is released at most once.
func (r *AssistantRepo) ReapAssistantGeneration(userID int64, sessionID string) (domain.AssistantGeneration, AssistantGenerationLease, bool) {
	row, ok := r.loadAssistantGeneration(userID, sessionID)
	if !ok {
		return domain.AssistantGeneration{}, AssistantGenerationLease{}, false
	}
	var lease AssistantGenerationLease
	// A server that died cannot leave a conversation stuck forever. Never replay
	// a model turn automatically, because its tools may already have written.
	if row.Status == "running" && r.heartbeatLate(r.DB, row.UpdatedAt) {
		g := decodeGeneration(row)
		g.Status = "interrupted"
		g.Error = "服务端生成已中断，请检查已执行操作后重试"
		g.Failure = &domain.AssistantFailure{Code: "EXECUTION_INTERRUPTED", Phase: "server", Message: g.Error, Suggestion: "检查已执行操作后再重试；可下载诊断信息交给管理员排查。"}
		_ = r.DB.Transaction(func(tx *gorm.DB) error {
			res := r.lateHeartbeatOnly(tx.Model(&assistantGenerationRow{}).Where("session_id = ? AND generation_id = ? AND status = ? AND updated_at = ?", sessionID, row.GenerationID, "running", row.UpdatedAt)).Updates(map[string]any{"status": g.Status, "payload": mustJSON(g), "updated_at": r.generationClock()})
			if res.Error != nil || res.RowsAffected != 1 {
				return res.Error
			}
			if err := checkpointAssistantDiagnostics(tx, g, nil); err != nil {
				return err
			}
			lease = AssistantGenerationLease{RunID: row.WorkspaceRunID, Token: row.WorkspaceLease}
			return nil
		})
		reloaded, ok := r.loadAssistantGeneration(userID, sessionID)
		if !ok {
			return domain.AssistantGeneration{}, AssistantGenerationLease{}, false
		}
		row = reloaded
	}
	return decodeGeneration(row), lease, true
}

// RecordAssistantGenerationWorkspaceLease remembers the foreground workspace
// lease a running turn took, so a reader that reaps the turn after its process
// died can release exactly that lease. The heartbeat clock is not touched.
func (r *AssistantRepo) RecordAssistantGenerationWorkspaceLease(userID int64, sessionID, generationID, runID, token string) error {
	return r.DB.Model(&assistantGenerationRow{}).
		Where("session_id = ? AND user_id = ? AND generation_id = ? AND status = ?", sessionID, userID, generationID, "running").
		UpdateColumns(map[string]any{"workspace_run_id": runID, "workspace_lease": token}).Error
}

// heartbeatNow is the clock a heartbeat's age is measured on. MySQL stamps
// heartbeats with its own UTC_TIMESTAMP(3) (see generationClock), so their age
// is measured on that same clock: comparing them with this machine's time.Now()
// would turn any skew between the API host and the database into turns reaped
// while alive, or never reaped. ok is false when the clock cannot be read, and
// callers then treat the heartbeat as fresh rather than reap on a guess.
func (r *AssistantRepo) heartbeatNow(db *gorm.DB) (time.Time, bool) {
	if !r.isMySQL() {
		return time.Now().UTC(), true
	}
	var now time.Time
	if err := db.Raw("SELECT UTC_TIMESTAMP(3)").Scan(&now).Error; err != nil || now.IsZero() {
		return time.Time{}, false
	}
	return now, true
}

// heartbeatLate reports a heartbeat older than assistantHeartbeatTimeout on
// the heartbeat clock.
func (r *AssistantRepo) heartbeatLate(db *gorm.DB, updatedAt time.Time) bool {
	now, ok := r.heartbeatNow(db)
	return ok && now.Sub(updatedAt) > assistantHeartbeatTimeout
}

// lateHeartbeatOnly lets the database itself confirm, when the reap commits,
// that the heartbeat is still late on its own clock.
func (r *AssistantRepo) lateHeartbeatOnly(q *gorm.DB) *gorm.DB {
	if !r.isMySQL() {
		return q
	}
	return q.Where("updated_at < UTC_TIMESTAMP(3) - INTERVAL ? MICROSECOND", assistantHeartbeatTimeout.Microseconds())
}

// generationClock is the commit-time clock on MySQL. A Go timestamp captured
// before a stalled commit is already older than the 45 second reap when it
// becomes visible, so the next read interrupts a turn that just checked in.
func (r *AssistantRepo) generationClock() any {
	if r.isMySQL() {
		return clause.Expr{SQL: "UTC_TIMESTAMP(3)"}
	}
	return time.Now().UTC()
}

// A first message writes the session and claims its generation atomically.
func (r *AssistantRepo) BeginAssistantGeneration(g domain.AssistantGeneration, pending ...domain.AssistantSession) error {
	return r.BeginAssistantGenerationAtVersion(g, nil, pending...)
}

// BeginAssistantGenerationAtVersion admits an automatic follow-up only on
// the session version that produced it. Ordinary starts have no precondition.
func (r *AssistantRepo) BeginAssistantGenerationAtVersion(g domain.AssistantGeneration, expected *time.Time, pending ...domain.AssistantSession) error {
	return r.retryAssistantDeadlock(func() error {
		return r.DB.Transaction(func(tx *gorm.DB) error {
			var session assistantSessionRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", g.SessionID).Take(&session).Error; err == nil && session.UserID != g.UserID {
				return fmt.Errorf("无权访问会话")
			} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if expected != nil && (session.Updated == nil || !session.Updated.Equal(*expected)) {
				return ErrAssistantSessionVersion
			}
			if len(pending) > 0 {
				next := pending[0]
				if assistantRecordID(next.ID) != g.SessionID {
					return ErrAssistantSessionVersion
				}
				next.ExecutionTargetLocked = true
				// A pending turn can carry a title read before the user renamed it.
				next.TitleEdited = false
				old := decodeAssistantSession(session)
				if next.IssueID != old.IssueID {
					return fmt.Errorf("关联需求已更新，请重新发送")
				}
				if len(next.Messages) < len(old.Messages) {
					return fmt.Errorf("会话已更新，请重新打开后发送")
				}
				for i, m := range old.Messages {
					a, _ := json.Marshal(m)
					b, _ := json.Marshal(next.Messages[i])
					if !bytes.Equal(a, b) {
						return fmt.Errorf("会话已更新，请重新打开后发送")
					}
				}
				scoped := *r
				base := *r.deps
				base.DB = tx
				scoped.deps = &base
				if err := scoped.writeAssistantSession(g.UserID, next, old, g.ClientRequestID); err != nil {
					return err
				}
			} else if session.ID != "" {
				item := decodeAssistantSession(session)
				item.ExecutionTargetLocked = true
				if err := tx.Model(&assistantSessionRow{}).Where("id = ?", session.ID).UpdateColumn("payload", encodeAssistantSession(item)).Error; err != nil {
					return err
				}
			}

			var old assistantGenerationRow
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("session_id = ?", g.SessionID).Take(&old).Error
			if err == nil {
				if old.UserID != g.UserID {
					return fmt.Errorf("无权访问会话")
				}
				if old.Status == "running" {
					return fmt.Errorf("此会话正在生成，请等待完成或停止")
				}
				if err := tx.Model(&old).Updates(map[string]any{"generation_id": g.ID, "status": "running", "cancel_requested": false, "payload": mustJSON(g), "updated_at": r.generationClock(), "finished_at": nil, "workspace_run_id": "", "workspace_lease": ""}).Error; err != nil {
					return err
				}
				return checkpointAssistantDiagnostics(tx, g, nil)
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err := tx.Create(&assistantGenerationRow{SessionID: g.SessionID, UserID: g.UserID, GenerationID: g.ID, Status: "running", Payload: mustJSON(g), UpdatedAt: time.Now().UTC()}).Error; err != nil {
				return err
			}
			if r.isMySQL() {
				// The first heartbeat is on the database clock like every later one.
				if err := tx.Model(&assistantGenerationRow{}).Where("session_id = ?", g.SessionID).UpdateColumn("updated_at", r.generationClock()).Error; err != nil {
					return err
				}
			}
			return checkpointAssistantDiagnostics(tx, g, nil)
		}, r.admissionTxOptions()...)
	})
}
func (r *AssistantRepo) CheckpointAssistantGeneration(g domain.AssistantGeneration, diagnostics ...domain.AssistantDiagnostics) error {
	return r.checkpointAssistantGeneration(g, true, diagnostics)
}

// HeartbeatAssistantGeneration records a running checkpoint whose diagnostic
// evidence has not changed since it was last stored, so the diagnostic payload
// is not rewritten.
func (r *AssistantRepo) HeartbeatAssistantGeneration(g domain.AssistantGeneration) error {
	return r.checkpointAssistantGeneration(g, false, nil)
}

func (r *AssistantRepo) checkpointAssistantGeneration(g domain.AssistantGeneration, withDiagnostics bool, diagnostics []domain.AssistantDiagnostics) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		row, err := lockRunningAssistantGeneration(tx, g.UserID, g.SessionID, g.ID)
		if err != nil {
			return fmt.Errorf("生成状态已变化")
		}
		current := generationPayload(row)
		var priorPayload []byte
		if g.Status == "running" && row.Status == "running" {
			priorPayload = mustJSON(current)
		}
		if g.Steer == nil && current.Steer != nil {
			g.Steer = current.Steer
		}
		current.AssistantGeneration = g
		if g.Status != "running" || row.CancelRequested {
			current.NativeApprovals = nil
		}
		now := time.Now().UTC()
		nextPayload := mustJSON(current)
		changes := map[string]any{"updated_at": r.generationClock()}
		if g.Status != "running" || row.Status != "running" || !bytes.Equal(nextPayload, priorPayload) {
			changes["status"] = g.Status
			changes["payload"] = nextPayload
		}
		if g.Status != "running" {
			changes["finished_at"] = now
		}
		res := tx.Model(&row).Updates(changes)
		if res.Error != nil {
			return res.Error
		}
		// MySQL counts changed rows. A heartbeat whose payload and clock match
		// the stored row reports 0 even though the turn is still running.
		// Treating that as "the turn disappeared" cancels a live CLI.
		if res.RowsAffected != 1 {
			if g.Status != "running" {
				return fmt.Errorf("生成状态已变化")
			}
			var again assistantGenerationRow
			if err := tx.Where("session_id = ? AND user_id = ? AND generation_id = ? AND status = ?", g.SessionID, g.UserID, g.ID, "running").Take(&again).Error; err != nil {
				return fmt.Errorf("生成状态已变化")
			}
		}
		if !withDiagnostics {
			return nil
		}
		return checkpointAssistantDiagnostics(tx, g, diagnostics)
	})
}

func lockRunningAssistantGeneration(tx *gorm.DB, userID int64, sessionID, id string) (assistantGenerationRow, error) {
	var row assistantGenerationRow
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("session_id = ? AND user_id = ? AND generation_id = ? AND status = ?", sessionID, userID, id, "running").Take(&row).Error
	return row, err
}

// CloseAssistantGenerationSteering hands the worker any accepted steer and
// prevents new steers while the worker saves the transcript. The generation
// stays running until that transcript is available to readers.
func (r *AssistantRepo) CloseAssistantGenerationSteering(userID int64, sessionID, id string) (*domain.AssistantSteer, error) {
	var steer *domain.AssistantSteer
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		row, err := lockRunningAssistantGeneration(tx, userID, sessionID, id)
		if err != nil {
			return err
		}
		payload := generationPayload(row)
		steer = payload.Steer
		if steer != nil || payload.SteeringClosed {
			return nil
		}
		payload.SteeringClosed = true
		return tx.Model(&row).Updates(map[string]any{"payload": mustJSON(payload), "updated_at": r.generationClock()}).Error
	})
	return steer, err
}

func (r *AssistantRepo) SteerAssistantGeneration(userID int64, sessionID, id string, steer domain.AssistantSteer) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		row, err := lockRunningAssistantGeneration(tx, userID, sessionID, id)
		if err != nil {
			return errAssistantGenerationEnded
		}
		payload := generationPayload(row)
		if payload.Steer != nil {
			return errors.New("本轮已有待处理的引导，请稍后重试")
		}
		if payload.SteeringClosed {
			return errAssistantGenerationEnded
		}
		payload.Steer = &steer
		payload.NativeApprovals = nil
		return tx.Model(&row).Updates(map[string]any{"cancel_requested": true, "payload": mustJSON(payload), "updated_at": r.generationClock()}).Error
	})
}
func (r *AssistantRepo) CancelAssistantGeneration(userID int64, sessionID, id string) error {
	res := r.DB.Model(&assistantGenerationRow{}).Where("session_id = ? AND user_id = ? AND generation_id = ? AND status = ?", sessionID, userID, id, "running").Update("cancel_requested", true)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return errAssistantGenerationEnded
	}
	return nil
}

// AssistantGenerationState is the latest reply of a conversation as the
// history list shows it to one reader.
type AssistantGenerationState struct {
	ID     string
	Status string
	// FinishedAt is when the reply ended. Replies that ended before it was
	// recorded have none, so read tracking leaves older history unmarked.
	FinishedAt *time.Time
	// Seen reports that the reader has opened the conversation since this
	// reply (see MarkAssistantSessionRead).
	Seen bool
	// Stale reports a turn still stored as running whose heartbeat is late.
	// Status reads "interrupted" for it, but nothing has been written yet.
	Stale bool
}

// AssistantGenerationStatuses reads the latest reply of each conversation
// and whether the reader has seen it, in one query for the whole list.
func (r *AssistantRepo) AssistantGenerationStatuses(readerID int64, ids []string) map[string]AssistantGenerationState {
	out := map[string]AssistantGenerationState{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		SessionID    string
		GenerationID string
		Status       string
		UpdatedAt    time.Time
		FinishedAt   *time.Time
		ReadID       *string
	}
	err := r.DB.Table("assistant_generations AS g").
		Select("g.session_id, g.generation_id, g.status, g.updated_at, g.finished_at, r.generation_id AS read_id").
		Joins("LEFT JOIN assistant_session_reads AS r ON r.session_id = g.session_id AND r.user_id = ?", readerID).
		Where("g.session_id IN ?", ids).
		Scan(&rows).Error
	if err != nil {
		return out
	}
	now, clockOK := r.heartbeatNow(r.DB)
	for _, row := range rows {
		status := row.Status
		stale := status == "running" && clockOK && now.Sub(row.UpdatedAt) > assistantHeartbeatTimeout
		if stale {
			status = "interrupted"
		}
		out[row.SessionID] = AssistantGenerationState{
			ID:         row.GenerationID,
			Status:     status,
			FinishedAt: row.FinishedAt,
			Seen:       row.ReadID != nil && *row.ReadID == row.GenerationID,
			Stale:      stale,
		}
	}
	return out
}
