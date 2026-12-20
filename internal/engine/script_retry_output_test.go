package engine

import (
	"context"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// A retried script node must report the output of the attempt that produced
// the current error, not the first attempt's output.
func TestScriptRetryReplacesPreviousAttemptOutput(t *testing.T) {
	for _, tc := range []struct {
		name        string
		second      string
		wantOutput  string
		wantMissing string
	}{
		{name: "new output", second: "echo NEW-ATTEMPT-2; exit 6", wantOutput: "NEW-ATTEMPT-2", wantMissing: "OLD-ATTEMPT-1"},
		{name: "silent failure", second: "exit 6", wantOutput: "", wantMissing: "OLD-ATTEMPT-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			e := New(st, runtime.NewManagerWithLimit(t.TempDir(), 1))
			// The sandbox keeps host paths read-only, so the second attempt gets
			// its own script instead of counting attempts in a shared file.
			node := domain.WorkflowNode{ID: "check", Name: "Check", Type: "script", ScriptLanguage: "shell", Script: "echo OLD-ATTEMPT-1; exit 5", MaxAttempts: 2}
			retried := node
			retried.Script = tc.second
			wf := domain.WorkflowDefinition{ID: "wf-retry-output", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{node}}
			run := domain.Run{
				ID: "retry-output-" + strings.ReplaceAll(tc.name, " ", "-"), Status: "running", WorkflowID: wf.ID, WorkflowSnapshot: wf,
				Nodes: map[string]*domain.NodeRun{node.ID: {NodeID: node.ID, Status: "pending"}},
			}
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if _, err := e.acquireLease(run); err != nil {
				t.Fatal(err)
			}
			e.executeNode(context.Background(), run.ID, wf, node)
			first, _ := st.RunState(run.ID)
			nr := first.Nodes[node.ID]
			if nr.Status != "pending" || nr.Attempt != 1 || !strings.Contains(nr.Output, "OLD-ATTEMPT-1") || !strings.Contains(nr.Error, "exit status 5") {
				t.Fatalf("first attempt=%+v", nr)
			}
			e.executeNode(context.Background(), run.ID, wf, retried)
			second, _ := st.RunState(run.ID)
			nr = second.Nodes[node.ID]
			if nr.Status != "failed" || nr.Attempt != 2 || !strings.Contains(nr.Error, "exit status 6") {
				t.Fatalf("second attempt=%+v", nr)
			}
			if strings.Contains(nr.Output, tc.wantMissing) {
				t.Fatalf("second attempt kept the previous output: %q", nr.Output)
			}
			if tc.wantOutput == "" {
				if strings.TrimSpace(nr.Output) != "" {
					t.Fatalf("silent failure should not store a placeholder output: %q", nr.Output)
				}
			} else if !strings.Contains(nr.Output, tc.wantOutput) {
				t.Fatalf("second attempt output=%q, want %q", nr.Output, tc.wantOutput)
			}
		})
	}
}
