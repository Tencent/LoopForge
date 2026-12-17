package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestBuildRequirementSnapshotGroupsLanes(t *testing.T) {
	now := time.Now().UTC()
	issue := domain.Issue{ID: "iss-1", ProjectID: "p1", Kind: "requirement", Title: "多泳道"}
	product := domain.WorkflowDefinition{ID: "wf-product", Name: "产品 LOOP", SOPLane: "product", Nodes: []domain.WorkflowNode{{ID: "prd", Name: "写 PRD"}}}
	backend := domain.WorkflowDefinition{ID: "wf-backend", Name: "后端 LOOP", SOPLane: "backend", Nodes: []domain.WorkflowNode{{ID: "code", Name: "实现"}}}
	frontend := domain.WorkflowDefinition{ID: "wf-frontend", Name: "前端 LOOP", SOPLane: "frontend", Nodes: []domain.WorkflowNode{{ID: "ui", Name: "页面"}}}
	runs := []domain.Run{
		{
			ID: "run-p", WorkflowID: product.ID, WorkflowSnapshot: product, Status: "succeeded",
			Usage:     domain.TokenUsage{TotalTokens: 10, CostUSD: 0.1, CostStatus: "reported"},
			Nodes:     map[string]*domain.NodeRun{"prd": {NodeID: "prd", Status: "succeeded", StartedAt: now, FinishedAt: now.Add(time.Second)}},
			CreatedAt: now, UpdatedAt: now.Add(time.Second),
		},
		{
			ID: "run-b", WorkflowID: backend.ID, WorkflowSnapshot: backend, Status: "running",
			Usage:     domain.TokenUsage{TotalTokens: 20, CostUSD: 0.2, CostStatus: "reported"},
			Nodes:     map[string]*domain.NodeRun{"code": {NodeID: "code", Status: "running", StartedAt: now.Add(time.Minute)}},
			CreatedAt: now.Add(time.Minute),
		},
	}
	workflows := map[string]domain.WorkflowDefinition{product.ID: product, backend.ID: backend, frontend.ID: frontend}
	snap := BuildRequirementSnapshot(issue, domain.Project{}, runs, nil, workflows, now.Add(2*time.Minute))
	if snap.Overall.RunCount != 2 || snap.Overall.Tokens != 30 {
		t.Fatalf("overall=%#v", snap.Overall)
	}
	if snap.Overall.Status != "active" {
		t.Fatalf("overall status=%q", snap.Overall.Status)
	}
	if len(snap.Lanes) != 2 {
		t.Fatalf("lanes=%d %#v", len(snap.Lanes), snap.Lanes)
	}
	if snap.Lanes[0].WorkflowID != product.ID || !snap.Lanes[0].Started || snap.Lanes[0].Status != "succeeded" {
		t.Fatalf("product lane=%#v", snap.Lanes[0])
	}
	if snap.Lanes[1].WorkflowID != backend.ID || snap.Lanes[1].Status != "active" || snap.Lanes[1].Tokens != 20 {
		t.Fatalf("backend lane=%#v", snap.Lanes[1])
	}
	if len(snap.Stages) == 0 || snap.Stages[0].Key == "clarify" {
		t.Fatalf("stages must be the bound LOOP nodes, not 澄清: %#v", snap.Stages)
	}
}

