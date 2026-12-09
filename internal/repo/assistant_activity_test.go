package repo

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestAssistantActivityArchiveFollowsConversationHistory(t *testing.T) {
	for _, backend := range []string{"sqlite", "mysql"} {
		t.Run(backend, func(t *testing.T) {
			var store *Store
			var err error
			if backend == "mysql" {
				dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("isolated local Docker MySQL required")
				}
				store, err = Open(dsn)
			} else {
				store, err = OpenTest()
			}
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			const ownerID = 91
			id := fmt.Sprintf("trace-%d", time.Now().UnixNano())
			events := []domain.AssistantActivityEvent{{Kind: "tool", Tool: "Agent", ID: "selected"}}
			for i := range 10 {
				parent := "other"
				if i%3 == 0 {
					parent = "selected"
				}
				events = append(events, domain.AssistantActivityEvent{Kind: "thinking", Parent: parent, Text: strings.Repeat("步骤\n", 10000)})
			}
			events = append(events, domain.AssistantActivityEvent{Kind: "toolDone", ID: "selected", Outcome: "completed", Output: strings.Repeat("结果", 30000)})
			conversation := domain.AssistantSession{ID: id, Messages: []domain.AssistantMessage{
				{Role: "user", Content: "Work"}, {Role: "assistant", Content: "Done", Activity: events},
			}}
			if err := store.PutAssistantSession(ownerID, conversation); err != nil {
				t.Fatal(err)
			}
			origin, _ := store.AssistantSession(ownerID, id)
			preview, ok := store.AssistantActivityMessage(ownerID, id, 1)
			if !ok || preview.ActivityRef == "" || len(preview.Activity) >= len(events) || preview.Activity[len(preview.Activity)-1].Outcome != "completed" {
				t.Fatalf("expected a compact preview with a completed dispatch, found %d events", len(preview.Activity))
			}
			if _, ok := store.AssistantActivityMessage(ownerID+1, id, 1); ok {
				t.Fatal("another owner could resolve the trace")
			}
			read := func(sessionID, dispatch string) ([]domain.AssistantActivityEvent, int) {
				t.Helper()
				var records []domain.AssistantActivityEvent
				for cursor, pages := 0, 1; ; pages++ {
					page, err := store.AssistantActivityPage(sessionID, preview.ActivityRef, cursor, dispatch)
					if err != nil {
						t.Fatal(err)
					}
					records = append(records, page.Events...)
					if page.Next == nil {
						return records, pages
					}
					if *page.Next <= cursor {
						t.Fatalf("cursor did not advance: %d", *page.Next)
					}
					cursor = *page.Next
				}
			}
			all, pages := read(id, "")
			if !slices.Equal(all, events) || pages <= 1 {
				t.Fatalf("complete trace returned %d events in %d pages, want %d events", len(all), pages, len(events))
			}
			selected := slices.DeleteFunc(slices.Clone(events), func(event domain.AssistantActivityEvent) bool {
				return !event.BelongsToDispatch("selected")
			})
			if got, selectedPages := read(id, "selected"); !slices.Equal(got, selected) || selectedPages >= pages {
				t.Fatalf("dispatch returned %d events in %d pages, want %d events and fewer than %d pages", len(got), selectedPages, len(selected), pages)
			}
			branch := domain.AssistantSession{ID: id + "-fork", UserID: ownerID, ParentSessionID: id, Messages: origin.Messages}
			if err := store.CreateAssistantSessionBranch(origin, branch); err != nil {
				t.Fatal(err)
			}
			if err := store.DeleteAssistantSession(ownerID, id); err != nil {
				t.Fatal(err)
			}
			if got, _ := read(id, ""); len(got) != 0 {
				t.Fatal("deleted conversation left activity chunks")
			}
			if got, _ := read(branch.ID, ""); !slices.Equal(got, events) {
				t.Fatal("branch lost the source trace")
			}
			branch, _ = store.AssistantSession(ownerID, branch.ID)
			if err := store.ReplaceAssistantTurn(branch, 0, domain.AssistantMessage{Role: "user", Content: "Revised"}); err != nil {
				t.Fatal(err)
			}
			if got, _ := read(branch.ID, ""); len(got) != 0 {
				t.Fatal("replaced turn left unreachable activity chunks")
			}
		})
	}
}
