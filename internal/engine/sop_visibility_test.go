package engine

import (
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestPrivateNestedLOOPRejectedAcrossProjects(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	for _, project := range []domain.Project{{ID: "sop-proj-a", Name: "A"}, {ID: "sop-proj-b", Name: "B"}} {
		if err := st.PutProject(project); err != nil {
			t.Fatal(err)
		}
	}
	child := domain.WorkflowDefinition{
		ID: "sop-private-child", Name: "Private child", ProjectID: "sop-proj-b",
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "approve", Name: "Approve", Type: "approval", MaxAttempts: 1}},
	}
	parent := domain.WorkflowDefinition{
		ID: "sop-parent-a", Name: "Parent A", ProjectID: "sop-proj-a",
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "child", Name: "Child", Type: "sop", SOPWorkflowID: child.ID, MaxAttempts: 1}},
	}
	for _, wf := range []domain.WorkflowDefinition{child, parent} {
		if err := st.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	e := New(st, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("test", "test", time.Second, false)
	exec := domain.TelemetryContext{ProjectID: "sop-proj-a", ResponsibleUserID: 1}
	if _, err := e.PreflightSOPDefinition(t.Context(), parent, nil, exec); err == nil || !strings.Contains(err.Error(), "私有 LOOP") {
		t.Fatalf("preflight admitted a foreign private nested LOOP: %v", err)
	}
	if _, err := e.StartWithRepositories(t.Context(), parent.ID, "", nil, exec); err == nil || !strings.Contains(err.Error(), "私有 LOOP") {
		t.Fatalf("start admitted a foreign private nested LOOP: %v", err)
	}
	// Fixed-sandbox templates such as welcome-workflow stay runnable from
	// another project when the caller is authorized; only nested LOOP nodes are
	// confined by the graph visibility check above.
	if _, err := e.PreflightSOPDefinition(t.Context(), child, nil, exec); err != nil && strings.Contains(err.Error(), "私有 LOOP") {
		t.Fatalf("direct fixed-sandbox preflight unexpectedly blocked: %v", err)
	}
	if runs := st.Runs(); len(runs) != 0 {
		t.Fatalf("rejected runs were created: %d", len(runs))
	}
	legacy := domain.WorkflowDefinition{
		ID: "sop-legacy-child", Name: "Legacy child", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "approve", Name: "Approve", Type: "approval", MaxAttempts: 1}},
	}
	if err := st.PutWorkflow(legacy); err != nil {
		t.Fatal(err)
	}
	parentWithLegacy := parent
	parentWithLegacy.ID = "sop-parent-legacy"
	parentWithLegacy.Nodes = []domain.WorkflowNode{{ID: "child", Name: "Child", Type: "sop", SOPWorkflowID: legacy.ID, MaxAttempts: 1}}
	if _, err := e.PreflightSOPDefinition(t.Context(), parentWithLegacy, nil, exec); err == nil || !strings.Contains(err.Error(), "私有 LOOP") {
		t.Fatalf("preflight treated an empty-project child as globally visible: %v", err)
	}
}
