package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/application"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/mcpserver"
	"agentflow/internal/previewenv"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"

	"github.com/gin-gonic/gin"
)

func TestPreviewEnvHandlersAccessAndTicket(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	users := map[string]domain.User{}
	for _, name := range []string{"pe-owner", "pe-viewer", "pe-outsider"} {
		if err := st.PutUser(domain.User{LoginName: name}); err != nil {
			t.Fatal(err)
		}
		users[name], _ = st.UserByLoginName(name)
	}
	if err := st.PutProject(domain.Project{ID: "pe-proj", Name: "P", OwnerID: users["pe-owner"].ID, Members: []domain.ProjectMember{{UserID: users["pe-viewer"].ID, Role: "viewer"}}}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutIssue(domain.Issue{ID: "pe-issue", ProjectID: "pe-proj", Title: "t"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRun(domain.Run{ID: "pe-run", Status: "waiting", ExecutionContext: domain.TelemetryContext{ProjectID: "pe-proj", IssueID: "pe-issue"}, Nodes: map[string]*domain.NodeRun{}}); err != nil {
		t.Fatal(err)
	}
	ready := domain.PreviewEnvironment{ID: domain.PreviewEnvID("pe-issue", "repo"), ProjectID: "pe-proj", IssueID: "pe-issue", RepositoryID: "repo", LastRunID: "pe-run", Status: domain.PreviewEnvReady, AdminPassword: "secret-pw"}
	deploying := domain.PreviewEnvironment{ID: domain.PreviewEnvID("pe-issue", "repo2"), ProjectID: "pe-proj", IssueID: "pe-issue", RepositoryID: "repo2", Status: domain.PreviewEnvDeploying}
	if err := st.PutRun(domain.Run{ID: "pe-solo-run", Status: "succeeded", ExecutionContext: domain.TelemetryContext{ResponsibleUserID: users["pe-viewer"].ID}, Nodes: map[string]*domain.NodeRun{}}); err != nil {
		t.Fatal(err)
	}
	// No project: only platform admins and the run's responsible user. A
	// project that no longer exists: nobody but admins.
	solo := domain.PreviewEnvironment{ID: domain.PreviewEnvID("pe-solo-run", "repo"), RepositoryID: "repo", LastRunID: "pe-solo-run", Status: domain.PreviewEnvReady, AdminPassword: "solo-pw"}
	orphan := domain.PreviewEnvironment{ID: domain.PreviewEnvID("orphan", "repo"), ProjectID: "gone", LastRunID: "pe-solo-run", Status: domain.PreviewEnvReady, AdminPassword: "orphan-pw"}
	for _, env := range []domain.PreviewEnvironment{ready, deploying, solo, orphan} {
		if err := repo.SeedPreviewEnvironment(st, env, ""); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New(st, nil)
	cfg := engine.ComposePreviewConfig{RunnerID: "preview-host", BaseURL: "http://{id}.10-0-0-1.sslip.io:8088", Secret: []byte(strings.Repeat("k", 32))}
	h := &previewEnvHandlers{deps: &deps{repo: st, engine: eng}}
	call := func(user string, handler gin.HandlerFunc, method, id string) *httptest.ResponseRecorder {
		c, rec := workbenchContext(users[user], method, "/", bytes.NewBuffer(nil))
		c.Params = gin.Params{{Key: "id", Value: id}}
		handler(c)
		return rec
	}
	list := func(user string, handler gin.HandlerFunc, id string) previewEnvList {
		rec := call(user, handler, http.MethodGet, id)
		var out previewEnvList
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("list %s: %d %s", user, rec.Code, rec.Body.String())
		}
		return out
	}

	// Members (viewers included) see the password; outsiders do not.
	if got := list("pe-viewer", h.runEnvs, "pe-run"); len(got.Items) != 1 || got.Items[0].AdminPassword != "secret-pw" || got.Enabled || got.AdminUser != "preview" {
		t.Fatalf("viewer run list = %+v", got)
	}
	if got := list("pe-viewer", h.issueEnvs, "pe-issue"); len(got.Items) != 2 || got.Items[0].AdminPassword != "secret-pw" {
		t.Fatalf("viewer issue list = %+v", got)
	}
	// Project content needs membership: outsiders get 403, not a redacted list.
	if rec := call("pe-outsider", h.issueEnvs, http.MethodGet, "pe-issue"); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider issue list = %d %s", rec.Code, rec.Body.String())
	}
	if rec := call("pe-viewer", h.runEnvs, http.MethodGet, "missing"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing run = %d", rec.Code)
	}

	// Ticket: readers only, ready only, and only once configured.
	if rec := call("pe-viewer", h.ticket, http.MethodPost, ready.ID); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured ticket = %d %s", rec.Code, rec.Body.String())
	}
	eng.SetComposePreview(cfg)
	if rec := call("pe-outsider", h.ticket, http.MethodPost, ready.ID); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider ticket = %d", rec.Code)
	}
	if rec := call("pe-viewer", h.ticket, http.MethodPost, deploying.ID); rec.Code != http.StatusConflict {
		t.Fatalf("deploying ticket = %d", rec.Code)
	}
	rec := call("pe-viewer", h.ticket, http.MethodPost, ready.ID)
	var body struct{ URL string }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("ticket = %d %s", rec.Code, rec.Body.String())
	}
	u, err := url.Parse(body.URL)
	if err != nil || u.Host != ready.ID+".10-0-0-1.sslip.io:8088" || u.Path != "/" {
		t.Fatalf("ticket url = %s", body.URL)
	}
	used := previewenv.NewNonces()
	if err := previewenv.VerifyTicket(cfg.Secret, u.Query().Get(previewenv.TicketParam), ready.ID, time.Now(), used); err != nil {
		t.Fatalf("ticket does not verify: %v", err)
	}
	if err := previewenv.VerifyTicket(cfg.Secret, u.Query().Get(previewenv.TicketParam), deploying.ID, time.Now(), previewenv.NewNonces()); err == nil {
		t.Fatal("ticket verified for another environment")
	}

	for user, want := range map[string]int{"pe-viewer": http.StatusOK, "pe-outsider": http.StatusForbidden} {
		if rec := call(user, h.ticket, http.MethodPost, solo.ID); rec.Code != want {
			t.Fatalf("%s ticket for a project-less env = %d", user, rec.Code)
		}
	}
	if rec := call("pe-viewer", h.ticket, http.MethodPost, orphan.ID); rec.Code != http.StatusForbidden {
		t.Fatalf("ticket for an env of a deleted project = %d", rec.Code)
	}
	for user, visible := range map[string]bool{"pe-viewer": true, "pe-outsider": false} {
		got := list(user, h.runEnvs, "pe-solo-run")
		seen := map[string]string{}
		for _, item := range got.Items {
			seen[item.ID] = item.AdminPassword
		}
		if (seen[solo.ID] == "solo-pw") != visible || seen[orphan.ID] != "" {
			t.Fatalf("%s project-less list = %+v", user, got.Items)
		}
	}

	// Delete: writers only; deploying environments conflict.
	if rec := call("pe-viewer", h.destroy, http.MethodDelete, ready.ID); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer delete = %d", rec.Code)
	}
	if rec := call("pe-owner", h.destroy, http.MethodDelete, deploying.ID); rec.Code != http.StatusConflict {
		t.Fatalf("deploying delete = %d", rec.Code)
	}
	// A deploy whose deployer died (claim past the stale window) can be torn down.
	if err := st.DB.Table("preview_environments").Where("id = ?", deploying.ID).Update("updated_at", time.Now().UTC().Add(-2*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if rec := call("pe-owner", h.destroy, http.MethodDelete, deploying.ID); rec.Code != http.StatusAccepted {
		t.Fatalf("stale deploying delete = %d %s", rec.Code, rec.Body.String())
	}
	// A teardown in progress answers 409 with the reason; a failed one is retried at once.
	busy := domain.PreviewEnvironment{ID: domain.PreviewEnvID("pe-issue", "busy"), ProjectID: "pe-proj", Status: domain.PreviewEnvDestroying}
	failedTeardown := domain.PreviewEnvironment{ID: domain.PreviewEnvID("pe-issue", "failed"), ProjectID: "pe-proj", Status: domain.PreviewEnvDestroying, LastError: "销毁失败：x"}
	for _, env := range []domain.PreviewEnvironment{busy, failedTeardown} {
		if err := repo.SeedPreviewEnvironment(st, env, "t-old"); err != nil {
			t.Fatal(err)
		}
	}
	if rec := call("pe-owner", h.destroy, http.MethodDelete, busy.ID); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "正在销毁") {
		t.Fatalf("busy delete = %d %s", rec.Code, rec.Body.String())
	}
	if rec := call("pe-owner", h.destroy, http.MethodDelete, failedTeardown.ID); rec.Code != http.StatusAccepted {
		t.Fatalf("retry of a failed teardown = %d %s", rec.Code, rec.Body.String())
	}
	// Project-less environments follow envReader: the run's responsible user, not any writer.
	if rec := call("pe-outsider", h.destroy, http.MethodDelete, solo.ID); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider delete of a project-less env = %d", rec.Code)
	}
	if rec := call("pe-viewer", h.destroy, http.MethodDelete, solo.ID); rec.Code != http.StatusAccepted {
		t.Fatalf("responsible user delete of a project-less env = %d %s", rec.Code, rec.Body.String())
	}
	rec = call("pe-owner", h.destroy, http.MethodDelete, ready.ID)
	var destroyed domain.PreviewEnvironment
	if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &destroyed) != nil || destroyed.Status != domain.PreviewEnvDestroying {
		t.Fatalf("owner delete = %d %s", rec.Code, rec.Body.String())
	}
}

