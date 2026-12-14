package evolution

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestMaintenanceSignalScope(t *testing.T) {
	wf := domain.WorkflowDefinition{ProjectID: "project", ID: "wf", Revision: 2, Version: 1,
		Nodes: []domain.WorkflowNode{
			{ID: "start", Type: "agent"}, {ID: "submit", Type: "agent"}, {ID: "gate", Type: "approval"}, {ID: "finish", Type: "agent"},
		}, Edges: []domain.WorkflowEdge{{Source: "start", Target: "submit"}, {Source: "submit", Target: "gate"}, {Source: "gate", Target: "finish"}}}
	affected := map[string]bool{}
	markHandoffs(wf, affected)
	if affected["start"] || affected["gate"] || !affected["submit"] || !affected["finish"] {
		t.Fatalf("unexpected handoffs: %+v", affected)
	}
	m := domain.EvoDeliveryOutcome{Status: "failed", Checks: 2, PassedChecks: 1, Rejections: 1, Retries: 1, Findings: 1, EvalFindings: 1, Evidence: []string{"private-command"}}
	b := domain.EvoBenchmark{WorkflowID: wf.ID, ProjectID: wf.ProjectID, Version: 1, Examples: []domain.EvoBenchmarkExample{
		{RunID: "a", IssueID: "one", Revision: 2, WorkflowVersion: 1, Outcome: m},
		{RunID: "b", IssueID: "two", Revision: 2, WorkflowVersion: 1, Outcome: m},
	}}
	if impacts, extra := recurringChecks(wf, b); len(impacts) != 6 || strings.Contains(extra, "private-command") {
		t.Fatal("expected six distinct, sanitized signals")
	}
	for _, change := range []func(*domain.EvoBenchmark){
		func(b *domain.EvoBenchmark) { b.ProjectID = "foreign" },
		func(b *domain.EvoBenchmark) { b.WorkflowID = "other" },
		func(b *domain.EvoBenchmark) { b.Examples[0].IssueID = "two" },
		func(b *domain.EvoBenchmark) { b.Examples[0].RunID = "b" },
		func(b *domain.EvoBenchmark) { b.Examples[0].Revision = 1 },
		func(b *domain.EvoBenchmark) { b.Examples[0].WorkflowVersion = 2 },
		func(b *domain.EvoBenchmark) { b.Examples[0].Outcome = domain.EvoDeliveryOutcome{Status: "succeeded"} },
	} {
		copy := b
		copy.Examples = append([]domain.EvoBenchmarkExample{}, b.Examples...)
		change(&copy)
		if impacts, extra := recurringChecks(wf, copy); len(impacts) != 0 || extra != "" {
			t.Fatal("mixed or non-recurring signals produced a recommendation")
		}
	}
}
