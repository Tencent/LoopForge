package engine

import (
	"errors"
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
			{ID: "gate", Type: "agent", RejectTo: "fix", MaxReworks: 1},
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

func TestRoutedReworkReplayPropagatesDependentRepairs(t *testing.T) {
	wf := domain.WorkflowDefinition{
		ID: "routed-replay",
		Nodes: []domain.WorkflowNode{
			{ID: "r1", Type: "agent"},
			{ID: "dev1", Type: "agent"},
			{ID: "fix1", Type: "agent"},
			{ID: "g1", Type: "agent", RejectTo: "fix1", MaxReworks: 1},
			{ID: "s", Type: "agent"},
			{ID: "r2", Type: "agent"},
			{ID: "fix2", Type: "agent"},
			{ID: "g2", Type: "agent", RejectTo: "fix2", MaxReworks: 1},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "r1-dev1", Source: "r1", Target: "dev1", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"dev1"}}},
			{ID: "r1-fix1", Source: "r1", Target: "fix1", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"fix1"}}},
			{ID: "dev1-g1", Source: "dev1", Target: "g1"},
			{ID: "fix1-g1", Source: "fix1", Target: "g1"},
			{ID: "fix1-s", Source: "fix1", Target: "s"},
			{ID: "r2-s", Source: "r2", Target: "s", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"s"}}},
			{ID: "r2-fix2", Source: "r2", Target: "fix2", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"fix2"}}},
			{ID: "s-g2", Source: "s", Target: "g2"},
			{ID: "fix2-g2", Source: "fix2", Target: "g2"},
		},
	}
	run := domain.Run{
		WorkflowSnapshot: wf,
		Nodes: map[string]*domain.NodeRun{
			"r1":   {NodeID: "r1", Status: "succeeded", RouteDecision: &domain.RouteDecision{EdgeKeyVersion: 1, SelectedEdges: map[string]bool{"id:r1-dev1": true, "id:r1-fix1": false}}},
			"dev1": {NodeID: "dev1", Status: "succeeded"},
			"fix1": {NodeID: "fix1", Status: "succeeded", RoutedReworkFrom: "g1"},
			"g1":   {NodeID: "g1", Status: "succeeded"},
			"s":    {NodeID: "s", Status: "succeeded"},
			"r2":   {NodeID: "r2", Status: "succeeded", RouteDecision: &domain.RouteDecision{EdgeKeyVersion: 1, SelectedEdges: map[string]bool{"id:r2-s": true, "id:r2-fix2": false}}},
			"fix2": {NodeID: "fix2", Status: "succeeded", RoutedReworkFrom: "g2"},
			"g2":   {NodeID: "g2", Status: "succeeded"},
		},
	}
	for i := range 20 {
		reset := map[string]bool{"dev1": true, "g1": true}
		resetDependentRepairs(wf, run, reset)
		for _, id := range []string{"fix1", "s", "fix2"} {
			if !reset[id] {
				t.Fatalf("iteration %d: replaying dev1 left %s active: %v", i, id, reset)
			}
		}
	}
}

