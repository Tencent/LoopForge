package engine

import (
	"context"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

type browserSandboxSpy struct {
	cvESandbox
	workspaceReads int
}

func (s *browserSandboxSpy) Workspace() string {
	s.workspaceReads++
	return s.cvESandbox.Workspace()
}

// A LOOP launched from a conversation keeps its own sandbox but works in the
// conversation's checkout. Its dev preview must start the browser in that
// sandbox, where the LOOP's dev servers listen, instead of refusing the run
// as a child LOOP. A nested child LOOP still acts only through its parent.
func TestEnsureRunBrowserOpensInConversationBorrowingLoopOwnSandbox(t *testing.T) {
	for _, tc := range []struct {
		name       string
		parentRun  string
		wantRefuse bool
	}{
		{name: "conversation-launched LOOP", parentRun: "", wantRefuse: false},
		{name: "nested child LOOP", parentRun: "loop-parent", wantRefuse: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			e := New(st, runtime.NewManagerWithLimit(t.TempDir(), 1))
			wf := domain.WorkflowDefinition{ID: "wf-browser-borrow", Nodes: []domain.WorkflowNode{{ID: "gate", Name: "Gate", Type: "approval"}}}
			run := domain.Run{
				ID: "loop-browser-borrow", Status: "waiting", WorkflowID: wf.ID, WorkflowSnapshot: wf,
				ExecutionContext: domain.TelemetryContext{
					ProjectID: "project", ExecutionPinned: true, WorkspaceRunID: "conversation-owner", ParentRunID: tc.parentRun,
				},
			}
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			spy := &browserSandboxSpy{cvESandbox: cvESandbox{id: "spy", workspace: t.TempDir()}}
			e.runEnvs[run.ID] = &runEnvironment{sandbox: spy}

			// The stub sandbox hosts no browser, so both cases end in an error;
			// which error tells whether the run was refused before its sandbox.
			err = e.ensureRunBrowser(context.Background(), run)
			if err == nil {
				t.Fatal("expected an error: the stub sandbox hosts no browser")
			}
			if refused := strings.Contains(err.Error(), "子 LOOP 共享父任务工作区"); refused != tc.wantRefuse {
				t.Fatalf("refused as child LOOP = %v, want %v (error: %v)", refused, tc.wantRefuse, err)
			}
			if tc.wantRefuse {
				return
			}
			if spy.workspaceReads == 0 {
				t.Fatal("the browser start never reached the LOOP's own sandbox")
			}
		})
	}
}
