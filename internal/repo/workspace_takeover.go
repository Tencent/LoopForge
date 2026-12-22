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

// Only the holder and deadline are public. Neither the comparison digest nor
// the short operation lease is ever sent to the browser or MCP.
type takeoverRecord struct {
	domain.WorkspaceTakeover
	Baseline string `json:"baseline"`
}

type HandbackGuard struct {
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
