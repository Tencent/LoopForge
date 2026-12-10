package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

func TestMySQLCancelAfterLockWaitTimeout(t *testing.T) {
	s, h, user := mysqlCancellationFixture(t, "1")

	t.Run("conversation reply", func(t *testing.T) {
		g := startMySQLCancellationTurn(t, s, user)
		ctx, stop := context.WithCancel(context.Background())
		t.Cleanup(stop)
		assistantLiveGenerations.Store(g.ID, &assistantLiveGeneration{cancel: stop})
		t.Cleanup(func() { assistantLiveGenerations.Delete(g.ID) })
		releaseAfterTimeout := releaseCancellationLockAfterTimeout(t, s, "assistant_generations", "session_id", g.SessionID)

		requestJSONAuthed[map[string]bool](t, h, user, http.MethodPost, "/api/assistant/sessions/"+g.SessionID+"/generation/cancel?generationId="+g.ID, nil, http.StatusOK)
		if !releaseAfterTimeout.Load() {
			t.Fatal("cancel did not encounter a MySQL 1205 lock wait timeout")
		}
		if got, _ := s.PeekAssistantGeneration(user.ID, g.SessionID); !got.CancelRequested {
			t.Fatal("cancel request was not committed")
		}
		if ctx.Err() != context.Canceled {
			t.Fatal("cancel did not signal the local generation")
		}
	})

	t.Run("running LOOP", func(t *testing.T) {
		run := domain.Run{
			ID: user.LoginName + "-running", Status: "running",
			Nodes: map[string]*domain.NodeRun{"step": {NodeID: "step", Status: "running"}},
		}
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
		releaseAfterTimeout := releaseCancellationLockAfterTimeout(t, s, "runs", "id", run.ID)

		requestJSONAuthed[map[string]bool](t, h, user, http.MethodPost, "/api/runs/"+run.ID+"/cancel", nil, http.StatusOK)
		if !releaseAfterTimeout.Load() {
			t.Fatal("cancel did not encounter a MySQL 1205 lock wait timeout")
		}
		got := waitRunStatus(t, s, run.ID, "cancelled")
		if got.Nodes["step"] == nil || got.Nodes["step"].Status != "cancelled" {
			t.Fatalf("running node was not cancelled: %+v", got.Nodes["step"])
		}
	})

	t.Run("queued LOOP", func(t *testing.T) {
		run := domain.Run{ID: user.LoginName + "-queued", Status: "queued"}
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
		releaseAfterTimeout := releaseCancellationLockAfterTimeout(t, s, "runs", "id", run.ID)

		requestJSONAuthed[map[string]bool](t, h, user, http.MethodPost, "/api/runs/"+run.ID+"/cancel", nil, http.StatusOK)
		if !releaseAfterTimeout.Load() {
			t.Fatal("cancel did not encounter a MySQL 1205 lock wait timeout")
		}
		if got := waitRunStatus(t, s, run.ID, "cancelled"); got.AdmissionState != "unstarted" {
			t.Fatalf("queued run admission state = %q", got.AdmissionState)
		}
	})

	t.Run("runner task", func(t *testing.T) {
		task := domain.RunnerTask{ID: user.LoginName + "-runner", Provider: "codex", Status: domain.RunnerTaskRunning}
		if err := s.PutRunnerTask(task); err != nil {
			t.Fatal(err)
		}
		releaseAfterTimeout := releaseCancellationLockAfterTimeout(t, s, "runner_tasks", "id", task.ID)

		requestJSONAuthed[map[string]bool](t, h, user, http.MethodPost, "/api/runners/tasks/"+task.ID+"/cancel", nil, http.StatusOK)
		if !releaseAfterTimeout.Load() {
			t.Fatal("cancel did not encounter a MySQL 1205 lock wait timeout")
		}
		if got, _ := s.RunnerTask(task.ID); got.DesiredState != domain.RunnerTaskDesiredCancel {
			t.Fatalf("runner task desired state = %q", got.DesiredState)
		}
	})
}

func TestMySQLCancelReturnsBusyWhileLockIsHeld(t *testing.T) {
	s, h, user := mysqlCancellationFixture(t, "50")
	g := startMySQLCancellationTurn(t, s, user)
	// A slow writer can leave a stale heartbeat. Cancellation must bypass the
	// reaper so a second unbounded lock wait cannot precede the cancel write.
	if err := s.DB.Exec("UPDATE assistant_generations SET updated_at = UTC_TIMESTAMP() - INTERVAL 1 MINUTE WHERE session_id = ?", g.SessionID).Error; err != nil {
		t.Fatal(err)
	}
	tx := lockCancellationRow(t, s, "assistant_generations", "session_id", g.SessionID)
	path := "/api/assistant/sessions/" + g.SessionID + "/generation/cancel?generationId=" + g.ID

	start := time.Now()
	reply := requestJSONAuthed[map[string]string](t, h, user, http.MethodPost, path, nil, http.StatusServiceUnavailable)
	if time.Since(start) > 10*time.Second {
		t.Fatal("stop waited for MySQL's full lock timeout")
	}
	if reply["error"] != "数据库繁忙，请刷新状态后重试停止操作。" {
		t.Fatalf("unexpected busy response: %v", reply)
	}
	if got, _ := s.PeekAssistantGeneration(user.ID, g.SessionID); got.CancelRequested || got.Status != "running" {
		t.Fatalf("locked turn unexpectedly changed: status=%q cancelRequested=%v", got.Status, got.CancelRequested)
	}

	if err := tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	requestJSONAuthed[map[string]bool](t, h, user, http.MethodPost, path, nil, http.StatusOK)
	if got, _ := s.PeekAssistantGeneration(user.ID, g.SessionID); !got.CancelRequested {
		t.Fatal("stop retry did not commit after the lock was released")
	}
}

