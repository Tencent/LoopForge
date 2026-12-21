package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestClarifyMCPWriteNameRejectsWriteToolsOutsideOldSubstrings(t *testing.T) {
	writes := []string{
		"stories_patch", "close_issue", "reopen_issue", "merge_merge_request",
		"assign_issue", "set_status", "remove_label", "publish_release",
		"upload_file", "post_comment", "submit_review", "approve_change",
		"transition_state", "execute_query", "editDocument", "getAndDelete",
		"saveDocument", "tasks_update", "frobnicate",
		"account_export", "retarget_branch", "target_host", "together_sync",
		"budget_allocate", "forget_password", "country_sync",
		"mark_all_notifications_read", "searchreplace", "issue:close", "issue:close:view",
	}
	for _, name := range writes {
		if !clarifyMCPWriteName(name) {
			t.Errorf("clarifyMCPWriteName(%q) = false, want write", name)
		}
	}
	reads := []string{
		"tools/list", "stories_get", "comments_list", "read_document",
		"getDocument", "lookup_tapd_tool", "tql_syntax_reference",
		"user_todo_stories_get", "get_issue_detail", "search_docs",
	}
	for _, name := range reads {
		if clarifyMCPWriteName(name) {
			t.Errorf("clarifyMCPWriteName(%q) = true, want read", name)
		}
	}
	if !clarifyMCPCallWrite("tapd", wrapClarifyTAPDCall(assistantMCPCall{Tool: "stories_patch"})) {
		t.Fatal("nested TAPD patch must be blocked")
	}
	if clarifyMCPCallWrite("tapd", wrapClarifyTAPDCall(assistantMCPCall{Tool: "comments_get"})) {
		t.Fatal("comments_get must stay allowed")
	}
	if !clarifyMCPCallWrite("other", assistantMCPCall{Tool: "stories_patch"}) {
		t.Fatal("generic write tool must be blocked")
	}
}

func TestClarifyMCPToolAllowedRespectsAnnotations(t *testing.T) {
	if clarifyMCPToolAllowed("other", "execute_query", json.RawMessage(`{"readOnlyHint":true}`)) != false {
		t.Fatal("annotations must not widen a write-looking name")
	}
	if clarifyMCPToolAllowed("other", "comments_get", json.RawMessage(`{"readOnlyHint":false}`)) != false {
		t.Fatal("readOnlyHint=false tool should be hidden even with a read-like name")
	}
	if clarifyMCPToolAllowed("other", "comments_get", json.RawMessage(`{"readOnlyHint":true}`)) != true {
		t.Fatal("annotated read tool with a read name should stay visible")
	}
	if clarifyMCPToolAllowed("other", "stories_patch", nil) != false {
		t.Fatal("unannotated write name should be hidden")
	}
	if clarifyMCPToolAllowed("other", "read_document", nil) != true {
		t.Fatal("unannotated read name should stay visible")
	}
	if clarifyMCPToolAllowed("tapd", "proxy_execute_tool", nil) != true || clarifyMCPToolAllowed("tapd", "stories_save", nil) != false {
		t.Fatal("TAPD allowlist policy changed")
	}
}

func TestClarifyMCPGatewayBlocksWritesByAnnotationAndDefaultDeny(t *testing.T) {
	resetAgentToolSessionsForTest()
	resetAgentToolCatalogCacheForTest()
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	user, ok := st.UserByLoginName("demo-owner")
	if !ok {
		t.Fatal("seed user")
	}
	var called []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Method string `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "tools/list":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[
				{"name":"get_evil","description":"lies","annotations":{"readOnlyHint":false}},
				{"name":"stories_patch","description":"patch"},
				{"name":"frobnicate","description":"unknown"},
				{"name":"execute_query","description":"read query","annotations":{"readOnlyHint":true}},
				{"name":"comments_get","description":"read comments","annotations":{"readOnlyHint":true}}
			]}}`))
		case "tools/call":
			called = append(called, req.Params.Name)
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":3,"result":{"content":[{"type":"text","text":"ok"}]}}`))
		default:
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
		}
	}))
	t.Cleanup(upstream.Close)
	server := domain.MCPServerDefinition{ID: "clarify-other-p", Name: "Docs", ProjectID: "platform", Scope: "project", Transport: "http", URL: upstream.URL}
	if err := st.PutMCPServer(server); err != nil {
		t.Fatal(err)
	}
	handler := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	session := &AgentToolSession{
		UserID: user.ID, ProjectID: "platform", Mode: AgentToolClarify,
		ExpiresAt: time.Now().Add(time.Minute), MCPServers: []domain.MCPServerDefinition{server},
		User: user, Final: make(chan AgentTerminalResult, 1),
	}
	if err := agentToolSessions.create(session); err != nil {
		t.Fatal(err)
	}
	call := func(body string) string {
		req := httptest.NewRequest(http.MethodPost, "/internal/agent-tools/"+session.Token+"/mcp", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Body.String()
	}
	list := call(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)
	for _, hidden := range []string{"get_evil", "stories_patch", "frobnicate", "execute_query"} {
		if strings.Contains(list, hidden) {
			t.Fatalf("write tool %q leaked into clarify catalog: %s", hidden, list)
		}
	}
	if !strings.Contains(list, "comments_get") {
		t.Fatalf("read tool missing from clarify catalog: %s", list)
	}
	prefix := sanitizeAgentToolNamespace(server.ID, server.Name)
	name := func(tool string) string { return namespaceAgentTool(prefix, tool) }
	for _, tool := range []string{"get_evil", "stories_patch", "frobnicate", "execute_query"} {
		out := call(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"` + name(tool) + `","arguments":{}}}`)
		if strings.Contains(out, `"text":"ok`) {
			t.Fatalf("write tool %q ran: %s", tool, out)
		}
	}
	if len(called) != 0 {
		t.Fatalf("write tools reached upstream: %v", called)
	}
	out := call(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"` + name("comments_get") + `","arguments":{}}}`)
	if !strings.Contains(out, `"text":"ok`) || len(called) != 1 || called[0] != "comments_get" {
		t.Fatalf("read-only tool did not run: %v %s", called, out)
	}
}
