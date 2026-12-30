package repo

import (
	"errors"
	"sort"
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
			EpochValid:         st.CheckedAt != nil && items[i].OnlineSeq > 0 && st.OnlineSeq == items[i].OnlineSeq,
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
	applyReady := rep.HasCompleteMicrosandboxReadiness() && rep.CheckedAt != nil && !rep.CheckedAt.IsZero() &&
		!rep.CheckedAt.After(time.Now().UTC().Add(5*time.Minute))
	values := map[string]any{}

	if applyReady {
		var existing runnerMicrosandboxRow
		err := tx.Select("checked_at", "online_seq").Where("runner_id = ?", runnerID).Take(&existing).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		// In a new online epoch the stored timestamp belongs to a prior epoch and must
		// never block a fresh result; within the same epoch only strictly newer checkedAt wins.
		if errors.Is(err, gorm.ErrRecordNotFound) || existing.CheckedAt == nil ||
			existing.OnlineSeq != rep.OnlineSeq || rep.CheckedAt.After(*existing.CheckedAt) {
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
		}
	}

	if rep.MSBVersion != nil {
		if norm, ok := domain.NormalizeMicrosandboxVersion(*rep.MSBVersion); ok {
			values["msb_version"] = norm
		}
	}
	if rep.DockerVersion != nil {
		if norm, ok := domain.NormalizeMicrosandboxVersion(*rep.DockerVersion); ok {
			values["docker_version"] = norm
		}
	}

	if len(values) == 0 {
		return nil
	}
	now := time.Now().UTC()
	values["updated_at"] = now
	cols := make([]string, 0, len(values))
	for col := range values {
		cols = append(cols, col)
	}
	sort.Strings(cols)
	updateCols := make([]string, 0, len(cols))
	for _, col := range cols {
		if col != "runner_id" {
			updateCols = append(updateCols, col)
		}
	}
	values["runner_id"] = runnerID
	return upsertColumns(tx, "runner_microsandbox", values, updateCols)
}
