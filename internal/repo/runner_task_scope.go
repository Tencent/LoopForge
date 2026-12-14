package repo

import (
	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// NULL marks a pre-upgrade row. Empty IDs on non-run tasks are intentional.
// Keep the indexed predicate outside COALESCE for normal lookups. Only
// unprojected tasks need a JSON lookup. No startup DML or offline cutover.
func (d *deps) activeTasksForRuns(tx *gorm.DB, ids []string) *gorm.DB {
	return tx.Model(&runnerTaskRow{}).Where("status IN ?", liveTaskStates()).
		Where("(run_id IN ? OR (run_id IS NULL AND "+d.sqlPayloadJSONText("runId")+" IN ?))", ids, ids)
}

func liveTaskStates() []string {
	return []string{domain.RunnerTaskQueued, domain.RunnerTaskLeased, domain.RunnerTaskRunning}
}
func (d *deps) taskRunIDExpr() string {
	return "COALESCE(run_id, " + d.sqlPayloadJSONText("runId") + ", '')"
}
func (d *deps) taskActionExpr() string {
	return "COALESCE(action, " + d.sqlPayloadJSONText("action") + ", '')"
}

func (d *deps) hasLiveTasks(tx *gorm.DB, ids []string) (bool, error) {
	var id []string
	err := d.activeTasksForRuns(tx, ids).Limit(1).Pluck("id", &id).Error
	return len(id) > 0, err
}

func (r *RunnersRepo) HasActiveRunnerTasksForRun(id string) (bool, error) {
	return r.hasLiveTasks(r.DB, []string{id})
}
