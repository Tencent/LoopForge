package engine

import (
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func undeliveredWorkRun(t *testing.T, script string) (*Engine, *repo.Store, domain.Run) {
	t.Helper()
	source := t.TempDir()
	testGit(t, source, "init", "-b", "main")
	testGit(t, source, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-m", "base")
	remote := filepath.Join(t.TempDir(), "origin.git")
	testGit(t, source, "clone", "--bare", ".", remote)

	e, store := retryEngine(t)
	wf := domain.WorkflowDefinition{
		ID: "undelivered-work", Name: "Undelivered work", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{
			{ID: "implement", Name: "Implement", Type: "script", ScriptLanguage: "shell", Script: script},
			{ID: "report", Name: "Report", Type: "script", ScriptLanguage: "shell", Script: "echo done > frontend/fix-report.md"},
		},
		Edges: []domain.WorkflowEdge{{Source: "implement", Target: "report"}},
	}
	if err := store.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	r, err := e.StartWithRepositoriesContext(wf.ID, "Fix the page", []domain.RepositoryContext{
		{RepositoryID: "frontend", Name: "frontend", CloneURL: remote, BaseBranch: "main", WorkBranch: "feature/fix-page"},
	}, domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: 1})
	if err != nil {
		t.Fatal(err)
	}
	return e, store, r
}

func TestLoopWithUncommittedRepositoryChangesWaitsInsteadOfSucceeding(t *testing.T) {
	t.Parallel()
	e, store, r := undeliveredWorkRun(t, "cd frontend && mkdir -p src && echo fixed > src/page.js")
	waitFor(t, store, r.ID, "waiting")
	current, _ := store.Run(r.ID)
	node := current.Nodes["report"]
	if node.Status != "waiting_approval" || node.GateResult == nil || node.GateResult.Summary != undeliveredWorkSummary {
		t.Fatalf("report node = %+v", node)
	}
	if len(node.GateResult.Findings) != 1 || node.GateResult.Findings[0].Title != "frontend" ||
		!strings.Contains(node.GateResult.Findings[0].Evidence, "src/page.js") || strings.Contains(node.GateResult.Findings[0].Evidence, "fix-report.md") {
		t.Fatalf("findings = %+v", node.GateResult.Findings)
	}
	if current.Nodes["implement"].Status != "succeeded" {
		t.Fatalf("implement = %+v", current.Nodes["implement"])
	}

	acceptUndeliveredWork(t, e, store, r.ID, "report")
}

func TestLoopWithPushedRepositoryChangesSucceeds(t *testing.T) {
	t.Parallel()
	_, store, r := undeliveredWorkRun(t, "cd frontend && echo fixed > page.js && git add page.js && git -c user.name=Test -c user.email=test@example.com commit -qm fix && git push -q origin HEAD")
	waitFor(t, store, r.ID, "succeeded")
}

func TestLoopWithUnpushedCommitWaits(t *testing.T) {
	t.Parallel()
	_, store, r := undeliveredWorkRun(t, "cd frontend && echo fixed > page.js && git add page.js && git -c user.name=Test -c user.email=test@example.com commit -qm fix")
	waitFor(t, store, r.ID, "waiting")
	current, _ := store.Run(r.ID)
	if gate := current.Nodes["report"].GateResult; gate == nil || len(gate.Findings) != 1 || !strings.Contains(gate.Findings[0].Evidence, "1 个提交未推送") {
		t.Fatalf("gate = %+v", gate)
	}
}

// acceptUndeliveredWork approves a run parked on uncommitted repository
// changes and waits for it to succeed.
func acceptUndeliveredWork(t *testing.T, e *Engine, s *repo.Store, runID, nodeID string) {
	t.Helper()
	waitFor(t, s, runID, "waiting")
	current, _ := s.Run(runID)
	if gate := current.Nodes[nodeID].GateResult; current.Nodes[nodeID].Status != "waiting_approval" || gate == nil || gate.Summary != undeliveredWorkSummary {
		t.Fatalf("%s did not park on undelivered work: %+v", nodeID, current.Nodes[nodeID])
	}
	if err := e.Approve(runID, nodeID, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, runID, "succeeded")
}
