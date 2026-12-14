package repo

import (
	"fmt"
	"testing"
	"time"

	"agentflow/internal/application/issuequery"
	"agentflow/internal/domain"
)

func TestWorkspaceProjection(t *testing.T) {
	verifyWorkspaceProjection(t, newTestRunner(t), fmt.Sprintf("wp-%d", time.Now().UnixNano()))
}

func TestMySQLWorkspaceProjection(t *testing.T) {
	stores, id := admissionMySQLStores(t)
	verifyWorkspaceProjection(t, stores[0], "wp-"+id)
}

func verifyWorkspaceProjection(t *testing.T, s *Store, prefix string) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	old := now.Add(-4 * time.Minute)
	taskID, runID := prefix+"-task", prefix+"-run"
	task := domain.RunnerTask{ID: taskID, RunnerID: prefix, Provider: "terminal", Status: domain.RunnerTaskQueued, RunID: runID, Action: domain.RunnerTaskActionCleanupRun}
	t.Cleanup(func() {
		s.DB.Where("id = ?", taskID).Delete(&runnerTaskRow{})
		s.DB.Where("project_id = ?", prefix).Delete(&issueRow{})
		s.DB.Where("run_id = ?", runID).Delete(&WorkspaceCheckpoint{})
		s.DB.Where("id = ?", runID).Delete(&runRow{})
	})
	if err := s.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	var projected runnerTaskRow
	if err := s.DB.Select("run_id", "action").Where("id = ?", taskID).Take(&projected).Error; err != nil || projected.RunID == nil || *projected.RunID != runID || projected.Action == nil || *projected.Action != task.Action {
		t.Fatalf("projection missing: %v", err)
	}
	for _, legacy := range []bool{false, true} {
		if legacy {
			if err := s.DB.Model(&runnerTaskRow{}).Where("id = ?", taskID).Updates(map[string]any{"run_id": nil, "action": nil}).Error; err != nil {
				t.Fatal(err)
			}
		}
		if busy, err := s.HasActiveRunnerTasksForRun(runID); err != nil || !busy {
			t.Fatal("lost active task", legacy, err)
		}
		if busy, err := s.HasActiveRunnerTasksForRun(prefix + "-other"); err != nil || busy {
			t.Fatal("unrelated task", legacy, err)
		}
		rows, err := s.ResourceTasks(prefix)
		if err != nil || len(rows) != 1 || rows[0].RunID != runID || rows[0].Action != task.Action || rows[0].Invocation != nil {
			t.Fatal("metadata", legacy, err)
		}
	}
	row := runRow{ID: runID, Status: "failed", Revision: 3, Updated: &old}
	if err := s.DB.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	token, err := s.BeginWorkspaceCheckpointSave(runID, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.FinishWorkspaceCheckpointSave(runID, token, old, now, "disk quota"); err != nil {
		t.Fatal(err)
	}
	token, err = s.BeginManualCheckpointSave(runID, now)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_WORKSPACE_IDLE_TIMEOUT", "2m")
	if got, err := s.ClaimFailedArchiveCleanup(runID, token, 3, now); err != nil || got {
		t.Fatalf("active legacy task not protected: %v %v", got, err)
	}
	if err = s.DB.Where("id = ?", taskID).Delete(&runnerTaskRow{}).Error; err != nil {
		t.Fatal(err)
	}
	// A chat branch may hold the checkout under a different session ID.
	gen := assistantGenerationRow{SessionID: prefix + "-branch", Status: "running", WorkspaceRunID: runID, Payload: []byte("{}")}
	if err := s.DB.Create(&gen).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.DB.Delete(&gen) })
	if got, err := s.ClaimFailedArchiveCleanup(runID, token, 3, now); err != nil || got {
		t.Fatalf("running branch not protected: %v %v", got, err)
	}
	if err := s.DB.Delete(&gen).Error; err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_WORKSPACE_IDLE_TIMEOUT", "5m")
	if got, err := s.ClaimFailedArchiveCleanup(runID, token, 3, now); err != nil || got {
		t.Fatal("early cleanup", got, err)
	}
	t.Setenv("AGENTFLOW_WORKSPACE_IDLE_TIMEOUT", "2m")
	if got, err := s.ClaimFailedArchiveCleanup(runID, token, 3, now); err != nil || !got {
		t.Fatal("expired idle window", got, err)
	}
	if err := s.ResetWorkspaceClaim(runID, 2); err != nil {
		t.Fatal(err)
	}
	if run, ok := s.RunState(runID); !ok || run.WorkspaceCleanedAt.IsZero() {
		t.Fatal("stale compensation cleared claim")
	}
	if err := s.ResetWorkspaceClaim(runID, 3); err != nil {
		t.Fatal(err)
	}
	if run, ok := s.RunState(runID); !ok || !run.WorkspaceCleanedAt.IsZero() {
		t.Fatal("owner could not retry")
	}
}