func TestBuildRequirementSnapshotNestsChildSOPRuns(t *testing.T) {
	now := time.Now().UTC()
	issue := domain.Issue{ID: "iss-n", ProjectID: "p1", Kind: "requirement", WorkflowID: "wf-parent"}
	child := domain.WorkflowDefinition{ID: "wf-mcp", Name: "MCP测试", Nodes: []domain.WorkflowNode{{ID: "probe", Name: "探测"}, {ID: "report", Name: "汇报"}}}
	parent := domain.WorkflowDefinition{ID: "wf-parent", Name: "多 LOOP 串联", Nodes: []domain.WorkflowNode{
		{ID: "mcp1", Name: "MCP测试", Type: "sop", SOPWorkflowID: child.ID},
		{ID: "gate", Name: "AI 门禁"},
		{ID: "mcp2", Name: "MCP测试", Type: "sop", SOPWorkflowID: child.ID},
	}}
	runs := []domain.Run{
		{
			ID: "run-parent", WorkflowID: parent.ID, WorkflowSnapshot: parent, Status: "running",
			Usage:     domain.TokenUsage{TotalTokens: 5},
			Nodes:     map[string]*domain.NodeRun{"mcp1": {NodeID: "mcp1", Status: "running", StartedAt: now, ChildRunID: "run-child"}},
			CreatedAt: now,
		},
		{
			ID: "run-child", WorkflowID: child.ID, WorkflowSnapshot: child, Status: "running",
			ExecutionContext: domain.TelemetryContext{IssueID: issue.ID, ParentRunID: "run-parent", ParentNodeID: "mcp1"},
			Usage:            domain.TokenUsage{TotalTokens: 7},
			Nodes:            map[string]*domain.NodeRun{"probe": {NodeID: "probe", Status: "succeeded"}, "report": {NodeID: "report", Status: "running"}},
			CreatedAt:        now.Add(time.Second),
		},
	}
	workflows := map[string]domain.WorkflowDefinition{parent.ID: parent, child.ID: child}
	snap := BuildRequirementSnapshot(issue, domain.Project{}, runs, nil, workflows, now.Add(time.Minute))
	if len(snap.Lanes) != 1 || snap.Lanes[0].Orphan {
		t.Fatalf("a child LOOP run must not become its own lane: %#v", snap.Lanes)
	}
	if snap.Overall.RunCount != 1 || snap.Overall.Tokens != 12 || snap.Lanes[0].Tokens != 12 {
		t.Fatalf("overall=%#v lane tokens=%d", snap.Overall, snap.Lanes[0].Tokens)
	}
	stages := snap.Lanes[0].Stages
	if len(stages) != 3 {
		t.Fatalf("stages=%#v", stages)
	}
	first := stages[0]
	if first.ChildRunID != "run-child" || len(first.Children) != 2 || first.Children[0].Status != "succeeded" || first.Children[1].Status != "running" {
		t.Fatalf("running LOOP node must carry its child run stages: %#v", first)
	}
	if snap.Lanes[0].Status != "active" {
		t.Fatalf("lane status=%q", snap.Lanes[0].Status)
	}
	runs[1].Nodes["report"].Status = "waiting_approval"
	if waiting := BuildRequirementSnapshot(issue, domain.Project{}, runs, nil, workflows, now.Add(time.Minute)); waiting.Lanes[0].Status != "waiting" {
		t.Fatalf("a child waiting for approval must surface on the parent lane: %q", waiting.Lanes[0].Status)
	}
	last := stages[2]
	if last.ChildRunID != "" || len(last.Children) != 2 || last.Children[0].Status != "pending" {
		t.Fatalf("a LOOP node that has not started must list the planned child nodes: %#v", last)
	}
	// A reset cleared the node's link: the orphaned child must neither show as
	// the node's stages nor hold the lane in "waiting".
	runs[0].Nodes["mcp1"] = &domain.NodeRun{NodeID: "mcp1", Status: "pending"}
	reset := BuildRequirementSnapshot(issue, domain.Project{}, runs, nil, workflows, now.Add(time.Minute))
	if got := reset.Lanes[0].Stages[0]; got.ChildRunID != "" || got.Children[0].Status != "pending" {
		t.Fatalf("reset LOOP node still shows the orphaned child: %#v", got)
	}
	if reset.Lanes[0].Status == "waiting" {
		t.Fatalf("an orphaned child's approval must not mark the lane waiting")
	}

	runs[0].Nodes["mcp1"] = &domain.NodeRun{NodeID: "mcp1", Status: "cancelled", ChildRunID: "run-child"}
	runs[0].Nodes["gate"] = &domain.NodeRun{NodeID: "gate", Status: "waiting_approval"}
	for _, status := range []string{"cancelled", "canceled"} {
		runs[0].Status = status
		runs[1].Status = status
		cancelled := BuildRequirementSnapshot(issue, domain.Project{}, runs, nil, workflows, now.Add(time.Minute))
		lane := cancelled.Lanes[0]
		if lane.Status != "attention" || lane.Stages[1].Status != "cancelled" || lane.Stages[0].Children[1].Status != "cancelled" {
			t.Fatalf("%s lane still presents a waiting approval: %+v", status, lane)
		}
		if runs[0].Nodes["gate"].Status != "waiting_approval" || runs[1].Nodes["report"].Status != "waiting_approval" {
			t.Fatal("rendering cancelled stages changed persisted approval state")
		}
	}
}

