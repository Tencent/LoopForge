package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// ---------- Tasks ----------

func (r *TasksRepo) Tasks() []domain.Task {
	out := payloadList[domain.Task](r.DB, "tasks", "")
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// LatestTaskForRun uses idx_tasks_run. Compare payload timestamps just as
// Tasks does, even on stores where created_at has lower precision.
func (r *TasksRepo) LatestTaskForRun(runID string) (domain.Task, bool) {
	return r.latestTaskForRun(r.DB, runID)
}

func (r *TasksRepo) latestTaskForRun(tx *gorm.DB, runID string) (domain.Task, bool) {
	if runID == "" {
		return domain.Task{}, false
	}
	var latest domain.Task
	found := false
	for _, task := range payloadList[domain.Task](tx.Select("payload"), "tasks", "run_id = ?", runID) {
		// A case-insensitive database collation can also return near matches.
		if task.RunID == runID && (!found || task.CreatedAt.After(latest.CreatedAt)) {
			latest, found = task, true
		}
	}
	return latest, found
}

func (r *TasksRepo) Task(id string) (domain.Task, bool) {
	task, found, err := r.ReadTask(id)
	return task, found && err == nil
}

// ReadTask distinguishes a deleted link from an unavailable task. Use the
// payload timestamp for comparisons even on stores with coarse SQL timestamps.
func (r *TasksRepo) ReadTask(id string) (domain.Task, bool, error) {
	var row payloadRow
	err := r.DB.Table("tasks").Select("payload").Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Task{}, false, nil
	}
	if err != nil {
		return domain.Task{}, false, err
	}
	var task domain.Task
	if err := json.Unmarshal(row.Payload, &task); err != nil {
		return domain.Task{}, false, err
	}
	return task, true, nil
}

// ReleaseTaskReservation removes an unstarted dispatch so it can be retried.
func (r *TasksRepo) ReleaseTaskReservation(id string) error {
	return r.DB.Where("id = ? AND status = ? AND COALESCE(run_id, '') = ''", id, "queued").Delete(&taskRow{}).Error
}

func (r *TasksRepo) PutTask(v domain.Task) error {
	now := time.Now().UTC()
	if old, ok := r.Task(v.ID); ok {
		v.CreatedAt = old.CreatedAt
	} else {
		v.CreatedAt = now
	}
	v.UpdatedAt = now
	return upsert(r.DB, "tasks", map[string]any{
		"id": v.ID, "issue_id": v.IssueID, "run_id": v.RunID, "status": v.Status,
		"payload": mustJSON(v), "created_at": timePtr(v.CreatedAt), "updated_at": timePtr(v.UpdatedAt),
	})
}

// UpdateTaskStatus reconciles an existing task without re-creating it if its
// issue and execution history were deleted in the meantime.
func (r *TasksRepo) UpdateTaskStatus(v domain.Task, status string) error {
	v.Status, v.UpdatedAt = status, time.Now().UTC()
	return r.DB.Model(&taskRow{}).Where("id = ? AND issue_id = ? AND COALESCE(run_id, '') = ?", v.ID, v.IssueID, v.RunID).
		Updates(map[string]any{"status": v.Status, "payload": mustJSON(v), "updated_at": timePtr(v.UpdatedAt)}).Error
}

// createTask uses the task's primary key as the cross-instance idempotency key.
func (r *TasksRepo) createTask(tx *gorm.DB, v domain.Task) (domain.Task, bool, error) {
	if strings.TrimSpace(v.ID) == "" || strings.TrimSpace(v.IssueID) == "" {
		return domain.Task{}, false, fmt.Errorf("task id and issue id are required")
	}
	now := time.Now().UTC()
	v.CreatedAt, v.UpdatedAt = now, now
	created, err := insertIgnore(tx, "tasks", map[string]any{
		"id": v.ID, "issue_id": v.IssueID, "run_id": v.RunID, "status": v.Status,
		"payload": mustJSON(v), "created_at": timePtr(v.CreatedAt), "updated_at": timePtr(v.UpdatedAt),
	})
	if err == nil && created {
		return v, true, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrDuplicatedKey) {
		return domain.Task{}, false, err
	}
	existing, ok := payloadOne[domain.Task](tx, "tasks", v.ID)
	if !ok {
		return domain.Task{}, false, fmt.Errorf("task reservation was not persisted")
	}
	return existing, false, nil
}

// deleteIssueTasks participates in the issue deletion transaction.
func (r *TasksRepo) deleteIssueTasks(tx *gorm.DB, issueID string) error {
	return tx.Where("issue_id = ?", issueID).Delete(&taskRow{}).Error
}

// IssueHasTasks reports whether the issue was ever dispatched: every LOOP
// dispatch reserves a Task first, and nothing else creates one.
func (r *TasksRepo) IssueHasTasks(issueID string) (bool, error) {
	var n int64
	if err := r.DB.Model(&taskRow{}).Where("issue_id = ?", issueID).Limit(1).Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

// IssueIDsWithTasks uses the issue index and only reads distinct issue IDs.
func (r *TasksRepo) IssueIDsWithTasks(issueIDs []string) (map[string]bool, error) {
	out := make(map[string]bool)
	for batch := range slices.Chunk(issueIDs, 500) {
		var ids []string
		if err := r.DB.Model(&taskRow{}).Where("issue_id IN ?", batch).Distinct().Pluck("issue_id", &ids).Error; err != nil {
			return nil, err
		}
		for _, id := range ids {
			out[id] = true
		}
	}
	return out, nil
}
