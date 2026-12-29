package engine

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"

	"gorm.io/gorm"
)

type sopReadFault struct {
	table, id                   string
	at                          int
	persistent, paused, missing bool
}

func TestSOPReattachAfterTransientChildRead(t *testing.T) {
	for name, fault := range map[string]sopReadFault{
		"parent":   {table: "runs", id: "root", at: 1},
		"workflow": {table: "workflows", id: "review", at: 1},
		"reattach": {table: "runs", id: "original", at: 1},
		"poll":     {table: "runs", id: "original", at: 2},
		"handoff":  {table: "runs", id: "original", at: 3},
	} {
		t.Run(name, func(t *testing.T) { testSOPChildRead(t, fault) })
	}
}

func TestSOPPersistentReadFailureKeepsChild(t *testing.T) {
	for name, fault := range map[string]sopReadFault{
		"workflow":               {table: "workflows", id: "review", at: 1, persistent: true},
		"handoff":                {table: "run_artifacts", id: "original", at: 1, persistent: true},
		"missing at handoff":     {table: "runs", id: "original", at: 3, persistent: true, missing: true},
		"resume after admission": {table: "run_artifacts", id: "original", at: 1, persistent: true, paused: true},
	} {
		t.Run(name, func(t *testing.T) { testSOPChildRead(t, fault) })
	}
}

func boundSOPFixture(t *testing.T) (*Engine, *repo.Store, domain.WorkflowNode, domain.Run, domain.Run) {
	t.Helper()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	e := New(s, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("test", "", 0, false)
	workflow := domain.WorkflowDefinition{
		ID: "review", Name: "Review", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "check", Type: "approval"}},
	}
	if err := s.PutWorkflow(workflow); err != nil {
		t.Fatal(err)
	}
	invoke := domain.WorkflowNode{ID: "call", Type: "sop", SOPWorkflowID: workflow.ID, MaxAttempts: 2, RejectTo: "prepare"}
	parent := domain.Run{
		ID: "root", WorkflowID: "deploy", Status: "running",
		WorkflowSnapshot: domain.WorkflowDefinition{
			ID: "deploy", Nodes: []domain.WorkflowNode{{ID: "prepare", Type: "approval"}, invoke},
			Edges: []domain.WorkflowEdge{{Source: "prepare", Target: invoke.ID, When: "success"}},
		},
		Nodes: map[string]*domain.NodeRun{
			"prepare": {NodeID: "prepare", Status: "succeeded", Attempt: 1},
			"call":    {NodeID: "call", Status: "running", Attempt: 1, ChildRunID: "original"},
		},
	}
	child := domain.Run{
		ID: "original", Status: "succeeded", WorkflowID: workflow.ID, WorkflowSnapshot: workflow,
		ExecutionContext: domain.TelemetryContext{ParentRunID: parent.ID, ParentNodeID: invoke.ID},
		Nodes:            map[string]*domain.NodeRun{"check": {NodeID: "check", Status: "succeeded", Attempt: 1}},
	}
	return e, s, invoke, parent, child
}

