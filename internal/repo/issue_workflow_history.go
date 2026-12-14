package repo

import "context"

// IssueWorkflowOutcome is intentionally small. Never hydrate the run input,
// outputs, snapshots or credentials when ranking reusable workflows.
type IssueWorkflowOutcome struct {
	WorkflowID string
	Version    int
	Revision   int
	Status     string
}

func (r *RunsRepo) RecentIssueWorkflowOutcomes(ctx context.Context, projectID string) ([]IssueWorkflowOutcome, error) {
	if projectID == "" {
		return nil, nil
	}
	var out []IssueWorkflowOutcome
	err := r.DB.WithContext(ctx).Table("issues i").
		Joins("JOIN tasks t ON t.issue_id = i.id").
		Joins("JOIN runs r ON r.id = t.run_id").
		Where("i.project_id = ? AND r.status IN ?", projectID, []string{"succeeded", "failed"}).
		Select("r.workflow_id, r.status, COALESCE(JSON_EXTRACT(r.snapshot, '$.version'),0) AS version, COALESCE(JSON_EXTRACT(r.snapshot, '$.revision'),0) AS revision").
		Order("t.created_at DESC, t.id DESC").Limit(100).Scan(&out).Error
	return out, err
}
