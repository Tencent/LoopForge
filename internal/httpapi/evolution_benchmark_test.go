package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
	"agentflow/internal/repo"
)

func TestProjectBenchmarkVersionsAndMatchedReplays(t *testing.T) {
	env := newEvoTestEnv(t)
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	s, h := env.store, env.router
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	const path = "/api/evolution/benchmarks"
	const query = "?projectId=evo-p&workflowId=evo-wf"
	policy := domain.DefaultEvoSOPPolicy("evo-p", "evo-wf")
	policy.Assertions = []domain.EvoSOPAssertion{{ID: "required", Name: "Requires receipt", Kind: domain.EvoAssertArtifactExists, Path: "receipt.md", Enabled: true}}
	must(s.PutEvoSOPPolicy(policy))
	seed := func(id, status, purpose string) {
		run := domain.Run{ID: id, Status: status, Input: "private raw input", WorkflowID: env.wf.ID, WorkflowSnapshot: env.wf,
			ExecutionContext: domain.TelemetryContext{ProjectID: "evo-p", IssueID: "case-" + id, Purpose: purpose},
			Nodes:            map[string]*domain.NodeRun{"code": {NodeID: "code", Status: status, Attempt: 1, FinishedAt: now.Add(time.Minute)}},
			CreatedAt:        now, UpdatedAt: now.Add(time.Minute)}
		if status == "succeeded" {
			run.Artifacts = []domain.Artifact{{ID: "receipt-" + id, RunID: id, NodeID: "code", Name: "receipt", Path: "receipt.md", Content: "private content"}}
		}
		if purpose != "" {
			run.ExecutionContext.EvolutionReplayID = "replay-" + id
			run.ExecutionContext.IssueID = ""
		} else {
			must(s.PutIssue(domain.Issue{ID: run.ExecutionContext.IssueID, Title: "Deliver " + id, ProjectID: "evo-p"}))
			must(s.PutTask(domain.Task{ID: "task-" + id, WorkflowID: env.wf.ID, RunID: id, IssueID: run.ExecutionContext.IssueID, Status: status}))
		}
		must(s.PutRun(run))
	}
	seed("bad", "failed", "")
	seed("good", "succeeded", "")
	seed("a", "succeeded", domain.RunPurposeEvolutionReplay)
	seed("b", "succeeded", domain.RunPurposeEvolutionReplay)
	req := map[string]any{"name": "Sprint 1", "runIds": []string{"bad", "good"}}
	requestJSON[map[string]any](t, h, "POST", path+query, map[string]any{"name": "blocked", "runIds": []string{"a"}}, 409)
	requestJSON[map[string]any](t, h, "POST", path+query, map[string]any{"name": "dup", "runIds": []string{"good", "good"}}, 400)
	for _, invalid := range []string{
		`{"other":{"setup":1,"maintenance":2,"handling":0}}`,
		`{"good":{"setup":-1,"maintenance":2,"handling":0}}`,
		`{"good":{"setup":1,"maintenance":2}}`,
		`{"good":{"setup":525601,"maintenance":0,"handling":0}}`,
	} {
		req["effort"] = json.RawMessage(invalid)
		requestJSON[map[string]any](t, h, "POST", path+query, req, 400)
	}
	req["effort"] = json.RawMessage(`{"good":{"setup":5,"maintenance":0,"handling":13}}`)
	requestJSON[map[string]any](t, h, "POST", path+query, req, 201)
	delete(req, "effort")
	requestJSON[map[string]any](t, h, "POST", path+query, req, 409)
	policy.Assertions = nil
	must(s.PutEvoSOPPolicy(policy))
	req["baseVersion"] = 1
	requestJSON[map[string]any](t, h, "POST", path+query, req, 201)
	proposal := domain.EvoProposal{ID: "trial", AssetKind: "agent", AssetID: env.agent.ID, ProjectID: "evo-p", WorkflowID: env.wf.ID, Title: "Add checks", Status: domain.EvoProposalPending, Summary: domain.EvoReplaySummary{Passed: true}}
	must(s.PutEvoProposal(proposal))
	replay := func(id, source string, reused []string) {
		must(s.PutEvoReplay(domain.EvoReplay{ID: "replay-" + id, ProjectID: "evo-p", ProposalID: "trial", RunID: id, SourceRunID: source, Status: "succeeded", Outcome: "fixed", FinishedAt: time.Now().UTC(), ReusedNodes: reused}))
	}
	replay("a", "bad", nil)
	replay("b", "good", []string{"code"})
	type listing struct {
		Versions   []repo.EvoBenchmarkVersion
		Runs       []repo.DeliverySource
		Candidates []repo.EvoBenchmarkCandidate
	}
	list := requestJSON[listing](t, h, "GET", path+query, nil, 200)
	if len(list.Runs) != 2 || len(list.Candidates) != 1 || len(list.Versions) != 2 || list.Versions[0].Version != 2 {
		t.Fatalf("wrong index %+v", list)
	}
	type report struct {
		Baseline, Before, After evolution.BenchmarkSummary
		Examples                []domain.EvoBenchmarkExample
		Pairs                   []benchmarkPair
		Assessment              string
		PolicyHash              string
	}
	url := path + "/report" + query + "&proposalId=trial&version="
	partial := requestJSON[report](t, h, "GET", url+"1", nil, 200)
	if partial.Baseline.Runs != 2 || partial.Before.Runs != 1 || partial.After.Runs != 1 || partial.Pairs[1].Reason == "" || !strings.Contains(partial.Assessment, "1/2") {
		t.Fatalf("partial replay was counted: %+v", partial)
	}
	replay("b", "good", nil)
	a := requestJSON[report](t, h, "GET", url+"1", nil, 200)
	if a.Before.EffortSamples != 1 || a.Before.SetupMinutes != 5 || a.Before.MaintenanceMinutes != 0 || a.Before.HandlingMinutes != 13 || a.After.EffortSamples != 0 {
		t.Fatalf("measured effort was lost or inferred from a replay: %+v", a)
	}
	if a.Before.Accepted != 1 || a.After.Accepted != 2 || a.Before.Checked != 2 || a.After.FirstPass != 2 || a.After.CostPerSuccess != nil || !strings.Contains(a.Assessment, "试用评审") {
		t.Fatalf("bad comparison: %+v", a)
	}
	z := requestJSON[report](t, h, "GET", url+"2", nil, 200)
	if z.PolicyHash == a.PolicyHash || z.After.Checked != 0 || !strings.Contains(z.Assessment, "缺少") {
		t.Fatalf("new rule set was not applied: %+v", z)
	}
	raw := requestJSON[map[string]any](t, h, "GET", url+"1", nil, 200)
	payload, _ := json.Marshal(raw)
	if strings.Contains(string(payload), "private ") || strings.Contains(string(payload), "candidateContent") {
		t.Fatal("report leaked raw data")
	}
	requestJSON[map[string]any](t, h, "GET", strings.Replace(url, "projectId=evo-p", "projectId=platform", 1)+"1", nil, 404)
	changed, _ := s.RunState("good")
	changed.Input = "changed input"
	must(s.PutRun(changed))
	partial = requestJSON[report](t, h, "GET", url+"1", nil, 200)
	if partial.Before.Runs != 1 || partial.Baseline.Runs != 2 {
		t.Fatalf("source change was not detected %+v", partial)
	}
}
