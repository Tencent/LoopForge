package engine

import (
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func newSquadTestRun() domain.Run {
	members := []domain.SquadMember{{ID: "writer", Name: "Writer"}, {ID: "reviewer", Name: "Reviewer"}, {ID: "analyst", Name: "Analyst"}}
	first := squadTurn(1, members[0])
	return domain.Run{ID: "squad-test", WorkflowID: "agent-squad", Status: "running", WorkflowSnapshot: domain.WorkflowDefinition{
		ID: "agent-squad", Squad: &domain.AgentSquad{Members: members, MaxTurns: 3}, Nodes: []domain.WorkflowNode{first},
	}, Nodes: map[string]*domain.NodeRun{first.ID: {NodeID: first.ID, Status: "running"}}}
}

func TestSquadRoutesFromResultsAndReplaysFromPrefix(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := &Engine{repo: s}
	r := newSquadTestRun()
	first := r.WorkflowSnapshot.Nodes[0]
	if err := e.commitSquadDecision(&r, first, `Work is ready.
LOOPFORGE_SQUAD {"action":"handoff","to":"analyst","summary":"Check receipt 317"}`); err != nil {
		t.Fatal(err)
	}
	second := r.WorkflowSnapshot.Nodes[1]
	if second.AgentID != "analyst" || len(r.WorkflowSnapshot.Nodes) != 2 {
		t.Fatalf("unexpected route: %#v", r.WorkflowSnapshot.Nodes)
	}
	r.Nodes[first.ID].Status = "waiting_approval"
	if ready := readyNodes(r.WorkflowSnapshot, r); len(ready) != 0 {
		t.Fatalf("dispatched before manual approval: %v", ready)
	}
	r.Nodes[first.ID].Status = "succeeded"
	if ready := readyNodes(r.WorkflowSnapshot, r); len(ready) != 1 || ready[0].ID != second.ID {
		t.Fatalf("ready: %v", ready)
	}
	if prompt := squadTurnPrompt(r, second); !strings.Contains(prompt, "receipt 317") || !strings.Contains(prompt, "reviewer") {
		t.Fatalf("missing handoff or roster in prompt: %v", prompt)
	}
	if err := e.commitSquadDecision(&r, second, `LOOPFORGE_SQUAD {"action":"handoff","to":"writer","summary":"Revise the total"}`); err != nil {
		t.Fatal(err)
	}
	r.Nodes[second.ID].Status = "succeeded"
	third := r.WorkflowSnapshot.Nodes[2]
	if third.AgentID != "writer" || third.ID == first.ID {
		t.Fatalf("revisit reused a turn: %#v", third)
	}
	if err := e.commitSquadDecision(&r, third, `LOOPFORGE_SQUAD {"action":"finish","summary":"Receipt fixed"}`); err != nil {
		t.Fatal(err)
	}
	r.Nodes[third.ID].Status = "succeeded"
	if !allSucceeded(r.WorkflowSnapshot, r) || len(r.Events) != 3 {
		t.Fatalf("incomplete run: %v", r.Events)
	}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	r, _ = s.RunProgress(r.ID)
	rewindSquad(&r, second.ID)
	r.Nodes[second.ID].Status = "pending"
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	r, _ = s.RunProgress(r.ID)
	if len(r.Nodes) != 2 || len(r.WorkflowSnapshot.Edges) != 1 || r.Nodes[second.ID].SquadDecision != nil || r.Nodes[first.ID].SquadDecision.To != "analyst" {
		t.Fatalf("rewind did not retain just the prefix: %#v", r)
	}
	if err := e.commitSquadDecision(&r, second, `LOOPFORGE_SQUAD {"action":"handoff","to":"reviewer","summary":"Independently verify"}`); err != nil {
		t.Fatal(err)
	}
	newThird := r.WorkflowSnapshot.Nodes[2]
	if newThird.ID == third.ID || newThird.AgentID != "reviewer" {
		t.Fatalf("replay did not get a fresh turn: %#v", newThird)
	}
}

func TestSquadStopsWithoutDispatchingInvalidOrExhaustedTurns(t *testing.T) {
	for _, tc := range []struct {
		name, output string
		budget       int
	}{
		{"missing", "done", 6},
		{"trailing prose", "LOOPFORGE_SQUAD {\"action\":\"finish\",\"summary\":\"done\"}\nactually pending", 6},
		{"foreign role", `LOOPFORGE_SQUAD {"action":"handoff","to":"foreign","summary":"inspect"}`, 6},
		{"self", `LOOPFORGE_SQUAD {"action":"handoff","to":"writer","summary":"again"}`, 6},
		{"unknown action", `LOOPFORGE_SQUAD {"action":"run","summary":"no"}`, 6},
		{"ambiguous finish", `LOOPFORGE_SQUAD {"action":"finish","to":"writer","summary":"done"}`, 6},
		{"budget", `LOOPFORGE_SQUAD {"action":"handoff","to":"reviewer","summary":"more needed"}`, 1},
		{"empty summary", `LOOPFORGE_SQUAD {"action":"finish","summary":" "}`, 6},
		{"blocked", `LOOPFORGE_SQUAD {"action":"blocked","summary":"Need the receipt"}`, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newSquadTestRun()
			r.WorkflowSnapshot.Squad.MaxTurns = tc.budget
			err := (&Engine{}).commitSquadDecision(&r, r.WorkflowSnapshot.Nodes[0], tc.output)
			if err == nil || len(r.Nodes) != 1 || len(r.WorkflowSnapshot.Edges) != 0 {
				t.Fatalf("error=%v nodes=%d", err, len(r.Nodes))
			}
		})
	}
	r := newSquadTestRun()
	r.WorkflowSnapshot.Squad.MaxTurns = 1
	if err := (&Engine{}).commitSquadDecision(&r, r.WorkflowSnapshot.Nodes[0], `LOOPFORGE_SQUAD {"action":"finish","summary":"One turn is enough"}`); err != nil {
		t.Fatal(err)
	}
	// A handoff over budget fails the turn but keeps the requested handoff,
	// like a blocked decision, so the squad timeline shows why.
	r = newSquadTestRun()
	r.WorkflowSnapshot.Squad.MaxTurns = 1
	first := r.WorkflowSnapshot.Nodes[0]
	if err := (&Engine{}).commitSquadDecision(&r, first, `LOOPFORGE_SQUAD {"action":"handoff","to":"reviewer","summary":"Needs an independent check"}`); err == nil {
		t.Fatal("handoff over the turn budget succeeded")
	}
	if d := r.Nodes[first.ID].SquadDecision; d == nil || d.Action != "handoff" || d.To != "reviewer" || d.Summary != "Needs an independent check" {
		t.Fatalf("over-budget handoff decision = %+v", d)
	}
	if len(r.WorkflowSnapshot.Nodes) != 1 || len(r.Nodes) != 1 {
		t.Fatalf("over-budget handoff added a turn: nodes=%d", len(r.WorkflowSnapshot.Nodes))
	}
}

