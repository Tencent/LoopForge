package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// A LOOP whose edges form a cycle, or point at a missing node, can never run:
// preparation rejects it. Saving it used to succeed (and publishing too), so
// the author only learned at the first run, and every requirement bound to the
// LOOP failed its dispatch. Saving and restoring must refuse the graph.
func TestWorkflowSaveRejectsGraphThatCannotRun(t *testing.T) {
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
		rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", tc.body, true)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s save = %d %s, want 400 containing %q", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
		if _, stored := f.s.Workflow(tc.body["id"].(string)); stored {
			t.Errorf("%s workflow was stored despite the rejection", tc.name)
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

// Saving refuses a cyclic graph, but the store can still hold one written by
// an older build (or by a clone). Publishing it used to succeed and every run
// then failed at preparation; cloning it copied the cycle to a new LOOP.
func TestWorkflowPublishAndCloneRejectStoredGraphThatCannotRun(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutProject(domain.Project{ID: "cvb-legacy", Key: "CLG", Name: "Legacy", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutSandbox(domain.SandboxProfile{ID: "cvb-legacy-box", Name: "Box", ProjectID: "cvb-legacy", Driver: "bwrap"}); err != nil {
		t.Fatal(err)
	}
	node := func(id string) domain.WorkflowNode {
		return domain.WorkflowNode{ID: id, Name: id, Type: "script", ScriptLanguage: "shell", Script: "echo " + id, MaxAttempts: 1, Position: domain.Position{X: 100, Y: 100}}
	}
	legacy := domain.WorkflowDefinition{
		ID: "cvb-legacy-cycle", Name: "Legacy", ProjectID: "cvb-legacy", SandboxProfileID: "cvb-legacy-box",
		Nodes: []domain.WorkflowNode{node("a"), node("b")},
		Edges: []domain.WorkflowEdge{
			{ID: "e0", Source: "a", Target: "b", When: "success"},
			{ID: "e1", Source: "b", Target: "a", When: "success"},
		},
	}
	if err := f.s.PutWorkflow(legacy); err != nil {
		t.Fatalf("seed legacy cyclic workflow: %v", err)
	}
	rec := cvBRequest(t, f, http.MethodPost, "/api/workflows/cvb-legacy-cycle/publish", nil, true)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "workflow must be a DAG") {
		t.Errorf("publish of a stored cyclic workflow = %d: %s", rec.Code, rec.Body.String())
	}
	if after, _ := f.s.Workflow("cvb-legacy-cycle"); after.Status == "published" {
		t.Errorf("rejected publish still published the workflow (status %q)", after.Status)
	}
	rec = cvBRequest(t, f, http.MethodPost, "/api/workflows/cvb-legacy-cycle/clone", map[string]any{"id": "cvb-legacy-copy", "name": "Copy", "projectId": "cvb-legacy"}, true)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "workflow must be a DAG") {
		t.Errorf("clone of a stored cyclic workflow = %d: %s", rec.Code, rec.Body.String())
	}
	if _, stored := f.s.Workflow("cvb-legacy-copy"); stored {
		t.Error("rejected clone still stored the copy")
	}
	// A runnable stored graph still publishes and clones.
	current, _ := f.s.Workflow("cvb-legacy-cycle")
	current.Edges = []domain.WorkflowEdge{{ID: "e0", Source: "a", Target: "b", When: "success"}}
	if err := f.s.PutWorkflow(current); err != nil {
		t.Fatal(err)
	}
	if rec := cvBRequest(t, f, http.MethodPost, "/api/workflows/cvb-legacy-cycle/publish", nil, true); rec.Code != http.StatusOK {
		t.Errorf("publish of a runnable workflow = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := cvBRequest(t, f, http.MethodPost, "/api/workflows/cvb-legacy-cycle/clone", map[string]any{"id": "cvb-legacy-copy", "name": "Copy", "projectId": "cvb-legacy"}, true); rec.Code != http.StatusCreated {
		t.Errorf("clone of a runnable workflow = %d: %s", rec.Code, rec.Body.String())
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

// Revision ids concatenate an unpadded version and revision
// ("workflow-<id>-<version>-<revision>-<nanos>"), so a string comparison puts
// revision 9 after 10. When two saves share an instant, order by the numbers.
func TestRevisionsTieBreakComparesNumericVersionAndRevision(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	// Two snapshots written in the same millisecond (MySQL datetime(3), batch
	// imports), with revisions 9 and 10. Their ids differ only by the nanos,
	// so the id comparison decides, and as strings "…-9-…" > "…-10-…".
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	rows := []struct {
		revision int
		nanos    int64
	}{{9, 100}, {10, 50}}
	for _, row := range rows {
		stored := domain.DefinitionRevision{
			ID:        fmt.Sprintf("workflow-cvb-tie-1-%d-%d", row.revision, 1796000000000000000+row.nanos),
			Kind:      "workflow",
			EntityID:  "cvb-tie",
			Version:   1,
			Revision:  row.revision,
			Name:      "Tie",
			Payload:   json.RawMessage(`{}`),
			CreatedAt: now,
		}
		raw, _ := json.Marshal(stored)
		if err := store.DB.Table("definition_revisions").Create(map[string]any{
			"id": stored.ID, "kind": stored.Kind, "entity_id": stored.EntityID, "version": stored.Version,
			"revision": stored.Revision, "name": stored.Name, "payload": string(raw), "created_at": now,
		}).Error; err != nil {
			t.Fatalf("insert revision %d: %v", row.revision, err)
		}
	}
	var got []int
	for _, revision := range store.Revisions("workflow", "cvb-tie") {
		got = append(got, revision.Revision)
	}
	if len(got) != 2 || got[0] != 10 || got[1] != 9 {
		t.Fatalf("revision order = %v, want newest first [10 9]", got)
	}
}
