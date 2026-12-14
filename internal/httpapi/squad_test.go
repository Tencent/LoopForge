package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

type squadClient struct {
	t        *testing.T
	store    *repo.Store
	api      http.Handler
	sessions map[string]*http.Cookie
	members  map[string]int64
	view     squadView
}

func newSquadClient(t *testing.T) *squadClient {
	t.Helper()
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := engine.New(st, runtime.NewManager(t.TempDir()))
	h := New(st, e, nil, "", "")
	e.SelectSOPSandbox = func(context.Context, engine.SOPSandboxSelection) string { return repo.TestNativeSandboxID }
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := e.Drain(ctx); err != nil {
			t.Error(err)
		}
	})
	cl := &squadClient{t: t, store: st, api: h, sessions: map[string]*http.Cookie{}, members: map[string]int64{}}
	for _, login := range []string{"admin", "owner", "writer", "reader", "stranger"} {
		r := httptest.NewRequest("POST", "http://localhost/api/auth/register", strings.NewReader(`{"login":"`+login+`","password":"localExample1"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || len(w.Result().Cookies()) != 1 {
			t.Fatalf("register %s: %d", login, w.Code)
		}
		cl.sessions[login] = w.Result().Cookies()[0]
		user, _ := st.UserByLoginName(login)
		cl.members[login] = user.ID
	}
	p := domain.Project{ID: "squad-p", Name: "Squad project", OwnerID: cl.members["owner"], Members: []domain.ProjectMember{{UserID: cl.members["writer"], Role: "member"}, {UserID: cl.members["reader"], Role: "viewer"}}}
	if err := st.PutProject(p); err != nil {
		t.Fatal(err)
	}
	if err := st.PutIssue(domain.Issue{ID: "squad-i", Title: "Import orders", Description: "Use the specified currency", ProjectID: p.ID, Kind: "issue", SkipDefaultRepository: true}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []domain.AgentDefinition{
		{ID: "author", Name: "Author", Prompt: "write a draft", ProjectID: p.ID, ExecutorID: "mock"},
		{ID: "expert", Name: "Expert", Prompt: "check a draft", ProjectID: "platform", Shared: true, ExecutorID: "mock"},
		{ID: "private", Name: "Private", Prompt: "not visible", ProjectID: "elsewhere", ExecutorID: "mock"},
	} {
		if err := st.PutAgent(a); err != nil {
			t.Fatal(err)
		}
	}
	cl.call("owner", "", nil, 200)
	return cl
}

func (cl *squadClient) call(login, query string, cmd map[string]any, want int) string {
	cl.t.Helper()
	method := "GET"
	if cmd != nil {
		method = "POST"
		if _, ok := cmd["revision"]; !ok {
			cmd["revision"] = cl.view.Revision
		}
	}
	data, _ := json.Marshal(cmd)
	r := httptest.NewRequest(method, "http://localhost/api/issues/squad-i/squad"+query, bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://localhost")
	r.AddCookie(cl.sessions[login])
	w := httptest.NewRecorder()
	cl.api.ServeHTTP(w, r)
	if w.Code != want {
		cl.t.Fatalf("%s %s %v -> %d want %d: %.600s", login, method, cmd, w.Code, want, w.Body.String())
	}
	if w.Code == 200 && !strings.Contains(w.Body.String(), `"unchanged":true`) {
		var v squadView
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || v.Squad == nil {
			cl.t.Fatalf("response %v %.600s", err, w.Body.String())
		}
		cl.view = v
	}
	return w.Body.String()
}

func TestSquadHTTPPermissionsHandoffAndPolling(t *testing.T) {
	c := newSquadClient(t)
	c.call("stranger", "?since=0", nil, 403)
	c.call("reader", "", nil, 200)
	if c.view.CanWrite || len(c.view.People) != 2 || len(c.view.Tasks) != 0 {
		t.Fatalf("viewer got %+v", c.view)
	}
	if got := c.call("reader", "?since=0", nil, 200); !strings.Contains(got, `"unchanged":true`) || strings.Contains(got, "messages") {
		t.Fatalf("idle result %s", got)
	}
	c.call("reader", "", map[string]any{"action": "team"}, 403)
	c.call("owner", "", map[string]any{"action": "team", "userIds": []int64{c.members["reader"]}}, 400)
	c.call("owner", "", map[string]any{"action": "team", "agentIds": []string{"private"}}, 400)
	got := c.call("owner", "", map[string]any{"action": "team", "agentIds": []string{"author", "expert"}}, 200)
	if strings.Contains(got, "not visible") || strings.Contains(got, "write a draft") || strings.Contains(got, `"id":"private"`) || strings.Contains(got, "apiKey") {
		t.Fatal("private role details or credentials in directory")
	}
	c.call("writer", "", map[string]any{"action": "message", "text": "not joined"}, 403)
	c.call("owner", "", map[string]any{"action": "team", "agentIds": []string{"author", "expert"}, "userIds": []int64{c.members["writer"]}}, 200)
	c.call("owner", "", map[string]any{"action": "task", "title": "API", "userId": c.members["owner"]}, 200)
	first := c.view.Tasks[0].ID
	c.call("writer", "", map[string]any{"action": "task", "title": "Review", "agentId": "expert", "dependsOn": []string{"another-issue"}}, 400)
	c.call("writer", "", map[string]any{"action": "task", "title": "Review", "agentId": "expert", "dependsOn": []string{first}}, 200)
	second := c.view.Tasks[1].ID
	if c.view.Tasks[1].Status != "blocked" {
		t.Fatal("dependency did not block")
	}
	c.call("owner", "", map[string]any{"action": "start", "taskId": second}, 400)
	c.call("owner", "", map[string]any{"action": "takeover", "taskId": second}, 400)
	c.call("writer", "", map[string]any{"action": "submit", "taskId": first, "text": "stolen"}, 400)
	c.call("owner", "", map[string]any{"action": "submit", "taskId": first, "text": "draft"}, 200)
	c.call("writer", "", map[string]any{"action": "reject", "taskId": first, "text": "add examples"}, 200)
	c.call("writer", "", map[string]any{"action": "takeover", "taskId": first, "text": "I'll finish"}, 200)
	c.call("writer", "", map[string]any{"action": "submit", "taskId": first, "text": "examples added"}, 200)
	c.call("reader", "", map[string]any{"action": "approve", "taskId": first}, 403)
	c.call("owner", "", map[string]any{"action": "approve", "taskId": first}, 200)
	if c.view.Tasks[0].Status != "done" || c.view.Tasks[1].Status != "ready" {
		t.Fatalf("handoff: %+v", c.view.Tasks)
	}
	c.call("owner", "", map[string]any{"action": "assign", "taskId": second, "userId": c.members["writer"]}, 200)
	c.call("owner", "", map[string]any{"action": "message", "text": "stale", "revision": 1}, 409)
	r := c.view.Revision
	c.call("writer", "", map[string]any{"action": "message", "text": "visible", "taskId": second}, 200)
	if got := c.call("reader", fmt.Sprintf("?since=%d", r), nil, 200); !strings.Contains(got, "visible") || strings.Contains(got, "stale") {
		t.Fatalf("history mismatch %.400s", got)
	}
	p, _ := c.store.Project("squad-p")
	p.Members[0].Role = "viewer"
	if err := c.store.PutProject(p); err != nil {
		t.Fatal(err)
	}
	c.call("writer", "", map[string]any{"action": "message", "text": "revoked"}, 403)
}

func TestSquadHTTPRealEngineAssignment(t *testing.T) {
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	c := newSquadClient(t)
	c.call("owner", "", map[string]any{"action": "team", "agentIds": []string{"author", "expert"}, "userIds": []int64{c.members["writer"]}}, 200)
	c.call("writer", "", map[string]any{"action": "message", "text": "Currency must be CNY"}, 200)
	c.call("owner", "", map[string]any{"action": "ask", "agentId": "private", "text": "no"}, 400)
	c.call("owner", "", map[string]any{"action": "task", "agentId": "author", "title": "draft a plan"}, 200)
	c.call("owner", "", map[string]any{"action": "start", "taskId": c.view.Tasks[0].ID}, 200)
	wait := func(i int) domain.SquadTask {
		t.Helper()
		deadline := time.Now().Add(25 * time.Second)
		for c.view.Tasks[i].Status == "running" && time.Now().Before(deadline) {
			c.call("owner", fmt.Sprintf("?since=%d", c.view.Revision), nil, 200)
			time.Sleep(40 * time.Millisecond)
		}
		task := c.view.Tasks[i]
		if task.Status != "review" || task.RunID == "" || task.Output == "" {
			t.Fatalf("awaiting proposal %+v", task)
		}
		return task
	}
	first := wait(0)
	run, ok := c.store.RunState(first.RunID)
	if !ok || run.Status != "succeeded" || run.Nodes["agent"].Output != first.Output || !strings.Contains(run.Input, "Currency must be CNY") || run.ExecutionContext.ResponsibleUserID != c.members["owner"] || run.ExecutionContext.IssueID != "" || len(run.Repositories) > 0 {
		t.Fatalf("run state %v %s %s", ok, run.Status, run.Input)
	}
	if _, found := c.store.Workflow(run.WorkflowID); found || c.store.IssueHasTask("squad-i") {
		t.Fatal("squad registered a permanent workflow or claimed issue delivery")
	}
	c.call("writer", "", map[string]any{"action": "approve", "taskId": first.ID}, 200)
	c.call("writer", "", map[string]any{"action": "task", "title": "check plan", "agentId": "expert", "dependsOn": []string{first.ID}}, 200)
	c.call("writer", "", map[string]any{"action": "start", "taskId": c.view.Tasks[1].ID}, 200)
	second := wait(1)
	other, ok := c.store.RunState(second.RunID)
	if !ok || other.ID == run.ID || other.ExecutionContext.ResponsibleUserID != c.members["writer"] || !strings.Contains(other.Input, first.Output) || !strings.Contains(other.Input, "已确认交接") {
		t.Fatalf("handoff missing: run %v, identity %v, dependency %v, text len %d", ok, other.ExecutionContext.ResponsibleUserID, strings.Contains(other.Input, "已确认交接"), len(first.Output))
	}
	for range 3 {
		c.call("reader", "", nil, 200)
	}
	replies := 0
	for _, m := range c.view.Messages {
		if m.Kind == "agent" {
			replies++
			if m.RunID == "" || m.AgentID == "" {
				t.Fatal("missing evidence")
			}
		}
	}
	if replies != 2 {
		t.Fatalf("want 2 durable agent replies got %d", replies)
	}
}

// Exercise the real one-shot CLI adapter without contacting a model provider.
// Fail the fixture if any sandbox call, tools, persistence or model selection
// escapes the isolated question path.
func TestSquadHTTPAskUsesNoToolsAndResumesConversation(t *testing.T) {
	c := newSquadClient(t)
	c.call("owner", "", map[string]any{"action": "team", "agentIds": []string{"author", "expert"}, "userIds": []int64{c.members["writer"]}}, 200)
	c.call("writer", "", map[string]any{"action": "message", "text": "Currency must be CNY"}, 200)
	c.call("owner", "", map[string]any{"action": "ask", "agentId": "author", "text": "draft a plan"}, 200)
	failed := c.view.Tasks[0]
	if !failed.Question || failed.Status != "failed" || failed.Error == "" || failed.RunID != "" {
		t.Fatalf("unconfigured CLI not recoverable: %+v", failed)
	}
	bin := filepath.Join(t.TempDir(), "codebuddy")
	script := `#!/bin/sh
previous=""
for arg in "$@"; do
 case "$previous" in
 --tools) [ -z "$arg" ] || exit 10; tools=off ;;
 --max-turns) [ "$arg" = 1 ] || exit 11; turns=one ;;
 --system-prompt) policy=$arg ;;
 esac
 if [ "$arg" = --no-session-persistence ]; then ephemeral=yes; fi
 previous=$arg
