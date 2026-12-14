package repo

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// Also runs against a disposable MySQL via AGENTFLOW_QUERY_TEST_MYSQL_DSN.
// Cleanup uses the real delete path, including the new message rows.
func assistantMessageFixture(t testing.TB, count, size int) (*Store, domain.AssistantSession) {
	t.Helper()
	s := queryTestStore(t)
	owner := time.Now().UnixNano()
	item := domain.AssistantSession{
		ID: fmt.Sprintf("msg-%d", owner), UserID: owner, Title: "会话记录", ProjectID: "test-project",
		Messages: make([]domain.AssistantMessage, count),
	}
	for i := range item.Messages {
		m := domain.AssistantMessage{Role: "user", AuthorID: owner, AuthorName: "A", Content: fmt.Sprintf("turn-%04d %s", i, strings.Repeat("x", size))}
		if i%2 == 1 {
			m.Role = "assistant"
			m.AuthorID = 0
			m.GenerationID = fmt.Sprint(i)
		}
		item.Messages[i] = m
	}
	if err := s.PutAssistantSession(owner, item); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteAssistantSession(owner, item.ID) })
	item, ok := s.AssistantSession(owner, item.ID)
	if !ok {
		t.Fatal("missing fixture")
	}
	return s, item
}

func assertAssistantTail(t testing.TB, s *Store, owner int64, id string, limit int) {
	t.Helper()
	// Compare to the rollback-compatible representation, including author
	// attribution outside the selected range, metadata and timestamp precision.
	var prior assistantSessionRow
	if err := s.DB.Where("id = ? AND user_id = ?", id, owner).Take(&prior).Error; err != nil {
		t.Fatal(err)
	}
	want, count, err := decodeAssistantSessionTail(prior, max(0, limit))
	if err != nil {
		t.Fatal(err)
	}
	got, total, ok := s.AssistantSessionRecent(owner, id, limit)
	if !ok || total != count || !reflect.DeepEqual(got, want) {
		t.Fatalf("tail differs for limit=%d total=%d want=%d messages=%d want=%d", limit, total, count, len(got.Messages), len(want.Messages))
	}
}

