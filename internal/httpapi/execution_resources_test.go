package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/opensandbox"
)

// Exercise the same project, cookie, enrollment, session and task-claim
// boundaries as a real user. Only the provider's lifecycle API is simulated.
func TestExecutionResourcesAttachment(t *testing.T) {
	const resources = "/api/runners/resources?projectId=allowed"
	const attachment = "/api/runners/opensandbox/attachment"
	var paused atomic.Bool
	var calls atomic.Int32
	key := strings.Repeat("k", 32)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.URL.RequestURI() != "/v1/sandboxes/existing-a" || r.Header.Get("OPEN-SANDBOX-API-KEY") != key {
			t.Errorf("unexpected provider call: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(403)
			return
		}
		state := "Running"
		if paused.Load() {
			state = "Paused"
		}
		fmt.Fprintf(w, `{"id":"existing-a","status":{"state":%q},"metadata":{"loopforge-attach":"test-a"},"expiresAt":null}`, state)
	}))
	previous := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = previous; srv.Close() })
	for k, v := range map[string]string{"ENDPOINT": srv.URL + "/v1", "API_KEY": key, "RUNNER_SERVER": "https://lf.invalid", "POOL": "test-a", "SIZE": "", "IMAGE": "", "ATTACHED_IDS": "existing-a"} {
		t.Setenv("AGENTFLOW_OPENSANDBOX_"+k, v)
	}
	t.Setenv("AGENTFLOW_CLOUD_RUNNER_LABEL", "pool=external")
	t.Setenv("AGENTFLOW_CLOUD_RUNNER_PROJECTS", "allowed")
	t.Setenv("AGENTFLOW_LOCAL_EXECUTION", "false")
	f := cvBNewHTTPFixture(t)
	t.Setenv("AGENTFLOW_PLATFORM_ADMINS", f.user.LoginName)
	if err := f.s.PutProject(domain.Project{ID: "allowed", Key: "EXT", Name: "Allowed", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	f.e.ConfigureCloudRunnerPool(engine.CloudRunnerPool{Label: "pool=external", Projects: []string{"allowed"}, Required: true})
	if err := f.s.PutUser(domain.User{LoginName: "readonly-test"}); err != nil {
		t.Fatal(err)
	}
	outsider := f
	var ok bool
	outsider.user, ok = f.s.UserByLoginName("readonly-test")
	if !ok {
		t.Fatal("fixture user missing")
	}
	check := func(rec *httptest.ResponseRecorder, code int) {
		t.Helper()
		if rec.Code != code || strings.Contains(rec.Body.String(), key) {
			t.Fatalf("unexpected HTTP status %d (want %d) or leaked provider credential", rec.Code, code)
		}
	}
	body := map[string]any{"projectId": "allowed", "sandboxId": "existing-a"}
	t.Setenv("AGENTFLOW_PREVIEW_LOCAL_LOGIN", "1")
	t.Setenv("AGENTFLOW_LOCAL_LOGIN_USER", f.user.LoginName)
	check(cvBRequest(t, f, "POST", attachment, body, false), 403)
	t.Setenv("AGENTFLOW_PREVIEW_LOCAL_LOGIN", "")
	req := authedRequest(t, httptest.NewRequest("POST", attachment, strings.NewReader("{}")), f.user)
	req.Header.Set("Authorization", "Bearer unsupported")
	blocked := httptest.NewRecorder()
	f.h.ServeHTTP(blocked, req)
	if blocked.Code != 401 && blocked.Code != 403 {
		t.Fatalf("bearer enrollment status %d", blocked.Code)
	}
	check(cvBRequest(t, outsider, "GET", resources, nil, true), 403)
	check(cvBRequest(t, outsider, "POST", attachment, body, true), 403)
	check(cvBRequest(t, f, "POST", attachment, map[string]string{"projectId": "allowed", "sandboxId": "not-listed"}, true), 403)
	if calls.Load() != 0 {
		t.Fatal("unauthorized egress")
	}
	rec := cvBRequest(t, f, "GET", resources, nil, true)
	check(rec, 200)
	if rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Body.String(), `"attachmentConfigured":true`) || !strings.Contains(rec.Body.String(), `"canAttach":true`) {
		t.Fatal("resource policy not advertised")
	}
	rec = cvBRequest(t, f, "POST", attachment, body, true)
	check(rec, 200)
	if rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), `"ticket"`) {
		t.Fatal("preflight leaked a ticket")
	}
	body["issueTicket"] = true
	paused.Store(true)
	check(cvBRequest(t, f, "POST", attachment, body, true), 409)
	paused.Store(false)
	rec = cvBRequest(t, f, "POST", attachment, body, true)
	check(rec, 200)
	var a opensandbox.Attachment
	if json.Unmarshal(rec.Body.Bytes(), &a) != nil || a.Ticket == "" || a.TicketExpiresAt == nil || a.Ownership != "external" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("ticket omitted or cacheable")
	}
	runnerCall := func(path, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/runners/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if path == "register" {
			req.Header.Set("X-Bootstrap-Token", token)
		} else {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		return rec
	}
	registration := fmt.Sprintf(`{"os":"linux","nativeSandboxAvailable":true,"version":%q,"maxConcurrency":32,"labels":["untrusted"]}`, domain.RunnerVersionCodeBuddyEnterprise)
	paused.Store(true)
	check(runnerCall("register", a.Ticket, registration), 503)
	paused.Store(false)
	registered := runnerCall("register", a.Ticket, registration)
	check(registered, 200)
	var session struct {
		RunnerID string `json:"runnerId"`
		Token    string `json:"sessionToken"`
	}
	if json.Unmarshal(registered.Body.Bytes(), &session) != nil || session.RunnerID != a.RunnerID || session.Token == "" {
		t.Fatal("session missing")
	}
	check(runnerCall("register", a.Ticket, registration), 409)
	check(cvBRequest(t, f, "POST", attachment, body, true), 409)
	if runner, ok := f.s.Runner(a.RunnerID); !ok || runner.MaxConcurrency != 1 || !hasRunnerLabel(runner, "pool=external") {
		t.Fatal("client overrode pool policy")
	}
	rec = cvBRequest(t, f, "GET", resources, nil, true)
	check(rec, 200)
	if !strings.Contains(rec.Body.String(), `"ownership":"external"`) || strings.Contains(rec.Body.String(), session.Token) {
		t.Fatal("missing or unsafe resource entry")
	}
	if id, err := f.e.ConversationCloudRunner("allowed"); err != nil || id != a.RunnerID {
		t.Fatalf("cannot assign runner: %v", err)
	}
	if id, _ := f.e.ConversationCloudRunner("platform"); id != "" {
		t.Fatal("other project assigned runner")
	}
	const claim = `{"capacity":1,"availableRuntimes":["terminal"],"noWait":true}`
	queue := func(id, project string) {
		url := "https://example.invalid/" + id + ".git"
		if err := f.s.PutRepository(domain.Repository{ID: id, ProjectID: project, Name: id, CloneURL: url}); err != nil {
			t.Fatal(err)
		}
		if err := f.s.PutRunnerTask(domain.RunnerTask{ID: id, RunnerID: a.RunnerID, Provider: "terminal", Action: domain.RunnerTaskActionAlignBaseline, Status: domain.RunnerTaskQueued, MaxAttempts: 1, Invocation: &domain.RunnerInvocation{Repositories: []domain.RunnerRepository{{RepositoryID: id, CloneURL: url}}}}); err != nil {
			t.Fatal(err)
		}
	}
	queue("blocked", "platform")
	check(runnerCall("tasks/claim", session.Token, claim), 204)
	paused.Store(true)
	// Workspace traffic uses the control socket, not runner_tasks.
	for _, req := range []domain.RunnerWorkspaceRequest{
		{Operation: domain.RunnerWorkspaceOperationPrepare},
		{Operation: domain.RunnerWorkspaceOperationTerminal, Terminal: &domain.WorkspaceTerminalRequest{Operation: "open"}},
		{Operation: domain.RunnerWorkspaceOperationConversationCLI, Conversation: json.RawMessage(`{"operation":"start"}`)},
	} {
		resp, sent, err := (&runnerControlHub{}).send(t.Context(), &runnerControlConn{runnerID: a.RunnerID}, req)
		if err != nil || sent || resp.Status != 503 {
			t.Fatal("socket delivered to paused sandbox")
		}
	}
	queue("paused", "allowed")
	check(runnerCall("tasks/claim", session.Token, claim), 204)
	check(runnerCall("heartbeat", session.Token, registration), 503)
	paused.Store(false)
	queue("accepted", "allowed")
	rec = runnerCall("tasks/claim", session.Token, claim)
	check(rec, 200)
	if !strings.Contains(rec.Body.String(), "accepted") {
		t.Fatal("wrong claim")
	}
	check(runnerCall("heartbeat", session.Token, registration), 200)
	t.Setenv("AGENTFLOW_OPENSANDBOX_ATTACHED_IDS", "existing-a@v2")
	check(runnerCall("heartbeat", session.Token, registration), 401)
}
