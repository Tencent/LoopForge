package runtime

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestGrokACPProtocolDelegatesWorkspaceAndTerminal(t *testing.T) {
	workspace, agent := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "input.txt"), []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	frames := []string{
		`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":true}}}`,
		`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"native-session","models":{"currentModelId":"grok-4.7"}}}`,
		`{"jsonrpc":"2.0","id":"read","method":"fs/read_text_file","params":{"sessionId":"native-session","path":"input.txt"}}`,
		`{"jsonrpc":"2.0","id":"write","method":"fs/write_text_file","params":{"sessionId":"native-session","path":"input.txt","content":"after"}}`,
		`{"jsonrpc":"2.0","id":"foreign","method":"fs/read_text_file","params":{"sessionId":"foreign","path":"input.txt"}}`,
		`{"jsonrpc":"2.0","id":"term","method":"terminal/create","params":{"sessionId":"native-session","command":"printf test","cwd":"."}}`,
		`{"jsonrpc":"2.0","id":"during-terminal","method":"fs/write_text_file","params":{"sessionId":"native-session","path":"input.txt","content":"unexpected"}}`,
		`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"native-session","update":{"sessionUpdate":"tool_call_update","content":[{"type":"content","content":{"type":"text","text":"tool output"}}]}}}`,
		`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"native-session","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"verified"}}}}`,
		`{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}`,
	}
	var out bytes.Buffer
	var events []domain.TelemetryEvent
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-1234-1234-123456789abc", Prompt: "edit and test"}
	var persisted string
	err := runGrokACPProtocol(context.Background(), strings.NewReader(strings.Join(frames, "\n")+"\n"), &out, workspace, agent, turn, "", func(id string) error { persisted = id; return nil }, func(ctx context.Context, _ *os.Root, _, _ string, w io.Writer) (int, error) {
		_, e := io.WriteString(w, "test")
		return 0, e
	}, func(ev domain.TelemetryEvent) { events = append(events, ev) })
	if err != nil {
		t.Fatal(err)
	}
	if persisted != "native-session" {
		t.Fatalf("native session not persisted")
	}
	data, err := os.ReadFile(filepath.Join(workspace, "input.txt"))
	if err != nil || string(data) != "after" {
		t.Fatal("file not edited by broker")
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	byID := map[string]map[string]any{}
	for _, line := range lines {
		var frame map[string]any
		if json.Unmarshal([]byte(line), &frame) != nil {
			t.Fatal("invalid frame")
		}
		if id, ok := frame["id"].(string); ok {
			byID[id] = frame
		}
	}
	if byID["read"]["result"].(map[string]any)["content"] != "before" || byID["foreign"]["error"] == nil || byID["term"]["result"] == nil || byID["during-terminal"]["error"] == nil {
		t.Fatal("RPC responses not session bound")
	}
	if len(events) == 0 || !strings.Contains(events[len(events)-1].Message, "verified") {
		t.Fatal("terminal result not emitted")
	}
}

func TestGrokACPProtocolRejectsPrematureAndForeignSession(t *testing.T) {
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-1234-1234-123456789abc", Prompt: "hello", Resume: true}
	for _, frames := range []string{
		`{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}`,
		`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":true}}}` + "\n" + `{"jsonrpc":"2.0","id":2,"result":{"sessionId":"foreign","models":{"currentModelId":"grok-4.7"}}}`,
	} {
		var out bytes.Buffer
		err := runGrokACPProtocol(context.Background(), strings.NewReader(frames+"\n"), &out, t.TempDir(), t.TempDir(), turn, "native-session", nil, func(context.Context, *os.Root, string, string, io.Writer) (int, error) { return 0, nil }, nil)
		if err == nil || strings.Contains(out.String(), `"method":"session/prompt"`) {
			t.Fatal("unsafe ACP prompt started")
		}
	}
}

func TestGrokACPProtocolCancellationClosesPipes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reader, writer := io.Pipe()
	defer writer.Close()
	defer reader.Close()
	done := make(chan error, 1)
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-1234-1234-123456789abc", Prompt: "hello"}
	workspace, agent := t.TempDir(), t.TempDir()
	go func() {
		done <- runGrokACPProtocol(ctx, reader, io.Discard, workspace, agent, turn, "", nil, func(context.Context, *os.Root, string, string, io.Writer) (int, error) { return 0, nil }, nil)
	}()
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancel returned success")
		}
	case <-time.After(time.Second):
		t.Fatal("cancel left protocol blocked reading")
	}
}

