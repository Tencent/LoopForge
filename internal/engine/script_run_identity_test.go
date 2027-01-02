package engine

import (
	"context"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

type runIdentitySandbox struct {
	cvESandbox
	specs []runtime.CommandSpec
}

func (s *runIdentitySandbox) Exec(_ context.Context, command runtime.CommandSpec, sink runtime.EventSink) (string, error) {
	s.specs = append(s.specs, command)
	return "ok", nil
}

// A script node learns which run and node it executes as, under the same
// variables CLIs receive with telemetry on, so it can name its run in what it
// prints (for example the dev preview address /devpreview/{runID}/{port}/).
func TestScriptNodeExportsRunIdentity(t *testing.T) {
	for _, tc := range []struct{ name, language string }{
		{name: "shell", language: "shell"},
		{name: "python", language: "python"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			e := New(st, runtime.NewManagerWithLimit(t.TempDir(), 1))
			node := domain.WorkflowNode{ID: "serve", Name: "Serve", Type: "script", ScriptLanguage: tc.language, Script: "exit 0"}
			wf := domain.WorkflowDefinition{ID: "wf-run-identity", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{node}}
			run := domain.Run{
				ID: "run-identity-" + tc.name, Status: "running", WorkflowID: wf.ID, WorkflowSnapshot: wf,
				Nodes: map[string]*domain.NodeRun{node.ID: {NodeID: node.ID, Status: "pending"}},
			}
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			sb := &runIdentitySandbox{cvESandbox: cvESandbox{id: "spy", workspace: t.TempDir()}}
			e.runEnvs[run.ID] = &runEnvironment{sandbox: sb}
			if _, err := e.acquireLease(run); err != nil {
				t.Fatal(err)
			}
			e.executeNode(context.Background(), run.ID, wf, node)
			var script string
			for i := range sb.specs {
				if sb.specs[i].Provider == "script" {
					script = sb.specs[i].Argv[len(sb.specs[i].Argv)-1]
				}
			}
			if script == "" {
				t.Fatal("script CommandSpec was not executed")
			}
			for _, want := range []string{"export AGENTFLOW_RUN_ID='" + run.ID + "'", "export AGENTFLOW_NODE_ID='" + node.ID + "'"} {
				if !strings.Contains(script, want) {
					t.Fatalf("script lacks %q:\n%s", want, script)
				}
			}
		})
	}
}
