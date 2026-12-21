package repo

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// Use a dedicated test database: the sweep covers all runners.
func openRunnerExpiryMySQL(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

// Hold primary keys as a claim and a renewal would, and require both scans
// to make progress before those locks are released.
func TestMySQLRunnerTaskExpirySkipsLockedTasks(t *testing.T) {
	s := openRunnerExpiryMySQL(t)

	now := time.Now().UTC()
	old := now.Add(-3 * time.Minute)
	prefix := fmt.Sprintf("expiry-%d-", now.UnixNano())
	defer s.DB.Exec("DELETE FROM runner_tasks WHERE id LIKE ?", prefix+"%")
	// A missing runner makes the old queued tasks eligible for failure.
	runnerID := prefix + "missing"
	for _, name := range []string{"held", "free"} {
		rows := []runnerTaskRow{
			{
				ID: prefix + name + "-queued", RunnerID: runnerID, Provider: prefix,
				Status: domain.RunnerTaskQueued, Created: &old, Updated: &old,
			},
			{
				ID: prefix + name + "-running", RunnerID: runnerID, Provider: prefix,
				Status: domain.RunnerTaskRunning, LeaseOwner: runnerID, LeaseUntil: &old,
				Attempt: 1, MaxAttempts: 2, Created: &old, Updated: &old,
			},
		}
		if err := s.DB.Create(&rows).Error; err != nil {
			t.Fatal(err)
		}
	}

	holder := s.DB.Begin()
	if holder.Error != nil {
		t.Fatal(holder.Error)
	}
	defer holder.Rollback()
	// Point lookups avoid a full scan locking the control rows on small tables.
	for _, suffix := range []string{"held-queued", "held-running"} {
		var id string
		if err := holder.Raw("SELECT id FROM runner_tasks WHERE id = ? FOR UPDATE", prefix+suffix).Row().Scan(&id); err != nil {
			t.Fatal(err)
		}
	}

	check := func(name, queued, running string) {
		t.Helper()
		for suffix, want := range map[string]string{"-queued": queued, "-running": running} {
			id := prefix + name + suffix
			task, ok := s.RunnerTask(id)
			if !ok || task.Status != want {
				t.Fatalf("%s status=%q, want %q", id, task.Status, want)
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := newStore(s.DB.WithContext(ctx)).ExpireRunnerTasks(now); err != nil {
		t.Fatalf("sweep while locked: %v", err)
	}
	check("held", domain.RunnerTaskQueued, domain.RunnerTaskRunning)
	check("free", domain.RunnerTaskFailed, domain.RunnerTaskQueued)

	if err := holder.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.ExpireRunnerTasks(now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	check("held", domain.RunnerTaskFailed, domain.RunnerTaskQueued)
}

// SKIP LOCKED alone cannot skip a dispatch index gap. Requeue a second task
// of the same provider between the claim's locking read and its lease update.
func TestMySQLRunnerTaskExpiryDuringClaim(t *testing.T) {
	s := openRunnerExpiryMySQL(t)
	now := time.Now().UTC()
	old := now.Add(-3 * time.Minute)
	prefix := fmt.Sprintf("requeue-%d-", now.UnixNano())
	defer s.DB.Exec("DELETE FROM runner_tasks WHERE id LIKE ?", prefix+"%")
	rows := []runnerTaskRow{
		{
			ID: prefix + "a", Provider: prefix, RunnerID: prefix, Status: domain.RunnerTaskQueued,
			Created: &old, Updated: &old,
		},
		{
			ID: prefix + "b", Provider: prefix, RunnerID: prefix, Status: domain.RunnerTaskRunning,
			LeaseOwner: prefix, LeaseUntil: &old, Attempt: 1, MaxAttempts: 2, Created: &old, Updated: &old,
		},
	}
	if err := s.DB.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}

	// The callback runs synchronously on this test store only. The sweep uses
	// another connection and must finish while the claim still holds its locks.
	swept := false
	var sweepErr error
	err := s.DB.Callback().Update().Before("gorm:update").Register("test:sweep_during_claim", func(tx *gorm.DB) {
		if swept || tx.Statement.Table != "runner_tasks" {
			return
		}
		swept = true
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, sweepErr = newStore(s.DB.WithContext(ctx)).ExpireRunnerTasks(now)
	})
	if err != nil {
		t.Fatal(err)
	}
	task, ok, err := s.ClaimRunnerTask(prefix, []string{prefix}, now, time.Minute)
	if !swept || sweepErr != nil {
		t.Fatalf("sweep during claim: ran=%v err=%v", swept, sweepErr)
	}
	if err != nil || !ok || task.ID != rows[0].ID || task.Status != domain.RunnerTaskLeased || task.Attempt != 1 {
		t.Fatalf("claim: id=%q status=%q attempt=%d err=%v", task.ID, task.Status, task.Attempt, err)
	}
	other, ok := s.RunnerTask(rows[1].ID)
	if !ok || other.Status != domain.RunnerTaskQueued || other.LeaseUntil != nil {
		t.Fatalf("expired task: status=%q lease=%v", other.Status, other.LeaseUntil)
	}
}

// A locking sort can take the dispatch index and primary key in opposite
// orders across pollers. While one lease update is paused, another runner
// must be able to claim the next task without waiting on the first task.
func TestMySQLRunnerTaskClaimLocksOnlySelectedTask(t *testing.T) {
	s := openRunnerExpiryMySQL(t)
	now := time.Now().UTC()
	old := now.Add(-time.Second)
	prefix := fmt.Sprintf("poll-%d-", now.UnixNano())
	defer s.DB.Exec("DELETE FROM runner_tasks WHERE id LIKE ?", prefix+"%")
	rows := []runnerTaskRow{
		{ID: prefix + "a", Provider: prefix, RunnerID: prefix + "first", Status: domain.RunnerTaskQueued, Created: &old, Updated: &old},
		{ID: prefix + "b", Provider: prefix, Status: domain.RunnerTaskQueued, Created: &now, Updated: &now},
	}
	if err := s.DB.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}

	var second domain.RunnerTask
	var secondErr error
	polling := false
	err := s.DB.Callback().Update().Before("gorm:update").Register("test:concurrent_claim", func(tx *gorm.DB) {
		if polling || tx.Statement.Table != "runner_tasks" {
			return
		}
		polling = true
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		second, _, secondErr = newStore(s.DB.WithContext(ctx)).ClaimRunnerTask(prefix+"second", []string{prefix}, now, time.Minute)
	})
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := s.ClaimRunnerTask(prefix+"first", []string{prefix}, now, time.Minute)
	if err != nil || first.ID != rows[0].ID || first.Attempt != 1 {
		t.Fatalf("first claim: id=%q attempt=%d err=%v", first.ID, first.Attempt, err)
	}
	if secondErr != nil || second.ID != rows[1].ID || second.Attempt != 1 {
		t.Fatalf("second claim: id=%q attempt=%d err=%v", second.ID, second.Attempt, secondErr)
	}
}