done
[ "$tools:$turns:$ephemeral" = off:one:yes ] || exit 12
input=$previous
if [ "$input" = -- ]; then input=$(cat); fi
case "$input" in *'Currency must be CNY'*) ;; *) exit 13 ;; esac
case "$input" in *'local-role-test-secret'*) exit 14 ;; esac
case "$policy:$input" in
 *'write a draft'*'draft a plan'*) reply=plan-123 ;;
 *'check a draft'*'plan-123'*'review the plan'*) reply=review-456 ;;
 *) exit 15 ;;
esac
printf '{"type":"result","result":"%s"}\n' "$reply"
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	if _, err := c.store.UpdateUserCredentials(c.members["owner"], repo.UserCredentialUpdate{CodeBuddyAPIKey: "local-role-test-secret"}); err != nil {
		t.Fatal(err)
	}
	wait := func(idx int, want string) {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for c.view.Tasks[idx].Status == "running" && time.Now().Before(deadline) {
			c.call("owner", fmt.Sprintf("?since=%d", c.view.Revision), nil, 200)
			time.Sleep(25 * time.Millisecond)
		}
		task := c.view.Tasks[idx]
		if !task.Question || task.RunID != "" || task.Status != "review" || task.Output != want {
			t.Fatalf("wrong answer %+v", task)
		}
	}
	c.call("owner", "", map[string]any{"action": "start", "taskId": failed.ID}, 200)
	wait(0, "plan-123")
	c.call("owner", "", map[string]any{"action": "ask", "agentId": "expert", "text": "review the plan", "taskId": failed.ID}, 200)
	wait(1, "review-456")
	if c.store.IssueHasTask("squad-i") {
		t.Fatal("question created an issue run")
	}
	replies := 0
	for _, m := range c.view.Messages {
		if m.Kind == "agent" {
			replies++
			if m.RunID != "" || m.AgentID == "" {
				t.Fatal("unexpected run or no author")
			}
		}
	}
	if replies != 2 {
		t.Fatalf("got %d model replies", replies)
	}
}

