package httpapi

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"gorm.io/gorm"
)

func TestSyncTasksReadsOnlyLinkedRunsAndSurvivesReadFailures(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := &tasksHandlers{deps: &deps{repo: s}}
	for _, id := range []string{"linked", "unrelated"} {
		if err := s.PutRun(domain.Run{ID: id, Status: "failed", Nodes: map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "pending_input"}}}); err != nil {
			t.Fatal(err)
		}
	}
	failedTable := ""
	reads := map[string]int64{}
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:task-sync", func(tx *gorm.DB) {
		table := tx.Statement.Table
		if table == "runs" || table == "run_nodes" || table == "issues" {
			reads[table] += tx.RowsAffected
			if table == failedTable {
				tx.AddError(errors.New("temporary read error"))
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	h.syncTasks()
	if len(reads) > 0 {
		t.Errorf("empty task list queried runs or issues, got %v", reads)
	}
	task := domain.Task{ID: "task", RunID: "linked", Status: "running"}
	if err := s.PutTask(task); err != nil {
		t.Fatal(err)
	}
	for _, failedTable = range []string{"runs", "run_nodes", ""} {
		reads = map[string]int64{}
		h.syncTasksAt = time.Time{}
		h.syncTasks()
		if got, ok := s.Task(task.ID); !ok || got.Status != "running" {
			t.Errorf("read failure %q: task changed to %q", failedTable, got.Status)
		}
		if reads["runs"] != 1 || reads["run_nodes"] > 1 {
			t.Errorf("read failure %q: wanted only linked runs and nodes, got %v", failedTable, reads)
		}
	}
}

func TestSyncTasksKeepsConcurrentDispatch(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := &tasksHandlers{deps: &deps{repo: s}}
	if err := s.PutTask(domain.Task{ID: "old", IssueID: "issue", Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	// Dispatch a replacement while the synchronizer is looking up run states.
	previous := latestTaskByIssue(s.Tasks())
	if err := s.PutTask(domain.Task{ID: "replacement", IssueID: "issue", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutIssue(domain.Issue{ID: "issue", ProjectID: "platform", Title: "rerun", Status: "in_progress", LatestTaskID: "replacement"}); err != nil {
		t.Fatal(err)
	}
	h.syncIssuesToLatestTask(previous)
	if got, ok := s.Issue("issue"); !ok || got.LatestTaskID != "replacement" || got.Status != "in_progress" {
		t.Errorf("stale snapshot replaced a concurrent dispatch: %s / %s", got.LatestTaskID, got.Status)
	}
}

func TestSyncTasksSkipsIssueOnTaskWriteFailure(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := &tasksHandlers{deps: &deps{repo: s}}
	if err := s.PutIssue(domain.Issue{ID: "issue", ProjectID: "platform", Title: "retry", Status: "in_progress", LatestTaskID: "task"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRun(domain.Run{ID: "run", Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutTask(domain.Task{ID: "task", IssueID: "issue", RunID: "run", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	fail := true
	if err := s.DB.Callback().Update().Before("gorm:update").Register("test:task-write", func(tx *gorm.DB) {
		if tx.Statement.Table == "tasks" && fail {
			tx.AddError(errors.New("temporary write failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	h.syncTasks()
	if got, _ := s.Issue("issue"); got.Status != "in_progress" {
		t.Errorf("propagated uncommitted status: %s", got.Status)
	}
	fail = false
	h.syncTasksAt = time.Time{}
	h.syncTasks()
	if got, _ := s.Issue("issue"); got.Status != "in_review" {
		t.Errorf("did not converge on retry: %s", got.Status)
	}
}
