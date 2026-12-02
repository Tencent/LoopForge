package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Exercise the complete candidate protocol with the real terminal backend,
// using a deterministic synthetic agent rather than an unverified CLI.
func TestGrokACPProtocolWorkspaceSandboxLive(t *testing.T) {
	if os.Getenv("LOOPFORGE_ACP_TERMINAL_LIVE_TEST") != "1" {
		t.Skip("requires explicit sandbox live-test opt-in")
	}
	workspace, agent := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "input.txt"), []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".env"), []byte("synthetic-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client, peer := net.Pipe()
	defer client.Close()
	defer peer.Close()
	_ = peer.SetDeadline(time.Now().Add(18 * time.Second))
	done := make(chan error, 1)
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-1234-1234-123456789abc", Prompt: "edit and test"}
	go func() {
		done <- runGrokACPProtocol(ctx, client, client, workspace, agent, turn, "", nil, RunACPWorkspaceTerminal, nil)
	}()
	scanner := bufio.NewScanner(peer)
	send := func(frame map[string]any) {
		t.Helper()
		frame["jsonrpc"] = "2.0"
		if err := json.NewEncoder(peer).Encode(frame); err != nil {
			t.Fatal(err)
		}
	}
	read := func() map[string]any {
		t.Helper()
		if !scanner.Scan() {
			t.Fatalf("no ACP response: %v", scanner.Err())
		}
		var frame map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &frame); err != nil {
			t.Fatal(err)
		}
		return frame
	}
	call := func(method string, params map[string]any) map[string]any {
		t.Helper()
		params["sessionId"] = "native"
		send(map[string]any{"id": method, "method": method, "params": params})
		res := read()
		if res["id"] != method || res["error"] != nil {
			t.Fatalf("RPC failed: %v", res)
		}
		result, _ := res["result"].(map[string]any)
		return result
	}
	_ = read()
	send(map[string]any{"id": 1, "result": map[string]any{"protocolVersion": 1}})
	_ = read()
	send(map[string]any{"id": 2, "result": map[string]any{"sessionId": "native", "models": map[string]string{"currentModelId": "grok-4.7"}}})
	_ = read()
	if got := call("fs/read_text_file", map[string]any{"path": "input.txt"})["content"]; got != "before" {
		t.Fatalf("read = %v", got)
	}
	call("fs/write_text_file", map[string]any{"path": "input.txt", "content": "after"})
	id := call("terminal/create", map[string]any{"command": "set -e; cat input.txt; test ! -e .env; test ! -e /home; echo ephemeral > input.txt; printf sandbox-pass"})["terminalId"]
	if id == nil {
		t.Fatal("missing terminal ID")
	}
	ref := map[string]any{"terminalId": id}
	if got := call("terminal/wait_for_exit", ref)["exitCode"]; got != float64(0) {
		t.Fatalf("exit = %v; output = %v", got, call("terminal/output", ref))
	}
	if got := call("terminal/output", ref)["output"]; got != "aftersandbox-pass" {
		t.Fatalf("output = %v", got)
	}
	call("terminal/release", ref)
	if got := call("fs/read_text_file", map[string]any{"path": "input.txt"})["content"]; got != "after" {
		t.Fatalf("sandbox mutated workspace: %v", got)
	}
	send(map[string]any{"method": "session/update", "params": map[string]any{"sessionId": "native", "update": map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]string{"type": "text", "text": "verified"}}}})
	send(map[string]any{"id": 3, "result": map[string]string{"stopReason": "end_turn"}})
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("protocol did not complete")
	}
}
