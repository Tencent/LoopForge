package repo

// OpenWorkflowIssueIDs preserves the ordering of Issues while skipping
// comments, attachments, descriptions and the delivery state in payload.
func (r *IssuesRepo) OpenWorkflowIssueIDs(workflowID string) ([]string, error) {
	q := r.DB.Model(&issueRow{}).Where("workflow_id = ? AND (status IS NULL OR status <> ?)", workflowID, "closed")
	if r.isMySQL() {
		q = q.Where("CAST(workflow_id AS BINARY) = CAST(? AS BINARY)", workflowID)
	}
	var ids []string
	err := q.Order("project_id, number DESC, id").Pluck("id", &ids).Error
	return ids, err
}