func TestPreviewEnvRoutesRegistered(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	router := New(st, engine.New(st, nil), tracker.NewService(), "", "")
	want := map[string]bool{
		"GET /api/runs/:id/preview-envs": false, "GET /api/issues/:id/preview-envs": false,
		"POST /api/preview-envs/:id/ticket": false, "DELETE /api/preview-envs/:id": false,
		"GET /api/assistant/sessions/:id/preview-envs": false, "POST /api/assistant/sessions/:id/preview-envs": false,
	}
	for _, route := range router.Routes() {
		if _, ok := want[route.Method+" "+route.Path]; ok {
			want[route.Method+" "+route.Path] = true
		}
	}
	for route, found := range want {
		if !found {
			t.Errorf("route %s not registered", route)
		}
	}
}

func TestConversationPreviewEnvHandlers(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	users := map[string]domain.User{}
	for _, name := range []string{"cp-owner", "cp-member", "cp-creator", "cp-viewer", "cp-outsider"} {
		if err := st.PutUser(domain.User{LoginName: name}); err != nil {
			t.Fatal(err)
		}
		users[name], _ = st.UserByLoginName(name)
	}
	if err := st.PutProject(domain.Project{ID: "cp-proj", Name: "P", OwnerID: users["cp-owner"].ID, Members: []domain.ProjectMember{
		{UserID: users["cp-member"].ID, Role: "member"}, {UserID: users["cp-creator"].ID, Role: "viewer"}, {UserID: users["cp-viewer"].ID, Role: "viewer"},
	}}); err != nil {
		t.Fatal(err)
	}
	creator := users["cp-creator"].ID
	if err := st.PutAssistantSession(creator, domain.AssistantSession{ID: "cp-conv", Title: "c", ProjectID: "cp-proj"}); err != nil {
		t.Fatal(err)
	}
	env := domain.PreviewEnvironment{ID: domain.PreviewEnvID("cp-conv", "repo"), ProjectID: "cp-proj", ConversationID: "cp-conv", RepositoryID: "repo", Status: domain.PreviewEnvReady, AdminPassword: "conv-pw"}
	if err := repo.SeedPreviewEnvironment(st, env, ""); err != nil {
		t.Fatal(err)
	}
	eng := engine.New(st, runtime.NewManager(t.TempDir()))
	api := New(st, eng, tracker.NewService(), "", "")
	d := &deps{repo: st, engine: eng}
	asst := &assistantHandlers{deps: d, api: api}
	h := &previewEnvHandlers{deps: d, assistant: asst, runs: &runsHandlers{deps: d}}
	call := func(user string, handler gin.HandlerFunc, method string) *httptest.ResponseRecorder {
		c, rec := workbenchContext(users[user], method, "/", bytes.NewBuffer(nil))
		c.Params = gin.Params{{Key: "id", Value: "cp-conv"}}
		handler(c)
		return rec
	}

	// Listing: project readers see the password; a signed-in outsider reads
	// the conversation by link but not the password.
	longErr := domain.PreviewEnvironment{ID: "pe-long", ProjectID: "cp-proj", ConversationID: "cp-conv", RepositoryID: "repo2", Status: domain.PreviewEnvFailed, LastError: strings.Repeat("e", 3000)}
	if err := repo.SeedPreviewEnvironment(st, longErr, ""); err != nil {
		t.Fatal(err)
	}
	for user, full := range map[string]bool{"cp-viewer": true, "cp-outsider": false} {
		rec := call(user, h.conversationEnvs, http.MethodGet)
		var got previewEnvList
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		for _, item := range got.Items {
			if item.ID == "pe-long" && (len(item.LastError) == 3000) != full {
				t.Fatalf("%s lastError length = %d", user, len(item.LastError))
			}
		}
	}
	if err := st.DB.Exec("DELETE FROM preview_environments WHERE id = ?", "pe-long").Error; err != nil {
		t.Fatal(err)
	}
	for user, password := range map[string]string{"cp-viewer": "conv-pw", "cp-outsider": ""} {
		rec := call(user, h.conversationEnvs, http.MethodGet)
		var got previewEnvList
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got.Items) != 1 || got.Items[0].AdminPassword != password {
			t.Fatalf("%s list = %d %s", user, rec.Code, rec.Body.String())
		}
	}

	// Deploying: not configured, then writers and the creator only.
	if rec := call("cp-member", h.deployConversation, http.MethodPost); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured deploy = %d %s", rec.Code, rec.Body.String())
	}
	cfg := engine.ComposePreviewConfig{RunnerID: "preview-host", BaseURL: "http://{id}.10-0-0-1.sslip.io:8088", Secret: []byte(strings.Repeat("k", 32))}
	eng.SetComposePreview(cfg)
	if err := st.PutRunner(domain.Runner{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
		t.Fatal(err)
	}
	for user, want := range map[string]int{"cp-viewer": http.StatusForbidden, "cp-outsider": http.StatusForbidden, "cp-member": http.StatusConflict, "cp-creator": http.StatusConflict} {
		if rec := call(user, h.deployConversation, http.MethodPost); rec.Code != want {
			t.Fatalf("%s deploy without workspace = %d %s", user, rec.Code, rec.Body.String())
		}
	}
	// With an empty workspace there is nothing to deploy: a readable 422.
	// A native sandbox: the default generic-docker one would build an image.
	native := &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{ID: repo.TestNativeSandboxID, Name: "Native", Driver: domain.SandboxDriverNative}}
	if err := st.PutRun(domain.Run{ID: "cp-ws", Kind: domain.RunKindWorkspace, Status: "waiting", Nodes: map[string]*domain.NodeRun{},
		WorkflowSnapshot: domain.WorkflowDefinition{SandboxProfileID: repo.TestNativeSandboxID, SandboxSnapshot: native},
		ExecutionContext: domain.TelemetryContext{ProjectID: "cp-proj", ResponsibleUserID: creator}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetAssistantSessionWorkspaceRun(creator, "cp-conv", "cp-proj", "cp-ws", true); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(eng.RunWorkspace("cp-ws"), 0o755); err != nil {
		t.Fatal(err)
	}
	if rec := call("cp-owner", h.deployConversation, http.MethodPost); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "没有本项目登记的代码仓库") {
		t.Fatalf("empty workspace deploy = %d %s", rec.Code, rec.Body.String())
	}
	// The publish released its workspace lease before answering.
	token, err := eng.BeginConversationWorkspaceUse("cp-ws")
	if err != nil {
		t.Fatalf("lease not released after publish: %v", err)
	}
	// Another holder (a turn editing the workspace, a save): 409, nothing scanned.
	if rec := call("cp-owner", h.deployConversation, http.MethodPost); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "工作区正在被") {
		t.Fatalf("deploy over a held lease = %d %s", rec.Code, rec.Body.String())
	}

	// Main Bot tools: current resolves to the conversation and the result
	// never carries the password, even for a project reader.
	ctx := withConversationSession(context.Background(), "cp-conv")
	ctx = withAssistantExecMode(ctx, assistantExecMode{AutoWrite: true})
	text, err := asst.callAssistantPlatform(ctx, users["cp-owner"], "cp-proj", assistantMCPCall{Tool: "preview_envs_list", Arguments: map[string]any{"path": map[string]any{"id": "current"}}})
	if err != nil || !strings.Contains(text, env.ID) || strings.Contains(text, "conv-pw") || strings.Contains(text, "adminPassword") {
		t.Fatalf("preview_envs_list tool = %s %v", text, err)
	}
	deploy := assistantMCPCall{Tool: "preview_envs_deploy", Arguments: map[string]any{"path": map[string]any{"id": "current"}}}
	// The lease is held by someone else: the tool reports it readably.
	if _, err := asst.callAssistantPlatform(ctx, users["cp-owner"], "cp-proj", deploy); err == nil || !strings.Contains(err.Error(), "工作区正在被") {
		t.Fatalf("preview_envs_deploy over a held lease err = %v", err)
	}
	// Inside the turn that holds that lease (withLease attaches its token) the
	// tool reuses it instead of being refused by its own turn.
	if _, err := asst.callAssistantPlatform(engine.WithConversationWorkspaceToken(ctx, token, "cp-ws"), users["cp-owner"], "cp-proj", deploy); err == nil || !strings.Contains(err.Error(), "没有本项目登记的代码仓库") {
		t.Fatalf("preview_envs_deploy in the leasing turn err = %v", err)
	}
	if err := eng.EndConversationWorkspaceUse(context.Background(), "cp-ws", token); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRun(domain.Run{ID: "cp-sop", Status: "paused", Nodes: map[string]*domain.NodeRun{}, ExecutionContext: domain.TelemetryContext{ProjectID: "cp-proj"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetAssistantSessionWorkspaceRun(creator, "cp-conv", "cp-proj", "cp-sop", false); err != nil {
		t.Fatal(err)
	}
	// S1: the (viewer) creator may destroy the conversation's own unbound
	// environment, not one of its requirement.
	bound := domain.PreviewEnvironment{ID: domain.PreviewEnvID("cp-issue", "repo"), ProjectID: "cp-proj", IssueID: "cp-issue", ConversationID: "cp-conv", RepositoryID: "repo", Status: domain.PreviewEnvReady}
	if err := repo.SeedPreviewEnvironment(st, bound, ""); err != nil {
		t.Fatal(err)
	}
	destroy := func(user, id string) int {
		c, rec := workbenchContext(users[user], http.MethodDelete, "/", bytes.NewBuffer(nil))
		c.Params = gin.Params{{Key: "id", Value: id}}
		h.destroy(c)
		return rec.Code
	}
	if code := destroy("cp-creator", bound.ID); code != http.StatusForbidden {
		t.Fatalf("creator destroy of a requirement env = %d", code)
	}
	if code := destroy("cp-viewer", env.ID); code != http.StatusForbidden {
		t.Fatalf("other viewer destroy = %d", code)
	}
	if code := destroy("cp-creator", env.ID); code != http.StatusAccepted {
		t.Fatalf("creator destroy of the conversation env = %d", code)
	}
	// A viewer creator may not push a borrowed SOP workspace's branch.
	if rec := call("cp-creator", h.deployConversation, http.MethodPost); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "LOOP") {
		t.Fatalf("viewer creator over a borrowed SOP = %d %s", rec.Code, rec.Body.String())
	}
	if _, err := asst.callAssistantPlatform(context.Background(), users["cp-owner"], "cp-proj", assistantMCPCall{Tool: "preview_envs_list", Arguments: map[string]any{"path": map[string]any{"id": "current"}}}); err == nil || !strings.Contains(err.Error(), "path.id") {
		t.Fatalf("current outside a conversation err = %v", err)
	}
}

// Deleting or archiving a conversation starts tearing down the environments
// it deployed without a requirement; requirement environments stay.
func TestConversationLifecycleTearsDownPreviews(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	eng := engine.New(st, nil)
	cfg := engine.ComposePreviewConfig{RunnerID: "preview-host", BaseURL: "http://{id}.10-0-0-1.sslip.io:8088", Secret: []byte(strings.Repeat("k", 32))}
	eng.SetComposePreview(cfg)
	if err := st.PutRunner(domain.Runner{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"lc-del", "lc-arch"} {
		if err := st.PutAssistantSession(1, domain.AssistantSession{ID: id, Title: id}); err != nil {
			t.Fatal(err)
		}
	}
	for _, env := range []domain.PreviewEnvironment{
		{ID: "pe-del", ConversationID: "lc-del", RunnerID: cfg.RunnerID, Status: domain.PreviewEnvReady},
		{ID: "pe-del-issue", ConversationID: "lc-del", IssueID: "i", RunnerID: cfg.RunnerID, Status: domain.PreviewEnvReady},
		{ID: "pe-arch", ConversationID: "lc-arch", RunnerID: cfg.RunnerID, Status: domain.PreviewEnvReady},
	} {
		if err := repo.SeedPreviewEnvironment(st, env, ""); err != nil {
			t.Fatal(err)
		}
	}
	asst := &assistantHandlers{deps: &deps{repo: st, engine: eng}}
	if err := asst.deleteConversation(1, "lc-del"); err != nil {
		t.Fatal(err)
	}
	c, rec := workbenchContext(domain.User{ID: 1}, http.MethodPost, "/", bytes.NewBufferString(`{"archived":true}`))
	c.Params = gin.Params{{Key: "id", Value: "lc-arch"}}
	asst.archiveSession(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("archive = %d %s", rec.Code, rec.Body.String())
	}
	for id, want := range map[string]string{"pe-del": domain.PreviewEnvDestroying, "pe-arch": domain.PreviewEnvDestroying, "pe-del-issue": domain.PreviewEnvReady} {
		if env, _ := st.PreviewEnvironment(id); env.Status != want {
			t.Fatalf("%s = %s, want %s", id, env.Status, want)
		}
	}
}

// S2: outsiders get a truncated lastError without the password; tool results
// never carry the password, even inside lastError.
func TestPreviewEnvLastErrorRedaction(t *testing.T) {
	long := strings.Repeat("x", 2000) + " pw-secret"
	body, _ := json.Marshal(previewEnvList{Items: []domain.PreviewEnvironment{{ID: "pe-1", AdminPassword: "pw-secret", LastError: "boom pw-secret " + long}}})
	out := string(mcpserver.ToolResultBody(application.Operation{Path: "/api/assistant/sessions/{id}/preview-envs"}, body))
	if strings.Contains(out, "pw-secret") || !strings.Contains(out, "boom ***") || len(out) > 1500 {
		t.Fatalf("tool result = %s", out)
	}
}

// D1: an ambiguous publish answers 422 branch_choice with the candidates,
// and resending with body.branch publishes that branch.
func TestConversationPreviewBranchChoice(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@example.com", "-c", "user.name=T"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	root := t.TempDir()
	bare, src := filepath.Join(root, "origin.git"), filepath.Join(root, "src")
	git(root, "init", "-q", "--bare", bare)
	git(root, "init", "-q", src)
	if err := os.MkdirAll(filepath.Join(src, ".loopforge", "preview"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, ".loopforge", "preview", "compose.yaml"), []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(src, "add", ".")
	git(src, "commit", "-q", "-m", "base")
	git(src, "push", "-q", bare, "HEAD:refs/heads/base", "HEAD:refs/heads/feature")

	eng := engine.New(st, runtime.NewManager(t.TempDir()))
	cfg := engine.ComposePreviewConfig{RunnerID: "preview-host", BaseURL: "http://{id}.10-0-0-1.sslip.io:8088", Secret: []byte(strings.Repeat("k", 32))}
	eng.SetComposePreview(cfg)
	if err := st.PutRunner(domain.Runner{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutProject(domain.Project{ID: "bc-proj", Name: "P"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRepository(domain.Repository{ID: "bc-repo", ProjectID: "bc-proj", Name: "app", CloneURL: bare, DefaultBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	native := &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{ID: repo.TestNativeSandboxID, Name: "Native", Driver: domain.SandboxDriverNative}}
	if err := st.PutRun(domain.Run{ID: "bc-ws", Kind: domain.RunKindWorkspace, Status: "waiting", Nodes: map[string]*domain.NodeRun{},
		WorkflowSnapshot: domain.WorkflowDefinition{SandboxProfileID: repo.TestNativeSandboxID, SandboxSnapshot: native},
		ExecutionContext: domain.TelemetryContext{ProjectID: "bc-proj", ResponsibleUserID: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutAssistantSession(1, domain.AssistantSession{ID: "bc-conv", Title: "c", ProjectID: "bc-proj"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetAssistantSessionWorkspaceRun(1, "bc-conv", "bc-proj", "bc-ws", true); err != nil {
		t.Fatal(err)
	}
	// Detached clone: both remote branches match its head.
	clone := filepath.Join(eng.RunWorkspace("bc-ws"), "app")
	if out, err := exec.Command("git", "clone", "-q", "-b", "base", bare, clone).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v %s", err, out)
	}
	git(clone, "branch", "feature", "origin/feature")
	git(clone, "checkout", "-q", "--detach")
	d := &deps{repo: st, engine: eng}
	h := &previewEnvHandlers{deps: d, assistant: &assistantHandlers{deps: d}, runs: &runsHandlers{deps: d}}
	post := func(body string) *httptest.ResponseRecorder {
		c, rec := workbenchContext(domain.User{ID: 1}, http.MethodPost, "/", bytes.NewBufferString(body))
		c.Request.ContentLength = int64(len(body))
		c.Params = gin.Params{{Key: "id", Value: "bc-conv"}}
		h.deployConversation(c)
		return rec
	}
	rec := post("{}")
	var got struct {
		Code    string                       `json:"code"`
		Choices []engine.PreviewBranchChoice `json:"choices"`
	}
	if rec.Code != http.StatusUnprocessableEntity || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Code != "branch_choice" || len(got.Choices) != 1 || strings.Join(got.Choices[0].Branches, ",") != "base,feature" {
		t.Fatalf("ambiguous publish = %d %s", rec.Code, rec.Body.String())
	}
	if rec := post(`{"branch":"feature"}`); rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"branch":"feature"`) {
		t.Fatalf("publish with branch = %d %s", rec.Code, rec.Body.String())
	}
	// Per-repository form: branches maps repository ids to branches.
	if err := st.PutAssistantSession(1, domain.AssistantSession{ID: "bc-conv2", Title: "c", ProjectID: "bc-proj"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetAssistantSessionWorkspaceRun(1, "bc-conv2", "bc-proj", "bc-ws", true); err != nil {
		t.Fatal(err)
	}
	body := `{"branches":{"bc-repo":"base"}}`
	c, rec2 := workbenchContext(domain.User{ID: 1}, http.MethodPost, "/", bytes.NewBufferString(body))
	c.Request.ContentLength = int64(len(body))
	c.Params = gin.Params{{Key: "id", Value: "bc-conv2"}}
	h.deployConversation(c)
	if rec2.Code != http.StatusAccepted || !strings.Contains(rec2.Body.String(), `"branch":"base"`) {
		t.Fatalf("publish with branches = %d %s", rec2.Code, rec2.Body.String())
	}
}

// O4: a requirement-bound conversation redeploying an SOP's environment
// keeps it on the SOP run's tab; runs without compose previews list only
// what they deployed last.
func TestRunPreviewEnvsKeepRedeployedEnvironments(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	compose := domain.WorkflowDefinition{Preview: &domain.PreviewContract{Enabled: true, Kind: domain.PreviewKindCompose}}
	repos := []domain.RepositoryContext{{RepositoryID: "repo", Name: "repo", CloneURL: "https://example.test/r.git", WorkBranch: "w"}}
	for _, run := range []domain.Run{
		{ID: "sop-1", Status: "waiting", WorkflowSnapshot: compose, Repositories: repos, ExecutionContext: domain.TelemetryContext{IssueID: "iss"}},
		{ID: "plain", Status: "waiting", Repositories: repos, ExecutionContext: domain.TelemetryContext{IssueID: "iss"}},
	} {
		run.Nodes = map[string]*domain.NodeRun{}
		if err := st.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	shared := domain.PreviewEnvironment{ID: domain.PreviewEnvID("iss", "repo"), IssueID: "iss", ConversationID: "conv-1", RepositoryID: "repo", LastRunID: "ws-conv", Status: domain.PreviewEnvReady}
	if err := repo.SeedPreviewEnvironment(st, shared, ""); err != nil {
		t.Fatal(err)
	}
	h := &previewEnvHandlers{deps: &deps{repo: st, engine: engine.New(st, nil)}}
	list := func(runID string) []domain.PreviewEnvironment {
		c, rec := workbenchContext(domain.User{ID: 1}, http.MethodGet, "/", bytes.NewBuffer(nil))
		c.Params = gin.Params{{Key: "id", Value: runID}}
		h.runEnvs(c)
		var got previewEnvList
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("%s = %d %s", runID, rec.Code, rec.Body.String())
		}
		return got.Items
	}
	if items := list("sop-1"); len(items) != 1 || items[0].ID != shared.ID || items[0].LastRunID != "ws-conv" || items[0].ConversationID != "conv-1" {
		t.Fatalf("sop run tab = %+v", items)
	}
	if items := list("plain"); len(items) != 0 {
		t.Fatalf("run without compose previews = %+v", items)
	}
}
