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
			// #1892 validates the graph on save on main; this PR must keep
			// doing it, so the same graph is refused at save time and nothing
			// is stored. Publish still checks the graph itself for drafts
			// that were stored before that check existed.
			if saved := requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", wf, http.StatusBadRequest); !strings.Contains(saved["error"], tc.wantError) {
				t.Fatalf("save draft error = %q, want %q", saved["error"], tc.wantError)
			}
			if _, ok := st.Workflow(wf.ID); ok {
				t.Fatalf("a workflow with an invalid graph was stored")
			}
			// A draft stored before the save check existed must still be
			// refused when it is published.
			if err := st.PutWorkflow(wf); err != nil {
				t.Fatal(err)
			}
			draft := wf
			draft.Revision, draft.Version = 1, 1
			path := "/api/workflows/" + draft.ID
			body := requestJSON[map[string]string](t, h, http.MethodPost, path+"/publish", nil, http.StatusBadRequest)
			if !strings.Contains(body["error"], tc.wantError) {
				t.Fatalf("publish error = %q, want %q", body["error"], tc.wantError)
			}
			asPublished := draft
			asPublished.Status = "published"
			body = requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", asPublished, http.StatusBadRequest)
			if !strings.Contains(body["error"], tc.wantError) {
				t.Fatalf("save published error = %q, want %q", body["error"], tc.wantError)
			}
			stored := requestEmptyJSON[domain.WorkflowDefinition](t, h, http.MethodGet, path, http.StatusOK)
			if stored.Status != "draft" || stored.Revision != stored.Version || stored.PublishedRevision != 0 {
				t.Fatalf("rejected publish changed draft metadata: status=%q revision=%d version=%d published=%d", stored.Status, stored.Revision, stored.Version, stored.PublishedRevision)
			}
		})
	}
}
