package repo

import (
	"agentflow/internal/domain"
	"gorm.io/gorm"
	"strings"
)

// ResolveIssueIDForRun follows a run's parent chain to recover the linked issue.
// The current run's execution context and task take precedence at every level.
func ResolveIssueIDForRun(runs map[string]domain.Run, tasks []domain.Task, runID string) string {
	taskIssue := make(map[string]string, len(tasks))
	for _, task := range tasks {
		if task.RunID != "" && task.IssueID != "" {
			taskIssue[task.RunID] = task.IssueID
		}
	}
	seen := map[string]bool{}
	for id := strings.TrimSpace(runID); id != "" && !seen[id]; {
		seen[id] = true
		run, ok := runs[id]
		if !ok {
			break
		}
		if issue := strings.TrimSpace(run.ExecutionContext.IssueID); issue != "" {
			return issue
		}
		if issue := strings.TrimSpace(taskIssue[id]); issue != "" {
			return issue
		}
		id = strings.TrimSpace(run.ExecutionContext.ParentRunID)
	}
	return ""
}

// ResolveIssueIDInTx is the notification path equivalent using the current transaction.
func ResolveIssueIDInTx(tx *gorm.DB, run domain.Run) string {
	id := run.ID
	seen := map[string]bool{}
	for id != "" && !seen[id] {
		seen[id] = true
		if run.ExecutionContext.IssueID != "" {
			return run.ExecutionContext.IssueID
		}
		var task taskRow
		if err := tx.Where("run_id = ?", id).Order("created_at DESC").First(&task).Error; err == nil {
			if task.IssueID != "" {
				return task.IssueID
			}
		}
		parent := run.ExecutionContext.ParentRunID
		if parent == "" {
			break
		}
		row, ok := takeRun(tx, parent)
		if !ok {
			break
		}
		run = runFromRow(row)
		id = parent
	}
	return ""
}
