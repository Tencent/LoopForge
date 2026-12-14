package repo

import (
	"strings"
	"time"

	"gorm.io/gorm/clause"
)

// EngineInstance is a live api/worker process that can receive run-control
// interrupts. The row expires if heartbeats stop, same idea as a run lease.
type EngineInstance struct {
	InstanceID    string
	Role          string
	ControlURL    string
	WorkspaceHost string
}

// EngineInstancesRepo stores advertised worker interrupt URLs.
type EngineInstancesRepo struct {
	*deps
}

func (r *EngineInstancesRepo) HeartbeatEngineInstance(inst EngineInstance, ttl time.Duration) error {
	id := strings.TrimSpace(inst.InstanceID)
	if id == "" || ttl <= 0 {
		return ErrRunLeaseLost
	}
	now := time.Now().UTC()
	row := engineInstanceRow{
		InstanceID:    id,
		Role:          strings.TrimSpace(inst.Role),
		ControlURL:    strings.TrimRight(strings.TrimSpace(inst.ControlURL), "/"),
		WorkspaceHost: strings.TrimSpace(inst.WorkspaceHost),
		HeartbeatAt:   now,
		LeaseUntil:    now.Add(ttl),
	}
	return r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "instance_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"role", "control_url", "workspace_host", "heartbeat_at", "lease_until"}),
	}).Create(&row).Error
}

func (r *EngineInstancesRepo) DeleteEngineInstance(instanceID string) error {
	id := strings.TrimSpace(instanceID)
	if id == "" {
		return nil
	}
	return r.DB.Where("instance_id = ?", id).Delete(&engineInstanceRow{}).Error
}

// ProtectDrainingHost withdraws the process from routing while preserving
// its local checkouts for a same-host restart. An expired marker is ignored
// even if no subsequent process starts to collect it.
func (r *EngineInstancesRepo) ProtectDrainingHost(id, host string, ttl time.Duration) error {
	if err := r.HeartbeatEngineInstance(EngineInstance{InstanceID: id, WorkspaceHost: host, Role: "draining"}, ttl); err != nil {
		return err
	}
	return r.DB.Where("role = ? AND lease_until <= ?", "draining", time.Now().UTC()).Delete(&engineInstanceRow{}).Error
}

// WorkspaceHostAlive includes a short restart grace for bound workspaces.
// Draining instances are neither routable nor available for new work.
func (r *EngineInstancesRepo) WorkspaceHostAlive(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" {
		return false
	}
	var count int64
	err := r.DB.Model(&engineInstanceRow{}).
		Where("workspace_host = ? AND lease_until > ? AND role IN ?", host, time.Now().UTC(), []string{"worker", "all", "draining"}).
		Count(&count).Error
	if err != nil {
		// Unknown liveness keeps the bind: rebuilding a workspace that is
		// still alive elsewhere would drop its uncommitted work.
		return true
	}
	return count > 0
}

func (r *EngineInstancesRepo) EngineInstanceControlURL(instanceID string) string {
	id := strings.TrimSpace(instanceID)
	if id == "" {
		return ""
	}
	var row engineInstanceRow
	err := r.DB.Where("instance_id = ? AND control_url <> '' AND lease_until > ?", id, time.Now().UTC()).Take(&row).Error
	if err != nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(row.ControlURL), "/")
}

// HasLiveWorker reports whether at least one worker (or combined) process has
// a non-expired heartbeat in engine_instances.
func (r *EngineInstancesRepo) HasLiveWorker() bool {
	var count int64
	err := r.DB.Model(&engineInstanceRow{}).
		Where("lease_until > ? AND role IN ?", time.Now().UTC(), []string{"worker", "all"}).
		Count(&count).Error
	return err == nil && count > 0
}

func (r *EngineInstancesRepo) LiveWorkerControlURLs() []string {
	var rows []engineInstanceRow
	if err := r.DB.Where("control_url <> '' AND lease_until > ? AND role IN ?", time.Now().UTC(), []string{"worker", "all"}).Find(&rows).Error; err != nil {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		u := strings.TrimRight(strings.TrimSpace(row.ControlURL), "/")
		if u == "" {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}

func (r *EngineInstancesRepo) WorkspaceHostControlURL(host string) string {
	var row engineInstanceRow
	if r.DB.Where("workspace_host = ? AND control_url <> '' AND lease_until > ? AND role IN ?", host, time.Now().UTC(), []string{"worker", "all"}).Order("heartbeat_at DESC").Take(&row).Error != nil {
		return ""
	}
	return strings.TrimRight(row.ControlURL, "/")
}
