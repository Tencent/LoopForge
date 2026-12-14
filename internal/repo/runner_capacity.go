package repo

import (
	"context"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// runnerHasSlot serializes claims for the same runner across API replicas.
// Keep lock order consistent with deregistration: runner before task. A lease
// consumes its slot until a terminal transition or the expiry worker requeues it.
func (r *RunnersRepo) runnerHasSlot(db *gorm.DB, id string, lock bool) (bool, error) {
	q := db
	if lock {
		q = r.locking(db)
	}
	var machine runnerRow
	res := q.Select("id", "max_concurrency").Where("id = ?", id).Limit(1).Find(&machine)
	if res.Error != nil || res.RowsAffected == 0 {
		return false, res.Error
	}
	var busy int64
	err := db.Model(&runnerTaskRow{}).Where("lease_owner = ? AND status IN ?", id, []string{domain.RunnerTaskLeased, domain.RunnerTaskRunning}).Count(&busy).Error
	return busy < int64(max(1, min(32, machine.MaxConcurrency))), err
}

// RunnerTaskLoads counts targeted backlog and actual leases. Untargeted tasks
// contribute only once leased. Never read task payloads or completed history.
func (r *RunnersRepo) RunnerTaskLoads(ids []string) (map[string]int64, error) {
	return r.PoolTaskLoads(context.Background(), ids)
}

// PoolTaskLoads respects the controller's deadline even while waiting for a
// connection alongside the MySQL named lock.
func (r *RunnersRepo) PoolTaskLoads(ctx context.Context, ids []string) (map[string]int64, error) {
	loads := make(map[string]int64, len(ids))
	if len(ids) == 0 {
		return loads, nil
	}
	type counter struct {
		Target string
		N      int64
	}
	var rows []counter
	// Read both sets in one snapshot so a concurrent claim cannot disappear
	// between queries or be counted as both queued and leased.
	waiting := r.DB.Model(&runnerTaskRow{}).Select("runner_id AS target, COUNT(*) AS n").Where("runner_id IN ? AND status = ?", ids, domain.RunnerTaskQueued).Group("runner_id")
	busy := r.DB.Model(&runnerTaskRow{}).Select("lease_owner AS target, COUNT(*) AS n").Where("lease_owner IN ? AND status IN ?", ids, []string{domain.RunnerTaskLeased, domain.RunnerTaskRunning}).Group("lease_owner")
	if err := r.DB.WithContext(ctx).Raw("? UNION ALL ?", waiting, busy).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, record := range rows {
		loads[record.Target] += record.N
	}
	return loads, nil
}
