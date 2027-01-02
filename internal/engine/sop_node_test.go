package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"

	"gorm.io/gorm"
)

func TestWaitChildRunDrainDoesNotHydrateOrCancelChild(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, id := range []string{"parent", "child"} {
		if err := s.PutRun(domain.Run{ID: id, Status: "running"}); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reads := 0
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:drain_on_poll", func(tx *gorm.DB) {
		reads++
		if tx.Statement.Table != "runs" || len(tx.Statement.Selects) != 3 {
			t.Errorf("unexpected query during wait: %s", tx.Statement.SQL.String())
		}
		if reads == 1 {
			cancel()
		}
	}); err != nil {
		t.Fatal(err)
	}
	_, err = (&Engine{repo: s}).waitChildRun(ctx, "parent", "child")
	// One poll, then one independent check for explicit parent cancellation.
	if !errors.Is(err, context.Canceled) || reads != 2 {
		t.Fatalf("reads=%d err=%v", reads, err)
	}
}

func TestWaitChildRunMissingAndFailed(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.PutRun(domain.Run{ID: "failed-child", Status: "failed"}); err != nil {
		t.Fatal(err)
	}
	reads := 0
	if err := s.DB.Callback().Query().Before("gorm:query").Register("test:count_wait_reads", func(tx *gorm.DB) {
		reads++
	}); err != nil {
		t.Fatal(err)
	}
	e := &Engine{repo: s}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := e.waitChildRun(ctx, "parent", "missing", locale.English); err == nil || err.Error() != "Child LOOP run was not found." || reads != 1 {
		t.Fatalf("missing child: reads=%d err=%v", reads, err)
	}
	child, err := e.waitChildRun(ctx, "parent", "failed-child")
	if err != nil || child.Status != "failed" || reads != 2 {
		t.Fatalf("failed child: status=%s reads=%d err=%v", child.Status, reads, err)
	}
}

func TestWaitChildRunReadFailures(t *testing.T) {
	t.Parallel()
	fault := errors.New("injected run read failure")
	for _, tc := range []struct {
		name      string
		table     string
		failures  int
		wantError bool
	}{
		{"status recovery", "runs", 3, false},
		{"handoff recovery", "run_artifacts", 1, false},
		{"persistent handoff failure", "run_artifacts", 3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			child := domain.Run{ID: "child", Status: "succeeded", Artifacts: []domain.Artifact{{ID: "result", Name: "result", Content: "ready"}}}
			if err := s.PutRun(child); err != nil {
				t.Fatal(err)
			}
			reads := 0
			if err := s.DB.Callback().Query().Before("gorm:query").Register("test:fail_wait_read", func(tx *gorm.DB) {
				if tx.Statement.Table == tc.table {
					reads++
					if reads <= tc.failures {
						tx.AddError(fault)
					}
				}
			}); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			got, err := (&Engine{repo: s}).waitChildRun(ctx, "parent", child.ID)
			if tc.wantError {
				if shouldRetryFailedAttempt(domain.WorkflowNode{MaxAttempts: 2}, 1, err) || !errors.Is(err, errSOPHandoffRead) {
					t.Fatalf("handoff error must not restart the child: %v", err)
				}
				if !errors.Is(err, fault) || reads != tc.failures {
					t.Fatalf("reads=%d, expected wrapped database error, got %v", reads, err)
				}
				return
			}
			if err != nil || reads <= tc.failures || got.Status != "succeeded" || len(got.Artifacts) != 1 || got.Artifacts[0].Content != "ready" {
				t.Fatalf("handoff after retry: status=%s artifacts=%v err=%v", got.Status, got.Artifacts, err)
			}
		})
	}
}

