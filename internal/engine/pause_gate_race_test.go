package engine

import (
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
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
