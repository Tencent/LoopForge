package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"agentflow/internal/domain"
)

func TestConversationRelayKeepsPendingToolCallOpen(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	release := make(chan struct{})
	const reply = `{"jsonrpc":"2.0","id":12,"result":{"ok":true}}`
	forward := func(ctx context.Context, _ string, _ json.RawMessage) (json.RawMessage, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return json.RawMessage(reply), nil
		}
	}
	url, stop, err := startConversationRelay(ctx, "test-token", forward, false)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/internal/agent-tools/test-token/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"pending-tool"}}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "application/json, text/event-stream")
	transport := &http.Transport{ResponseHeaderTimeout: 3 * time.Second}
	defer transport.CloseIdleConnections()
	resp, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		t.Fatalf("relay headers must arrive before tool completion: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("expected SSE while the tool is pending, got %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	reader := bufio.NewReader(resp.Body)
	line, err := reader.ReadString('\n')
	if err != nil || line != ": awaiting tool result\n" {
		t.Fatalf("initial heartbeat = %q, %v", line, err)
	}
	close(release)
	body, err := io.ReadAll(reader)
	if err != nil || string(body) != "\nevent: message\ndata: "+reply+"\n\n" {
		t.Fatalf("tool response = %q, %v", body, err)
	}
}

func TestKimiApprovedSubagentStreamsBeforeBufferedToolResult(t *testing.T) {
	request := json.RawMessage(`{"method":"agentflow/nativeApproval","params":{"name":"Agent","toolCallId":"kimi-call","input":{"subagent_type":"coder"}}}`)
	if line := kimiApprovedSubagent(request, json.RawMessage(`{"result":{"pending":true}}`)); line != "" {
		t.Fatalf("pending approval emitted a tool start: %s", line)
	}
	line := kimiApprovedSubagent(request, json.RawMessage(`{"result":{"allow":true}}`))
	translate := NewAgentCLITranslator(AgentCLIKimi)
	opened := strings.Join(translate(line), "\n")
	if !strings.Contains(opened, `"name":"Agent"`) || !strings.Contains(opened, `"id":"kimi-call"`) {
		t.Fatalf("approval did not open the native dispatch: %s", opened)
	}
	if duplicate := translate(line); len(duplicate) != 0 {
		t.Fatalf("duplicate tool call emitted another start: %v", duplicate)
	}
	result := strings.Join(translate(`{"role":"tool","tool_call_id":"kimi-call","content":"agent_id: child\nstatus: completed\n\nDone"}`), "\n")
	if !strings.Contains(result, `"tool_use_id":"kimi-call"`) || !strings.Contains(result, `"status":"completed"`) {
		t.Fatalf("native result did not close the same dispatch: %s", result)
	}
}

func TestConversationStdinRemapsQuotedCodexWorkspace(t *testing.T) {
	source, root := `/api/state "chat"`, `/runner/state "chat"\one`
	workspace := `/runner/workspaces "project"\two`
	payload, err := json.Marshal(map[string]any{
		"method": "thread/start", "params": map[string]string{"cwd": filepath.Join(source, "ws")},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := remapConversationStdin(string(payload)+"\n", source, root, workspace, "codex")
	var request struct {
		Params struct {
			Cwd string `json:"cwd"`
		} `json:"params"`
	}
	if err := json.Unmarshal([]byte(got), &request); err != nil || request.Params.Cwd != workspace {
		t.Fatalf("Codex frame has invalid cwd: %q, %v", got, err)
	}
}

func conversationPoll(t *testing.T, p *ConversationProcessPool, ctx context.Context, root, id string) string {
	t.Helper()
	var out strings.Builder
	var after int64
	for {
		r, err := p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "poll", ID: id, After: after}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range r.Events {
			out.WriteString(e.Message)
		}
		after = r.Sequence
		if r.Done {
			if r.Error != "" {
				t.Fatal(r.Error)
			}
			return out.String()
		}
	}
}

func TestCursorConversationLoadsSyncedRolePlugin(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	root := t.TempDir()
	pool := &ConversationProcessPool{}
	manifest := ConversationCursorRolePlugin + "/.cursor-plugin/plugin.json"
	if _, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{
		Operation: "sync",
		Files:     []ConversationFile{{Path: manifest, Data: []byte(`{"name":"loopforge-roles"}`), Mode: 0o644}},
	}, nil); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "cursor-agent")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nprintf '[%s]' \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		if !want {
			if _, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "resetAssets"}, nil); err != nil {
				t.Fatal(err)
			}
		}
		result, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{
			Operation: "start",
			Command:   &ConversationCommand{Provider: AgentCLICursor, Argv: []string{binary, "-p", "Review."}},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		out := conversationPoll(t, pool, ctx, root, result.ID)
		if strings.Contains(out, "[--plugin-dir]["+filepath.Join(root, ConversationCursorRolePlugin)+"]") != want {
			t.Fatalf("Cursor plugin arguments with role assets %t: %q", want, out)
		}
	}
}