// Simulate an API restart after the engine transaction but before runId was
// returned. Projection must attach the exact attempt's current artifacts,
// redact personal secrets and never re-submit the execution.
func TestSquadHTTPRecoverEvidenceAfterRestart(t *testing.T) {
	c := newSquadClient(t)
	actor := c.members["owner"]
	c.call("owner", "", map[string]any{"action": "team", "agentIds": []string{"author", "expert"}}, 200)
	c.call("owner", "", map[string]any{"action": "task", "title": "proposal", "agentId": "author"}, 200)
	s, err := c.store.IssueSquad(t.Context(), "squad-p", "squad-i")
	if err != nil {
		t.Fatal(err)
	}
	taskID, err := s.Apply(domain.SquadAction{Revision: &s.Revision, Action: "start", TaskID: s.Tasks[0].ID}, domain.SquadMembers{ActorID: actor, Users: map[int64]string{actor: "owner"}, Agents: map[string]string{"author": "Author"}}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if err = c.store.SaveIssueSquad(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	const key = "private-local-role-test"
	if _, err = c.store.UpdateUserCredentials(actor, repo.UserCredentialUpdate{CodeBuddyAPIKey: key}); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{
		ID: "restarted-run", Status: "succeeded", CreatedAt: time.Now().UTC(), WorkflowID: s.Task(taskID).AttemptID,
		ExecutionContext: domain.TelemetryContext{ProjectID: s.ProjectID, ResponsibleUserID: actor},
		Nodes:            map[string]*domain.NodeRun{"agent": {NodeID: "agent", Status: "succeeded", Attempt: 2, Output: "Proposal approved? " + key}},
		Artifacts: []domain.Artifact{
			{ID: "old", Name: "obsolete", NodeID: "agent", Attempt: 1, MediaType: "text/plain", Content: "stale", Size: 5},
			{ID: "plan", Name: "proposal.md", NodeID: "agent", Attempt: 2, MediaType: "text/markdown", Content: "referenceABC " + key, Size: 37},
		},
	}
	if err := c.store.DeleteIssue(s.IssueID); !errors.Is(err, repo.ErrIssueBusy) {
		t.Fatalf("reserved task deletion: %v", err)
	}
	if err = c.store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	body := c.call("owner", fmt.Sprintf("?since=%d", s.Revision), nil, 200)
	task := c.view.Tasks[0]
	if task.RunID != run.ID || task.Status != "review" || len(task.Artifacts) != 1 || task.Artifacts[0].Name != "proposal.md" || strings.Contains(body, key) || strings.Contains(body, "referenceABC") {
		t.Fatalf("evidence %+v", task)
	}
	c.call("owner", "", map[string]any{"action": "approve", "taskId": task.ID}, 200)
	linked, err := c.store.IssueDeletionRuns(s.IssueID, repo.IssueDeleteForce)
	if err != nil || len(linked) != 1 || linked[0] != run.ID {
		t.Fatalf("unlinked workspace: %v %v", linked, err)
	}
	issue, _ := c.store.Issue("squad-i")
	h := squadHandlers{deps: &deps{repo: c.store}}
	input := h.squadInput(t.Context(), issue, c.view.Squad, domain.SquadTask{DependsOn: []string{task.ID}}, actor)
	if !strings.Contains(input, "referenceABC") || strings.Contains(input, "stale") || strings.Contains(input, key) {
		t.Fatalf("incorrect handoff %s", input)
	}
}
