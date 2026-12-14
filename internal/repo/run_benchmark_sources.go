package repo

import "context"

type DeliverySource struct {
	RunID    string `json:"runId"`
	IssueID  string `json:"issueId"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Version  int    `json:"version"`
	Revision int    `json:"revision"`
}

// List the most recent real task deliveries without reading prompts, large
// events, node outputs or replay runs. Snapshot creation rechecks each source.
func (r *RunsRepo) BenchmarkSources(ctx context.Context, projectID, workflowID string, runIDs ...string) ([]DeliverySource, error) {
	var out []DeliverySource
	project := r.sqlExecutionContextJSONText("projectId")
	purpose := r.sqlExecutionContextJSONText("purpose")
	db := r.DB.WithContext(ctx).Table("issues i").
		Joins("JOIN tasks t ON t.issue_id = i.id").
		Joins("JOIN runs r ON r.id = t.run_id").
		Where("i.project_id = ? AND r.workflow_id = ? AND r.status IN ?", projectID, workflowID, []string{"succeeded", "failed"}).
		Where("COALESCE("+project+", '') IN ('', ?)", projectID).
		Where("COALESCE(" + purpose + ", '') = '' AND COALESCE(r.kind,'') <> 'workspace'").
		Where("COALESCE(" + r.sqlExecutionContextJSONText("parentRunId") + ", '') = ''")
	if len(runIDs) > 0 {
		db = db.Where("r.id IN ?", runIDs)
	}
	err := db.
		Select("r.id AS run_id, i.id AS issue_id, i.title, r.status, COALESCE(JSON_EXTRACT(r.snapshot,'$.version'),0) AS version, COALESCE(JSON_EXTRACT(r.snapshot,'$.revision'),0) AS revision").
		Order("t.created_at DESC,t.id DESC").Limit(100).Scan(&out).Error
	return out, err
}