func TestRoutedReworkInputsKeepActivatedRepairBranch(t *testing.T) {
	wf := domain.WorkflowDefinition{
		ID: "routed-branches",
		Nodes: []domain.WorkflowNode{
			{ID: "router", Type: "agent"},
			{ID: "dev", Type: "agent"},
			{ID: "fix1", Type: "agent"},
			{ID: "fix2", Type: "agent"},
			{ID: "review", Type: "agent", JoinRule: "none_failed_min_one_success"},
			{ID: "g1", Type: "agent", RejectTo: "fix1", MaxReworks: 1},
			{ID: "g2", Type: "agent", RejectTo: "fix2", MaxReworks: 1},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "router-dev", Source: "router", Target: "dev", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"dev"}}},
			{ID: "router-fix1", Source: "router", Target: "fix1", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"fix1"}}},
			{ID: "router-fix2", Source: "router", Target: "fix2", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"fix2"}}},
			{ID: "dev-review", Source: "dev", Target: "review"},
			{ID: "fix1-review", Source: "fix1", Target: "review"},
			{ID: "fix2-review", Source: "fix2", Target: "review"},
			{ID: "review-g1", Source: "review", Target: "g1"},
			{ID: "g1-g2", Source: "g1", Target: "g2"},
		},
	}
	run := domain.Run{
		WorkflowID: wf.ID, WorkflowSnapshot: wf,
		Nodes: map[string]*domain.NodeRun{
			"router": {NodeID: "router", Status: "succeeded", RouteDecision: &domain.RouteDecision{EdgeKeyVersion: 1, SelectedEdges: map[string]bool{
				"id:router-dev": true, "id:router-fix1": false, "id:router-fix2": false,
			}}},
			"dev":    {NodeID: "dev", Status: "succeeded", Attempt: 1, Output: "dev done"},
			"fix1":   {NodeID: "fix1", Status: "succeeded", Attempt: 1, Output: "fix1 done", RoutedReworkFrom: "g1"},
			"fix2":   {NodeID: "fix2", Status: "failed", Attempt: 1, RoutedReworkFrom: "g2"},
			"review": {NodeID: "review", Status: "succeeded", Attempt: 1},
			"g1":     {NodeID: "g1", Status: "succeeded", Attempt: 1},
			"g2":     {NodeID: "g2", Status: "succeeded", Attempt: 1},
		},
		Artifacts: []domain.Artifact{
			{ID: "dev-art", RunID: "r", NodeID: "dev", Attempt: 1, Name: "dev-result", Path: "dev.md", MediaType: "text/markdown", Content: "dev output", CreatedAt: time.Now().UTC()},
			{ID: "fix1-art", RunID: "r", NodeID: "fix1", Attempt: 1, Name: "fix1-result", Path: "fix1.md", MediaType: "text/markdown", Content: "fix1 output", CreatedAt: time.Now().UTC()},
			{ID: "fix1-patch", RunID: "r", NodeID: "fix1", Attempt: 1, Name: "repository-patch", Path: "fix1.patch", MediaType: "text/plain", Content: "diff", CreatedAt: time.Now().UTC()},
		},
	}
	inputs := routedReworkInputs(wf, run, "fix2")
	if !inputs["dev"] || !inputs["fix1"] {
		t.Fatalf("fix2 inputs = %v, want dev and activated fix1 branch", inputs)
	}
	outputs := strings.Join(upstreamNodeOutputs(wf, nodesByID(wf)["fix2"], run), "\n")
	if !strings.Contains(outputs, "[fix1]\nfix1 done") {
		t.Fatalf("fix2 prompt missing fix1 output: %q", outputs)
	}
	_, selected, _ := selectArtifactInputs(wf, nodesByID(wf)["fix2"], run)
	if _, ok := routedReworkArtifact(selected, "fix1-art"); !ok {
		t.Fatalf("fix2 artifacts missing activated fix1 output: %+v", selected)
	}
	if _, ok := routedReworkArtifact(selected, "fix1-patch"); ok {
		t.Fatalf("fix2 artifacts must not reapply fix1 patch: %+v", selected)
	}
	reset := map[string]bool{"fix1": true}
	for id := range descendants(wf, "fix1") {
		reset[id] = true
	}
	resetDependentRepairs(wf, run, reset)
	if !reset["fix2"] {
		t.Fatalf("replaying fix1 did not invalidate dependent fix2: %v", reset)
	}
}

func TestRoutedReworkRejectUpdatesReviewGate(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("routed-rework-review-gate", "", 0, false)

	wf := domain.WorkflowDefinition{
		ID: "routed-review-gates",
		Nodes: []domain.WorkflowNode{
			{ID: "router", Type: "agent"},
			{ID: "dev", Type: "agent"},
			{ID: "fix", Type: "agent"},
			{ID: "review1", Type: "agent", RejectTo: "fix", MaxReworks: 2},
			{ID: "extra", Type: "agent"},
			{ID: "review2", Type: "agent", RejectTo: "fix", MaxReworks: 2},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "router-dev", Source: "router", Target: "dev", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"dev"}}},
			{ID: "router-fix", Source: "router", Target: "fix", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"fix"}}},
			{ID: "dev-review1", Source: "dev", Target: "review1"},
			{ID: "fix-review1", Source: "fix", Target: "review1"},
			{ID: "dev-extra", Source: "dev", Target: "extra"},
			{ID: "review1-review2", Source: "review1", Target: "review2"},
			{ID: "extra-review2", Source: "extra", Target: "review2"},
		},
	}
	run := domain.Run{
		ID: "routed-review-gates-run", WorkflowID: wf.ID, WorkflowSnapshot: wf,
		Status: "failed", Nodes: map[string]*domain.NodeRun{
			"router":  {NodeID: "router", Status: "succeeded", Attempt: 1, RouteDecision: &domain.RouteDecision{EdgeKeyVersion: 1, SelectedEdges: map[string]bool{"id:router-dev": true, "id:router-fix": false}}},
			"dev":     {NodeID: "dev", Status: "succeeded", Attempt: 1},
			"fix":     {NodeID: "fix", Status: "succeeded", Attempt: 1, RoutedReworkFrom: "review1", ReworkCount: 1},
			"review1": {NodeID: "review1", Status: "succeeded", Attempt: 1},
			"extra":   {NodeID: "extra", Status: "succeeded", Attempt: 1},
			"review2": {NodeID: "review2", Status: "failed", Attempt: 1, GateResult: &domain.GateResult{Decision: "rework", Reason: "recheck extra branch"}},
		},
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if err := e.Reject(run.ID, domain.RejectRequest{NodeID: "review2", Reason: "recheck extra branch"}); err != nil {
		t.Fatal(err)
	}
	got, ok := s.RunState(run.ID)
	if !ok {
		t.Fatal("missing run")
	}
	fix := got.Nodes["fix"]
	if fix.RoutedReworkFrom != "review2" || fix.Status != "pending" || fix.ReworkCount != 2 {
		t.Fatalf("fix after second gate reject = %+v", fix)
	}
	inputs := routedReworkInputs(wf, got, "fix")
	if !inputs["dev"] || !inputs["extra"] {
		t.Fatalf("retargeted fix inputs = %v, want dev and extra", inputs)
	}
}

