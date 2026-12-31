package engine

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// Trigger completion while delivering the first status, before select begins.
// Both event sequences must be delivered once, with the original protocol.
func TestDispatchedRunnerPollLoadsPayloadOnlyAtCompletion(t *testing.T) {
	e, s := newRecoveryEngine(t)
	task := domain.RunnerTask{ID: "poll-quiet", Status: domain.RunnerTaskRunning, Provider: "codebuddy", Invocation: &domain.RunnerInvocation{Executor: domain.ExecutorDefinition{Protocol: "stream-json"}}, Prompt: strings.Repeat("p", 1<<20)}
	if err := s.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AppendRunnerTaskEvents(task.ID, []domain.RunnerTaskEvent{{Seq: 1, Type: "stdout", Data: "{}"}, {Seq: 2, Type: "stdout", Data: "hello"}}); err != nil {
		t.Fatal(err)
	}
	var loaded, polls, events int
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:live-task", func(q *gorm.DB) {
		switch q.Statement.Table {
		case "runner_tasks":
			if len(q.Statement.Selects) == 0 || strings.Contains(strings.Join(q.Statement.Selects, ","), "payload") {
				loaded++
			} else {
				polls++
			}
		case "runner_task_events":
			events++
		}
	}); err != nil {
		t.Fatal(err)
	}
	var lines []string
	final, err := e.awaitDispatchedRunnerTask(t.Context(), task, func(ev domain.TelemetryEvent) {
		if ev.Name == "process.stdout" {
			lines = append(lines, ev.Message)
		}
		if ev.Name != "runner.started" {
			return
		}
		if ev.Provider != task.Provider || loaded != 0 {
			t.Fatalf("status provider=%s full reads=%d", ev.Provider, loaded)
		}
		if _, err := s.AppendRunnerTaskEvents(task.ID, []domain.RunnerTaskEvent{{Seq: 3, Type: "stdout", Data: "last"}}); err != nil {
			t.Fatal(err)
		}
		task.Status = domain.RunnerTaskSuccess
		task.Result = "done"
		task.Artifacts = map[string]string{"output": "content"}
		if err := s.PutRunnerTask(task); err != nil {
			t.Fatal(err)
		}
		e.NotifyRunnerTaskChanged(task.ID)
	})
	if err != nil || final.Result != "done" || final.Artifacts["output"] != "content" || strings.Join(lines, ",") != "hello,last" {
		t.Fatalf("wait err=%v result=%q stdout=%v", err, final.Result, lines)
	}
	if loaded != 1 || polls != 2 || events != 2 {
		t.Fatalf("payload reads=%d status polls=%d event polls=%d", loaded, polls, events)
	}
	if len(e.runnerTaskSubs) != 0 {
		t.Fatal("subscriber was not removed")
	}
	_, err = e.awaitRunnerTask(t.Context(), task.ID, nil)
	if err != nil || events != 2 {
		t.Fatalf("wait without a sink: %v, total event reads %d", err, events)
	}
}