func TestConversationProcessBidirectionalAndRootFence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	p := &ConversationProcessPool{}
	req := ConversationProcessRequest{Operation: "start", SourceRoot: "/api-state", Command: &ConversationCommand{Argv: []string{"sh", "-c", "read line; printf 'out:%s\\n' \"$line\"; printf err >&2"}, Interactive: true}}
	r, err := p.Handle(ctx, root, "", nil, req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "sync"}, nil); err == nil {
		t.Fatal("assets changed while running")
	}
	if _, err = p.Handle(ctx, root, "", nil, req, nil); err == nil {
		t.Fatal("overlapping process started")
	}
	if _, err = p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "write", ID: r.ID, SourceRoot: "/api-state", Data: "/api-state/ws/a\n"}, nil); err != nil {
		t.Fatal(err)
	}
	output := conversationPoll(t, p, ctx, root, r.ID)
	if p.Active() {
		t.Fatal("poll reported Done while the process still held its root")
	}
	if !strings.Contains(output, filepath.Join(root, "ws/a")) || !strings.Contains(output, "err") {
		t.Fatalf("duplex output: %s", output)
	}
	if _, err = p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "write", ID: r.ID, EOF: true}, nil); err != nil {
		t.Fatalf("stdin EOF after process completion: %v", err)
	}
	if _, err = p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "prepare"}, nil); err != nil {
		t.Fatal("root still reserved after completion:", err)
	}
}

func TestConversationProcessEOFAfterExit(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	pool := &ConversationProcessPool{}
	start, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{
		Operation: "start",
		Command:   &ConversationCommand{Argv: []string{"sh", "-c", "echo done"}, Interactive: true},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output := conversationPoll(t, pool, ctx, root, start.ID); strings.TrimSpace(output) != "done" {
		t.Fatalf("finished process output = %q", output)
	}
	if _, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{
		Operation: "write", ID: start.ID, EOF: true,
	}, nil); err != nil {
		t.Fatalf("close stdin after process exit: %v", err)
	}
}

func TestConversationCLIVersionPreservesOutputQuota(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	root, install := t.TempDir(), t.TempDir()
	bin := filepath.Join(install, "codebuddy")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexec awk 'BEGIN { for (i=0; i<32768; i++) print \"line\" }'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(install, "package.json"), []byte(`{"name":"@tencent-ai/codebuddy-code","version":"1.2.3"}`), 0600); err != nil {
		t.Fatal(err)
	}
	pool := &ConversationProcessPool{}
	start, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{
		Operation: "start", ReportVersion: true, Command: &ConversationCommand{Provider: "codebuddy", Argv: []string{bin}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	pool.mu.Lock()
	finished := pool.entries[start.ID].finished
	pool.mu.Unlock()
	// Leave every line unacknowledged until the buffer has filled.
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var after int64
	for {
		result, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "poll", ID: start.ID, After: after}, nil)
		if err != nil || result.Error != "" {
			t.Fatalf("poll: %+v %v", result, err)
		}
		after = result.Sequence
		if result.Done {
			if after != 32768 || result.CLIVersion != "1.2.3" || result.VersionSource != "package_metadata" {
				t.Fatalf("completion: lines=%d version=%q source=%q", after, result.CLIVersion, result.VersionSource)
			}
			return
		}
	}
}

