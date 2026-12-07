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

// Saving a LOOP used to validate routing rules but never the graph shape, so
// an edge pointing at a node that does not exist was stored and published and
// only failed when someone ran the LOOP.
func TestWorkflowSaveRejectsDanglingEdge(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	wf := domain.WorkflowDefinition{
		ID: "dangling-edge", Name: "悬空边校验", ProjectID: "platform", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{
			{ID: "a", Name: "实现", Type: "script", ScriptLanguage: "shell", Script: "true"},
			{ID: "b", Name: "验收", Type: "script", ScriptLanguage: "shell", Script: "true"},
		},
		Edges: []domain.WorkflowEdge{{ID: "e1", Source: "a", Target: "b", When: "success"}},
	}
	for name, edge := range map[string]domain.WorkflowEdge{
		"missing source": {ID: "bad", Source: "no", Target: "b", When: "success"},
		"missing target": {ID: "bad", Source: "a", Target: "nope", When: "success"},
		"missing both":   {ID: "bad", Source: "no", Target: "nope", When: "success"},
		"no id":          {Source: "no", Target: "b", When: "success"},
	} {
		broken := wf
		broken.Edges = append(append([]domain.WorkflowEdge(nil), wf.Edges...), edge)
		got := requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", broken, http.StatusBadRequest)
		if !strings.Contains(got["error"], "edge references missing node") {
			t.Fatalf("%s: error=%q", name, got["error"])
		}
	}
	saved := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", wf, http.StatusOK)
	if len(saved.Edges) != 1 {
		t.Fatalf("valid LOOP not saved: %+v", saved.Edges)
	}
}
