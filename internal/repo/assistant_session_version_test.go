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
