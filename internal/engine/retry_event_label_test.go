package engine

import (
	"testing"

	"agentflow/internal/domain"
)

// The web and chatbot send the retry label itself as the reason, and Retry
// falls back to it when the reason is empty, so the timeline and telemetry
// must not print the label twice ("从中断处继续：从中断处继续").
func TestRetryEventDoesNotRepeatRetryLabel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, nodeID, reason, context string
		wantEvent, wantTelemetry      string
	}{
		{"resume with label as reason", "", "从中断处继续", "", "从中断处继续", "从中断处继续"},
		{"resume without reason", "", "", "", "从中断处继续", "从中断处继续"},
		{"resume with label and context", "", "从中断处继续", "依赖已装好", "从中断处继续\n\n人工补充上下文：\n依赖已装好", "从中断处继续"},
		{"rerun chosen node with label as reason", "first", "从指定节点重跑", "", "从指定节点重跑", "从指定节点重跑"},
		{"resume with own reason", "", "环境已修复", "", "从中断处继续：环境已修复", "从中断处继续：环境已修复"},
		{"rerun chosen node with own reason", "first", "补充说明", "", "从指定节点重跑：补充说明", "从指定节点重跑：补充说明"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e, s := newRecoveryEngine(t)
			e.executeRuns = false
			wf := domain.WorkflowDefinition{ID: "retry-label", Nodes: []domain.WorkflowNode{{ID: "first"}, {ID: "second"}}, Edges: []domain.WorkflowEdge{{ID: "first-second", Source: "first", Target: "second", When: "success"}}}
			run := domain.Run{ID: "run-retry-label", WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "failed", Nodes: map[string]*domain.NodeRun{
				"first":  {NodeID: "first", Status: "succeeded"},
				"second": {NodeID: "second", Status: "failed", Error: "boom"},
			}}
			if err := s.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if err := e.Retry(run.ID, tc.nodeID, tc.reason, tc.context); err != nil {
				t.Fatalf("retry: %v", err)
			}
			got, _ := s.Run(run.ID)
			var event, telemetry string
			for _, ev := range got.Events {
				if ev.Type == "node.retry_requested" {
					event = ev.Message
				}
			}
			for _, item := range got.Telemetry {
				if item.Name == "node.retry_requested" {
					telemetry = item.Message
				}
			}
			if event != tc.wantEvent {
				t.Fatalf("retry event = %q, want %q", event, tc.wantEvent)
			}
			if telemetry != tc.wantTelemetry {
				t.Fatalf("retry telemetry = %q, want %q", telemetry, tc.wantTelemetry)
			}
		})
	}
}
