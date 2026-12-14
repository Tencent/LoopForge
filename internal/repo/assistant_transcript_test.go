package repo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"testing"

	"agentflow/internal/domain"
)

func TestAssistantTranscriptRows(t *testing.T) {
	t.Setenv("AGENTFLOW_ASSISTANT_STORAGE", "rows")
	s, item := assistantMessageFixture(t, 100, 2048)
	id, owner := item.ID, item.UserID
	assertHeader := func(count int) {
		t.Helper()
		var row assistantSessionRow
		if err := s.DB.Where("id = ?", id).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		n, err := row.rowsOnlyCount()
		if err != nil || n == nil || *n != count || len(row.Payload) > 4096 {
			t.Fatalf("stored count=%v body bytes=%d err=%v", n, len(row.Payload), err)
		}
	}
	assertHeader(100)
	t.Setenv("AGENTFLOW_ASSISTANT_STORAGE", "")
	if _, ok := s.AssistantSession(owner+1, id); ok {
		t.Fatal("cross-user read")
	}
	if _, _, ok := s.AssistantSessionRecent(owner+1, id, 20); ok {
		t.Fatal("cross-user tail")
	}
	tail, total, ok := s.AssistantSessionRecent(owner, id, 20)
	if !ok || total != 100 || len(tail.Messages) != 20 || tail.Messages[0].Content != item.Messages[80].Content {
		t.Fatalf("tail count %d/%d", len(tail.Messages), total)
	}
	if !tail.ExecutionLocked() || s.AssistantSessionMessageCounts([]string{id})[id] != 100 {
		t.Fatal("missing execution lock/count")
	}
	if err := s.SetAssistantSessionArchived(owner, id, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAssistantSessionTitle(owner, id, item.ProjectID, "新标题"); err != nil {
		t.Fatal(err)
	}
	after, ok := s.AssistantSession(owner, id)
	if !ok || len(after.Messages) != 100 || !after.Archived || after.Title != "新标题" {
		t.Fatal("metadata update discarded transcript")
	}
	assertHeader(100)
	after.Messages[2].Attachments = []domain.AssistantAttachment{{ID: id + "-attachment"}}
	after.Messages[3].Usage = &domain.TokenUsage{InputTokens: 41}
	after.Messages[3].Unfinished = "模拟缺少工具"
	after.Messages[3].Content = `{"message":"答复🏠","opaque":"skipped"}`
	changed, err := s.SetAssistantSessionMedia(owner, id, after.UpdatedAt, after.Messages)
	if err != nil || !changed {
		t.Fatalf("media=%v %v", changed, err)
	}
	assertHeader(100)
	if err := s.ReplaceInstalledCLIFailure("codex", "模拟缺少工具", "", "执行环境已更新"); err != nil {
		t.Fatal(err)
	}
	msg, ok := s.AssistantActivityMessage(owner, id, 3)
	if !ok || msg.Unfinished != "执行环境已更新" {
		t.Fatalf("activity after install: %v %q", ok, msg.Unfinished)
	}
	if _, ok := s.AssistantActivityMessage(owner+1, id, 3); ok {
		t.Fatal("cross-owner activity")
	}
	inUse, err := s.AssistantAttachmentsInUse([]string{id + "-attachment"})
	if err != nil || !inUse[id+"-attachment"] {
		t.Fatalf("missing attachment: %v %v", inUse, err)
	}
	sessions := s.ListAssistantSessions(owner)
	if len(sessions) != 1 || !sessions[0].ExecutionLocked() || sessions[0].Messages != nil {
		t.Fatal("metadata list changed")
	}
	for _, query := range []string{"turn-0000", "答复🏠", "skipped"} {
		hits, err := s.MatchAssistantMessages(context.Background(), sessions, query)
		if err != nil || hits[id] != (query != "skipped") {
			t.Fatalf("query=%q %v %v", query, hits, err)
		}
	}
	sessions[0].ProjectID = "wrong"
	if hits, err := s.MatchAssistantMessages(context.Background(), sessions, "答复"); err != nil || hits[id] {
		t.Fatal("stale project access")
	}
	var replies int
	err = s.analyticsSessionUsage([]string{id}, func(_ string, rows []analyticsUsageMessage) {
		for _, m := range rows {
			if m.Index == 3 && m.Usage != nil && m.Usage.InputTokens == 41 {
				replies++
			}
		}
	})
	if err != nil || replies != 1 {
		t.Fatalf("usage=%d err=%v", replies, err)
	}
	after, ok = s.AssistantSession(owner, id)
	if !ok || len(after.Messages) != 100 {
		t.Fatal("media lost messages")
	}
	after.Messages = append(after.Messages, domain.AssistantMessage{Role: "user", Content: "跟进"})
	g := domain.AssistantGeneration{ID: id + "-generation", SessionID: id, UserID: owner, Status: "running"}
	if err := s.BeginAssistantGeneration(g, after); err != nil {
		t.Fatal(err)
	}
	assertHeader(101)
	ok, err = s.AppendUnfinishedAssistantReply(owner, id, g.ID, 101, domain.AssistantMessage{Role: "assistant", Content: "部分回答"})
	if !ok || err != nil {
		t.Fatalf("partial=%v err=%v", ok, err)
	}
	assertHeader(102)
	if err := s.DB.Where("session_id = ? AND generation_id = ?", id, g.ID).Delete(&assistantGenerationRow{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Where("session_id = ? AND position = ?", id, 101).Delete(&assistantMessageRow{}).Error; err != nil {
		t.Fatal(err)
	}
	if _, ok := s.AssistantSession(owner, id); ok {
		t.Fatal("missing row treated as complete")
	}
	if _, _, ok := s.AssistantSessionRecent(owner, id, 1); ok {
		t.Fatal("missing row treated as empty")
	}
	if err := s.PutAssistantSession(owner, after); err == nil {
		t.Fatal("overwrote incomplete transcript")
	}
	assertHeader(102)
}

func TestAssistantTranscriptPrefix(t *testing.T) {
	t.Setenv("AGENTFLOW_ASSISTANT_STORAGE", "rows")
	s, item := assistantMessageFixture(t, 2, 10)
	g := domain.AssistantGeneration{ID: item.ID + "-gen", SessionID: item.ID, UserID: item.UserID, Status: "running"}
	t.Cleanup(func() { s.DB.Where("session_id = ?", item.ID).Delete(&assistantGenerationRow{}) })
	// Simulate a verified backfill whose JSON encoding differs from Go.
	data, err := json.MarshalIndent(item.Messages[1], "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if err := s.DB.Model(&assistantMessageRow{}).Where("session_id = ? AND position=1", item.ID).
		UpdateColumns(map[string]any{"payload": data, "digest": sum[:]}).Error; err != nil {
		t.Fatal(err)
	}
	stale := item
	stale.Messages = append([]domain.AssistantMessage(nil), item.Messages...)
	stale.Messages[1].Content = "wrong"
	if err := s.BeginAssistantGeneration(g, stale); err == nil {
		t.Fatal("stale history accepted")
	}
	item.Messages = append(item.Messages, domain.AssistantMessage{Role: "user", Content: "next"})
	if err := s.BeginAssistantGeneration(g, item); err != nil {
		t.Fatal(err)
	}
	if err := s.PutAssistantGenerationReply(item.UserID, g.ID, stale); err == nil {
		t.Fatal("stale reply accepted")
	}
	item.Messages = append(item.Messages, domain.AssistantMessage{Role: "assistant", Content: "reply"})
	if err := s.PutAssistantGenerationReply(item.UserID, g.ID, item); err != nil {
		t.Fatal(err)
	}
	var persisted assistantMessageRow
	if err := s.DB.Where("session_id = ? AND position=1", item.ID).Take(&persisted).Error; err != nil || !bytes.Equal(data, persisted.Payload) {
		t.Fatal("append rewrote old message bytes")
	}
	if loaded, ok := s.AssistantSession(item.UserID, item.ID); !ok || len(loaded.Messages) != 4 {
		t.Fatal("append lost messages")
	}
}

func TestAssistantTranscriptMixed(t *testing.T) {
	t.Setenv("AGENTFLOW_ASSISTANT_STORAGE", "")
	s, old := assistantMessageFixture(t, 3, 10)
	t.Setenv("AGENTFLOW_ASSISTANT_STORAGE", "rows")
	if err := s.PutAssistantSession(old.UserID, old); err != nil {
		t.Fatal(err)
	}
	var row assistantSessionRow
	if err := s.DB.Where("id = ?", old.ID).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(row.Payload, &data); err != nil || data["messages"] == nil || data["_messageRowsV2"] != nil {
		t.Fatal("existing sessions must be migrated explicitly")
	}
	branch := old
	branch.ID += "-new"
	branch.ParentSessionID = old.ID
	branch.Messages = append(branch.Messages, domain.AssistantMessage{Role: "user", Content: "新分支"})
	if err := s.CreateAssistantSessionBranch(old, branch); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteAssistantSession(old.UserID, branch.ID) })
	updated, ok := s.AssistantSession(branch.UserID, branch.ID)
	if !ok || len(updated.Messages) != 4 {
		t.Fatal("mixed branch lost transcript")
	}
	if err := s.ReplaceAssistantTurn(updated, 2, domain.AssistantMessage{Role: "user", Content: "编辑"}); err != nil {
		t.Fatal(err)
	}
	updated, ok = s.AssistantSession(branch.UserID, branch.ID)
	if !ok || len(updated.Messages) != 3 || updated.Messages[2].Content != "编辑" || updated.HistoryRevision != 1 {
		t.Fatal("edit lost transcript")
	}
	if err := s.SetAssistantSessionGeneratedTitle(old.UserID, old.ID, "标题"); err != nil {
		t.Fatal(err)
	}
	shared, err := s.EnsureRunAssistantSession(old.ID, old.ProjectID, "shared", old.UserID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteAssistantSession(shared.UserID, shared.ID) })
	shared.Messages = append(shared.Messages, domain.AssistantMessage{Role: "user", Content: "讨论"})
	if err := s.PutAssistantSession(shared.UserID, shared); err != nil {
		t.Fatal(err)
	}
	if again, ok := s.SharedAssistantSession(shared.ID); !ok || len(again.Messages) != 1 {
		t.Fatal("shared transcript lost")
	}
	if err := s.DB.Model(&assistantMessageRow{}).Where("session_id = ? AND position = 0", shared.ID).UpdateColumn("payload", []byte("{}")).Error; err != nil {
		t.Fatal(err)
	}
	if _, ok := s.SharedAssistantSession(shared.ID); ok {
		t.Fatal("corrupt shared row accepted")
	}
}

func BenchmarkAssistantTranscriptTail(b *testing.B) {
	for _, mode := range []string{"dual", "rows"} {
		b.Run(mode, func(b *testing.B) {
			b.Setenv("AGENTFLOW_ASSISTANT_STORAGE", mode)
			s, item := assistantMessageFixture(b, 1000, 4096)
			var header int64
			if err := s.DB.Table("assistant_sessions").Select("length(payload)").Where("id = ?", item.ID).Row().Scan(&header); err != nil {
				b.Fatal(err)
			}
			b.ResetTimer()
			for n := 0; n < b.N; n++ {
				if tail, total, ok := s.AssistantSessionRecent(item.UserID, item.ID, 30); !ok || len(tail.Messages) != 30 || total != 1000 {
					b.Fatal("tail")
				}
			}
			b.ReportMetric(float64(header), "header-B")
		})
	}
}