func TestGrokACPProtocolBoundsOutgoingResponses(t *testing.T) {
	workspace, agent := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "large.txt"), []byte(strings.Repeat("x", 1<<20)), 0600); err != nil {
		t.Fatal(err)
	}
	frames := []string{
		`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{}}}`,
		`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"native-session","models":{"currentModelId":"grok-4.7"}}}`,
	}
	for i := 0; i < 35; i++ {
		frames = append(frames, `{"jsonrpc":"2.0","id":"read","method":"fs/read_text_file","params":{"sessionId":"native-session","path":"large.txt"}}`)
	}
	frames = append(frames, `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"native-session","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"verified"}}}}`, `{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}`)
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-1234-1234-123456789abc", Prompt: "hello"}
	err := runGrokACPProtocol(context.Background(), strings.NewReader(strings.Join(frames, "\n")+"\n"), io.Discard, workspace, agent, turn, "", nil, func(context.Context, *os.Root, string, string, io.Writer) (int, error) { return 0, nil }, nil)
	if err == nil {
		t.Fatal("accepted unbounded outgoing data")
	}
}

func TestGrokACPProtocolCanKillWhileWaiting(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client, agentPipe := net.Pipe()
	defer client.Close()
	defer agentPipe.Close()
	_ = agentPipe.SetDeadline(time.Now().Add(2 * time.Second))
	workspace, agent := t.TempDir(), t.TempDir()
	done := make(chan error, 1)
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-1234-1234-123456789abc", Prompt: "test"}
	go func() {
		done <- runGrokACPProtocol(ctx, client, client, workspace, agent, turn, "", nil, func(ctx context.Context, _ *os.Root, _, _ string, _ io.Writer) (int, error) {
			<-ctx.Done()
			return -1, ctx.Err()
		}, nil)
	}()
	scanner := bufio.NewScanner(agentPipe)
	send := func(frame map[string]any) {
		t.Helper()
		frame["jsonrpc"] = "2.0"
		if err := json.NewEncoder(agentPipe).Encode(frame); err != nil {
			t.Fatal(err)
		}
	}
	read := func() map[string]any {
		t.Helper()
		if !scanner.Scan() {
			t.Fatalf("no ACP response: %v", scanner.Err())
		}
		var m map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	_ = read()
	send(map[string]any{"id": 1, "result": map[string]any{"protocolVersion": 1}})
	_ = read()
	send(map[string]any{"id": 2, "result": map[string]any{"sessionId": "native", "models": map[string]string{"currentModelId": "grok-4.7"}}})
	_ = read()
	send(map[string]any{"id": "create", "method": "terminal/create", "params": map[string]any{"sessionId": "native", "command": "sleep 100"}})
	term := read()["result"].(map[string]any)["terminalId"]
	ref := map[string]any{"sessionId": "native", "terminalId": term}
	send(map[string]any{"id": "wait", "method": "terminal/wait_for_exit", "params": ref})
	send(map[string]any{"id": "kill", "method": "terminal/kill", "params": ref})
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		r := read()
		if r["error"] != nil {
			t.Fatalf("RPC failed %v", r)
		}
		seen[r["id"].(string)] = true
	}
	if !seen["wait"] || !seen["kill"] {
		t.Fatal("missing wait or kill response")
	}
	send(map[string]any{"id": "release", "method": "terminal/release", "params": ref})
	_ = read()
	send(map[string]any{"method": "session/update", "params": map[string]any{"sessionId": "native", "update": map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]string{"type": "text", "text": "cancelled terminal"}}}})
	send(map[string]any{"id": 3, "result": map[string]string{"stopReason": "end_turn"}})
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("protocol did not finish")
	}
}