func TestConversationProcessStopsAfterTerminalResult(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	root := t.TempDir()
	pool := &ConversationProcessPool{}
	script := `printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"result":"done"}'; exec sleep 60`
	start := time.Now()
	started, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{
		Operation: "start", Command: &ConversationCommand{Argv: []string{"sh", "-c", script}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	output := conversationPoll(t, pool, ctx, root, started.ID)
	if !strings.Contains(output, `"result":"done"`) {
		t.Fatalf("output = %q", output)
	}
	if elapsed := time.Since(start); elapsed > 6*time.Second {
		t.Fatalf("turn stayed running for %s after the terminal result", elapsed)
	}
}

func TestConversationCodeBuddyKeepsStdinOpenUntilBackgroundAgentFinishes(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	script := `#!/bin/sh
IFS= read -r prompt || exit 1
printf '%s\n' '{"type":"system","subtype":"task_started","task_type":"Agent","task_id":"agent-1"}'
printf '%s\n' '{"type":"result","result":"parent result"}'
sleep 3
IFS= read -r probe || exit 1
printf 'stdin remained open: %s\n' "$probe"
printf '%s\n' '{"type":"system","subtype":"task_notification","task_id":"agent-1","status":"completed","summary":"child receipt"}'
if IFS= read -r extra; then exit 1; fi
printf 'stdin closed after child receipt\n'
`
	pool, root, id := startTestCodeBuddyWorkspace(t, ctx, script)
	for _, write := range []ConversationProcessRequest{
		{Data: "{\"type\":\"user\"}\n"}, {EOF: true}, {Data: "probe\n"},
	} {
		write.Operation, write.ID = "write", id
		if _, err := pool.Handle(ctx, root, "", nil, write, nil); err != nil {
			t.Fatal(err)
		}
	}
	output := conversationPoll(t, pool, ctx, root, id)
	for _, want := range []string{"parent result", "stdin remained open: probe", `"summary":"child receipt"`, "stdin closed after child receipt"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in process output %q", want, output)
		}
	}
}

func TestConversationCodeBuddyClosesInputOnEarlyResumeError(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	// Resume can fail before CodeBuddy reads even the first user frame.
	script := `#!/bin/sh
printf '%s\n' '{"type":"error","error":"No conversation found with session ID: missing"}'
if IFS= read -r extra; then exit 1; fi
printf 'stdin closed after resume error\n'
`
	pool, root, id := startTestCodeBuddyWorkspace(t, ctx, script)
	output := conversationPoll(t, pool, ctx, root, id)
	for _, req := range []ConversationProcessRequest{{Data: "{\"type\":\"user\"}\n"}, {EOF: true}} {
		req.Operation, req.ID = "write", id
		if _, err := pool.Handle(ctx, root, "", nil, req, nil); err != nil {
			t.Fatalf("input relay masked the resume error: %v", err)
		}
	}
	for _, want := range []string{"No conversation found with session ID: missing", "stdin closed after resume error"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in process output %q", want, output)
		}
	}
}

