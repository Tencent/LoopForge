package repo

import (
	"strings"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// ProjectIssues returns every requirement of one project, the scope parent
// and prerequisite links are resolved in.
func (r *IssuesRepo) ProjectIssues(projectID string) []domain.Issue {
	issues, _ := projectIssues(r.DB, projectID)
	return issues
}

func projectIssues(db *gorm.DB, projectID string) ([]domain.Issue, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, nil
	}
	var rows []issueRow
	if err := db.Where("project_id = ?", projectID).Find(&rows).Error; err != nil {
		return nil, err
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
	return out, nil
}

// PutIssueWithRelations saves issue, with images and attachments when it is
// new, while it holds its project's row lock. relate settles the parent and
// prerequisites against the project's requirements as they are under that
// lock, so two concurrent saves cannot each pass on a stale graph and together
// form a cycle. An error from relate aborts the save and is returned unchanged.
func (r *IssuesRepo) PutIssueWithRelations(issue domain.Issue, images []IssueImage, attachments []IssueAttachment, relate func(*domain.Issue, []domain.Issue) error, audit func(domain.Issue, *domain.Issue)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	issue, err := r.prepareIssueForSave(issue, false, false, audit)
	if err != nil {
		return err
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.locking(tx).Select("id").Where("id = ?", issue.ProjectID).Take(&projectRow{}).Error; err != nil {
			return err
		}
		current, err := projectIssues(tx, issue.ProjectID)
		if err != nil {
			return err
		}
		if err := relate(&issue, current); err != nil {
			return err
		}
		if len(images) == 0 && len(attachments) == 0 {
			return upsert(tx, "issues", issueValues(issue))
		}
		return createIssueWithAssets(tx, issue, images, attachments)
	})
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
