package repo

import (
	"context"
	"time"

	"agentflow/internal/domain"
)

type DeliveryFilter struct {
	ProjectID, RunID, BotID, Status string
	Since                           time.Time
	Limit, Offset                   int
}

// NotificationDeliveryPage projects only fields needed for diagnostics.
// Filter before limiting so older runs are still discoverable.
func (r *NotificationsRepo) NotificationDeliveryPage(ctx context.Context, f DeliveryFilter) ([]domain.NotificationDelivery, bool, error) {
	q := r.DB.WithContext(ctx).Where("project_id = ?", f.ProjectID)
	if f.RunID != "" {
		q = q.Where("run_id = ?", f.RunID)
	}
	if f.BotID != "" {
		q = q.Where("bot_id = ?", f.BotID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if !f.Since.IsZero() {
		q = q.Where("created_at >= ?", f.Since.UTC())
	}
	var items []domain.NotificationDelivery
	err := q.Select("id, project_id, bot_id, run_id, node_id, event_type, source_type, target_type, target_name, status, attempts, created_at, sent_at, report_state, receipt_source").
		Order("created_at DESC, id DESC").Offset(f.Offset).Limit(f.Limit + 1).Find(&items).Error
	if err != nil {
		return nil, false, err
	}
	more := len(items) > f.Limit
	if more {
		items = items[:f.Limit]
	}
	return items, more, nil
}
