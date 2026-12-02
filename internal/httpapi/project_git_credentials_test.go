package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestProjectGitCredentialSettingsAndRunnerScope(t *testing.T) {
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	f := cvBNewHTTPFixture(t)
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	owner := domain.User{ID: 304, LoginName: "project-git-owner"}
	member := domain.User{ID: 305, LoginName: "project-git-member"}
	viewer := domain.User{ID: 306, LoginName: "project-git-viewer"}
	for _, user := range []domain.User{owner, member, viewer} {
		if err := f.s.PutUser(user); err != nil {
			t.Fatal(err)
		}
	}
	project := domain.Project{
		ID: "project-git-team", Name: "Project", OwnerID: owner.ID,
		Members: []domain.ProjectMember{{UserID: member.ID, Role: "member"}, {UserID: viewer.ID, Role: "viewer"}},
	}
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
	var saved domain.ProjectGitCredential
	for _, request := range []struct {
		user   domain.User
		method string
		body   string
		status int
	}{
		{member, http.MethodPut, string(input), http.StatusForbidden},
		{owner, http.MethodPut, "{", http.StatusBadRequest},
		{owner, http.MethodPut, string(input), http.StatusOK},
		{member, http.MethodGet, "", http.StatusOK},
		{viewer, http.MethodGet, "", http.StatusForbidden},
	} {
		got := doJSONAsUser(t, f.h, request.user, request.method, path, request.body)
		if got.Code != request.status || bytes.Contains(got.Body.Bytes(), []byte(token)) {
			t.Fatalf("%s %s: unexpected status %d or credential metadata", request.method, request.user.LoginName, got.Code)
		}
		if request.method == http.MethodPut && request.status == http.StatusOK {
			if err := json.Unmarshal(got.Body.Bytes(), &saved); err != nil || saved.ID == "" {
				t.Fatal("save did not return the credential ID")
			}
		}
	}
	t.Run("unavailable key prevents writes", func(t *testing.T) {
		t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", "")
		got := doJSONAsUser(t, f.h, owner, http.MethodPut, path, string(input))
		if got.Code != http.StatusServiceUnavailable || bytes.Contains(got.Body.Bytes(), []byte(token)) {
			t.Fatalf("wrong response without a credential key: %d", got.Code)
		}
	})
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

	task.Action = domain.RunnerTaskActionAlignBaseline
	single := task.Invocation.Repositories[0]
	task.Invocation.Repositories = nil
	task.Invocation.Repository = &single
	if got := handlers.runnerTaskGitHTTPCredentials(t.Context(), task)[host]; !got.ProjectShared || got.Token != token {
		t.Fatal("baseline alignment did not resolve the registered repository's shared credential")
	}
	single.CloneURL = "https://" + host + "/different/repo.git"
	if got := handlers.runnerTaskGitHTTPCredentials(t.Context(), task)[host]; got.Token != "" {
		t.Fatal("baseline alignment resolved a shared credential for a mismatched repository")
	}

	session := &AgentToolSession{
		Token: "project-git-test-session", User: member, UserID: member.ID, ProjectID: project.ID,
		RuntimeMode: domain.AssistantModeWorkspace,
	}
	assistant := &assistantHandlers{deps: &deps{repo: f.s}}
	_, workspace := assistant.bindWorkspaceGit(t.Context(), session, runtime.CommandSpec{}, runtime.RunCredentials{})
	if workspace.GitHTTPHosts[host] != domain.GitPlatformOther || len(workspace.GitHTTPCredentials) != 0 {
		t.Fatal("workspace launch must advertise the endpoint without embedding its token")
	}
	gateway := &agentToolGateway{deps: &deps{repo: f.s}}
	ask := func(caller string) gitCredentialResult {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"protocol": "https", "host": host, "caller": caller})
		return gateway.gitCredential(withAgentToolToken(t.Context(), session.Token), session, raw)
	}
	if got := ask("git"); got.Password != token || got.Username != saved.Username {
		t.Fatal("Git credential helper could not resolve the authorized project credential")
	}
	for _, caller := range []string{"gh", "glab", ""} {
		if got := ask(caller); got.Password != "" {
			t.Fatal("another caller received a project credential reserved for Git")
		}
	}
	if rendered := redactAssistantSecrets("token "+token, member); bytes.Contains([]byte(rendered), []byte(token)) {
		t.Fatal("workspace output exposed the issued project token")
	}
	target := path + "/" + saved.ID
	for _, request := range []struct {
		user   domain.User
		status int
	}{
		{member, http.StatusForbidden},
		{owner, http.StatusNoContent},
		{owner, http.StatusNotFound},
	} {
		got := doJSONAsUser(t, f.h, request.user, http.MethodDelete, target, "")
		if got.Code != request.status || bytes.Contains(got.Body.Bytes(), []byte(token)) {
			t.Fatalf("DELETE %s: unexpected status %d or credential metadata", request.user.LoginName, got.Code)
		}
	}
	if got := ask("git"); got.Password != "" {
		t.Fatal("an existing session still resolved a deleted project credential")
	}

}