func TestSOPNodeRunsChildAndHandsOffArtifacts(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	run := startSOPArtifactHandoff(t, s)
	waitFor(t, s, run.ID, "succeeded")
	finished, _ := s.Run(run.ID)
	if finished.Nodes["prd-sop"].Status != "succeeded" || strings.TrimSpace(finished.Nodes["prd-sop"].ChildRunID) == "" {
		t.Fatalf("sop node=%#v", finished.Nodes["prd-sop"])
	}
	if finished.Nodes["use"].Status != "succeeded" {
		t.Fatalf("downstream node=%#v", finished.Nodes["use"])
	}
	for _, art := range finished.Artifacts {
		if art.NodeID == "prd-sop" && art.Name == "test-branch-merge" && strings.Contains(art.Content, "ready") {
			if len(art.ID) > 64 {
				t.Fatalf("imported artifact ID exceeds run_artifacts.id width: %q", art.ID)
			}
			return
		}
	}
	t.Fatalf("parent did not inherit child artifact: %+v", finished.Artifacts)
}

func TestSOPNodeArtifactWriteFailureKeepsSuccessfulChild(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.DB.Exec("CREATE TRIGGER reject_import BEFORE INSERT ON run_artifacts " +
		"WHEN NEW.node_id = 'prd-sop' BEGIN SELECT RAISE(ABORT, 'artifact write rejected'); END").Error; err != nil {
		t.Fatal(err)
	}
	run := startSOPArtifactHandoff(t, s)
	finished := waitRun(t, s, run.ID, 5*time.Second, func(r domain.Run) bool { return r.Status == "failed" })
	node := finished.Nodes["prd-sop"]
	if node.Status != "failed" || node.Attempt != 1 || strings.Count(node.Error, "artifact write rejected") != 1 {
		t.Fatalf("sop node did not report the first attempt's write error: %#v", node)
	}
	child, ok := s.RunState(node.ChildRunID)
	if !ok || child.Status != "succeeded" || childRunsOf(s, run.ID) != 1 {
		t.Fatalf("parent did not retain its only successful child: %q (%s)", node.ChildRunID, child.Status)
	}
	page, err := s.QueryRunTelemetry(run.ID, "prd-sop", "", 0, 0, false, false, 200)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range page.Events {
		if event.Name == "artifact.published" {
			t.Fatalf("rolled back artifact was reported as published: %+v", event)
		}
	}
}

func startSOPArtifactHandoff(t *testing.T, s *repo.Store) domain.Run {
	t.Helper()
	child := domain.WorkflowDefinition{
		ID: "child-prd", Name: "Child PRD", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{
			ID: "write", Name: "Write", Type: "script", ScriptLanguage: "shell",
			Script: "printf '# PRD\\nready\\n' > prd.md", MaxAttempts: 1,
			ArtifactOutputs: []domain.ArtifactContract{{Name: "test-branch-merge", Path: "prd.md", Required: true}},
		}},
	}
	parent := domain.WorkflowDefinition{
		ID: "req-flow", Name: "Requirement flow", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{
			{
				ID: "prd-sop", Name: "产品 LOOP", Type: "sop", SOPWorkflowID: child.ID, MaxAttempts: 2,
				ArtifactOutputs: []domain.ArtifactContract{{Name: "test-branch-merge", Path: "prd.md", Required: true}},
			},
			{
				ID: "use", Name: "Use", Type: "script", ScriptLanguage: "shell",
				Script: "test -f .agentflow/inputs/prd-sop/test-branch-merge.md", MaxAttempts: 1,
			},
		},
		Edges: []domain.WorkflowEdge{{ID: "e1", Source: "prd-sop", Target: "use", When: "success"}},
	}
	if err := s.PutWorkflow(child); err != nil {
		t.Fatal(err)
	}
	if err := s.PutWorkflow(parent); err != nil {
		t.Fatal(err)
	}
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
	t.Cleanup(func() { drainTestEngine(t, e) })
	run, err := e.Start(parent.ID, "做徽章")
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// 子 LOOP 成功不能把整条需求标成已交付；父流程失败时需求仍要能重试。
func TestSOPChildSuccessDoesNotDeliverParentIssue(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	issue := domain.Issue{ID: "issue-sop-child", ProjectID: "p", Title: "t", Status: "todo", Kind: "requirement"}
	if err := s.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	child := domain.WorkflowDefinition{
		ID: "child-ok", Name: "Child", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "ok", Name: "OK", Type: "script", ScriptLanguage: "shell", Script: "true", MaxAttempts: 1}},
	}
	parent := domain.WorkflowDefinition{
		ID: "parent-fails", Name: "Parent", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{
			{ID: "sub", Name: "Sub", Type: "sop", SOPWorkflowID: child.ID, MaxAttempts: 1},
			{ID: "boom", Name: "Boom", Type: "script", ScriptLanguage: "shell", Script: "exit 1", MaxAttempts: 1},
		},
		Edges: []domain.WorkflowEdge{{ID: "e1", Source: "sub", Target: "boom", When: "success"}},
	}
	for _, wf := range []domain.WorkflowDefinition{child, parent} {
		if err := s.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
	defer drainTestEngine(t, e)
	run, err := e.StartWithRepositoriesContext(parent.ID, "x", nil, domain.TelemetryContext{IssueID: issue.ID})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, run.ID, "failed")
	finished, _ := s.Run(run.ID)
	childRun, ok := s.Run(finished.Nodes["sub"].ChildRunID)
	if !ok || childRun.Status != "succeeded" {
		t.Fatalf("child run = %+v", childRun.Status)
	}
	got, _ := s.Issue(issue.ID)
	if got.DeliveryState == "merged" || got.Status == "done" {
		t.Fatalf("child success delivered the issue: status=%s delivery=%s", got.Status, got.DeliveryState)
	}
}