func TestRoutedReworkIntegrationConflictSkipsUnexecutedGate(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	wf := domain.WorkflowDefinition{
		ID: "routed-conflict-gates",
		Nodes: []domain.WorkflowNode{
			{ID: "classify", Type: "agent"},
			{ID: "dev", Type: "agent"},
			{ID: "fix", Type: "agent"},
			{ID: "review", Type: "agent", JoinRule: "none_failed_min_one_success"},
			{ID: "gate1", Type: "agent", RejectTo: "fix", MaxReworks: 1},
			{ID: "fix_check", Type: "agent", RejectTo: "fix", MaxReworks: 1},
			{ID: "stray", Type: "agent", RejectTo: "fix", MaxReworks: 1},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "classify-dev", Source: "classify", Target: "dev", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"dev"}}},
			{ID: "classify-fix", Source: "classify", Target: "fix", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"fix"}}},
			{ID: "dev-review", Source: "dev", Target: "review"},
			{ID: "fix-review", Source: "fix", Target: "review"},
			{ID: "review-gate1", Source: "review", Target: "gate1"},
			{ID: "fix-check", Source: "fix", Target: "fix_check"},
			{ID: "dev-stray", Source: "dev", Target: "stray"},
		},
	}
	run := domain.Run{
		ID: "routed-conflict-gates-run", WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "succeeded",
		Nodes: map[string]*domain.NodeRun{
			"classify":  {NodeID: "classify", Status: "succeeded", Attempt: 1, RouteDecision: &domain.RouteDecision{EdgeKeyVersion: 1, SelectedEdges: map[string]bool{"id:classify-dev": true, "id:classify-fix": false}}},
			"dev":       {NodeID: "dev", Status: "succeeded", Attempt: 1},
			"fix":       {NodeID: "fix", Status: "skipped", SkipReason: "classify selected dev"},
			"review":    {NodeID: "review", Status: "succeeded", Attempt: 1},
			"gate1":     {NodeID: "gate1", Status: "succeeded", Attempt: 1},
			"fix_check": {NodeID: "fix_check", Status: "skipped"},
			"stray":     {NodeID: "stray", Status: "succeeded", Attempt: 1},
		},
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if err := (&Engine{repo: s}).requeueIntegrationConflict(run.ID, "main", []string{"file.go"}); err != nil {
		t.Fatal(err)
	}
	got, ok := s.RunState(run.ID)
	if !ok {
		t.Fatal("missing run")
	}
	if fix := got.Nodes["fix"]; fix.Status != "pending" || fix.RoutedReworkFrom != "gate1" || fix.ReworkCount != 1 {
		t.Fatalf("fix after integration conflict = %+v", fix)
	}
	if !routedReworkInputs(wf, got, "fix")["dev"] {
		t.Fatalf("integration rework lost dev inputs: %v", routedReworkInputs(wf, got, "fix"))
	}
}

