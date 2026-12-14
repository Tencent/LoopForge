package repo

import (
	"context"
	"errors"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// WithRunnerPoolLock serializes capacity decisions during API handover and
// across replicas. Never block API startup waiting for another reconciler.
func (r *RunnersRepo) WithRunnerPoolLock(ctx context.Context, pool string, work func() error) error {
	if !r.isMySQL() {
		return work()
	}
	return r.DB.WithContext(ctx).Connection(func(db *gorm.DB) (err error) {
		conn := db.Session(&gorm.Session{NewDB: true})
		name := "loopforge:osb:" + hexSHA256(pool)[:40]
		var got int
		if err = conn.Raw("SELECT GET_LOCK(?, 0)", name).Row().Scan(&got); err != nil || got != 1 {
			return err
		}
		defer func() {
			release, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var ok int
			if e := conn.WithContext(release).Raw("SELECT RELEASE_LOCK(?)", name).Row().Scan(&ok); e != nil {
				err = errors.Join(err, e)
			} else if ok != 1 {
				err = errors.Join(err, errors.New("lost Runner pool lease"))
			}
		}()
		return work()
	})
}

// OnlinePoolIDs distinguishes an empty pool from a failed presence query.
// A failed lookup must not trigger provisioning or scale-down.
func (r *RunnersRepo) OnlinePoolIDs(ctx context.Context, ids []string) (map[string]bool, error) {
	live := map[string]bool{}
	if len(ids) == 0 {
		return live, nil
	}
	// Preserve offline runners with a still-valid session as false entries.
	// Missing entries cannot resume a one-use enrollment.
	now := time.Now().UTC()
	var online []runnerRow
	err := r.DB.WithContext(ctx).Select("id", "status", "last_seen_at", "session_expires_at").Where("id IN ? AND session_token_hash <> '' AND (owner_user_id IS NULL OR owner_user_id = 0)", ids).Find(&online).Error
	for _, row := range online {
		if row.SessionExpiresAt == nil || !row.SessionExpiresAt.After(now) {
			continue
		}
		live[row.ID] = row.Status == domain.RunnerStatusOnline && row.LastSeenAt != nil && row.LastSeenAt.After(now.Add(-90*time.Second))
	}
	return live, err
}
