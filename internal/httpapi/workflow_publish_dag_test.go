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

func TestWorkflowPublishRejectsInvalidDAG(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	cases := []struct {
		name      string
		nodeIDs   []string
		edges     []domain.WorkflowEdge
		wantError string
	}{
		{"cycle", []string{"a", "b", "c"}, []domain.WorkflowEdge{{Source: "a", Target: "b"}, {Source: "b", Target: "c"}, {Source: "c", Target: "b"}}, "workflow must be a DAG"},
		{"self-loop", []string{"a"}, []domain.WorkflowEdge{{Source: "a", Target: "a"}}, "workflow must be a DAG"},
		{"disconnected-cycle", []string{"a", "b", "c"}, []domain.WorkflowEdge{{Source: "b", Target: "c"}, {Source: "c", Target: "b"}}, "workflow must be a DAG"},
		{"missing-target", []string{"a"}, []domain.WorkflowEdge{{Source: "a", Target: "missing"}}, "edge references missing node"},
		{"missing-source", []string{"a"}, []domain.WorkflowEdge{{Source: "missing", Target: "a"}}, "edge references missing node"},
		{"duplicate-node", []string{"a", "a"}, nil, "duplicate node a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wf := domain.WorkflowDefinition{
				ID: "publish-" + tc.name, Name: tc.name, Status: "draft",
				ProjectID: "platform", SandboxProfileID: repo.TestNativeSandboxID, Edges: tc.edges,
			}
			for _, id := range tc.nodeIDs {
				wf.Nodes = append(wf.Nodes, domain.WorkflowNode{ID: id, Name: id, Type: "script", Script: "true"})
			}
			// Main validates the graph when the workflow is saved (#1892), so a
			// draft holding an invalid graph cannot be stored at all. Both the
			// draft save and a published save must name the same cause.
			if body := requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", wf, http.StatusBadRequest); !strings.Contains(body["error"], tc.wantError) {
				t.Fatalf("save draft error = %q, want %q", body["error"], tc.wantError)
			}
			asPublished := wf
			asPublished.Status = "published"
			if body := requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", asPublished, http.StatusBadRequest); !strings.Contains(body["error"], tc.wantError) {
				t.Fatalf("save published error = %q, want %q", body["error"], tc.wantError)
			}
			if _, ok := st.Workflow(wf.ID); ok {
				t.Fatalf("a workflow with an invalid graph was stored")
			}
		})
	}
}
