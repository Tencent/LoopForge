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

// Keep the check and commit on the same connection. A second connection
// while holding GET_LOCK can exhaust the pool under concurrent creates.
// Named locks are database scoped here and protect the interval in which
// there is no row to lock. Existing duplicate keys remain editable.
func (r *ProjectsRepo) withProjectKeyTx(save func(*gorm.DB) error) error {
	if !r.isMySQL() {
		projectKeyWrites.Lock()
		defer projectKeyWrites.Unlock()
		return r.DB.Transaction(save)
	}
	return serializedMySQLWrite(r.DB, "project-keys", save)
}

func serializedMySQLWrite(db *gorm.DB, scope string, save func(*gorm.DB) error) error {
	return db.Connection(func(conn *gorm.DB) error {
		var got sql.NullInt64
		const key = "SHA2(CONCAT('lf:', DATABASE(),':', ?),256)"
		physical, ok := conn.Statement.ConnPool.(*sql.Conn)
		if !ok {
			return errors.New("serialization requires a dedicated connection")
		}
		if err := physical.QueryRowContext(conn.Statement.Context, "SELECT GET_LOCK("+key+", 5)", scope).Scan(&got); err != nil {
			return err
		}
		if !got.Valid || got.Int64 != 1 {
			return apperr.New(apperr.Conflict, "项目正在保存，请重试")
		}
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			// Connection's cleanup must not inherit the cancelled request.
			if _, err := physical.ExecContext(ctx, "DO RELEASE_LOCK("+key+")", scope); err != nil {
				_ = physical.Raw(func(any) error { return driver.ErrBadConn })
			}
		}()
		return conn.Transaction(save)
	})
}

type ProjectKeyConflict struct {
	Key, OwnerName string
}

func (e *ProjectKeyConflict) Error() string { return "项目 Key " + e.Key + " 已被占用" }
func checkProjectKey(tx *gorm.DB, v domain.Project, existing *projectRow) error {
	if !domain.HasVisibleText(v.Key) || utf8.RuneCountInString(v.Key) > domain.MaxProjectKeyLength {
		return errors.New("invalid project key")
	}
	if existing.ID != "" && strings.EqualFold(strings.TrimSpace(existing.ProjectKey), v.Key) {
		return nil
	}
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
