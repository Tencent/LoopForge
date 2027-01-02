package repo

import (
	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// A child LOOP may only know its parent. Resolve the issue in the same
// transaction as the outbox write, reading just the parent context per hop.
func (r *IssuesRepo) notificationIssue(tx *gorm.DB, run domain.Run, projectID string) (domain.Issue, bool) {
	seen := map[string]bool{}
	for !seen[run.ID] {
		seen[run.ID] = true
		ctx := run.ExecutionContext
		if ctx.ProjectID != "" && ctx.ProjectID != projectID {
			break
		}
		id := ctx.IssueID
		if id == "" {
			task, _ := r.tasks.latestTaskForRun(tx, run.ID)
			id = task.IssueID
		}
		if id != "" {
			issue, ok := payloadOne[domain.Issue](tx, "issues", id)
			return issue, ok && issue.ID == id && issue.ProjectID == projectID
		}
		if ctx.ParentRunID == "" || seen[ctx.ParentRunID] {
			break
		}
		parent, ok := takeRun(tx.Select("id", "execution_context"), ctx.ParentRunID)
		if !ok || parent.ID != ctx.ParentRunID {
			break
		}
		run = runFromRow(parent)
	}
	return domain.Issue{}, false
}
