package repo

import (
	"agentflow/internal/domain"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

func TestMySQLPrivateTranscriptCompareAndSwapAcrossConnections(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("local isolated MySQL required")
	}
	first, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(first.Close)
	second, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(second.Close)
	const owner = int64(82)
	id := fmt.Sprintf("private-cas-%d", time.Now().UnixNano())
	t.Cleanup(func() { first.DB.Where("id = ?", id).Delete(&assistantSessionRow{}) })
	var original domain.AssistantSession
	for _, action := range []string{"create", "append"} {
		start := make(chan struct{})
		results := make(chan error, 2)
		for i, store := range []*Store{first, second} {
			go func() {
				next := original
				next.ID = id
				next.Messages = append(append([]domain.AssistantMessage{}, original.Messages...), domain.AssistantMessage{
					Role: "user", Content: fmt.Sprintf("%s from tab %d", action, i),
				})
				<-start
				results <- store.PutAssistantSessionIfUnchanged(owner, next, original)
			}()
		}
		close(start)
		a, b := <-results, <-results
		if !((a == nil && errors.Is(b, ErrAssistantTranscriptChanged)) || (b == nil && errors.Is(a, ErrAssistantTranscriptChanged))) {
			t.Fatalf("%s returned %v and %v", action, a, b)
		}
		stored, ok := first.AssistantSession(owner, id)
		if !ok || len(stored.Messages) != len(original.Messages)+1 {
			t.Fatalf("%s stored messages: %+v", action, stored.Messages)
		}
		original = stored
	}
}

func TestMySQLSharedConversationSerialClaimAndReceiptCAS(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("local isolated MySQL required")
	}
	a, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	runID := fmt.Sprintf("shared-mysql-%s", t.Name())
	session, err := a.EnsureRunAssistantSession(runID, "mysql-project", "共享测试", 91)
	if err != nil {
		t.Fatal(err)
	}
	defer a.DB.Where("session_id = ?", session.ID).Delete(&assistantGenerationRow{})
	defer a.DB.Where("id = ?", session.ID).Delete(&assistantSessionRow{})
	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for i, store := range []*Store{a, b} {
		wait.Add(1)
		go func(i int, s *Store) {
			defer wait.Done()
			<-start
			pending := session
			pending.Messages = []domain.AssistantMessage{{Role: "user", Content: fmt.Sprintf("成员 %d", i), AuthorID: int64(i + 1)}}
			results <- s.BeginAssistantGeneration(domain.AssistantGeneration{ID: fmt.Sprintf("job-%d", i), SessionID: session.ID, UserID: session.UserID, ActorID: int64(i + 1), Status: "running"}, pending)
		}(i, store)
	}
	close(start)
	wait.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("shared claim winners %d", wins)
	}
	g, _ := a.AssistantGeneration(session.UserID, session.ID)
	g.Status = "completed"
	if err := a.CheckpointAssistantGeneration(g); err != nil {
		t.Fatal(err)
	}
	old, _ := a.AssistantSession(session.UserID, session.ID)
	one := old
	one.Messages = append(append([]domain.AssistantMessage{}, old.Messages...), domain.AssistantMessage{Role: "user", Content: "已通过 MCP 执行 test"})
	if err := a.PutSharedAssistantReceipt(session.UserID, one, old); err != nil {
		t.Fatal(err)
	}
	if err := b.PutSharedAssistantReceipt(session.UserID, old, old); err == nil {
		t.Fatal("stale receipt overwrote newer transcript")
	}
	saved, _ := b.AssistantSession(session.UserID, session.ID)
	if len(saved.Messages) != 2 || !saved.Shared {
		t.Fatal("shared transcript lost")
	}
}
