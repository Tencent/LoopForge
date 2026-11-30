package repo

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// MySQL's CAST(... AS JSON) is not valid on MariaDB, so session writes that
// pass JSON text to JSON_SET must use the portable form. Exercise rename,
// media write-back, the history projection and the participant backfill
// against whichever MySQL-family server AGENTFLOW_TEST_MYSQL_DSN points at.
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
	testAssistantSessionJSONWrites(t, st)
}

// The same scenarios on SQLite keep the json() branch covered in CI.
func TestAssistantSessionWritesOnSQLite(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	testAssistantSessionJSONWrites(t, st)
}

func testAssistantSessionJSONWrites(t *testing.T, st *Store) {
	// A per-run owner keeps a shared MySQL database free of cross-run rows.
	owner := 900_000_000 + time.Now().UnixNano()%100_000_000
	const peer int64 = 900771
	t.Cleanup(func() { st.DB.Where("user_id = ?", owner).Delete(&assistantSessionRow{}) })
	seq := 0
	newSession := func(t *testing.T) string {
		t.Helper()
		seq++
		id := fmt.Sprintf("json-session-%d-%d", owner, seq)
		if err := st.PutAssistantSession(owner, domain.AssistantSession{
			ID:    id,
			Title: "旧标题",
			Messages: []domain.AssistantMessage{
				{Role: "user", AuthorID: owner, AuthorName: "owner", Content: "第一问"},
			},
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// A row written before participant summaries were cached: no
	// participants, participantsVersion or unknownParticipants keys, so both
	// the JSON_TABLE projection and the backfill have work to do.
	newLegacySession := func(t *testing.T) string {
		t.Helper()
		seq++
		id := fmt.Sprintf("json-legacy-%d-%d", owner, seq)
		payload := fmt.Sprintf(`{"id":%q,"userId":%d,"shared":true,"title":"旧格式","messages":[`+
			`{"role":"user","authorId":%d,"authorName":"甲","content":"a"},`+
			`{"role":"assistant","content":"答"},`+
			`{"role":"user","authorId":%d,"authorName":"乙 😀","content":"b"},`+
			`{"role":"user","content":"无署名"}]}`, id, owner, owner, peer)
		now := time.Now().UTC().Truncate(time.Millisecond)
		if err := st.DB.Create(&assistantSessionRow{ID: id, UserID: owner, Title: "旧格式", Payload: []byte(payload), Created: &now, Updated: &now}).Error; err != nil {
			t.Fatal(err)
		}
		return id
	}
	checkLegacyParticipants := func(t *testing.T, step string, s domain.AssistantSession) {
		t.Helper()
		if len(s.Participants) != 2 || s.Participants[0].ID != owner || s.Participants[1].ID != peer || s.Participants[1].Name != "乙 😀" || !s.UnknownParticipants {
			t.Fatalf("%s: participants=%+v unknown=%v", step, s.Participants, s.UnknownParticipants)
		}
	}

	t.Run("rename", func(t *testing.T) {
		id := newSession(t)
		if err := st.SetAssistantSessionTitle(owner, id, "", "新标题"); err != nil {
			t.Fatalf("rename: %v", err)
		}
		got, ok := st.AssistantSession(owner, id)
		if !ok || got.Title != "新标题" || !got.TitleEdited {
			t.Fatalf("after rename: ok=%v title=%q titleEdited=%v", ok, got.Title, got.TitleEdited)
		}
	})

	t.Run("media write-back", func(t *testing.T) {
		id := newSession(t)
		got, _ := st.AssistantSession(owner, id)
		messages := append(append([]domain.AssistantMessage(nil), got.Messages...), domain.AssistantMessage{Role: "assistant", Content: "第一答"})
		updated, err := st.SetAssistantSessionMedia(owner, id, got.UpdatedAt, messages)
		if err != nil || !updated {
			t.Fatalf("media write-back: updated=%v err=%v", updated, err)
		}
		got, _ = st.AssistantSession(owner, id)
		if len(got.Messages) != 2 || got.Messages[1].Content != "第一答" {
			t.Fatalf("after media write-back: %+v", got.Messages)
		}
	})

	// A failing projection is invisible in the list itself: it silently falls
	// back to metadata and, on 1064/1305, latches noSummaryProjection for the
	// process. Assert on the latch and on the projection directly.
	t.Run("history projection", func(t *testing.T) {
		latched := noSummaryProjection.Load()
		noSummaryProjection.Store(false)
		t.Cleanup(func() { noSummaryProjection.Store(latched) })
		current, legacy := newSession(t), newLegacySession(t)

		listed := map[string]domain.AssistantSession{}
		for _, item := range st.ListAssistantSessions(owner) {
			listed[item.ID] = item
		}
		if noSummaryProjection.Load() {
			t.Error("history list fell back to metadata and disabled the summary projection")
		}
		if _, ok := listed[current]; !ok {
			t.Error("history list dropped the current-format session")
		}
		item, ok := listed[legacy]
		if !ok {
			t.Error("history list dropped the legacy session")
		}

		var rows []assistantSessionRow
		if err := st.assistantSessionSummaries().Where("id = ?", legacy).Find(&rows).Error; err != nil {
			t.Fatalf("summary projection: %v", err)
		}
		if len(rows) != 1 {
			t.Fatalf("summary projection rows: %d", len(rows))
		}
		checkLegacyParticipants(t, "projected row", decodeAssistantSession(rows[0]))
		checkLegacyParticipants(t, "listed legacy session", item)
	})

	t.Run("participant backfill", func(t *testing.T) {
		id := newLegacySession(t)
		var full []assistantSessionRow
		if err := st.DB.Table("assistant_sessions").Where("id = ?", id).Find(&full).Error; err != nil {
			t.Fatal(err)
		}
		if n := st.backfillAssistantParticipants(full); n != 1 {
			t.Fatalf("participant backfill updated %d rows, want 1", n)
		}
		var row assistantSessionRow
		if err := st.DB.Table("assistant_sessions").Where("id = ?", id).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		// Stored values must be JSON array/boolean, not strings holding JSON text.
		var stored struct {
			Participants []domain.AssistantParticipant `json:"participants"`
			Version      int                           `json:"participantsVersion"`
			Unknown      bool                          `json:"unknownParticipants"`
		}
		if err := json.Unmarshal(row.Payload, &stored); err != nil || stored.Version != 1 {
			t.Fatalf("backfilled payload: err=%v version=%d payload=%s", err, stored.Version, row.Payload)
		}
		checkLegacyParticipants(t, "backfilled payload", domain.AssistantSession{Participants: stored.Participants, UnknownParticipants: stored.Unknown})
	})
}
