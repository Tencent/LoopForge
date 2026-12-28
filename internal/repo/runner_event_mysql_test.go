package repo

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestMySQLRunnerEventRetainsLargeJSONAndDeduplicates(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id := fmt.Sprintf("rt-long-event-%d", time.Now().UnixNano())
	defer s.DB.Exec("DELETE FROM runner_task_events WHERE task_id = ?", id)
	data, err := json.Marshal(domain.TelemetryEvent{Name: "agent.output", Message: strings.Repeat("内容", 32768)})
	if err != nil {
		t.Fatal(err)
	}
	rows := []domain.RunnerTaskEvent{{Seq: 1, Type: "observation", Data: string(data)}, {Seq: 2, Type: "stdout", Data: "last"}}
	if n, err := s.AppendRunnerTaskEvents(id, rows); err != nil || n != 2 {
		t.Fatalf("inserted=%d err=%v", n, err)
	}
	rows[0].Data = "duplicate"
	if n, err := s.AppendRunnerTaskEvents(id, rows); err != nil || n != 0 {
		t.Fatalf("reinserted=%d err=%v", n, err)
	}
	got := s.RunnerTaskEvents(id)
	if len(got) != 2 || got[0].Data != string(data) || got[1].Data != "last" {
		t.Fatalf("event mismatch, want %d bytes in the first event", len(data))
	}
}
