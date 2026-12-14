package httpapi

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestFlowRolloutBoundaries(t *testing.T) {
	t.Run("manual", func(t *testing.T) { exerciseFlowRelease(t, false) })
	t.Run("authorized_auto", func(t *testing.T) { exerciseFlowRelease(t, true) })
}

func exerciseFlowRelease(t *testing.T, automatic bool) {
	env := newEvoTestEnv(t)
	t.Setenv("AGENTFLOW_EVOLUTION_AUTO_ENABLED", "false")
	s := env.store
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	project, _ := s.Project("evo-p")
	project.OwnerID = env.user.ID
	must(s.PutProject(project))
	if !automatic {
		env.wf.Nodes = append(env.wf.Nodes, domain.WorkflowNode{ID: "accept", Name: "验收", Type: "approval", Approvers: &domain.NodeApprovers{Roles: []string{domain.ApproverRoleOwner}}})
		env.wf.Edges = []domain.WorkflowEdge{{ID: "submit", Source: "code", Target: "accept", When: "success"}}
		must(s.PutWorkflow(env.wf))
	}
	wf, err := s.PublishWorkflow(env.wf.ID)
	must(err)
	env.wf = wf
	a := env.agent
	a.Prompt = "更新后的角色。{{input}}"
	must(s.PutAgent(a))
	policy := domain.DefaultEvoSOPPolicy("evo-p", wf.ID)
	policy.Assertions = []domain.EvoSOPAssertion{{ID: "report", Name: "完成任务", Kind: domain.EvoAssertOutputRegex, Contains: []string{"已完成任务"}, Enabled: true}}
	must(s.PutEvoSOPPolicy(policy))
	now := time.Now().UTC()
	seed := func(id, status, output string) {
		run := domain.Run{ID: id, Status: status, WorkflowID: wf.ID, Input: "检查订单状态 token=test-secret", WorkflowSnapshot: wf, ExecutionContext: domain.TelemetryContext{IssueID: "case-" + id, ProjectID: project.ID, ResponsibleUserID: env.user.ID}, Nodes: map[string]*domain.NodeRun{"code": {NodeID: "code", Status: status, Output: output, Attempt: 1, FinishedAt: now}}, CreatedAt: now, UpdatedAt: now}
		if !automatic {
			run.Nodes["accept"] = &domain.NodeRun{NodeID: "accept", Status: "succeeded", Attempt: 1, FinishedAt: now}
		}
		must(s.PutIssue(domain.Issue{ID: run.ExecutionContext.IssueID, Title: "检查 " + id, ProjectID: project.ID}))
		must(s.PutTask(domain.Task{ID: "task-" + id, IssueID: run.ExecutionContext.IssueID, WorkflowID: wf.ID, RunID: id, Status: status}))
		must(s.PutRun(run))
	}
	seed("history", "failed", "")
	const path = "/api/evolution/maintenance"
	const query = "?projectId=evo-p"
	requestJSONAuthed[map[string]any](t, env.router, env.user, "POST", "/api/evolution/benchmarks"+query+"&workflowId="+wf.ID, map[string]any{"name": "flow", "runIds": []string{"history"}}, 201)
	list := func() struct {
		Items    []maintenanceSummary
		Releases []domain.FlowRollout
	} {
		return requestJSONAuthed[struct {
			Items    []maintenanceSummary
			Releases []domain.FlowRollout
		}](t, env.router, env.user, "GET", path+query, nil, 200)
	}
	req := flowRequest{Action: "start", WorkflowID: wf.ID, Benchmark: 1, Paired: true, Automatic: true, Confirmed: true, Digest: list().Items[0].Digest}
	action := func(req flowRequest, expected int) domain.FlowRollout {
		return requestJSONAuthed[domain.FlowRollout](t, env.router, env.user, "POST", path+"/release"+query, req, expected)
	}
	action(req, 409)
	req.Automatic = automatic
	if automatic {
		t.Setenv("AGENTFLOW_EVOLUTION_AUTO_ENABLED", "true")
		noPair := req
		noPair.Paired = false
		action(noPair, 409)
	}
	requestJSON[map[string]any](t, env.router, "POST", path+"/release"+query, req, 403)
	if !list().Items[0].Eligible {
		t.Fatal("published workflow not eligible")
	}
	forged := req
	forged.Digest = "outdated"
	action(forged, 409)
	noConfirm := req
	noConfirm.Confirmed = false
	action(noConfirm, 400)
	f := action(req, 200)
	action(req, 409)
	transition := func(row domain.FlowRollout, op string, expected int) domain.FlowRollout {
		cmd := req
		cmd.Action, cmd.Revision, cmd.ReleaseID = op, row.Revision, row.ID
		return action(cmd, expected)
	}
	transition(f, "release", 409)
	if _, err := s.SaveFlowRollout(context.Background(), domain.FlowRollout{}); err == nil {
		t.Fatal("empty rollout persisted")
	}
	mustSweep := func(stage string) domain.FlowRollout {
		t.Helper()
		env.h.sweepFlowRollouts(time.Now().UTC())
		f := list().Releases[0]
		if f.Stage != stage {
			t.Fatalf("got %s, want %s; %s", f.Stage, stage, f.Reason)
		}
		return f
	}
	checking := mustSweep(domain.FlowChecking)
	if _, err := s.SaveFlowRollout(context.Background(), f); err == nil {
		t.Fatal("stale update succeeded")
	}
	waitForReplay := func(check domain.FlowCheck) domain.Run {
		t.Helper()
		approved := false
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			r, ok := s.RunState(check.RunID)
			if !automatic && ok && !approved && r.Nodes["accept"] != nil && r.Nodes["accept"].Status == "waiting_approval" {
				// Even a previously approved source does not authorize
				// the fresh control or candidate to pass a human gate.
				mustSweep(domain.FlowChecking)
				must(env.engine.Approve(r.ID, "accept", "本次样本通过"))
				approved = true
				continue
			}
			if ok && domain.TerminalRunStatus(r.Status) {
				if !automatic && !approved {
					t.Fatal("paired replay bypassed an approval")
				}
				if check.ReplayID == "" || r.ExecutionContext.EvolutionReplayID != check.ReplayID {
					t.Fatal("replay identity not recorded")
				}
				return r
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("replay timed out")
		return domain.Run{}
	}
	original := waitForReplay(checking.Checks[0])
	if original.Status != "succeeded" || !original.ExecutionContext.IsEvolutionReplay() || strings.Contains(original.Input, "test-secret") || original.WorkflowSnapshot.Nodes[0].NodePrompt != wf.Nodes[0].NodePrompt {
		t.Fatal("original arm is not isolated or unexpectedly patched")
	}
	queued := mustSweep(domain.FlowQueued)
	if ref := queued.Checks[0].Baseline; ref == nil || ref.RunID != original.ID || ref.PassedChecks != 1 || ref.Revision != original.Revision || queued.Checks[0].RunID != "" {
		t.Fatal("reference measurements not persisted")
	}
	checking = mustSweep(domain.FlowChecking)
	replay := waitForReplay(checking.Checks[0])
	if original.ID == replay.ID || original.Input != replay.Input || original.ExecutionContext.EvolutionReplayID == replay.ExecutionContext.EvolutionReplayID {
		t.Fatal("replays must have the same sanitized input but distinct identities")
	}
	if replay.Status != "succeeded" || !replay.ExecutionContext.IsEvolutionReplay() || strings.Contains(replay.Input, "test-secret") || !strings.Contains(replay.WorkflowSnapshot.Nodes[0].NodePrompt, f.Instructions) {
		t.Fatalf("unexpected replay status %s, error %s, input %s", replay.Status, replay.Nodes["code"].Error, replay.Input)
	}
	if !automatic {
		verified := mustSweep(domain.FlowVerified)
		mustSweep(domain.FlowVerified)
		transition(verified, "release", 409)
		transition(verified, "trial", 200)
		transition(verified, "trial", 409)
	}
	trial := mustSweep(domain.FlowTrial)
	if trial.Checks[0].Baseline == nil || !trial.Checks[0].Passed || trial.Checks[0].PassedChecks != 1 {
		t.Fatal("assertion not recorded")
	}
	pin := func(name, arm, status, output string) {
		seed(name, status, output)
		must(s.PutRunAssetPins([]domain.RunAssetPin{{RunID: name, AssetKind: "flow", AssetID: f.ID, Hash: domain.ContentHash(arm + f.Digest), CreatedAt: time.Now().UTC()}}))
	}
	for i := 0; i < 5; i++ {
		pin(fmt.Sprintf("trial-%d", i), "trial", "succeeded", "已完成任务")
		if i < 4 {
			pin(fmt.Sprintf("control-%d", i), "control", "succeeded", "已完成任务")
		}
	}
	mustSweep(domain.FlowTrial)
	pin("control-4", "control", "succeeded", "已完成任务")
	if !automatic {
		ready := mustSweep(domain.FlowReady)
		transition(ready, "release", 200)
	}
	released := mustSweep(domain.FlowReleased)
	if released.Revision != mustSweep(domain.FlowReleased).Revision {
		t.Fatal("unchanged scores repeatedly persisted")
	}
	run, err := env.engine.StartWithExecutionContext(wf.ID, "released", domain.RepositoryContext{}, domain.TelemetryContext{ProjectID: project.ID, IssueID: "case-history", ResponsibleUserID: env.user.ID})
	must(err)
	if !strings.Contains(run.WorkflowSnapshot.Nodes[0].NodePrompt, f.Instructions) {
		t.Fatal("released overlay not applied")
	}
	if current, _ := s.Workflow(wf.ID); current.Nodes[0].NodePrompt != wf.Nodes[0].NodePrompt {
		t.Fatal("catalog mutated")
	}
	pin("bad", "released", "succeeded", "遗漏输出")
	mustSweep(domain.FlowClosed)
	frozen, _ := s.RunState(run.ID)
	if !strings.Contains(frozen.WorkflowSnapshot.Nodes[0].NodePrompt, f.Instructions) {
		t.Fatal("active run mutated by rollback")
	}
	if _, ok := s.ActiveFlowRollout(context.Background(), project.ID, wf.ID); ok {
		t.Fatal("release not closed")
	}
	_ = env.engine.Cancel(run.ID)
	req.Automatic = false
	stopped := action(req, 200)
	if transition(stopped, "stop", 200).Stage != domain.FlowClosed {
		t.Fatal("stop failed")
	}
	transition(stopped, "stop", 409)
	fresh := action(req, 200)
	must(s.PutAgent(env.agent))
	mustSweep(domain.FlowClosed)
	if fresh.ID == f.ID || len(list().Releases) != 3 {
		t.Fatal("audit entry lost")
	}
}

func TestFlowRolloutRequiresBusinessAssertion(t *testing.T) {
	for _, assertion := range []domain.EvoSOPAssertion{
		{Kind: domain.EvoAssertCommandExit, Enabled: true},
		{Kind: domain.EvoAssertGateVerdict, Enabled: true},
		{Kind: domain.EvoAssertOutputRegex, Enabled: true, SampleRunID: "example"},
		{Kind: domain.EvoAssertArtifactExists, Enabled: false},
	} {
		if hasBusinessAssertion(domain.EvoBenchmark{Assertions: []domain.EvoSOPAssertion{assertion}}) {
			t.Fatal("non-business assertion accepted")
		}
	}
}

func TestFlowPairGate(t *testing.T) {
	history := domain.EvoDeliveryOutcome{ProcessScore: 30, Findings: 1}
	measured := domain.EvoDeliveryOutcome{Checks: 2, PassedChecks: 2, ProcessScore: 80}
	ref := domain.FlowReference{Score: 80, Checks: 2}
	if !flowPasses(measured, history, &ref) || !flowPasses(measured, history, nil) {
		t.Fatal("valid comparison failed")
	}
	for _, mutate := range []func(*domain.EvoDeliveryOutcome){
		func(m *domain.EvoDeliveryOutcome) { m.Checks = 1; m.PassedChecks = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.PassedChecks = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.ProcessScore = 79 },
		func(m *domain.EvoDeliveryOutcome) { m.Findings = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.Reworks = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.Retries = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.Rejections = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.EvalFindings = 1 },
	} {
		m := measured
		mutate(&m)
		if flowPasses(m, history, &ref) {
			t.Fatalf("accepted regression: %+v", m)
		}
	}
	history.ProcessScore = 90
	if flowPasses(measured, history, &ref) {
		t.Fatal("regression against historical sample accepted")
	}
}
