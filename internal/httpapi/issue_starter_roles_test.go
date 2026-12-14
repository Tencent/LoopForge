package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestIssuePlannerStarterRolesOnboarding(t *testing.T) {
	c := newSquadClient(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	path := "/api/issues/squad-i/"
	post := func(user, route, body string, status int) string {
		t.Helper()
		req := httptest.NewRequest("POST", "http://localhost"+path+route, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost")
		if user != "" {
			req.AddCookie(c.sessions[user])
		}
		rec := httptest.NewRecorder()
		c.api.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s: %d want %d %.400s", user, route, rec.Code, status, rec.Body.String())
		}
		return rec.Body.String()
	}
	create := func(user string, status int) string { return post(user, "starter-roles", "{}", status) }
	create("", 401)
	create("reader", 403)
	create("stranger", 403)
	create("owner", 409)
	for _, a := range c.store.Agents() {
		if workflowCanUseRole(a, "squad-p") && !domain.IsPreviewBuildAgent(a.ID) && a.ID != domain.BaselineAlignAgentID {
			must(c.store.DeleteAgent(a.ID))
		}
	}
	now := time.Now().UTC()
	must(c.store.SetProjectArchived("squad-p", &now, c.members["owner"]))
	create("owner", 409)
	must(c.store.SetProjectArchived("squad-p", nil, c.members["owner"]))
	post("owner", "starter-roles", `{"shared":true}`, 400)
	post("owner", "starter-roles", `{}{}`, 400)
	// A valid configured model still must not be called until role choices exist.
	dir := t.TempDir()
	exe := filepath.Join(dir, "codebuddy")
	marker := filepath.Join(dir, "called")
	must(os.WriteFile(exe, []byte("#!/bin/sh\ntouch '"+marker+"'\nexit 1\n"), 0700))
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", exe)
	_, err := c.store.UpdateUserCredentials(c.members["writer"], repo.UserCredentialUpdate{CodeBuddyAPIKey: "test-only-key"})
	must(err)
	must(c.store.PutWorkflow(domain.WorkflowDefinition{ID: "existing", Name: "Existing", ProjectID: "squad-p", Status: "published", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "review", Name: "review", Type: "approval"}}}))
	in := issueLoopRequest{Goal: "实现订单列表", Acceptance: "订单金额保持精确", AI: true}
	for _, mode := range []string{"squad", "generate"} {
		in.Squad = mode == "squad"
		in.Generate = mode == "generate"
		raw, err := json.Marshal(in)
		must(err)
		result := post("writer", "loop-plan", string(raw), 409)
		if !strings.Contains(result, `"code":"starter_roles_required"`) {
			t.Fatal(result)
		}
	}
	in.Generate = false
	in.WorkflowID = "existing"
	reuse := c.plan("writer", in, 200)
	if reuse.WorkflowID != "existing" || reuse.Draft != nil {
		t.Fatal("existing template unavailable")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("preview invoked a model with no roles")
	}
	if got := create("writer", 200); !strings.Contains(got, `"created":2`) {
		t.Fatal(got)
	}
	create("owner", 409)
	in.AI = false
	in.Squad = true
	in.WorkflowID = ""
	plan := c.plan("writer", in, 200)
	if len(plan.Roles) != 2 || plan.Request.Digest == "" || len(plan.Check.Steps) != 2 || plan.Check.Steps[0].Role != "开发实现" || plan.Check.Steps[1].Role != "测试验收" || plan.Check.Steps[0].Executor == nil || plan.Check.Steps[0].Executor.Kind != "codebuddy" {
		t.Fatalf("invalid starter preview %+v", plan)
	}
	for _, r := range plan.Roles {
		role, ok := c.store.Agent(r.ID)
		if !ok || role.ProjectID != "squad-p" || role.Shared || role.Prompt == "" || role.PlatformMCP || role.KnowledgeBase || len(role.Skills)+len(role.Rules)+len(role.MCPServers)+len(role.Hooks) > 0 || role.ExecutorID != "" || role.ExecutionRunnerID != "" || role.Model != "" {
			t.Fatalf("unsafe starter role %s", r.ID)
		}
	}
	in.Squad = false
	in.Generate = true
	generated := c.plan("writer", in, 200)
	if generated.Draft == nil || generated.Request.BuildRole != plan.Request.BuildRole || generated.Request.TestRole != plan.Request.TestRole {
		t.Fatal("new LOOP and squad used different assignments")
	}
	if _, ok := c.store.Workflow(generated.WorkflowID); ok || c.store.IssueHasTask("squad-i") {
		t.Fatal("preview had side effects")
	}
	c.call("owner", "", nil, 200)
	if c.view.Revision != 0 || len(c.view.Tasks) != 0 {
		t.Fatal("unexpected squad writes")
	}
}
