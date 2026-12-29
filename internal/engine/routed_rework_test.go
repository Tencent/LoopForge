package engine

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func routedReworkWorkflow() domain.WorkflowDefinition {
	return domain.WorkflowDefinition{
		ID: "routed-rework", Name: "routed rework", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{
			{ID: "classify", Type: "script", Script: "echo classify", MaxAttempts: 1, DefaultTarget: "dev"},
			{ID: "dev", Type: "script", Script: "echo dev", MaxAttempts: 1},
			{ID: "fix", Type: "script", Script: "echo fix", MaxAttempts: 1},
			{ID: "review", Type: "script", Script: "echo review", MaxAttempts: 1, JoinRule: "none_failed_min_one_success"},
			{ID: "gate", Type: "approval", RejectTo: "fix", MaxReworks: 1},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "router-dev", Source: "classify", Target: "dev"},
			{ID: "router-fix", Source: "classify", Target: "fix", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"fix"}}},
			{ID: "dev-review", Source: "dev", Target: "review"},
			{ID: "fix-review", Source: "fix", Target: "review"},
			{ID: "review-gate", Source: "review", Target: "gate"},
		},
	}
}

func routedReworkArtifact(artifacts []domain.Artifact, id string) (domain.Artifact, bool) {
	for _, artifact := range artifacts {
		if artifact.ID == id {
			return artifact, true
		}
	}
	return domain.Artifact{}, false
}

func TestRoutedReworkIntegrationConflict(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	wf := routedReworkWorkflow()
	wf.Nodes[2].Type = "agent"
	r := domain.Run{ID: "conflict", WorkflowSnapshot: wf, WorkflowID: wf.ID, Status: "running", Nodes: map[string]*domain.NodeRun{}}
	for _, node := range wf.Nodes {
		r.Nodes[node.ID] = &domain.NodeRun{NodeID: node.ID, Status: "succeeded", Attempt: 1}
	}
	r.Nodes["classify"].RouteDecision = &domain.RouteDecision{EdgeKeyVersion: 1, SelectedEdges: map[string]bool{"id:router-dev": true}}
	r.Nodes["fix"].Status = "skipped"
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	if err := (&Engine{repo: s}).requeueIntegrationConflict(r.ID, "main", []string{"file.go"}); err != nil {
		t.Fatal(err)
	}
	got, ok := s.RunState(r.ID)
	if !ok {
		t.Fatal("missing run")
	}
	propagateSkipped(wf, &got)
	if ready := readyNodes(wf, got); len(ready) != 1 || ready[0].ID != "fix" {
		t.Fatalf("ready=%v", ready)
	}
}

