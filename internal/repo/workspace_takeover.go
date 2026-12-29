package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

var ErrWorkspaceTaken = errors.New("工作区已由人工接管，请先交还 LOOP；保护过期后请重新接管")

// ReclaimedHandoffRunIDs protects files recreated after an idle reclaim.
// Settled history is not loaded into Go; only explicit handback cancellation
// needs a node check. Ordinary active and restoring runs are already live.
func (r *RunsRepo) ReclaimedHandoffRunIDs() ([]string, error) {
	var ids []string
	err := r.DB.Table("runs").
		Joins("JOIN run_workspace_checkpoints AS cp ON cp.run_id = runs.id").
		Where("runs.workspace_cleaned_at IS NOT NULL AND cp.saved_at IS NOT NULL").
		Where("cp.lease_until IS NULL OR cp.lease_until <= ?", time.Now().UTC()).
		Where(`(runs.status = 'waiting' AND COALESCE(runs.kind,'') <> ?) OR
			(runs.status = 'cancelled' AND EXISTS (
				SELECT 1 FROM run_nodes AS n WHERE n.run_id = runs.id AND n.status = 'cancelled'
				AND JSON_EXTRACT(n.payload, '$.handbackCancelled') = true))`, domain.RunKindWorkspace).
		Pluck("runs.id", &ids).Error
	return ids, err
}

// Only the holder and deadline are public. Neither the comparison digest nor
// the short operation lease is ever sent to the browser or MCP.
type takeoverRecord struct {
	domain.WorkspaceTakeover
	Baseline string `json:"baseline"`
}

type HandbackGuard struct {
	Modified bool
	Action   string
	Revision int
	ActorID  int64
	Token    string
}

func (g HandbackGuard) verify(tx *gorm.DB, row runRow, now time.Time) error {
	if g.ActorID <= 0 || row.Revision != g.Revision || row.Status != "waiting" || row.CancelRequested || row.WorkspaceCleaned != nil {
		return ErrRunDecisionStale
	}
	if g.Token == "" {
		return ErrWorkspaceInUse
	}
	var count int64
	if err := tx.Model(&WorkspaceCheckpoint{}).Where("run_id = ? AND lease_token = ? AND lease_until > ?", row.ID, g.Token, now).Count(&count).Error; err != nil {
		return err
	}
	if count != 1 {
		return ErrWorkspaceInUse
	}
	return nil
}

func takeoverRecordFor(row runRow) (takeoverRecord, error) {
	var rec takeoverRecord
	if len(row.WorkspaceTakeover) > 0 {
		if err := json.Unmarshal(row.WorkspaceTakeover, &rec); err != nil || rec.OwnerID == 0 || rec.Baseline == "" {
			return rec, ErrWorkspaceTaken
		}
	}
	return rec, nil
}

// ChangeWorkspaceTakeover never schedules a worker. Compare the revision and
// lease *after* the filesystem scan, outside of which no DB lock is held.
func (r *RunsRepo) ChangeWorkspaceTakeover(id string, guard HandbackGuard, action, name, node, fingerprint string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		row, err := r.takeRunForUpdate(tx, id)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if err = guard.verify(tx, row, now); err != nil {
			return err
		}
		rec, err := takeoverRecordFor(row)
		if err != nil {
			return err
		}
		var data any
		var message string
		switch action {
		case "claim":
			if rec.Protected(now) || fingerprint == "" || node == "" {
				return ErrWorkspaceTaken
			}
			if err := retireHandoffCard(tx, id, node, false, now); err != nil {
				return err
			}
			if rec.Baseline == "" {
				rec.Baseline = fingerprint
			}
			rec.WorkspaceTakeover = domain.WorkspaceTakeover{OwnerID: guard.ActorID, OwnerName: name, NodeID: node, Until: now.Add(8 * time.Hour)}
			data = jsonBytes(rec)
			message = "已接管工作区，保护 8 小时"
		case "renew":
			if !rec.Protected(now) || rec.OwnerID != guard.ActorID {
				return ErrWorkspaceTaken
			}
			rec.Until = now.Add(8 * time.Hour)
			data = jsonBytes(rec)
			message = "已将工作区保护续至 8 小时后"
		case "return":
			if !rec.Protected(now) || rec.OwnerID != guard.ActorID {
				return ErrWorkspaceTaken
			}
			if fingerprint == "" || fingerprint != rec.Baseline {
				return fmt.Errorf("工作区已变化，不能沿用原验收结果，请交还并重新评审或继续开发")
			}
			if err := retireHandoffCard(tx, id, rec.NodeID, false, now); err != nil {
				return err
			}
			message = "工作区未变化，已交还，仍等待人工决定"
		default:
			return ErrRunDecisionStale
		}
		if err = tx.Model(&runRow{}).Where("id = ?", id).Updates(map[string]any{"workspace_takeover": data, "revision": gorm.Expr("revision + 1"), "updated_at": now}).Error; err != nil {
			return err
		}
		return appendAdmissionRunEvent(tx, id, "workspace.takeover."+action, fmt.Sprintf("%s（%d）：%s", name, guard.ActorID, message), now)
	})
}

