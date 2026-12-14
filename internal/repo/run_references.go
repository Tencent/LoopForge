package repo

import (
	"gorm.io/gorm"
)

func (r *RunsRepo) activeWorkflowRuns(workflowID string) *gorm.DB {
	q := r.DB.Model(&runRow{}).Where("workflow_id = ? AND status IN ?", workflowID, []string{"running", "waiting"})
	if r.isMySQL() {
		// Keep the indexable equality and retain Go's exact comparison on
		// databases with a case-insensitive collation.
		q = q.Where("CAST(workflow_id AS BINARY) = CAST(? AS BINARY)", workflowID)
	}
	return q
}
func (r *RunsRepo) ActiveWorkflowRunCount(workflowID string) (int64, error) {
	var n int64
	err := r.activeWorkflowRuns(workflowID).Count(&n).Error
	return n, err
}

// ActiveRepositoryRunIDs uses the primary repository, like the baseline
// alignment operation. limit=0 returns every active match for cancellation.
func (r *RunsRepo) ActiveRepositoryRunIDs(workflowID, repositoryID string, limit int) ([]string, error) {
	q := r.activeWorkflowRuns(workflowID)
	if r.isMySQL() {
		q = q.Where("CAST(JSON_UNQUOTE(JSON_EXTRACT(repository, '$.repositoryId')) AS BINARY) = CAST(? AS BINARY)", repositoryID)
	} else {
		q = q.Where("CASE WHEN JSON_VALID(repository) THEN JSON_EXTRACT(repository, '$.repositoryId') END = ?", repositoryID)
	}
	if limit > 0 {
		q = q.Limit(limit)
	}
	var ids []string
	err := q.Order("created_at DESC, id DESC").Pluck("id", &ids).Error
	return ids, err
}
