package repo

import (
	"agentflow/internal/domain"
	"testing"
)

func TestResolveIssueIDForRunParentChainAndCycle(t *testing.T) {
	runs := map[string]domain.Run{
		"child":  {ID: "child", ExecutionContext: domain.TelemetryContext{ParentRunID: "parent"}},
		"parent": {ID: "parent", ExecutionContext: domain.TelemetryContext{ParentRunID: "root"}},
		"root":   {ID: "root", ExecutionContext: domain.TelemetryContext{IssueID: "issue-root", ParentRunID: "child"}},
	}
	if got := ResolveIssueIDForRun(runs, nil, "child"); got != "issue-root" {
		t.Fatalf("got %q", got)
	}
	runs["root"] = domain.Run{ID: "root", ExecutionContext: domain.TelemetryContext{ParentRunID: "child"}}
	if got := ResolveIssueIDForRun(runs, []domain.Task{{RunID: "parent", IssueID: "issue-task"}}, "child"); got != "issue-task" {
		t.Fatalf("task got %q", got)
	}
	if got := ResolveIssueIDForRun(runs, nil, "child"); got != "" {
		t.Fatalf("cycle got %q", got)
	}
}
