package repo

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"
)

// Project keys prefix every platform requirement (<KEY>-<number>), so two
// projects must never share one. The uniqueness check reads the whole project
// set and then writes the row, which is not atomic on its own: concurrent
// callers (MCP, assistant, scripts) could all pass the check and save the same
// key. LockProjectKeys serializes that check-and-write window across every
// control-plane instance, the same way LockIntegration serializes merges.
const projectKeysLockName = "agentflow:projects:keys"

// localProjectKeysLock backs LockProjectKeys on sqlite, which only ever serves
// one process. The lock is process-wide by design: project writes are rare and
// a single lock keeps the check-and-write window honest.
var localProjectKeysLock sync.Mutex

// LockProjectKeys serializes project key validation and writes across every
// control-plane instance. On MySQL it holds a named lock on a dedicated
// connection, so the lock also ends if the holder dies. The returned release
// function is idempotent and safe to defer.
func (r *ProjectsRepo) LockProjectKeys(ctx context.Context, wait time.Duration) (func(), error) {
	if !r.isMySQL() {
		localProjectKeysLock.Lock()
		var once sync.Once
		return func() { once.Do(localProjectKeysLock.Unlock) }, nil
	}
	db, err := r.DB.DB()
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	var got sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, ?)", projectKeysLockName, int(wait/time.Second)).Scan(&got); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if !got.Valid || got.Int64 != 1 {
		_ = conn.Close()
		return nil, fmt.Errorf("等待项目 Key 校验锁超时（%s）", wait)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			_, _ = conn.ExecContext(context.Background(), "SELECT RELEASE_LOCK(?)", projectKeysLockName)
			_ = conn.Close()
		})
	}, nil
}
