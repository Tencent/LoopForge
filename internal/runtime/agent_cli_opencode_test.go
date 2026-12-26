package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestOpenCodeVariantFollowsExecutingBinary(t *testing.T) {
	for _, tc := range []struct {
		name, version, effort, model string
		variant                      bool
	}{
		{"v1", "1.19.6", "high", "agentflow/fixture-model", true},
		{"v2", "opencode v2.4.4", "high", "agentflow/fixture-model#high", false},
		{"unknown", "no version", "high", "agentflow/fixture-model", true},
		{"no effort", "opencode v2.4.4", "", "agentflow/fixture-model", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			versionMarker := filepath.Join(workspace, "version-probe")
			binary := filepath.Join(workspace, "opencode")
			script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = --version ]; then
  test -z "$AGENTFLOW_CLI_API_KEY" && test "$HOME" = "$TMPDIR" && test . -ef "$HOME" || exit 8
  touch %q
  printf '%%s\n' %q
  exit 0
fi
test "$AGENTFLOW_CLI_API_KEY" = fixture-key || exit 9
printf '%%s\n' "$@"
`, versionMarker, tc.version)
			if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}

			command := AgentCLICommand(AgentCLIOpenCode, AgentCLICommandOptions{
				Binary: binary, Model: "fixture-model", Effort: tc.effort, Resume: "ses_fixture",
				Prompt: "--variant", ImagePaths: []string{"file.png"},
			}).WithPrivateHomeDir(filepath.Join(workspace, "home"))
			command.CredentialBindings = []CredentialBinding{BindAgentCLI}
			credentials := RunCredentials{AgentCLI: map[string]ProviderCredential{
				AgentCLIOpenCode: {APIKey: "fixture-key", BaseURL: "https://example.test"},
			}}
			output, err := ExecuteLocalCommand(t.Context(), workspace, command, credentials, nil)
			if err != nil {
				t.Fatalf("execute: %v: %s", err, output)
			}
			want := []string{"run", "--format", "json", "--thinking", "-m", tc.model, "-s", "ses_fixture"}
			if tc.variant {
				want = append(want, "--variant", tc.effort)
			}
			want = append(want, "--file", "file.png", "--", "--variant")
			if got := strings.Split(strings.TrimSpace(output), "\n"); !slices.Equal(got, want) {
				t.Fatalf("argv = %q, want %q", got, want)
			}
			_, err = os.Stat(versionMarker)
			if probed := err == nil; probed != (tc.effort != "") {
				t.Fatalf("version probed = %v for effort %q, stat error = %v", probed, tc.effort, err)
			}
		})
	}
}

func TestDockerOpenCodeVariantProbesCommandPath(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "docker-args")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("OPENCODE_TEST_DOCKER_ARGS", log)
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(`#!/bin/sh
printf '%s\n' "$@" > "$OPENCODE_TEST_DOCKER_ARGS"
printf 'opencode v2.4.4\n'
`), 0700); err != nil {
		t.Fatal(err)
	}
	sandbox := &dockerSandbox{name: "loopforge-opencode-test", profile: domain.SandboxProfile{
		Environment: map[string]string{"PATH": "/image/bin", "SECRET_FIXTURE": "profile-secret"},
	}}
	command := AgentCLICommand(AgentCLIOpenCode, AgentCLICommandOptions{Binary: "/mounted/opencode", Model: "fixture", Effort: "high"})
	command.WorkingDir = "/conversation/ws"
	command.environment = map[string]string{"PATH": "/selected/bin", agentCLIKeyEnv: "fixture-key"}
	command = prepareOpenCodeCommand(command, func() string { return sandbox.openCodeVersion(t.Context(), command, "/fallback/bin") })
	if !slices.Contains(command.Argv, "agentflow/fixture#high") || slices.Contains(command.Argv, "--variant") {
		t.Fatalf("argv = %q", command.Argv)
	}
	args, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, wanted := range []string{"PATH=/selected/bin", "AGENTFLOW_RUNTIME_CLI_PATH=/fallback/bin", "loopforge-opencode-test", "/conversation/ws", "/mounted/opencode"} {
		if !strings.Contains(string(args), wanted+"\n") {
			t.Errorf("probe missing %q\n%s", wanted, args)
		}
	}
	if strings.Contains(string(args), "fixture-key") || strings.Contains(string(args), "profile-secret") {
		t.Fatalf("probe joined credentials into Docker arguments:\n%s", args)
	}
}

func TestOpenCodeV2ConversationKeepsApprovalEvenWithoutVariant(t *testing.T) {
	for _, version := range []string{"1.19.6", "2.4.4"} {
		t.Run(version, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "home"), 0700); err != nil {
				t.Fatal(err)
			}
			command := AgentCLICommand(AgentCLIOpenCode, AgentCLICommandOptions{Model: "fixture", Prompt: "reply", Chat: true})
			original, err := InstallConversationApproval(root, AgentCLIOpenCode, command)
			if err != nil {
				t.Fatal(err)
			}
			command = prepareOpenCodeCommand(original, func() string { return version })
			if version == "2.4.4" {
				if !slices.Contains(command.Argv, "--standalone") || command.environment[openCodeApprovalVersionEnv] != "2" {
					t.Fatalf("V2 must start with fresh server and V2 approval hook: %q %q", command.Argv, command.environment)
				}
			} else if !slices.Equal(command.Argv, original.Argv) || command.environment[openCodeApprovalVersionEnv] != "1" {
				t.Fatalf("V1 turn changed: %q %q", command.Argv, command.environment)
			}
			if !slices.Contains(command.Argv, "agentflow/fixture") || slices.Contains(command.Argv, "--variant") {
				t.Fatalf("unexpected variant: %q", command.Argv)
			}
		})
	}
}

func newTestOpenCodeObserver(t *testing.T) (*ProtocolObserver, *[]domain.TelemetryEvent, func(string)) {
	t.Helper()
	var events []domain.TelemetryEvent
	obs := NewProtocolObserver(domain.ExecutorDefinition{Kind: AgentCLIOpenCode, Protocol: "stream-json"}, func(ev domain.TelemetryEvent) {
		events = append(events, ev)
	})
	send := func(line string) {
		obs.Handle(domain.TelemetryEvent{Name: "process.stdout", Message: line})
	}
	return obs, &events, send
}

func countTelemetryEvents(events []domain.TelemetryEvent, name string) int {
	n := 0
	for _, ev := range events {
		if ev.Name == name {
			n++
		}
	}
	return n
}

func TestOpenCodeStepFinishUnknownContinuesUntilStop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	obs, events, send := newTestOpenCodeObserver(t)
	drain := obs.SOPDrainDeadline(ctx)

	const start = `{"type":"step_start","sessionID":"demo","part":{"type":"step-start"}}`
	send(start)
	ts := time.Now()
	send(`{"type":"step_finish","sessionID":"demo","part":{"type":"step-finish","reason":"unknown","tokens":{"input":0,"output":0}}}`)
	if got := countTelemetryEvents(*events, "agent.completed"); got != 0 {
		t.Errorf("unknown emitted agent.completed (%d)", got)
	}
	time.Sleep(35 * time.Millisecond)
	send(start)
	select {
	case <-drain:
		t.Fatalf("drain after %v without terminal result", time.Since(ts).Round(time.Millisecond))
	case <-time.After(ConversationTerminalResultDrain + 500*time.Millisecond):
	}
	send(`{"type":"step_finish","sessionID":"demo","part":{"type":"step-finish","reason":"stop"}}`)
	if got := countTelemetryEvents(*events, "agent.completed"); got != 1 {
		t.Fatalf("want one completion after stop, got %d", got)
	}
	if err := obs.SOPResultError(); err != nil {
		t.Fatalf("unexpected SOPResultError after stop: %v", err)
	}
}

func TestOpenCodeStepFinishUnknownToolUseThenStop(t *testing.T) {
	obs, events, send := newTestOpenCodeObserver(t)

	send(`{"type":"step_start","sessionID":"demo","part":{"type":"step-start"}}`)
	send(`{"type":"step_finish","sessionID":"demo","part":{"type":"step-finish","reason":"unknown","tokens":{"input":3,"output":1}}}`)
	if got := countTelemetryEvents(*events, "agent.completed"); got != 0 {
		t.Fatalf("unknown emitted agent.completed (%d)", got)
	}

	send(`{"type":"step_start","sessionID":"demo","part":{"type":"step-start"}}`)
	send(`{"type":"tool_use","sessionID":"demo","part":{"callID":"call-1","tool":"read","state":{"status":"completed","input":{"path":"a.go"},"output":"ok"}}}`)
	send(`{"type":"text","sessionID":"demo","part":{"text":"all good"}}`)
	if got := countTelemetryEvents(*events, "agent.completed"); got != 0 {
		t.Fatalf("tool_use/text emitted agent.completed before stop (%d)", got)
	}

	send(`{"type":"step_finish","sessionID":"demo","part":{"type":"step-finish","reason":"stop","tokens":{"input":7,"output":4}}}`)
	if got := countTelemetryEvents(*events, "agent.completed"); got != 1 {
		t.Fatalf("want one completion after stop, got %d", got)
	}
	if err := obs.SOPResultError(); err != nil {
		t.Fatalf("unexpected SOPResultError: %v", err)
	}
	if got := obs.VisibleOutput(); got != "all good" {
		t.Fatalf("visible output = %q, want %q", got, "all good")
	}

	var toolFinish bool
	var finalUsage *domain.TokenUsage
	for _, ev := range *events {
		if ev.Name == "tool.call" && ev.Phase == "finish" && ev.ToolCallID == "call-1" {
			toolFinish = true
		}
		if ev.Name == "usage.final" {
			finalUsage = ev.Usage
		}
	}
	if !toolFinish {
		t.Fatalf("expected tool.call finish event for call-1, got %+v", *events)
	}
	if finalUsage == nil || finalUsage.InputTokens != 10 || finalUsage.OutputTokens != 5 {
		t.Fatalf("usage.final = %+v, want input=10 output=5 (accumulated across unknown and stop)", finalUsage)
	}
}

func TestOpenCodeStepFinishUnknownThenError(t *testing.T) {
	obs, events, send := newTestOpenCodeObserver(t)

	send(`{"type":"step_start","sessionID":"demo","part":{"type":"step-start"}}`)
	send(`{"type":"step_finish","sessionID":"demo","part":{"type":"step-finish","reason":"unknown","tokens":{"input":2,"output":0}}}`)
	if got := countTelemetryEvents(*events, "agent.completed"); got != 0 {
		t.Fatalf("unknown emitted agent.completed (%d)", got)
	}

	send(`{"type":"error","sessionID":"demo","error":{"message":"upstream interrupted"}}`)
	if got := countTelemetryEvents(*events, "agent.completed"); got != 1 {
		t.Fatalf("want one completion after error, got %d", got)
	}
	err := obs.SOPResultError()
	if err == nil || !strings.Contains(err.Error(), "upstream interrupted") {
		t.Fatalf("SOPResultError = %v, want upstream interrupted", err)
	}
}

func TestOpenCodeStepFinishStopAndObserverPaths(t *testing.T) {
	t.Run("plain stop completes once", func(t *testing.T) {
		obs, events, send := newTestOpenCodeObserver(t)
		send(`{"type":"step_start","sessionID":"demo","part":{"type":"step-start"}}`)
		send(`{"type":"text","sessionID":"demo","part":{"text":"done"}}`)
		send(`{"type":"step_finish","sessionID":"demo","part":{"type":"step-finish","reason":"stop","tokens":{"input":4,"output":2}}}`)
		send(`{"type":"step_finish","sessionID":"demo","part":{"type":"step-finish","reason":"stop"}}`)
		if got := countTelemetryEvents(*events, "agent.completed"); got != 1 {
			t.Fatalf("want one completion after stop, got %d", got)
		}
		if err := obs.SOPResultError(); err != nil {
			t.Fatalf("unexpected SOPResultError: %v", err)
		}
		if got := obs.VisibleOutput(); got != "done" {
			t.Fatalf("visible output = %q, want %q", got, "done")
		}
	})

	t.Run("native observer waits for result event", func(t *testing.T) {
		obs, events, send := newTestOpenCodeObserver(t)
		send(`{"type":"loopforge_opencode_observer","sessionID":"demo","loopforge_native":true}`)
		send(`{"type":"step_finish","sessionID":"demo","loopforge_native":true,"part":{"type":"step-finish","reason":"stop","tokens":{"input":4,"output":2}}}`)
		if got := countTelemetryEvents(*events, "agent.completed"); got != 0 {
			t.Fatalf("native observer emitted agent.completed on step_finish (%d)", got)
		}
		send(`{"type":"result","sessionID":"demo","loopforge_native":true}`)
		if got := countTelemetryEvents(*events, "agent.completed"); got != 1 {
			t.Fatalf("want one completion after native result, got %d", got)
		}
		if err := obs.SOPResultError(); err != nil {
			t.Fatalf("unexpected SOPResultError: %v", err)
		}
	})

	t.Run("finalize after unknown without terminal result", func(t *testing.T) {
		obs, events, send := newTestOpenCodeObserver(t)
		send(`{"type":"step_start","sessionID":"demo","part":{"type":"step-start"}}`)
		send(`{"type":"step_finish","sessionID":"demo","part":{"type":"step-finish","reason":"unknown"}}`)
		obs.Finalize(true)
		if got := countTelemetryEvents(*events, "agent.completed"); got != 1 {
			t.Fatalf("want one completion on Finalize, got %d", got)
		}
		last := (*events)[len(*events)-1]
		if last.Level != "warn" || !strings.Contains(last.Message, "without terminal result") {
			t.Fatalf("unexpected Finalize event: %+v", last)
		}
	})
}