func startTestCodeBuddyWorkspace(t *testing.T, ctx context.Context, script string) (*ConversationProcessPool, string, string) {
	t.Helper()
	root, workspace, install := t.TempDir(), t.TempDir(), t.TempDir()
	binary := filepath.Join(install, "codebuddy")
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", binary)
	// Exercise the workspace process path without relying on a host sandbox
	// binary. The shim executes the test CLI after the seatbelt profile.
	shim := filepath.Join(install, "seatbelt-shim")
	if err := os.WriteFile(shim, []byte("#!/bin/sh\nshift 2\nexec \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	profile := domain.SandboxProfile{Driver: domain.SandboxDriverSeatbelt}
	sandbox := &domain.RunnerSandboxSpec{Profile: profile}
	factory := func(context.Context, string) (Sandbox, func(), error) {
		return &processSandbox{driver: profile.Driver, workspace: workspace, binary: shim}, nil, nil
	}
	pool := &ConversationProcessPool{}
	start, err := pool.Handle(ctx, root, workspace, sandbox, ConversationProcessRequest{
		Operation: "start",
		Command: &ConversationCommand{Provider: "codebuddy", Interactive: true,
			Argv: []string{binary, "-p", "--input-format", "stream-json", "--output-format", "stream-json"}},
	}, nil, factory)
	if err != nil {
		t.Fatal(err)
	}
	return pool, root, start.ID
}

func TestConversationProcessCompletesDuringSlowVersionProbe(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(t.TempDir(), "codebuddy")
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then
  touch "$0.version-started"
  exec sleep 30
fi
until [ -e "$0.version-started" ]; do sleep 0.02; done
printf 'actual result\n'
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	pool := &ConversationProcessPool{}
	start, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{
		Operation: "start", ReportVersion: true, Command: &ConversationCommand{Provider: "codebuddy", Argv: []string{bin}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output := conversationPoll(t, pool, ctx, root, start.ID); output != "actual result" {
		t.Fatalf("output = %q", output)
	}
}

func TestConversationPlatformRefreshesPersistentApprovalExtensions(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	for provider, path := range map[string]string{
		AgentCLIPi:          "home/.pi/agent/extensions/loopforge-approval.ts",
		AgentCLIOpenCode:    "home/.config/opencode/plugins/loopforge-approval.js",
		AgentCLICursor:      "home/.cursor/hooks.json",
		AgentCLIAntigravity: "home/.gemini/config/hooks.json",
	} {
		t.Run(provider, func(t *testing.T) {
			root := t.TempDir()
			path = filepath.Join(root, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("stale-workspace-hook"), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			pool := &ConversationProcessPool{}
			result, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "start", Command: &ConversationCommand{Provider: provider, Argv: []string{"sh", "-c", "true"}}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			conversationPoll(t, pool, ctx, root, result.ID)
			data, err := os.ReadFile(path)
			if err != nil || len(data) == 0 || strings.Contains(string(data), "stale-workspace-hook") {
				t.Fatalf("platform start retained old workspace hook: %s: %v", data, err)
			}
			if provider == AgentCLIPi && !strings.Contains(string(data), `event.toolName==="codemode"`) {
				t.Fatal("platform process did not install concrete-tool Pi approval")
			}
		})
	}
}
func TestConversationProcessCancelUnblocksUnreadInput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	p := &ConversationProcessPool{}
	r, err := p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "start", Command: &ConversationCommand{Argv: []string{"sh", "-c", "sleep 30"}, Interactive: true}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	inputCtx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		_, err := p.Handle(inputCtx, root, "", nil, ConversationProcessRequest{Operation: "write", ID: r.ID, Data: strings.Repeat("x", 1<<20)}, nil)
		done <- err
	}()
	stop()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled input succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled input deadlocked")
	}
	if _, err = p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "stop", ID: r.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "prepare"}, nil); err != nil {
		t.Fatal(err)
	}
}
func TestConversationAssetsResetChmodAndRejectSymlink(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	p := &ConversationProcessPool{}
	syncFile := func(path string, data []byte, mode uint32) error {
		_, err := p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "sync", Files: []ConversationFile{{Path: path, Data: data, Mode: mode}}}, nil)
		return err
	}
	rel := "home/.agents/skills/test/run.sh"
	if err := syncFile(rel, []byte("#!/bin/sh\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := syncFile(rel, []byte("#!/bin/sh\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(root, rel)); err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("executable mode lost", err)
	}
	native := filepath.Join(root, "home", "history.json")
	if err := os.WriteFile(native, []byte("native"), 0600); err != nil {
		t.Fatal(err)
	}
	binary := []byte{0, 255, 42}
	if err := syncFile("attachments/a/source.pdf", binary, 0600); err != nil {
		t.Fatal(err)
	}
	prepared, err := p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "prepare"}, nil)
	if err != nil || !prepared.PromptInputFiles {
		t.Fatalf("runner must advertise staged prompt inputs: %v", err)
	}
	sourceRoot := t.TempDir()
	promptPath := filepath.Join(root, "prompt-input", "turn-1", "prompt-1.md")
	if _, err := p.Handle(ctx, root, "", nil, ConversationProcessRequest{
		Operation: "sync", SourceRoot: sourceRoot, Files: []ConversationFile{{
			Path: "prompt-input/turn-1/prompt-1.md", Rewrite: true, Mode: 0600,
			Data: []byte("Read " + filepath.Join(sourceRoot, "attachments", "source.txt")),
		}},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(promptPath); err != nil || string(data) != "Read "+filepath.Join(root, "attachments", "source.txt") {
		t.Fatalf("prompt input references were not relocated: %q, %v", data, err)
	}
	if _, err := p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "resetAssets"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
		t.Fatal("removed skill retained")
	}
	if _, err := os.Stat(promptPath); !os.IsNotExist(err) {
		t.Fatalf("staged prompt survived asset reset: %v", err)
	}
	if b, err := os.ReadFile(native); err != nil || string(b) != "native" {
		t.Fatal("native transcript changed")
	}
	if err := os.RemoveAll(filepath.Join(root, "home", ".agents")); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "home", ".agents")); err != nil {
		t.Fatal(err)
	}
	if err := syncFile(rel, []byte("bad"), 0700); err == nil {
		t.Fatal("host followed native symlink")
	}
	if _, err := os.Stat(filepath.Join(outside, "skills/test/run.sh")); !os.IsNotExist(err) {
		t.Fatal("escaped root")
	}
}
func TestConversationRewriteOnlyGeneratedInputs(t *testing.T) {
	root := t.TempDir()
	rewritten := []string{
		"current-mcp.json",
		"home/.cursor/mcp.json",
		"cursor-system.md",
		conversationPromptInputDir + "/turn-1.md",
	}
	untouched := []string{
		"home/.agents/skills/test/SKILL.md",
		"home/history.json",
		"home/.npm/_npx/transient/cache.json",
		"home/.cursor/chats/session-1/state.json",
	}
	for _, rel := range append(append([]string(nil), rewritten...), untouched...) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("http://old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Unmanaged CLI caches (e.g. home/.npm, home/.cache, home/.cursor/chats)
	// must never be walked during gateway replacement so concurrent CLI helpers
	// or broken cache symlinks cannot abort workspace handoff.
	brokenLink := filepath.Join(root, "home/.npm/_npx/missing-target")
	if err := os.Symlink(filepath.Join(root, "does-not-exist"), brokenLink); err != nil {
		t.Fatal(err)
	}
	unreadableDir := filepath.Join(root, "home/.cache/locked-helper")
	if err := os.MkdirAll(unreadableDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(unreadableDir, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(unreadableDir, 0700) })

	if err := replaceConversationGateway(root, "http://old", "http://new"); err != nil {
		t.Fatalf("replaceConversationGateway failed with unmanaged CLI cache entries: %v", err)
	}
	for _, rel := range untouched {
		b, _ := os.ReadFile(filepath.Join(root, rel))
		if string(b) != "http://old" {
			t.Fatalf("rewrote native or user asset %s", rel)
		}
	}
	for _, rel := range rewritten {
		b, _ := os.ReadFile(filepath.Join(root, rel))
		if string(b) != "http://new" {
			t.Fatalf("gateway not rebound in %s: got %q", rel, string(b))
		}
	}
}
func TestConversationGuardPathsRemainPlatformOwned(t *testing.T) {
	root := t.TempDir()
	args, err := conversationGuardMounts(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range conversationGuardFiles {
		path := filepath.Join(root, rel)
		if !strings.Contains(strings.Join(args, "\n"), path+":"+path+":ro") {
			t.Fatal("guard not readonly", rel)
		}
	}
}

func TestConversationKimiFailsClosedWithoutHookInterpreter(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	pool := &ConversationProcessPool{}
	root := t.TempDir()
	_, err := pool.Handle(context.Background(), root, "", nil, ConversationProcessRequest{
		Operation: "start", Command: &ConversationCommand{Provider: AgentCLIKimi, Argv: []string{"kimi"}},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "Python3") {
		t.Fatalf("missing interpreter did not block process: %v", err)
	}
	if _, err := pool.Handle(context.Background(), root, "", nil, ConversationProcessRequest{Operation: "prepare"}, nil); err != nil {
		t.Fatalf("failed start retained process reservation: %v", err)
	}
}

func TestConversationSlowPreparationDoesNotBlockOtherSessions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool := &ConversationProcessPool{}
	preparing, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	factory := func(ctx context.Context, _ string) (Sandbox, func(), error) {
		close(preparing)
		select {
		case <-release:
		case <-ctx.Done():
		}
		return nil, nil, ctx.Err()
	}
	root := t.TempDir()
	started := make(chan struct{})
	go func() {
		defer close(started)
		_, _ = pool.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "start", Command: &ConversationCommand{Argv: []string{"sh", "-c", "true"}}}, nil, factory)
	}()
	<-preparing
	other := t.TempDir()
	done := make(chan error, 1)
	go func() {
		_, err := pool.Handle(ctx, other, "", nil, ConversationProcessRequest{Operation: "prepare"}, nil)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("another session blocked behind slow sandbox preparation")
	}
	cancel()
	<-started
}

