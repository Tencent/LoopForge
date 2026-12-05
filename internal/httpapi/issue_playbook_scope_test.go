package httpapi

import (
	"bytes"
	"fmt"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// Switching a requirement to a playbook binds the playbook's first LOOP when
// the request names no bindings of its own. That pick may be another project's
// LOOP that was shared and later unshared, so it gets the same scope check a
// hand-picked LOOP gets; a visible playbook LOOP still binds, explicit
// bindings still win over the playbook, and the stored requirement is left
// alone when the switch is refused.
func TestIssueSOPsPlaybookLoopMustBeVisibleInIssueProject(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	approval := []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval", MaxAttempts: 1}}
	for _, wf := range []domain.WorkflowDefinition{
		{ID: "sop-a-unshared", Name: "A 取消共享", ProjectID: "sop-a"},
		{ID: "sop-a-shared", Name: "A 共享", ProjectID: "sop-a", Shared: true},
		{ID: "sop-b-own", Name: "B 自有", ProjectID: "sop-b"},
	} {
		wf.Version, wf.SandboxProfileID, wf.Nodes = 1, "test-native", approval
		if err := st.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []domain.Project{
		{ID: "sop-a", Name: "A", OwnerID: 1},
		{ID: "sop-b", Name: "B", OwnerID: 1, WorkflowID: "sop-a-unshared", SOPPlaybooks: []domain.SOPPlaybook{{ID: "full", Name: "完整交付", Default: true, Bindings: []domain.IssueSOPBinding{{WorkflowID: "sop-a-unshared", Order: 1}}}}},
		{ID: "sop-c", Name: "C", OwnerID: 1, WorkflowID: "sop-a-shared", SOPPlaybooks: []domain.SOPPlaybook{{ID: "full", Name: "完整交付", Default: true, Bindings: []domain.IssueSOPBinding{{WorkflowID: "sop-a-shared", Order: 1}}}}},
	} {
		if err := st.PutProject(p); err != nil {
			t.Fatal(err)
		}
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := New(st, e, tracker.NewService(), "", "")

	unbound := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "sop-b", "title": "B 未绑 LOOP 的需求", "kind": "requirement", "sopMode": "none",
	}, http.StatusOK)
	refused := "流程「完整交付」里的 LOOP「A 取消共享」不属于当前项目且未共享，请在项目设置里调整该流程，或为需求直接选择 LOOP"

	// The playbook's own pick is refused, and the requirement keeps its no-LOOP state.
	body := requestJSON[map[string]any](t, h, http.MethodPut, "/api/issues/"+unbound.ID+"/sops", map[string]any{
		"playbookId": "full",
	}, http.StatusBadRequest)
	if body["error"] != refused {
		t.Fatalf("playbook pick error = %v", body["error"])
	}
	if stored, _ := st.Issue(unbound.ID); stored.WorkflowID != "" || stored.PlaybookID != "" {
		t.Fatalf("refused playbook switch changed the requirement: %+v", stored)
	}

	// Explicit empty bindings keep the playbook's pick, so they are refused
	// too; so is a list whose every entry normalizes away.
	requestJSON[map[string]any](t, h, http.MethodPut, "/api/issues/"+unbound.ID+"/sops", map[string]any{
		"playbookId": "full", "bindings": []map[string]any{},
	}, http.StatusBadRequest)
	requestJSON[map[string]any](t, h, http.MethodPut, "/api/issues/"+unbound.ID+"/sops", map[string]any{
		"playbookId": "full", "bindings": []map[string]any{{"workflowId": "  "}},
	}, http.StatusBadRequest)
	if stored, _ := st.Issue(unbound.ID); stored.WorkflowID != "" {
		t.Fatalf("dropped-bindings switch changed the requirement: %+v", stored)
	}

	// Explicit visible bindings win over the playbook's stale pick.
	switched := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues/"+unbound.ID+"/sops", map[string]any{
		"playbookId": "full", "bindings": []map[string]any{{"workflowId": "sop-b-own", "order": 1}},
	}, http.StatusOK)
	if switched.WorkflowID != "sop-b-own" {
		t.Fatalf("explicit binding over the playbook: %+v", switched)
	}

	// A visible playbook LOOP still binds on its own.
	visible := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "sop-c", "title": "C 未绑 LOOP 的需求", "kind": "requirement", "sopMode": "none",
	}, http.StatusOK)
	filled := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues/"+visible.ID+"/sops", map[string]any{
		"playbookId": "full",
	}, http.StatusOK)
	if filled.WorkflowID != "sop-a-shared" || filled.AutomationState != "eligible" || filled.PlaybookID != "full" {
		t.Fatalf("visible playbook LOOP not bound: %+v", filled)
	}
}

