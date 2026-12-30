package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

const maxRunEvalsPerRun = 10

func (r *RunsRepo) PutRunEval(v domain.RunEvalRecord) error {
	values, err := runEvalValues(v)
	if err != nil {
		return err
	}
	if err := upsert(r.DB, "run_evals", values); err != nil {
		return err
	}
	return r.trimRunEvals(r.DB, v.RunID)
}

// StartRunEval stores v unless the run already has a running evaluation that
// live accepts. Locking the run row makes the check and the insert one step
// across API replicas. A running row that is no longer live is failed with the
// interrupted message. It reports whether v was stored.
func (r *RunsRepo) StartRunEval(v domain.RunEvalRecord, live func(domain.RunEvalRecord) bool, interrupted string) (bool, error) {
	started := false
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		started = false
		if _, err := r.takeRunForUpdate(tx, v.RunID); err != nil {
			return err
		}
		active, err := activeRunEval(tx, v.RunID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			if live(active) {
				return nil
			}
			active.Status = domain.RunEvalFailed
			active.Error = interrupted
			active.FinishedAt = time.Now().UTC()
			if err := updateRunningEval(tx, active); err != nil {
				return err
			}
		}
		values, err := runEvalValues(v)
		if err != nil {
			return err
		}
		if err := tx.Table("run_evals").Create(values).Error; err != nil {
			return err
		}
		if err := r.trimRunEvals(tx, v.RunID); err != nil {
			return err
		}
		started = true
		return nil
	})
	return started && err == nil, err
}

func runEvalValues(v domain.RunEvalRecord) (map[string]any, error) {
	if v.ID == "" || v.RunID == "" {
		return nil, fmt.Errorf("run eval id and runId are required")
	}
	if v.CreatedAt.IsZero() {
		v.CreatedAt = time.Now().UTC()
	}
	payload, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": v.ID, "run_id": v.RunID, "status": v.Status, "score": v.Score, "passed": v.Passed,
		"model": v.Model, "created_by": v.CreatedBy, "payload": payload,
		"created_at": timePtr(v.CreatedAt), "finished_at": timePtr(v.FinishedAt),
	}, nil
}

// UpdateRunningEval saves a worker's progress only while its attempt is active.
// History is trimmed on admission. A late worker must never insert a new row
// or replace a result recorded by a different worker.
func (r *RunsRepo) UpdateRunningEval(v domain.RunEvalRecord) error {
	return updateRunningEval(r.DB, v)
}

func updateRunningEval(db *gorm.DB, v domain.RunEvalRecord) error {
	values, err := runEvalValues(v)
	if err != nil {
		return err
	}
	const match = "id = ? AND run_id = ? AND status = ?"
	q := db.Model(&runEvalRow{}).Where(match, v.ID, v.RunID, domain.RunEvalRunning).
		Select("status", "score", "passed", "payload", "finished_at").Updates(values)
	if q.Error != nil || q.RowsAffected == 1 {
		return q.Error
	}
	if v.Status == domain.RunEvalRunning && db.Dialector.Name() == "mysql" {
		// MySQL may report zero changed rows for an identical progress write.
		var row runEvalRow
		return db.Select("id").Where(match, v.ID, v.RunID, domain.RunEvalRunning).Take(&row).Error
	}
	return gorm.ErrRecordNotFound
}

func (r *RunsRepo) RunEval(id string) (domain.RunEvalRecord, bool) {
	var row runEvalRow
	if err := r.DB.Where("id = ?", id).Take(&row).Error; err != nil {
		return domain.RunEvalRecord{}, false
	}
	return runEvalFromRow(row)
}

func (r *RunsRepo) LatestRunEval(runID string) (domain.RunEvalRecord, bool) {
	var row runEvalRow
	if err := r.DB.Where("run_id = ? AND id NOT LIKE ?", runID, sopDetectionIDPrefix+"%").Order("created_at DESC, id DESC").Limit(1).Take(&row).Error; err != nil {
		return domain.RunEvalRecord{}, false
	}
	return runEvalFromRow(row)
}

func (r *RunsRepo) ListRunEvals(runID string) []domain.RunEvalRecord {
	var rows []runEvalRow
	if err := r.DB.Where("run_id = ?", runID).Order("created_at DESC, id DESC").Limit(maxRunEvalsPerRun).Find(&rows).Error; err != nil {
		return nil
	}
	out := make([]domain.RunEvalRecord, 0, len(rows))
	for _, row := range rows {
		if rec, ok := runEvalFromRow(row); ok {
			out = append(out, rec)
		}
	}
	return out
}

func (r *RunsRepo) ActiveRunEval(runID string) (domain.RunEvalRecord, bool) {
	v, err := activeRunEval(r.DB, runID)
	return v, err == nil
}

func activeRunEval(db *gorm.DB, runID string) (domain.RunEvalRecord, error) {
	var row runEvalRow
	if err := db.Where("run_id = ? AND status = ? AND id NOT LIKE ?", runID, domain.RunEvalRunning, sopDetectionIDPrefix+"%").Order("created_at DESC").Limit(1).Take(&row).Error; err != nil {
		return domain.RunEvalRecord{}, err
	}
	v, _ := runEvalFromRow(row)
	return v, nil
}

func (r *RunsRepo) trimRunEvals(db *gorm.DB, runID string) error {
	var ids []string
	// MySQL rejects a bare OFFSET. Pair it with an explicit LIMIT, the same way
	// definition revisions are trimmed.
	var err error
	if r.isMySQL() {
		err = db.Raw(
			"SELECT id FROM run_evals WHERE run_id = ? AND id NOT LIKE 'sop-check-%' ORDER BY created_at DESC, id DESC LIMIT 18446744073709551615 OFFSET ?",
			runID, maxRunEvalsPerRun).Scan(&ids).Error
	} else {
		err = db.Model(&runEvalRow{}).Where("run_id = ? AND id NOT LIKE ?", runID, "sop-check-%").Order("created_at DESC, id DESC").Limit(math.MaxInt64).Offset(maxRunEvalsPerRun).Pluck("id", &ids).Error
	}
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	return db.Where("id IN ?", ids).Delete(&runEvalRow{}).Error
}

func runEvalFromRow(row runEvalRow) (domain.RunEvalRecord, bool) {
	var rec domain.RunEvalRecord
	if json.Unmarshal(row.Payload, &rec) != nil {
		rec = domain.RunEvalRecord{ID: row.ID, RunID: row.RunID}
	}
	rec.ID = row.ID
	rec.RunID = row.RunID
	rec.Status = row.Status
	rec.Score = row.Score
	rec.Passed = row.Passed
	rec.Model = row.Model
	rec.CreatedBy = row.CreatedBy
	if row.Created != nil {
		rec.CreatedAt = *row.Created
	}
	if row.Finished != nil {
		rec.FinishedAt = *row.Finished
	}
	return rec, true
}
