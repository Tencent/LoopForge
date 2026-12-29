package repo

import (
	"errors"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// Microsandbox readiness persistence. All methods belong to RunnersRepo and
// always lock/update runners before runner_microsandbox (lock order: runners ->
// runner_microsandbox). Satellite table never stores runner_version.

func microsandboxRowToStatus(row runnerMicrosandboxRow) domain.MicrosandboxStatus {
	st := domain.MicrosandboxStatus{
		Ready:         row.Ready,
		DoctorReady:   row.DoctorReady,
		DockerReady:   row.DockerReady,
		CheckedAt:     row.CheckedAt,
		Message:       row.Message,
		OnlineSeq:     row.OnlineSeq,
		MSBVersion:    row.MSBVersion,
		DockerVersion: row.DockerVersion,
	}
	if st.CheckedAt != nil {
		t := st.CheckedAt.UTC()
		st.CheckedAt = &t
	}
	return st
}

func (r *RunnersRepo) attachRunnerMicrosandbox(db *gorm.DB, items []domain.Runner) {
	if len(items) == 0 {
		return
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	var rows []runnerMicrosandboxRow
	if err := db.Where("runner_id IN ?", ids).Find(&rows).Error; err != nil {
		return
	}
	byID := make(map[string]runnerMicrosandboxRow, len(rows))
	for _, row := range rows {
		byID[row.RunnerID] = row
	}
	for i := range items {
		st := domain.MicrosandboxStatus{}
		if row, ok := byID[items[i].ID]; ok {
			st = microsandboxRowToStatus(row)
		}
		items[i].Microsandbox = &domain.MicrosandboxView{
			MicrosandboxStatus: st,
			Support:            domain.ClassifyMicrosandboxSupport(items[i]),
			CountedReady:       domain.MicrosandboxEffectiveReady(items[i], &st),
		}
	}
}

// ApplyRunnerMicrosandboxReport merges a dedicated report for runnerID without
// touching runners.last_seen_at or runners.status. Reports whose onlineSeq does
// not match the runner's current online_seq are ignored (idempotent no-op).
func (r *RunnersRepo) ApplyRunnerMicrosandboxReport(runnerID string, rep domain.MicrosandboxReport) error {
	if runnerID == "" {
		return ErrRunnerNotFound
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		row, err := r.lockRunner(tx, runnerID)
		if err != nil {
			return err
		}
		if rep.OnlineSeq != row.OnlineSeq {
			return nil
		}
		return mergeRunnerMicrosandboxTx(tx, runnerID, rep)
	})
}

// mergeRunnerMicrosandboxTx applies partial column updates for an already
// epoch-checked report. The caller must hold the runners row lock.
func mergeRunnerMicrosandboxTx(tx *gorm.DB, runnerID string, rep domain.MicrosandboxReport) error {
	applyReady := rep.HasCompleteMicrosandboxReadiness() && rep.CheckedAt != nil && !rep.CheckedAt.IsZero()
	values := map[string]any{}
	updateCols := map[string]bool{}

	if applyReady {
		var existing runnerMicrosandboxRow
		err := tx.Select("checked_at").Where("runner_id = ?", runnerID).Take(&existing).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if errors.Is(err, gorm.ErrRecordNotFound) || existing.CheckedAt == nil || rep.CheckedAt.After(*existing.CheckedAt) {
			ready := *rep.DoctorReady && *rep.DockerReady
			checkedAt := rep.CheckedAt.UTC().Truncate(time.Microsecond)
			values["ready"] = ready
			values["doctor_ready"] = *rep.DoctorReady
			values["docker_ready"] = *rep.DockerReady
			values["checked_at"] = checkedAt
			values["message"] = domain.BuildMicrosandboxMessage(*rep.DoctorReady, *rep.DockerReady)
			// Satellite online_seq only advances with readiness, so version-only
			// reports after reconnect cannot revive an old checkedAt/ready.
			values["online_seq"] = rep.OnlineSeq
			for _, col := range []string{"ready", "doctor_ready", "docker_ready", "checked_at", "message", "online_seq"} {
				updateCols[col] = true
			}
		}
	}

	if rep.MSBVersion != nil {
		if norm, ok := domain.NormalizeMicrosandboxVersion(*rep.MSBVersion); ok {
			values["msb_version"] = norm
			updateCols["msb_version"] = true
		}
	}
	if rep.DockerVersion != nil {
		if norm, ok := domain.NormalizeMicrosandboxVersion(*rep.DockerVersion); ok {
			values["docker_version"] = norm
			updateCols["docker_version"] = true
		}
	}

	if len(values) == 0 {
		return nil
	}
	cols := make([]string, 0, len(updateCols))
	for col := range updateCols {
		cols = append(cols, col)
	}
	now := time.Now().UTC()
	values["runner_id"] = runnerID
	values["updated_at"] = now
	updateCols["updated_at"] = true
	cols = append(cols, "updated_at")
	return upsertColumns(tx, "runner_microsandbox", values, cols)
}
