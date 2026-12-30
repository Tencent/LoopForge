package engine

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestChildFailureDetail(t *testing.T) {
	child := domain.Run{
		WorkflowID: "wf-child",
		WorkflowSnapshot: domain.WorkflowDefinition{
			ID:   "wf-child",
			Name: "Child Flow",
			Nodes: []domain.WorkflowNode{
				{ID: "n1", Name: "Build"},
				{ID: "n2", Name: "Gate"},
			},
		},
		Nodes: map[string]*domain.NodeRun{
			"n1": {Status: "succeeded"},
			"n2": {Status: "failed", Attempt: 2, Error: "lint\n  failed:\t" + strings.Repeat("错", 450) + "tail-marker"},
		},
	}
	base := errors.New("child failed")
	gotErr := (&Engine{}).describeSOPFailure(base, child, locale.Chinese)
	if !errors.Is(gotErr, base) {
		t.Fatalf("detail must wrap the base failure: %v", gotErr)
	}
	got := gotErr.Error()
	if !strings.Contains(got, "Child Flow") || !strings.Contains(got, "Gate") || !strings.Contains(got, "lint failed:") || !strings.Contains(got, "tail-marker") {
		t.Fatalf("unexpected zh detail: %q", got)
	}
	if len([]rune(got)) > maxChildFailureErrorRunes+80 {
		t.Fatalf("detail not bounded: %d runes", len([]rune(got)))
	}

	gotEN := (&Engine{}).describeSOPFailure(base, child, locale.English).Error()
	if !strings.Contains(gotEN, `node "Gate" (attempt 2):`) {
		t.Fatalf("unexpected en detail: %q", gotEN)
	}

	bare := domain.Run{WorkflowID: "wf-bare", Nodes: map[string]*domain.NodeRun{"n1": {Status: "failed"}}}
	if got := (&Engine{}).describeSOPFailure(base, bare, locale.English).Error(); !strings.Contains(got, `node "n1"`) {
		t.Fatalf("failed node without error must still be named: %q", got)
	}

	clean := domain.Run{WorkflowID: "wf-clean", Nodes: map[string]*domain.NodeRun{"n1": {Status: "succeeded"}}}
	if got := (&Engine{}).describeSOPFailure(base, clean, locale.Chinese); got != base {
		t.Fatalf("expected base error unchanged without a failed node, got %q", got)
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
	wf := domain.WorkflowDefinition{
		ID:               "job",
		Name:             "Job",
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "lint", Name: "Lint", Type: "command", Command: "false"}},
	}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	child := domain.Run{
		ID:               "child",
		WorkflowID:       wf.ID,
		WorkflowSnapshot: wf,
		Status:           "failed",
		Nodes: map[string]*domain.NodeRun{
			"lint": {
				NodeID:     "lint",
				Status:     "failed",
				Attempt:    2,
				Error:      "verification failed\napi_key=example-value",
				FinishedAt: time.Now().UTC(),
			},
		},
		LogSequence: 3,
		Logs: []domain.LogRecord{
			{Sequence: 1, Stream: "stderr", Body: "old-attempt", Context: domain.TelemetryContext{NodeID: "lint", Attempt: 1}},
			{Sequence: 2, Stream: "stderr", Body: strings.Repeat("错", 300) + "当前错误", Context: domain.TelemetryContext{NodeID: "lint", Attempt: 2}},
			{Sequence: 3, Stream: "stdout", Body: "normal-output", Context: domain.TelemetryContext{NodeID: "lint", Attempt: 2}},
		},
	}
	if err := s.PutRun(child); err != nil {
		t.Fatal(err)
	}
	for _, attempt := range []int{1, 2} {
		call := domain.WorkflowNode{ID: "invoke", Type: "sop", SOPWorkflowID: wf.ID, MaxAttempts: 2}
		parent := domain.Run{
			ID:               "parent",
			WorkflowID:       "wrapper",
			Status:           "running",
			WorkflowSnapshot: domain.WorkflowDefinition{ID: "wrapper", Nodes: []domain.WorkflowNode{call}},
			Nodes: map[string]*domain.NodeRun{
				"invoke": {NodeID: "invoke", Status: "running", Attempt: attempt, ChildRunID: child.ID},
			},
		}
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
			if step.Status != "pending" || step.ChildRunID != "" || strings.Contains(step.Feedback, "verification failed") {
				t.Fatalf("child error containing 'verification ' should not disable parent retry: %+v", step)
			}
			continue
		}
		msg := step.Error
		if step.Status != "failed" || step.ChildRunID != child.ID || !strings.Contains(msg, "verification failed") || !strings.Contains(msg, "当前错误") {
			t.Fatalf("missing terminal child diagnosis: %+v", step)
		}
		if !utf8.ValidString(msg) || strings.ContainsAny(msg, "\r\n") || strings.Contains(msg, "example-value") || strings.Contains(msg, "old-attempt") || strings.Contains(msg, "normal-output") {
			t.Fatalf("unexpected error excerpt: %q", msg)
		}
	}
}

func TestDescribeSOPFailureLoadsEmptyNodesFromLightweightPoll(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(t.TempDir()))
	wf := domain.WorkflowDefinition{
		ID:               "build",
		Name:             "Build Flow",
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "compile", Name: "Compile", Type: "command", Command: "false"}},
	}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	stored := domain.Run{
		ID:               "child-lightweight",
		WorkflowID:       wf.ID,
		WorkflowSnapshot: wf,
		Status:           "failed",
		Nodes: map[string]*domain.NodeRun{
			"compile": {
				NodeID:     "compile",
				Status:     "failed",
				Attempt:    1,
				Error:      "exit status 2",
				FinishedAt: time.Now().UTC(),
			},
		},
		LogSequence: 1,
		Logs: []domain.LogRecord{
			{Sequence: 1, Stream: "stderr", Body: "undefined: missingSymbol", Context: domain.TelemetryContext{NodeID: "compile", Attempt: 1}},
		},
	}
	if err := s.PutRun(stored); err != nil {
		t.Fatal(err)
	}

	// Simulate a #2330 lightweight poll result that has only ID and Status.
	lightweight := domain.Run{ID: stored.ID, Status: "failed"}
	base := errors.New("Child LOOP build finished with status failed.")
	got := e.describeSOPFailure(base, lightweight, locale.English)
	if !errors.Is(got, base) {
		t.Fatalf("detail must wrap the base failure: %v", got)
	}
	msg := got.Error()
	for _, want := range []string{"Build Flow", `node "Compile"`, "(attempt 1)", "exit status 2", "missingSymbol"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("missing %q in enriched error %q", want, msg)
		}
	}
	if len([]rune(msg)) > 900 {
		t.Fatalf("enriched error not bounded: %d runes", len([]rune(msg)))
	}

	// A missing or changed child cannot supply node details; keep the base error.
	missing := e.describeSOPFailure(base, domain.Run{ID: "missing-child", Status: "failed"}, locale.English)
	if missing != base {
		t.Fatalf("expected base error when child details are unavailable, got %q", missing)
	}
}
