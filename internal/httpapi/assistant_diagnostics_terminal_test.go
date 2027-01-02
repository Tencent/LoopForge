package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/config"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// The platform stops the CLI once submit_assistant_reply is accepted. That
// stop is how a turn ends normally, not a cancellation.
func TestAssistantDiagnosticsTerminalReplyStopIsCompleted(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required for the fake CLI")
	}
	h, u := workbenchFixture(t)
	h.engine = engine.New(h.repo, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h.api = New(h.repo, h.engine, tracker.NewService(), "", "")
	server := httptest.NewServer(h.api)
	defer server.Close()
	previous := config.Current()
	endpoints := previous
	endpoints.AgentToolGateway = server.URL
	config.SetCurrent(endpoints)
	defer config.SetCurrent(previous)
	bin := filepath.Join(t.TempDir(), "codebuddy")
	script := "#!" + python + `
import json, sys, time, urllib.request
args = sys.argv[1:]
url = json.load(open(args[args.index('--mcp-config') + 1]))['mcpServers']['agentflow_session']['url']
print(json.dumps({'type':'assistant','message':{'id':'m1','content':[{'type':'tool_use','id':'call-1','name':'mcp__agentflow_session__submit_assistant_reply','input':{}}]}}), flush=True)
call = {'jsonrpc':'2.0','id':1,'method':'tools/call','params':{'name':'submit_assistant_reply','arguments':{'message':'已整理需求，确认后保存。','drafts':[{'tool':'issues_save','body':{'projectId':'workbench','title':'诊断状态'}}]}}}
req = urllib.request.Request(url, json.dumps(call).encode(), {'Content-Type':'application/json'})
result = json.load(urllib.request.urlopen(req, timeout=5))['result']
assert not result.get('isError'), result
time.sleep(30)
`
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	c, rec := workbenchContext(u, "POST", "/api/assistant/generations", bytes.NewBufferString(`{"projectId":"workbench","sessionId":"terminal-diag-chat","messages":[{"role":"user","content":"整理一个需求草稿"}]}`))
	h.startGeneration(c)
	if rec.Code != 202 {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	g := waitGeneration(t, h, u.ID, "terminal-diag-chat", func(g domain.AssistantGeneration) bool {
		return g.Status != "" && g.Status != "running"
	}, 20*time.Second)
	if g.Status != "completed" {
		t.Fatalf("terminal reply did not complete the turn: %+v", g)
	}
	report, ok := h.repo.AssistantDiagnostics(u.ID, "terminal-diag-chat", g.ID)
	if !ok {
		t.Fatal("missing diagnostics")
	}
	raw, _ := json.MarshalIndent(report, "", "  ")
	if report.Status != "completed" || report.Error != "" || report.Assessment == nil || report.Assessment.Outcome != "completed" {
		t.Fatalf("diagnostics contradict the completed turn: %s", raw)
	}
	if len(report.Attempts) == 0 {
		t.Fatalf("missing CLI attempt: %s", raw)
	}
	for _, attempt := range report.Attempts {
		if attempt.Status != "completed" || attempt.Error != "" {
			t.Fatalf("terminal stop recorded as %q (%q): %s", attempt.Status, attempt.Error, raw)
		}
	}
	if len(report.Tools) != 2 {
		t.Fatalf("expected the CLI and gateway records of the terminal tool: %s", raw)
	}
	for _, tool := range report.Tools {
		if tool.Status != "completed" || tool.FinishedAt == nil {
			t.Fatalf("terminal tool left %q after the reply was accepted: %s", tool.Status, raw)
		}
	}
	if strings.Contains(string(raw), "context canceled") || strings.Contains(string(raw), `"cli.cancelled"`) || strings.Contains(string(raw), "未收到结束记录") {
		t.Fatalf("terminal stop reported as cancellation: %s", raw)
	}
}
