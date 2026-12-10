package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"net/http"
	"strings"
	"testing"
)

// Names longer than the shared varchar(255) columns must be rejected by the
// API with a localised limit message, never by a raw MySQL 1406 error.
func TestCatalogNameLengthValidation(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutProject(mapProjectForNameTest(f, "nm-cat")); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutWorkflow(domain.WorkflowDefinition{ID: "nm-wf", Name: "Name limits LOOP", ProjectID: "nm-cat", SandboxProfileID: repo.TestNativeSandboxID}); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("名", catalogNameMaxRunes+1)
	cases := []struct {
		name string
		path string
		body map[string]any
	}{
		{"project", "/api/projects", map[string]any{"id": "nm-project", "key": "NM", "name": long, "ownerId": f.user.ID}},
		{"agent", "/api/agents", map[string]any{"id": "nm-agent", "name": long, "projectId": "nm-cat", "executorId": "codebuddy"}},
		{"rule", "/api/rules", map[string]any{"id": "nm-rule", "name": long, "projectId": "nm-cat"}},
		{"skill", "/api/skills", map[string]any{"id": "nm-skill", "name": long, "projectId": "nm-cat"}},
		{"sandbox", "/api/sandboxes", map[string]any{"id": "nm-box", "name": long, "projectId": "nm-cat", "driver": "native"}},
		{"repository", "/api/repositories", map[string]any{"id": "nm-repo", "name": long, "projectId": "nm-cat", "repoUrl": "https://git.example.com/a/b"}},
		{"workflow", "/api/workflows", map[string]any{"id": "nm-flow", "name": long, "projectId": "nm-cat", "sandboxProfileId": "e2e-native"}},
		{"schedule job", "/api/schedule-jobs", map[string]any{"id": "nm-job", "name": long, "projectId": "nm-cat", "workflowId": "nm-wf", "cron": "0 0 * * *"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := cvBRequest(t, f, http.MethodPut, tc.path, tc.body, true)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s: status = %d, want 400 (body %s)", tc.name, rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if strings.Contains(body, "Data too long") {
				t.Fatalf("%s: raw database error leaked: %s", tc.name, body)
			}
			if !strings.Contains(body, "255") {
				t.Fatalf("%s: message does not state the limit: %s", tc.name, body)
			}
		})
	}

	// The project key shares a narrower column.
	recKey := cvBRequest(t, f, http.MethodPost, "/api/projects", map[string]any{"id": "nm-key", "key": strings.Repeat("K", projectKeyMaxRunes+1), "name": "Key probe", "ownerId": f.user.ID}, true)
	if recKey.Code != http.StatusBadRequest || strings.Contains(recKey.Body.String(), "Data too long") || !strings.Contains(recKey.Body.String(), "64") {
		t.Fatalf("project key: %d %s", recKey.Code, recKey.Body.String())
	}

	// Exactly the limit still saves.
	boundary := strings.Repeat("名", catalogNameMaxRunes)
	rec := cvBRequest(t, f, http.MethodPut, "/api/agents", map[string]any{
		"id": "nm-agent-boundary", "name": boundary, "projectId": "nm-cat", "executorId": "codebuddy",
	}, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("255-character name rejected: %d %s", rec.Code, rec.Body.String())
	}
}

func mapProjectForNameTest(f cvBHTTPFixture, id string) domain.Project {
	return domain.Project{ID: id, Key: "NM", Name: "Name limits", OwnerID: f.user.ID}
}
