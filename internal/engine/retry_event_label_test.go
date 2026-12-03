package engine

import (
	"strings"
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
		// The web's withHumanContext also folds the context into the reason.
		{"web resume with context folded into reason", "", "从中断处继续\n\n人工补充上下文：\n依赖已装好", "依赖已装好", "从中断处继续\n\n人工补充上下文：\n依赖已装好", "从中断处继续\n\n人工补充上下文：\n依赖已装好"},
		{"web rerun with context folded into reason", "first", "从指定节点重跑\n\n人工补充上下文：\n先看上游", "先看上游", "从指定节点重跑\n\n人工补充上下文：\n先看上游", "从指定节点重跑\n\n人工补充上下文：\n先看上游"},
		{"rerun chosen node with label as reason", "first", "从指定节点重跑", "", "从指定节点重跑", "从指定节点重跑"},
		{"resume with own reason", "", "环境已修复", "", "从中断处继续：环境已修复", "从中断处继续：环境已修复"},
		{"rerun chosen node with own reason", "first", "补充说明", "", "从指定节点重跑：补充说明", "从指定节点重跑：补充说明"},
		// The chatbot retry card sends only the failed node, no reason.
		{"chatbot retry of failed node without reason", "second", "", "", "从指定节点重跑", "从指定节点重跑"},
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
			retried := tc.nodeID
			if retried == "" {
				retried = "second"
			}
			if feedback := got.Nodes[retried].Feedback; feedback != "" && strings.Count(feedback, "人工补充上下文：") > 1 {
				t.Fatalf("node feedback repeats the human context: %q", feedback)
			}
		})
	}
}

// Reject and retry from the web both send the context twice: folded into the
// reason by withHumanContext and on its own.
func TestComposeHumanFeedbackKeepsFoldedContextOnce(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ reason, context, want string }{
		{"验证未通过\n\n人工补充上下文：\n先修单测", "先修单测", "验证未通过\n\n人工补充上下文：\n先修单测"},
		{"验证未通过", "先修单测", "验证未通过\n\n人工补充上下文：\n先修单测"},
		{"", "先修单测", "人工补充上下文：\n先修单测"},
		{"验证未通过", "", "验证未通过"},
		// Only a block that ends the reason counts as already folded in.
		{"人工补充上下文：\n先修单测\n还有别的", "先修单测", "人工补充上下文：\n先修单测\n还有别的\n\n人工补充上下文：\n先修单测"},
	} {
		if got := composeHumanFeedback(tc.reason, tc.context); got != tc.want {
			t.Errorf("composeHumanFeedback(%q, %q) = %q, want %q", tc.reason, tc.context, got, tc.want)
		}
	}
}