func TestSquadApproveBeforeHandoffReturnsToSpeaker(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := &Engine{repo: s}
	r := newSquadTestRun()
	first := r.WorkflowSnapshot.Nodes[0]
	n := r.Nodes[first.ID]
	r.Status, n.Status, n.Activity = "waiting", "waiting_approval", "等待人工确认"
	n.GateResult = &domain.GateResult{Decision: "human", ActionRequired: "Which receipt?"}
	n.SessionID = "previous-session"
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	if err := e.Approve(r.ID, first.ID, "Use receipt 317"); err != nil {
		t.Fatal(err)
	}
	r, _ = s.RunProgress(r.ID)
	n = r.Nodes[first.ID]
	ready := readyNodes(r.WorkflowSnapshot, r)
	if r.Status != "running" || len(ready) != 1 || ready[0].ID != first.ID || n.Status != "pending" || n.SquadDecision != nil || !strings.Contains(n.Feedback, "Use receipt 317") || n.ResumeSessionID != "previous-session" {
		t.Fatalf("approval lost speaker or human context: %#v", n)
	}
}

func TestSquadRejectKeepsHumanContextOnSurvivingTurn(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	e := &Engine{repo: s}
	r := newSquadTestRun()
	first := r.WorkflowSnapshot.Nodes[0]
	if err := e.commitSquadDecision(&r, first, `LOOPFORGE_SQUAD {"action":"handoff","to":"reviewer","summary":"Review first draft"}`); err != nil {
		t.Fatal(err)
	}
	second := r.WorkflowSnapshot.Nodes[1]
	r.Nodes[first.ID].Status = "succeeded"
	r.Nodes[first.ID].Attempt = 2
	r.Nodes[second.ID].Status = "waiting_approval"
	r.Status = "waiting"
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	if err := e.Reject(r.ID, domain.RejectRequest{NodeID: second.ID, TargetID: first.ID, Reason: "Revisit", Context: "Clarify the amount"}); err != nil {
		t.Fatal(err)
	}
	saved, ok := s.Run(r.ID)
	if !ok || len(saved.WorkflowSnapshot.Nodes) != 1 || saved.Nodes[second.ID] != nil {
		t.Fatal("rewind did not retain just the first turn")
	}
	if !strings.Contains(saved.Nodes[first.ID].Feedback, "Clarify the amount") {
		t.Fatal("missing feedback for the new attempt")
	}
	for _, a := range saved.Artifacts {
		if a.Name == "human-context" && a.NodeID == first.ID && a.Attempt == 2 && strings.Contains(a.Content, "Clarify the amount") {
			return
		}
	}
	t.Fatalf("human-context.md was not attached to the surviving turn %s: %+v", first.ID, saved.Artifacts)
}

