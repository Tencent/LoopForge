package repo

import (
	"testing"

	"agentflow/internal/domain"
)

func TestTaskSyncPreservesDetailsAndRejectsSupersededStatus(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	task := domain.Task{ID: "task", IssueID: "i", RunID: "missing", Status: "running", ScheduleJobID: "job", DispatchMode: "scheduled"}
	if err := st.PutTask(task); err != nil {
		t.Fatal(err)
	}
	before, _ := st.Task(task.ID)
	states, err := st.TaskSyncStates()
	if err != nil || len(states) != 1 || states[0].RunFound || states[0].CreatedJSON == "" || !states[0].TaskHeader().CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("unexpected task headers %+v err %v", states, err)
	}
	if ok, err := st.ApplyTaskSyncStatus(states[0], "cancelled"); err != nil || !ok {
		t.Fatalf("cannot update task %v %v", ok, err)
	}
	if ok, err := st.ApplyTaskSyncStatus(states[0], "completed"); err != nil || ok {
		t.Fatalf("obsolete status update %v %v", ok, err)
	}
	got, ok := st.Task(task.ID)
	if !ok || got.Status != "cancelled" || got.ScheduleJobID != task.ScheduleJobID || got.DispatchMode != task.DispatchMode || !got.CreatedAt.Equal(before.CreatedAt) || got.UpdatedAt.Before(before.UpdatedAt) {
		t.Fatalf("unexpected task %+v", got)
	}
}
