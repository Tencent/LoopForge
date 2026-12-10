package httpapi

import (
	"net/http"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// Moving a requirement with the editor's 项目 field must not leave two
// requirements with the same <project key>-<number> in the target project,
// and the move is recorded in the operation log.
func TestIssueEditMoveToAnotherProjectRenumbersAndLogs(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	for _, project := range []domain.Project{{ID: "pa", Name: "A", Key: "PA"}, {ID: "pb", Name: "B", Key: "PB"}} {
		if err := st.PutProject(project); err != nil {
			t.Fatal(err)
		}
	}
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	create := func(projectID, title string) domain.Issue {
		return requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{"projectId": projectID, "title": title}, http.StatusOK)
	}
	create("pa", "a1")
	moving := create("pa", "a2")
	create("pb", "b1")
	resident := create("pb", "b2")
	if moving.Number != 2 || resident.Number != 2 {
		t.Fatalf("setup numbers: %d %d", moving.Number, resident.Number)
	}

	// The editor sends the whole form back, including the stored number.
	moved := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": moving.ID, "projectId": "pb", "title": moving.Title, "number": moving.Number,
	}, http.StatusOK)
	if moved.ProjectID != "pb" || moved.Number != 3 {
		t.Fatalf("moved requirement must become PB-3, got %s-%d", moved.ProjectID, moved.Number)
	}
	last := moved.Operations[len(moved.Operations)-1]
	if last.Action != "update" || len(last.Changes) != 1 || last.Changes[0].Field != "项目" || last.Changes[0].Before != "pa" || last.Changes[0].After != "pb" {
		t.Fatalf("move not logged: %+v", moved.Operations)
	}
	if stored, _ := st.Issue(resident.ID); stored.Number != 2 {
		t.Fatalf("resident requirement changed: %+v", stored)
	}

	edited := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": moving.ID, "title": "a2 renamed",
	}, http.StatusOK)
	if edited.Number != 3 || edited.ProjectID != "pb" {
		t.Fatalf("edit inside the project changed the key: %s-%d", edited.ProjectID, edited.Number)
	}
}
