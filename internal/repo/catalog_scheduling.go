package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"

	"gorm.io/gorm"
)

// ---------- Sync config / Schedule jobs ----------

func (r *CatalogRepo) SyncConfig() domain.SyncConfig {
	cfg, _ := payloadOne[domain.SyncConfig](r.DB, "sync_config", mysqlSyncConfigID)
	return cfg
}

func (r *CatalogRepo) PutSyncConfig(cfg domain.SyncConfig) error {
	current := r.SyncConfig()
	cfg.PlaybookSeedRev = current.PlaybookSeedRev
	return upsert(r.DB, "sync_config", map[string]any{
		"id": mysqlSyncConfigID, "payload": mustJSON(cfg), "updated_at": timePtr(time.Now().UTC()),
	})
}

func (r *CatalogRepo) ScheduleJobs() []domain.ScheduleJob {
	out := payloadList[domain.ScheduleJob](r.DB, "schedule_jobs", "")
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (r *CatalogRepo) ScheduleJob(id string) (domain.ScheduleJob, bool) {
	return payloadOne[domain.ScheduleJob](r.DB, "schedule_jobs", id)
}

func (r *CatalogRepo) PutScheduleJob(v domain.ScheduleJob) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row scheduleJobRow
		var old domain.ScheduleJob
		err := r.locking(tx).Where("id = ?", v.ID).First(&row).Error
		if err == nil {
			if err := json.Unmarshal(row.Payload, &old); err != nil {
				return err
			}
		} else if err != gorm.ErrRecordNotFound {
			return err
		}
		if !(old.LastStatus == "running" && v.LastStatus != "running") {
			if err := r.notifications.validateNotificationBindings(tx, v.ProjectID, v.Notifications, true); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		if old.ID != "" {
			v.CreatedAt = old.CreatedAt
		} else {
			v.CreatedAt = now
		}
		v.UpdatedAt = now
		v.NextRunAt = nil
		if v.Enabled && (old.ID == "" || !old.Enabled) {
			v.EnabledAt = now
		} else {
			v.EnabledAt = old.EnabledAt
		}
		if strings.TrimSpace(v.Cron) == "" && v.IntervalSec < 30 {
			v.IntervalSec = 30
		}
		v.NotificationSnapshot = domain.CloneNotificationBindings(old.NotificationSnapshot)
		if v.LastStatus == "running" && (old.LastStatus != "running" || old.LastRunAt.UnixMilli() != v.LastRunAt.UnixMilli()) {
			v.NotificationSnapshot = domain.CloneNotificationBindings(v.Notifications)
		}
		enabled := 0
		if v.Enabled {
			enabled = 1
		}
		if err := upsert(tx, "schedule_jobs", map[string]any{"id": v.ID, "name": v.Name, "enabled": enabled, "payload": mustJSON(v), "updated_at": timePtr(v.UpdatedAt)}); err != nil {
			return err
		}
		trigger := map[string]string{"success": "succeeded", "failed": "failed"}[v.LastStatus]
		if old.ID != "" && old.LastStatus == "running" && trigger != "" && !v.LastRunAt.IsZero() {
			result := v.NotificationResult
			if result == "" {
				result = v.LastAssistantMessage
			}
			return r.notifications.enqueueTaskNotifications(tx, "schedule_job", v.ID, v.ProjectID, v.Name, trigger, v.LastRunAt, old.NotificationSnapshot, result, v.LastError, locale.Language(v.Language))
		}
		return nil
	})
}

// SetScheduleJobEnabled flips only a job's enabled flag, leaving its
// configuration and the outcome of a run in progress untouched.
func (r *CatalogRepo) SetScheduleJobEnabled(id string, enabled bool) (domain.ScheduleJob, error) {
	var out domain.ScheduleJob
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var row scheduleJobRow
		if err := r.locking(tx).Where("id = ?", id).First(&row).Error; err != nil {
			return err
		}
		if err := json.Unmarshal(row.Payload, &out); err != nil {
			return err
		}
		now := time.Now().UTC()
		if enabled && !out.Enabled {
			out.EnabledAt = now
		}
		out.Enabled = enabled
		out.UpdatedAt = now
		out.NextRunAt = nil
		flag := 0
		if enabled {
			flag = 1
		}
		return tx.Model(&row).Updates(map[string]any{"enabled": flag, "payload": mustJSON(out), "updated_at": timePtr(out.UpdatedAt)}).Error
	})
	return out, err
}

// ErrScheduleJobChanged reports that the stored job no longer matches what
// the caller checked, e.g. it was edited or moved to another project.
var ErrScheduleJobChanged = errors.New("任务已被其他人修改或移动，请刷新后重试")

// DisableScheduleJob turns the job off only if unchanged accepts the row as
// it is stored now, checked under the row lock, and returns the stored job.
// Nothing else in the row is touched.
func (r *CatalogRepo) DisableScheduleJob(id string, unchanged func(current domain.ScheduleJob) bool) (domain.ScheduleJob, error) {
	var current domain.ScheduleJob
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var row scheduleJobRow
		err := r.locking(tx).Where("id = ?", id).First(&row).Error
		if err == gorm.ErrRecordNotFound {
			return ErrScheduleJobChanged
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(row.Payload, &current); err != nil {
			return err
		}
		if !unchanged(current) {
			return ErrScheduleJobChanged
		}
		current.Enabled = false
		current.UpdatedAt = time.Now().UTC()
		return tx.Model(&row).Updates(map[string]any{"enabled": 0, "payload": mustJSON(current), "updated_at": timePtr(current.UpdatedAt)}).Error
	})
	if err != nil {
		return domain.ScheduleJob{}, err
	}
	return current, nil
}

func (r *CatalogRepo) DeleteScheduleJob(id string) error {
	if _, ok := r.ScheduleJob(id); !ok {
		return fmt.Errorf("schedule job not found")
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("schedule_job_executions").Where("job_id = ?", id).Delete(nil).Error; err != nil {
			return err
		}
		if err := tx.Where("job_id = ?", id).Delete(&scheduleJobExecutionStatRow{}).Error; err != nil {
			return err
		}
		return tx.Table("schedule_jobs").Where("id = ?", id).Delete(nil).Error
	})
}
