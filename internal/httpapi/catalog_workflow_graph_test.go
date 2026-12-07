package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// A LOOP whose edges form a cycle, or point at a missing node, can never run:
// preparation rejects it. Draft saves keep tolerating it while the canvas is
// mid-edit (#1892); publishing, saving as published and restoring a stored
// revision must refuse the graph so the author never meets it at run time.
func TestWorkflowDraftSavesKeepUnrunnableGraphsUntilPublished(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutProject(domain.Project{ID: "cvb-graph", Key: "CGR", Name: "Graph", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutSandbox(domain.SandboxProfile{ID: "cvb-graph-box", Name: "Box", ProjectID: "cvb-graph", Driver: "bwrap"}); err != nil {
		t.Fatal(err)
	}
	node := func(id string) map[string]any {
		return map[string]any{"id": id, "name": id, "type": "script", "scriptLanguage": "shell", "script": "echo " + id, "maxAttempts": 1, "position": map[string]int{"x": 100, "y": 100}}
	}
	flow := func(id string, nodes []any, edges []any) map[string]any {
		return map[string]any{"id": id, "name": id, "projectId": "cvb-graph", "sandboxProfileId": "cvb-graph-box", "revision": 0, "nodes": nodes, "edges": edges}
	}
	// The same graph without the back edge saves fine.
	ok := flow("cvb-graph-ok", []any{node("a"), node("b")}, []any{map[string]any{"id": "e0", "source": "a", "target": "b", "when": "success"}})
	if rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", ok, true); rec.Code != http.StatusOK {
		t.Fatalf("acyclic workflow save = %d: %s", rec.Code, rec.Body.String())
	}
	bad := []struct {
		name string
		body map[string]any
		want string
	}{
		{"cycle", flow("cvb-graph-cycle", []any{node("a"), node("b")}, []any{
			map[string]any{"id": "e0", "source": "a", "target": "b", "when": "success"},
			map[string]any{"id": "e1", "source": "b", "target": "a", "when": "success"},
		}), "workflow must be a DAG"},
		{"self loop", flow("cvb-graph-self", []any{node("a")}, []any{map[string]any{"id": "e0", "source": "a", "target": "a", "when": "success"}}), "workflow must be a DAG"},
		{"edge to missing node", flow("cvb-graph-missing", []any{node("a")}, []any{map[string]any{"id": "e0", "source": "a", "target": "ghost", "when": "success"}}), "edge references missing node"},
	}
	for _, tc := range bad {
		// A draft save may hold a transiently broken graph while the author
		// is still editing the canvas.
		if rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", tc.body, true); rec.Code != http.StatusOK {
			t.Errorf("%s draft save = %d %s, want 200", tc.name, rec.Code, rec.Body.String())
		}
		// Saving the same graph as published must refuse it: every run and
		// requirement dispatch would fail at preparation.
		published := tc.body
		published["status"] = "published"
		rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", published, true)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s published save = %d %s, want 400 containing %q", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
	}

	if rec := cvBRequest(t, f, http.MethodPost, "/api/workflows/cvb-graph-ok/clone", map[string]any{"id": "cvb-graph-copy", "name": "Copy", "projectId": "cvb-graph"}, true); rec.Code != http.StatusCreated {
		t.Fatalf("clone = %d: %s", rec.Code, rec.Body.String())
	}
	// Publishing never validated the graph. Seed the cyclic LOOP straight into
	// the store, as an older build allowed, then save it back to a runnable
	// graph so the cyclic state lands in a revision.
	legacy, _ := f.s.Workflow("cvb-graph-copy")
	legacy.Edges = []domain.WorkflowEdge{
		{ID: "e0", Source: "a", Target: "b", When: "success"},
		{ID: "e1", Source: "b", Target: "a", When: "success"},
	}
	legacy.Description = "legacy cyclic snapshot"
	if err := f.s.PutWorkflow(legacy); err != nil {
		t.Fatalf("seed cyclic state: %v", err)
	}
	cyclic, _ := f.s.Workflow("cvb-graph-copy")
	if len(cyclic.Edges) != 2 {
		t.Fatalf("seed stored %d edges", len(cyclic.Edges))
	}
	cyclic.Edges = []domain.WorkflowEdge{{ID: "e0", Source: "a", Target: "b", When: "success"}}
	cyclic.Description = "runnable again"
	if err := f.s.PutWorkflow(cyclic); err != nil {
		t.Fatalf("clear cyclic state: %v", err)
	}
	var cyclicRevision domain.DefinitionRevision
	found := false
	for _, revision := range requestJSONAuthed[[]domain.DefinitionRevision](t, f.h, f.user, http.MethodGet, "/api/workflows/cvb-graph-copy/revisions", nil, http.StatusOK) {
		var snapshot domain.WorkflowDefinition
		if json.Unmarshal(revision.Payload, &snapshot) == nil && len(snapshot.Edges) == 2 {
			cyclicRevision, found = revision, true
			break
		}
	}
	if !found {
		t.Fatal("the cyclic state was not captured in a revision")
	}
	current, _ := f.s.Workflow("cvb-graph-copy")
	if rec := cvBRequest(t, f, http.MethodPost, "/api/workflows/cvb-graph-copy/revisions/"+cyclicRevision.ID+"/restore", nil, true); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "workflow must be a DAG") {
		t.Errorf("restore of a cyclic revision = %d: %s", rec.Code, rec.Body.String())
	}
	if after, _ := f.s.Workflow("cvb-graph-copy"); after.Revision != current.Revision {
		t.Errorf("rejected restore changed the workflow (revision %d -> %d)", current.Revision, after.Revision)
	}
}

