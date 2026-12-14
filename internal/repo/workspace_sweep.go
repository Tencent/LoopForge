package repo

import (
	"log"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// PendingWorkspaceCleanupIDs includes stopped managed workspaces even if
// they failed to save. Read IDs only: the engine rechecks the current nodes
// and the checkpoint lease before reclaiming a workspace.
func (r *RunsRepo) PendingWorkspaceCleanupIDs() []string {
	var ids []string
	pending := r.DB.Model(&WorkspaceCheckpoint{}).Select("run_id")
	err := r.DB.Model(&runRow{}).Where("workspace_cleaned_at IS NULL AND (status IN ? OR id IN (?))",
		[]string{"succeeded", "cancelled"}, pending).Pluck("id", &ids).Error
	if err != nil {
		log.Printf("list pending workspaces: %v", err)
		return nil
	}
	return ids
}

// UnclaimedSuccessfulRuns is used before cleanup to recover static previews
// interrupted between a successful run and creation of the preview record.
func (r *RunsRepo) UnclaimedSuccessfulRuns() []domain.Run {
	var rows []runRow
	if err := r.DB.Where("workspace_cleaned_at IS NULL AND status = ?", "succeeded").Find(&rows).Error; err != nil {
		log.Printf("list preview recovery candidates: %v", err)
		return nil
	}
	return cleanupRuns(rows)
}

// Reconciliation of a claimed run requires its execution target, workspace
// ownership and admission state. Avoid fetching workflow snapshots, prompts,
// repository configurations, artifact bodies or checkpoint archives.
func (r *RunsRepo) claimedWorkspaces() *gorm.DB {
	return r.DB.Model(&runRow{}).
		Select("id", "kind", "workflow_id", "status", "workspace_host", "workspace_root", "workspace_cleaned_at", "execution_context", "admission_state").
		Where("workspace_cleaned_at IS NOT NULL AND status IN ?", []string{"succeeded", "cancelled"})
}

func cleanupRuns(rows []runRow) []domain.Run {
	runs := make([]domain.Run, 0, len(rows))
	for _, row := range rows {
		runs = append(runs, runFromRow(row))
	}
	return runs
}

// FailedRunnerCleanupRuns bypasses the audit cursor. Retries must not
// depend on how much historical data there is in the current installation.
func (r *RunsRepo) FailedRunnerCleanupRuns() []domain.Run {
	var tasks []runnerTaskRow
	if err := r.DB.Select("id", "payload").Where("status IN ? AND id LIKE ?", []string{domain.RunnerTaskFailed, domain.RunnerTaskCanceled}, "rt-cleanup-%").Find(&tasks).Error; err != nil {
		log.Printf("list failed cleanup tasks: %v", err)
		return nil
	}
	ids := make([]string, 0, len(tasks))
	for _, row := range tasks {
		task := runnerTaskFromRow(row)
		if task.Action == domain.RunnerTaskActionCleanupRun && task.RunID != "" {
			ids = append(ids, task.RunID)
		}
	}
	var result []domain.Run
	for len(ids) > 0 {
		n := min(len(ids), 256)
		var rows []runRow
		if err := r.claimedWorkspaces().Where("id IN ?", ids[:n]).Find(&rows).Error; err != nil {
			log.Printf("list failed runner workspaces: %v", err)
			return result
		}
		result = append(result, cleanupRuns(rows)...)
		ids = ids[n:]
	}
	return result
}

const cleanupAuditPageSize = 32

// CleanupAuditPage rotates through settled runs for missing dispatches after
// a crash. The cursor is advisory: resetting it on restart is always safe.
func (r *RunsRepo) CleanupAuditPage(after string) ([]domain.Run, string, error) {
	var rows []runRow
	if err := r.claimedWorkspaces().Where("id > ?", after).Order("id").Limit(cleanupAuditPageSize + 1).Find(&rows).Error; err != nil {
		return nil, after, err
	}
	next := ""
	if len(rows) > cleanupAuditPageSize {
		rows = rows[:cleanupAuditPageSize]
		next = rows[len(rows)-1].ID
	}
	return cleanupRuns(rows), next, nil
}
