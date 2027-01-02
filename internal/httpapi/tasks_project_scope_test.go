package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// Two ordinary projects readable by the same owner plus one private project.
// The user filters to one project when reporting execution task status.
func TestExecutionTaskProjectScope(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	user := domain.User{ID: 77, StaffID: 77, LoginName: "scope-reader"}
	if err := st.PutUser(user); err != nil {
		t.Fatal(err)
	}
	if err := st.PutUser(domain.User{ID: 78, StaffID: 78, LoginName: "scope-other"}); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		project, issue, task string
		owner                int64
	}{
		{"scope-a", "scope-issue-a", "scope-task-a", 77},
		{"scope-b", "scope-issue-b", "scope-task-b", 77},
		{"scope-c", "scope-issue-c", "scope-task-c", 78},
	} {
		if err := st.PutProject(domain.Project{ID: v.project, Name: v.project, OwnerID: v.owner}); err != nil {
			t.Fatal(err)
		}
		if err := st.PutIssue(domain.Issue{ID: v.issue, ProjectID: v.project, Title: v.issue, Status: "todo"}); err != nil {
			t.Fatal(err)
		}
		if err := st.PutTask(domain.Task{ID: v.task, IssueID: v.issue, Status: "queued"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []struct {
		run, project, task string
		userID             int64
	}{
		{"scope-run-a", "scope-a", "scope-task-run-a", 77},
		{"scope-run-b", "scope-b", "scope-task-run-b", 77},
		{"scope-run-c", "scope-c", "scope-task-run-c", 78},
		{"scope-run-orphan", "", "scope-task-orphan", 77},
	} {
		if err := st.PutRun(domain.Run{ID: v.run, Status: "succeeded", ExecutionContext: domain.TelemetryContext{ProjectID: v.project, ResponsibleUserID: v.userID}, Nodes: map[string]*domain.NodeRun{}}); err != nil {
			t.Fatal(err)
		}
		if err := st.PutTask(domain.Task{ID: v.task, RunID: v.run, Status: "completed"}); err != nil {
			t.Fatal(err)
		}
	}
	api := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	h := &assistantHandlers{deps: &deps{repo: st}, api: api}
	assertIDs := func(t *testing.T, raw string, want ...string) {
		t.Helper()
		var rows []domain.Task
		if err := json.Unmarshal([]byte(raw), &rows); err != nil {
			t.Fatalf("decode: %v: %s", err, raw)
		}
		got := []string{}
		for _, row := range rows {
			if strings.HasPrefix(row.ID, "scope-task-") {
				got = append(got, row.ID)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("execution task IDs: got %v want %v", got, want)
		}
	}
	get := func(t *testing.T, path string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req = req.WithContext(context.WithValue(req.Context(), requestUserContextKey{}, domainUserToAuth(user)))
		out := httptest.NewRecorder()
		api.ServeHTTP(out, req)
		if out.Code != 200 {
			t.Fatalf("HTTP %d: %s", out.Code, out.Body.String())
		}
		return out.Body.String()
	}
	t.Run("global visible tasks still include both member projects", func(t *testing.T) {
		assertIDs(t, get(t, "/api/tasks"), "scope-task-a", "scope-task-b", "scope-task-orphan", "scope-task-run-a", "scope-task-run-b")
	})
	t.Run("HTTP selected project", func(t *testing.T) {
		assertIDs(t, get(t, "/api/tasks?projectId=scope-a"), "scope-task-a", "scope-task-run-a")
	})
	t.Run("assistant current project", func(t *testing.T) {
		got, err := h.callAssistantPlatform(context.Background(), user, "scope-a", assistantMCPCall{Server: "agentflow", Tool: "tasks_list"})
		if err != nil {
			t.Fatal(err)
		}
		assertIDs(t, got, "scope-task-a", "scope-task-run-a")
	})

	t.Run("select unreadable project", func(t *testing.T) {
		assertIDs(t, get(t, "/api/tasks?projectId=scope-c"))
	})
	t.Run("select unknown project", func(t *testing.T) {
		assertIDs(t, get(t, "/api/tasks?projectId=missing"))
	})
	t.Run("unrestricted listing still supports project filter", func(t *testing.T) {
		t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
		assertIDs(t, get(t, "/api/tasks?projectId=scope-a"), "scope-task-a", "scope-task-run-a")
		assertIDs(t, get(t, "/api/tasks"), "scope-task-a", "scope-task-b", "scope-task-c", "scope-task-orphan", "scope-task-run-a", "scope-task-run-b", "scope-task-run-c")
	})
}