func TestConversationCancelledZCodeRemovesCredentialWithoutExitTrap(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	root := t.TempDir()
	binary := filepath.Join(t.TempDir(), "fake-zcode")
	// No SessionStart event; this process is killed before its wrapper exits.
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nprintf started\\n\nwhile :; do sleep 1; done\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool := &ConversationProcessPool{}
	result, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "start", Command: &ConversationCommand{Provider: AgentCLIZCode, Argv: []string{binary}, Bindings: []CredentialBinding{BindAgentCLI}, AgentCLI: AgentCLIOptions{Model: "m"}, Credentials: RunCredentials{AgentCLI: map[string]ProviderCredential{AgentCLIZCode: {APIKey: "zcode-cancellation-test-key"}}}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "home", zcodeProviderDir, "provider_config.*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one live per-call key, got %d: %v", len(files), err)
	}
	journal := filepath.Join(root, "home", zcodeProviderDir, "journal.db")
	if err := os.WriteFile(journal, []byte("keep native history"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "stop", ID: result.ID}, nil); err != nil {
		t.Fatal(err)
	}
	files, _ = filepath.Glob(filepath.Join(root, "home", zcodeProviderDir, "provider_config.*.json"))
	if len(files) != 0 {
		t.Fatal("cancelled CLI left credential files")
	}
	if data, err := os.ReadFile(journal); err != nil || string(data) != "keep native history" {
		t.Fatal("credential cleanup changed native history")
	}
}