func TestOrderNodesByEdgesFollowsExecutionOrder(t *testing.T) {
	// The Studio canvas order (nodes array) differs from the wired execution
	// order (edges): env runs first, then grep, then the rest.
	workflow := domain.WorkflowDefinition{
		ID: "wf-order", Nodes: []domain.WorkflowNode{
			{ID: "grep", Name: "Zevc-Grep索引建立"},
			{ID: "design", Name: "方案设计"},
			{ID: "env", Name: "准备环境"},
			{ID: "dev", Name: "开发实践"},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "e1", Source: "env", Target: "grep"},
			{ID: "e2", Source: "grep", Target: "design"},
			{ID: "e3", Source: "design", Target: "dev"},
		},
	}
	issue := domain.Issue{ID: "iss-order", ProjectID: "p1", Kind: "requirement", WorkflowID: workflow.ID}
	snap := BuildRequirementSnapshot(issue, domain.Project{}, nil, nil, map[string]domain.WorkflowDefinition{workflow.ID: workflow}, time.Now().UTC())
	got := snap.Lanes[0].Stages
	want := []string{"准备环境", "Zevc-Grep索引建立", "方案设计", "开发实践"}
	if len(got) != len(want) {
		t.Fatalf("stages=%d", len(got))
	}
	for i, name := range want {
		if got[i].Name != name {
			t.Fatalf("stage %d = %q, want %q", i, got[i].Name, name)
		}
	}
	// Cyclic edges must not drop or reorder into an infinite loop: the array
	// order is the last-resort fallback.
	cyclic := workflow
	cyclic.Edges = append(cyclic.Edges, domain.WorkflowEdge{ID: "e4", Source: "dev", Target: "env"})
	if got := orderNodesByEdges(cyclic); len(got) != 4 {
		t.Fatalf("cyclic graph must keep all nodes: %d", len(got))
	}
}

func TestNodeChildRunFallsBackWithoutChildRunID(t *testing.T) {
	now := time.Now().UTC()
	child := domain.Run{
		ID: "run-child", Status: "running",
		ExecutionContext: domain.TelemetryContext{ParentRunID: "run-parent", ParentNodeID: "gate"},
	}
	// Summary projection dropped ChildRunID but the node is running.
	parent := domain.Run{
		ID: "run-parent", Status: "running",
		Nodes: map[string]*domain.NodeRun{"gate": {NodeID: "gate", Status: "running", StartedAt: now}},
	}
	if got, ok := nodeChildRun(parent, []domain.Run{child}, "gate"); !ok || got.ID != "run-child" {
		t.Fatalf("running node without projected ChildRunID must fall back to the nested run: %q %v", got.ID, ok)
	}
	// A pending node keeps its planned stages even when an older nested run exists.
	parent.Nodes["gate"] = &domain.NodeRun{NodeID: "gate", Status: "pending"}
	if _, ok := nodeChildRun(parent, []domain.Run{child}, "gate"); ok {
		t.Fatalf("pending node must not adopt an orphaned child run")
	}
}