// Revisions saved within the same instant still list the newest first: list
// order decides which snapshot the editor and restore offer by default.
func TestRevisionsOrderNewestFirstWithinTheSameInstant(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	descriptions := []string{"first", "second", "third", "fourth", "fifth"}
	for i, description := range descriptions {
		saved, _ := store.Workflow("cvb-order")
		saved.ID, saved.Name, saved.ProjectID, saved.SandboxProfileID, saved.Status = "cvb-order", "Order", "cvb-order-project", repo.TestNativeSandboxID, "draft"
		saved.Description = description
		if err := store.PutWorkflow(saved); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}
	revisions := store.Revisions("workflow", "cvb-order")
	if len(revisions) != len(descriptions)-1 {
		t.Fatalf("revisions = %d, want %d", len(revisions), len(descriptions)-1)
	}
	for i := 1; i < len(revisions); i++ {
		if revisions[i].CreatedAt.After(revisions[i-1].CreatedAt) {
			t.Fatalf("revision %d is newer than the one listed before it", i)
		}
	}
}

// A cyclic LOOP stored before the save-time check (old data, or a copy made by
// an older build) must not be published or copied: both would keep handing out
// a graph whose every run fails at preparation.
func TestWorkflowPublishAndCloneRejectStoredGraphThatCannotRun(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutProject(domain.Project{ID: "cvb-pub", Key: "CPU", Name: "Pub", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutSandbox(domain.SandboxProfile{ID: "cvb-pub-box", Name: "Box", ProjectID: "cvb-pub", Driver: "bwrap"}); err != nil {
		t.Fatal(err)
	}
	node := func(id string) map[string]any {
		return map[string]any{"id": id, "name": id, "type": "script", "scriptLanguage": "shell", "script": "echo " + id, "maxAttempts": 1, "position": map[string]int{"x": 100, "y": 100}}
	}
	flow := func(id string, edges []any) map[string]any {
		return map[string]any{"id": id, "name": id, "projectId": "cvb-pub", "sandboxProfileId": "cvb-pub-box", "revision": 0,
			"nodes": []any{node("a"), node("b")}, "edges": edges}
	}
	cycle := []any{
		map[string]any{"id": "e0", "source": "a", "target": "b", "when": "success"},
		map[string]any{"id": "e1", "source": "b", "target": "a", "when": "success"},
	}
	if rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", flow("cvb-pub-cycle", cycle), true); rec.Code != http.StatusOK {
		t.Fatalf("cyclic draft save = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	// Seed the cyclic states straight into the store, as an older build allowed.
	seed := func(id string, edges []domain.WorkflowEdge) {
		t.Helper()
		v, _ := f.s.Workflow(id)
		v.ID, v.Name, v.ProjectID, v.SandboxProfileID, v.Status = id, id, "cvb-pub", "cvb-pub-box", "draft"
		v.Nodes = []domain.WorkflowNode{
			{ID: "a", Name: "a", Type: "script", ScriptLanguage: "shell", Script: "echo a", MaxAttempts: 1},
			{ID: "b", Name: "b", Type: "script", ScriptLanguage: "shell", Script: "echo b", MaxAttempts: 1},
		}
		v.Edges = edges
		if err := f.s.PutWorkflow(v); err != nil {
			t.Fatalf("seed %s: %v", id, err)
		}
	}
	seed("cvb-pub-cycle", []domain.WorkflowEdge{
		{ID: "e0", Source: "a", Target: "b", When: "success"},
		{ID: "e1", Source: "b", Target: "a", When: "success"},
	})
	seed("cvb-pub-ok", []domain.WorkflowEdge{{ID: "e0", Source: "a", Target: "b", When: "success"}})

	before, _ := f.s.Workflow("cvb-pub-cycle")
	rec := cvBRequest(t, f, http.MethodPost, "/api/workflows/cvb-pub-cycle/publish", nil, true)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "workflow must be a DAG") {
		t.Errorf("publish cyclic = %d: %s, want 400 containing \"workflow must be a DAG\"", rec.Code, rec.Body.String())
	}
	if after, _ := f.s.Workflow("cvb-pub-cycle"); after.Status != before.Status || after.PublishedRevision != before.PublishedRevision || after.Revision != before.Revision {
		t.Errorf("rejected publish changed the workflow: %+v -> %+v", before.Status, after.Status)
	}

	rec = cvBRequest(t, f, http.MethodPost, "/api/workflows/cvb-pub-cycle/clone", map[string]any{"id": "cvb-pub-cycle-copy", "name": "Copy", "projectId": "cvb-pub"}, true)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "workflow must be a DAG") {
		t.Errorf("clone cyclic = %d: %s, want 400 containing \"workflow must be a DAG\"", rec.Code, rec.Body.String())
	}
	if _, stored := f.s.Workflow("cvb-pub-cycle-copy"); stored {
		t.Error("clone stored a copy of the cyclic workflow")
	}

	// An acyclic LOOP still saves, publishes and clones.
	if rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", flow("cvb-pub-plain", []any{map[string]any{"id": "e0", "source": "a", "target": "b", "when": "success"}}), true); rec.Code != http.StatusOK {
		t.Fatalf("acyclic save = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := cvBRequest(t, f, http.MethodPost, "/api/workflows/cvb-pub-ok/publish", nil, true); rec.Code != http.StatusOK {
		t.Errorf("publish acyclic = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := cvBRequest(t, f, http.MethodPost, "/api/workflows/cvb-pub-ok/clone", map[string]any{"id": "cvb-pub-ok-copy", "name": "Copy", "projectId": "cvb-pub"}, true); rec.Code != http.StatusCreated {
		t.Errorf("clone acyclic = %d: %s", rec.Code, rec.Body.String())
	}
}
