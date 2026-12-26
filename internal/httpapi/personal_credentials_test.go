package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

func TestPersonalCredentialSelfService(t *testing.T) {
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	h, user := workbenchFixture(t)
	handler := &usersHandlers{deps: h.deps}
	wf := domain.WorkflowDefinition{ID: "build", Name: "Build", ProjectID: "workbench", AutoSelectSandbox: true,
		PersonalCredentialEnv: []domain.PersonalCredentialBinding{{Group: "registry", Field: "token", Variable: "REGISTRY_TOKEN"}}}
	if err := h.repo.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	wf, _ = h.repo.Workflow(wf.ID)
	id := strconv.FormatInt(user.ID, 10)
	secret := "sample-test-only-value"
	request := func(method, owner, query string, input any, status int) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(input)
		c, w := workbenchContext(user, method, "/api/users/"+owner+"/personal-credentials"+query, bytes.NewBuffer(body))
		c.Params = gin.Params{{Key: "id", Value: owner}, {Key: "name", Value: "registry"}}
		handler.personalCredentials(c)
		c.Writer.WriteHeaderNow()
		if w.Code != status || strings.Contains(w.Body.String(), secret) || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected response or disclosed value for %s: status %d, expected %d", method, w.Code, status)
		}
		return w
	}
	r := request(http.MethodGet, id, "", nil, 200)
	if !strings.Contains(r.Body.String(), wf.PersonalCredentialScope()) {
		t.Fatal("missing revision from available grants")
	}
	input := repo.PersonalCredentialInput{Name: "registry", Fields: map[string]*string{"token": &secret}, Scopes: []string{"stale"}}
	request(http.MethodPut, id, "", input, 409)
	input.Scopes = []string{wf.PersonalCredentialScope()}
	request(http.MethodPut, id, "", repo.PersonalCredentialInput{Name: "registry", Fields: map[string]*string{"other": &secret}, Scopes: input.Scopes}, 409)
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		request(method, strconv.FormatInt(user.ID+1, 10), "", input, 403)
	}
	saved := request(http.MethodPut, id, "", input, 200)
	var item repo.PersonalCredential
	if err := json.Unmarshal(saved.Body.Bytes(), &item); err != nil || item.Version == "" {
		t.Fatal("missing version")
	}
	request(http.MethodGet, id, "", nil, 200)
	request(http.MethodDelete, id, "/registry?version=stale", nil, 409)
	request(http.MethodDelete, id, "/registry?version="+item.Version, nil, 204)
}

func TestPersonalCredentialRunnerClaim(t *testing.T) {
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	h, user, session := chatSandboxFixture(t)
	runners := &runnersHandlers{deps: h.deps}
	runner := domain.Runner{ID: "build-runner", RunnerVersion: domain.RunnerVersionProjectCredentials}
	wf := domain.WorkflowDefinition{ID: "build", ProjectID: session.ProjectID, Revision: 1,
		PersonalCredentialEnv: []domain.PersonalCredentialBinding{{Group: "registry", Field: "token", Variable: "REGISTRY_TOKEN"}}}
	run := domain.Run{ID: "build-run", Status: "running", WorkflowSnapshot: wf, ExecutionContext: domain.TelemetryContext{
		ProjectID: session.ProjectID, ResponsibleUserID: user.ID, ExecutionRunnerID: runner.ID}}
	if err := h.repo.PutRun(run); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	value := "sample-before-rotation"
	input := repo.PersonalCredentialInput{Name: "registry", Fields: map[string]*string{"token": &value}, Scopes: []string{wf.PersonalCredentialScope()}}
	item, err := h.repo.SavePersonalCredential(ctx, user.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	task := domain.RunnerTask{ID: "build-task", RunID: run.ID, RunnerID: runner.ID, LeaseOwner: runner.ID, Provider: "shell", Status: domain.RunnerTaskRunning,
		PersonalCredentialScope: wf.PersonalCredentialScope(), ProjectCredentialEnv: map[string]string{"REGISTRY_TOKEN": value}}
	if err := h.repo.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	stored, ok := h.repo.RunnerTask(task.ID)
	if !ok || len(stored.ProjectCredentialEnv) != 0 || stored.PersonalCredentialScope != task.PersonalCredentialScope {
		t.Fatal("unexpected queued credentials")
	}
	input.Version = item.Version
	value = "sample-after-rotation"
	rotated, err := h.repo.SavePersonalCredential(ctx, user.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	env, err := runners.runnerTaskProjectCredentialEnv(ctx, stored, runner)
	if err != nil || env["REGISTRY_TOKEN"] != value {
		t.Fatalf("did not resolve current value: %v", err)
	}
	stale := stored
	stale.PersonalCredentialScope = "stale"
	if _, err := runners.runnerTaskProjectCredentialEnv(ctx, stale, runner); err == nil {
		t.Fatal("accepted wrong scope")
	}
	if err := h.repo.DeletePersonalCredential(ctx, user.ID, rotated.Name, rotated.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := runners.runnerTaskProjectCredentialEnv(ctx, stored, runner); err == nil {
		t.Fatal("claimed after revocation")
	}
}
