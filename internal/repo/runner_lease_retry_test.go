package repo

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

func TestRunnerLeaseWriteErrorsAndRetries(t *testing.T) {
	for _, op := range []string{"start", "renew", "complete", "cancel"} {
		t.Run(op, func(t *testing.T) {
			s := newTestRunner(t)
			now := time.Now().UTC()
			task := putQueuedTask(t, s, "test-lease", "terminal", "worker", time.Second)
			if _, ok, err := s.ClaimRunnerTask("worker", []string{"terminal"}, now, time.Minute); err != nil || !ok {
				t.Fatalf("claim %t %v", ok, err)
			}
			write := func(owner string) error {
				switch op {
				case "start":
					return s.StartRunnerTask(task.ID, owner, now)
				case "renew":
					_, err := s.RenewRunnerTaskLease(task.ID, owner, time.Minute, now)
					return err
				case "cancel":
					return s.CancelRunnerTask(task.ID, now)
				default:
					return s.CompleteRunnerTask(task.ID, owner, domain.RunnerTaskSuccess, nil, "done", "", nil, nil, now)
				}
			}
			if op != "cancel" {
				if err := write("another"); !errors.Is(err, ErrRunnerTaskLeaseLost) {
					t.Fatalf("wrong owner: %v", err)
				}
				queryErr := &mysql.MySQLError{Number: 1205, Message: "test lock wait timeout"}
				var reads int
				if err := s.DB.Callback().Query().Before("gorm:query").Register("test:lease_read", func(tx *gorm.DB) {
					if tx.Statement.Table == "runner_tasks" {
						reads++
						if reads == 1 {
							tx.AddError(queryErr)
						}
					}
				}); err != nil {
					t.Fatal(err)
				}
				if err := write("worker"); !errors.Is(err, queryErr) || reads != 1 {
					t.Errorf("read error %v after %d attempts", err, reads)
				}
			}
			var attempts int
			if err := s.DB.Callback().Update().Before("gorm:update").Register("test:lease_update", func(tx *gorm.DB) {
				if tx.Statement.Table == "runner_tasks" {
					attempts++
					if attempts == 1 {
						tx.AddError(&mysql.MySQLError{Number: 1213, Message: "test deadlock"})
					}
				}
			}); err != nil {
				t.Fatal(err)
			}
			if err := write("worker"); err != nil || attempts != 2 {
				t.Fatalf("write %v after %d attempts", err, attempts)
			}
			got, ok := s.RunnerTask(task.ID)
			if !ok || got.Attempt != 1 {
				t.Fatalf("claim count changed: %d", got.Attempt)
			}
			if op == "cancel" && got.DesiredState != domain.RunnerTaskDesiredCancel {
				t.Fatal("cancel not delivered")
			}
			if op == "start" && got.Status != domain.RunnerTaskRunning {
				t.Fatal("start did not commit")
			}
			if op == "complete" && got.Status != domain.RunnerTaskSuccess {
				t.Fatal("completion did not commit")
			}
		})
	}
}

func TestRunnerQueuedWriteAndCancellationAreAtomic(t *testing.T) {
	s := newTestRunner(t)
	var creates int
	if err := s.DB.Callback().Create().Before("gorm:create").Register("test:queue", func(tx *gorm.DB) {
		if tx.Statement.Table == "runner_tasks" {
			creates++
			if creates == 1 {
				tx.AddError(&mysql.MySQLError{Number: 1213, Message: "test deadlock"})
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	task := putQueuedTask(t, s, "test-queued", "terminal", "worker", time.Second)
	if creates != 2 {
		t.Fatalf("queue: %d attempts", creates)
	}
	var reads int
	readErr := errors.New("payload read failed")
	if err := s.DB.Callback().Query().Before("gorm:query").Register("test:queue_read", func(tx *gorm.DB) {
		if tx.Statement.Table == "runner_tasks" {
			reads++
			if reads == 2 {
				tx.AddError(readErr)
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := s.CancelRunnerTask(task.ID, now); !errors.Is(err, readErr) {
		t.Fatalf("cancel: %v", err)
	}
	if got, ok := s.RunnerTask(task.ID); !ok || got.Status != domain.RunnerTaskQueued || got.CompletedAt != nil {
		t.Fatal("cancellation committed without reading the payload")
	}
	if err := s.CancelRunnerTask(task.ID, now); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.RunnerTask(task.ID); !ok || got.Status != domain.RunnerTaskCanceled || got.CompletedAt == nil {
		t.Fatal("queued task was not canceled")
	}
}
