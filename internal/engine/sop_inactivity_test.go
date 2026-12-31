package engine

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestLocalScriptAndVerificationStopOnSilence(t *testing.T) {
	t.Setenv("AGENTFLOW_SOP_NODE_STALL_TIMEOUT", "300ms")
	for _, kind := range []string{"script", "agent"} {
		t.Run(kind, func(t *testing.T) {
			st, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			e := New(st, runtime.NewManagerWithLimit(t.TempDir(), 1))
			defer drainTestEngine(t, e)
			node := domain.WorkflowNode{ID: "check", Name: "check", Type: kind, MaxAttempts: 1}
			const quiet = "sleep 2"
			if kind == "script" {
				node.ScriptLanguage, node.Script = "shell", quiet
			} else {
				node.AgentID, node.ExecutorID = "review", "mock"
				putGateTestAgent(t, st, node.AgentID, []domain.VerificationGate{{ID: "check", Name: "check", Mode: "command", Required: true, Commands: []string{quiet}, ExecutionScope: domain.ExecutionScopeRun}})
			}
			wf := domain.WorkflowDefinition{ID: "wf-silent", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{node}}
			run := domain.Run{ID: "silent", Status: "running", WorkflowID: wf.ID, WorkflowSnapshot: wf, Nodes: map[string]*domain.NodeRun{node.ID: {NodeID: node.ID, Status: "pending"}}}
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if _, err := e.acquireLease(run); err != nil {
				t.Fatal(err)
			}
			e.executeNode(t.Context(), run.ID, wf, node)
			after, _ := st.RunState(run.ID)
			nr := after.Nodes[node.ID]
			if nr.Status != "failed" || !strings.Contains(nr.Error, "stall timeout") {
				t.Fatalf("silent %s: status=%s, err=%s", kind, nr.Status, nr.Error)
			}
			if kind == "agent" && (nr.GateResult == nil || nr.GateResult.Decision != "pass") {
				t.Fatal("expected successful mock agent before stalled command")
			}
		})
	}
}
