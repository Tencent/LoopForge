package engine

import (
	"context"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestDrainProtectsCodeUntilSameHostRestartOrExpiry(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, b := leaseEngine(t, s, "a"), leaseEngine(t, s, "b")
	a.ConfigureExecution("a", "a-host", 2*time.Second, true)
	// The final branch tests an expired host marker, not an expiring takeover lease.
	b.ConfigureExecution("b", "b-host", 5*time.Second, true)
	a.ConfigureControl(ControlConfig{Role: "worker", URL: "http://worker-a.invalid"})
	a.heartbeatInstance()
	now := time.Now().UTC()
	r := domain.Run{
		ID: "workspace-restart", Status: "running", CreatedAt: now, UpdatedAt: now,
		WorkspaceHost: a.workspaceHost, WorkspaceRoot: a.sandboxes.Root(),
		Repository: domain.RepositoryContext{RepositoryID: "test-only"},
		Nodes:      map[string]*domain.NodeRun{"node": {NodeID: "node", Status: "running"}},
	}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	owned, err := a.acquireLease(r)
	if err != nil {
		t.Fatal(err)
	}
	if !b.workspaceBlocked(owned) || !s.HasLiveWorker() {
		t.Fatal("worker not registered")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if !a.claimRunning(r.ID, cancel) {
		t.Fatal("cannot claim")
	}
	go a.execute(ctx, r.ID)
	dc, dcancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer dcancel()
	if err := a.Drain(dc); err != nil {
		t.Fatal(err)
	}
	a.heartbeatInstance() // A late tick must not republish a retired control address.
	if s.HasLiveWorker() || len(s.LiveWorkerControlURLs()) != 0 || s.WorkspaceHostControlURL("a-host") != "" || s.EngineInstanceControlURL("a") != "" {
		t.Fatal("drained process is still routable")
	}
	b.ResumeInterruptedRuns()
	got, _ := s.RunState(r.ID)
	if got.Status != "running" || got.Nodes["node"].Status != "pending" || got.WorkspaceHost != "a-host" || !b.workspaceBlocked(got) || got.OwnerInstanceID != "" {
		t.Fatalf("foreign takeover before restart: status=%s host=%s owner=%s", got.Status, got.WorkspaceHost, got.OwnerInstanceID)
	}
	next := New(s, runtime.NewManagerWithLimit(a.sandboxes.Root(), 1))
	next.ConfigureExecution("replacement", "a-host", 2*time.Second, true)
	if next.workspaceBlocked(got) || next.workspaceLost(got) {
		t.Fatal("same root is blocked")
	}
	claimed, err := next.acquireLease(got)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ReleaseRunLease(r.ID, "replacement", claimed.Generation); err != nil {
		t.Fatal(err)
	}
	// Simulate host never returning after the guard expires.
	if err := s.ProtectDrainingHost("a", "a-host", time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	b.ResumeInterruptedRuns()
	got, _ = s.RunState(r.ID)
	if got.Status != "failed" || got.WorkspaceHost != "b-host" {
		t.Fatalf("dead host recovery: status=%s host=%s", got.Status, got.WorkspaceHost)
	}
}

// A crash or failed write between rebinding a checkout and recording its
// loss must not make an empty directory look safe to resume.
func TestLostCheckoutStaysForeignWhenSettlementFails(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	worker := leaseEngine(t, s, "replacement")
	worker.ConfigureExecution("replacement", "replacement-host", 5*time.Second, true)
	run := retiredBindRun(t, s, worker, "missing-checkout")
	run.Repository = domain.RepositoryContext{RepositoryID: "checkout"}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	current, ok := s.RunState(run.ID)
	if !ok || !worker.workspaceLost(current) {
		t.Fatal("fixture must require a prior checkout")
	}
	if err := s.DB.Exec(`CREATE TRIGGER deny_settlement BEFORE UPDATE OF status ON runs
		WHEN NEW.status = 'failed' BEGIN SELECT RAISE(ABORT, 'simulated failed settlement'); END`).Error; err != nil {
		t.Fatal(err)
	}
	worker.ResumeInterruptedRuns()
	got, _ := s.RunState(run.ID)
	if got.Status != "running" || got.WorkspaceHost != current.WorkspaceHost || got.WorkspaceRoot != current.WorkspaceRoot {
		t.Fatalf("failed write exposed a clean checkout: %s %s %s", got.Status, got.WorkspaceHost, got.WorkspaceRoot)
	}
	if err := s.DB.Exec("DROP TRIGGER deny_settlement").Error; err != nil {
		t.Fatal(err)
	}
	worker.ResumeInterruptedRuns()
	got, _ = s.RunState(run.ID)
	if got.Status != "failed" || got.WorkspaceHost != "replacement-host" {
		t.Fatalf("loss not recorded on retry: %s %s", got.Status, got.WorkspaceHost)
	}
}
