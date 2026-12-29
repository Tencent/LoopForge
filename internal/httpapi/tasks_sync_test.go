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
