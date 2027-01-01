package engine

import (
	"errors"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"gorm.io/gorm"
)

// gateRaceWorkflow is a two-step LOOP whose second node is an ordinary human
// gate, the shape every pause/gate race deadlocks on.
func gateRaceWorkflow() domain.WorkflowDefinition {
	return domain.WorkflowDefinition{
		ID:   "wf-gate-race",
		Name: "Gate Race",
		Nodes: []domain.WorkflowNode{
			{ID: "work", Name: "Work", Type: "agent"},
			{ID: "accept", Name: "人工验收", Type: "approval", RejectTo: "work"},
		},
		Edges: []domain.WorkflowEdge{{Source: "work", Target: "accept"}},
	}
}

// gateRaceRun builds a run settled at the ordinary gate: work succeeded and
// accept waits for a human. pauseRequested simulates the stale flag a pause
// leaves behind when it lands after (or races with) the settle.
func gateRaceRun(id, status string, pauseRequested bool) domain.Run {
	now := time.Now().UTC()
	return domain.Run{
		ID: id, WorkflowID: "wf-gate-race", WorkflowSnapshot: gateRaceWorkflow(),
		Status: status, CreatedAt: now, UpdatedAt: now, Nodes: map[string]*domain.NodeRun{
			"work":   {NodeID: "work", Status: "succeeded", Attempt: 1},
			"accept": {NodeID: "accept", Status: "waiting_approval", Attempt: 1},
		},
	}
}

