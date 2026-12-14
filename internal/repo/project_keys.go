package repo

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"gorm.io/gorm"
)

var projectKeyWrites sync.Mutex

// Stage row and membership changes in parallel. Only claiming a new issue
// namespace needs a database-wide decision. Check immediately before commit,
// after acquiring all row locks. A rejected claim rolls the entire write back.
func (r *ProjectsRepo) withProjectKeyTx(v domain.Project, save func(*gorm.DB, *projectRow) error) error {
	if !domain.HasVisibleText(v.Key) || utf8.RuneCountInString(v.Key) > domain.MaxProjectKeyLength {
		return errors.New("invalid project key")
	}
	write := func(tx *gorm.DB, claim func(*gorm.DB) error) error {
		var previous projectRow
		if err := save(tx, &previous); err != nil {
			return err
		}
		// Existing duplicate keys remain editable without competing for a claim.
		if previous.ID != "" && strings.EqualFold(strings.TrimSpace(previous.ProjectKey), v.Key) {
			return nil
		}
		if claim != nil {
			if err := claim(tx); err != nil {
				return err
			}
		}
		return checkProjectKey(tx, v)
	}
	if !r.isMySQL() {
		projectKeyWrites.Lock()
		defer projectKeyWrites.Unlock()
		return r.DB.Transaction(func(tx *gorm.DB) error { return write(tx, nil) })
	}
	return withMySQLWriteLock(r.DB, "project-keys", func(conn *gorm.DB, acquire func(*gorm.DB) error) error {
		// The final read must see the previous claimant's commit even if an
		// earlier membership query established a snapshot. The primary key
		// arbitrates simultaneous inserts of the same ID.
		return conn.Transaction(func(tx *gorm.DB) error {
			return write(tx, acquire)
		}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	})
}

// Number allocation needs the lock before its first read, unlike project claims.
func serializedMySQLWrite(db *gorm.DB, scope string, save func(*gorm.DB) error) error {
	return withMySQLWriteLock(db, scope, func(conn *gorm.DB, acquire func(*gorm.DB) error) error {
		if err := acquire(conn); err != nil {
			return err
		}
		return conn.Transaction(save)
	})
}

// A named lock belongs to a connection, not a transaction. Pass the connection
// or its active transaction to acquire, and release only after commit/rollback.
func withMySQLWriteLock(db *gorm.DB, scope string, work func(*gorm.DB, func(*gorm.DB) error) error) error {
	return db.Connection(func(conn *gorm.DB) error {
		const key = "SHA2(CONCAT('lf:', DATABASE(),':', ?),256)"
		physical, ok := conn.Statement.ConnPool.(*sql.Conn)
		if !ok {
			return errors.New("serialization requires a dedicated connection")
		}
		held := false
		defer func() {
			if !held {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if _, err := physical.ExecContext(ctx, "DO RELEASE_LOCK("+key+")", scope); err != nil {
				_ = physical.Raw(func(any) error { return driver.ErrBadConn })
			}
		}()
		return work(conn, func(q *gorm.DB) error {
			if held {
				return nil
			}
			var got sql.NullInt64
			if err := q.Statement.ConnPool.QueryRowContext(q.Statement.Context, "SELECT GET_LOCK("+key+", 5)", scope).Scan(&got); err != nil {
				// The server may have granted the lock before the client lost the reply.
				held = true
				return err
			}
			if !got.Valid || got.Int64 != 1 {
				return apperr.New(apperr.Conflict, "项目正在保存，请重试")
			}
			held = true
			return nil
		})
	})
}

type ProjectKeyConflict struct {
	Key, OwnerName string
}

func (e *ProjectKeyConflict) Error() string { return "项目 Key " + e.Key + " 已被占用" }
func checkProjectKey(tx *gorm.DB, v domain.Project) error {
	// An archived project still owns its issue namespace. Do not load its
	// payload, users, credentials or membership list to check the prefix.
	var conflict projectRow
	err := tx.Select("id", "name").Where("id <> ? AND UPPER(TRIM(project_key)) = ?", v.ID, v.Key).Take(&conflict).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return &ProjectKeyConflict{Key: v.Key, OwnerName: conflict.Name}
}