func TestRoutedReworkSOPChildInputKeepsSiblingArtifacts(t *testing.T) {
	wf := domain.WorkflowDefinition{
		ID: "routed-sop",
		Nodes: []domain.WorkflowNode{
			{ID: "router", Type: "agent"},
			{ID: "dev", Type: "agent"},
			{ID: "fix", Type: "sop"},
			{ID: "gate", Type: "agent", RejectTo: "fix", MaxReworks: 1},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "router-dev", Source: "router", Target: "dev", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"dev"}}},
			{ID: "router-fix", Source: "router", Target: "fix", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"fix"}}},
			{ID: "dev-gate", Source: "dev", Target: "gate"},
			{ID: "fix-gate", Source: "fix", Target: "gate"},
		},
	}
	parent := domain.Run{
		Input: "implement task", WorkflowID: wf.ID, WorkflowSnapshot: wf,
		Nodes: map[string]*domain.NodeRun{
			"router": {NodeID: "router", Status: "succeeded", Attempt: 1, RouteDecision: &domain.RouteDecision{EdgeKeyVersion: 1, SelectedEdges: map[string]bool{"id:router-dev": true, "id:router-fix": false}}},
			"dev":    {NodeID: "dev", Status: "succeeded", Attempt: 1},
			"fix":    {NodeID: "fix", Status: "pending", Attempt: 1, RoutedReworkFrom: "gate"},
		},
		Artifacts: []domain.Artifact{
			{ID: "router-art", NodeID: "router", Attempt: 1, Name: "routing-notes"},
			{ID: "dev-art", NodeID: "dev", Attempt: 1, Name: "dev-report"},
			{ID: "fix-art", NodeID: "fix", Attempt: 1, Name: "old-fix-report"},
		},
	}
	input := sopChildInput(parent, nodesByID(wf)["fix"])
	if !strings.Contains(input, "routing-notes") || !strings.Contains(input, "dev-report") {
		t.Fatalf("SOP repair child input missing handoff artifacts: %q", input)
	}
	if strings.Contains(input, "old-fix-report") {
		t.Fatalf("SOP repair child input included its own old artifacts: %q", input)
	}
}

func routedReworkBranchWorkflow() domain.WorkflowDefinition {
	return domain.WorkflowDefinition{
		ID: "routed-cancel-branches",
		Nodes: []domain.WorkflowNode{
			{ID: "router", Type: "agent"},
			{ID: "dev", Type: "agent"},
			{ID: "fix", Type: "agent"},
			{ID: "gate", Type: "agent", RejectTo: "fix", MaxReworks: 2},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "router-dev", Source: "router", Target: "dev", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"dev"}}},
			{ID: "router-fix", Source: "router", Target: "fix", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"fix"}}},
			{ID: "dev-gate", Source: "dev", Target: "gate"},
			{ID: "fix-gate", Source: "fix", Target: "gate"},
		},
	}
}

func TestRoutedReworkRetryKeepsRevivedRepairRoute(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("routed-rework-retry", "", 0, false)
	// dev was cancelled while fix had already been activated by gate and was
	// pending; recovering dev re-appends the reset fix to the reset range, so
	// the replay must keep its RoutedReworkFrom.
	wf := domain.WorkflowDefinition{
		ID: "routed-cancel-branches",
		Nodes: []domain.WorkflowNode{
			{ID: "router", Type: "agent"},
			{ID: "dev", Type: "agent"},
			{ID: "fix", Type: "agent"},
			{ID: "gate", Type: "agent", RejectTo: "fix", MaxReworks: 2},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "router-dev", Source: "router", Target: "dev", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"dev"}}},
			{ID: "router-fix", Source: "router", Target: "fix", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"fix"}}},
			{ID: "fix-gate", Source: "fix", Target: "gate"},
		},
	}
	run := domain.Run{
		ID: "routed-cancelled", WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "cancelled",
		Nodes: map[string]*domain.NodeRun{
			"router": {NodeID: "router", Status: "succeeded", Attempt: 1, RouteDecision: &domain.RouteDecision{EdgeKeyVersion: 1, SelectedEdges: map[string]bool{"id:router-dev": true, "id:router-fix": false}}},
			"dev":    {NodeID: "dev", Status: "cancelled", Attempt: 1},
			"fix":    {NodeID: "fix", Status: "cancelled", Attempt: 1, RoutedReworkFrom: "gate", ReworkCount: 1},
			"gate":   {NodeID: "gate", Status: "pending", Attempt: 1, GateResult: &domain.GateResult{Decision: "rework"}},
		},
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if err := e.Retry(run.ID, "dev", "resume cancelled branch", ""); err != nil {
		t.Fatal(err)
	}
	got, ok := s.RunState(run.ID)
	if !ok {
		t.Fatal("missing run")
	}
	if fix := got.Nodes["fix"]; fix.Status != "pending" || fix.RoutedReworkFrom != "gate" {
		t.Fatalf("revived repair lost its route: %+v", fix)
	}
	if gate := got.Nodes["gate"]; gate.Status != "pending" || gate.GateResult != nil {
		t.Fatalf("retry kept stale gate verdict: %+v", gate)
	}
	if dev := got.Nodes["dev"]; dev.Status != "pending" {
		t.Fatalf("revived dev = %+v", dev)
	}
}