// TestPauseRacingHumanGateKeepsDecisionAvailable reproduces the deadlock: a
// pause that lands just as the run settles at an ordinary gate used to leave
// pause_requested set, which blocked both approve (AcceptsApproval) and resume
// (resumeUnpausedGraph refuses gates) until the run was cancelled.
func TestPauseRacingHumanGateKeepsDecisionAvailable(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	e.executeRuns = false
	if err := s.PutWorkflow(gateRaceWorkflow()); err != nil {
		t.Fatal(err)
	}

	// Ordering 1: the pause POST arrives after the run settled at the gate.
	waiting := gateRaceRun("run-gate-already-waiting", "waiting", false)
	if err := s.PutRun(waiting); err != nil {
		t.Fatal(err)
	}
	err := e.Pause(waiting.ID)
	if err == nil || !strings.Contains(err.Error(), "无需暂停") {
		t.Fatalf("pause at gate err = %v", err)
	}
	got, _ := s.RunState(waiting.ID)
	if got.PauseRequested || got.Status != "waiting" {
		t.Fatalf("pause at gate left state: status=%s pause=%v", got.Status, got.PauseRequested)
	}

	// Ordering 2: the flag landed (crash window, stale row, lost race) and the
	// run is already waiting at the gate. Approving the gate must proceed and
	// clear the stale flag, exactly like Reject already does.
	stale := gateRaceRun("run-gate-stale-flag", "waiting", false)
	if err := s.PutRun(stale); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestRunPause(stale.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.Approve(stale.ID, "accept", "批准"); err != nil {
		t.Fatalf("approve with stale pause flag failed: %v", err)
	}
	got, _ = s.RunState(stale.ID)
	if got.PauseRequested || got.Status != "running" || got.Nodes["accept"].Status != "succeeded" {
		t.Fatalf("approve with stale pause flag did not continue: status=%s pause=%v accept=%s",
			got.Status, got.PauseRequested, got.Nodes["accept"].Status)
	}

	// Ordering 3: the same stale flag reached through the paused-run panel's
	// resume action: resume drops the flag and keeps the gate waiting instead
	// of erroring "paused node not found".
	panel := gateRaceRun("run-gate-stale-resume", "waiting", false)
	if err := s.PutRun(panel); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestRunPause(panel.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.ResumePaused(panel.ID, "继续"); err != nil {
		t.Fatalf("resume with stale pause flag failed: %v", err)
	}
	got, _ = s.RunState(panel.ID)
	if got.PauseRequested || got.Status != "waiting" || got.Nodes["accept"].Status != "waiting_approval" {
		t.Fatalf("resume with stale pause flag did not restore the gate: status=%s pause=%v accept=%s",
			got.Status, got.PauseRequested, got.Nodes["accept"].Status)
	}
	// After the flag is dropped the gate is approvable again.
	if err := e.Approve(panel.ID, "accept", "批准"); err != nil {
		t.Fatalf("approve after resume failed: %v", err)
	}
}

// TestPauseAtWithNothingToParkSettlesAtGateAndDropsFlag covers the scheduler
// path: the pause check fires on a tick whose gate was already parked, so
// pauseAt has no running node to park. It must settle the run at the gate and
// clear the flag instead of parking the run as paused.
func TestPauseAtWithNothingToParkSettlesAtGateAndDropsFlag(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	e.executeRuns = false
	// The gate node is parked and the run is still "running" (the park happens
	// on the next tick); the pause flag was set in between.
	racing := gateRaceRun("run-gate-pause-at", "running", false)
	racing.Nodes["accept"].Status = "waiting_approval"
	if err := s.PutRun(racing); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestRunPause(racing.ID); err != nil {
		t.Fatal(err)
	}
	e.pauseAt(racing.ID, 0, "运行已由用户暂停")
	got, _ := s.RunState(racing.ID)
	if got.PauseRequested || got.Status != "waiting" || got.Nodes["accept"].Status != "waiting_approval" {
		t.Fatalf("pauseAt did not settle at the gate: status=%s pause=%v accept=%s",
			got.Status, got.PauseRequested, got.Nodes["accept"].Status)
	}
	// The gate decision stays available after the absorbed pause.
	if err := e.Approve(racing.ID, "accept", "批准"); err != nil {
		t.Fatalf("approve after absorbed pause failed: %v", err)
	}
}

// TestParkRunForApprovalDropsRacingPauseFlag covers the flag landing between
// the scheduler's pause check and its park: the guarded park update clears the
// flag, but only when no pause checkpoint exists.
func TestParkRunForApprovalDropsRacingPauseFlag(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	racing := gateRaceRun("run-gate-park-race", "running", false)
	if err := s.PutRun(racing); err != nil {
		t.Fatal(err)
	}
	if err := s.TryAcquireRunLease(racing.ID, "instance-a", racing.Generation, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestRunPause(racing.ID); err != nil {
		t.Fatal(err)
	}
	leased, _ := s.RunState(racing.ID)
	parked, err := s.ParkRunForApproval(leased, len(pauseCheckpoints(leased)) == 0)
	if err != nil || !parked {
		t.Fatalf("park with racing pause flag = %v, %v", parked, err)
	}
	got, _ := s.RunState(racing.ID)
	if got.PauseRequested || got.Status != "waiting" {
		t.Fatalf("park kept the racing pause flag: status=%s pause=%v", got.Status, got.PauseRequested)
	}

	// With a real user-pause checkpoint parked, the park keeps the flag: the
	// checkpoint is what resume continues.
	checkpoint := gateRaceRun("run-gate-park-checkpoint", "running", false)
	checkpoint.Nodes["work"].Status = "waiting_approval"
	checkpoint.Nodes["work"].Activity = "已由用户暂停，继续后脚本将从头执行"
	if err := s.PutRun(checkpoint); err != nil {
		t.Fatal(err)
	}
	if err := s.TryAcquireRunLease(checkpoint.ID, "instance-a", checkpoint.Generation, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestRunPause(checkpoint.ID); err != nil {
		t.Fatal(err)
	}
	leased, _ = s.RunState(checkpoint.ID)
	parked, err = s.ParkRunForApproval(leased, len(pauseCheckpoints(leased)) == 0)
	if err != nil || !parked {
		t.Fatalf("park with pause checkpoint = %v, %v", parked, err)
	}
	got, _ = s.RunState(checkpoint.ID)
	if !got.PauseRequested || got.Status != "waiting" {
		t.Fatalf("park dropped a real pause checkpoint's flag: status=%s pause=%v", got.Status, got.PauseRequested)
	}
}

// TestApproveStaysBlockedWhenPauseParkedCheckpoint keeps the guard's real
// purpose: while a pause actually parked a checkpoint, the decision stays
// closed and resume is the designated continuation.
func TestApproveStaysBlockedWhenPauseParkedCheckpoint(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	e.executeRuns = false
	if err := s.PutWorkflow(gateRaceWorkflow()); err != nil {
		t.Fatal(err)
	}
	pausedScript := gateRaceRun("run-paused-script", "waiting", false)
	pausedScript.WorkflowSnapshot = gateRaceWorkflow()
	pausedScript.WorkflowSnapshot.Nodes[0].Type = "command"
	pausedScript.Nodes["work"] = &domain.NodeRun{NodeID: "work", Status: "waiting_approval", Attempt: 1, Activity: "已由用户暂停，继续后脚本将从头执行"}
	pausedScript.Nodes["accept"] = &domain.NodeRun{NodeID: "accept", Status: "pending"}
	if err := s.PutRun(pausedScript); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestRunPause(pausedScript.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.Approve(pausedScript.ID, "work", "批准"); err == nil || !strings.Contains(err.Error(), "not waiting for approval") {
		t.Fatalf("approve on user-paused node err = %v", err)
	}
	if err := e.ResumePaused(pausedScript.ID, "继续"); err != nil {
		t.Fatalf("resume on user-paused node err = %v", err)
	}
	got, _ := s.RunState(pausedScript.ID)
	if got.Status != "running" || got.Nodes["work"].Status != "pending" {
		t.Fatalf("resume did not continue the paused script: status=%s work=%s", got.Status, got.Nodes["work"].Status)
	}
}

func TestParallelGateCannotConsumePauseBeforeSiblingParks(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	e.executeRuns = false
	run := gateRaceRun("run-gate-with-live-sibling", "running", true)
	run.WorkflowSnapshot.Nodes = append(run.WorkflowSnapshot.Nodes, domain.WorkflowNode{ID: "parallel", Type: "agent"})
	run.Nodes["parallel"] = &domain.NodeRun{NodeID: "parallel", Status: "running", Attempt: 1}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestRunPause(run.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.Approve(run.ID, "accept", "too early"); err == nil {
		t.Fatal("approval consumed a pause while a parallel step was still running")
	}
	current, ok := s.RunState(run.ID)
	if !ok || !current.PauseRequested || current.Nodes["accept"].Status != "waiting_approval" {
		t.Fatalf("approval changed a pending pause: %+v", current)
	}
}

func TestApprovalPreservesConcurrentRunControl(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		request func(*repo.RunsRepo, string) (domain.Run, error)
	}{
		{"new cancellation at a stale pause gate", "waiting", (*repo.RunsRepo).RequestRunCancel},
		{"new pause while a parallel step is running", "running", (*repo.RunsRepo).RequestRunPause},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s := newRecoveryEngine(t)
			e.executeRuns = false
			run := gateRaceRun("run-approval-control-race", tt.status, false)
			if tt.status == "running" {
				run.WorkflowSnapshot.Nodes = append(run.WorkflowSnapshot.Nodes, domain.WorkflowNode{ID: "parallel", Type: "agent"})
				run.Nodes["parallel"] = &domain.NodeRun{NodeID: "parallel", Status: "running", Attempt: 1}
			}
			if err := s.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if tt.status == "waiting" {
				if _, err := s.RequestRunPause(run.ID); err != nil {
					t.Fatal(err)
				}
			}

			// Insert a real control request after the approval has read the run
			// row and before it tries to save the decision. The callback makes
			// this ordering deterministic without delaying either operation.
			var raced domain.Run
			var raceErr error
			interleaved := false
			if err := s.DB.Callback().Query().After("gorm:query").Register("test:request_control_after_approval_snapshot", func(db *gorm.DB) {
				if !interleaved && db.Statement.Table == "runs" && db.Error == nil {
					interleaved = true
					raced, raceErr = tt.request(s.RunsRepo, run.ID)
				}
			}); err != nil {
				t.Fatal(err)
			}

			// Existing clients may omit a node expectation.
			err := e.Approve(run.ID, "accept", "Approval from the old snapshot")
			if !interleaved || raceErr != nil {
				t.Fatalf("control did not interleave: issued=%v err=%v", interleaved, raceErr)
			}
			got, ok := s.RunState(run.ID)
			if !ok || got.Revision != raced.Revision || got.CancelRequested != raced.CancelRequested ||
				got.PauseRequested != raced.PauseRequested || got.Nodes["accept"].Status != "waiting_approval" {
				t.Fatalf("approval overwrote newer control: got revision=%d cancel=%v pause=%v gate=%v; want revision=%d cancel=%v pause=%v (approval error=%v)",
					got.Revision, got.CancelRequested, got.PauseRequested, got.Nodes["accept"], raced.Revision, raced.CancelRequested, raced.PauseRequested, err)
			}
			if !errors.Is(err, repo.ErrRunDecisionStale) {
				t.Fatalf("approval error = %v, want stale decision", err)
			}
		})
	}
}

func TestGatePauseSettlementPreservesConcurrentDecision(t *testing.T) {
	tests := []struct {
		name       string
		approve    bool
		afterTable string
	}{
		{name: "approval before the pause read", approve: true},
		{name: "cancellation before the pause read"},
		{name: "approval between the header and node reads", approve: true, afterTable: "runs"},
		{name: "cancellation between the header and node reads", afterTable: "runs"},
		{name: "approval after the whole pause read", approve: true, afterTable: "run_artifacts"},
		{name: "cancellation after the whole pause read", afterTable: "run_artifacts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			worker, store := newRecoveryEngine(t)
			worker.executeRuns = false
			control := New(store, worker.sandboxes)
			control.executeRuns = false
			run := gateRaceRun("run-gate-settlement-interleaving", "waiting", false)
			if err := store.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if _, err := store.RequestRunPause(run.ID); err != nil {
				t.Fatal(err)
			}
			var decisionErr error
			var decided domain.Run
			interleaved := false
			decide := func() {
				interleaved = true
				if tt.approve {
					decisionErr = control.Approve(run.ID, "accept", "Concurrent approval")
				} else {
					decisionErr = control.Cancel(run.ID)
				}
				decided, _ = store.RunState(run.ID)
			}
			// The worker and the decision use distinct engine instances. The
			// callback fixes the order at a specific read without timing delays.
			if tt.afterTable == "" {
				decide()
			} else if err := store.DB.Callback().Query().After("gorm:query").Register("test:decision_during_gate_pause", func(db *gorm.DB) {
				if !interleaved && db.Statement.Table == tt.afterTable && db.Error == nil {
					decide()
				}
			}); err != nil {
				t.Fatal(err)
			}
			worker.pauseAt(run.ID, run.Generation, "Stale pause worker")
			got, found := store.RunState(run.ID)
			if !interleaved || decisionErr != nil || decided.ID == "" || !found {
				t.Fatalf("did not complete the concurrent decision: triggered=%v err=%v found=%v", interleaved, decisionErr, found)
			}
			if tt.approve && (decided.Status != "running" || decided.Nodes["accept"].Status != "succeeded") {
				t.Fatalf("approval did not land: status=%s gate=%s", decided.Status, decided.Nodes["accept"].Status)
			}
			if !tt.approve && decided.Status != "cancelled" {
				t.Fatalf("cancellation did not land: status=%s", decided.Status)
			}
			if got.Revision != decided.Revision || got.Status != decided.Status || got.Nodes["accept"].Status != decided.Nodes["accept"].Status ||
				got.PauseRequested != decided.PauseRequested || got.CancelRequested != decided.CancelRequested {
				t.Fatalf("stale pause overwrote revision %d: got revision=%d status=%s gate=%s pause=%v cancel=%v", decided.Revision, got.Revision,
					got.Status, got.Nodes["accept"].Status, got.PauseRequested, got.CancelRequested)
			}
		})
	}
}

// An invalid approval must not reserve the gate or block a retry on another worker.
func TestInvalidApprovalPreservesRunLease(t *testing.T) {
	e, s := newRecoveryEngine(t)
	for _, tc := range []struct {
		name, status string
		cancel, live bool
	}{
		{"stale attempt", "waiting", false, false},
		{"stale attempt with live lease", "running", false, true},
		{"cancellation requested", "waiting", true, false},
		{"already cancelled", "cancelled", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := gateRaceRun("gate-"+strings.ReplaceAll(tc.name, " ", "-"), tc.status, false)
			if tc.status == "cancelled" {
				run.Nodes["accept"].Status = "cancelled"
			}
			if err := s.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if tc.cancel {
				if _, err := s.RequestRunCancel(run.ID); err != nil {
					t.Fatal(err)
				}
			}
			if tc.live {
				if err := s.TryAcquireRunLease(run.ID, e.instanceID, run.Generation, time.Minute); err != nil {
					t.Fatal(err)
				}
			}
			var expected []NodeExpectation
			if !tc.cancel && tc.status != "cancelled" {
				expected = []NodeExpectation{{NodeID: "accept", Status: "waiting_approval", Attempt: 2}}
			}
			before, ok := s.RunState(run.ID)
			if !ok {
				t.Fatal("missing test run")
			}
			if err := e.Approve(run.ID, "accept", "", expected...); err == nil {
				t.Fatal("invalid approval accepted")
			}
			after, ok := s.RunState(run.ID)
			if !ok || after.Generation != before.Generation || after.Revision != before.Revision ||
				after.OwnerInstanceID != before.OwnerInstanceID || !after.LeaseUntil.Equal(before.LeaseUntil) {
				t.Fatalf("rejected approval changed lease or revision: generation %d -> %d, expiry %v -> %v, revision %d -> %d",
					before.Generation, after.Generation, before.LeaseUntil, after.LeaseUntil, before.Revision, after.Revision)
			}
		})
	}
}

// Cancel immediately after either the initial read or the lease refresh.
// Release only a lease that was not renewed by another writer.
// A decision at another instance can win after our snapshot and before the
// guarded write. Do not lease the resulting terminal or newly runnable row.
func TestParkedApprovalPreservesWinningDecision(t *testing.T) {
	for _, status := range []string{"cancelled", "failed", "running", "waiting"} {
		t.Run(status, func(t *testing.T) {
			e, s := newRecoveryEngine(t)
			r := gateRaceRun("gate-lease", "waiting", false)
			r.Generation = 1
			if err := s.PutRun(r); err != nil {
				t.Fatal(err)
			}
			injected := false
			var injectionErr error
			if err := s.DB.Callback().Query().After("gorm:query").Register("test:other_decision", func(db *gorm.DB) {
				if injected || db.Statement.Table != "run_artifacts" || db.Error != nil {
					return
				}
				injected = true
				changes := map[string]any{"status": status, "revision": gorm.Expr("revision+1"), "cancel_requested": status == "cancelled"}
				if status == "waiting" {
					// The exiting scheduler still owns this generation.
					changes["owner_instance_id"] = e.instanceID
					changes["lease_until"] = time.Now().UTC().Add(time.Minute)
					changes["cancel_requested"] = true
				}
				injectionErr = s.DB.Table("runs").Where("id = ?", r.ID).UpdateColumns(changes).Error
			}); err != nil {
				t.Fatal(err)
			}
			err := e.Approve(r.ID, "accept", "stale")
			if !injected || injectionErr != nil || err == nil {
				t.Fatalf("approval=%v injected=%t injection=%v", err, injected, injectionErr)
			}
			got, ok := s.RunState(r.ID)
			if !ok || got.Status != status || got.Generation != r.Generation || got.Nodes["accept"].Status != "waiting_approval" {
				t.Fatalf("winner changed: status=%s generation=%d owner=%s", got.Status, got.Generation, got.OwnerInstanceID)
			}
			if status == "waiting" {
				if got.OwnerInstanceID != e.instanceID || got.LeaseUntil.IsZero() {
					t.Fatal("released the exiting scheduler's lease")
				}
			} else if got.OwnerInstanceID != "" || !got.LeaseUntil.IsZero() {
				t.Fatal("rejected decision left a lease")
			}
		})
	}
}

func TestParkedApprovalReleasesLeaseWhenDrainingDuringCommit(t *testing.T) {
	e, s := newRecoveryEngine(t)
	r := gateRaceRun("gate-drain", "waiting", false)
	r.Generation = 1
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	drained := false
	if err := s.DB.Callback().Update().After("gorm:update").Register("test:drain_at_approval", func(db *gorm.DB) {
		if drained || db.Statement.Table != "runs" || db.Error != nil {
			return
		}
		drained = true
		e.mu.Lock()
		e.draining = true
		e.mu.Unlock()
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Approve(r.ID, "accept", ""); err != nil {
		t.Fatal(err)
	}
	got, ok := s.RunState(r.ID)
	if !drained || !ok || got.Status != "running" || got.Nodes["accept"].Status != "succeeded" || got.Generation != 2 || got.OwnerInstanceID != "" || !got.LeaseUntil.IsZero() {
		t.Fatalf("drain=%t status=%s generation=%d lease remained=%t", drained, got.Status, got.Generation, got.OwnerInstanceID != "")
	}
}
