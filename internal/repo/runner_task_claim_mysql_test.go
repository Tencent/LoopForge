package repo

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// Legacy runners receive input files inline, so a queued task payload can
// exceed MySQL's default 256 KiB sort buffer. Claims and the task list must
// not sort whole rows, or one large task blocks every claim for its provider.
func TestMySQLRunnerTaskClaimWithLargePayload(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	store, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	prefix := fmt.Sprintf("claim-large-%d", time.Now().UnixNano())
	provider := prefix + "-provider"
	runner := domain.Runner{ID: prefix + "-runner", OwnerUserID: 1, Name: "Large payload runner", Status: domain.RunnerStatusOnline}
	if err := store.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = store.DB.Where("id LIKE ?", prefix+"%").Delete(&runnerTaskRow{}).Error
		_ = store.DeregisterRunner(runner.ID, time.Now().UTC())
	})
	created := time.Now().UTC().Add(-time.Minute)
	ids := []string{prefix + "-older", prefix + "-newer"}
	for i, id := range ids {
		if err := store.PutRunnerTask(domain.RunnerTask{
			ID: id, Provider: provider, Status: domain.RunnerTaskQueued, MaxAttempts: 1,
			Prompt:    strings.Repeat("x", 2<<20),
			CreatedAt: created.Add(time.Duration(i) * time.Second), UpdatedAt: created,
		}); err != nil {
			t.Fatal(err)
		}
	}
	listed := map[string]bool{}
	for _, task := range store.RunnerTasks() {
		listed[task.ID] = len(task.Prompt) == 2<<20
	}
	if !listed[ids[0]] || !listed[ids[1]] {
		t.Fatalf("task list omitted large tasks: %v", listed)
	}
	task, ok, err := store.ClaimRunnerTask(runner.ID, []string{provider}, time.Now().UTC(), time.Minute)
	if err != nil || !ok {
		t.Fatalf("claim with a large queued payload = %v, %v", ok, err)
	}
	if task.ID != ids[0] || task.Status != domain.RunnerTaskLeased || task.Attempt != 1 || len(task.Prompt) != 2<<20 {
		t.Fatalf("claimed %s status=%s attempt=%d prompt=%d, want the oldest task leased with its payload", task.ID, task.Status, task.Attempt, len(task.Prompt))
	}
}

// Under REPEATABLE READ, a second locking scan waiting on the queued
// dispatch entry can block the winner inserting the preceding leased entry.
// Race several pollers for one task and check both the winner and the losers.
func TestMySQLRunnerTaskConcurrentClaims(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	store, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	provider := fmt.Sprintf("claim-race-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		store.DB.Where("provider = ?", provider).Delete(&runnerTaskRow{})
	})
	// Make the dispatch index selective even on a fresh test database.
	history := make([]runnerTaskRow, 64)
	for i := range history {
		history[i] = runnerTaskRow{ID: fmt.Sprintf("%s-old-%d", provider, i), Provider: provider, Status: domain.RunnerTaskCanceled}
	}
	if err := store.DB.Create(&history).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := store.PutRunnerTask(domain.RunnerTask{
		ID: provider, Provider: provider, Status: domain.RunnerTaskQueued,
		MaxAttempts: 1, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	// Hold just the primary record until the competing scans have started.
	sqlDB, err := store.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	blocker := store.DB.Begin()
	defer blocker.Rollback()
	if err := blocker.Exec("SELECT id FROM runner_tasks WHERE id = ? FOR UPDATE", provider).Error; err != nil {
		t.Fatal(err)
	}
	type result struct {
		task domain.RunnerTask
		ok   bool
		err  error
	}
	const pollers = 8
	start := make(chan struct{})
	results := make(chan result, pollers)
	for i := range pollers {
		go func() {
			<-start
			task, ok, err := store.ClaimRunnerTask(fmt.Sprintf("poller-%d", i), []string{provider}, now, time.Minute)
			results <- result{task, ok, err}
		}()
	}
	close(start)
	deadline := time.Now().Add(2 * time.Second)
	for sqlDB.Stats().InUse < pollers+1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if err := blocker.Rollback().Error; err != nil {
		t.Error(err)
	}
	winners := 0
	for range pollers {
		r := <-results
		if r.err != nil {
			t.Errorf("claim: %v", r.err)
		}
		if r.ok {
			winners++
			if r.task.ID != provider || r.task.Attempt != 1 || r.task.Status != domain.RunnerTaskLeased {
				t.Errorf("unexpected lease: %s attempt=%d status=%s", r.task.ID, r.task.Attempt, r.task.Status)
			}
		}
	}
	if winners != 1 {
		t.Fatalf("got %d successful claims, want exactly one", winners)
	}
}
