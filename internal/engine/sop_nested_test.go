package engine

import (
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"gorm.io/gorm"
)

// Reattach a three-level tree without starting workers. The innermost
// approval has already produced its output unless the tree is paused.
func nestedSOPTree(t *testing.T, paused bool) (*Engine, *repo.Store) {
	t.Helper()
	e, s := newRecoveryEngine(t)
	e.ConfigureExecution("api", "api", time.Minute, false)
	ids := []string{"root", "middle", "leaf"}
	for i, id := range ids {
		node := domain.WorkflowNode{ID: "step", Name: id + " step", Type: "approval"}
		step := &domain.NodeRun{NodeID: node.ID, Status: "succeeded", Attempt: 1}
		run := domain.Run{ID: id, WorkflowID: "wf-" + id, Status: "succeeded",
			Nodes:            map[string]*domain.NodeRun{node.ID: step},
			ExecutionContext: domain.TelemetryContext{WorkspaceRunID: ids[0], Language: "en"}}
		if i > 0 {
			run.ExecutionContext.ParentRunID, run.ExecutionContext.ParentNodeID = ids[i-1], node.ID
		}
		if i+1 < len(ids) {
			node.Type, node.SOPWorkflowID, node.MaxAttempts = "sop", "wf-"+ids[i+1], 2
			run.Status, step.Status, step.ChildRunID = "running", "running", ids[i+1]
		} else if !paused {
			appendArtifact(&run, node.ID, 1, "report", "report.md", "text/plain", []byte("ready"))
		}
		if paused {
			run.Status, run.PauseRequested = "waiting", true
			step.Status, step.Activity = "waiting_approval", "Paused by user"
		}
		run.WorkflowSnapshot = domain.WorkflowDefinition{ID: run.WorkflowID, Name: id + " flow", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{node}}
		if err := s.PutWorkflow(run.WorkflowSnapshot); err != nil {
			t.Fatal(err)
		}
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	return e, s
}

func failNestedArtifactReads(t *testing.T, s *repo.Store, id string) *atomic.Bool {
	t.Helper()
	var fail atomic.Bool
	fail.Store(true)
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:nested_read", func(q *gorm.DB) {
		if fail.Load() && q.Statement.Table == "run_artifacts" && len(q.Statement.Selects) == 0 && slices.Contains(q.Statement.Vars, any(id)) {
			q.AddError(errors.New("temporary artifact read error"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	return &fail
}

func runNestedSOPStep(t *testing.T, e *Engine, s *repo.Store, id string) *domain.NodeRun {
	t.Helper()
	run, ok := s.RunState(id)
	if !ok {
		t.Fatal("missing run", id)
	}
	e.executeSOPNode(t.Context(), id, run.WorkflowSnapshot, run.WorkflowSnapshot.Nodes[0], 1, 0)
	got, ok := s.RunState(id)
	if !ok || got.Nodes["step"] == nil {
		t.Fatal("missing node", id)
	}
	return got.Nodes["step"]
}

func TestNestedSOPHandoffReadKeepsEveryBinding(t *testing.T) {
	e, s := nestedSOPTree(t, false)
	fail := failNestedArtifactReads(t, s, "leaf")
	mid := runNestedSOPStep(t, e, s, "middle")
	if mid.Status != "failed" || mid.ChildRunID != "leaf" || !strings.Contains(mid.Error, "leaf") {
		t.Fatalf("middle status=%q child=%q error=%q", mid.Status, mid.ChildRunID, mid.Error)
	}
	if !strings.Contains(mid.Error, "temporary artifact read error") {
		t.Errorf("handoff lost the storage error: %q", mid.Error)
	}
	e.finishAt("middle", 0, "failed", "failed step")
	// The data store recovers before the outer worker sees the failure.
	fail.Store(false)
	stored, ok := s.Run("middle")
	if !ok || !slices.ContainsFunc(stored.Events, func(ev domain.RunEvent) bool {
		return ev.Type == "node.failed" && ev.NodeID == "step" && ev.Message == mid.Error
	}) {
		t.Errorf("missing failure event with the handoff diagnostic %q", mid.Error)
	}
	root := runNestedSOPStep(t, e, s, "root")
	if root.Status != "failed" || root.ChildRunID != "middle" || !strings.Contains(root.Error, "leaf") || !strings.Contains(root.Error, "middle step") {
		t.Fatalf("root status=%q child=%q error=%q", root.Status, root.ChildRunID, root.Error)
	}
	if !strings.Contains(root.Error, "temporary artifact read error") {
		t.Errorf("parent lost the storage error: %q", root.Error)
	}
	// The operator can still request a fresh execution explicitly.
	e.finishAt("root", 0, "failed", "failed step")
	if err := e.Retry("root", "step", "rerun the branch", ""); err != nil {
		t.Fatal(err)
	}
	fresh, ok := s.RunState("root")
	if !ok || fresh.Nodes["step"].Status != "pending" || fresh.Nodes["step"].ChildRunID != "" {
		t.Fatalf("explicit retry did not reset child: %+v", fresh.Nodes["step"])
	}
}

func TestNestedSOPLegacyChildFailure(t *testing.T) {
	for _, tc := range []struct {
		reason string
		keep   bool
	}{
		{"读取子 LOOP leaf 的产物失败", true},
		{"Could not read artifacts from child LOOP leaf.", true},
		{"读取子 LOOP leaf 的产物失败: database unavailable", true},
		{"Could not read artifacts from child LOOP leaf.: database unavailable", true},
		{"保存子 LOOP 产物失败", true},
		{"Could not save child LOOP artifacts", true},
		{"保存子 LOOP 产物失败: database unavailable", true},
		{"Could not save child LOOP artifacts: database unavailable", true},
		{"保存子 LOOP 产物失败后已恢复", false},
		{"log: Could not save child LOOP artifacts: storage failure", false},
		{"读取子 LOOP leaf 的产物失败后已恢复", false},
		{"Could not read artifacts from child LOOP other.: storage failure", false},
		{"log: Could not read artifacts from child LOOP leaf.: storage failure", false},
		{"Child LOOP wf-leaf finished with status failed.", false},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			e, s := nestedSOPTree(t, false)
			mid, _ := s.RunState("middle")
			mid.Status = "failed"
			n := mid.Nodes["step"]
			n.Status, n.Error = "failed", tc.reason
			if err := s.PutRun(mid); err != nil {
				t.Fatal(err)
			}
			top := runNestedSOPStep(t, e, s, "root")
			if tc.keep {
				if top.Status != "failed" || top.ChildRunID != "middle" || !strings.Contains(top.Error, tc.reason) {
					t.Errorf("legacy handoff lost: %+v", top)
				}
			} else if top.Status != "pending" || top.ChildRunID != "" {
				t.Errorf("ordinary failure no longer retried: %+v", top)
			}
		})
	}
}

func TestNestedSOPLegacyWriteFailureDoesNotReject(t *testing.T) {
	e, s := nestedSOPTree(t, false)
	mid, _ := s.RunState("middle")
	mid.Status = "failed"
	mid.Nodes["step"].Status = "failed"
	mid.Nodes["step"].Error = "Could not save child LOOP artifacts: storage failure"
	if err := s.PutRun(mid); err != nil {
		t.Fatal(err)
	}
	root, _ := s.RunState("root")
	wf := &root.WorkflowSnapshot
	wf.Nodes[0].MaxAttempts, wf.Nodes[0].RejectTo = 1, "prepare"
	wf.Nodes = append(wf.Nodes, domain.WorkflowNode{ID: "prepare", Type: "approval"})
	wf.Edges = []domain.WorkflowEdge{{Source: "prepare", Target: "step", When: "success"}}
	root.Nodes["prepare"] = &domain.NodeRun{NodeID: "prepare", Status: "succeeded", Attempt: 1}
	if err := s.PutRun(root); err != nil {
		t.Fatal(err)
	}
	step := runNestedSOPStep(t, e, s, "root")
	got, _ := s.RunState("root")
	prepare := got.Nodes["prepare"]
	if step.Status != "failed" || step.ChildRunID != "middle" || prepare.Status != "succeeded" || prepare.ReworkCount != 0 {
		t.Fatalf("step=%q child=%q prepare=%q reworks=%d", step.Status, step.ChildRunID, prepare.Status, prepare.ReworkCount)
	}
}

// A setup failure has no artifact diagnostic. Its typed error has to survive
// settlement and a separate read by the outer worker.
func TestNestedSOPSetupFailureKeepsBinding(t *testing.T) {
	e, s := nestedSOPTree(t, false)
	if err := s.DeleteWorkflow("wf-leaf"); err != nil {
		t.Fatal(err)
	}
	mid := runNestedSOPStep(t, e, s, "middle")
	if mid.Status != "failed" || mid.ChildRunID != "leaf" || !strings.Contains(mid.Error, "wf-leaf") {
		t.Fatalf("middle status=%q child=%q error=%q", mid.Status, mid.ChildRunID, mid.Error)
	}
	e.finishAt("middle", 0, "failed", "failed step")
	root := runNestedSOPStep(t, e, s, "root")
	if root.Status != "failed" || root.ChildRunID != "middle" || !strings.Contains(root.Error, mid.Error) {
		t.Fatalf("root status=%q child=%q error=%q", root.Status, root.ChildRunID, root.Error)
	}
}

func TestNestedSOPPauseChecksArtifactReadBeforeResuming(t *testing.T) {
	e, s := nestedSOPTree(t, true)
	fail := failNestedArtifactReads(t, s, "middle")
	if err := e.ResumePaused("root", "continue"); err == nil || !strings.Contains(err.Error(), "middle") {
		t.Fatalf("resume with unreadable middle run: %v", err)
	}
	for _, id := range []string{"root", "middle", "leaf"} {
		r, err := s.RunWithNodes(id)
		if err != nil || r.Status != "waiting" || !r.PauseRequested || r.HumanContext != "" {
			t.Errorf("%s partly resumed: status=%q paused=%t context=%q err=%v", id, r.Status, r.PauseRequested, r.HumanContext, err)
		}
	}
	fail.Store(false)
	if err := e.ResumePaused("root", "continue"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"root", "middle", "leaf"} {
		r, ok := s.RunState(id)
		if !ok || r.Status != "running" || r.PauseRequested {
			t.Errorf("%s did not resume after storage recovered: status=%q paused=%t", id, r.Status, r.PauseRequested)
		}
	}
}