func TestConversationProcessPollReturnsCancellation(t *testing.T) {
	for _, before := range []bool{true, false} {
		t.Run(map[bool]string{true: "before", false: "during"}[before], func(t *testing.T) {
			root := t.TempDir()
			p := &ConversationProcessPool{entries: map[string]*conversationProcess{"poll": {root: root, wake: make(chan struct{}, 1)}}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if before {
				cancel()
			} else {
				time.AfterFunc(10*time.Millisecond, cancel)
			}
			_, err := p.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "poll", ID: "poll"}, nil)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("cancelled poll returned %v", err)
			}
		})
	}
}

func TestConversationTerminalFrames(t *testing.T) {
	for _, tc := range []struct {
		provider, frame string
		want            bool
	}{
		{"codebuddy", `{"type":"error","parent_tool_use_id":null}`, true},
		{"codebuddy", `{"type":"result","parent_tool_use_id":""}`, true},
		{"codebuddy", `{"type":"result","parent_tool_use_id":"task"}`, false},
		{"codebuddy", `{"type":"result","parent_tool_use_id":42}`, false},
		{"claude-code", `{"type":"error"}`, false},
		{"cursor", `{"type":"result","parent_tool_use_id":42}`, true},
	} {
		if got := conversationStdoutTerminal(tc.provider, tc.frame); got != tc.want {
			t.Errorf("%s %q: terminal=%t", tc.provider, tc.frame, got)
		}
	}
}

func TestConversationCodeBuddyWaitsForParentAndDrainsTerminalErrors(t *testing.T) {
	for _, tc := range []struct {
		name, script, want string
	}{
		{"child result", `printf '%s\n' '{"type":"result","parent_tool_use_id":"worker","result":"child"}'
sleep 3.5
printf '%s\n' '{"type":"result","result":"parent"}'`, `"result":"parent"`},
		{"child error", `printf '%s\n' '{"type":"error","parent_tool_use_id":"worker","error":"tool closed"}'
sleep 3.5
printf '%s\n' '{"type":"result","result":"parent"}'`, `"result":"parent"`},
		{"terminal error", `printf '%s\n' '{"type":"error","error":"provider unavailable"}'
exec sleep 60`, "provider unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 9*time.Second)
			defer cancel()
			root := t.TempDir()
			pool := &ConversationProcessPool{}
			started, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{
				Operation: "start", Command: &ConversationCommand{Provider: "codebuddy", Argv: []string{"sh", "-c", tc.script}},
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			got := conversationPoll(t, pool, ctx, root, started.ID)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("missing %q in %q", tc.want, got)
			}
		})
	}
}