func TestRoutedReworkRejectSkippedTarget(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("routed-rework-control", "", 0, false)

	wf := routedReworkWorkflow()
	wf.Nodes[4].MaxReworks = 0
	wantRoute := &domain.RouteDecision{
		SelectedEdges:  map[string]bool{"id:router-dev": true, "id:router-fix": false},
		EdgeKeyVersion: 1,
	}
	devArtifact := domain.Artifact{
		ID: "dev-original", NodeID: "dev", Attempt: 1,
		Name: "dev-result", Path: "dev.md", MediaType: "text/markdown", CreatedAt: time.Now().UTC(),
	}
	setArtifactBody(&devArtifact, []byte("original dev output"))
	run := domain.Run{
		ID:               "routed-rework-run",
		WorkflowID:       wf.ID,
		WorkflowSnapshot: wf,
		Status:           "failed",
		Nodes: map[string]*domain.NodeRun{
			"classify": {NodeID: "classify", Status: "succeeded", Attempt: 1, RouteDecision: wantRoute},
			"dev":      {NodeID: "dev", Status: "succeeded", Attempt: 1, Output: "dev done"},
			"fix":      {NodeID: "fix", Status: "skipped", SkipReason: "classify 默认路由选择 dev"},
			"review":   {NodeID: "review", Status: "succeeded", Attempt: 1},
			"gate": {NodeID: "gate", Status: "failed", Attempt: 1,
				GateResult: &domain.GateResult{Decision: "rework", Reason: "send back to fix"}},
		},
		Artifacts: []domain.Artifact{devArtifact},
	}
	run.Artifacts[0].RunID = run.ID
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}

	assertRouteUnchanged := func(t *testing.T, got domain.Run) {
		t.Helper()
		classify := got.Nodes["classify"]
		if classify == nil || classify.Attempt != 1 || !reflect.DeepEqual(classify.RouteDecision, wantRoute) {
			t.Fatalf("classify route changed: %+v", classify)
		}
		if dev := got.Nodes["dev"]; dev == nil || dev.Status != "succeeded" || dev.Attempt != 1 {
			t.Fatalf("dev must not rerun: %+v", dev)
		}
	}

	// A manual reject from review has no rework verdict or configured repair target.
	if err := e.Reject(run.ID, domain.RejectRequest{NodeID: "review", TargetID: "fix"}); err == nil {
		t.Fatal("manual reject bypassed the route")
	}
	// Reject without an explicit TargetID follows gate.RejectTo=fix.
	if err := e.Reject(run.ID, domain.RejectRequest{
		NodeID: "gate", Reason: "fix the routed branch", Context: "keep dev output",
	}); err != nil {
		t.Fatal(err)
	}
	afterReject, ok := s.RunState(run.ID)
	if !ok {
		t.Fatal("run missing after reject")
	}
	if afterReject.Status != "running" {
		t.Fatalf("run status after reject = %q", afterReject.Status)
	}
	fix := afterReject.Nodes["fix"]
	if fix == nil || fix.Status != "pending" || fix.ReworkCount != 1 {
		t.Fatalf("fix after reject = %+v", fix)
	}
	if !strings.Contains(fix.Feedback, "fix the routed branch") || !strings.Contains(fix.Feedback, "keep dev output") {
		t.Fatalf("fix feedback lost reason/context: %q", fix.Feedback)
	}
	if review := afterReject.Nodes["review"]; review == nil || review.Status != "pending" {
		t.Fatalf("review after reject = %+v", review)
	}
	if gate := afterReject.Nodes["gate"]; gate == nil || gate.Status != "pending" || gate.GateResult != nil {
		t.Fatalf("gate after reject = %+v", gate)
	}
	assertRouteUnchanged(t, afterReject)
	if !strings.Contains(strings.Join(upstreamNodeOutputs(wf, nodesByID(wf)["fix"], afterReject), " "), "dev done") {
		t.Fatal("repair prompt missing development output")
	}
	unconditional := wf
	unconditional.Nodes = append([]domain.WorkflowNode(nil), wf.Nodes...)
	unconditional.Nodes[0].DefaultTarget = ""
	delete(afterReject.Nodes["classify"].RouteDecision.SelectedEdges, "id:router-dev")
	if !routedReworkInputs(unconditional, afterReject, "fix")["dev"] {
		t.Fatal("unconditional development edge lost")
	}
	afterReject.Nodes["classify"].RouteDecision.SelectedEdges["id:router-dev"] = true

	propagateSkipped(wf, &afterReject)
	ready := readyNodes(wf, afterReject)
	if len(ready) != 1 || ready[0].ID != "fix" {
		t.Fatalf("ready nodes after rework = %+v", ready)
	}
	if afterReject.Nodes["fix"].Status != "pending" {
		t.Fatalf("propagateSkipped re-skipped the rework target: %+v", afterReject.Nodes["fix"])
	}

	afterReject.Artifacts = append(afterReject.Artifacts,
		domain.Artifact{ID: "dev-patch", NodeID: "dev", Attempt: 1, Name: "repository-patch"},
		domain.Artifact{ID: "old-review", NodeID: "review", Attempt: 1, Name: "review-notes"},
	)
	_, selected, stale := selectArtifactInputs(wf, nodesByID(wf)["fix"], afterReject)
	if artifact, ok := routedReworkArtifact(selected, "dev-original"); !ok || artifact.Content != "original dev output" {
		t.Fatalf("dev original artifact not visible to fix: selected=%+v stale=%v", selected, stale)
	}
	if len(stale) != 0 {
		t.Fatalf("dev original artifact unexpectedly stale: %v", stale)
	}
	if len(selected) != 1 {
		t.Fatalf("repair must not reapply sibling patches or read superseded reviews: %+v", selected)
	}

	// Rework budget is spent after one reject.
	if err := e.Reject(run.ID, domain.RejectRequest{NodeID: "gate", TargetID: "fix", Reason: "over budget"}); err == nil {
		t.Fatal("rework beyond MaxReworks was accepted")
	}
	overBudget, ok := s.RunState(run.ID)
	if !ok || overBudget.Nodes["fix"].ReworkCount != 1 || overBudget.Nodes["fix"].Feedback != fix.Feedback {
		t.Fatalf("over-budget reject mutated fix: %+v", overBudget.Nodes["fix"])
	}

	// Fix completes: review becomes ready again with both sets of outputs.
	fixDone, ok := s.RunState(run.ID)
	if !ok {
		t.Fatal("run missing before fix completion")
	}
	fixDone.Nodes["fix"].Status = "succeeded"
	fixDone.Nodes["fix"].Attempt = 1
	fixDone.Nodes["fix"].Feedback = ""
	fixArtifact := domain.Artifact{
		ID: "fix-result", RunID: run.ID, NodeID: "fix", Attempt: 1,
		Name: "fix-result", Path: "fix.md", MediaType: "text/markdown", CreatedAt: time.Now().UTC(),
	}
	setArtifactBody(&fixArtifact, []byte("fixed output"))
	fixDone.Artifacts = append(fixDone.Artifacts, fixArtifact)
	if err := s.PutRun(fixDone); err != nil {
		t.Fatal(err)
	}
	afterFix, ok := s.RunState(run.ID)
	if !ok {
		t.Fatal("run missing after fix completion")
	}
	assertRouteUnchanged(t, afterFix)
	propagateSkipped(wf, &afterFix)
	ready = readyNodes(wf, afterFix)
	if len(ready) != 1 || ready[0].ID != "review" {
		t.Fatalf("ready nodes after fix = %+v", ready)
	}
	_, selected, _ = selectArtifactInputs(wf, nodesByID(wf)["review"], afterFix)
	if _, ok := routedReworkArtifact(selected, "dev-original"); !ok {
		t.Fatalf("dev original artifact disappeared after fix: %+v", selected)
	}
	if _, ok := routedReworkArtifact(selected, "fix-result"); !ok {
		t.Fatalf("fix artifact missing after fix: %+v", selected)
	}

	// Review completes: gate reruns.
	reviewDone, ok := s.RunState(run.ID)
	if !ok {
		t.Fatal("run missing before review completion")
	}
	reviewDone.Nodes["review"].Status = "succeeded"
	reviewDone.Nodes["review"].Attempt = 2
	if err := s.PutRun(reviewDone); err != nil {
		t.Fatal(err)
	}
	afterReview, ok := s.RunState(run.ID)
	if !ok {
		t.Fatal("run missing after review completion")
	}
	assertRouteUnchanged(t, afterReview)
	propagateSkipped(wf, &afterReview)
	ready = readyNodes(wf, afterReview)
	if len(ready) != 1 || ready[0].ID != "gate" {
		t.Fatalf("ready nodes after review = %+v", ready)
	}

	// Replaying the selected sibling invalidates the old fix and its outputs.
	if err := e.Reject(run.ID, domain.RejectRequest{NodeID: "gate", TargetID: "dev"}); err != nil {
		t.Fatal(err)
	}
	redo, ok := s.RunState(run.ID)
	if !ok || redo.Nodes["fix"].RoutedReworkFrom != "" || redo.Nodes["fix"].Status != "pending" {
		t.Fatalf("repair not invalidated: %+v", redo.Nodes["fix"])
	}
	propagateSkipped(wf, &redo)
	if redo.Nodes["fix"].Status != "skipped" {
		t.Fatal("repair would race development")
	}
	// A manual replay of the router must restore first-round routing rules.
	if err := e.Reject(run.ID, domain.RejectRequest{NodeID: "gate", TargetID: "classify", Reason: "reroute"}); err != nil {
		t.Fatal(err)
	}
	replayed, ok := s.RunState(run.ID)
	if !ok {
		t.Fatal("run missing after router reset")
	}
	replayed.Nodes["classify"].Status = "succeeded"
	replayed.Nodes["classify"].RouteDecision = wantRoute
	propagateSkipped(wf, &replayed)
	if replayed.Nodes["fix"].Status != "skipped" {
		t.Fatal("rework override survived a router reset")
	}
}
