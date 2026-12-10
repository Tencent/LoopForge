package httpapi

import (
	"net/http"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// Two edits that each read the project before the other saved cannot pass
// their own check and leave a cycle: the save validates against the stored rows.
func TestInterleavedIssueEditsCannotStoreACycle(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "dep-cycle", Name: "Dep cycle", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	create := func(title string) domain.Issue {
		return requestJSON[domain.Issue](t, f.h, http.MethodPut, "/api/issues", map[string]any{"projectId": project.ID, "title": title}, http.StatusOK)
	}
	a, b := create("A"), create("B")
	// Both editors read the project before either saves.
	stale := f.s.ProjectIssues(project.ID)
	bEdit := b
	bEdit.DependsOn = []string{a.ID}
	if err := domain.ValidateIssueRelations(bEdit, stale, locale.Chinese); err != nil {
		t.Fatalf("B against the stale snapshot: %v", err)
	}
	aEdit := a
	aEdit.DependsOn = []string{b.ID}
	if err := domain.ValidateIssueRelations(aEdit, stale, locale.Chinese); err != nil {
		t.Fatalf("A against the stale snapshot: %v", err)
	}
	requestJSON[domain.Issue](t, f.h, http.MethodPut, "/api/issues", map[string]any{"id": b.ID, "dependsOn": []string{a.ID}}, http.StatusOK)
	cycle := requestJSON[map[string]string](t, f.h, http.MethodPut, "/api/issues", map[string]any{"id": a.ID, "dependsOn": []string{b.ID}}, http.StatusBadRequest)
	if cycle["error"] == "" {
		t.Fatalf("A → B after B → A: %v", cycle)
	}
	stored, _ := f.s.Issue(a.ID)
	if len(stored.DependsOn) != 0 {
		t.Fatalf("a cycle was stored: %+v", stored.DependsOn)
	}
	// An edit that clears the link saves normally.
	requestJSON[domain.Issue](t, f.h, http.MethodPut, "/api/issues", map[string]any{"id": b.ID, "dependsOn": []string{}}, http.StatusOK)
}