func TestConversationCodeBuddySilentStart(t *testing.T) {
	for _, tc := range []struct {
		name, limit, script string
		wantTimeout         bool
	}{
		{"silent", "500ms", "exec sleep 5", true},
		{"partial stderr", "500ms", "printf . >&2; sleep 1", false},
		{"no newline", "500ms", "printf .; sleep 1", false},
		{"waiting for a tool", "500ms", `echo '{"type":"system","subtype":"init"}'; sleep 1`, false},
		{"disabled", "0", "sleep 1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("AGENTFLOW_CODEBUDDY_FIRST_OUTPUT_TIMEOUT", tc.limit)
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			root := t.TempDir()
			pool := &ConversationProcessPool{}
			cmd := &ConversationCommand{Provider: "codebuddy", Argv: []string{"sh", "-c", tc.script, "codebuddy", "--output-format", "stream-json"}}
			started, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "start", Command: cmd}, nil)
			if err != nil {
				t.Fatal(err)
			}
			req := ConversationProcessRequest{Operation: "poll", ID: started.ID}
			for {
				r, err := pool.Handle(ctx, root, "", nil, req, nil)
				if err != nil {
					t.Fatal(err)
				}
				req.After = r.Sequence
				if r.Done {
					if r.NotStarted || tc.wantTimeout && !strings.Contains(r.Error, "CodeBuddy") || !tc.wantTimeout && r.Error != "" {
						t.Fatalf("not started=%t, error=%q", r.NotStarted, r.Error)
					}
					break
				}
			}
		})
	}
}

// The startup watchdog may fire while a CLI that has not read its prompt
// still owns the input pipe. The relay must leave the final timeout available
// to poll instead of failing the turn with a secondary broken pipe error.
func TestConversationCodeBuddySilentStartWhileRelayingInput(t *testing.T) {
	t.Setenv("AGENTFLOW_CODEBUDDY_FIRST_OUTPUT_TIMEOUT", "750ms")
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	pool, root := &ConversationProcessPool{}, t.TempDir()
	cmd := &ConversationCommand{Provider: "codebuddy", Interactive: true,
		Argv: []string{"sh", "-c", "exec sleep 6", "codebuddy", "--output-format", "stream-json"}}
	started, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "start", Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{strings.Repeat("x", 512<<10), "tail"} {
		if _, writeErr := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "write", ID: started.ID, Data: part}, nil); writeErr != nil {
			t.Errorf("the input relay would mask the timeout: %v", writeErr)
		}
	}
	req := ConversationProcessRequest{Operation: "poll", ID: started.ID}
	for {
		r, err := pool.Handle(ctx, root, "", nil, req, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.After = r.Sequence
		if r.Done {
			if r.NotStarted || !strings.Contains(r.Error, "CodeBuddy first output timeout") {
				t.Fatalf("not started=%t error=%q", r.NotStarted, r.Error)
			}
			break
		}
	}
}

func TestFirstProcessOutputConcurrentFinish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cmd, sink := watchFirstProcessOutput(CommandSpec{}, func(domain.TelemetryEvent) {}, time.Second, func() {
			t.Error("startup expired after output and finish")
		})
		sink(domain.TelemetryEvent{Name: "process.started"})
		go cmd.observeOutput("process.stdout", []byte("."))
		sink(domain.TelemetryEvent{Name: "process.finished"})
		synctest.Wait()
		time.Sleep(2 * time.Second)
	})
}

func TestFirstProcessOutputDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		expirations := 0
		cmd, sink := watchFirstProcessOutput(CommandSpec{}, func(domain.TelemetryEvent) {}, time.Second, func() {
			expirations++
		})
		start := domain.TelemetryEvent{Name: "process.started"}
		sink(start)
		time.Sleep(time.Second - time.Nanosecond)
		cmd.observeOutput("process.stderr", []byte("."))
		time.Sleep(time.Second)
		sink(start)
		time.Sleep(time.Second - time.Nanosecond)
		sink(domain.TelemetryEvent{Name: "process.finished"})
		time.Sleep(time.Second)
		synctest.Wait()
		if expirations != 0 {
			t.Fatalf("late timeout after output or finish: %d", expirations)
		}
		sink(start)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if expirations != 1 {
			t.Fatalf("silent retry timed out %d times", expirations)
		}
	})
}
