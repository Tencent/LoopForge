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

// A requirement whose title is only whitespace renders as a blank row and
// cannot be identified once saved. Creating one must fail like an empty title.
func TestIssueWriteRejectsWhitespaceOnlyTitle(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutProject(domain.Project{ID: "blank-title", Name: "Blank", OwnerID: 1}); err != nil {
		t.Fatal(err)
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := New(st, e, tracker.NewService(), "", "")

	for _, body := range []map[string]any{
		{"projectId": "blank-title", "title": "   "},
		{"projectId": "blank-title", "title": "\t\n", "description": "描述不能替代标题"},
		// Invisible format characters render blank too, so they are just as
		// unusable as spaces.
		{"projectId": "blank-title", "title": "\u200b"},
		{"projectId": "blank-title", "title": "\ufeff\u200b\u3000"},
	} {
		requestJSON[map[string]string](t, h, http.MethodPost, "/api/issues", body, http.StatusBadRequest)
	}
	// A zero-width space inside readable text must not be rejected.
	if got := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "blank-title", "title": "版本\u200b说明",
	}, http.StatusOK); got.Title != "版本\u200b说明" {
		t.Fatalf("a title containing a zero-width space must be stored unchanged: %q", got.Title)
	}
	created := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "blank-title", "title": "  带空格的标题  ",
	}, http.StatusOK)
	if created.Title != "  带空格的标题  " {
		t.Fatalf("a non-blank title must be stored unchanged: %q", created.Title)
	}
}
