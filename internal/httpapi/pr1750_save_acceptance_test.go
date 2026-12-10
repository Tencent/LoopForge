package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/auth"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// pr1750GraphCases exercises the save-time graph check this PR adds (DAG on
// save, #1892 on main) against a real httpapi handler and a real store, with
// one LOOP that also carries other fields, so sibling saves and updates of an
// existing LOOP are covered as well as new drafts.
func TestPR1750SaveGraphChecks(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutUser(domain.User{LoginName: "pr1750-owner", ChineseName: "owner"}); err != nil {
		t.Fatal(err)
	}
	owner, _ := st.UserByLoginName("pr1750-owner")
	if err := st.PutProject(domain.Project{ID: "pr1750", Name: "PR1750", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	h := New(st, engine.New(st, runtime.NewManager(t.TempDir())), tracker.NewService(), "", "")

	loop := func(id string, nodes []domain.WorkflowNode, edges []domain.WorkflowEdge) domain.WorkflowDefinition {
		return domain.WorkflowDefinition{ID: id, Name: id, ProjectID: "pr1750", SandboxProfileID: repo.TestNativeSandboxID, Nodes: nodes, Edges: edges}
	}
	build := domain.WorkflowNode{ID: "build", Name: "构建", Type: "script", Script: "true"}
	gate := domain.WorkflowNode{ID: "gate", Name: "产品验收", Type: "approval", TaskPrompt: "检查", RejectTo: "build"}

	saved := requestJSONAuthed[domain.WorkflowDefinition](t, h, owner, http.MethodPut, "/api/workflows",
		loop("pr1750-ok", []domain.WorkflowNode{build, gate}, []domain.WorkflowEdge{{Source: "build", Target: "gate"}}), http.StatusOK)
	if len(saved.Nodes) != 2 {
		t.Fatalf("saved nodes = %d", len(saved.Nodes))
	}
	// Main normalizes stored approvers in the repository layer
	// (repo.normalizeWorkflowDefinition). PR #1750's new save-time graph check
	// must not bypass that path.
	if err := st.PutUser(domain.User{LoginName: "pr1750-approver", ChineseName: "approver"}); err != nil {
		t.Fatal(err)
	}
	approver, _ := st.UserByLoginName("pr1750-approver")
	gateWithApprover := gate
	gateWithApprover.Approvers = &domain.NodeApprovers{UserIDs: []int64{approver.ID, approver.ID}}
	savedGate := requestJSONAuthed[domain.WorkflowDefinition](t, h, owner, http.MethodPut, "/api/workflows",
		loop("pr1750-approvers", []domain.WorkflowNode{build, gateWithApprover}, []domain.WorkflowEdge{{Source: "build", Target: "gate"}}), http.StatusOK)
	if got := savedGate.Nodes[1].Approvers; got == nil || len(got.UserIDs) != 1 {
		t.Fatalf("stored approvers were not normalized: %+v", got)
	}

	bad := []struct {
		name  string
		nodes []domain.WorkflowNode
		edges []domain.WorkflowEdge
		want  string
	}{
		{"cycle", []domain.WorkflowNode{build, gate}, []domain.WorkflowEdge{{Source: "build", Target: "gate"}, {Source: "gate", Target: "build"}}, "DAG"},
		{"dangling", []domain.WorkflowNode{build}, []domain.WorkflowEdge{{Source: "build", Target: "ghost"}}, "missing node"},
		{"duplicate", []domain.WorkflowNode{build, build}, nil, "duplicate"},
		{"self-loop", []domain.WorkflowNode{build}, []domain.WorkflowEdge{{Source: "build", Target: "build"}}, "DAG"},
	}
	for _, tc := range bad {
		t.Run("new-"+tc.name, func(t *testing.T) {
			body := requestJSONAuthed[map[string]string](t, h, owner, http.MethodPut, "/api/workflows",
				loop("pr1750-bad-"+tc.name, tc.nodes, tc.edges), http.StatusBadRequest)
			if !strings.Contains(body["error"], tc.want) {
				t.Fatalf("error = %q", body["error"])
			}
			if _, ok := st.Workflow("pr1750-bad-" + tc.name); ok {
				t.Fatalf("invalid graph was stored")
			}
		})
	}

	// Updating an existing LOOP with a bad graph is refused and the stored
	// version keeps its previous graph.
	update := loop("pr1750-ok", []domain.WorkflowNode{build, gate}, []domain.WorkflowEdge{{Source: "build", Target: "gate"}, {Source: "gate", Target: "build"}})
	update.Revision = saved.Revision
	requestJSONAuthed[map[string]string](t, h, owner, http.MethodPut, "/api/workflows", update, http.StatusBadRequest)
	stored, _ := st.Workflow("pr1750-ok")
	if len(stored.Edges) != 1 {
		t.Fatalf("rejected update changed stored edges: %+v", stored.Edges)
	}

	// A bad graph sent as raw JSON (as the browser editor does) is refused too.
	raw, _ := json.Marshal(loop("pr1750-raw", []domain.WorkflowNode{{ID: "a", Name: "A", Type: "script", Script: "true"}, {ID: "b", Name: "B", Type: "script", Script: "true"}}, []domain.WorkflowEdge{{Source: "a", Target: "b"}, {Source: "b", Target: "a"}}))
	req := httptest.NewRequest(http.MethodPut, "/api/workflows", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+req.Host)
	token, err := auth.NewClientFromEnv().SignUser(&auth.User{ID: owner.ID, LoginName: owner.LoginName, AuthTime: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "DAG") || !strings.Contains(rec.Body.String(), "workflow must be a DAG") {
		t.Fatalf("raw save: %d %s", rec.Code, rec.Body.String())
	}
}
