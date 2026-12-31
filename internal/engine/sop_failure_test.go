package engine

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestSOPNestedFailureIncludesDiagnosticTail(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	flows := []domain.WorkflowDefinition{
		{ID: "build", Name: "Build", Nodes: []domain.WorkflowNode{{ID: "compile", Name: "Compile", Type: "command", MaxAttempts: 1,
			Command: "echo stdout-only; echo 'token=example-value 构建失败' >&2; exit 7"}}},
		{ID: "package", Name: "Package", Nodes: []domain.WorkflowNode{{ID: "prepare", Name: "Prepare", Type: "sop", SOPWorkflowID: "build", MaxAttempts: 1}}},
		{ID: "publish", Name: "Publish", Nodes: []domain.WorkflowNode{{ID: "pack", Name: "Pack", Type: "sop", SOPWorkflowID: "package", MaxAttempts: 1}}},
	}
	for _, f := range flows {
		f.SandboxProfileID = repo.TestNativeSandboxID
		if err := s.PutWorkflow(f); err != nil {
			t.Fatal(err)
		}
	}
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 3))
	defer drainTestEngine(t, e)
	run, err := e.Start("publish", "")
	if err != nil {
		t.Fatal(err)
	}
	done := waitRun(t, s, run.ID, 30*time.Second, func(r domain.Run) bool { return domain.TerminalRunStatus(r.Status) })
	msg := done.Nodes["pack"].Error
	for _, want := range []string{"package", "Prepare", "build", "Compile", "exit status 7", "stderr", "构建失败"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("missing %q in parent error %q", want, msg)
		}
	}
	if strings.Contains(msg, "stdout-only") || strings.Contains(msg, "example-value") || strings.ContainsAny(msg, "\r\n") {
		t.Fatalf("unexpected diagnostic content: %q", msg)
	}
}

func TestSOPChildDiagnosticPreservesRetryAndAttempt(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("test", "", 0, false)
	wf := domain.WorkflowDefinition{ID: "job", Name: "Job", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "lint", Name: "Lint", Type: "command", Command: "false"}}}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	child := domain.Run{ID: "child", WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "failed",
		Nodes:       map[string]*domain.NodeRun{"lint": {NodeID: "lint", Status: "failed", Attempt: 2, Error: "verification failed\napi_key=example-value"}},
		LogSequence: 3, Logs: []domain.LogRecord{
			{Sequence: 1, Stream: "stderr", Body: "old-attempt", Context: domain.TelemetryContext{NodeID: "lint", Attempt: 1}},
			{Sequence: 2, Stream: "stderr", Body: strings.Repeat("错", 600) + "当前错误", Context: domain.TelemetryContext{NodeID: "lint", Attempt: 2}},
			{Sequence: 3, Stream: "stdout", Body: "normal-output", Context: domain.TelemetryContext{NodeID: "lint", Attempt: 2}},
		}}
	if err := s.PutRun(child); err != nil {
		t.Fatal(err)
	}
	for _, attempt := range []int{1, 2} {
		call := domain.WorkflowNode{ID: "invoke", Type: "sop", SOPWorkflowID: wf.ID, MaxAttempts: 2}
		parent := domain.Run{ID: "parent", WorkflowID: "wrapper", Status: "running", WorkflowSnapshot: domain.WorkflowDefinition{ID: "wrapper", Nodes: []domain.WorkflowNode{call}},
			Nodes: map[string]*domain.NodeRun{"invoke": {NodeID: "invoke", Status: "running", Attempt: attempt, ChildRunID: child.ID}}}
		if err := s.PutRun(parent); err != nil {
			t.Fatal(err)
		}
		e.executeSOPNode(context.Background(), parent.ID, parent.WorkflowSnapshot, call, attempt, 0)
		got, ok := s.RunState(parent.ID)
		if !ok {
			t.Fatal("missing parent")
		}
		step := got.Nodes["invoke"]
		if attempt == 1 {
			if step.Status != "pending" || step.ChildRunID != "" {
				t.Fatalf("child error should not disable parent retry: %+v", step)
			}
			continue
		}
		msg := step.Error
		if step.Status != "failed" || step.ChildRunID != child.ID || !strings.Contains(msg, "verification failed") || !strings.Contains(msg, "当前错误") {
			t.Fatalf("missing terminal child diagnosis: %+v", step)
		}
		if !utf8.ValidString(msg) || len(msg) > 1024 || strings.ContainsAny(msg, "\r\n") || strings.Contains(msg, "example-value") || strings.Contains(msg, "old-attempt") || strings.Contains(msg, "normal-output") {
			t.Fatalf("unexpected error excerpt: %q", msg)
		}
	}
}
