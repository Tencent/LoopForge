package repo

import (
	"time"

	"agentflow/internal/domain"
)

// TaskSyncState is a projection only. Never write it back as a Task. Creation
// times in task JSON preserve sub-millisecond ordering on older MySQL schemas.
type TaskSyncState struct {
	ID, IssueID, RunID, Status string
	CreatedAt                  time.Time
	CreatedJSON                string
	RunStatus                  string
	RunFound, Active           bool
}

func (v TaskSyncState) TaskHeader() domain.Task {
	created, err := time.Parse(time.RFC3339Nano, v.CreatedJSON)
	if err != nil {
		created = v.CreatedAt
	}
	return domain.Task{ID: v.ID, IssueID: v.IssueID, RunID: v.RunID, Status: v.Status, CreatedAt: created}
}

// TaskSyncStates joins just the runs that have a task. A failed query must
// never masquerade as a successful lookup of a deleted run.
func (r *TasksRepo) TaskSyncStates() ([]TaskSyncState, error) {
	var states []TaskSyncState
	err := r.DB.Raw(`SELECT t.id, t.issue_id, t.run_id, t.status, t.created_at,
 ` + r.sqlPayloadJSONText("createdAt") + ` AS created_json,
 r.id IS NOT NULL AS run_found, r.status AS run_status,
 CASE WHEN r.status IN ('failed', 'cancelled') THEN EXISTS (
    SELECT 1 FROM run_nodes n WHERE n.run_id = t.run_id AND n.status IN ('running','pending_input')
 ) ELSE 0 END AS active
 FROM tasks t LEFT JOIN (SELECT id, status FROM runs) r ON r.id=t.run_id`).Scan(&states).Error
	return states, err
}

// ApplyTaskSyncStatus changes just the two derived fields in the same SQL
// statement. A concurrent reassignment or deletion invalidates the snapshot.
func (r *TasksRepo) ApplyTaskSyncStatus(v TaskSyncState, status string) (bool, error) {
	now := time.Now().UTC()
	q := r.DB.Exec(`UPDATE tasks SET status=?, updated_at=?,
 payload=JSON_SET(payload, '$.status', ?, '$.updatedAt', ?)
 WHERE id=? AND issue_id=? AND COALESCE(run_id, '')=? AND status=?`,
		status, now, status, now.Format(time.RFC3339Nano), v.ID, v.IssueID, v.RunID, v.Status)
	return q.RowsAffected == 1, q.Error
}
