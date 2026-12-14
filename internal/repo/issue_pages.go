package repo

import (
	"context"
	"errors"

	"agentflow/internal/application/issuequery"
	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// ProjectIssuePage uses a single read transaction so concurrent arrivals do
// not change the offset between the total and the requested page. Only this
// page's payloads are decoded. The caller is responsible for project access.
func (r *IssuesRepo) ProjectIssuePage(ctx context.Context, projectID string, offset, limit int) ([]domain.Issue, int, error) {
	return r.SearchProjectIssues(ctx, issuequery.Query{ProjectID: projectID}, offset, limit)
}

// SearchProjectIssues takes a single consistent snapshot for matching, counting
// and loading the requested records. A large attachment or audit history on an
// off-page issue must not be transferred to the API process.
func (r *IssuesRepo) SearchProjectIssues(ctx context.Context, filter issuequery.Query, offset, limit int) ([]domain.Issue, int, error) {
	projectID := filter.ProjectID
	if projectID == "" || offset < 0 || limit <= 0 {
		return nil, 0, errors.New("invalid issue page")
	}
	var total int64
	var rows []issueRow
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope := func() *gorm.DB {
			q := tx.Model(&issueRow{}).Where("project_id = ?", projectID)
			// Retain the exact ID match even for case-insensitive MySQL collations.
			if r.isMySQL() {
				q = q.Where("BINARY project_id = ?", projectID)
			}
			return q
		}
		if filter.Q != "" || filter.Source != "" || filter.Status != "" || filter.Assignee != "" {
			ids, n, err := r.matchIssuePage(scope(), filter, offset, limit)
			total = int64(n)
			if err != nil || len(ids) == 0 {
				return err
			}
			return scope().Select("id", "assignee_user_id", "payload").Where("id IN ?", ids).Order(issuePageOrder).Find(&rows).Error
		}
		if err := scope().Count(&total).Error; err != nil || int64(offset) >= total {
			return err
		}
		return scope().Select("id", "assignee_user_id", "payload").Order(issuePageOrder).Limit(limit).Offset(offset).Find(&rows).Error
	})
	if err != nil {
		return nil, 0, err
	}
	items := make([]domain.Issue, 0, len(rows))
	for _, row := range rows {
		var issue domain.Issue
		if err := jsonUnmarshal(row.Payload, &issue); err != nil {
			return nil, 0, err
		}
		if issue.ProjectID != projectID || issue.ID != row.ID {
			return nil, 0, errors.New("issue scope does not match stored payload")
		}
		issue.AssigneeUserID = 0
		if row.AssigneeUserID != nil {
			issue.AssigneeUserID = *row.AssigneeUserID
		}
		items = append(items, issue)
	}
	return items, int(total), nil
}

// IssueTaskStates is the minimal input for issueStatusFromLatestTask. Fetch
// complete data under the normal patch lock only if a task changed the issue.
func (r *IssuesRepo) IssueTaskStates(ids []string) ([]domain.Issue, error) {
	out := make([]domain.Issue, 0, len(ids))
	for start := 0; start < len(ids); start += 500 {
		var rows []struct{ ID, Status, Source, LatestTaskID, DeliveryState, ExternalState string }
		err := r.DB.Table("issues").Select("id", "status", "source",
			r.sqlPayloadJSONText("latestTaskId")+" AS latest_task_id",
			r.sqlPayloadJSONText("deliveryState")+" AS delivery_state",
			r.sqlPayloadJSONText("externalRef.externalState")+" AS external_state").
			Where("id IN ?", ids[start:min(start+500, len(ids))]).Find(&rows).Error
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			issue := domain.Issue{ID: row.ID, Status: row.Status, Source: row.Source, LatestTaskID: row.LatestTaskID, DeliveryState: row.DeliveryState}
			if row.ExternalState != "" {
				issue.ExternalRef = &domain.ExternalRef{ExternalState: row.ExternalState}
			}
			out = append(out, issue)
		}
	}
	return out, nil
}
