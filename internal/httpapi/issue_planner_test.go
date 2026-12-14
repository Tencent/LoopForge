package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

const testPlanPath = "/api/issues/planning-issue/"

func planningFixture(t *testing.T) (cvBHTTPFixture, issueLoopRequest) {
	t.Helper()
	f := cvBNewHTTPFixture(t)
	// Queue only: no CLI, network calls, machine assignment or real credentials.
	f.e.ConfigureExecution("plan-test", "localhost", time.Minute, false)
	save := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	wf := domain.WorkflowDefinition{ID: "plan-approved", ProjectID: "platform", Name: "后端交付", Status: "published", Version: 2, SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "check", Type: "approval", Name: "核对上线窗口", MaxAttempts: 1}}}
	save(f.s.PutWorkflow(wf))
	save(f.s.PutIssue(domain.Issue{ID: "planning-issue", Title: "完善接口", ProjectID: "platform", WorkflowID: wf.ID, AssigneeUserID: 1, SkipDefaultRepository: true, Status: "todo"}))
	return f, issueLoopRequest{Goal: "优化后端接口", Acceptance: "返回过滤后的列表；空集不报错"}
}

func TestIssuePlannerReusePreviewAndConfirm(t *testing.T) {
	f, in := planningFixture(t)
	wf, _ := f.s.Workflow("plan-approved")
	for _, item := range []struct {
		id, project string
		revision    int
	}{{"past", "platform", 1}, {"other", "unrelated", 1}, {"stale", "platform", 2}} {
		if err := f.s.PutIssue(domain.Issue{ID: item.id, ProjectID: item.project, Title: item.id}); err != nil {
			t.Fatal(err)
		}
		snap := wf
		snap.Revision = item.revision
		if err := f.s.PutRun(domain.Run{ID: item.id, WorkflowID: wf.ID, WorkflowSnapshot: snap, Status: "succeeded", ExecutionContext: domain.TelemetryContext{ProjectID: item.project, IssueID: item.id}}); err != nil {
			t.Fatal(err)
		}
		if err := f.s.PutTask(domain.Task{ID: item.id, WorkflowID: wf.ID, IssueID: item.id, RunID: item.id, Status: "succeeded"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, wf := range []domain.WorkflowDefinition{{ID: "hidden-flow", Name: "SECRET", ProjectID: "unrelated"}, {ID: "retired", Name: "RETIRED", ProjectID: "platform", Status: "archived"}} {
		wf.Nodes = []domain.WorkflowNode{{ID: "check", Type: "approval", Name: "test"}}
		wf.SandboxProfileID = repo.TestNativeSandboxID
		if err := f.s.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
		in.WorkflowID = wf.ID
		requestJSON[map[string]any](t, f.h, "POST", testPlanPath+"loop-plan", in, 409)
	}
	in.WorkflowID = ""
	plan := requestJSON[issueLoopPreview](t, f.h, "POST", testPlanPath+"loop-plan", in, 200)
	if plan.WorkflowID != wf.ID || plan.Request.Digest == "" || plan.Draft != nil || plan.Choices[0].Runs != 1 || plan.Choices[0].Success != 1 || len(plan.Assets.Gates) != 1 {
		t.Fatalf("invalid recommendation: %+v", plan)
	}
	if f.s.IssueHasTask("planning-issue") {
		t.Fatal("preview dispatched")
	}
	for _, choice := range plan.Choices {
		if choice.ID == "hidden-flow" || choice.ID == "retired" {
			t.Fatal("invalid scope")
		}
	}
	req := plan.Request
	dispatch := func(want int) domain.Task {
		return requestJSON[domain.Task](t, f.h, "POST", testPlanPath+"dispatch", map[string]any{"workflowId": plan.WorkflowID, "plan": req}, want)
	}
	dispatch(400)
	req.Confirmed = true
	req.Acceptance = "different"
	dispatch(409)
	req.Acceptance = in.Acceptance
	if f.s.IssueHasTask("planning-issue") {
		t.Fatal("bad confirmation created a task")
	}
	task := dispatch(201)
	run, ok := f.s.Run(task.RunID)
	if !ok || run.WorkflowSnapshot.Revision != wf.Revision || !strings.Contains(run.Input, in.Goal) || !strings.Contains(run.Input, in.Acceptance) {
		t.Fatalf("reviewed input not frozen: %+v", task)
	}
	dispatch(409)
}

func TestIssuePlannerGeneratedDraftIsPrivateAndBounded(t *testing.T) {
	f, in := planningFixture(t)
	in.Generate = true
	in.Goal = "重构接口"
	in.BuildRole = "developer"
	in.TestRole = "reviewer"
	if err := f.s.PutAgent(domain.AgentDefinition{ID: "other-only", Name: "Secret role", ProjectID: "other"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{in.BuildRole, in.TestRole} {
		agent, _ := f.s.Agent(id)
		agent.ExecutorID = "codebuddy"
		agent.Prompt = "secret prompt"
		agent.MCPServers = []string{"github"}
		agent.KnowledgeBase = true
		if err := f.s.PutAgent(agent); err != nil {
			t.Fatal(err)
		}
	}
	bad := in
	bad.BuildRole = "other-only"
	requestJSON[map[string]any](t, f.h, "POST", testPlanPath+"loop-plan", bad, 409)
	blocked := requestJSON[issueLoopPreview](t, f.h, "POST", testPlanPath+"loop-plan", in, 200)
	if blocked.Check.Blocker == "" || blocked.Request.Digest != "" {
		t.Fatal("missing credentials must block planning confirmation")
	}
	cvBGiveCodeBuddyKey(t, &f)
	preview := func() issueLoopPreview {
		plan := requestJSON[issueLoopPreview](t, f.h, "POST", testPlanPath+"loop-plan", in, 200)
		if plan.Draft == nil || len(plan.Draft.Nodes) != 5 || plan.Draft.Nodes[1].Type != "approval" || plan.Draft.Nodes[4].RejectTo != "deliver" || plan.Draft.Nodes[3].MetricStage != "testing" {
			t.Fatalf("wrong graph %+v", plan)
		}
		if _, ok := f.s.Workflow(plan.WorkflowID); ok {
			t.Fatal("draft persisted before confirmation")
		}
		if len(plan.Assets.Skills) == 0 || len(plan.Assets.Rules) == 0 || !slices.Contains(plan.Assets.Tools, "GitHub MCP") || !plan.Assets.Knowledge {
			t.Fatalf("missing assets %+v", plan)
		}
		raw, _ := json.Marshal(plan)
		if strings.Contains(string(raw), "Secret role") || strings.Contains(string(raw), "secret prompt") {
			t.Fatal("private information disclosed")
		}
		if plan.Request.Digest == "" {
			t.Fatalf("draft could not start: %+v", plan.Check)
		}
		plan.Request.Confirmed = true
		return plan
	}
	p := preview()
	dispatch := func(want int) domain.Task {
		return requestJSON[domain.Task](t, f.h, "POST", testPlanPath+"dispatch", map[string]any{"workflowId": p.WorkflowID, "plan": p.Request}, want)
	}
	a, _ := f.s.Agent("developer")
	a.Prompt = "changed"
	if err := f.s.PutAgent(a); err != nil {
		t.Fatal(err)
	}
	dispatch(409)
	p = preview()
	task := dispatch(201)
	stored, ok := f.s.Workflow(p.WorkflowID)
	if task.RunID == "" || !ok || stored.Shared || stored.Status != "draft" || stored.ProjectID != "platform" || stored.Revision != 1 {
		t.Fatalf("invalid saved workflow: %+v", task)
	}
	run, ok := f.s.Run(task.RunID)
	if !ok || run.WorkflowSnapshot.ID != stored.ID || len(run.WorkflowSnapshot.Nodes) != 5 || !strings.Contains(run.Input, in.Acceptance) {
		t.Fatalf("run not bound: %+v", task)
	}
}

func TestIssuePlannerScopeAndValidation(t *testing.T) {
	f, in := planningFixture(t)
	requestJSON[map[string]any](t, f.h, "POST", testPlanPath+"loop-plan", map[string]string{"goal": in.Goal}, 400)
	for _, id := range []string{"dev1", "dev2", "ref"} {
		if err := f.s.PutRepository(domain.Repository{ID: id, ProjectID: "platform", Name: id, DefaultBranch: "main"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.PatchIssue("planning-issue", func(i *domain.Issue) error {
		i.RepositoryIDs = []string{"dev1", "dev2"}
		i.ReferenceRepositoryIDs = []string{"ref"}
		i.SkipDefaultRepository = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][]string{{"ref"}, {"dev1", "dev1"}, {"foreign"}} {
		in.RepositoryIDs = &ids
		p := requestJSON[issueLoopPreview](t, f.h, "POST", testPlanPath+"loop-plan", in, 200)
		if p.Request.Digest != "" || p.Check.Blocker == "" {
			t.Fatal("accepted invalid repository selection")
		}
	}
	in.RepositoryIDs = &[]string{"dev2"}
	p := requestJSON[issueLoopPreview](t, f.h, "POST", testPlanPath+"loop-plan", in, 200)
	if p.Request.Digest == "" || len(p.Repositories) != 3 || !slices.Equal(p.Check.Repositories, []string{"dev2", "ref"}) {
		t.Fatalf("wrong selected scope: %+v", p.Check)
	}
	p.Request.Confirmed = true
	task := requestJSON[domain.Task](t, f.h, "POST", testPlanPath+"dispatch", map[string]any{"workflowId": p.WorkflowID, "plan": p.Request}, 201)
	run, _ := f.s.Run(task.RunID)
	if len(run.Repositories) != 2 || run.Repositories[0].RepositoryID != "dev2" || run.Repositories[1].RepositoryID != "ref" || !run.Repositories[1].ReferenceOnly || !run.Repositories[1].ReadOnly {
		t.Fatal("execution scope differs from preview")
	}
	saved, _ := f.s.Issue("planning-issue")
	if len(saved.RepositoryIDs) != 2 {
		t.Fatal("one-off scope changed issue settings")
	}
}

// Competing confirmations may both finish their read-only preflight. Only
// the owner of the persisted primary task can start the reviewed LOOP.
func TestIssuePlannerConcurrentConfirmation(t *testing.T) {
	f, in := planningFixture(t)
	plan := requestJSON[issueLoopPreview](t, f.h, "POST", testPlanPath+"loop-plan", in, 200)
	plan.Request.Confirmed = true
	raw, err := json.Marshal(map[string]any{"workflowId": plan.WorkflowID, "plan": plan.Request})
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			req := httptest.NewRequest("POST", testPlanPath+"dispatch", bytes.NewReader(raw))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			<-start
			f.h.ServeHTTP(rec, req)
			results <- rec
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a.Code == 409 {
		a, b = b, a
	}
	if a.Code != 201 || b.Code != 409 {
		t.Fatalf("expected one start and one conflict, got %d and %d", a.Code, b.Code)
	}
	var task domain.Task
	if err := json.Unmarshal(a.Body.Bytes(), &task); err != nil || task.RunID == "" || task.ID != primaryTaskID("planning-issue", plan.WorkflowID) {
		t.Fatalf("missing primary task: %v", err)
	}
	runs, err := f.s.RunSummariesFor(domain.AnalyticsFilter{}, "planning-issue")
	if err != nil || len(runs) != 1 || runs[0].ID != task.RunID {
		t.Fatalf("expected exactly one persisted run, got %d, err %v", len(runs), err)
	}
}