func TestBuildRequirementSnapshotUsesBindings(t *testing.T) {
	design := domain.WorkflowDefinition{ID: "wf-design", Name: "设计 LOOP", SOPLane: "design"}
	backend := domain.WorkflowDefinition{ID: "wf-backend", Name: "后端 LOOP", SOPLane: "backend"}
	frontend := domain.WorkflowDefinition{ID: "wf-frontend", Name: "前端 LOOP", SOPLane: "frontend"}
	issue := domain.Issue{
		ID: "iss-bind", Kind: "requirement", WorkflowID: backend.ID,
		SOPBindings: []domain.IssueSOPBinding{
			{WorkflowID: design.ID, Order: 1, AssigneeUserID: 8},
			{WorkflowID: backend.ID, Order: 2, AssigneeUserID: 8, Handoff: []string{"design.md"}},
		},
	}
	snap := BuildRequirementSnapshot(issue, domain.Project{}, nil, nil, map[string]domain.WorkflowDefinition{
		design.ID: design, backend.ID: backend, frontend.ID: frontend,
	}, time.Now().UTC())
	if len(snap.Lanes) != 2 {
		t.Fatalf("lanes=%#v", snap.Lanes)
	}
	if snap.Lanes[0].WorkflowID != design.ID || snap.Lanes[0].AssigneeUserID != 8 || snap.Lanes[0].Started {
		t.Fatalf("design=%#v", snap.Lanes[0])
	}
	if snap.Lanes[1].WorkflowID != backend.ID || snap.Lanes[1].Handoff[0] != "design.md" {
		t.Fatalf("backend=%#v", snap.Lanes[1])
	}
	if len(snap.Stages) != 0 && snap.Stages[0].Key == "clarify" {
		t.Fatalf("stages must not start with 澄清: %#v", snap.Stages)
	}
}

func TestBuildRequirementSnapshotSingleBindingUsesFrozenRun(t *testing.T) {
	now := time.Now().UTC()
	bound := domain.WorkflowDefinition{ID: "issue-fix-production", Name: "Issue 修复 · 生产闭环"}
	frozen := domain.WorkflowDefinition{ID: "sop-sandbox", Name: "Issue修复·沙箱", Nodes: []domain.WorkflowNode{{ID: "comments", Name: "评论"}}}
	issue := domain.Issue{ID: "iss-one", Kind: "issue", WorkflowID: bound.ID}
	runs := []domain.Run{{
		ID: "run-sandbox", WorkflowID: frozen.ID, WorkflowSnapshot: frozen, Status: "succeeded",
		CreatedAt: now, UpdatedAt: now,
	}}
	snap := BuildRequirementSnapshot(issue, domain.Project{}, runs, nil, map[string]domain.WorkflowDefinition{
		bound.ID: bound, frozen.ID: frozen,
	}, now.Add(time.Minute))
	if len(snap.Lanes) != 1 || snap.Lanes[0].Orphan || snap.Lanes[0].WorkflowID != frozen.ID || snap.Lanes[0].WorkflowName != frozen.Name {
		t.Fatalf("single LOOP must be the frozen run, not a second binding: %#v", snap.Lanes)
	}
}

func TestBuildRequirementSnapshotFollowsBoundWorkflow(t *testing.T) {
	product := domain.WorkflowDefinition{ID: "wf-product", Name: "产品 LOOP", SOPLane: "product", Nodes: []domain.WorkflowNode{{ID: "prd", Name: "写 PRD"}}}
	backend := domain.WorkflowDefinition{ID: "wf-backend", Name: "后端 LOOP", SOPLane: "backend", Nodes: []domain.WorkflowNode{{ID: "code", Name: "实现"}, {ID: "gate", Name: "门禁"}}}
	issue := domain.Issue{ID: "iss-inherit", Kind: "requirement", WorkflowID: backend.ID, AssigneeUserID: 3}
	project := domain.Project{ID: "p1", SOPBindings: []domain.IssueSOPBinding{
		{WorkflowID: product.ID, Order: 1},
		{WorkflowID: backend.ID, Order: 2},
	}}
	snap := BuildRequirementSnapshot(issue, project, nil, nil, map[string]domain.WorkflowDefinition{
		product.ID: product, backend.ID: backend,
	}, time.Now().UTC())
	if len(snap.Lanes) != 1 || snap.Lanes[0].WorkflowID != backend.ID {
		t.Fatalf("lanes=%#v", snap.Lanes)
	}
	if snap.Lanes[0].AssigneeUserID != 3 {
		t.Fatalf("owner=%d", snap.Lanes[0].AssigneeUserID)
	}
	if len(snap.Lanes[0].Stages) != 2 || snap.Lanes[0].Stages[0].Name != "实现" || snap.Lanes[0].Stages[0].Status != "pending" {
		t.Fatalf("planned nodes=%#v", snap.Lanes[0].Stages)
	}
	if len(snap.Stages) != 2 || snap.Stages[0].Label != "实现" || snap.Stages[0].Key == "clarify" {
		t.Fatalf("lifecycle=%#v", snap.Stages)
	}
}

