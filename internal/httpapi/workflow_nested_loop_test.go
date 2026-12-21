package httpapi

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestWorkflowSaveRejectsForeignPrivateNestedLOOP(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	if err := st.PutProject(domain.Project{ID: "nested-other", Name: "Other"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutWorkflow(domain.WorkflowDefinition{
		ID: "nested-private-child", Name: "Private child", ProjectID: "nested-other",
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "approve", Name: "Approve", Type: "approval", MaxAttempts: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{
		ID: "nested-parent", Name: "Parent", Status: "draft", ProjectID: "platform",
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "child", Name: "Child", Type: "sop", SOPWorkflowID: "nested-private-child", MaxAttempts: 1}},
	}
	body := requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", wf, http.StatusBadRequest)
	if !strings.Contains(body["error"], "私有 LOOP") {
		t.Fatalf("save error = %q", body["error"])
	}
	if _, ok := st.Workflow(wf.ID); ok {
		t.Fatal("rejected workflow was saved")
	}
	if err := st.PutWorkflow(domain.WorkflowDefinition{
		ID: "nested-shared-middle", Name: "Shared middle", ProjectID: "platform", Shared: true,
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "grandchild", Name: "Grandchild", Type: "sop", SOPWorkflowID: "nested-private-child", MaxAttempts: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	recursive := wf
	recursive.ID = "nested-parent-recursive"
	recursive.Nodes = []domain.WorkflowNode{{ID: "middle", Name: "Middle", Type: "sop", SOPWorkflowID: "nested-shared-middle", MaxAttempts: 1}}
	body = requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", recursive, http.StatusBadRequest)
	if !strings.Contains(body["error"], "私有 LOOP") {
		t.Fatalf("recursive save error = %q", body["error"])
	}
}
