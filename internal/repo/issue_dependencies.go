package repo

import (
	"context"
	"errors"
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

// IssueRelationGraph projects only the fields needed by a relation edit.
// Large descriptions, audits, attachments and clarification histories never
// leave the database. Use the same projection for the lock-held validation.
func (r *IssuesRepo) IssueRelationGraph(ctx context.Context, projectID string) ([]domain.Issue, error) {
	return r.issueRelationGraph(r.DB.WithContext(ctx), projectID)
}

func (r *IssuesRepo) issueRelationGraph(db *gorm.DB, projectID string) ([]domain.Issue, error) {
	var rows []struct {
		ID, ProjectID, ParentID, DependsOn, AutoDispatch string
		Number                                           int
	}
	sql := "id, project_id, number, " + r.sqlPayloadJSONText("parentId") + " AS parent_id, " +
		r.sqlPayloadJSONText("dependsOn") + " AS depends_on, " + r.sqlPayloadJSONText("autoDispatch") + " AS auto_dispatch"
	if err := db.Model(&issueRow{}).Select(sql).Where("project_id = ?", projectID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Issue, 0, len(rows))
	for _, row := range rows {
		v := domain.Issue{ID: row.ID, ProjectID: row.ProjectID, Number: row.Number, ParentID: row.ParentID, AutoDispatch: row.AutoDispatch == "1" || row.AutoDispatch == "true"}
		if row.DependsOn != "" {
			if err := jsonUnmarshal([]byte(row.DependsOn), &v.DependsOn); err != nil {
				return nil, err
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// CreateIndependentIssue is insert-only for new, server-assigned identifiers.
// With no relation being added there is no new cycle to validate. Preserve the
// project lock for number allocation, project deletion and atomic asset writes.
func (r *IssuesRepo) CreateIndependentIssue(ctx context.Context, v domain.Issue, images []IssueImage, attachments []IssueAttachment) error {
	if v.ID == "" || v.ProjectID == "" || v.ParentID != "" || len(v.DependsOn) != 0 {
		return errors.New("expected an independent issue with project and issue IDs")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.mutateIssue(ctx, v, issueMutation{requireProject: true, insertOnly: true, write: func(tx *gorm.DB, item domain.Issue) error {
		return createIssueWithAssets(tx, item, images, attachments)
	}})
}

// PutIssueWithRelations saves issue, with images and attachments when it is
// new, while it holds its project's row lock. relate settles the parent and
// prerequisites against the project's relation graph as it is under that
// lock, so two concurrent saves cannot each pass on a stale graph and together
// form a cycle. An error from relate aborts the save and is returned unchanged.
func (r *IssuesRepo) PutIssueWithRelations(issue domain.Issue, images []IssueImage, attachments []IssueAttachment, relate func(*domain.Issue, []domain.Issue) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	op := issueMutation{requireProject: true, relate: relate}
	if len(images) > 0 || len(attachments) > 0 {
		op.write = func(tx *gorm.DB, item domain.Issue) error {
			return createIssueWithAssets(tx, item, images, attachments)
		}
	}
	return r.mutateIssue(context.Background(), issue, op)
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
