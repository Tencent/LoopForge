package repo

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// A lease renewal updates the primary key and then the lease index, while the
// expiry sweep used to lock the lease index range and then wait for primary-key
// locks, so MySQL could detect a deadlock and roll the renewal back with error
// 1213. The sweep now skips rows another transaction holds: it never waits for
// the renewal's primary-key lock, and a task that is being renewed cannot be
// expired underneath the runner. This holds a row lock like a renewal does and
// asserts the sweep returns immediately, leaves the locked row alone and still
// processes the others.
func TestMySQLRunnerTaskExpirySkipsRowsHeldByRenewal(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.DB.Dialector.Name() != "mysql" {
		t.Skip("needs MySQL/MariaDB")
	}

	suffix := time.Now().UTC().UnixNano()
	heldID := fmt.Sprintf("lock-held-%d", suffix)
	freeID := fmt.Sprintf("lock-free-%d", suffix)
	defer func() {
		_ = s.DB.Exec(`DELETE FROM runner_tasks WHERE id IN (?, ?)`, heldID, freeID)
	}()
	expired := time.Now().UTC().Add(-time.Hour)
	for _, id := range []string{heldID, freeID} {
		row := runnerTaskRow{
			ID: id, RunnerID: "lock-runner", Provider: "codebuddy",
			Status: domain.RunnerTaskRunning, LeaseOwner: "lock-runner", LeaseUntil: &expired,
			Attempt: 1, MaxAttempts: 3, Created: &expired, Updated: &expired,
		}
		if err := s.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}

	// A separate connection holds the primary-key lock, as an in-flight
	// RenewRunnerTaskLease does between its SELECT FOR UPDATE and UPDATE.
	sqlDB, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	ctx := context.Background()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var got string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM runner_tasks WHERE id = ? FOR UPDATE`, heldID).Scan(&got); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := s.ExpireRunnerTasks(time.Now().UTC())
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("expiry sweep failed: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("expiry sweep waited for a row locked by a lease renewal; it must skip locked rows")
	}

	var heldStatus, freeStatus string
	if err := s.DB.Raw(`SELECT status FROM runner_tasks WHERE id = ?`, heldID).Scan(&heldStatus).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Raw(`SELECT status FROM runner_tasks WHERE id = ?`, freeID).Scan(&freeStatus).Error; err != nil {
		t.Fatal(err)
	}
	if heldStatus != domain.RunnerTaskRunning {
		t.Fatalf("held row state = %q, want it left untouched for the renewal", heldStatus)
	}
	if freeStatus != domain.RunnerTaskQueued {
		t.Fatalf("free row state = %q, want it recovered to %q", freeStatus, domain.RunnerTaskQueued)
	}
}
