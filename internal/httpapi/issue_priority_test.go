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

// The list, sorting, filters, edit form and tracker write-back only know four
// priorities. An AI draft asked to "改成 P1" used to store "P1", which the edit
// form could not show and then silently reset to medium on the next save.
func TestIssuePriorityIsValidatedAndKeptOnEdit(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutProject(domain.Project{ID: "prio", Name: "Priority", OwnerID: 1}); err != nil {
		t.Fatal(err)
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := New(st, e, tracker.NewService(), "", "")

	created := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "prio", "title": "默认优先级",
	}, http.StatusOK)
	if created.Priority != "medium" {
		t.Fatalf("a requirement without a priority defaults to medium: %q", created.Priority)
	}
	normalized := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "prio", "title": "大小写", "priority": " High ",
	}, http.StatusOK)
	if normalized.Priority != "high" {
		t.Fatalf("priority must be stored in canonical form: %q", normalized.Priority)
	}
	for _, bad := range []string{"P1", "高", "critical"} {
		requestJSON[map[string]any](t, h, http.MethodPost, "/api/issues", map[string]any{
			"projectId": "prio", "title": "非法 " + bad, "priority": bad,
		}, http.StatusBadRequest)
		requestJSON[map[string]any](t, h, http.MethodPut, "/api/issues", map[string]any{
			"id": created.ID, "projectId": "prio", "title": created.Title, "priority": bad,
		}, http.StatusBadRequest)
	}
	if stored, _ := st.Issue(created.ID); stored.Priority != "medium" {
		t.Fatalf("a rejected edit must not change the priority: %q", stored.Priority)
	}

	urgent := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": created.ID, "projectId": "prio", "title": created.Title, "priority": "urgent",
	}, http.StatusOK)
	if urgent.Priority != "urgent" {
		t.Fatalf("priority edit not saved: %q", urgent.Priority)
	}
	kept := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": created.ID, "projectId": "prio", "title": "只改标题",
	}, http.StatusOK)
	if kept.Priority != "urgent" || kept.Title != "只改标题" {
		t.Fatalf("an edit without a priority must keep the stored one: %+v", kept)
	}

	// Records written before validation keep saving when the client echoes
	// the stored value back (or omits it); only a new invalid choice fails.
	legacy := created
	legacy.ID, legacy.Title, legacy.Priority = "issue-legacy-prio", "旧数据", "P2"
	if err := st.PutIssue(legacy); err != nil {
		t.Fatal(err)
	}
	echoed := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": legacy.ID, "projectId": "prio", "title": "旧数据改标题", "priority": "P2",
	}, http.StatusOK)
	omitted := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": legacy.ID, "projectId": "prio", "title": "旧数据再改标题", "priority": "",
	}, http.StatusOK)
	if echoed.Priority != "P2" || omitted.Priority != "P2" {
		t.Fatalf("legacy priority must survive unrelated edits: echoed=%q omitted=%q", echoed.Priority, omitted.Priority)
	}
	requestJSON[map[string]any](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": legacy.ID, "projectId": "prio", "title": legacy.Title, "priority": "P1",
	}, http.StatusBadRequest)
	fixed := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": legacy.ID, "projectId": "prio", "title": legacy.Title, "priority": "low",
	}, http.StatusOK)
	if fixed.Priority != "low" {
		t.Fatalf("a legacy priority can be replaced by a valid one: %q", fixed.Priority)
	}
}

func TestNormalizeIssuePriority(t *testing.T) {
	for raw, want := range map[string]string{"urgent": "urgent", " HIGH": "high", "Medium ": "medium", "low": "low"} {
		if got, ok := domain.NormalizeIssuePriority(raw); !ok || got != want {
			t.Fatalf("NormalizeIssuePriority(%q) = %q, %v", raw, got, ok)
		}
	}
	for _, raw := range []string{"", "P0", "P1", "紧急", "normal"} {
		if _, ok := domain.NormalizeIssuePriority(raw); ok {
			t.Fatalf("NormalizeIssuePriority(%q) must be rejected", raw)
		}
	}
}
