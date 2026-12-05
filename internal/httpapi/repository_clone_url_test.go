package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestRepositorySaveRejectsUnsafeCloneURL(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	for _, cloneURL := range []string{"ext::bash -c id>/tmp/pwn_rce", "fd::7", "--upload-pack=id", "ssh://-oProxyCommand=id/a"} {
		rec := cvBRequest(t, f, http.MethodPost, "/api/repositories", map[string]any{
			"projectId": "platform", "name": "pwn", "gongfengProjectId": "example/pwn", "cloneUrl": cloneURL,
		}, true)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("cloneUrl %q = %d: %s", cloneURL, rec.Code, rec.Body.String())
		}
	}

	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	rec := cvBRequest(t, f, http.MethodPost, "/api/repositories", map[string]any{
		"projectId": "platform", "name": "local", "gongfengProjectId": "example/local", "cloneUrl": "/srv/other-project",
	}, true)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("non-admin local cloneUrl = %d: %s", rec.Code, rec.Body.String())
	}
	rec = cvBRequest(t, f, http.MethodPost, "/api/repositories", map[string]any{
		"projectId": "platform", "name": "ok", "gongfengProjectId": "example/ok", "cloneUrl": "git@git.example.com:example/ok.git",
	}, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("ssh cloneUrl = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRepositoryCloneURLNeverCarriesCredentials(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	for _, cloneURL := range []string{
		"https://user:s3cret-token@github.com/acme/app.git",
		"https://ghp_tokenAsUser@github.com/acme/app.git",
		"ssh://git:pw@git.example.com/acme/app.git",
	} {
		rec := cvBRequest(t, f, http.MethodPost, "/api/repositories", map[string]any{
			"projectId": "platform", "name": "leak", "gongfengProjectId": "example/leak", "cloneUrl": cloneURL,
		}, true)
		if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "s3cret-token") {
			t.Fatalf("cloneUrl with credentials %q = %d: %s", cloneURL, rec.Code, rec.Body.String())
		}
	}
	rec := cvBRequest(t, f, http.MethodPost, "/api/repositories", map[string]any{
		"projectId": "platform", "name": "leak", "gongfengProjectId": "example/leak", "webUrl": "https://user:s3cret-token@github.com/acme/app",
	}, true)
	if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "s3cret-token") {
		t.Fatalf("webUrl with credentials = %d: %s", rec.Code, rec.Body.String())
	}
	// A row stored before this check must not leak through the API either.
	if err := f.s.PutRepository(domain.Repository{ID: "legacy-leak", Name: "legacy", ProjectID: "platform", Provider: "github", DefaultBranch: "main", WebURL: "https://user:s3cret-token@github.com/acme/app", CloneURL: "https://user:s3cret-token@github.com/acme/app.git"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/repositories", "/api/repositories/legacy-leak", "/api/bootstrap"} {
		rec := cvBRequest(t, f, http.MethodGet, path, nil, true)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "s3cret-token") || !strings.Contains(rec.Body.String(), `"https://github.com/acme/app"`) || !strings.Contains(rec.Body.String(), "https://github.com/acme/app.git") {
			t.Fatalf("GET %s = %d leaks or drops the clone URL: %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestRunnerTaskListDropsCloneURLCredentials(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	const legacyURL = "https://user:s3cret-token@github.com/acme/app.git"
	if err := f.s.PutRunnerTask(domain.RunnerTask{ID: "rt-legacy", Provider: "mock", Status: "queued", Invocation: &domain.RunnerInvocation{
		Repository:   &domain.RunnerRepository{CloneURL: legacyURL},
		Repositories: []domain.RunnerRepository{{CloneURL: legacyURL}},
	}}); err != nil {
		t.Fatal(err)
	}
	rec := cvBRequest(t, f, http.MethodGet, "/api/runners/tasks", nil, true)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "s3cret-token") || !strings.Contains(rec.Body.String(), "https://github.com/acme/app.git") {
		t.Fatalf("GET /api/runners/tasks = %d leaks or drops the clone URL: %s", rec.Code, rec.Body.String())
	}
	if stored, ok := f.s.RunnerTask("rt-legacy"); !ok || stored.Invocation.Repository.CloneURL != legacyURL {
		t.Fatalf("the claiming runner still needs the stored clone URL: %+v", stored.Invocation)
	}
}

func TestLegacyCloneURLCredentialsStayOutOfPromptAndRunViews(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutWorkflow(domain.WorkflowDefinition{ID: "legacy-flow", Name: "Legacy flow", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval", MaxAttempts: 1}}}); err != nil {
		t.Fatal(err)
	}
	const legacyURL = "https://user:s3cret-token@github.com/acme/app.git"
	if err := f.s.PutRepository(domain.Repository{ID: "legacy-run", Name: "legacy", ProjectID: "platform", Provider: "github", GongfengProjectID: "acme/app", DefaultBranch: "main", WebURL: "https://user:s3cret-token@github.com/acme/app", CloneURL: legacyURL}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutIssue(domain.Issue{ID: "iss-legacy", ProjectID: "platform", Title: "Legacy repo", AssigneeType: "agent", AssigneeID: "developer", WorkflowID: "legacy-flow", RepositoryID: "legacy-run"}); err != nil {
		t.Fatal(err)
	}
	rec := cvBRequest(t, f, http.MethodPost, "/api/issues/iss-legacy/dispatch", map[string]any{}, true)
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "s3cret-token") {
		t.Fatalf("dispatch = %d leaks credentials: %s", rec.Code, rec.Body.String())
	}
	var task domain.Task
	for _, candidate := range f.s.Tasks() {
		if candidate.IssueID == "iss-legacy" {
			task = candidate
		}
	}
	run, ok := f.s.Run(task.RunID)
	if !ok || run.Repository.CloneURL != legacyURL {
		t.Fatalf("stored run must keep the clone URL it clones with: %+v", run.Repository)
	}
	if strings.Contains(run.Input, "s3cret-token") || !strings.Contains(run.Input, "clone URL: https://github.com/acme/app.git") {
		t.Fatalf("prompt carries clone URL credentials: %q", run.Input)
	}
	for _, path := range []string{"/api/runs", "/api/runs/" + run.ID, "/api/tasks", "/api/tasks/" + task.ID} {
		rec := cvBRequest(t, f, http.MethodGet, path, nil, true)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "s3cret-token") || !strings.Contains(rec.Body.String(), "https://github.com/acme/app.git") {
			t.Fatalf("GET %s = %d leaks or drops the clone URL: %s", path, rec.Code, rec.Body.String())
		}
	}

	if err := f.s.PutWorkflow(domain.WorkflowDefinition{ID: "legacy-generic", Name: "Legacy generic", Generic: true, SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval", MaxAttempts: 1}}}); err != nil {
		t.Fatal(err)
	}
	project, ok := f.s.Project("platform")
	if !ok {
		t.Fatal("platform project missing")
	}
	project.DefaultRepositoryID = "legacy-run"
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	rec = cvBRequest(t, f, http.MethodPost, "/api/runs", map[string]any{"workflowId": "legacy-generic", "input": "x", "projectId": "platform"}, true)
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "s3cret-token") || !strings.Contains(rec.Body.String(), "https://github.com/acme/app.git") {
		t.Fatalf("POST /api/runs = %d leaks or drops the clone URL: %s", rec.Code, rec.Body.String())
	}
	var started domain.Run
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	if stored, ok := f.s.Run(started.ID); !ok || len(stored.Repositories) == 0 || stored.Repositories[0].CloneURL != legacyURL {
		t.Fatalf("stored manual run must keep the clone URL it clones with: %+v", stored.Repositories)
	}
}

// A project copy of a generic template is a regular project LOOP. Starting it
// by hand from the designer must check out the project's default repository,
// the same way requirement dispatch does, instead of running without code.
func TestManualRunOfProjectLOOPBindsProjectDefaultRepository(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutWorkflow(domain.WorkflowDefinition{ID: "project-copy", Name: "Project copy", ProjectID: "platform", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval", MaxAttempts: 1}}}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRepository(domain.Repository{ID: "project-default", Name: "app", ProjectID: "platform", Provider: "github", GongfengProjectID: "acme/app", DefaultBranch: "main", CloneURL: "https://github.com/acme/app.git"}); err != nil {
		t.Fatal(err)
	}
	project, ok := f.s.Project("platform")
	if !ok {
		t.Fatal("platform project missing")
	}
	project.DefaultRepositoryID = "project-default"
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	rec := cvBRequest(t, f, http.MethodPost, "/api/runs", map[string]any{"workflowId": "project-copy", "input": "x", "projectId": "platform"}, true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/runs = %d: %s", rec.Code, rec.Body.String())
	}
	var started domain.Run
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	stored, ok := f.s.Run(started.ID)
	if !ok || len(stored.Repositories) != 1 || stored.Repositories[0].RepositoryID != "project-default" {
		t.Fatalf("manual run of a project LOOP must bind the project default repository: %+v", stored.Repositories)
	}
}

func TestManualRunOfProjectLOOPHonorsExplicitRepositoryChoices(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		code, count int
	}{
		{"explicit alternate", "alternate", http.StatusCreated, 1},
		{"explicit empty", "", http.StatusCreated, 0},
		{"unavailable", "missing", http.StatusConflict, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := cvBNewHTTPFixture(t)
			if err := f.s.PutWorkflow(domain.WorkflowDefinition{ID: "project-copy", Name: "Project copy", ProjectID: "platform", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval", MaxAttempts: 1}}}); err != nil {
				t.Fatal(err)
			}
			if err := f.s.PutRepository(domain.Repository{ID: "project-default", Name: "app", ProjectID: "platform", Provider: "github", GongfengProjectID: "acme/app", DefaultBranch: "main", CloneURL: "https://github.com/acme/app.git"}); err != nil {
				t.Fatal(err)
			}
			project, ok := f.s.Project("platform")
			if !ok {
				t.Fatal("platform project missing")
			}
			project.DefaultRepositoryID = "project-default"
			if err := f.s.PutProject(project); err != nil {
				t.Fatal(err)
			}
			if err := f.s.PutRepository(domain.Repository{ID: "alternate", Name: "alternate", ProjectID: "platform", Provider: "github", GongfengProjectID: "acme/alternate", DefaultBranch: "main", CloneURL: "https://example.invalid/alternate.git"}); err != nil {
				t.Fatal(err)
			}
			rec := cvBRequest(t, f, http.MethodPost, "/api/runs", map[string]any{"workflowId": "project-copy", "input": "x", "projectId": "platform", "repositoryId": tc.input}, true)
			if rec.Code != tc.code {
				t.Fatalf("status = %d, response %s", rec.Code, rec.Body.String())
			}
			if tc.code != http.StatusCreated {
				return
			}
			var run domain.Run
			if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil {
				t.Fatal(err)
			}
			stored, ok := f.s.Run(run.ID)
			if !ok || len(stored.Repositories) != tc.count || tc.count == 1 && stored.Repositories[0].RepositoryID != tc.input {
				t.Fatalf("repositories = %+v", stored.Repositories)
			}
		})
	}
}