func TestAssistantMessageRange(t *testing.T) {
	s, item := assistantMessageFixture(t, 225, 4096)
	id, owner := item.ID, item.UserID
	for _, n := range []int{-1, 0, 1, 20, 225, 226} {
		assertAssistantTail(t, s, owner, id, n)
	}
	if _, _, ok := s.AssistantSessionRecent(owner+1, id, 1); ok {
		t.Fatal("cross-owner read")
	}
	if err := s.DeleteAssistantSession(owner+1, id); err == nil {
		t.Fatal("cross-owner delete")
	}
	if err := s.SetAssistantSessionTitle(owner, id, item.ProjectID, "重命名"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAssistantSessionArchived(owner, id, true); err != nil {
		t.Fatal(err)
	}
	assertAssistantTail(t, s, owner, id, 1)
	var messageRows, headers, headerBytes int
	cb := id + "-read"
	if err := s.DB.Callback().Query().After("gorm:query").Register(cb, func(tx *gorm.DB) {
		switch dest := tx.Statement.Dest.(type) {
		case *[]assistantMessageRow:
			messageRows += len(*dest)
		case *assistantSessionRow:
			headers++
			headerBytes += len(dest.Payload)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.DB.Callback().Query().Remove(cb) })
	tail, total, ok := s.AssistantSessionRecent(owner, id, 20)
	if !ok || total != 225 || !tail.Archived || tail.Title != "重命名" || len(tail.Messages) != 20 || headers != 1 || headerBytes > 4096 || messageRows != 20 {
		t.Fatalf("unexpected window total=%d headers=%d bytes=%d rows=%d", total, headers, headerBytes, messageRows)
	}
	list := s.ListAssistantSessions(owner)
	if len(list) != 1 || list[0].Messages != nil || list[0].Title != tail.Title || !list[0].ExecutionLocked() || messageRows != 20 {
		t.Fatal("session list loaded messages or lost metadata")
	}
}

func TestAssistantMessageIncrementalWriteAndRollback(t *testing.T) {
	s, item := assistantMessageFixture(t, 4, 1)
	id, owner := item.ID, item.UserID
	var positions []int
	fail := false
	cb := id + "-write"
	if err := s.DB.Callback().Create().Before("gorm:create").Register(cb, func(tx *gorm.DB) {
		rows, ok := tx.Statement.Dest.(*[]assistantMessageRow)
		if !ok {
			return
		}
		for _, row := range *rows {
			positions = append(positions, row.Position)
		}
		if fail {
			tx.AddError(errors.New("simulated message storage failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.DB.Callback().Create().Remove(cb) })
	save := func(want ...int) {
		t.Helper()
		positions = nil
		if err := s.PutAssistantSession(owner, item); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(positions, want) {
			t.Fatalf("wrote %v want %v", positions, want)
		}
		assertAssistantTail(t, s, owner, id, 20)
	}
	save()
	item.Messages = append(item.Messages, domain.AssistantMessage{Role: "user", Content: "new 🧩"})
	save(4)
	item.Messages[1].Content = "edited"
	save(1)
	item.Messages = item.Messages[:3]
	save()
	var n int64
	if err := s.DB.Model(&assistantMessageRow{}).Where("session_id = ?", id).Count(&n).Error; err != nil || n != 3 {
		t.Fatalf("stale rows %d: %v", n, err)
	}
	fail = true
	item.Messages = item.Messages[:2]
	item.Messages[0].Content = "must roll back"
	if err := s.PutAssistantSession(owner, item); err == nil {
		t.Fatal("expected failure")
	}
	kept, ok := s.AssistantSession(owner, id)
	if !ok || len(kept.Messages) != 3 || kept.Messages[0].Content == "must roll back" {
		t.Fatal("partial save")
	}
	if _, _, ok := s.readAssistantMessageTail(owner, id, 3); !ok {
		t.Fatal("truncated message rows did not roll back")
	}
	fail = false
	if err := s.DeleteAssistantSession(owner, id); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Model(&assistantMessageRow{}).Where("session_id = ?", id).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("orphaned rows %d: %v", n, err)
	}
}

func TestAssistantMessageLegacyFallbackAndMedia(t *testing.T) {
	s, item := assistantMessageFixture(t, 3, 16)
	id, owner := item.ID, item.UserID
	// An older writer replaced the complete session and left stale rows.
	item.Messages[2].Content = "old version saved this"
	if err := s.DB.Model(&assistantSessionRow{}).Where("id = ?", id).UpdateColumn("payload", mustJSON(item)).Error; err != nil {
		t.Fatal(err)
	}
	assertAssistantTail(t, s, owner, id, 1)
	if err := s.PutAssistantSession(owner, item); err != nil {
		t.Fatal(err)
	}
	assertAssistantTail(t, s, owner, id, 1)
	if _, _, ok := s.readAssistantMessageTail(owner, id, 1); !ok {
		t.Fatal("next save didn't index legacy transcript")
	}
	item.Messages[2].Attachments = []domain.AssistantAttachment{{ID: "test", Name: "file.png", MimeType: "image/png"}}
	if changed, err := s.SetAssistantSessionMedia(owner, id, item.UpdatedAt, item.Messages); err != nil || !changed {
		t.Fatalf("media update: changed=%t err=%v", changed, err)
	}
	if changed, err := s.SetAssistantSessionMedia(owner, id, item.UpdatedAt, nil); err != nil || changed {
		t.Fatal("stale media update overwrote transcript")
	}
	if m, _, ok := s.readAssistantMessageTail(owner, id, 1); !ok || len(m.Messages) != 1 || len(m.Messages[0].Attachments) != 1 {
		t.Fatal("media was not indexed")
	}
	assertAssistantTail(t, s, owner, id, 1)
	if err := s.DB.Model(&assistantMessageRow{}).Where("session_id = ? AND position = ?", id, 2).UpdateColumn("payload", []byte("{}")).Error; err != nil {
		t.Fatal(err)
	}
	assertAssistantTail(t, s, owner, id, 1)
	if err := s.DB.Where("session_id = ? AND position = ?", id, 2).Delete(&assistantMessageRow{}).Error; err != nil {
		t.Fatal(err)
	}
	assertAssistantTail(t, s, owner, id, 1)
	if err := s.PutAssistantSession(owner, item); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := s.readAssistantMessageTail(owner, id, 3); !ok {
		t.Fatal("missing row not restored by next write")
	}
}

func TestAssistantMessageBranchAndEdit(t *testing.T) {
	s, root := assistantMessageFixture(t, 6, 32)
	branch := root
	branch.ID += "-branch"
	branch.ParentSessionID = root.ID
	branch.RootSessionID = root.ID
	branch.ForkMessageIndex = 2
	branch.Messages = branch.Messages[:3]
	if err := s.CreateAssistantSessionBranch(root, branch); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteAssistantSession(root.UserID, branch.ID) })
	assertAssistantTail(t, s, root.UserID, branch.ID, 2)
	edited := domain.AssistantMessage{Role: "user", Content: "changed branch"}
	if err := s.ReplaceAssistantTurn(branch, 2, edited); err != nil {
		t.Fatal(err)
	}
	got, n, ok := s.readAssistantMessageTail(root.UserID, branch.ID, 1)
	if !ok || n != 3 || got.HistoryRevision != 1 || len(got.Messages) != 1 || got.Messages[0].Content != edited.Content {
		t.Fatal("branch edit missing")
	}
	assertAssistantTail(t, s, root.UserID, branch.ID, 3)
	if original, total, ok := s.readAssistantMessageTail(root.UserID, root.ID, 6); !ok || total != 6 || original.Messages[2].Content == edited.Content {
		t.Fatal("branch overwrote root")
	}
}

func BenchmarkAssistantMessageTail(b *testing.B) {
	s, item := assistantMessageFixture(b, 1000, 4096)
	const limit = 30
	b.Run("legacy", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			var row assistantSessionRow
			if err := s.DB.Where("id = ? AND user_id = ?", item.ID, item.UserID).Take(&row).Error; err != nil {
				b.Fatal(err)
			}
			if recent, n, err := decodeAssistantSessionTail(row, limit); err != nil || n != 1000 || len(recent.Messages) != limit {
				b.Fatal(n, err)
			}
		}
	})
	b.Run("split", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, n, ok := s.AssistantSessionRecent(item.UserID, item.ID, limit)
			if !ok || n != 1000 || len(got.Messages) != limit {
				b.Fatal("recent read")
			}
		}
	})
	if err := s.DB.Model(&assistantSessionRow{}).Where("id = ?", item.ID).UpdateColumn("payload", mustJSON(item)).Error; err != nil {
		b.Fatal(err)
	}
	b.Run("old-format-window", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, n, ok := s.AssistantSessionRecent(item.UserID, item.ID, limit)
			if !ok || n != 1000 || len(got.Messages) != limit {
				b.Fatal("legacy window")
			}
		}
	})
}

