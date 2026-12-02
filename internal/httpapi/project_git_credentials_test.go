package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"agentflow/internal/domain"
)

func TestProjectGitCredentialSettingsAndRunnerScope(t *testing.T) {
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	f := cvBNewHTTPFixture(t)
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	owner := domain.User{ID: 304, LoginName: "project-git-owner"}
	member := domain.User{ID: 305, LoginName: "project-git-member"}
	for _, user := range []domain.User{owner, member} {
		if err := f.s.PutUser(user); err != nil {
			t.Fatal(err)
		}
	}
	project := domain.Project{ID: "project-git-team", Name: "Project", OwnerID: owner.ID, Members: []domain.ProjectMember{{UserID: member.ID, Role: "member"}}}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	const host, token = "code.example.test", "only-a-synthetic-token"
	repository := domain.Repository{ID: "project-git-repo", ProjectID: project.ID, CloneURL: "https://" + host + "/team/repo.git"}
	if err := f.s.PutRepository(repository); err != nil {
		t.Fatal(err)
	}
	path := "/api/projects/" + project.ID + "/git-http-credentials"
	input, _ := json.Marshal(domain.ProjectGitCredentialInput{Host: host, Username: "project-account", Token: token})
	for _, request := range []struct {
		user   domain.User
		method string
		body   string
		status int
	}{
		{member, http.MethodPut, string(input), http.StatusForbidden},
		{owner, http.MethodPut, string(input), http.StatusOK},
		{member, http.MethodGet, "", http.StatusOK},
	} {
		got := doJSONAsUser(t, f.h, request.user, request.method, path, request.body)
		if got.Code != request.status || bytes.Contains(got.Body.Bytes(), []byte(token)) {
			t.Fatalf("%s %s: unexpected status or credential metadata", request.method, request.user.LoginName)
		}
	}
	run := domain.Run{ID: "project-git-run", Status: "running", ExecutionContext: domain.TelemetryContext{ProjectID: project.ID, ResponsibleUserID: member.ID}}
	if err := f.s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	handlers := &runnersHandlers{deps: &deps{repo: f.s}}
	task := domain.RunnerTask{RunID: run.ID, Invocation: &domain.RunnerInvocation{
		GitHTTPUserID: member.ID, Repositories: []domain.RunnerRepository{{RepositoryID: repository.ID, CloneURL: repository.CloneURL}},
	}}
	if got := handlers.runnerTaskGitHTTPCredentials(t.Context(), task)[host]; !got.ProjectShared || got.Token != token {
		t.Fatal("runner's authenticated credential resolution did not receive the project's token")
	}
	task.RunID = ""
	if got := handlers.runnerTaskGitHTTPCredentials(t.Context(), task)[host]; got.Token != "" {
		t.Fatal("runner task without a project scope received a shared token")
	}
}
