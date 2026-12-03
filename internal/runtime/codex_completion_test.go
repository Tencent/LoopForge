package runtime

import (
	"context"
	"errors"
	"testing"

	"agentflow/internal/domain"
)

func TestCodexObserverCompletionRequiresSuccessfulFinalTurnAndExit(t *testing.T) {
	const started = `{"type":"turn.started"}`
	const completed = `{"type":"turn.completed","usage":{"input_tokens":12,"output_tokens":5}}`
	const failed = `{"type":"turn.failed","error":{"message":"provider failed"}}`
	for _, tc := range []struct {
		name   string
		kind   string
		frames []string
		exitOK bool
		want   string
	}{
		{"completed-and-clean-exit", "codex", []string{started, completed}, true, "info"},
		{"completed-only-and-clean-exit", "codex", []string{completed}, true, "info"},
		{"completed-but-nonzero", "codex", []string{started, completed}, false, "error"},
		{"missing-completion", "codex", []string{started, `{"type":"item.completed","item":{"type":"agent_message","text":"answer"}}`, `{"type":"usage.final","input_tokens":10}`}, true, "warn"},
		{"failed-turn", "codex", []string{started, failed}, true, "warn"},
		{"later-failed-turn", "codex", []string{started, completed, started, failed}, true, "warn"},
		{"later-failure-without-start", "codex", []string{started, completed, failed}, true, "warn"},
		{"failed-turn-with-contradictory-completion", "codex", []string{started, failed, completed}, true, "warn"},
		{"completed-without-usage", "codex", []string{started, `{"type":"turn.completed"}`}, true, "warn"},
		{"completed-empty-usage", "codex", []string{started, `{"type":"turn.completed","usage":{}}`}, true, "warn"},
		{"completed-unrelated-usage", "codex", []string{started, `{"type":"turn.completed","usage":{"junk":"x"}}`}, true, "warn"},
		{"completed-negative-usage", "codex", []string{started, `{"type":"turn.completed","usage":{"input_tokens":-1,"output_tokens":2}}`}, true, "warn"},
		{"completed-string-usage", "codex", []string{started, `{"type":"turn.completed","usage":{"input_tokens":"12","output_tokens":2}}`}, true, "warn"},
		{"completed-fractional-usage", "codex", []string{started, `{"type":"turn.completed","usage":{"input_tokens":1.5,"output_tokens":2}}`}, true, "warn"},
		{"completed-zero-usage", "codex", []string{started, `{"type":"turn.completed","usage":{"input_tokens":0,"output_tokens":0}}`}, true, "info"},
		{"later-malformed-completion", "codex", []string{started, completed, `{"type":"turn.completed","usage":{}}`}, true, "warn"},
		{"generic-terminal-alias-not-native-proof", "codex", []string{`{"type":"agent.completed","phase":"finish","level":"info"}`}, true, "warn"},
		{"contradictory-warning-completion", "codex", []string{started, `{"type":"turn.completed","level":"warn","usage":{"input_tokens":1,"output_tokens":2}}`}, true, "warn"},
		{"contradictory-error-completion", "codex", []string{started, `{"type":"turn.completed","error":{"message":"failed"},"usage":{"input_tokens":1,"output_tokens":2}}`}, true, "warn"},
		{"later-provider-error", "codex", []string{started, completed, `{"type":"error","message":"provider stopped"}`}, true, "warn"},
		{"later-unfinished-turn", "codex", []string{started, completed, started}, true, "warn"},
		{"later-new-thread", "codex", []string{started, completed, `{"type":"thread.started","thread_id":"later"}`}, true, "warn"},
		{"later-completed-turn", "codex", []string{started, completed, started, completed}, true, "info"},
		{"generic-event-is-not-codex-proof", "custom", []string{completed}, true, "warn"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var terminal []domain.TelemetryEvent
			observer := NewProtocolObserver(domain.ExecutorDefinition{Kind: tc.kind, Protocol: "jsonl"}, func(event domain.TelemetryEvent) {
				if event.Name == "agent.completed" {
					terminal = append(terminal, event)
				}
			})
			for _, frame := range tc.frames {
				observer.Handle(domain.TelemetryEvent{Name: "process.stdout", Message: frame})
			}
			if len(terminal) != 0 || observer.adapter.Finished() {
				t.Fatal("turn frame must not finish or drain a process before exit")
			}
			observer.Finalize(tc.exitOK)
			if len(terminal) != 1 {
				t.Fatalf("got %d completion events, want exactly one: %+v", len(terminal), terminal)
			}
			if e := terminal[0]; e.Level != tc.want || e.Category != "lifecycle" || e.Phase != "finish" {
				t.Errorf("terminal event level=%q category=%q phase=%q; want %s lifecycle finish", e.Level, e.Category, e.Phase, tc.want)
			}
			observer.Finalize(tc.exitOK)
			if len(terminal) != 1 {
				t.Fatalf("repeated finalization emitted %d completion events, want exactly one", len(terminal))
			}
		})
	}
}

func TestExecutorRunnerCodexEmitsCompletionOnlyAfterCleanExit(t *testing.T) {
	for _, tc := range []struct {
		name, lastFrame, want string
		exitErr               error
		incomplete            bool
	}{
		{"successful", `{"type":"turn.completed","usage":{"input_tokens":12,"output_tokens":5}}`, "info", nil, false},
		{"nonzero", `{"type":"turn.completed","usage":{"input_tokens":12,"output_tokens":5}}`, "error", errors.New("exit status 1"), false},
		{"output-incomplete", `{"type":"turn.completed","usage":{"input_tokens":12,"output_tokens":5}}`, "error", nil, true},
		{"unfinished", `{"type":"turn.started"}`, "warn", nil, false},
		{"failed", `{"type":"turn.failed","error":{"message":"failed"}}`, "warn", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sb := &cvRProtocolSandbox{
				workspace: t.TempDir(), driver: "runner", err: tc.exitErr,
				lines: []domain.TelemetryEvent{
					{Name: "process.stdout", Message: `{"type":"turn.started"}`},
					{Name: "process.stdout", Message: `{"type":"item.completed","item":{"type":"agent_message","text":"answer"}}`},
					{Name: "process.stdout", Message: tc.lastFrame},
				},
			}
			if tc.incomplete {
				sb.lines = append(sb.lines, domain.TelemetryEvent{Name: "process.finished", Level: "info", Attributes: map[string]any{"outputIncomplete": true, "exitCode": 0}})
			}
			var completions []domain.TelemetryEvent
			output, _ := NewExecutorRunner().Run(context.Background(), sb, "inv",
				domain.ExecutorDefinition{Kind: "codex", Binary: "codex", Protocol: "jsonl"},
				domain.AgentDefinition{ID: "a"}, domain.AgentAssetBundle{}, "prompt", InvocationOptions{DisableBrowser: true},
				func(event domain.TelemetryEvent) {
					if event.Name == "agent.completed" {
						completions = append(completions, event)
					}
				})
			if output != "answer" {
				t.Fatalf("expected unchanged visible output; got %q", output)
			}
			if len(completions) != 1 || completions[0].Level != tc.want {
				t.Fatalf("want exactly one %s completion, got %+v", tc.want, completions)
			}
		})
	}
}