func TestRequirementOverallIgnoresFinishedOrphanLanes(t *testing.T) {
	now := time.Now().UTC()
	old := domain.WorkflowDefinition{ID: "generic-backend-delivery", Name: "通用后端交付 LOOP", Nodes: []domain.WorkflowNode{{ID: "clarify", Name: "需求定型"}}}
	bound := domain.WorkflowDefinition{ID: "sw-mix", Name: "混排 LOOP", Nodes: []domain.WorkflowNode{{ID: "code", Name: "实现"}, {ID: "accept", Name: "人工验收"}}}
	workflows := map[string]domain.WorkflowDefinition{old.ID: old, bound.ID: bound}
	// The default LOOP failed to start, then the requirement was switched to
	// another LOOP and run again.
	failedOld := domain.Run{ID: "run-old", WorkflowID: old.ID, WorkflowSnapshot: old, Status: "failed",
		Nodes: map[string]*domain.NodeRun{"clarify": {NodeID: "clarify", Status: "failed"}}, CreatedAt: now}
	boundRun := func(status string, nodes map[string]*domain.NodeRun) domain.Run {
		return domain.Run{ID: "run-new", WorkflowID: bound.ID, WorkflowSnapshot: bound, Status: status, Nodes: nodes, CreatedAt: now.Add(time.Minute)}
	}
	issue := domain.Issue{ID: "iss-switch", Kind: "issue", WorkflowID: bound.ID}
	cases := []struct {
		name string
		runs []domain.Run
		want string
	}{
		{"bound LOOP waits for approval", []domain.Run{failedOld, boundRun("waiting", map[string]*domain.NodeRun{
			"code": {NodeID: "code", Status: "succeeded"}, "accept": {NodeID: "accept", Status: "waiting_approval"}})}, "waiting"},
		{"bound LOOP running", []domain.Run{failedOld, boundRun("running", map[string]*domain.NodeRun{
			"code": {NodeID: "code", Status: "running"}})}, "active"},
		{"bound LOOP succeeded", []domain.Run{failedOld, boundRun("succeeded", map[string]*domain.NodeRun{
			"code": {NodeID: "code", Status: "succeeded"}, "accept": {NodeID: "accept", Status: "succeeded"}})}, "succeeded"},
		{"bound LOOP failed itself", []domain.Run{failedOld, boundRun("failed", map[string]*domain.NodeRun{
			"code": {NodeID: "code", Status: "failed"}})}, "attention"},
		{"bound LOOP not run yet", []domain.Run{failedOld}, "attention"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := BuildRequirementSnapshot(issue, domain.Project{}, tc.runs, nil, workflows, now.Add(2*time.Minute))
			if snap.Overall.Status != tc.want {
				t.Fatalf("overall status=%q want %q; lanes=%#v", snap.Overall.Status, tc.want, snap.Lanes)
			}
			if len(tc.runs) == 2 {
				var orphan *domain.RequirementLane
				for i := range snap.Lanes {
					if snap.Lanes[i].WorkflowID == old.ID {
						orphan = &snap.Lanes[i]
					}
				}
				if orphan == nil || !orphan.Orphan || orphan.Status != "attention" {
					t.Fatalf("the failed default LOOP must stay listed as orphan history: %#v", snap.Lanes)
				}
			}
		})
	}
	// An orphan LOOP that is still running is live work, not history.
	liveOld := domain.Run{ID: "run-old", WorkflowID: old.ID, WorkflowSnapshot: old, Status: "running",
		Nodes: map[string]*domain.NodeRun{"clarify": {NodeID: "clarify", Status: "running"}}, CreatedAt: now}
	done := boundRun("succeeded", map[string]*domain.NodeRun{"code": {NodeID: "code", Status: "succeeded"}, "accept": {NodeID: "accept", Status: "succeeded"}})
	if snap := BuildRequirementSnapshot(issue, domain.Project{}, []domain.Run{liveOld, done}, nil, workflows, now.Add(2*time.Minute)); snap.Overall.Status != "active" {
		t.Fatalf("running orphan lane must keep the requirement active: %q %#v", snap.Overall.Status, snap.Lanes)
	}
	// A dispatch that never produced a run (a rejected dispatch leaves a failed
	// task) must not hide the earlier run's failure in the overall status.
	failedTask := domain.Task{ID: "task-new", IssueID: issue.ID, WorkflowID: bound.ID, Status: "failed", CreatedAt: now.Add(time.Minute)}
	if snap := BuildRequirementSnapshot(issue, domain.Project{}, []domain.Run{failedOld}, []domain.Task{failedTask}, workflows, now.Add(2*time.Minute)); snap.Overall.Status != "attention" {
		t.Fatalf("a bound lane without a run must not hide the orphan failure: %q %#v", snap.Overall.Status, snap.Lanes)
	}
}

