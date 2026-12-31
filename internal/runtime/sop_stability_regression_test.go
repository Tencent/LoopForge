package runtime

import (
	"context"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestIsSubmitGateToolNameAcceptsCommonMCPPrefixes(t *testing.T) {
	accepted := []string{
		"submit_gate_result",
		" submit_gate_result ",
		"mcp__agentflow-gate__submit_gate_result",
		"agentflow-gate__submit_gate_result",
		"agentflow-gate_submit_gate_result",
		"agentflow-gate:submit_gate_result",
		"agentflow-gate/submit_gate_result",
		"agentflow-gate.submit_gate_result",
	}
	for _, name := range accepted {
		if !isSubmitGateToolName(name) {
			t.Fatalf("expected %q to match submit_gate_result", name)
		}
	}
	rejected := []string{"", "other_tool", "__submit_gate_result", "submit_gate_result_v2"}
	for _, name := range rejected {
		if isSubmitGateToolName(name) {
			t.Fatalf("expected %q not to match submit_gate_result", name)
		}
	}
}

func TestCodexMCPToolCallReadsToolField(t *testing.T) {
	var seen []domain.TelemetryEvent
	adapter := newProtocolAdapter(domain.ExecutorDefinition{Kind: "codex", Protocol: "jsonl"}, func(ev domain.TelemetryEvent) {
		seen = append(seen, ev)
	})
	adapter.Handle(domain.TelemetryEvent{
		Category: "process",
		Name:     "process.stdout",
		Message:  `{"type":"item.completed","item":{"id":"call-1","type":"mcp_tool_call","tool":"agentflow-gate_submit_gate_result","status":"completed"}}`,
	})
	found := false
	for _, ev := range seen {
		if ev.Category == "tool" && ev.Tool != nil && ev.Tool.Name == "agentflow-gate_submit_gate_result" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected codex mcp_tool_call to extract item.tool, got events: %+v", seen)
	}
}

func TestProtocolObserverSOPDrainDeadlineFiresForNonCodeBuddy(t *testing.T) {
	obs := NewProtocolObserver(domain.ExecutorDefinition{Kind: "claude-code", Protocol: "stream-json"}, func(domain.TelemetryEvent) {})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	deadline := obs.SOPDrainDeadline(ctx)
	if deadline == nil {
		t.Fatal("expected non-nil SOPDrainDeadline for claude observer")
	}
	obs.Handle(domain.TelemetryEvent{
		Category: "process",
		Name:     "process.stdout",
		Message:  `{"type":"result","subtype":"success","result":"done"}`,
	})
	select {
	case <-deadline:
	case <-time.After(ConversationTerminalResultDrain + 2*time.Second):
		t.Fatal("SOPDrainDeadline did not fire after terminal result")
	}
}