// 发布（Drain）打断父流程时子 LOOP 不能被取消；新 worker 接着等原来的子 LOOP，而不是重跑一遍。
func TestSOPNodeReattachesChildAfterDrain(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	marker := filepath.Join(t.TempDir(), "go")
	child := domain.WorkflowDefinition{
		ID: "slow-child", Name: "Slow child", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "wait", Name: "Wait", Type: "command", Command: "while [ ! -e " + marker + " ]; do sleep 0.05; done", MaxAttempts: 3}},
	}
	parent := domain.WorkflowDefinition{
		ID: "parent-drain", Name: "Parent", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "sub", Name: "Sub", Type: "sop", SOPWorkflowID: child.ID, MaxAttempts: 3}},
	}
	for _, wf := range []domain.WorkflowDefinition{child, parent} {
		if err := s.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	a := New(s, runtime.NewManagerWithLimit(root, 2))
	a.ConfigureExecution("worker-a", "shared-host", 2*time.Second, true)
	run, err := a.Start(parent.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	var childID string
	waitRun(t, s, run.ID, 3*time.Second, func(got domain.Run) bool {
		if nr := got.Nodes["sub"]; nr != nil && nr.ChildRunID != "" {
			childID = nr.ChildRunID
			c, _ := s.RunState(childID)
			return c.Nodes["wait"] != nil && c.Nodes["wait"].Status == "running"
		}
		return false
	})
	drainCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := a.Drain(drainCtx); err != nil {
		t.Fatalf("drain: %v", err)
	}
	if c, _ := s.RunState(childID); c.Status == "cancelled" || c.CancelRequested {
		t.Fatalf("drain cancelled the child LOOP: %s", c.Status)
	}

	b := New(s, runtime.NewManagerWithLimit(root, 2))
	defer drainTestEngine(t, b)
	b.ConfigureExecution("worker-b", "shared-host", 2*time.Second, true)
	if claimed := b.ResumeInterruptedRuns(); len(claimed) != 2 {
		t.Fatalf("claimed %v", claimed)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got := waitRun(t, s, run.ID, 5*time.Second, func(got domain.Run) bool { return got.Status == "succeeded" })
	if got.Nodes["sub"].ChildRunID != childID {
		t.Fatalf("parent started a new child %s instead of %s", got.Nodes["sub"].ChildRunID, childID)
	}
	children := 0
	for _, r := range s.Runs() {
		if r.ExecutionContext.ParentRunID == run.ID {
			children++
		}
	}
	if children != 1 {
		t.Fatalf("child runs = %d, want 1", children)
	}
	page, err := s.QueryRunTelemetry(run.ID, "sub", "", 0, 0, false, false, 200)
	if err != nil {
		t.Fatal(err)
	}
	reattached := false
	for _, event := range page.Events {
		reattached = reattached || event.Name == "sop.child.reattached"
	}
	if !reattached {
		t.Fatalf("reattaching the child must be visible in the parent trace: %+v", page.Events)
	}
}

func childRunsOf(s *repo.Store, parentID string) int {
	n := 0
	for _, r := range s.Runs() {
		if r.ExecutionContext.ParentRunID == parentID {
			n++
		}
	}
	return n
}

// 暂停父流程要连带暂停子 LOOP；子 LOOP 在父流程暂停期间跑完，父流程继续时直接用它的结果。
func TestSOPNodePauseCascadesAndReusesFinishedChild(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	marker := filepath.Join(t.TempDir(), "go")
	child := domain.WorkflowDefinition{
		ID: "pause-child", Name: "Child", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "wait", Name: "Wait", Type: "command", Command: "while [ ! -e " + marker + " ]; do sleep 0.05; done", MaxAttempts: 1}},
	}
	parent := domain.WorkflowDefinition{
		ID: "pause-parent", Name: "Parent", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "sub", Name: "Sub", Type: "sop", SOPWorkflowID: child.ID, MaxAttempts: 1}},
	}
	for _, wf := range []domain.WorkflowDefinition{child, parent} {
		if err := s.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
	defer drainTestEngine(t, e)
	run, err := e.Start(parent.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	var childID string
	waitRun(t, s, run.ID, 3*time.Second, func(got domain.Run) bool {
		if nr := got.Nodes["sub"]; nr != nil && nr.ChildRunID != "" {
			childID = nr.ChildRunID
			c, _ := s.RunState(childID)
			return c.Nodes["wait"] != nil && c.Nodes["wait"].Status == "running"
		}
		return false
	})
	if err := e.Pause(run.ID); err != nil {
		t.Fatal(err)
	}
	waitRun(t, s, run.ID, 3*time.Second, func(got domain.Run) bool { return got.Status == "waiting" && got.PauseRequested })
	waitRun(t, s, childID, 3*time.Second, func(got domain.Run) bool { return got.Status == "waiting" && got.PauseRequested })

	// The operator continues only the child; it finishes while the parent is still paused.
	if err := e.ResumePaused(childID, ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitRun(t, s, childID, 5*time.Second, func(got domain.Run) bool { return got.Status == "succeeded" })
	if got, _ := s.RunState(run.ID); got.Status != "waiting" {
		t.Fatalf("parent status = %s, want still paused", got.Status)
	}
	if err := e.ResumePaused(run.ID, ""); err != nil {
		t.Fatal(err)
	}
	got := waitRun(t, s, run.ID, 5*time.Second, func(got domain.Run) bool { return got.Status == "succeeded" })
	if got.Nodes["sub"].ChildRunID != childID || childRunsOf(s, run.ID) != 1 {
		t.Fatalf("parent restarted the finished child: node child=%s runs=%d", got.Nodes["sub"].ChildRunID, childRunsOf(s, run.ID))
	}
}

// 暂停期间 LOOP 节点改指向了另一条 LOOP 并刷新：继续时不能复用旧 LOOP 的子运行结果。
func TestSOPNodeRepointedWhilePausedStartsNewChild(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	marker := filepath.Join(t.TempDir(), "go")
	oldChild := domain.WorkflowDefinition{
		ID: "old-child", Name: "Old", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "wait", Name: "Wait", Type: "command", Command: "while [ ! -e " + marker + " ]; do sleep 0.05; done", MaxAttempts: 1}},
	}
	newChild := domain.WorkflowDefinition{
		ID: "new-child", Name: "New", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "ok", Name: "OK", Type: "command", Command: "true", MaxAttempts: 1}},
	}
	parent := domain.WorkflowDefinition{
		ID: "repoint-parent", Name: "Parent", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "sub", Name: "Sub", Type: "sop", SOPWorkflowID: oldChild.ID, MaxAttempts: 1}},
	}
	for _, wf := range []domain.WorkflowDefinition{oldChild, newChild, parent} {
		if err := s.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
	defer drainTestEngine(t, e)
	run, err := e.Start(parent.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	var oldID string
	waitRun(t, s, run.ID, 3*time.Second, func(got domain.Run) bool {
		if nr := got.Nodes["sub"]; nr != nil && nr.ChildRunID != "" {
			oldID = nr.ChildRunID
			c, _ := s.RunState(oldID)
			return c.Nodes["wait"] != nil && c.Nodes["wait"].Status == "running"
		}
		return false
	})
	if err := e.Pause(run.ID); err != nil {
		t.Fatal(err)
	}
	waitRun(t, s, oldID, 3*time.Second, func(got domain.Run) bool { return got.Status == "waiting" && got.PauseRequested })
	waitRun(t, s, run.ID, 3*time.Second, func(got domain.Run) bool { return got.Status == "waiting" })
	if err := e.ResumePaused(oldID, ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitRun(t, s, oldID, 5*time.Second, func(got domain.Run) bool { return got.Status == "succeeded" })

	wf, _ := s.Workflow(parent.ID)
	wf.Nodes[0].SOPWorkflowID = newChild.ID
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	if err := e.RefreshRunSOP(run.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.ResumePaused(run.ID, ""); err != nil {
		t.Fatal(err)
	}
	got := waitRun(t, s, run.ID, 5*time.Second, func(got domain.Run) bool { return domain.TerminalRunStatus(got.Status) })
	if got.Status != "succeeded" {
		t.Fatalf("parent = %s", got.Status)
	}
	child, _ := s.RunState(got.Nodes["sub"].ChildRunID)
	if child.ID == oldID || child.WorkflowID != newChild.ID {
		t.Fatalf("parent reused the old LOOP's child %s (workflow %s)", child.ID, child.WorkflowID)
	}
}

// 恢复父流程时，被连带暂停的子 LOOP 也要一起继续。
func TestSOPNodeResumeParentResumesPausedChild(t *testing.T) {
	t.Parallel()
	pauseParentThen(t, false)
}

// 父流程暂停后直接取消，被连带暂停的子 LOOP 也要取消。
func TestSOPNodeCancelPausedParentCancelsChild(t *testing.T) {
	t.Parallel()
	pauseParentThen(t, true)
}

func pauseParentThen(t *testing.T, cancelInstead bool) {
	t.Helper()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	marker := filepath.Join(t.TempDir(), "go")
	child := domain.WorkflowDefinition{
		ID: "resume-child", Name: "Child", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "wait", Name: "Wait", Type: "command", Command: "while [ ! -e " + marker + " ]; do sleep 0.05; done", MaxAttempts: 1}},
	}
	parent := domain.WorkflowDefinition{
		ID: "resume-parent", Name: "Parent", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "sub", Name: "Sub", Type: "sop", SOPWorkflowID: child.ID, MaxAttempts: 1}},
	}
	for _, wf := range []domain.WorkflowDefinition{child, parent} {
		if err := s.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
	defer drainTestEngine(t, e)
	run, err := e.Start(parent.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	var childID string
	waitRun(t, s, run.ID, 3*time.Second, func(got domain.Run) bool {
		if nr := got.Nodes["sub"]; nr != nil && nr.ChildRunID != "" {
			childID = nr.ChildRunID
			c, _ := s.RunState(childID)
			return c.Nodes["wait"] != nil && c.Nodes["wait"].Status == "running"
		}
		return false
	})
	if err := e.Pause(run.ID); err != nil {
		t.Fatal(err)
	}
	waitRun(t, s, childID, 3*time.Second, func(got domain.Run) bool { return got.Status == "waiting" && got.PauseRequested })
	waitRun(t, s, run.ID, 3*time.Second, func(got domain.Run) bool { return got.Status == "waiting" })
	if cancelInstead {
		if err := e.Cancel(run.ID); err != nil {
			t.Fatal(err)
		}
		waitRun(t, s, childID, 3*time.Second, func(got domain.Run) bool { return got.Status == "cancelled" })
		return
	}
	if err := e.ResumePaused(run.ID, ""); err != nil {
		t.Fatal(err)
	}
	waitRun(t, s, childID, 3*time.Second, func(got domain.Run) bool { return got.Status == "running" })
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got := waitRun(t, s, run.ID, 5*time.Second, func(got domain.Run) bool { return got.Status == "succeeded" })
	if got.Nodes["sub"].ChildRunID != childID || childRunsOf(s, run.ID) != 1 {
		t.Fatalf("child=%s runs=%d", got.Nodes["sub"].ChildRunID, childRunsOf(s, run.ID))
	}
}

// 子 LOOP 失败导致父流程失败；在子 LOOP 上重跑后，父流程要接上这次重跑继续，而不是停在失败或另起一个子 LOOP。
func TestSOPChildRetryResumesFailedParent(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	marker := filepath.Join(t.TempDir(), "ok")
	child := domain.WorkflowDefinition{
		ID: "flaky-child", Name: "Child", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "check", Name: "Check", Type: "command", Command: "test -e " + marker, MaxAttempts: 1}},
	}
	parent := domain.WorkflowDefinition{
		ID: "flaky-parent", Name: "Parent", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{
			{ID: "sub", Name: "Sub", Type: "sop", SOPWorkflowID: child.ID, MaxAttempts: 1},
			{ID: "after", Name: "After", Type: "command", Command: "true", MaxAttempts: 1},
		},
		Edges: []domain.WorkflowEdge{{ID: "e1", Source: "sub", Target: "after", When: "success"}},
	}
	for _, wf := range []domain.WorkflowDefinition{child, parent} {
		if err := s.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
	defer drainTestEngine(t, e)
	run, err := e.Start(parent.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	failed := waitRun(t, s, run.ID, 5*time.Second, func(got domain.Run) bool { return got.Status == "failed" })
	childID := failed.Nodes["sub"].ChildRunID
	if c, _ := s.RunState(childID); c.Status != "failed" {
		t.Fatalf("child status = %s", c.Status)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.Retry(childID, "check", "", ""); err != nil {
		t.Fatal(err)
	}
	got := waitRun(t, s, run.ID, 5*time.Second, func(got domain.Run) bool { return got.Status == "succeeded" })
	if got.Nodes["sub"].ChildRunID != childID || childRunsOf(s, run.ID) != 1 {
		t.Fatalf("child=%s runs=%d", got.Nodes["sub"].ChildRunID, childRunsOf(s, run.ID))
	}
	if got.Nodes["after"].Status != "succeeded" {
		t.Fatalf("downstream = %+v", got.Nodes["after"])
	}
}

func TestSOPChildRetryReattachesRunnerParent(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	runner := domain.Runner{
		ID: "runner-sop-retry", Name: "LOOP runner", Status: domain.RunnerStatusOnline,
		Runtimes: []domain.RunnerRuntime{{Provider: "terminal", Status: domain.RuntimeStatusOnline}},
	}
	if err := s.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	execution := domain.TelemetryContext{ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: runner.ID}
	childWorkflow := domain.WorkflowDefinition{ID: "runner-child", Nodes: []domain.WorkflowNode{
		{ID: "work", Type: "command", Command: "true", MaxAttempts: 1},
	}}
	parent := domain.Run{
		ID: "run-runner-parent", WorkflowID: "runner-parent", Status: "failed", ExecutionContext: execution,
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "runner-parent", Nodes: []domain.WorkflowNode{
			{ID: "sub", Type: "sop", SOPWorkflowID: childWorkflow.ID, MaxAttempts: 1},
		}},
		Nodes: map[string]*domain.NodeRun{
			"sub": {NodeID: "sub", Status: "failed", Attempt: 1, ChildRunID: "run-runner-child"},
		},
	}
	execution.ParentRunID, execution.ParentNodeID = parent.ID, "sub"
	child := domain.Run{
		ID: "run-runner-child", WorkflowID: childWorkflow.ID, WorkflowSnapshot: childWorkflow,
		Status: "failed", ExecutionContext: execution,
		Nodes: map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "failed", Attempt: 1}},
	}
	for _, run := range []domain.Run{parent, child} {
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	e := New(s, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("", "", 0, false)
	if err := e.Retry(child.ID, "work", "retry", ""); err != nil {
		t.Fatal(err)
	}
	reattached, ok := s.RunState(parent.ID)
	node := reattached.Nodes["sub"]
	if !ok || reattached.Status != "running" || node == nil || node.Status != "pending" || node.ChildRunID != child.ID {
		t.Fatalf("parent did not resume with child %s: status=%q node=%+v", child.ID, reattached.Status, node)
	}
}

// startPausedParentWithChild starts parent -> LOOP child (waits for marker), pauses
// the parent and returns once both are paused.
func startPausedParentWithChild(t *testing.T, s *repo.Store, e *Engine, prefix string, before bool) (parentID, childID, marker string) {
	t.Helper()
	marker = filepath.Join(t.TempDir(), "go")
	child := domain.WorkflowDefinition{
		ID: prefix + "-child", Name: "Child", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "wait", Name: "Wait", Type: "command", Command: "while [ ! -e " + marker + " ]; do sleep 0.05; done", MaxAttempts: 1}},
	}
	parent := domain.WorkflowDefinition{
		ID: prefix + "-parent", Name: "Parent", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "sub", Name: "Sub", Type: "sop", SOPWorkflowID: child.ID, MaxAttempts: 1}},
	}
	if before {
		parent.Nodes = append([]domain.WorkflowNode{{ID: "first", Name: "First", Type: "command", Command: "true", MaxAttempts: 1}}, parent.Nodes...)
		parent.Edges = []domain.WorkflowEdge{{ID: "e1", Source: "first", Target: "sub", When: "success"}}
	}
	for _, wf := range []domain.WorkflowDefinition{child, parent} {
		if err := s.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	run, err := e.Start(parent.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	waitRun(t, s, run.ID, 3*time.Second, func(got domain.Run) bool {
		if nr := got.Nodes["sub"]; nr != nil && nr.ChildRunID != "" {
			childID = nr.ChildRunID
			c, _ := s.RunState(childID)
			return c.Nodes["wait"] != nil && c.Nodes["wait"].Status == "running"
		}
		return false
	})
	if err := e.Pause(run.ID); err != nil {
		t.Fatal(err)
	}
	waitRun(t, s, childID, 3*time.Second, func(got domain.Run) bool { return got.Status == "waiting" && got.PauseRequested })
	waitRun(t, s, run.ID, 3*time.Second, func(got domain.Run) bool { return got.Status == "waiting" })
	return run.ID, childID, marker
}

// 父流程暂停时子 LOOP 被单独取消：继续父流程应如实失败，而不是悄悄另起一个子 LOOP。
func TestSOPNodeFollowsCancelledChildOnResume(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
	defer drainTestEngine(t, e)
	parentID, childID, _ := startPausedParentWithChild(t, s, e, "cancelled", false)
	if err := e.Cancel(childID); err != nil {
		t.Fatal(err)
	}
	waitRun(t, s, childID, 3*time.Second, func(got domain.Run) bool { return got.Status == "cancelled" })
	if err := e.ResumePaused(parentID, ""); err != nil {
		t.Fatal(err)
	}
	got := waitRun(t, s, parentID, 5*time.Second, func(got domain.Run) bool { return domain.TerminalRunStatus(got.Status) })
	if got.Status != "failed" || childRunsOf(s, parentID) != 1 {
		t.Fatalf("parent=%s children=%d, want failed with the one cancelled child", got.Status, childRunsOf(s, parentID))
	}
}

// 从更早的节点重跑暂停中的父流程：旧的子 LOOP 不再被引用，必须被取消，而不是留着占用工作区。
func TestSOPRetryEarlierNodeCancelsLiveChild(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
	defer drainTestEngine(t, e)
	parentID, oldChild, marker := startPausedParentWithChild(t, s, e, "orphan", true)
	if err := e.Retry(parentID, "first", "", ""); err != nil {
		t.Fatal(err)
	}
	waitRun(t, s, oldChild, 3*time.Second, func(got domain.Run) bool { return got.Status == "cancelled" })
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got := waitRun(t, s, parentID, 5*time.Second, func(got domain.Run) bool { return domain.TerminalRunStatus(got.Status) })
	if got.Status != "succeeded" || got.Nodes["sub"].ChildRunID == oldChild {
		t.Fatalf("parent=%s child=%s", got.Status, got.Nodes["sub"].ChildRunID)
	}
}

// 子 LOOP 失败导致父流程失败；在子 LOOP 上「手动通过」失败节点后，父流程也要接着跑。
func TestSOPChildPassResumesFailedParent(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	child := domain.WorkflowDefinition{
		ID: "pass-child", Name: "Child", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "check", Name: "Check", Type: "command", Command: "false", MaxAttempts: 1}},
	}
	parent := domain.WorkflowDefinition{
		ID: "pass-parent", Name: "Parent", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{
			{ID: "sub", Name: "Sub", Type: "sop", SOPWorkflowID: child.ID, MaxAttempts: 1},
			{ID: "after", Name: "After", Type: "command", Command: "true", MaxAttempts: 1},
		},
		Edges: []domain.WorkflowEdge{{ID: "e1", Source: "sub", Target: "after", When: "success"}},
	}
	for _, wf := range []domain.WorkflowDefinition{child, parent} {
		if err := s.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
	defer drainTestEngine(t, e)
	run, err := e.Start(parent.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	failed := waitRun(t, s, run.ID, 5*time.Second, func(got domain.Run) bool { return got.Status == "failed" })
	childID := failed.Nodes["sub"].ChildRunID
	waitRun(t, s, childID, 3*time.Second, func(got domain.Run) bool { return got.Status == "failed" })
	if err := e.Pass(childID, "check", ""); err != nil {
		t.Fatal(err)
	}
	got := waitRun(t, s, run.ID, 5*time.Second, func(got domain.Run) bool { return got.Status == "succeeded" })
	if got.Nodes["sub"].ChildRunID != childID || childRunsOf(s, run.ID) != 1 || got.Nodes["after"].Status != "succeeded" {
		t.Fatalf("child=%s runs=%d after=%s", got.Nodes["sub"].ChildRunID, childRunsOf(s, run.ID), got.Nodes["after"].Status)
	}
}

func TestSOPNodeRejectsSelfReference(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	wf := domain.WorkflowDefinition{
		ID: "loop", Name: "Loop", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "self", Name: "Self", Type: "sop", SOPWorkflowID: "loop", MaxAttempts: 1}},
	}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 1))
	if _, err := e.Start(wf.ID, ""); err == nil || !strings.Contains(err.Error(), "own workflow") {
		t.Fatalf("want self-reference error, got %v", err)
	}
}

// 子 LOOP 的节点被打回重做过，父流程要拿最新一版产物，而不是被否决的第一版。
func TestImportChildArtifactsTakesNewestAttempt(t *testing.T) {
	t.Parallel()
	t0 := time.Now().UTC()
	child := domain.Run{Artifacts: []domain.Artifact{
		{Name: "plan", Content: "v2", Attempt: 2, CreatedAt: t0.Add(time.Minute)},
		{Name: "plan", Content: "v1", Attempt: 1, CreatedAt: t0},
		{Name: "repository-patch", Content: "diff", CreatedAt: t0},
	}}
	got, err := importChildArtifacts("parent", domain.WorkflowNode{ID: "sub"}, 1, child)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Content != "v2" {
		t.Fatalf("imported %+v, want only the newest plan", got)
	}
}
