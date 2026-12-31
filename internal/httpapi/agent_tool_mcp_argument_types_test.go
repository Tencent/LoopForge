package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// Exercise the native agent gateway through JSON-RPC and observe the actual
// argument payload received by a local MCP server, not just a helper call.
func TestAgentToolMCPArgumentTypes(t *testing.T) {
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
	type invocation struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	observed := make(chan invocation, 16)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params invocation      `json:"params"`
		}
		dec := json.NewDecoder(r.Body)
		dec.UseNumber()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(req.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var result any = map[string]any{}
		switch req.Method {
		case "tools/list":
			if r.URL.Path == "/tapd" {
				result = json.RawMessage(`{"tools":[{"name":"stories_get"},{"name":"proxy_execute_tool"}]}`)
			} else {
				result = json.RawMessage(`{"tools":[
					{"name":"get_page","inputSchema":{"type":"object","properties":{"id":{"type":"integer"}}}},
					{"name":"patch_page","inputSchema":{"type":"object","properties":{"id":{"type":"integer"}}}},
					{"name":"fetch","inputSchema":{"type":"object","properties":{"id":{"type":"string"}}}},
					{"name":"get_record","inputSchema":{"type":"object"}}
				]}`)
			}
		case "tools/call":
			observed <- req.Params
			if req.Params.Name == "get_page" || req.Params.Name == "patch_page" {
				if _, ok := req.Params.Arguments["id"].(json.Number); !ok {
					result = json.RawMessage(`{"isError":true,"content":[{"type":"text","text":"id must be an integer"}]}`)
					break
				}
			}
			result = json.RawMessage(`{"content":[{"type":"text","text":"accepted"}]}`)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	t.Cleanup(upstream.Close)
	servers := []domain.MCPServerDefinition{
		{ID: "docs-p", Name: "Docs", ProjectID: "platform", Scope: "project", Transport: "http", URL: upstream.URL + "/docs"},
		{ID: "tapd-p", Name: "TAPD", ProjectID: "platform", Scope: "project", MarketID: "70", Transport: "http", URL: upstream.URL + "/tapd"},
	}
	for _, server := range servers {
		if err := st.PutMCPServer(server); err != nil {
			t.Fatal(err)
		}
	}
	handler := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	call := func(t *testing.T, mode AgentToolMode, exec assistantExecMode, tool, args string) (bool, string) {
		t.Helper()
		session := &AgentToolSession{
			UserID: user.ID, ProjectID: "platform", Mode: mode, ExecMode: exec,
			ExpiresAt: time.Now().Add(time.Minute), MCPServers: servers, User: user, Final: make(chan AgentTerminalResult, 1),
		}
		if err := agentToolSessions.create(session); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": tool, "arguments": json.RawMessage(args)},
		})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/internal/agent-tools/"+session.Token+"/mcp", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		return strings.Contains(rec.Body.String(), "accepted"), rec.Body.String()
	}
	for _, tc := range []struct {
		name, tool, args, wantTool, wantArgs string
		mode                                 AgentToolMode
		exec                                 assistantExecMode
	}{
		{"integer_read", "docs_p__get_page", `{"id":2126}`, "get_page", `{"id":2126}`, AgentToolAssistant, assistantExecMode{}},
		{"long_integer_write", "docs_p__patch_page", `{"id":9007199254740993,"edits":[]}`, "patch_page", `{"id":9007199254740993,"edits":[]}`, AgentToolScheduled, assistantExecMode{AutoWrite: true, DeferSOP: true}},
		{"nested_and_other_id_fields", "docs_p__get_record", `{"id":3.5,"project_id":42,"nested":{"task_id":17,"id":true},"page_id":9}`, "get_record", `{"id":3.5,"project_id":42,"nested":{"task_id":17,"id":true},"page_id":9}`, AgentToolAssistant, assistantExecMode{}},
		{"string_id", "docs_p__fetch", `{"id":"abc-123"}`, "fetch", `{"id":"abc-123"}`, AgentToolAssistant, assistantExecMode{}},
		{"unmodified_string_and_null", "docs_p__get_record", `{"id":"  keep  ","nested":{"id":null},"flag":true}`, "get_record", `{"id":"  keep  ","nested":{"id":null},"flag":true}`, AgentToolClarify, assistantExecMode{}},
		{"tapd_long_id", "tapd__stories_get", `{"id":1010000000100001332,"workspace_id":10000000}`, "proxy_execute_tool", `{"tool_name":"stories_get","tool_args":{"id":"1010000000100001332","workspace_id":"10000000"}}`, AgentToolAssistant, assistantExecMode{}},
		{"tapd_proxy", "tapd__proxy_execute_tool", `{"tool_name":"stories_get","tool_args":{"id":1010000000100001332,"nested":{"task_id":5}}}`, "proxy_execute_tool", `{"tool_name":"stories_get","tool_args":{"id":"1010000000100001332","nested":{"task_id":"5"}}}`, AgentToolScheduled, assistantExecMode{AutoWrite: true, DeferSOP: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accepted, response := call(t, tc.mode, tc.exec, tc.tool, tc.args)
			var got invocation
			select {
			case got = <-observed:
			default:
				t.Fatalf("no upstream call: %s", response)
			}
			var want map[string]any
			dec := json.NewDecoder(strings.NewReader(tc.wantArgs))
			dec.UseNumber()
			if err := dec.Decode(&want); err != nil {
				t.Fatal(err)
			}
			if got.Name != tc.wantTool || !reflect.DeepEqual(got.Arguments, want) || !accepted {
				gotJSON, _ := json.Marshal(got.Arguments)
				t.Fatalf("upstream %s %s; want %s %s; response=%s", got.Name, gotJSON, tc.wantTool, tc.wantArgs, response)
			}
		})
	}
	t.Run("read_only_still_blocks_write", func(t *testing.T) {
		accepted, response := call(t, AgentToolAssistant, assistantReadOnlyExecMode(), "docs_p__patch_page", `{"id":2126}`)
		select {
		case got := <-observed:
			t.Fatalf("read-only call reached upstream: %+v", got)
		default:
		}
		if accepted || !strings.Contains(response, "只读模式") {
			t.Fatalf("write should be refused: %s", response)
		}
	})
}
