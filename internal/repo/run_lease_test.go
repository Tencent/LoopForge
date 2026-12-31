package repo

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func putLeaseTestRun(t *testing.T, s *Store, id string) domain.Run {
	t.Helper()
	now := time.Now().UTC()
	r := domain.Run{ID: id, Status: "running", Nodes: map[string]*domain.NodeRun{"node": {NodeID: "node", Status: "pending"}}, CreatedAt: now, UpdatedAt: now}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRunLeaseMutualExclusionAndExpiryTakeover(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := putLeaseTestRun(t, s, "run-lease")
	if err := s.TryAcquireRunLease(r.ID, "instance-a", r.Generation, time.Minute); err != nil {
		t.Fatal(err)
	}
	owned, _ := s.RunState(r.ID)
	if owned.Generation != 1 {
		t.Fatalf("initial generation = %d, want 1", owned.Generation)
	}
	if err := s.TryAcquireRunLease(r.ID, "instance-b", owned.Generation, time.Second); !errors.Is(err, ErrRunLeaseHeld) {
		t.Fatalf("second acquire error = %v, want ErrRunLeaseHeld", err)
	}
	if err := s.DB.Model(&runRow{}).Where("id = ?", r.ID).Update("lease_until", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.RenewRunLease(r.ID, "instance-a", owned.Generation, time.Second); !errors.Is(err, ErrRunLeaseLost) {
		t.Fatalf("renewed an expired lease: %v", err)
	}
	if err := s.TryAcquireRunLease(r.ID, "instance-b", owned.Generation, time.Second); err != nil {
		t.Fatal(err)
	}
	taken, _ := s.RunState(r.ID)
	if taken.OwnerInstanceID != "instance-b" || taken.Generation != 2 {
		t.Fatalf("takeover = owner %q generation %d", taken.OwnerInstanceID, taken.Generation)
	}
	if err := s.RenewRunLease(r.ID, "instance-a", 1, time.Second); !errors.Is(err, ErrRunLeaseLost) {
		t.Fatalf("stale renew error = %v, want ErrRunLeaseLost", err)
	}
	owned.Status = "failed"
	if err := s.PutRun(owned); !errors.Is(err, ErrRunLeaseLost) {
		t.Fatalf("stale PutRun error = %v, want ErrRunLeaseLost", err)
	}
}

func TestRunnerDispatchRequiresOriginalLiveRunLease(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	run := putLeaseTestRun(t, s, "dispatch")
	task := domain.RunnerTask{ID: "late", RunID: run.ID, NodeID: "node", Provider: "terminal"}
	if err := s.TryAcquireRunLease(run.ID, "a", 0, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Model(&runRow{}).Where("id = ?", run.ID).Update("lease_until", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	reject := func(owner string, generation int) {
		t.Helper()
		if err := s.QueueRunnerTaskAtLease(task, owner, generation); !errors.Is(err, ErrRunLeaseLost) {
			t.Fatalf("dispatch as %s/%d: %v", owner, generation, err)
		}
		if _, ok := s.RunnerTask(task.ID); ok {
			t.Fatal("stale dispatch reached the runner queue")
		}
	}
	reject("a", 1)
	// An expired lease is a takeover even when a restarted process has
	// the same instance ID. A live reacquire must keep the new generation.
	if err := s.TryAcquireRunLease(run.ID, "a", 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	reject("a", 1)
	if err := s.TryAcquireRunLease(run.ID, "a", 2, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := s.ReleaseRunLease(run.ID, "a", 2); err != nil {
		t.Fatal(err)
	}
	if err := s.TryAcquireRunLease(run.ID, "b", 2, time.Minute); err != nil {
		t.Fatal(err)
	}
	reject("a", 3)
	reject("b", 2)
	if err := s.QueueRunnerTaskAtLease(task, "b", 3); err != nil {
		t.Fatal(err)
	}
	if active, err := s.ActiveRunnerTasksForRun(run.ID); err != nil || len(active) != 1 || active[0].ID != task.ID {
		t.Fatalf("valid dispatch: active=%d err=%v", len(active), err)
	}
}

func TestParkRunForApprovalRejectsSnapshotBeforeRework(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	run := putLeaseTestRun(t, s, "run-park-rework")
	if err := s.TryAcquireRunLease(run.ID, "instance-a", run.Generation, time.Minute); err != nil {
		t.Fatal(err)
	}
	waiting, _ := s.RunState(run.ID)
	waiting.Nodes["node"].Status = "waiting_approval"
	if err := s.PutRun(waiting); err != nil {
		t.Fatal(err)
	}
	beforeRework, _ := s.RunState(run.ID)
	reset, _ := s.RunState(run.ID)
	reset.Nodes["node"].Status = "pending"
	if err := s.PutRun(reset); err != nil {
		t.Fatal(err)
	}
	if parked, err := s.ParkRunForApproval(beforeRework, false); err != nil || parked {
		t.Fatalf("parking the pre-rework snapshot = %v, %v", parked, err)
	}
	current, _ := s.RunState(run.ID)
	if current.Status != "running" || current.Nodes["node"].Status != "pending" {
		t.Fatalf("rework was overwritten: run=%s node=%s", current.Status, current.Nodes["node"].Status)
	}
}

func TestPutRunAllowsTerminalStatusAfterLeaseExpiry(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := putLeaseTestRun(t, s, "run-expired-success")
	if err := s.TryAcquireRunLease(r.ID, "instance-a", r.Generation, 15*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	owned, _ := s.RunState(r.ID)
	time.Sleep(25 * time.Millisecond)
	owned.Status = "running"
	if err := s.PutRun(owned); !errors.Is(err, ErrRunLeaseLost) {
		t.Fatalf("non-terminal PutRun after expiry error = %v, want ErrRunLeaseLost", err)
	}
	owned.Status = "succeeded"
	if err := s.PutRun(owned); err != nil {
		t.Fatalf("terminal PutRun after lease expiry: %v", err)
	}
	got, _ := s.RunState(r.ID)
	if got.Status != "succeeded" {
		t.Fatalf("status = %q, want succeeded", got.Status)
	}
}

func TestPutRunInsertsLeaseOnCreate(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now().UTC()
	r := domain.Run{
		ID: "run-create-lease", Status: "running", OwnerInstanceID: "instance-a",
		Generation: 1, LeaseUntil: now.Add(time.Second),
		Nodes:     map[string]*domain.NodeRun{"node": {NodeID: "node", Status: "pending"}},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	got, ok := s.RunState(r.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.OwnerInstanceID != "instance-a" || got.Generation != 1 || got.LeaseUntil.IsZero() {
		t.Fatalf("insert dropped lease: owner=%s generation=%d lease=%v", got.OwnerInstanceID, got.Generation, got.LeaseUntil)
	}
}

func TestPutRunPreservesLeaseFields(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := putLeaseTestRun(t, s, "run-put")
	if err := s.TryAcquireRunLease(r.ID, "instance-a", 0, time.Second); err != nil {
		t.Fatal(err)
	}
	stale, _ := s.RunState(r.ID)
	stale.OwnerInstanceID, stale.LeaseUntil = "stale", time.Time{}
	stale.Status = "waiting"
	if err := s.PutRun(stale); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RunState(r.ID)
	if got.OwnerInstanceID != "instance-a" || got.Generation != 1 || got.LeaseUntil.IsZero() {
		t.Fatalf("PutRun overwrote lease: %+v", got)
	}
}

func TestBindRunWorkspaceIsFirstWriterWins(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := putLeaseTestRun(t, s, "run-bind")
	if err := s.TryAcquireRunLease(r.ID, "instance-a", 0, time.Second); err != nil {
		t.Fatal(err)
	}
	owned, _ := s.RunState(r.ID)
	first, err := s.BindRunWorkspace(owned.ID, "instance-a", owned.Generation, "host-a", "/ws-a")
	if err != nil || !first {
		t.Fatalf("first bind = %v err=%v", first, err)
	}
	again, err := s.BindRunWorkspace(owned.ID, "instance-a", owned.Generation, "host-a", "/ws-a")
	if err != nil || again {
		t.Fatalf("idempotent bind = %v err=%v", again, err)
	}
	if _, err := s.BindRunWorkspace(owned.ID, "instance-a", owned.Generation, "host-b", "/ws-b"); !errors.Is(err, ErrRunWorkspaceBound) {
		t.Fatalf("foreign bind error = %v, want ErrRunWorkspaceBound", err)
	}
}

// 回归：API 侧 RequestRunPause/RequestRunCancel 设置的控制位必须能扛过
// worker 的 PutRun 写回窗口（master 的 writeRun 故意不更新这两列）。
func TestPutRunPreservesControlFlags(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := putLeaseTestRun(t, s, "run-ctl")
	if _, err := s.RequestRunPause(r.ID); err != nil {
		t.Fatal(err)
	}
	// worker 视角：读出的 run 不携带暂停位（另一进程刚设置的），写回后
	// 控制位必须仍然保留。
	worker, _ := s.RunState(r.ID)
	worker.PauseRequested = false
	worker.Status = "waiting"
	if err := s.PutRun(worker); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RunState(r.ID)
	if !got.PauseRequested {
		t.Fatal("worker PutRun cleared the pause request")
	}
	if _, err := s.RequestRunCancel(r.ID); err != nil {
		t.Fatal(err)
	}
	worker, _ = s.RunState(r.ID)
	worker.CancelRequested = false
	worker.PauseRequested = false
	if err := s.PutRun(worker); err != nil {
		t.Fatal(err)
	}
	got, _ = s.RunState(r.ID)
	if !got.CancelRequested {
		t.Fatal("worker PutRun cleared the cancel request")
	}
	if err := s.ClearRunControl(r.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = s.RunState(r.ID)
	if got.CancelRequested || got.PauseRequested {
		t.Fatalf("ClearRunControl left flags set: cancel=%v pause=%v", got.CancelRequested, got.PauseRequested)
	}
}

func TestRunControlRequestedReadsFlagsOnly(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := putLeaseTestRun(t, s, "run-ctl-watch")
	if s.RunControlRequested(r.ID) {
		t.Fatal("idle run reported a control request")
	}
	if _, err := s.RequestRunPause(r.ID); err != nil {
		t.Fatal(err)
	}
	if !s.RunControlRequested(r.ID) {
		t.Fatal("pause request was not visible to the cheap watcher")
	}
}

func TestClearRunControlReportsUnknownRun(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.ClearRunControl("nope"); err == nil || err.Error() != "run not found" {
		t.Fatalf("ClearRunControl(nope) = %v, want run not found", err)
	}
}

func TestWaitingRunCanBeExplicitlyPaused(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := domain.Run{ID: "pause-waiting", Status: "waiting", Nodes: map[string]*domain.NodeRun{"gate": {NodeID: "gate", Status: "waiting_approval"}}}
	if err = s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	paused, err := s.RequestRunPause(r.ID)
	full, _ := s.RunState(r.ID)
	if err != nil || !paused.PauseRequested || paused.Status != "waiting" || full.Nodes["gate"] == nil || full.Nodes["gate"].Status != "waiting_approval" {
		t.Fatal("pause changed pending approval", paused.Status, err)
	}
}

func TestSettleRunPauseAtGatePreservesNewerCancellation(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	run := putLeaseTestRun(t, s, "run-gate-cancel")
	run.Status = "waiting"
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	paused, err := s.RequestRunPause(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := s.RequestRunCancel(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	cleared, err := s.SettleRunPauseAtGate(paused)
	if err != nil || cleared {
		t.Fatalf("an older gate cleared a newer cancellation: %v, %v", cleared, err)
	}
	current, ok := s.RunState(run.ID)
	if !ok || !current.CancelRequested || current.Revision != cancelled.Revision {
		t.Fatalf("cancel state changed: %+v", current)
	}
}

func TestRejectedApprovalKeepsChangedLeases(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, tc := range []struct {
		name    string
		updates map[string]any
		release bool
	}{
		{"waiting", nil, true},
		{"cancelled", map[string]any{"status": "cancelled"}, true},
		{"resumed", map[string]any{"status": "running"}, false},
		{"new owner", map[string]any{"owner_instance_id": "next"}, false},
		{"new generation", map[string]any{"execution_generation": 7}, false},
		{"renewed", map[string]any{"lease_until": time.Now().UTC().Add(time.Hour)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := putLeaseTestRun(t, s, tc.name)
			r.Status = "waiting"
			if err := s.PutRun(r); err != nil {
				t.Fatal(err)
			}
			if err := s.TryAcquireRunLease(r.ID, "first", r.Generation, time.Minute); err != nil {
				t.Fatal(err)
			}
			lease, ok := s.RunState(r.ID)
			if !ok || lease.OwnerInstanceID != "first" {
				t.Fatal("missing approval lease")
			}
			if tc.updates != nil {
				if err := s.DB.Model(&runRow{}).Where("id = ?", r.ID).UpdateColumns(tc.updates).Error; err != nil {
					t.Fatal(err)
				}
			}
			before, _ := s.RunState(r.ID)
			if err := s.ReleaseIdleApprovalLease(lease); err != nil {
				t.Fatal(err)
			}
			now, ok := s.RunState(r.ID)
			if !ok || now.Status != before.Status || now.Generation != before.Generation || now.Revision != before.Revision {
				t.Fatal("run changed")
			}
			if tc.release {
				if now.OwnerInstanceID != "" || !now.LeaseUntil.IsZero() {
					t.Fatal("rejected lease remained")
				}
			} else if now.OwnerInstanceID != before.OwnerInstanceID || !now.LeaseUntil.Equal(before.LeaseUntil) {
				t.Fatal("new lease was lost")
			}
		})
	}
}