func TestAssistantMessageLegacyListAndRange(t *testing.T) {
	s := queryTestStore(t)
	owner := time.Now().UnixNano()
	var rows []assistantSessionRow
	for i := range 55 {
		item := domain.AssistantSession{ID: fmt.Sprintf("legacy-%d-%d", owner, i), UserID: owner}
		item.Messages = []domain.AssistantMessage{{Role: "user", Content: fmt.Sprintf("旧聊天 %02d", i), AuthorID: owner}, {Role: "assistant", Content: strings.Repeat("history", 1<<13)}, {Role: "user", Content: "尾部"}, {Role: "assistant", Content: "reply"}}
		if i == 0 {
			item.Messages = append([]domain.AssistantMessage{{Role: "assistant", Content: "welcome"}}, item.Messages...)
		}
		if i == 1 {
			item.Messages[0].Content = strings.Repeat(" ", 135) + item.Messages[0].Content
		}
		rows = append(rows, assistantSessionRow{ID: item.ID, UserID: owner, Payload: mustJSON(item)})
	}
	if err := s.DB.CreateInBatches(&rows, 10).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.DB.Where("user_id = ?", owner).Delete(&assistantSessionRow{}) })
	var transferred, updates int
	cb := fmt.Sprintf("legacy-read-%d", owner)
	if err := s.DB.Callback().Query().After("gorm:query").Register(cb, func(tx *gorm.DB) {
		switch dest := tx.Statement.Dest.(type) {
		case *[]assistantSessionRow:
			for _, row := range *dest {
				if len(row.Payload) > 4096 {
					transferred++
				}
			}
		case *assistantSessionRow:
			if len(dest.Payload) > 4096 {
				transferred++
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.DB.Callback().Query().Remove(cb) })
	if err := s.DB.Callback().Raw().After("gorm:raw").Register(cb, func(tx *gorm.DB) {
		if strings.Contains(tx.Statement.SQL.String(), "UPDATE assistant_sessions SET title") {
			updates++
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.DB.Callback().Raw().Remove(cb) })
	list := s.ListAssistantSessions(owner)
	if len(list) != len(rows) || updates != 2 || transferred > 2 {
		t.Fatalf("listed=%d updates=%d full transfers=%d", len(list), updates, transferred)
	}
	titles := map[string]string{}
	for _, item := range list {
		if len(item.Messages) != 0 || len(item.Participants) != 1 || item.Participants[0].ID != owner || !item.ExecutionLocked() {
			t.Fatal("legacy list lost metadata or included messages")
		}
		titles[item.ID] = item.Title
	}
	for i, row := range rows {
		if titles[row.ID] != fmt.Sprintf("旧聊天 %02d", i) {
			t.Fatalf("legacy title %d = %q", i, titles[row.ID])
		}
	}
	transferred = 0
	_ = s.ListAssistantSessions(owner)
	for _, limit := range []int{0, 1, 2} {
		tail, n, ok := s.AssistantSessionRecent(owner, rows[2].ID, limit)
		if !ok || n != 4 || len(tail.Messages) != limit || (limit > 0 && tail.Messages[limit-1].Content != "reply") {
			t.Fatalf("legacy tail limit=%d len=%d total=%d", limit, len(tail.Messages), n)
		}
	}
	if transferred != 0 || updates != 2 {
		t.Fatalf("legacy replay transferred %d whole payloads, title updates=%d", transferred, updates)
	}
	var n int64
	if err := s.DB.Model(&assistantMessageRow{}).Where("session_id = ?", rows[2].ID).Count(&n).Error; err != nil || n != 0 {
		t.Fatal("legacy read should not backfill message rows")
	}
}

func TestAssistantMessageUpgradeFromOldTable(t *testing.T) {
	// Never drop tables from a configured DSN. This fixture is a dedicated
	// in-memory database with a pre-upgrade session and no message table.
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.DB.Migrator().DropTable(&assistantMessageRow{}); err != nil {
		t.Fatal(err)
	}
	old := domain.AssistantSession{ID: "legacy-chat", UserID: 81, Title: "existing", Messages: []domain.AssistantMessage{{Role: "user", Content: "keep me"}}}
	row := assistantSessionRow{ID: old.ID, UserID: old.UserID, Title: old.Title, Payload: mustJSON(old)}
	if err := s.DB.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := autoMigrateIncremental(s.DB); err != nil {
			t.Fatal(err)
		}
		if !s.DB.Migrator().HasTable(&assistantMessageRow{}) {
			t.Fatal("incremental upgrade didn't register the new table")
		}
		assertAssistantTail(t, s, old.UserID, old.ID, 1)
	}
	var after assistantSessionRow
	if err := s.DB.Where("id = ?", old.ID).Take(&after).Error; err != nil || !slices.Equal(after.Payload, row.Payload) {
		t.Fatal("startup or read modified old payload")
	}
	old.Messages = append(old.Messages, domain.AssistantMessage{Role: "assistant", Content: "new reply"})
	if err := s.PutAssistantSession(old.UserID, old); err != nil {
		t.Fatal(err)
	}
	assertAssistantTail(t, s, old.UserID, old.ID, 2)
	var n int64
	if err := s.DB.Model(&assistantMessageRow{}).Where("session_id = ?", old.ID).Count(&n).Error; err != nil || n != 2 {
		t.Fatal("legacy append didn't store full sequence")
	}
}