func TestMySQLQueuedCancelKeepsTheLockBudget(t *testing.T) {
	s, h, user := mysqlCancellationFixture(t, "50")
	run := domain.Run{ID: user.LoginName + "-queued-read", Status: "queued"}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	tx := lockCancellationRow(t, s, "runs", "id", run.ID)

	start := time.Now()
	requestJSONAuthed[map[string]string](t, h, user, http.MethodPost, "/api/runs/"+run.ID+"/cancel", nil, http.StatusServiceUnavailable)
	elapsed := time.Since(start)
	if elapsed > 10*time.Second {
		t.Fatalf("queued cancel took %v; the read waited out MySQL's lock timeout before the retried write", elapsed)
	}
	if got, _ := s.RunState(run.ID); got.Status != "queued" {
		t.Fatalf("locked run unexpectedly changed: status=%q", got.Status)
	}

	if err := tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	requestJSONAuthed[map[string]bool](t, h, user, http.MethodPost, "/api/runs/"+run.ID+"/cancel", nil, http.StatusOK)
	if got, _ := s.RunState(run.ID); got.Status != "cancelled" || got.AdmissionState != "unstarted" {
		t.Fatalf("queued run was not cancelled after the lock released: status=%q admission=%q", got.Status, got.AdmissionState)
	}
}

func mysqlCancellationFixture(t *testing.T, lockWaitSeconds string) (*repo.Store, http.Handler, domain.User) {
	t.Helper()
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Params == nil {
		cfg.Params = make(map[string]string)
	}
	cfg.Params["innodb_lock_wait_timeout"] = lockWaitSeconds
	s, err := repo.Open(cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "cancellation-test-session-secret")
	user := domain.User{LoginName: fmt.Sprintf("cancel-lock-%d", time.Now().UnixNano())}
	if err := s.PutUser(user); err != nil {
		t.Fatal(err)
	}
	user, _ = s.UserByLoginName(user.LoginName)
	if err := s.SetUserPlatformRole(user.ID, domain.PlatformRoleAdmin); err != nil {
		t.Fatal(err)
	}
	e := engine.New(s, runtime.NewManager(t.TempDir()))
	return s, New(s, e, tracker.NewService(), "", ""), user
}

func startMySQLCancellationTurn(t *testing.T, s *repo.Store, user domain.User) domain.AssistantGeneration {
	t.Helper()
	id := fmt.Sprintf("cancel-lock-%d", time.Now().UnixNano())
	g := domain.AssistantGeneration{ID: id, UserID: user.ID, SessionID: id, Status: "running"}
	session := domain.AssistantSession{ID: id, UserID: user.ID}
	if err := s.BeginAssistantGeneration(g, session); err != nil {
		t.Fatal(err)
	}
	return g
}

func lockCancellationRow(t *testing.T, s *repo.Store, table, column, id string) *gorm.DB {
	t.Helper()
	tx := s.DB.Begin()
	t.Cleanup(func() { tx.Rollback() })
	var locked string
	if err := tx.Raw("SELECT "+column+" FROM "+table+" WHERE "+column+" = ? FOR UPDATE", id).Scan(&locked).Error; err != nil {
		t.Fatal(err)
	}
	if locked != id {
		t.Fatalf("locked row %q, want %q", locked, id)
	}
	return tx
}

// Release the independent transaction only after InnoDB returns its real
// timeout. A successful response must come from a new cancellation attempt.
func releaseCancellationLockAfterTimeout(t *testing.T, s *repo.Store, table, column, id string) *atomic.Bool {
	t.Helper()
	tx := lockCancellationRow(t, s, table, column, id)
	var released atomic.Bool
	onError := func(db *gorm.DB) {
		var mysqlErr *mysql.MySQLError
		if db.Statement.Table == table && errors.As(db.Error, &mysqlErr) && mysqlErr.Number == 1205 && released.CompareAndSwap(false, true) {
			if err := tx.Rollback().Error; err != nil {
				t.Errorf("release blocking transaction: %v", err)
			}
		}
	}
	const callback = "test:release_cancellation_lock"
	queries := s.DB.Callback().Query()
	updates := s.DB.Callback().Update()
	if err := queries.After("gorm:query").Register(callback, onError); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = queries.Remove(callback) })
	if err := updates.After("gorm:update").Register(callback, onError); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = updates.Remove(callback) })
	return &released
}