// The run row is locked. Retire the attempt in the same transaction as the
// claim, so a click already queued on another API cannot outlive the handoff.
func retireHandoffCard(tx *gorm.DB, id, node string, cancel bool, now time.Time) error {
	var row runNodeRow
	if err := tx.Where("run_id = ? AND node_id = ?", id, node).Take(&row).Error; err != nil {
		return err
	}
	var n domain.NodeRun
	if err := json.Unmarshal(row.Payload, &n); err != nil {
		return err
	}
	if n.Status != "waiting_approval" || row.Status != n.Status {
		return ErrRunDecisionStale
	}
	attempt := n.Attempt
	n.RetiredCardAttempt = &attempt
	if cancel {
		n.HandbackCancelled = true
		n.Status, n.FinishedAt, n.Activity = "cancelled", now, "已结束人工接管并取消运行"
	}
	return tx.Model(&runNodeRow{}).Where("run_id = ? AND node_id = ?", id, node).Updates(map[string]any{"status": n.Status, "payload": mustJSON(n)}).Error
}

func (r *RunsRepo) HandoffChanged(id string, g HandbackGuard, fingerprint string) (bool, error) {
	var row runRow
	if err := r.DB.Select("workspace_takeover").Where("id = ? AND revision = ?", id, g.Revision).Take(&row).Error; err != nil {
		return false, err
	}
	rec, err := takeoverRecordFor(row)
	if err != nil || rec.OwnerID != g.ActorID || !rec.Protected(time.Now()) || fingerprint == "" {
		return false, ErrRunDecisionStale
	}
	return rec.Baseline != fingerprint, nil
}

// Abort only the parked run. Never contact the unavailable machine, replace
// its last known good archive, or briefly expose an unlocked approval.
func (r *RunsRepo) CancelWorkspaceTakeover(id string, revision int, actor int64, admin bool) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		row, err := r.takeRunForUpdate(tx, id)
		if err != nil {
			return err
		}
		rec, err := takeoverRecordFor(row)
		if err != nil || actor <= 0 || rec.OwnerID == 0 || (!admin && rec.OwnerID != actor) || row.Status != "waiting" || row.Revision != revision {
			return ErrRunDecisionStale
		}
		now := time.Now().UTC()
		var busy int64
		if err = tx.Model(&WorkspaceCheckpoint{}).Where("run_id = ? AND lease_until > ?", id, now).Count(&busy).Error; err != nil {
			return err
		}
		if busy > 0 {
			return ErrWorkspaceInUse
		}
		if err = retireHandoffCard(tx, id, rec.NodeID, true, now); err != nil {
			return err
		}
		if err = tx.Model(&runRow{}).Where("id = ?", id).Updates(map[string]any{
			"status": "cancelled", "workspace_takeover": nil, "admission_state": "released",
			"pause_requested": false, "cancel_requested": false, "updated_at": now, "revision": gorm.Expr("revision + 1"),
			"execution_generation": gorm.Expr("execution_generation + 1"), "lease_until": nil, "owner_instance_id": "",
		}).Error; err != nil {
			return err
		}
		return appendAdmissionRunEvent(tx, id, "run.cancelled", fmt.Sprintf("用户 %d 结束人工接管并取消运行，保留已有快照与现场", actor), now)
	})
}

// The handback and the retry/resume must commit together. Otherwise an IM
// approval can win in the gap, or a failed retry can strand unreviewed code.
func (r *RunsRepo) PutRunHandback(v domain.Run, g HandbackGuard) error {
	return r.putGuardedRun(v, runWriteGuard{revision: g.Revision, clearControls: true, handback: &g})
}

func finishWorkspaceHandback(tx *gorm.DB, row runRow, g HandbackGuard) error {
	now := time.Now().UTC()
	if err := g.verify(tx, row, now); err != nil {
		return err
	}
	rec, err := takeoverRecordFor(row)
	if err != nil || rec.OwnerID != g.ActorID || !rec.Protected(now) {
		return ErrWorkspaceTaken
	}
	if err := tx.Model(&WorkspaceCheckpoint{}).Where("run_id = ? AND lease_token = ?", row.ID, g.Token).Updates(map[string]any{"lease_token": "", "lease_until": nil, "last_used_at": now}).Error; err != nil {
		return err
	}
	return tx.Model(&runRow{}).Where("id = ?", row.ID).Update("workspace_takeover", nil).Error
}
