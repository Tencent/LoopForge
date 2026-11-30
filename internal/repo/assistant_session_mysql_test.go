package repo

import (
	"fmt"
	"os"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// MySQL's CAST(... AS JSON) is not valid on MariaDB, so session writes that
// pass JSON text to JSON_SET must use the portable form. Exercise rename,
// media write-back and the history projection against whichever MySQL-family
// server AGENTFLOW_TEST_MYSQL_DSN points at.
func TestAssistantSessionWritesOnMySQLCompatibleServer(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	st, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	const owner int64 = 900771
	id := fmt.Sprintf("mysql-session-%d", time.Now().UnixNano())
	t.Cleanup(func() { st.DB.Where("id = ?", id).Delete(&assistantSessionRow{}) })
	if err := st.PutAssistantSession(owner, domain.AssistantSession{
		ID:    id,
		Title: "旧标题",
		Messages: []domain.AssistantMessage{
			{Role: "user", AuthorID: owner, AuthorName: "owner", Content: "第一问"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	if err := st.SetAssistantSessionTitle(owner, id, "", "新标题"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	got, ok := st.AssistantSession(owner, id)
	if !ok || got.Title != "新标题" || !got.TitleEdited {
		t.Fatalf("after rename: ok=%v title=%q titleEdited=%v", ok, got.Title, got.TitleEdited)
	}

	messages := append(append([]domain.AssistantMessage(nil), got.Messages...), domain.AssistantMessage{Role: "assistant", Content: "第一答"})
	updated, err := st.SetAssistantSessionMedia(owner, id, got.UpdatedAt, messages)
	if err != nil || !updated {
		t.Fatalf("media write-back: updated=%v err=%v", updated, err)
	}
	got, _ = st.AssistantSession(owner, id)
	if len(got.Messages) != 2 || got.Messages[1].Content != "第一答" {
		t.Fatalf("after media write-back: %+v", got.Messages)
	}

	found := false
	for _, item := range st.ListAssistantSessions(owner) {
		if item.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatal("history list dropped the session")
	}
}
