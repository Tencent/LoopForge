package engine

import (
	"context"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

type keepProcessesSandbox struct {
	cvESandbox
	specs []runtime.CommandSpec
}

func (s *keepProcessesSandbox) Exec(_ context.Context, command runtime.CommandSpec, sink runtime.EventSink) (string, error) {
	s.specs = append(s.specs, command)
	return "ok", nil
}

// A script node with keepProcesses must run without the process-tree reaper
// (OwnProcessGroup), so nohup'ed acceptance services survive the node.
func TestScriptNodeKeepProcessesOwnProcessGroup(t *testing.T) {
	for _, tc := range []struct {
		name              string
		keepProcesses     bool
		wantOwnProcessGrp bool
	}{
		{name: "default reaps the tree", keepProcesses: false, wantOwnProcessGrp: true},
		{name: "keepProcesses skips the reaper", keepProcesses: true, wantOwnProcessGrp: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			e := New(st, runtime.NewManagerWithLimit(t.TempDir(), 1))
			node := domain.WorkflowNode{ID: "serve", Name: "Serve", Type: "script", ScriptLanguage: "shell", Script: "exit 0", KeepProcesses: tc.keepProcesses}
			wf := domain.WorkflowDefinition{ID: "wf-keep-processes", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{node}}
			run := domain.Run{
				ID: "keep-processes-" + strings.ReplaceAll(tc.name, " ", "-"), Status: "running", WorkflowID: wf.ID, WorkflowSnapshot: wf,
				Nodes: map[string]*domain.NodeRun{node.ID: {NodeID: node.ID, Status: "pending"}},
			}
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			sb := &keepProcessesSandbox{cvESandbox: cvESandbox{id: "spy", workspace: t.TempDir()}}
			e.runEnvs[run.ID] = &runEnvironment{sandbox: sb}
			if _, err := e.acquireLease(run); err != nil {
				t.Fatal(err)
			}
			e.executeNode(context.Background(), run.ID, wf, node)
			var spec *runtime.CommandSpec
			for i := range sb.specs {
				if sb.specs[i].Provider == "script" {
					spec = &sb.specs[i]
				}
			}
			if spec == nil {
				t.Fatal("script CommandSpec was not executed")
			}
			if spec.OwnProcessGroup != tc.wantOwnProcessGrp {
				t.Fatalf("OwnProcessGroup = %v, want %v", spec.OwnProcessGroup, tc.wantOwnProcessGrp)
			}
		})
	}
}

func TestValidateKeepProcessesRejectsNonScriptNodes(t *testing.T) {
	approval := domain.WorkflowDefinition{ID: "wf-bad", Nodes: []domain.WorkflowNode{
		{ID: "gate", Name: "Gate", Type: "approval", KeepProcesses: true},
	}}
	if err := domain.ValidateKeepProcesses(approval); err == nil {
		t.Fatal("approval node with keepProcesses must be rejected")
	}
	script := domain.WorkflowDefinition{ID: "wf-ok", Nodes: []domain.WorkflowNode{
		{ID: "serve", Name: "Serve", Type: "script", KeepProcesses: true},
	}}
	if err := domain.ValidateKeepProcesses(script); err != nil {
		t.Fatalf("script node with keepProcesses rejected: %v", err)
	}
}