func TestIssueSearchProjection(t *testing.T) {
	verifyIssueSearch(t, newTestRunner(t), fmt.Sprintf("ip-%d", time.Now().UnixNano()))
}
func TestMySQLIssueSearchProjection(t *testing.T) {
	stores, id := admissionMySQLStores(t)
	verifyIssueSearch(t, stores[0], "ip-"+id)
}
func verifyIssueSearch(t *testing.T, s *Store, project string) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	examples := []domain.Issue{
		{Title: "配-送 Sign In", AssigneeID: "Alice", Source: "tapd", ExternalRef: &domain.ExternalRef{Source: "tapd", ExternalID: "ABC-7621"}},
		{Title: "配送 Report", AssigneeUserID: 45, Source: "manual", TapdID: "838455"},
		{Title: "100% Complete", Source: "manual"},
	}
	t.Cleanup(func() { s.DB.Where("project_id = ?", project).Delete(&issueRow{}) })
	for k := range examples {
		i := &examples[k]
		i.ID = fmt.Sprintf("%s-%d", project, k)
		i.Number = k + 1
		i.ProjectID = project
		i.Status = "todo"
		i.UpdatedAt = now
		if err := s.writeIssue(*i); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		text, status, source, assignee string
		offset, total, index           int
	}{
		{"配送", "", "", "", 0, 2, 1}, {"配送", "", "", "", 1, 2, 0}, {"配送", "", "", "", 2, 2, -1},
		{"sign 配", "TODO, closed", "TAPD", "aLICE", 0, 1, 0}, {"", "todo", "MANUAL", "45", 0, 1, 1},
		{"838455", "", "", "", 0, 1, 1}, {"abc-7621", "", "", "", 0, 1, 0}, {"%", "", "", "unassigned", 0, 1, 2},
		{"not-found", "", "", "", 0, 0, -1}, {"", "todo", "", "unassigned", 0, 1, 2},
	} {
		q := issuequery.Query{ProjectID: project, Q: tc.text, Status: tc.status, Source: tc.source, Assignee: tc.assignee}
		items, total, err := s.SearchProjectIssues(t.Context(), q, tc.offset, 1)
		if err != nil || total != tc.total || tc.index < 0 && len(items) != 0 || tc.index >= 0 && (len(items) != 1 || items[0].ID != examples[tc.index].ID) {
			t.Errorf("query %+v returned %d / %d: %v", tc, len(items), total, err)
		}
	}
}

func TestWorkspaceProjectionProtectsChildren(t *testing.T) {
	s := newTestRunner(t)
	parent := domain.Run{ID: "run-parent", Status: "waiting", Nodes: map[string]*domain.NodeRun{
		"child": {NodeID: "child", Status: "waiting", ChildRunID: "run-sub"},
	}}
	if err := s.PutRun(parent); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRun(domain.Run{ID: "run-sub", Status: "waiting"}); err != nil {
		t.Fatal(err)
	}
	check := func(attached string, want bool) {
		t.Helper()
		got, err := s.WorkspaceTreeBusy(parent, func(id string) bool { return id == attached })
		if err != nil || got != want {
			t.Fatalf("attached=%q busy=%v want=%v err=%v", attached, got, want, err)
		}
	}
	check("run-sub", true)
	check("run-other", false)
	gen := assistantGenerationRow{SessionID: RunAssistantSessionID("run-sub"), Status: "running", Payload: []byte("{}")}
	if err := s.DB.Create(&gen).Error; err != nil {
		t.Fatal(err)
	}
	check("", true)
	if busy, err := s.LeasedCheckpointBusy(parent, nil); err != nil || !busy {
		t.Fatal("save must not ignore an active child turn", busy, err)
	}
	if err := s.DB.Delete(&gen).Error; err != nil {
		t.Fatal(err)
	}
	gen.SessionID = RunAssistantSessionID(parent.ID)
	if err := s.DB.Create(&gen).Error; err != nil {
		t.Fatal(err)
	}
	check("", true)
	if busy, err := s.LeasedCheckpointBusy(parent, nil); err != nil || busy {
		t.Fatal("lease owner cannot checkpoint its own turn", busy, err)
	}
}