func TestGrokACPProtocolPropagatesFatalTeardown(t *testing.T) {
	frames := []string{
		`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}`,
		`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"native-session","models":{"currentModelId":"grok-4.7"}}}`,
		`{"jsonrpc":"2.0","id":"term","method":"terminal/create","params":{"sessionId":"native-session","command":"printf test"}}`,
		`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"native-session","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"done"}}}}`,
		`{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}`,
	}
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-1234-1234-123456789abc", Prompt: "test"}
	var events []domain.TelemetryEvent
	err := runGrokACPProtocol(context.Background(), strings.NewReader(strings.Join(frames, "\n")+"\n"), io.Discard, t.TempDir(), t.TempDir(), turn, "", nil, func(context.Context, *os.Root, string, string, io.Writer) (int, error) {
		return -1, ErrACPTerminalCleanup
	}, func(ev domain.TelemetryEvent) { events = append(events, ev) })
	if err != ErrACPTerminalCleanup {
		t.Fatalf("unverified teardown was not propagated to launcher: %v", err)
	}
	for _, ev := range events {
		if strings.Contains(ev.Message, `"type":"result"`) {
			t.Fatal("success result emitted before teardown verified")
		}
	}
}

func TestGrokACPPermissionOnlyDelegatedWrite(t *testing.T) {
	root, agent := t.TempDir(), t.TempDir()
	b, err := NewACPWorkspaceFileBroker(root, agent, "native")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	for _, tc := range []struct {
		name, params string
		allow        bool
	}{
		{"write", `{"sessionId":"native","toolCall":{"kind":"edit","rawInput":{"variant":"Write","file_path":"input.txt","content":"after"}},"options":[{"optionId":"yes","kind":"allow_once"},{"optionId":"always","kind":"allow_always"}]}`, true},
		{"foreign", `{"sessionId":"foreign","toolCall":{"kind":"edit","rawInput":{"variant":"Write","file_path":"input.txt","content":"after"}},"options":[{"optionId":"yes","kind":"allow_once"}]}`, false},
		{"escape", `{"sessionId":"native","toolCall":{"kind":"edit","rawInput":{"variant":"Write","file_path":"../secret","content":"after"}},"options":[{"optionId":"yes","kind":"allow_once"}]}`, false},
		{"hidden", `{"sessionId":"native","toolCall":{"kind":"edit","rawInput":{"variant":"Write","file_path":".env","content":"after"}},"options":[{"optionId":"yes","kind":"allow_once"}]}`, false},
		{"native exec", `{"sessionId":"native","toolCall":{"kind":"execute","rawInput":{"command":"echo test"}},"options":[{"optionId":"yes","kind":"allow_once"}]}`, false},
		{"no allow once", `{"sessionId":"native","toolCall":{"kind":"edit","rawInput":{"variant":"Write","file_path":"input.txt","content":"after"}},"options":[{"optionId":"always","kind":"allow_always"}]}`, false},
		{"unknown variant", `{"sessionId":"native","toolCall":{"kind":"edit","rawInput":{"variant":"Delete","file_path":"input.txt","content":"after"}},"options":[{"optionId":"yes","kind":"allow_once"}]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, reason := grokACPWritePermission(b, json.RawMessage(tc.params))
			if tc.allow != (reason == "") {
				t.Fatal("permission diagnostic mismatch")
			}
			if tc.allow && (got["outcome"] != "selected" || got["optionId"] != "yes") {
				t.Fatalf("allowed operation rejected: %v", got)
			}
			if !tc.allow && got["outcome"] != "cancelled" {
				t.Fatalf("unsupported operation accepted: %v", got)
			}
		})
	}
}

func TestGrokACPProtocolUsesSystemRoleMetadata(t *testing.T) {
	frames := []string{
		`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}`,
		`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"native-session","models":{"currentModelId":"grok-4.7"}}}`,
		`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"native-session","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"done"}}}}`,
		`{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}`,
	}
	var out bytes.Buffer
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-1234-1234-123456789abc", SystemPrompt: "trusted-system-policy", Prompt: "user prompt"}
	err := runGrokACPProtocol(context.Background(), strings.NewReader(strings.Join(frames, "\n")+"\n"), &out, t.TempDir(), t.TempDir(), turn, "", nil, func(context.Context, *os.Root, string, string, io.Writer) (int, error) { return 0, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var f map[string]any
		if err = json.Unmarshal([]byte(line), &f); err != nil {
			t.Fatal(err)
		}
		if f["method"] == "session/new" {
			params := f["params"].(map[string]any)
			meta, ok := params["_meta"].(map[string]any)
			if !ok || meta["systemPromptOverride"] != turn.SystemPrompt {
				t.Fatalf("system metadata missing: %v", meta)
			}
		}
		if f["method"] == "session/prompt" && strings.Contains(line, turn.SystemPrompt) {
			t.Fatal("system policy appended to user prompt")
		}
	}
}