func testSOPChildRead(t *testing.T, fault sopReadFault) {
	e, s, invoke, parent, child := boundSOPFixture(t)
	if fault.paused {
		parent.Nodes[invoke.ID].Activity = resumePausedChildActivity
		child.Status, child.PauseRequested = "waiting", true
		child.Nodes["check"].Status, child.Nodes["check"].Activity = "waiting_approval", "已由用户暂停"
	} else {
		appendArtifact(&child, "check", 1, "report", "report.md", "text/markdown", []byte("ready"))
	}
	for _, run := range []domain.Run{parent, child} {
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	reads := 0
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:child_reattach", func(q *gorm.DB) {
		if fault.table == "run_artifacts" && len(q.Statement.Selects) != 0 {
			return // only fail reads of the artifact bodies, not metadata
		}
		if q.Statement.Table == fault.table && slices.Contains(q.Statement.Vars, any(fault.id)) {
			reads++
			if reads < fault.at || (!fault.persistent && reads != fault.at) {
				return
			}
			if fault.missing {
				q.AddError(gorm.ErrRecordNotFound)
				return
			}
			q.AddError(errors.New("temporary read error"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	e.executeSOPNode(ctx, parent.ID, parent.WorkflowSnapshot, invoke, 1, 0)
	got, ok := s.RunState(parent.ID)
	if !ok || reads < fault.at {
		t.Fatalf("parent found=%v, child reads=%d, want at least %d", ok, reads, fault.at)
	}
	step := got.Nodes[invoke.ID]
	if fault.persistent {
		if fault.missing && reads != fault.at+2 {
			t.Fatalf("expected three handoff reads, got %d", reads-fault.at+1)
		}
		if step.Status != "failed" || step.Attempt != 1 || step.ChildRunID != child.ID || !strings.Contains(step.Error, fault.id) ||
			len(got.Artifacts) != 0 || got.Nodes["prepare"].Status != "succeeded" || childRunsOf(s, parent.ID) != 1 {
			t.Fatalf("after read failure: status=%s child=%s error=%q artifacts=%d upstream=%s children=%d", step.Status, step.ChildRunID, step.Error, len(got.Artifacts), got.Nodes["prepare"].Status, childRunsOf(s, parent.ID))
		}
		return
	}
	if len(got.Artifacts) != 1 || got.Artifacts[0].Content != "ready" {
		t.Errorf("expected one complete handoff, got %+v", got.Artifacts)
	}
	if step.Status != "succeeded" || step.ChildRunID != child.ID || childRunsOf(s, parent.ID) != 1 {
		t.Fatalf("after transient read: status=%q child=%q runs=%d err=%q", step.Status, step.ChildRunID, childRunsOf(s, parent.ID), step.Error)
	}
}

func TestSOPPollingReadErrorKeepsLiveChildUntilCanceled(t *testing.T) {
	e, st := newRecoveryEngine(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := st.PutRun(domain.Run{ID: "live", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	reads := 0
	if err := st.DB.Callback().Query().After("gorm:query").Register("test:sop_poll", func(q *gorm.DB) {
		// The final drain check has its own context and is not a poll.
		if ctx.Err() == nil && q.Statement.Table == "runs" && slices.Contains(q.Statement.Vars, any("live")) {
			reads++
			q.AddError(errors.New("transient poll error"))
			if reads == 2 {
				cancel()
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.waitChildRun(ctx, "root", "live"); !errors.Is(err, context.Canceled) || reads != 2 {
		t.Fatalf("polling returned %v after %d reads", err, reads)
	}
}

func TestSOPWaitHonorsCancelAfterParentReadError(t *testing.T) {
	e, s := newRecoveryEngine(t)
	for _, r := range []domain.Run{
		{ID: "parent", Status: "running", CancelRequested: true},
		{ID: "child", Status: "succeeded"},
	} {
		if err := s.PutRun(r); err != nil {
			t.Fatal(err)
		}
	}
	reads := 0
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:fail_parent_read", func(q *gorm.DB) {
		if q.Statement.Table == "runs" && slices.Contains(q.Statement.Vars, any("parent")) {
			reads++
			if reads == 1 {
				q.AddError(errors.New("temporary parent read error"))
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := e.waitChildRun(ctx, "parent", "child", locale.English)
	if err == nil || err.Error() != "Parent LOOP was canceled." || reads != 2 {
		t.Fatalf("missed parent cancellation after %d reads: %v", reads, err)
	}
}

func TestSOPWaitRetriesFinalControlRead(t *testing.T) {
	for _, tc := range []struct {
		name                string
		cancelParent        bool
		failures, wantReads int
		wantChild           string
	}{
		{"cancel", true, 1, 2, "cancelled"},
		{"drain", false, 1, 2, "waiting"},
		{"unconfirmed", true, 3, 3, "waiting"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, s := newRecoveryEngine(t)
			for _, r := range []domain.Run{
				{ID: "parent", Status: "running", Nodes: map[string]*domain.NodeRun{"call": {NodeID: "call", Status: "running", ChildRunID: "child"}}},
				{ID: "child", Status: "waiting", PauseRequested: true},
			} {
				if err := s.PutRun(r); err != nil {
					t.Fatal(err)
				}
			}
			if tc.cancelParent {
				if _, err := s.RequestRunCancel("parent"); err != nil {
					t.Fatal(err)
				}
			}
			reads := 0
			var deadline time.Time
			if err := s.DB.Callback().Query().After("gorm:query").Register("test:final_control_read", func(q *gorm.DB) {
				if q.Statement.Table == "runs" && slices.Contains(q.Statement.Vars, any("parent")) {
					reads++
					d, ok := q.Statement.Context.Deadline()
					if !ok || d.After(time.Now().Add(2*time.Second)) || (reads > 1 && !deadline.Equal(d)) {
						t.Errorf("control read %d did not share the final two-second deadline", reads)
					}
					deadline = d
					if reads <= tc.failures {
						q.AddError(errors.New("control read unavailable"))
					}
				}
			}); err != nil {
				t.Fatal(err)
			}
			ctx, stop := context.WithCancel(t.Context())
			stop()
			_, err := e.waitChildRun(ctx, "parent", "child")
			child, ok := s.RunState("child")
			if !errors.Is(err, context.Canceled) || !ok || child.Status != tc.wantChild || reads != tc.wantReads {
				t.Fatalf("wait error=%v control reads=%d child=%s; want %d reads and %s", err, reads, child.Status, tc.wantReads, tc.wantChild)
			}
		})
	}
}

func TestSOPCancelWinsOverChildOutcome(t *testing.T) {
	for _, tc := range []struct {
		name, childStatus string
		attempts          int
	}{
		{"approval with retry", "waiting", 2},
		{"approval with reject", "waiting", 1},
		{"failure before retry", "failed", 2},
		{"failure before reject", "failed", 1},
		{"success before commit", "succeeded", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, s, invoke, parent, child := boundSOPFixture(t)
			invoke.MaxAttempts = tc.attempts
			parent.WorkflowSnapshot.Nodes[1] = invoke
			child.Status, child.Nodes["check"].Status = tc.childStatus, tc.childStatus
			if tc.childStatus == "waiting" {
				child.Nodes["check"].Status = "waiting_approval"
			} else if tc.childStatus == "succeeded" {
				appendArtifact(&child, "check", 1, "report", "report.md", "text/markdown", []byte("ready"))
			}
			for _, run := range []domain.Run{parent, child} {
				if err := s.PutRun(run); err != nil {
					t.Fatal(err)
				}
			}
			var polled, requested bool
			cancelParent := func() {
				requested = true
				if _, err := s.RequestRunCancel(parent.ID); err != nil {
					t.Fatal(err)
				}
			}
			if tc.childStatus == "waiting" {
				cancelParent()
			} else if err := s.DB.Callback().Query().After("gorm:query").Register("test:sop_cancel", func(q *gorm.DB) {
				// Cancel after RunProgress read the parent header and before
				// the outcome write locks it, just as another instance could.
				if !requested && slices.Contains(q.Statement.Vars, any(parent.ID)) {
					if q.Statement.Table == "runs" && slices.Contains(q.Statement.Vars, any(child.ID)) {
						polled = true
					}
					if polled && q.Statement.Table == "run_artifacts" {
						cancelParent()
					}
				}
			}); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			e.executeSOPNode(ctx, parent.ID, parent.WorkflowSnapshot, invoke, 1, 0)
			if !requested || ctx.Err() != nil {
				t.Fatalf("cancel requested=%v context=%v", requested, ctx.Err())
			}
			e.finishAt(parent.ID, 0, "cancelled", "cancelled")
			got, ok := s.RunState(parent.ID)
			if !ok || got.Status != "cancelled" {
				t.Fatalf("parent status %q", got.Status)
			}
			step := got.Nodes[invoke.ID]
			if step.Status != "cancelled" || step.ChildRunID != child.ID || step.Attempt != 1 || step.Error != "" ||
				got.Nodes["prepare"].Status != "succeeded" || len(got.Artifacts) != 0 {
				t.Errorf("outcome after cancel: status=%s child=%q attempt=%d error=%q upstream=%s artifacts=%d", step.Status, step.ChildRunID, step.Attempt, step.Error, got.Nodes["prepare"].Status, len(got.Artifacts))
			}
			for _, ev := range got.Events {
				switch ev.Type {
				case "node.retry", "node.failed", "node.succeeded":
					t.Errorf("unexpected event %q", ev.Type)
				}
			}
			page, err := s.QueryRunTelemetry(parent.ID, invoke.ID, "", 0, 0, false, false, 20)
			if err != nil {
				t.Fatal(err)
			}
			for _, ev := range page.Events {
				if ev.Name == "artifact.published" {
					t.Error("cancelled handoff reported as published")
				}
			}
			want := tc.childStatus
			if want == "waiting" {
				want = "cancelled"
			}
			if end, ok := s.RunState(child.ID); !ok || end.Status != want {
				t.Errorf("child status %q, want %q", end.Status, want)
			}
		})
	}
}

func TestSOPAutoRejectRespectsLaterCancel(t *testing.T) {
	e, s, invoke, parent, child := boundSOPFixture(t)
	invoke.MaxAttempts = 1
	parent.WorkflowSnapshot.Nodes[1] = invoke
	if err := s.PutRun(parent); err != nil {
		t.Fatal(err)
	}
	// Make a cancellation visible with the failed outcome, before the
	// separate automatic rejection reloads the parent.
	if err := s.DB.Exec(`CREATE TRIGGER cancel_before_reject AFTER INSERT ON run_events
		WHEN NEW.type = 'node.failed' BEGIN
		UPDATE runs SET cancel_requested = 1, revision = revision + 1 WHERE id = NEW.run_id;
		END`).Error; err != nil {
		t.Fatal(err)
	}
	e.nodeFailedAt(parent.ID, invoke, 1, 0, errors.New("child failed"), true)
	got, ok := s.RunState(parent.ID)
	if !ok || !got.CancelRequested || got.Nodes["prepare"].Status != "succeeded" ||
		got.Nodes[invoke.ID].Status != "failed" || got.Nodes[invoke.ID].ChildRunID != child.ID {
		t.Fatalf("cancellation or failure overwritten: cancel=%v upstream=%+v step=%+v", got.CancelRequested, got.Nodes["prepare"], got.Nodes[invoke.ID])
	}
}
