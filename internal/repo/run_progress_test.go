package repo

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

func TestWriteProgressRowsByteLimitAndReplay(t *testing.T) {
	t.Parallel()
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := domain.Run{ID: "progress", Status: "running", WorkflowID: "wf", LogSequence: 1, Logs: []domain.LogRecord{{Sequence: 1, Body: "first"}}}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	var writes int
	if err := s.DB.Callback().Create().After("gorm:create").Register("test:progress-writes", func(tx *gorm.DB) {
		if tx.Statement.Table == "run_logs" {
			writes++
		}
	}); err != nil {
		t.Fatal(err)
	}
	r.LogSequence = 5
	r.Logs = []domain.LogRecord{
		{Sequence: 0, Body: "zero"},
		{Sequence: 1, Body: "cannot replace history"},
		{Sequence: 2, Body: strings.Repeat("a", 280<<10)},
		{Sequence: 3, Body: strings.Repeat("b", 280<<10)},
		{Sequence: 4, Body: strings.Repeat("c", 560<<10)},
		{Sequence: 5, Body: "before"},
		{Sequence: 5, Body: "after"},
	}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	logs, err := s.DumpRunLogs(r.ID, "")
	if err != nil || len(logs) != 5 || writes != 4 {
		t.Fatalf("logs=%d writes=%d err=%v", len(logs), writes, err)
	}
	if logs[0].Body != "first" || logs[4].Body != "after" {
		t.Fatal("changed cursor or upsert semantics")
	}
	for i := 1; i <= 3; i++ {
		if logs[i].Body != r.Logs[i+1].Body {
			t.Fatalf("payload changed at %d", i)
		}
	}
}

func TestRunProgressDoesNotRewriteCommittedHistory(t *testing.T) {
	t.Parallel()
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := domain.Run{ID: "append", WorkflowID: "wf", Status: "running", Events: []domain.RunEvent{{ID: "initial", Type: "run.started"}}, TelemetrySequence: 1, Telemetry: []domain.TelemetryEvent{{Sequence: 1, Message: "first"}}}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	r.Events[0].Message = "replayed"
	r.Telemetry[0].Message = "replayed"
	r.Events = append(r.Events, domain.RunEvent{ID: "second", Type: "run.progress"})
	r.Telemetry = append(r.Telemetry, domain.TelemetryEvent{Sequence: 3, Message: "next"})
	r.TelemetrySequence = 3
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	got, ok := s.Run(r.ID)
	if !ok || len(got.Events) != 2 || got.Events[0].Message != "" || got.Events[1].ID != "second" || len(got.Telemetry) != 2 || got.Telemetry[0].Message != "first" || got.Telemetry[1].Sequence != 3 {
		t.Fatalf("unexpected history %+v %+v", got.Events, got.Telemetry)
	}
}

func TestRunProgressReplacementEventAtSameIndex(t *testing.T) {
	t.Parallel()
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := domain.Run{ID: "replace", WorkflowID: "wf", Status: "waiting", Events: []domain.RunEvent{{ID: "first", Type: "gate.waiting"}}}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	r.Events = []domain.RunEvent{{ID: "second", Type: "run.succeeded"}}
	r.Status = "succeeded"
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	got, ok := s.Run(r.ID)
	if !ok || len(got.Events) != 1 || got.Events[0].ID != "second" || got.Events[0].Type != "run.succeeded" {
		t.Fatalf("missing replacement %+v", got.Events)
	}
}
