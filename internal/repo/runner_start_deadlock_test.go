package repo

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

func TestStartRunnerTaskRetriesOnlyDeadlockVictimsAndKeepsLease(t *testing.T) {
	for _, tc := range []struct {
		name        string
		query       bool
		mysqlNumber uint16
		wantRetries int
		wantRunning bool
	}{
		{name: "deadlock rolls back and retries whole task transition", mysqlNumber: 1213, wantRetries: 2, wantRunning: true},
		{name: "lock wait timeout must propagate without retry", mysqlNumber: 1205, wantRetries: 1, wantRunning: false},
		{name: "select deadlock retries whole transition", query: true, mysqlNumber: 1213, wantRetries: 2, wantRunning: true},
		{name: "select lock wait timeout propagates", query: true, mysqlNumber: 1205, wantRetries: 1, wantRunning: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.Close() })
			now := time.Now().UTC().Truncate(time.Millisecond)
			runner := domain.Runner{ID: "deadlock-runner", Status: domain.RunnerStatusOnline, Runtimes: []domain.RunnerRuntime{{Provider: "codex", Status: domain.RuntimeStatusOnline}}}
			if err := s.PutRunner(runner); err != nil {
				t.Fatal(err)
			}
			task := domain.RunnerTask{ID: "deadlock-task", RunnerID: runner.ID, Provider: "codex", MaxAttempts: 2}
			if err := s.PutRunnerTask(task); err != nil {
				t.Fatal(err)
			}
			if _, claimed, err := s.ClaimRunnerTask(runner.ID, []string{"codex"}, now, time.Minute); err != nil || !claimed {
				t.Fatalf("claim before injection: claimed=%v err=%v", claimed, err)
			}
			injected := &mysqldriver.MySQLError{Number: tc.mysqlNumber, Message: "synthetic first update failed"}
			calls := 0
			callback := "test:start_runner_task_deadlock"
			inject := func(tx *gorm.DB) {
				if tx.Statement.Table != "runner_tasks" {
					return
				}
				calls++
				if calls == 1 {
					tx.AddError(injected)
				}
			}
			if tc.query {
				if err := s.DB.Callback().Query().Before("gorm:query").Register(callback, inject); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := s.DB.Callback().Update().Before("gorm:update").Register(callback, inject); err != nil {
					t.Fatal(err)
				}
			}
			err = s.StartRunnerTask(task.ID, runner.ID, now)
			if tc.query {
				_ = s.DB.Callback().Query().Remove(callback)
			} else {
				_ = s.DB.Callback().Update().Remove(callback)
			}
			stored, ok := s.RunnerTask(task.ID)
			if !ok {
				t.Fatal("task missing after failed or retried transaction")
			}
			if calls != tc.wantRetries {
				t.Fatalf("lock or update calls=%d want %d, error=%v", calls, tc.wantRetries, err)
			}
			if tc.wantRunning {
				if err != nil || stored.Status != domain.RunnerTaskRunning || stored.StartedAt == nil || stored.LeaseOwner != runner.ID {
					t.Fatalf("deadlock retry lost leased transition: err=%v task=%+v", err, stored)
				}
				firstStart := *stored.StartedAt
				if err := s.StartRunnerTask(task.ID, runner.ID, now.Add(time.Minute)); err != nil {
					t.Fatal(err)
				}
				after, _ := s.RunnerTask(task.ID)
				if after.StartedAt == nil || !after.StartedAt.Equal(firstStart) || after.Status != domain.RunnerTaskRunning {
					t.Fatalf("idempotent re-start changed first start: before=%v after=%+v", firstStart, after)
				}
			} else {
				var mysqlErr *mysqldriver.MySQLError
				if !errors.As(err, &mysqlErr) || mysqlErr.Number != tc.mysqlNumber {
					t.Fatalf("non-deadlock SQL failure must propagate untouched: %v", err)
				}
				if stored.Status != domain.RunnerTaskLeased || stored.StartedAt != nil || stored.LeaseOwner != runner.ID {
					t.Fatalf("failed transaction mutated lease state: %+v", stored)
				}
			}
		})
	}
}
