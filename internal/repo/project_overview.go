package repo

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

type RecentIssue struct {
	ID        string     `json:"id"`
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	Status    string     `json:"status"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

type ProjectActivity struct {
	Counts map[string]int64 `json:"counts"`
	Recent []RecentIssue    `json:"recent"`
}

// ProjectActivity reads a consistent snapshot, without materializing issue
// bodies, attachments, tasks or runs. The caller authorizes the project.
func (r *IssuesRepo) ProjectActivity(ctx context.Context, projectID string) (ProjectActivity, error) {
	out := ProjectActivity{Counts: make(map[string]int64), Recent: []RecentIssue{}}
	if projectID == "" {
		return out, errors.New("missing project")
	}
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var groups []struct {
			Status string
			Total  int64
		}
		scope := func() *gorm.DB { return tx.Model(&issueRow{}).Where("project_id = ?", projectID) }
		if err := scope().Select("status, COUNT(*) AS total").Group("status").Scan(&groups).Error; err != nil {
			return err
		}
		for _, group := range groups {
			out.Counts[group.Status] = group.Total
		}
		return scope().Select("id", "number", "title", "status", "updated_at").Order("updated_at DESC, id DESC").Limit(6).Find(&out.Recent).Error
	})
	return out, err
}

// ProjectIssueOptions keeps the room picker independent of history size. An
// exact link also has to match the current project before a room can open.
func (r *IssuesRepo) ProjectIssueOptions(ctx context.Context, projectID, id, search string, offset int) ([]RecentIssue, error) {
	items := []RecentIssue{}
	if projectID == "" || offset < 0 {
		return nil, errors.New("invalid project or offset")
	}
	q := r.DB.WithContext(ctx).Model(&issueRow{}).Where("project_id = ?", projectID)
	if id != "" {
		q = q.Where("id = ?", id)
	} else if search != "" {
		// INSTR treats percent and underscore literally in both SQLite and MySQL.
		if n, err := strconv.Atoi(strings.TrimPrefix(search, "#")); err == nil && n > 0 {
			q = q.Where("(number = ? OR INSTR(LOWER(title),LOWER(?)) > 0)", n, search)
		} else {
			q = q.Where("INSTR(LOWER(title),LOWER(?)) > 0", search)
		}
	}
	err := q.Select("id", "number", "title", "status", "updated_at").Order("updated_at DESC, id DESC").Offset(offset).Limit(21).Find(&items).Error
	return items, err
}