// A TAPD import that names no LOOP binds the project's default LOOP while
// upserting the story. A default another project unshared must be refused
// before anything is written, the way the create path refuses the playbook's
// pick; an import naming its own LOOP, a project with a visible default, and
// a story that already carries a LOOP keep working.
func TestImportTAPDRefusesStaleProjectLoop(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	approval := []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval", MaxAttempts: 1}}
	for _, wf := range []domain.WorkflowDefinition{
		{ID: "sop-a-unshared", Name: "A 取消共享", ProjectID: "sop-a"},
		{ID: "sop-a-shared", Name: "A 共享", ProjectID: "sop-a", Shared: true},
		{ID: "sop-b-own", Name: "B 自有", ProjectID: "sop-b"},
	} {
		wf.Version, wf.SandboxProfileID, wf.Nodes = 1, "test-native", approval
		if err := st.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []domain.Project{
		{ID: "sop-a", Name: "A", OwnerID: 1},
		{ID: "sop-b", Name: "B", OwnerID: 1, WorkflowID: "sop-a-unshared", SOPPlaybooks: []domain.SOPPlaybook{{ID: "full", Name: "完整交付", Default: true, Bindings: []domain.IssueSOPBinding{{WorkflowID: "sop-a-unshared", Order: 1}}}}},
		{ID: "sop-c", Name: "C", OwnerID: 1, WorkflowID: "sop-a-shared", SOPPlaybooks: []domain.SOPPlaybook{{ID: "full", Name: "完整交付", Default: true, Bindings: []domain.IssueSOPBinding{{WorkflowID: "sop-a-shared", Order: 1}}}}},
		{ID: "sop-d", Name: "D", OwnerID: 1, WorkflowID: "sop-a-unshared"},
	} {
		if err := st.PutProject(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"sop-b", "sop-c", "sop-d"} {
		if err := st.PutRepository(domain.Repository{ID: "sop-repo-" + id, ProjectID: id, Name: "sop-repo-" + id, DefaultBranch: "master"}); err != nil {
			t.Fatal(err)
		}
	}
	storyID, keepID := "1010000000100007162", "1010000000100007163"
	h := newTAPDImportHandlerForProjects(t, st, t.TempDir(), `{"data":[{"id":"`+storyID+`","name":"范围探针","status":"open"},{"id":"`+keepID+`","name":"保留探针","status":"open"}]}`, "sop-b", "sop-c", "sop-d")
	importURL := "https://tapd.example.com/tapd_fe/10000000/story/detail/"
	keptURL := importURL + keepID
	importURL += storyID
	refused := "流程「完整交付」里的 LOOP「A 取消共享」不属于当前项目且未共享，请在项目设置里调整该流程，或为需求直接选择 LOOP"

	// A stale default playbook is refused before the story is written.
	body := requestJSON[map[string]any](t, h, http.MethodPost, "/api/issues/import-tapd", map[string]any{
		"projectId": "sop-b", "repositoryId": "sop-repo-sop-b", "url": importURL,
	}, http.StatusBadRequest)
	if body["error"] != refused {
		t.Fatalf("stale default error = %v", body["error"])
	}
	if _, exists := st.Issue("tapd-" + storyID); exists {
		t.Fatal("refused import persisted the story")
	}

	// A project whose only default is the project LOOP reports 默认流程.
	defaultOnly := requestJSON[map[string]any](t, h, http.MethodPost, "/api/issues/import-tapd", map[string]any{
		"projectId": "sop-d", "repositoryId": "sop-repo-sop-d", "url": importURL,
	}, http.StatusBadRequest)
	if defaultOnly["error"] != strings.Replace(refused, "完整交付", "默认流程", 1) {
		t.Fatalf("default-LOOP-only error = %v", defaultOnly["error"])
	}

	// An import naming its own LOOP is not blocked by the stale default.
	own := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues/import-tapd", map[string]any{
		"projectId": "sop-b", "repositoryId": "sop-repo-sop-b", "workflowId": "sop-b-own", "url": importURL,
	}, http.StatusOK)
	if own.WorkflowID != "sop-b-own" {
		t.Fatalf("explicit LOOP import: %+v", own)
	}

	// A visible default binds on its own, and a story that already carries a
	// LOOP keeps it on re-import even after the LOOP stops being shared.
	shared := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues/import-tapd", map[string]any{
		"projectId": "sop-c", "repositoryId": "sop-repo-sop-c", "url": keptURL,
	}, http.StatusOK)
	if shared.WorkflowID != "sop-a-shared" {
		t.Fatalf("visible default import: %+v", shared)
	}
	sharedLOOP, ok := st.Workflow("sop-a-shared")
	if !ok {
		t.Fatal("shared LOOP missing")
	}
	sharedLOOP.Shared = false
	if err := st.PutWorkflow(sharedLOOP); err != nil {
		t.Fatal(err)
	}
	reimported := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues/import-tapd", map[string]any{
		"projectId": "sop-c", "repositoryId": "sop-repo-sop-c", "url": keptURL,
	}, http.StatusOK)
	if reimported.WorkflowID != "sop-a-shared" {
		t.Fatalf("re-import must keep the LOOP the story already carries: %+v", reimported)
	}
	if stored, _ := st.Issue(reimported.ID); stored.WorkflowID != "sop-a-shared" {
		t.Fatalf("stored re-import lost its LOOP: %+v", stored)
	}
}

