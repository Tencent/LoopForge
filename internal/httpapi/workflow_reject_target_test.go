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

// Issue #2: saving or publishing a LOOP refuses a failure route that does
// not point at an upstream node.
func TestWorkflowSaveRejectsNonAncestorRejectTo(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	wf := func(rejectTo string) domain.WorkflowDefinition {
		return domain.WorkflowDefinition{
			ID: "reject-chain", Name: "打回校验", ProjectID: "platform", SandboxProfileID: "test-native",
			Nodes: []domain.WorkflowNode{
				{ID: "a", Name: "实现", Type: "script", ScriptLanguage: "shell", Script: "true"},
				{ID: "g", Name: "请确认验收报告", Type: "approval", OnFailure: "reject", RejectTo: rejectTo},
				{ID: "b", Name: "完成验收", Type: "script", ScriptLanguage: "shell", Script: "true"},
				{ID: "x", Name: "不相连", Type: "script", ScriptLanguage: "shell", Script: "true"},
			},
			Edges: []domain.WorkflowEdge{{ID: "e1", Source: "a", Target: "g", When: "success"}, {ID: "e2", Source: "g", Target: "b", When: "success"}},
		}
	}
	for _, target := range []string{"b", "g", "x", "ghost"} {
		got := requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", wf(target), http.StatusBadRequest)
		if !strings.Contains(got["error"], "打回") && !strings.Contains(got["error"], "downstream") {
			t.Fatalf("rejectTo=%s: error=%q", target, got["error"])
		}
	}
	saved := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", wf("a"), http.StatusOK)
	if saved.Nodes[1].RejectTo != "a" {
		t.Fatalf("upstream target was not saved: %+v", saved.Nodes[1])
	}

	// A stored definition that slipped in before the check cannot be published.
	dirty := wf("b")
	dirty.ID = "reject-dirty"
	if err := st.PutWorkflow(dirty); err != nil {
		t.Fatal(err)
	}
	got := requestJSON[map[string]string](t, h, http.MethodPost, "/api/workflows/reject-dirty/publish", nil, http.StatusBadRequest)
	if !strings.Contains(got["error"], "上游") {
		t.Fatalf("publish error=%q", got["error"])
	}
}
