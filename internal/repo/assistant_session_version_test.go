package repo

import (
	"agentflow/internal/domain"
	"errors"
	"testing"
)

func TestAssistantSessionVersionCheckedUnderWriteLock(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	for _, shared := range []bool{false, true} {
		id := "ordinary"
		if shared {
			id = "shared"
		}
		if err := st.PutAssistantSession(1, domain.AssistantSession{ID: id, Shared: shared, Messages: []domain.AssistantMessage{{Role: "user", Content: "first"}}}); err != nil {
			t.Fatal(err)
		}
		old, ok := st.AssistantSession(1, id)
		if !ok {
			t.Fatal("session missing")
		}
		newer := old
		newer.Messages = append(newer.Messages, domain.AssistantMessage{Role: "user", Content: "appended"})
		if err := st.PutAssistantSession(1, newer); err != nil {
			t.Fatal(err)
		}
		if shared {
			err = st.PutSharedAssistantReceipt(1, old, old)
		} else {
			err = st.PutAssistantSessionAtVersion(1, old, &old)
		}
		if !errors.Is(err, ErrAssistantSessionVersion) {
			t.Fatalf("%s stale update: %v", id, err)
		}
	}
}

func TestAssistantContinuationVersionCheckedUnderWriteLock(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	const id = "receipt-continuation"
	s := domain.AssistantSession{ID: id, Messages: []domain.AssistantMessage{{Role: "assistant", Content: "receipt"}}}
	if err := st.PutAssistantSession(1, s); err != nil {
		t.Fatal(err)
	}
	read, _ := st.AssistantSession(1, id)
	g := domain.AssistantGeneration{ID: "continuation", SessionID: id, UserID: 1, Status: "running"}
	pending := s
	pending.Messages = append(pending.Messages, domain.AssistantMessage{Role: "user", Content: "continue"})
	// The handler has already read the session. A write with the same
	// transcript, or a delete, can still win before generation admission.
	if err := st.PutAssistantSession(1, s); err != nil {
		t.Fatal(err)
	}
	if err := st.BeginAssistantGenerationAtVersion(g, &read.UpdatedAt, pending); !errors.Is(err, ErrAssistantSessionVersion) {
		t.Fatalf("stale continuation accepted: %v", err)
	}
	read, _ = st.AssistantSession(1, id)
	if err := st.DeleteAssistantSession(1, id); err != nil {
		t.Fatal(err)
	}
	if err := st.BeginAssistantGenerationAtVersion(g, &read.UpdatedAt, pending); !errors.Is(err, ErrAssistantSessionVersion) {
		t.Fatalf("continuation of deleted session accepted: %v", err)
	}
	if _, ok := st.AssistantSession(1, id); ok {
		t.Fatal("generation recreated the session")
	}
	if _, ok := st.AssistantGeneration(1, id); ok {
		t.Fatal("generation created for a deleted session")
	}
}