func TestRoutedReworkRejectRequiresLiveGateVerdict(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("routed-rework-stale", "", 0, false)
	wf := routedReworkBranchWorkflow()
	makeRun := func(id, gateStatus string, withResult bool) domain.Run {
		gate := &domain.NodeRun{NodeID: "gate", Status: gateStatus, Attempt: 1}
		if withResult {
			gate.GateResult = &domain.GateResult{Decision: "rework", Reason: "stale verdict"}
		}
		return domain.Run{
			ID: id, WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "failed",
			Nodes: map[string]*domain.NodeRun{
				"router": {NodeID: "router", Status: "succeeded", Attempt: 1, RouteDecision: &domain.RouteDecision{EdgeKeyVersion: 1, SelectedEdges: map[string]bool{"id:router-dev": true, "id:router-fix": false}}},
				"dev":    {NodeID: "dev", Status: "succeeded", Attempt: 1},
				"fix":    {NodeID: "fix", Status: "skipped"},
				"gate":   gate,
			},
		}
	}
	for _, tc := range []struct {
		name       string
		gateStatus string
		withResult bool
		ok         bool
	}{
		{"pending-stale-verdict", "pending", true, false},
		{"failed-rework", "failed", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := makeRun("routed-"+tc.name, tc.gateStatus, tc.withResult)
			if err := s.PutRun(run); err != nil {
				t.Fatal(err)
			}
			err := e.Reject(run.ID, domain.RejectRequest{NodeID: "gate", Reason: "retry"})
			got, _ := s.RunState(run.ID)
			fix := got.Nodes["fix"]
			if tc.ok {
				if err != nil {
					t.Fatalf("reject failed: %v", err)
				}
				if fix.RoutedReworkFrom != "gate" {
					t.Fatalf("live failed rework gate did not activate fix: %+v", fix)
				}
				return
			}
			if err == nil {
				t.Fatalf("stale pending gate verdict activated fix: %+v", fix)
			}
			if fix.Status != "skipped" || fix.RoutedReworkFrom != "" {
				t.Fatalf("rejected rework mutated fix: %+v", fix)
			}
		})
	}
}

func TestRoutedReworkGateFailureVerifiesActivatedRepair(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := &Engine{repo: s}
	// fix runs unconditionally, so a second rework verdict cannot route back to it.
	wf := domain.WorkflowDefinition{
		ID: "routed-illegal-second-gate",
		Nodes: []domain.WorkflowNode{
			{ID: "router", Type: "agent"},
			{ID: "dev", Type: "agent"},
			{ID: "fix", Type: "agent"},
			{ID: "gate", Type: "agent", RejectTo: "fix", MaxReworks: 2},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "router-dev", Source: "router", Target: "dev", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"dev"}}},
			{ID: "router-fix", Source: "router", Target: "fix"},
			{ID: "dev-gate", Source: "dev", Target: "gate"},
			{ID: "fix-gate", Source: "fix", Target: "gate"},
		},
	}
	run := domain.Run{
		ID: "routed-activated", WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "running", Generation: 1,
		Nodes: map[string]*domain.NodeRun{
			"router": {NodeID: "router", Status: "succeeded", Attempt: 1, RouteDecision: &domain.RouteDecision{EdgeKeyVersion: 1, SelectedEdges: map[string]bool{"id:router-dev": true, "id:router-fix": false}}},
			"dev":    {NodeID: "dev", Status: "succeeded", Attempt: 1},
			"fix":    {NodeID: "fix", Status: "pending", Attempt: 1, RoutedReworkFrom: "gate", ReworkCount: 1},
			"gate":   {NodeID: "gate", Status: "running", Attempt: 1, GateResult: &domain.GateResult{Decision: "rework", Reason: "still broken"}},
		},
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	e.nodeFailedAt(run.ID, wf.Nodes[3], 1, 1, errors.New("fix regression"), true)
	got, ok := s.RunState(run.ID)
	if !ok {
		t.Fatal("missing run")
	}
	gate := got.Nodes["gate"]
	if gate.Status != "failed" || !strings.Contains(gate.Error, "并非因路由未选中而跳过") {
		t.Fatalf("activated repair was not re-verified: %+v", gate)
	}
	if fix := got.Nodes["fix"]; fix.Status != "pending" || fix.RoutedReworkFrom != "gate" || fix.ReworkCount != 1 {
		t.Fatalf("blocked rework mutated fix: %+v", fix)
	}
}
