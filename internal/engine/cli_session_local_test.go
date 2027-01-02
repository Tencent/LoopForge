package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// Fail the first invocation after streaming one event. If the engine starts
// a fresh CLI, submit a valid gate so the test also checks its final outcome.
type dshResumeSandbox struct {
	cvESandbox
	event   domain.TelemetryEvent
	exit    error
	resumed []string
}

func (s *dshResumeSandbox) Exec(_ context.Context, cmd runtime.CommandSpec, sink runtime.EventSink) (string, error) {
	id := ""
	if i := slices.Index(cmd.Argv, "--session-id"); i >= 0 {
		id = cmd.Argv[i+1]
	}
	s.resumed = append(s.resumed, id)
	if len(s.resumed) == 1 {
		sink(s.event)
		return s.event.Message, s.exit
	}
	gate := filepath.Join(s.workspace, gateResultPath("review", 1))
	if err := os.MkdirAll(filepath.Dir(gate), 0700); err != nil {
		return "", err
	}
	return "done", os.WriteFile(gate, []byte(`{"decision":"pass","reason":"submitted"}`), 0600)
}

func TestLocalDSHSessionDiagnostic(t *testing.T) {
	e, st := retryEngine(t)
	role := domain.AgentDefinition{ID: "reviewer-dsh", Name: "reviewer-dsh", ExecutorID: "dsh"}
	if err := st.PutAgent(role); err != nil {
		t.Fatal(err)
	}
	node := domain.WorkflowNode{ID: "review", Type: "agent", AgentID: role.ID, MaxAttempts: 1}
	wf := domain.WorkflowDefinition{ID: "resume", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{node}}
	const missing = `dsh: session "session-123" does not exist; omit --session-id to start a new Session`
	quoted, _ := json.Marshal(map[string]string{"type": "text", "text": missing})
	exit := errors.New("exit status 1")
	for _, tc := range []struct {
		name, id, event, message string
		exit                     error
		restart                  bool
	}{
		{"resumed", "session-123", "process.stderr", missing, exit, true},
		{"mismatched", "session-456", "process.stderr", missing, exit, false},
		{"fresh", "", "process.stderr", missing, exit, false},
		{"model", "session-123", "process.stdout", string(quoted), exit, false},
		{"timeout", "session-123", "process.stderr", missing, runtime.ErrAgentTimeout, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := domain.Run{
				ID: "resume-" + tc.name, Status: "running", WorkflowID: wf.ID, WorkflowSnapshot: wf,
				Nodes: map[string]*domain.NodeRun{node.ID: {NodeID: node.ID, Status: "pending", SessionID: "session-123", ResumeSessionID: tc.id}},
			}
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if _, err := e.acquireLease(run); err != nil {
				t.Fatal(err)
			}
			sb := &dshResumeSandbox{
				cvESandbox: cvESandbox{id: "stub", workspace: t.TempDir()},
				event:      domain.TelemetryEvent{Name: tc.event, Message: tc.message}, exit: tc.exit,
			}
			e.runEnvs[run.ID] = &runEnvironment{sandbox: sb}
			e.executeNode(t.Context(), run.ID, wf, node)
			got, _ := st.RunState(run.ID)
			nr := got.Nodes[node.ID]
			wantIDs, status := []string{tc.id}, "failed"
			if tc.restart {
				wantIDs, status = append(wantIDs, ""), "succeeded"
			}
			if !slices.Equal(sb.resumed, wantIDs) || nr.Status != status {
				t.Fatalf("--session-id = %q, status = %s (%s), want %q and %s", sb.resumed, nr.Status, nr.Error, wantIDs, status)
			}
		})
	}
}
