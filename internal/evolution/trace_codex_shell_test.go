package evolution_test

import (
	"encoding/json"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
	"agentflow/internal/runtime"
)

// Codex commands share the Shell tool name. The trace must still show each
// command and must not report different commands as repeated calls.
func TestCodexShellCommandsStayDistinctInToolTrace(t *testing.T) {
	var events []domain.TelemetryEvent
	observer := runtime.NewProtocolObserver(domain.ExecutorDefinition{Kind: "codex", Protocol: "jsonl"}, func(e domain.TelemetryEvent) {
		e.NodeID = "build"
		e.Sequence = int64(len(events) + 1)
		events = append(events, e)
	})
	frame := func(typ, id, command string, exitCode int, output string) {
		item := map[string]any{"type": "command_execution", "id": id, "command": command}
		if typ == "item.completed" {
			item["exit_code"] = exitCode
			item["aggregated_output"] = output
		}
		raw, _ := json.Marshal(map[string]any{"type": typ, "item": item})
		observer.Handle(domain.TelemetryEvent{Name: "process.stdout", Message: string(raw)})
	}
	for _, c := range []struct {
		id, command string
		exitCode    int
		output      string
	}{
		{"a", "go build ./...", 0, ""},
		{"b", "go test ./internal/foo/...", 1, "--- FAIL: TestFoo"},
		{"c", "git status --short", 0, " M a.go"},
		{"d", "git status --short", 0, " M a.go"},
	} {
		frame("item.started", c.id, c.command, 0, "")
		frame("item.completed", c.id, c.command, c.exitCode, c.output)
	}
	trace := evolution.BuildToolTraceSummary(events, "build")
	if trace == nil || trace.TotalCalls != 4 || trace.FailedCalls != 1 {
		t.Fatalf("trace = %+v", trace)
	}
	if trace.DuplicateCalls != 1 || len(trace.Duplicates) != 1 || trace.Duplicates[0] != "Shell(git status --short) ×2" {
		t.Fatalf("duplicates = %d %q", trace.DuplicateCalls, trace.Duplicates)
	}
	if len(trace.Failures) != 1 || !strings.Contains(trace.Failures[0], "Shell(go test ./internal/foo/...)") {
		t.Fatalf("failures = %q", trace.Failures)
	}
	if len(trace.Steps) != 4 || !strings.HasPrefix(trace.Steps[0], "1. Shell(go build ./...)") {
		t.Fatalf("steps = %q", trace.Steps)
	}
}