func TestRequirementTaskWithoutRunShowsOnlyPendingWorkAsActive(t *testing.T) {
	now := time.Now().UTC()
	issue := domain.Issue{ID: "iss-task", WorkflowID: "selected"}
	for _, tc := range []struct {
		status string
		active bool
	}{{"failed", false}, {"cancelled", false}, {"succeeded", false}, {"queued", true}, {"dispatched", true}, {"running", true}} {
		t.Run(tc.status, func(t *testing.T) {
			task := domain.Task{ID: "task", IssueID: issue.ID, WorkflowID: issue.WorkflowID, Status: tc.status, CreatedAt: now}
			snapshot := BuildRequirementSnapshot(issue, domain.Project{}, nil, []domain.Task{task}, nil, now)
			want := "not_started"
			if tc.active {
				want = "active"
			}
			if len(snapshot.Lanes) != 1 {
				t.Fatalf("lanes = %+v", snapshot.Lanes)
			}
			lane := snapshot.Lanes[0]
			if lane.Started != tc.active || lane.Status != want || lane.LatestTaskID != task.ID {
				t.Fatalf("task %s: started=%v status=%s latest=%s", tc.status, lane.Started, lane.Status, lane.LatestTaskID)
			}
		})
	}
}

func TestRequirementSnapshotHTTPStore(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	wf := domain.WorkflowDefinition{ID: "generic-frontend-delivery", Name: "前端交付", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "shape", Name: "造型"}}}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	if err := s.PutIssue(domain.Issue{ID: "iss-req", ProjectID: "platform", Kind: "requirement", Title: "看泳道"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := s.PutRun(domain.Run{
		ID: "run-fe", WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "succeeded",
		ExecutionContext: domain.TelemetryContext{IssueID: "iss-req", ProjectID: "platform"},
		Usage:            domain.TokenUsage{TotalTokens: 5, CostUSD: 0.01, CostStatus: "reported"},
		Nodes:            map[string]*domain.NodeRun{"shape": {NodeID: "shape", Status: "succeeded", StartedAt: now, FinishedAt: now.Add(time.Second)}},
		CreatedAt:        now, UpdatedAt: now.Add(time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	snap, ok := s.RequirementSnapshot("iss-req")
	if !ok {
		t.Fatal("missing snapshot")
	}
	var frontend domain.RequirementLane
	for _, lane := range snap.Lanes {
		if lane.Lane == domain.SOPLaneFrontend {
			frontend = lane
		}
	}
	if !frontend.Started || frontend.Status != "succeeded" {
		t.Fatalf("frontend lane=%#v", frontend)
	}
}

func TestRequirementConversationBranchesDropURLCredentials(t *testing.T) {
	run := domain.Run{Kind: domain.RunKindWorkspace, Repositories: []domain.RepositoryContext{{RepositoryID: "app", Name: "app", WebURL: "https://user:s3cret-token@github.com/acme/app", WorkBranch: "feature/x"}}}
	conv := requirementConversation(domain.Issue{ID: "iss-1"}, []domain.Run{run})
	if conv == nil || len(conv.Branches) != 1 || conv.Branches[0].WebURL != "https://github.com/acme/app" {
		t.Fatalf("branches = %+v", conv)
	}
}
