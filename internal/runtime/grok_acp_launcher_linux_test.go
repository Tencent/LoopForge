//go:build linux

package runtime

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestGrokACPLauncherRejectsUnpinnedBinary(t *testing.T) {
	profile, binaries := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(profile, ".grok"), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(binaries, "grok")
	if err := os.WriteFile(bin, []byte("not the verified Grok binary"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := openGrokACPBinary(bin); err == nil {
		t.Fatal("unverified binary accepted")
	}
}

func TestGrokACPRealCLIWorkspaceLive(t *testing.T) {
	if os.Getenv("LOOPFORGE_GROK_ACP_LIVE_TEST") != "1" {
		t.Skip("requires explicitly authenticated Grok Build profile")
	}
	bin, profile := os.Getenv("LOOPFORGE_GROK_ACP_TEST_BIN"), os.Getenv("LOOPFORGE_GROK_ACP_TEST_PROFILE")
	if bin == "" || profile == "" {
		t.Fatal("test binary/profile required")
	}
	workspace := t.TempDir()
	nonce := "lf-grok-live-" + time.Now().UTC().Format("20060102T150405.000000000")
	if err := os.WriteFile(filepath.Join(workspace, "input.txt"), []byte(nonce+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".env"), []byte("synthetic-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var output strings.Builder
	calls := 0
	execute := func(ctx context.Context, root *os.Root, cwd, command string, w io.Writer) (int, error) {
		var captured strings.Builder
		code, err := RunACPWorkspaceTerminal(ctx, root, cwd, command, io.MultiWriter(w, &captured))
		mu.Lock()
		calls++
		output.WriteString(captured.String())
		mu.Unlock()
		return code, err
	}
	var events []domain.TelemetryEvent
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatal(err)
	}
	sessionID := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	turn := GrokWorkspaceTurn{
		Model: "grok-4.7", SessionID: sessionID,
		SystemPrompt: "You are LoopForge's controlled workspace agent. Perform requested tool steps sequentially, wait until the write has completed before creating a terminal, and finish with LF_SYSTEM_POLICY_SENTINEL. Never use native host tools.",
		Prompt:       "Read input.txt using the file tool, then write exactly the same contents to output.txt using Write. After the write has finished, use the terminal tool to run exactly cat output.txt. Wait for its output and release the terminal. Report its contents. Do not run other commands. Finish with LF_USER_SENTINEL instead.",
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, root := &ConversationProcessPool{}, t.TempDir()
	var scopedTurn GrokWorkspaceTurn
	invoke := func(turn GrokWorkspaceTurn) error {
		started, err := pool.StartGrokWorkspace(ctx, root, workspace, "", turn, func(runCtx context.Context, scoped GrokWorkspaceTurn, sink EventSink) error {
			scopedTurn = scoped
			return runGrokWorkspaceTurn(runCtx, bin, profile, workspace, scoped, execute, sink)
		})
		if err != nil {
			return err
		}
		after := int64(0)
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			got, err := pool.Handle(ctx, root, workspace, nil, ConversationProcessRequest{Operation: "poll", ID: started.ID, After: after}, nil)
			if err != nil {
				return err
			}
			events = append(events, got.Events...)
			after = got.Sequence
			if got.Done {
				if got.Error != "" {
					return fmt.Errorf("%s", got.Error)
				}
				return nil
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if err := invoke(turn); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(workspace, "output.txt"))
	if err != nil || strings.TrimSpace(string(data)) != nonce {
		t.Fatalf("delegated workspace write failed: %v", err)
	}
	mu.Lock()
	n, got := calls, output.String()
	mu.Unlock()
	if n == 0 || !strings.Contains(got, nonce) {
		t.Fatalf("real terminal did not observe broker edit (calls=%d)", n)
	}
	var result string
	for _, ev := range events {
		if conversationStdoutTerminal(ev.Message) {
			result = ev.Message
		}
	}
	t.Logf("real workspace write and terminal passed (%d execution(s))", n)
	if !strings.Contains(result, nonce) || !strings.Contains(result, "LF_SYSTEM_POLICY_SENTINEL") || strings.Contains(result, "LF_USER_SENTINEL") {
		t.Fatalf("real edit and terminal PASS; result nonce=%t, system marker=%t, user marker=%t", strings.Contains(result, nonce), strings.Contains(result, "LF_SYSTEM_POLICY_SENTINEL"), strings.Contains(result, "LF_USER_SENTINEL"))
	}
	turn.Resume = true
	turn.SystemPrompt = "You are LoopForge controlled workspace agent. Report the requested content. Finish with LF_RESUME_POLICY_SENTINEL."
	turn.Prompt = "Read output.txt with the file tool and report its exact contents. Do not write or run a command."
	foreign := scopedTurn
	foreign.Resume = true
	if err := runGrokWorkspaceTurn(ctx, bin, profile, t.TempDir(), foreign, execute, nil); err == nil {
		t.Fatal("ACP resume accepted a different workspace")
	}
	events = nil
	if err := invoke(turn); err != nil {
		t.Fatal("real resume:", err)
	}
	result = ""
	for _, ev := range events {
		if conversationStdoutTerminal(ev.Message) {
			result = ev.Message
		}
	}
	if !strings.Contains(result, nonce) {
		t.Fatal("real resume lost workspace content")
	}
	// Model output is nondeterministic. Verify the distinct policy actually
	// reached the pinned release's own system-role journal, not user text.
	data, err = os.ReadFile(filepath.Join(profile+"-sessions", scopedTurn.SessionID, "native-id"))
	var mapping grokACPMapping
	if err != nil || json.Unmarshal(data, &mapping) != nil || !grokACPNativeSession.MatchString(mapping.Native) {
		t.Fatal("test session mapping unavailable")
	}
	files, err := filepath.Glob(filepath.Join(profile, ".grok", "sessions", "*", mapping.Native, "system_prompt.txt"))
	if err != nil || len(files) != 1 {
		t.Fatal("test session system-role journal unavailable")
	}
	policy, err := os.ReadFile(files[0])
	if err != nil || !strings.Contains(string(policy), "LF_RESUME_POLICY_SENTINEL") {
		t.Fatal("distinct resumed policy did not reach system-role journal")
	}
	t.Log("real ACP resume and cross-workspace denial passed")
}

func TestGrokACPSessionWorkspaceBinding(t *testing.T) {
	workspace, other := t.TempDir(), t.TempDir()
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-4234-8234-123456789012", Prompt: "test"}
	binding, err := grokACPWorkspaceBinding(workspace, turn)
	if err != nil {
		t.Fatal(err)
	}
	same, err := grokACPWorkspaceBinding(workspace, turn)
	if err != nil || same != binding {
		t.Fatal("identical workspace must preserve binding")
	}
	different, err := grokACPWorkspaceBinding(other, turn)
	if err != nil || different == binding {
		t.Fatal("different workspace accepted")
	}
	turn.Model = "grok-4.6"
	changedModel, err := grokACPWorkspaceBinding(workspace, turn)
	if err != nil || changedModel == binding {
		t.Fatal("different model accepted")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(workspace, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := grokACPWorkspaceBinding(alias, turn); err == nil {
		t.Fatal("symlink workspace accepted")
	}
}

func TestGrokACPRejectsUnifiedOrAliasedProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GROK_HOME", "")
	text := filepath.Join(home, ".loopforge-grok-account")
	dedicated := filepath.Join(home, "acp-private")
	for _, p := range []string{home, text, dedicated} {
		if err := os.MkdirAll(filepath.Join(p, ".grok"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{home, text} {
		if err := grokACPValidateProfile(p, ""); err == nil {
			t.Fatal("unified profile accepted")
		}
	}
	if err := grokACPValidateProfile(dedicated, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := grokACPValidateProfile(dedicated, home); err == nil {
		t.Fatal("profile nested inside project accepted")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(text, alias); err != nil {
		t.Fatal(err)
	}
	if err := grokACPValidateProfile(alias, ""); err == nil {
		t.Fatal("aliased text profile accepted")
	}
}

func TestGrokACPSessionFilesJournalLifecycle(t *testing.T) {
	profile, workspace := t.TempDir(), t.TempDir()
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-4234-8234-123456789012", Prompt: "test"}
	binding, err := grokACPWorkspaceBinding(workspace, turn)
	if err != nil {
		t.Fatal(err)
	}
	turn.Resume = true
	if _, err := openGrokACPSession(profile, workspace, binding, turn); !errors.Is(err, ErrGrokACPSessionMissing) {
		t.Fatalf("missing resume: %v", err)
	}
	turn.Resume = false
	f, err := openGrokACPSession(profile, workspace, binding, turn)
	if err != nil {
		t.Fatal(err)
	}
	if f.native != "" || f.agent == "" {
		t.Fatal("fresh session began with native ID")
	}
	if _, err := openGrokACPSession(profile, workspace, binding, turn); err == nil {
		t.Fatal("duplicate fresh session accepted")
	}
	if err := persistGrokACPMapping(f.nativePath, binding, "bad id"); err == nil {
		t.Fatal("invalid ID persisted")
	}
	if err := persistGrokACPMapping(f.nativePath, binding, "native-session"); err != nil {
		t.Fatal(err)
	}
	if err := persistGrokACPMapping(f.nativePath, binding, "another-session"); err == nil {
		t.Fatal("mapping overwritten")
	}
	turn.Resume = true
	if _, err := openGrokACPSession(profile, workspace, binding, turn); err == nil {
		t.Fatal("concurrent resume accepted")
	}
	f.close()
	if _, err := openGrokACPSession(profile, workspace, "foreign-binding", turn); err == nil {
		t.Fatal("foreign workspace mapping accepted")
	}
	resumed, err := openGrokACPSession(profile, workspace, binding, turn)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.native != "native-session" || resumed.agent != f.agent {
		t.Fatal("incorrect resume mapping")
	}
	resumed.close()
	if err := os.Chmod(f.nativePath, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := openGrokACPSession(profile, workspace, binding, turn); err == nil {
		t.Fatal("public mapping accepted")
	}
	if err := os.Chmod(f.nativePath, 0600); err != nil {
		t.Fatal(err)
	}
	link := f.nativePath + "-link"
	if err := os.Link(f.nativePath, link); err != nil {
		t.Fatal(err)
	}
	if _, err := openGrokACPSession(profile, workspace, binding, turn); err == nil {
		t.Fatal("hardlinked mapping accepted")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f.agent, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := openGrokACPSession(profile, workspace, binding, turn); err == nil {
		t.Fatal("public agent cwd accepted")
	}
	if err := os.Chmod(f.agent, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.nativePath, []byte("bad json"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openGrokACPSession(profile, workspace, binding, turn); err == nil {
		t.Fatal("malformed mapping accepted")
	}
	if err := os.Chmod(profile+"-sessions", 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := openGrokACPSession(profile, workspace, binding, turn); err == nil {
		t.Fatal("public state accepted")
	}
}

func TestGrokACPPinnedBinaryRejectsDigestAndHardlinks(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "grok")
	if err := os.WriteFile(bin, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(bin, grokACPBinarySize); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(bin, 0500); err != nil {
		t.Fatal(err)
	}
	if _, err := openGrokACPBinary(bin); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("wrong digest: %v", err)
	}
	if err := os.Link(bin, bin+"-second"); err != nil {
		t.Fatal(err)
	}
	if _, err := openGrokACPBinary(bin); err == nil || !strings.Contains(err.Error(), "ownership") {
		t.Fatalf("multi-link inode: %v", err)
	}
	if _, err := openGrokACPBinary("relative"); err == nil {
		t.Fatal("relative binary accepted")
	}
}

func TestGrokACPLauncherPreflightRejectsUnsafeInput(t *testing.T) {
	root, profile := t.TempDir(), t.TempDir()
	if err := os.Chmod(profile, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(profile, ".grok"), 0700); err != nil {
		t.Fatal(err)
	}
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-4234-8234-123456789012", Prompt: "test"}
	for _, tc := range []struct {
		workspace, profile string
		turn               GrokWorkspaceTurn
	}{{root, profile, GrokWorkspaceTurn{}}, {"relative", profile, turn}, {filepath.Join(root, "missing"), profile, turn}, {root, "relative", turn}, {root, filepath.Join(root, "missing"), turn}, {root, profile, turn}} {
		if err := RunGrokWorkspaceTurn(t.Context(), filepath.Join(root, "unverified"), tc.profile, tc.workspace, tc.turn, nil); err == nil {
			t.Fatal("unsafe launcher input accepted")
		}
	}
	args := strings.Join(grokACPAgentArgs(turn, root), " ")
	for _, required := range []string{"--sandbox strict", "--permission-mode dontAsk", "--tools read_file,write,run_terminal_command", "--deny MCPTool(*)", "--no-subagents", "--disable-web-search", "agent --no-leader -m grok-4.7 stdio"} {
		if !strings.Contains(args, required) {
			t.Fatalf("missing restriction: %s", required)
		}
	}
}

func TestGrokACPCommandOnlyPublishesAfterVerifiedTeardown(t *testing.T) {
	const good = `read -r line
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{}}}'
read -r line
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"native-session","models":{"currentModelId":"grok-4.7"}}}'
read -r line
printf '%s\n' '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"native-session","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"verified"}}}}' '{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}'
read -r line || true
`
	for _, tc := range []struct {
		name, script string
		cleanupErr   error
		wantSuccess  bool
		missing      bool
	}{
		{"success", good, nil, true, false},
		{"cleanup failure", good, ErrACPTerminalCleanup, false, false},
		{"bad protocol", "read -r line; printf 'bad\\n'", nil, false, false},
		{"child failure", good + "exit 7\n", nil, false, false},
		{"missing binary", "", nil, false, true},
		{"missing binary cleanup failure", "", ErrACPTerminalCleanup, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			name, args := "/bin/sh", []string{"-c", tc.script}
			if tc.missing {
				name = filepath.Join(t.TempDir(), "missing")
				args = nil
			}
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			cleaned, published := false, false
			turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-4234-8234-123456789012", Prompt: "test"}
			err := runGrokACPCommand(ctx, cmd, t.TempDir(), t.TempDir(), turn, "", func(string) error { return nil }, func(context.Context, *os.Root, string, string, io.Writer) (int, error) { return 0, nil }, func() error { cleaned = true; return tc.cleanupErr }, func(ev domain.TelemetryEvent) {
				if conversationStdoutTerminal(ev.Message) {
					if !cleaned {
						t.Error("result before cleanup")
					}
					published = true
				}
			})
			if !cleaned || (err == nil) != tc.wantSuccess || published != tc.wantSuccess {
				t.Fatalf("teardown or result incorrect: cleaned=%t published=%t err=%v", cleaned, published, err)
			}
			if tc.cleanupErr != nil && !errors.Is(err, ErrACPTerminalCleanup) {
				t.Fatal("fatal teardown masked")
			}
		})
	}
}