// Replaying a squad round on a run whose workspace was reclaimed must keep the
// rewind: the cleanup path reloads the run from storage after the rewind, so
// without re-applying it the stale later rounds and the kept round decision
// come back and the next handoff hits the turn limit.
func TestSquadReplayAfterWorkspaceCleanupKeepsTheRewoundPrefix(t *testing.T) {
	e, s := newRecoveryEngine(t)
	e.executeRuns = false
	r := newSquadTestRun()
	r.ID = "squad-replay-cleaned"
	r.Status = "failed"
	r.WorkflowSnapshot.Squad.MaxTurns = 2
	first := r.WorkflowSnapshot.Nodes[0]
	if err := e.commitSquadDecision(&r, first, `Work is ready.
LOOPFORGE_SQUAD {"action":"handoff","to":"reviewer","summary":"Check receipt 317"}`); err != nil {
		t.Fatal(err)
	}
	second := r.WorkflowSnapshot.Nodes[1]
	r.Nodes[first.ID].Status = "succeeded"
	if err := e.commitSquadDecision(&r, second, `LOOPFORGE_SQUAD {"action":"finish","summary":"Receipt fixed"}`); err != nil {
		t.Fatal(err)
	}
	r.Nodes[second.ID].Status = "succeeded"
	r.WorkspaceCleanedAt = time.Now().UTC()
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	if err := e.Retry(r.ID, first.ID, "重跑", "请独立复核收据"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RunState(r.ID)
	if len(got.WorkflowSnapshot.Nodes) != 1 || len(got.WorkflowSnapshot.Edges) != 0 ||
		got.Nodes[first.ID].SquadDecision != nil || got.Nodes[second.ID] != nil {
		t.Fatalf("cleanup reload dropped the squad rewind: nodes=%d edges=%d firstDecision=%v staleSecond=%v",
			len(got.WorkflowSnapshot.Nodes), len(got.WorkflowSnapshot.Edges), got.Nodes[first.ID].SquadDecision, got.Nodes[second.ID])
	}
	if got.Status != "running" || got.Nodes[first.ID].Status != "pending" || !got.WorkspaceCleanedAt.IsZero() {
		t.Fatalf("replayed run = %+v", got)
	}
	// The surviving round hands off again within the turn limit; the stale
	// round must no longer count against it.
	if err := e.commitSquadDecision(&got, got.WorkflowSnapshot.Nodes[0], `LOOPFORGE_SQUAD {"action":"handoff","to":"reviewer","summary":"Independently verify"}`); err != nil {
		t.Fatalf("handoff after replay: %v", err)
	}
	if fresh := got.WorkflowSnapshot.Nodes[1]; len(got.WorkflowSnapshot.Nodes) != 2 || fresh.ID == second.ID || fresh.AgentID != "reviewer" {
		t.Fatalf("replay did not get a fresh round: %#v", got.WorkflowSnapshot.Nodes)
	}
}
