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

// Use a disposable MySQL database. Expiry checks the entire queue, so keep
// the test clock in the past and give each case its own provider and runner.
func TestMySQLRunnerTaskExpiryLocks(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	now := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	old := now.Add(-time.Hour)

	// Pause one transaction just after it locks its candidates. Run the other
	// on a separate connection before allowing the first UPDATE to proceed.
	overlap := func(t *testing.T, first, second func()) {
		t.Helper()
		const hook = "test:overlap_runner_task_updates"
		entered := false
		updates := s.DB.Callback().Update()
		if err := updates.Before("gorm:update").Register(hook, func(tx *gorm.DB) {
			if tx.Statement.Table == "runner_tasks" && !entered {
				entered = true
				second()
			}
		}); err != nil {
			t.Fatal(err)
		}
		defer updates.Remove(hook)
		first()
		if !entered {
			t.Fatal("transactions did not overlap")
		}
	}

	// Both orders must work: a claim inserts a lease, and expiry inserts a
	// queued task into the same provider's dispatch range.
	for _, order := range []string{"claim first", "sweep first"} {
		t.Run(order, func(t *testing.T) {
			prefix := fmt.Sprintf("sweep-%d", time.Now().UnixNano())
			expired, queued := prefix+"-a", prefix+"-b"
			rows := []runnerTaskRow{
				{ID: expired, RunnerID: prefix, Provider: prefix, Status: domain.RunnerTaskLeased,
					LeaseOwner: prefix, LeaseUntil: &old, Attempt: 1, MaxAttempts: 2, Created: &old, Updated: &old},
				{ID: queued, RunnerID: prefix, Provider: prefix, Status: domain.RunnerTaskQueued,
					MaxAttempts: 1, Created: &old, Updated: &old},
			}
			if err := s.DB.Create(&rows).Error; err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.DB.Where("id IN ?", []string{expired, queued}).Delete(&runnerTaskRow{}) })

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			store := newStore(s.DB.WithContext(ctx))
			claim := func() {
				task, ok, err := store.ClaimRunnerTask(prefix, []string{prefix}, now, time.Minute)
				if err != nil || !ok || task.ID != queued || task.Attempt != 1 || task.LeaseOwner != prefix {
					t.Fatalf("claim: id=%q attempt=%d owner=%q ok=%v err=%v", task.ID, task.Attempt, task.LeaseOwner, ok, err)
				}
			}
			sweep := func() {
				if _, err := store.ExpireRunnerTasks(now); err != nil {
					t.Fatalf("expiry: %v", err)
				}
			}
			first, second := claim, sweep
			if order == "sweep first" {
				first, second = sweep, claim
			}
			overlap(t, first, second)
			if task, ok := s.RunnerTask(expired); !ok || task.Status != domain.RunnerTaskQueued || task.LeaseOwner != "" {
				t.Fatalf("expired task: status=%q owner=%q", task.Status, task.LeaseOwner)
			}
			if task, ok := s.RunnerTask(queued); !ok || task.Status != domain.RunnerTaskLeased || task.LeaseOwner != prefix {
				t.Fatalf("claimed task: status=%q owner=%q", task.Status, task.LeaseOwner)
			}
		})
	}

	t.Run("independent claims", func(t *testing.T) {
		prefix := fmt.Sprintf("poll-%d", time.Now().UnixNano())
		first, second := prefix+"-a", prefix+"-b"
		rows := []runnerTaskRow{
			{ID: first, RunnerID: first, Provider: prefix, Status: domain.RunnerTaskQueued, Created: &old, Updated: &old},
			{ID: second, Provider: prefix, Status: domain.RunnerTaskQueued, Created: &now, Updated: &now},
		}
		if err := s.DB.Create(&rows).Error; err != nil {
			t.Fatal(err)
		}
		defer s.DB.Where("id IN ?", []string{first, second}).Delete(&runnerTaskRow{})

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		store := newStore(s.DB.WithContext(ctx))
		claim := func(id string) {
			task, ok, err := store.ClaimRunnerTask(id, []string{prefix}, now, time.Minute)
			if err != nil || !ok || task.ID != id || task.Attempt != 1 || task.LeaseOwner != id {
				t.Fatalf("claim for %q: id=%q attempt=%d owner=%q ok=%v err=%v", id, task.ID, task.Attempt, task.LeaseOwner, ok, err)
			}
		}
		// The first runner can take either task. Its locking read must leave
		// the untargeted second task available to the other runner.
		overlap(t, func() { claim(first) }, func() { claim(second) })
	})

	t.Run("renewal in progress", func(t *testing.T) {
		prefix := fmt.Sprintf("renew-%d", time.Now().UnixNano())
		held, free := prefix+"-held", prefix+"-free"
		defer s.DB.Where("id IN ?", []string{held, free}).Delete(&runnerTaskRow{})
		for _, id := range []string{held, free} {
			row := runnerTaskRow{ID: id, RunnerID: prefix, Provider: prefix, Status: domain.RunnerTaskRunning,
				LeaseOwner: prefix, LeaseUntil: &old, Attempt: 1, MaxAttempts: 2, Created: &old, Updated: &old}
			if err := s.DB.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
		}

		// Hold the same primary-key lock as a renewal. Release it without
		// extending the lease to model a renewal that never finished.
		err := s.DB.Transaction(func(tx *gorm.DB) error {
			var row runnerTaskRow
			if err := s.RunnersRepo.locking(tx).Select("id").Where("id = ? AND lease_owner = ? AND status = ?", held, prefix, domain.RunnerTaskRunning).Take(&row).Error; err != nil {
				return fmt.Errorf("lock task for renewal: %w", err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			_, err := newStore(s.DB.WithContext(ctx)).ExpireRunnerTasks(now)
			return err
		})
		if err != nil {
			t.Fatalf("expiry during renewal: %v", err)
		}
		if task, ok := s.RunnerTask(held); !ok || task.Status != domain.RunnerTaskRunning {
			t.Fatalf("locked task changed to %q", task.Status)
		}
		if task, ok := s.RunnerTask(free); !ok || task.Status != domain.RunnerTaskQueued {
			t.Fatalf("free task status = %q", task.Status)
		}
		if _, err := s.ExpireRunnerTasks(now.Add(15 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if task, ok := s.RunnerTask(held); !ok || task.Status != domain.RunnerTaskQueued {
			t.Fatalf("next sweep left the unlocked task in %q", task.Status)
		}
	})
}
