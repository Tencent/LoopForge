package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// ErrCancellationBusy reports that a cancellation write could not be
// confirmed within its lock retry budget.
var ErrCancellationBusy = errors.New("cancellation write is busy")

// retryCancellationWrite retries only writes that returned a MySQL lock
// error. Callers must complete the rollback before another attempt: 1205
// can roll back only the blocked statement, while 1213 rolls back the
// whole transaction. The deadline also caps MySQL's default 50s lock wait;
// the first attempt gives up inside the SQL driver (rather than in gorm) so
// it never runs on while an HTTP response is being written.
func (d *deps) retryCancellationWrite(write func(*gorm.DB) error) error {
	if !d.isMySQL() {
		return write(d.DB)
	}
	if _, ok := d.DB.ConnPool.(*sql.Tx); ok {
		// Callers inside a transaction retry the whole transaction instead.
		return write(d.DB)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	db := d.DB.WithContext(ctx)
	const attempts = 3
	var err error
	for attempt := 1; attempt <= attempts; attempt++ {
		err = write(db)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			break
		}
		var sqlErr *mysql.MySQLError
		if !errors.As(err, &sqlErr) || (sqlErr.Number != 1205 && sqlErr.Number != 1213) {
			return err
		}
		if attempt == attempts {
			break
		}
		select {
		case <-time.After(time.Duration(attempt) * 25 * time.Millisecond):
		case <-ctx.Done():
			return fmt.Errorf("%w: %w", ErrCancellationBusy, err)
		}
	}
	return fmt.Errorf("%w: %w", ErrCancellationBusy, err)
}
