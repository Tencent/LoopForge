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

func TestFlowRolloutMonitoringGap(t *testing.T) {
	var pins []repo.FlowTerminal
	for i := 0; i <= evolution.TrialRunScanLimit; i++ {
		pins = append(pins, repo.FlowTerminal{RunID: fmt.Sprintf("run-%d", i), Revision: 1, Hash: "trial"})
	}
	last := len(pins) - 1
	cache := map[string]int{flowScoreKey(pins[last]): 2}
	if !flowWindowCovered(pins[:last], nil) || !flowWindowCovered(pins, cache) {
		t.Fatal("complete coverage rejected")
	}
	pins[last].Revision++
	if flowWindowCovered(pins, cache) {
		t.Fatal("stale score accepted as coverage")
	}
}

func TestMaintenanceRepeatedFailures(t *testing.T) {
	env := newEvoTestEnv(t)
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
	wf, err := s.PublishWorkflow(env.wf.ID)
	must(err)
	policy := domain.DefaultEvoSOPPolicy(project.ID, wf.ID)
	policy.Assertions = []domain.EvoSOPAssertion{{ID: "report", Name: "报告", Kind: domain.EvoAssertOutputRegex, Contains: []string{"已完成任务"}, Enabled: true}}
	must(s.PutEvoSOPPolicy(policy))
	now := time.Now().UTC()
	for _, id := range []string{"first", "second"} {
		run := domain.Run{ID: id, WorkflowID: wf.ID, WorkflowSnapshot: wf, Input: "检查同类问题", Status: "failed", CreatedAt: now, UpdatedAt: now,
			ExecutionContext: domain.TelemetryContext{ProjectID: project.ID, IssueID: "issue-" + id, ResponsibleUserID: env.user.ID},
			Nodes:            map[string]*domain.NodeRun{"code": {NodeID: "code", Status: "failed", Attempt: 1, FinishedAt: now, Error: "private-output-never-copy"}}}
		must(s.PutIssue(domain.Issue{ID: run.ExecutionContext.IssueID, ProjectID: project.ID, Title: "需求 " + id}))
		must(s.PutTask(domain.Task{ID: "task-" + id, IssueID: run.ExecutionContext.IssueID, WorkflowID: wf.ID, RunID: id, Status: "failed"}))
		must(s.PutRun(run))
	}
	const q = "?projectId=evo-p"
	const maintenance = "/api/evolution/maintenance"
	list := func() []maintenanceSummary {
		return requestJSONAuthed[struct{ Items []maintenanceSummary }](t, env.router, env.user, "GET", maintenance+q, nil, 200).Items
	}
	if len(list()) != 0 {
		t.Fatal("uncurated evidence triggered candidate")
	}
	save := func(base int, ids ...string) {
		requestJSONAuthed[map[string]any](t, env.router, env.user, "POST", "/api/evolution/benchmarks"+q+"&workflowId="+wf.ID, map[string]any{"name": "重复失败", "runIds": ids, "baseVersion": base}, 201)
	}
	save(0, "first", "second")
	rows := list()
	if len(rows) != 1 || rows[0].EvidenceVersion != 1 || !rows[0].Eligible || rows[0].Impacts[0].Kind != "benchmark" || !strings.Contains(rows[0].Instructions, "未完成项") || strings.Contains(rows[0].Instructions, "private-output") {
		t.Fatalf("unexpected recurring checks %+v", rows)
	}
	req := flowRequest{WorkflowID: wf.ID, Digest: rows[0].Digest, Action: "start", Confirmed: true, Benchmark: 1}
	call := func(status int) domain.FlowRollout {
		return requestJSONAuthed[domain.FlowRollout](t, env.router, env.user, "POST", maintenance+"/release"+q, req, status)
	}
	call(409)
	req.Paired = true
	f := call(200)
	if f.EvidenceVersion != 1 || len(f.Checks) != 2 {
		t.Fatal("benchmark version did not stick")
	}
	save(1, "first")
	if len(list()) != 0 {
		t.Fatal("older evidence reused after newer, single-sample version")
	}
	if _, _, err := env.engine.FlowCandidate(context.Background(), f); err != nil {
		t.Fatalf("new version rewrote authorization: %v", err)
	}
	// Both arms use the same deterministic mock role. The old failures
	// have disappeared on their own, so this change must not take credit.
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		env.h.sweepFlowRollouts(time.Now().UTC())
		rows, err := s.FlowRollouts(context.Background(), project.ID)
		must(err)
		current := rows[0]
		if current.Stage == domain.FlowClosed {
			if !strings.Contains(current.Reason, "未观察到") {
				t.Fatalf("unexpected reason: %s", current.Reason)
			}
			for _, check := range current.Checks {
				if !check.Passed || check.Improved || check.Baseline == nil || check.Baseline.RunID == check.RunID {
					t.Fatal("missing or inconsistent paired evidence")
				}
			}
			call(409)
			return
		}
		if current.Stage == domain.FlowVerified || current.Serving() {
			t.Fatal("ineffective candidate promoted")
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("paired replays did not finish")
}
