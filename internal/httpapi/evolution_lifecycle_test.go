package httpapi

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
	"agentflow/internal/repo"
)

// One project, one workflow identity throughout. The local mock echoes its
// brief, allowing a deterministic assertion about propagation of instructions.
// This cannot establish any real model's ability to follow the instructions.
func TestEvolutionProjectLifecycle(t *testing.T) {
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	t.Setenv("AGENTFLOW_EVOLUTION_AUTO_ENABLED", "true")
	env := newEvoTestEnv(t)
	s, e, u, g := env.store, env.engine, env.user, env.router
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, _ := s.Project("evo-p")
	p.OwnerID = u.ID
	must(s.PutProject(p))
	// The planner requires a credential-backed executor. Validate and
	// confirm against a queued-only provider, then run the approved graph
	// with local mock roles and the test-only native sandbox.
	e.ConfigureExecution("plan", "localhost", time.Minute, false)
	developer := env.agent
	developer.ExecutorID = "codebuddy"
	developer.Name = "订单导出 接口 开发"
	must(s.PutAgent(developer))
	qa := domain.AgentDefinition{ID: "test-orders", Name: "订单导出 接口 自动化测试 评审", ProjectID: p.ID, ExecutorID: "codebuddy", Prompt: "核对验收标准。"}
	must(s.PutAgent(qa))
	issue := func(id string) domain.Issue {
		x := domain.Issue{ID: id, Title: "完善订单导出 " + id, ProjectID: p.ID, AssigneeUserID: u.ID, SkipDefaultRepository: true, Status: "todo"}
		must(s.PutIssue(x))
		return x
	}
	issues := issuesHandlers{deps: env.h.deps}
	g.POST("/api/issues/:id/loop-plan", issues.issue)
	g.POST("/api/issues/:id/dispatch", issues.issue)
	x := issue("initial")
	in := issueLoopRequest{Generate: true, Goal: "订单导出接口增加日期过滤", Acceptance: "只返回区间内的记录，无数据时导出空表"}
	plan := requestJSONAuthed[issueLoopPreview](t, g, u, "POST", "/api/issues/"+x.ID+"/loop-plan", in, 200)
	if plan.Draft == nil || plan.Request.Digest == "" || len(plan.Draft.Nodes) != 3 || plan.Draft.Nodes[1].AgentID != qa.ID || plan.Draft.Nodes[2].Type != "approval" {
		t.Fatalf("planner failed: blocker=%s build=%s verify=%s roles=%+v", plan.Check.Blocker, plan.Request.BuildRole, plan.Request.TestRole, plan.Roles)
	}
	if _, exists := s.Workflow(plan.WorkflowID); exists {
		t.Fatal("preview mutated the catalog")
	}
	plan.Request.Confirmed = true
	task := requestJSONAuthed[domain.Task](t, g, u, "POST", "/api/issues/"+x.ID+"/dispatch", map[string]any{"workflowId": plan.WorkflowID, "plan": plan.Request}, 201)
	// Service every outstanding gate before polling again. Queue admission
	// and completion order can differ, especially when a previous workspace
	// is still being released. Waiting on one queued ID can block approval
	// of the run that currently holds its admission slot.
	queued := map[string]bool{}
	settle := func(ids ...string) domain.Run {
		t.Helper()
		approved := make(map[string]bool, len(ids))
		pending := append([]string(nil), ids...)
		var last domain.Run
		deadline := time.Now().Add(25 * time.Second)
		for len(pending) > 0 && time.Now().Before(deadline) {
			next := pending[:0]
			needClaim := false
			for _, id := range pending {
				r, ok := s.RunState(id)
				if !ok {
					t.Fatalf("run %s lost", id)
				}
				if r.Status == "queued" {
					queued[id] = true
					needClaim = true
				}
				if domain.TerminalRunStatus(r.Status) {
					if r.Status != "succeeded" || !approved[id] {
						t.Fatalf("run %s did not complete its gate: status=%s approved=%v", id, r.Status, approved[id])
					}
					last = r
					continue
				}
				if n := r.Nodes["accept"]; !approved[id] && r.Status == "waiting" && n != nil && n.Status == "waiting_approval" {
					must(e.Approve(id, "accept", "已核对订单导出样例"))
					approved[id] = true
				}
				next = append(next, id)
			}
			pending = next
			// The isolated fixture has no service worker. Drive the same
			// admission and lease recovery pass used by StartClaimLoop.
			if needClaim {
				e.ResumeInterruptedRuns()
			}
			if len(pending) > 0 {
				time.Sleep(50 * time.Millisecond)
			}
		}
		if len(pending) > 0 {
			for _, id := range pending {
				r, _ := s.RunState(id)
				state := map[string]string{}
				for name, n := range r.Nodes {
					if n != nil {
						state[name] = n.Status
					}
				}
				t.Logf("run %s status=%s admission=%s nodes=%v approved=%v", id, r.Status, r.AdmissionState, state, approved[id])
			}
			t.Fatal("run timed out")
		}
		return last
	}
	wait := func(id string) domain.Run { t.Helper(); return settle(id) }
	first, _ := s.RunState(task.RunID)
	if first.WorkflowID != plan.WorkflowID || !strings.Contains(first.Input, in.Goal) {
		t.Fatal("dispatch lost planned scope")
	}
	must(e.Cancel(task.RunID))
	qa.ExecutorID, developer.ExecutorID = "mock", "mock"
	must(s.PutAgent(qa))
	must(s.PutAgent(developer))
	stored, _ := s.Workflow(plan.WorkflowID)
	stored.AutoSelectSandbox = false
	stored.SandboxProfileID = repo.TestNativeSandboxID
	for i, n := range stored.Nodes {
		if n.Type == "agent" {
			if n.AgentID != qa.ID && n.AgentID != developer.ID {
				t.Fatal("planner used unexpected role")
			}
			stored.Nodes[i].ExecutorID = "mock"
		}
	}
	must(s.PutWorkflow(stored))
	// Cancellation in an API-only process is a durable request, not
	// a released slot. Let a worker settle it before any trial starts.
	pending, ok := s.RunState(task.RunID)
	if !ok || (!pending.CancelRequested && pending.Status != "cancelled") {
		t.Fatal("initial dispatch did not record cancellation")
	}
	e.ConfigureExecution("plan", "localhost", time.Minute, true)
	e.ResumeInterruptedRuns()
	if cancelled, ok := s.RunState(task.RunID); !ok || cancelled.Status != "cancelled" {
		t.Fatal("initial dispatch still occupies an execution slot")
	}
	wf, err := s.PublishWorkflow(plan.WorkflowID)
	must(err)
	if wf.SandboxProfileID != "" && wf.SandboxProfileID != repo.TestNativeSandboxID {
		t.Fatalf("unexpected sandbox: %q", wf.SandboxProfileID)
	}
	start := func(id string) domain.Run {
		x := issue(id)
		run, err := e.StartWithExecutionContext(wf.ID, in.Goal, domain.RepositoryContext{}, domain.TelemetryContext{ProjectID: p.ID, ResponsibleUserID: u.ID, IssueID: x.ID})
		must(err)
		must(s.PutTask(domain.Task{ID: "task-" + id, RunID: run.ID, IssueID: id, WorkflowID: wf.ID, Status: "running"}))
		return run
	}
	a, b := wait(start("orders-1").ID), wait(start("orders-2").ID)
	t.Logf("planning, confirmation, publication and approval succeeded: %s", wf.ID)
	const query = "?projectId=evo-p"
	const path = "/api/evolution/maintenance"
	scan := func() maintenanceSummary {
		view := requestJSONAuthed[struct{ Items []maintenanceSummary }](t, g, u, "GET", path+query, nil, 200)
		for _, item := range view.Items {
			if item.WorkflowID == wf.ID {
				return item
			}
		}
		return maintenanceSummary{}
	}
	if scan().Digest != "" {
		t.Fatal("spurious dependency change")
	}
	qa.Prompt = "核对验收标准并列出所用样例。"
	must(s.PutAgent(qa))
	before := scan()
	if before.Digest == "" || before.EvidenceVersion != 0 || !before.Eligible || len(before.UpdatedSteps) != 1 {
		t.Fatalf("unexpected dependency impact: %+v", before)
	}
	const marker = "逐项记录验证结果及证据路径"
	policy := domain.DefaultEvoSOPPolicy(p.ID, wf.ID)
	policy.Assertions = []domain.EvoSOPAssertion{{ID: "evidence", Name: "模拟输出带证据说明", Kind: domain.EvoAssertOutputRegex, Contains: []string{marker}, Enabled: true}}
	must(s.PutEvoSOPPolicy(policy))
	requestJSONAuthed[map[string]any](t, g, u, "POST", "/api/evolution/benchmarks"+query+"&workflowId="+wf.ID, map[string]any{"name": "订单测试说明", "runIds": []string{a.ID, b.ID}}, 201)
	after := scan()
	if after.EvidenceVersion != 1 || before.Digest == after.Digest || !strings.Contains(after.Instructions, "输出格式") {
		t.Fatalf("repeated assertion failures not detected: %+v", after)
	}
	cmd := flowRequest{Action: "start", WorkflowID: wf.ID, Benchmark: 1, Automatic: true, Confirmed: true, Paired: true, Digest: before.Digest}
	decide := func(status int) domain.FlowRollout {
		return requestJSONAuthed[domain.FlowRollout](t, g, u, "POST", path+"/release"+query, cmd, status)
	}
	decide(409)
	cmd.Digest = after.Digest
	f := decide(200)
	advance := func(stage string) domain.FlowRollout {
		t.Helper()
		env.h.sweepFlowRollouts(time.Now().UTC())
		rows, err := s.FlowRollouts(context.Background(), p.ID)
		must(err)
		if len(rows) != 1 || rows[0].ID != f.ID {
			t.Fatal("release identity lost")
		}
		if rows[0].Stage != stage {
			t.Fatalf("expected %s got %s: %s", stage, rows[0].Stage, rows[0].Reason)
		}
		return rows[0]
	}
	for i := 0; i < 2; i++ {
		ref := wait(advance(domain.FlowChecking).Checks[i].RunID)
		advance(domain.FlowQueued)
		candidate := wait(advance(domain.FlowChecking).Checks[i].RunID)
		if ref.Input != candidate.Input || strings.Contains(ref.Nodes["verify"].Output, marker) || !strings.Contains(candidate.Nodes["verify"].Output, marker) {
			t.Fatal("paired replay did not isolate the prompt change")
		}
		next := domain.FlowQueued
		if i == 1 {
			next = domain.FlowTrial
		}
		verified := advance(next)
		if c := verified.Checks[i]; !c.Passed || !c.Improved || c.Baseline == nil || c.Baseline.PassedChecks != 0 || c.PassedChecks != 1 {
			t.Fatal("wrong paired comparison")
		}
	}
	t.Log("asset update, evidence, four full replays and 20% trial complete")
	// Let the real engine assign the buckets. Do not fabricate score rows,
	// override IDs or force 50/50 distribution to accelerate the test.
	var control, trial int
	// Finish every sampled request. Cancelling excess controls while
	// admitting new work creates background cleanup races and biases the
	// measured population. Five is a lower bound, never a quota.
	// Force an admission backlog before testing the default capacity.
	normalLimit := s.PlatformRunnerRunLimit()
	must(s.SetPlatformRunnerRunLimit(3, u.ID))
	for batch := 0; batch < 36 && (control < domain.FlowTrialMinimum || trial < domain.FlowTrialMinimum); batch++ {
		var started []string
		for n := 0; n < 5; n++ {
			r := start(fmt.Sprintf("sample-%d-%d", batch, n))
			candidate := evolution.CanaryBucket(r.ID, f.ID) < domain.FlowTrialPercent
			if candidate != strings.Contains(r.WorkflowSnapshot.Nodes[1].NodePrompt, marker) {
				t.Fatal("snapshot missed its assigned bucket")
			}
			if candidate {
				trial++
			} else {
				control++
			}
			started = append(started, r.ID)
		}
		settle(started...)
		if batch == 0 {
			if len(queued) < 2 {
				t.Fatal("first five runs did not exercise queued admission")
			}
			t.Logf("admitted and approved %d initially queued runs", len(queued))
			must(s.SetPlatformRunnerRunLimit(normalLimit, u.ID))
		}
	}
	released := advance(domain.FlowReleased)
	if trial < domain.FlowTrialMinimum || control < domain.FlowTrialMinimum || released.Trial.Runs != trial || released.Control.Runs != control {
		t.Fatal("unexpected comparison population")
	}
	t.Logf("published using %d candidate and %d control runs", trial, control)
	regressed := start("regressed")
	if !strings.Contains(regressed.WorkflowSnapshot.Nodes[1].NodePrompt, marker) {
		t.Fatal("full release missing from later run")
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		r, _ := s.RunState(regressed.ID)
		if n := r.Nodes["accept"]; n != nil && n.Status == "waiting_approval" {
			must(e.Reject(r.ID, domain.RejectRequest{NodeID: "accept", Reason: "遗漏日期边界验证"}))
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	rejected := wait(regressed.ID)
	if !strings.Contains(rejected.Nodes["verify"].Output, marker) {
		t.Fatal("rework silently replaced candidate instructions")
	}
	if rejected.Nodes["deliver"].ReworkCount == 0 {
		t.Fatal("approval did not trigger rework")
	}
	closed := advance(domain.FlowClosed)
	if !strings.Contains(closed.Reason, regressed.ID) {
		t.Fatal("regression did not trigger rollback")
	}
	restored := wait(start("restored").ID)
	if strings.Contains(restored.WorkflowSnapshot.Nodes[1].NodePrompt, marker) {
		t.Fatal("rollback did not restore original prompts")
	}
	frozen, _ := s.RunState(regressed.ID)
	if !strings.Contains(frozen.WorkflowSnapshot.Nodes[1].NodePrompt, marker) {
		t.Fatal("rollback changed history")
	}
	t.Log("rework restored the original for new requests without changing the previous snapshot")
}
