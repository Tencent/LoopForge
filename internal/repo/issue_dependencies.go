package repo

import (
	"strings"

	"agentflow/internal/domain"
)

// ProjectIssues returns every requirement of one project, the scope parent
// and prerequisite links are resolved in.
func (r *IssuesRepo) ProjectIssues(projectID string) []domain.Issue {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil
	}
	var rows []issueRow
	if err := r.DB.Where("project_id = ?", projectID).Find(&rows).Error; err != nil {
		return nil
	}
	out := make([]domain.Issue, 0, len(rows))
	for _, row := range rows {
		var issue domain.Issue
		if jsonUnmarshal(row.Payload, &issue) != nil {
			continue
		}
		issue.AssigneeUserID = 0
		if row.AssigneeUserID != nil {
			issue.AssigneeUserID = *row.AssigneeUserID
		}
		out = append(out, issue)
	}
	return out
}

// UnmetIssuePrerequisites lists the unfinished requirements issue still
// waits for.
func (r *IssuesRepo) UnmetIssuePrerequisites(issue domain.Issue) []domain.IssuePrerequisite {
	if len(issue.DependsOn) == 0 && !r.issueHasChildren(issue) {
		return nil
	}
	return domain.UnmetIssuePrerequisites(issue, r.ProjectIssues(issue.ProjectID))
}

func (r *IssuesRepo) issueHasChildren(issue domain.Issue) bool {
	var count int64
	err := r.DB.Model(&issueRow{}).
		Where("project_id = ? AND "+r.sqlPayloadJSONText("parentId")+" = ?", issue.ProjectID, issue.ID).
		Count(&count).Error
	return err != nil || count > 0
}