// The LOOP scope errors carry LOOP and playbook names as user data, so the
// English UI needs the server to translate them by shape: the JSON error
// writer runs before any front-end rule ever sees the message.
func TestIssueLoopScopeErrorsReadInEnglishFromAPI(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	approval := []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval", MaxAttempts: 1}}
	for _, wf := range []domain.WorkflowDefinition{
		{ID: "en-a-private", Name: "A 私有部署", ProjectID: "en-a"},
		{ID: "en-a-stale", Name: "A 取消共享", ProjectID: "en-a"},
	} {
		wf.Version, wf.SandboxProfileID, wf.Nodes = 1, "test-native", approval
		if err := st.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []domain.Project{
		{ID: "en-a", Name: "A", OwnerID: 1},
		{ID: "en-b", Name: "B", OwnerID: 1, WorkflowID: "en-a-stale", SOPPlaybooks: []domain.SOPPlaybook{{ID: "full", Name: "完整交付", Default: true, Bindings: []domain.IssueSOPBinding{{WorkflowID: "en-a-stale", Order: 1}}}}},
		{ID: "en-d", Name: "D", OwnerID: 1, WorkflowID: "en-a-stale"},
	} {
		if err := st.PutProject(p); err != nil {
			t.Fatal(err)
		}
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := New(st, e, tracker.NewService(), "", "")
	call := func(path string, body map[string]any) (int, string) {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept-Language", "en")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return rec.Code, out["error"]
	}

	if code, msg := call("/api/issues", map[string]any{
		"projectId": "en-b", "title": "explicit", "kind": "requirement", "workflowId": "en-a-private",
	}); code != http.StatusBadRequest || msg != `LOOP "A 私有部署" isn't in this project and isn't shared` {
		t.Fatalf("explicit pick: %d %q", code, msg)
	}
	if code, msg := call("/api/issues", map[string]any{
		"projectId": "en-b", "title": "playbook pick", "kind": "requirement",
	}); code != http.StatusBadRequest || msg != `LOOP "A 取消共享" in the flow "完整交付" isn't in this project and isn't shared. Adjust the flow in project settings, or choose a LOOP for the requirement` {
		t.Fatalf("playbook pick: %d %q", code, msg)
	}
	if code, msg := call("/api/issues", map[string]any{
		"projectId": "en-d", "title": "default LOOP only", "kind": "requirement",
	}); code != http.StatusBadRequest || msg != `LOOP "A 取消共享" in the flow "Default LOOP" isn't in this project and isn't shared. Adjust the flow in project settings, or choose a LOOP for the requirement` {
		t.Fatalf("default LOOP only: %d %q", code, msg)
	}
}

// newTAPDImportHandlerForProjects is newTAPDImportHandler for projects other
// than the shared "platform" one: each importing project needs its own
// project-scoped TAPD MCP server entry.
func newTAPDImportHandlerForProjects(t *testing.T, s *repo.Store, root, payload string, projects ...string) http.Handler {
	t.Helper()
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":"2024-11-05","capabilities":{},"serverInfo":{"name":"mock","version":"1"}}}`, req.ID)
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/call":
			escaped, _ := json.Marshal(payload)
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":%s}]}}`, req.ID, escaped)
		default:
			t.Fatalf("unexpected method %q", req.Method)
		}
	}))
	t.Cleanup(gateway.Close)
	for _, project := range projects {
		if err := s.PutMCPServer(domain.MCPServerDefinition{ID: "mcp-70-project-" + project, Name: "TAPD MCP", ProjectID: project, MarketID: "70", Scope: "project", Transport: "http", URL: gateway.URL, Headers: map[string]string{"Authorization": "Bearer tapd-token"}, TimeoutSec: 30}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.PutSyncConfig(domain.SyncConfig{TAPDMCPURL: gateway.URL, AutoSyncIntervalSec: 300}); err != nil {
		t.Fatal(err)
	}
	return New(s, engine.New(s, runtime.NewManager(filepath.Join(root, "workspaces"))), tracker.NewService(), "", "")
}
