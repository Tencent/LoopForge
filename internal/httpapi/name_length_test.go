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

// Catalog names are stored in varchar(255) columns. Saving a longer name used
// to pass the storage error back verbatim ("Data too long for column 'name'");
// every catalog write must instead answer a localized 400 before touching the
// database. SQLite does not enforce the width, so these tests fail on the old
// code and pass only with explicit validation.
func TestCatalogWriteRejectsOverlongNames(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "nlp", Key: "NLP", Name: "Name Length"}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	long := strings.Repeat("x", domain.MaxDisplayNameLength+1)

	cases := []struct {
		name string
		path string
		body any
	}{
		{"project", "/api/projects", map[string]any{"id": "nlp-long", "name": long}},
		{"repository", "/api/repositories", map[string]any{"id": "nlp-repo-long", "projectId": "nlp", "name": long, "repoUrl": "https://github.com/acme/repo.git"}},
		{"agent", "/api/agents", map[string]any{"id": "nlp-agent-long", "projectId": "nlp", "name": long, "executorId": "codex"}},
		{"workflow", "/api/workflows", map[string]any{"id": "nlp-wf-long", "projectId": "nlp", "name": long, "status": "draft", "revision": 0, "nodes": []any{}, "edges": []any{}}},
		{"sandbox", "/api/sandboxes", map[string]any{"id": "nlp-sbx-long", "projectId": "nlp", "name": long, "driver": "native"}},
		{"rule", "/api/rules", map[string]any{"id": "nlp-rule-long", "projectId": "nlp", "name": long, "content": "x"}},
		{"skill", "/api/skills", map[string]any{"id": "nlp-skill-long", "projectId": "nlp", "name": long, "description": "x"}},
		{"mcp server", "/api/mcp-servers", map[string]any{"id": "nlp-mcp-long", "projectId": "nlp", "name": long, "url": "https://mcp.example.com/sse"}},
		{"schedule job", "/api/schedule-jobs", map[string]any{"id": "nlp-job-long", "projectId": "nlp", "name": long, "enabled": false, "workflowId": "generic-backend-delivery", "cron": "0 3 * * *"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := requestJSON[map[string]string](t, h, http.MethodPut, tc.path, tc.body, http.StatusBadRequest)
			expected := "名称不能超过 255 个字符"
			if tc.name == "schedule job" {
				expected = "定时任务名称最多 255 个字符"
			}
			if !strings.Contains(body["error"], expected) {
				t.Fatalf("error = %q, want localized name-length message", body["error"])
			}
		})
	}

	// The same entry points still accept a name at the column width.
	if saved := requestJSON[domain.Project](t, h, http.MethodPut, "/api/projects", map[string]any{"id": "nlp-max", "name": strings.Repeat("y", domain.MaxDisplayNameLength)}, http.StatusOK); len([]rune(saved.Name)) != domain.MaxDisplayNameLength {
		t.Fatalf("saved name length = %d", len([]rune(saved.Name)))
	}
	if saved := requestJSON[domain.AgentDefinition](t, h, http.MethodPut, "/api/agents", map[string]any{"id": "nlp-agent-max", "projectId": "nlp", "name": strings.Repeat("y", domain.MaxDisplayNameLength), "executorId": "codex"}, http.StatusOK); len([]rune(saved.Name)) != domain.MaxDisplayNameLength {
		t.Fatalf("saved agent name length = %d", len([]rune(saved.Name)))
	}

	// Ids have the same problem against their varchar(64) columns.
	longID := strings.Repeat("r", domain.MaxResourceIDLength+1)
	idCases := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"repository", http.MethodPut, "/api/repositories", map[string]any{"id": longID, "projectId": "nlp", "repoUrl": "https://github.com/acme/repo.git"}},
		{"rule", http.MethodPut, "/api/rules", map[string]any{"id": longID, "projectId": "nlp", "name": "ok", "content": "x"}},
		{"skill", http.MethodPut, "/api/skills", map[string]any{"id": longID, "projectId": "nlp", "name": "ok", "description": "x"}},
		{"schedule job", http.MethodPut, "/api/schedule-jobs", map[string]any{"id": longID, "projectId": "nlp", "name": "ok", "enabled": false, "workflowId": "generic-backend-delivery", "cron": "0 3 * * *"}},
		{"mcp server", http.MethodPut, "/api/mcp-servers", map[string]any{"id": longID, "projectId": "nlp", "name": "ok", "url": "https://mcp.example.com/sse"}},
		{"sandbox", http.MethodPut, "/api/sandboxes", map[string]any{"id": longID, "projectId": "nlp", "name": "ok", "driver": "native"}},
		{"workflow", http.MethodPut, "/api/workflows", map[string]any{"id": longID, "projectId": "nlp", "name": "ok", "sandboxProfileId": repo.TestNativeSandboxID, "nodes": []any{}}},
	}
	for _, tc := range idCases {
		t.Run(tc.name+" id", func(t *testing.T) {
			body := requestJSON[map[string]string](t, h, tc.method, tc.path, tc.body, http.StatusBadRequest)
			if !strings.Contains(body["error"], "标识不能超过 64 个字符") {
				t.Fatalf("error = %q, want id length message", body["error"])
			}
		})
	}

	// Cloning a LOOP stores the client-chosen id of the new copy, so the clone
	// entry point needs the same check as a direct save.
	requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", map[string]any{"id": "nlp-clone-src", "projectId": "nlp", "name": "clone source", "sandboxProfileId": repo.TestNativeSandboxID, "nodes": []any{}}, http.StatusOK)
	cloneBody := requestJSON[map[string]string](t, h, http.MethodPost, "/api/workflows/nlp-clone-src/clone", map[string]any{"id": longID, "name": "clone", "projectId": "nlp"}, http.StatusBadRequest)
	if !strings.Contains(cloneBody["error"], "标识不能超过 64 个字符") {
		t.Fatalf("clone error = %q, want id length message", cloneBody["error"])
	}
}
