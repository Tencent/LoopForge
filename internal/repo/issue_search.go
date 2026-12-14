package repo

import (
	"agentflow/internal/application/issuequery"
	"agentflow/internal/domain"
	"database/sql"
	"gorm.io/gorm"
)

const issuePageOrder = "updated_at DESC, number DESC, id DESC"

// Stream the compact projection in index order. Only the page's IDs are
// retained. Legacy TAPD links have different semantics from tracker IDs.
// The dialect-specific JSON expressions only read fields without a column.
func (r *IssuesRepo) matchIssuePage(scope *gorm.DB, filter issuequery.Query, offset, limit int) ([]string, int, error) {
	fields := []string{"id", "status", "source"}
	if filter.Assignee != "" {
		fields = append(fields, "assignee_user_id", r.sqlPayloadJSONText("assigneeId"))
	}
	if filter.Q != "" {
		fields = append(fields, "number", "title", "external_id", r.sqlPayloadJSONText("tapdId"), r.sqlPayloadJSONText("externalRef.source"))
	}
	cursor, err := scope.Select(fields).Order(issuePageOrder).Rows()
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close()
	matcher := filter.Compile()
	ids := make([]string, 0, min(limit, 200))
	total := 0
	var id, status, source, title, assignee, external, tapd, provider sql.NullString
	var number, user sql.NullInt64
	targets := []any{&id, &status, &source}
	if filter.Assignee != "" {
		targets = append(targets, &user, &assignee)
	}
	if filter.Q != "" {
		targets = append(targets, &number, &title, &external, &tapd, &provider)
	}
	for cursor.Next() {
		if err := cursor.Scan(targets...); err != nil {
			return nil, 0, err
		}
		i := domain.Issue{ID: id.String, ProjectID: filter.ProjectID, Number: int(number.Int64), Title: title.String, Status: status.String, Source: source.String, AssigneeID: assignee.String, AssigneeUserID: user.Int64, TapdID: tapd.String}
		if external.String != "" || provider.Valid {
			i.ExternalRef = &domain.ExternalRef{Source: provider.String, ExternalID: external.String}
		}
		if !matcher.Matches(i) {
			continue
		}
		if total >= offset && len(ids) < limit {
			ids = append(ids, i.ID)
		}
		total++
	}
	return ids, total, cursor.Err()
}