func TestGrokACPProtocolRejectsIncompleteAndUnsafePromptResults(t *testing.T) {
	prefix := []string{`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{}}}`, `{"jsonrpc":"2.0","id":2,"result":{"sessionId":"native-session","models":{"currentModelId":"grok-4.7"}}}`}
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-4234-8234-123456789abc", Prompt: "hello"}
	for _, tc := range []struct{ reason, result, want string }{
		{"malformed", `"not-an-object"`, "malformed prompt result"},
		{"empty", `{"stopReason":"end_turn"}`, "without an assistant response"},
		{"cancelled", `{"stopReason":"cancelled"}`, "permission denial (unsupported write payload)"},
		{"max_tokens", `{"stopReason":"max_tokens"}`, "max_tokens"},
		{"unrecognized", `{"stopReason":"secret-untrusted-provider-data"}`, "unexpected stop reason"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			frames := append([]string{}, prefix...)
			if tc.reason == "cancelled" {
				frames = append(frames, `{"jsonrpc":"2.0","id":"permission","method":"session/request_permission","params":{"sessionId":"native-session","toolCall":{"kind":"edit","rawInput":{"variant":"Delete","file_path":"input.txt","content":"untrusted"}},"options":[{"kind":"allow_once","optionId":"yes"}]}}`)
			}
			frames = append(frames, `{"jsonrpc":"2.0","id":3,"result":`+tc.result+`}`)
			err := runGrokACPProtocol(t.Context(), strings.NewReader(strings.Join(frames, "\n")+"\n"), io.Discard, t.TempDir(), t.TempDir(), turn, "", nil, func(context.Context, *os.Root, string, string, io.Writer) (int, error) { return 0, nil }, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "secret-untrusted-provider-data") || strings.Contains(err.Error(), "untrusted") {
				t.Fatalf("unexpected safe diagnostic: %v", err)
			}
		})
	}
}

func TestGrokACPProtocolClassifiesRateLimitWithoutPublishingResult(t *testing.T) {
	prefix := []string{
		`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{}}}`,
		`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"native-session","models":{"currentModelId":"grok-4.7"}}}`,
		`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"native-session","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"partial answer"}}}}`,
	}
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-4234-8234-123456789abc", Prompt: "hello"}
	for _, tc := range []struct {
		name, response string
		rateLimited    bool
	}{
		{"observed-rate-limit", `{"jsonrpc":"2.0","id":3,"error":{"code":-32003,"message":"Rate limited","data":{"detail":"private-provider-payload"}}}`, true},
		{"unexpected-response-id", `{"jsonrpc":"2.0","id":4,"error":{"code":-32003,"message":"Rate limited"}}`, false},
		{"other-error-code", `{"jsonrpc":"2.0","id":3,"error":{"code":-32603,"message":"Rate limited"}}`, false},
		{"other-error-message", `{"jsonrpc":"2.0","id":3,"error":{"code":-32003,"message":"private-provider-payload"}}`, false},
		{"result-and-error", `{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"},"error":{"code":-32003,"message":"Rate limited"}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			published := false
			err := runGrokACPProtocol(t.Context(), strings.NewReader(strings.Join(append(append([]string{}, prefix...), tc.response), "\n")+"\n"), &out, t.TempDir(), t.TempDir(), turn, "", nil, func(context.Context, *os.Root, string, string, io.Writer) (int, error) {
				t.Fatal("unexpected terminal execution")
				return 1, nil
			}, func(ev domain.TelemetryEvent) {
				if conversationStdoutTerminal(ev.Message) {
					published = true
				}
			})
			if err == nil || published || strings.Contains(err.Error(), "private-provider-payload") || strings.Count(out.String(), `"method":"session/prompt"`) != 1 {
				t.Fatalf("unsafe error handling: published=%t err=%v", published, err)
			}
			if got := strings.Contains(err.Error(), "Grok ACP provider rate limit"); got != tc.rateLimited {
				t.Fatalf("rate limit classification = %t, want %t: %v", got, tc.rateLimited, err)
			}
		})
	}
}
