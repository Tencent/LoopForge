package repo

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestBotRunnerCleanupRetryAndRestart(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	botRunnerLeaseCase(t, s)
}

func TestBotRunnerCleanupMySQLLease(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("MySQL required")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	botRunnerLeaseCase(t, s)
}

func botRunnerLeaseCase(t *testing.T, s *Store) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	advance := pinDBClock(t, now.UnixMicro())
	in := BotNativeSession{UserID: 1, Engine: "codex", StorageScope: BotNativeScopeRunner, RunnerID: "runner", RunnerSessionKey: "key"}
	stale, err := s.StartBotNativeSession(in)
	if err != nil {
		t.Fatal(err)
	}
	live, err := s.StartBotNativeSession(in)
	if err != nil {
		t.Fatal(err)
	}
	advance(int64(time.Minute / time.Microsecond))
	if err := s.RenewBotNativeLease(live); err != nil {
		t.Fatal(err)
	}
	advance(int64(70 * time.Second / time.Microsecond))
	n, err := s.RecoverBotNativeSessions(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("recovered=%d err=%v", n, err)
	}
	if err := s.RenewBotNativeLease(stale); err == nil {
		t.Fatal("recovered worker renewed its lease")
	}
	if _, err := s.FinishBotNativeSession(stale, "late-thread", "completed"); err == nil {
		t.Fatal("stale finish overwrote recovery")
	}
	var row botNativeSessionRow
	s.DB.First(&row, "id = ?", stale)
	if row.Status != "interrupted" || row.LeaseUntilUS != 0 || row.FinishedAt == nil {
		t.Fatalf("recovered=%+v", row)
	}
	if err := s.RenewBotNativeLease(live); err != nil {
		t.Fatalf("other active instance lost lease: %v", err)
	}
	if _, err := s.FinishBotNativeSession(live, "thread", "failed"); err != nil {
		t.Fatal(err)
	}
	if err := s.BeginBotNativeLease(live); err != nil {
		t.Fatalf("terminal retry rejected: %v", err)
	}
	if _, err := s.FinishBotNativeSession(live, "thread", "completed"); err != nil {
		t.Fatal(err)
	}
}

func TestBotRunnerCleanupSharedRoot(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	old := time.Now().Add(-100 * 24 * time.Hour)
	rows := []botNativeSessionRow{
		{ID: "due", UserID: 1, StorageScope: BotNativeScopeRunner, RunnerID: "a", RunnerSessionKey: "same", NativeSessionID: "first", Status: "completed", FinishedAt: &old},
		{ID: "active", UserID: 1, StorageScope: BotNativeScopeRunner, RunnerID: "a", RunnerSessionKey: "same", NativeSessionID: "second", Status: "started"},
		{ID: "other-machine", UserID: 1, StorageScope: BotNativeScopeRunner, RunnerID: "b", RunnerSessionKey: "same", NativeSessionID: "first", Status: "completed", FinishedAt: &old},
	}
	if err := s.DB.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	due, err := s.DueBotNativeCleanups(time.Now(), 1)
	if err != nil || len(due) != 1 || due[0].ID != "other-machine" {
		t.Fatalf("due=%+v err=%v", due, err)
	}
}

func TestBotRunnerCleanupFailedBatchDoesNotStarve(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	old := time.Now().Add(-100 * 24 * time.Hour)
	rows := []botNativeSessionRow{{ID: "offline", StorageScope: BotNativeScopeRunner, RunnerID: "offline", RunnerSessionKey: "a", Status: "completed", FinishedAt: &old}, {ID: "reachable", StorageScope: BotNativeScopeRunner, RunnerID: "online", RunnerSessionKey: "b", Status: "completed", FinishedAt: &old}}
	if err := s.DB.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	due, err := s.DueBotNativeCleanups(time.Now(), 1)
	if err != nil || len(due) != 1 {
		t.Fatal(err)
	}
	if err := s.RecordBotNativeCleanup(BotNativeCleanupResult{ID: due[0].ID, Status: BotNativeCleanupError}, time.Now()); err != nil {
		t.Fatal(err)
	}
	next, err := s.DueBotNativeCleanups(time.Now(), 1)
	if err != nil || len(next) != 1 || next[0].ID == due[0].ID {
		t.Fatalf("retried same failed batch: %v -> %v err=%v", due, next, err)
	}
}

func TestBotRunnerCleanupMySQLQueryFiltering(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("MySQL required")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	old := time.Now().Add(-500 * 24 * time.Hour)
	rows := []botNativeSessionRow{
		{ID: "mysql-due", StorageScope: BotNativeScopeRunner, RunnerID: "a", RunnerSessionKey: "same", Status: "completed", FinishedAt: &old},
		{ID: "mysql-active", StorageScope: BotNativeScopeRunner, RunnerID: "a", RunnerSessionKey: "same", Status: "started"},
		{ID: "mysql-other", StorageScope: BotNativeScopeRunner, RunnerID: "b", RunnerSessionKey: "same", Status: "completed", FinishedAt: &old},
		{ID: "mysql-reachable-later", StorageScope: BotNativeScopeRunner, RunnerID: "c", RunnerSessionKey: "later", Status: "completed", FinishedAt: &old},
	}
	if err := s.DB.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	due, err := s.DueBotNativeCleanups(old.Add(time.Hour), 1)
	if err != nil || len(due) != 1 || due[0].ID != "mysql-other" {
		t.Fatalf("due=%+v err=%v", due, err)
	}
	if err := s.RecordBotNativeCleanup(BotNativeCleanupResult{ID: due[0].ID, Status: BotNativeCleanupError}, time.Now()); err != nil {
		t.Fatal(err)
	}
	next, err := s.DueBotNativeCleanups(old.Add(time.Hour), 1)
	if err != nil || len(next) != 1 || next[0].ID != "mysql-reachable-later" {
		t.Fatalf("next=%+v err=%v", next, err)
	}
}
