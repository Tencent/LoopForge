package repo

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
)

func TestMySQLRunEventMessageProjection(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("local MySQL DSN not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	id := fmt.Sprintf("run-msg-%d", time.Now().UnixNano())
	admissionMySQLCleanup(t, s, []string{id})
	long := strings.Repeat("🚀", 17000)
	events := []domain.RunEvent{
		{ID: id + "-1", Type: "waiting_approval", Message: "门禁确认\xe5\xb0…"},
		{ID: id + "-2", Type: "node.failed", Message: long},
	}
	if err := s.PutRun(domain.Run{ID: id, WorkflowID: "wf", Status: "waiting", Events: events}); err != nil {
		t.Fatal(err)
	}
	run, ok := s.Run(id)
	if !ok || len(run.Events) != 2 || !utf8.ValidString(run.Events[0].Message) || run.Events[1].Message != long {
		t.Fatal("event JSON did not round trip")
	}
	var rows []runEventRow
	if err := s.DB.Where("run_id = ?", id).Order("seq").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || !utf8.ValidString(rows[0].Message) || !strings.HasPrefix(rows[0].Message, "门禁确认") || !strings.HasSuffix(rows[0].Message, "…") || rows[1].Message != strings.Repeat("🚀", 16383) {
		t.Fatal("event TEXT column must keep complete characters within 65535 bytes")
	}
}
