package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestRunCompletionIsKeptForItsOriginatingConversation(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	source := domain.AssistantSession{ID: "origin-chat", ProjectID: "sample-project", UserID: 42,
		Messages: []domain.AssistantMessage{{Role: "user", Content: "Start the example LOOP"}}}
	other := domain.AssistantSession{ID: "other-chat", ProjectID: source.ProjectID, UserID: source.UserID}
	for _, session := range []domain.AssistantSession{source, other} {
		if err := store.PutAssistantSession(session.UserID, session); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	run := domain.Run{
		ID: "run-completion", Status: "succeeded", CreatedAt: now, UpdatedAt: now,
		ExecutionContext: domain.TelemetryContext{ProjectID: source.ProjectID, AssistantOrigin: &domain.AssistantRunOrigin{SessionID: source.ID, OwnerID: source.UserID}},
		WorkflowSnapshot: domain.WorkflowDefinition{Name: "Example LOOP", Nodes: []domain.WorkflowNode{{ID: "work", Name: "Work"}, {ID: "optional", Name: "Optional"}}},
		Nodes: map[string]*domain.NodeRun{
			"work":     {Status: "succeeded", Output: "Generated the example report"},
			"optional": {Status: "skipped"},
		},
		Events: []domain.RunEvent{{ID: "event-done", Type: "run.succeeded", Timestamp: now}},
	}
	for range 2 {
		if err := store.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	reports, err := store.AssistantRunCompletions(t.Context(), source)
	if err != nil || len(reports) != 1 || reports[0].RunID != run.ID || !reports[0].RunAvailable || reports[0].Completed != 1 ||
		reports[0].Skipped != 1 || reports[0].Total != 2 || reports[0].Result != "Generated the example report" {
		t.Fatalf("originating conversation reports = %+v, err = %v", reports, err)
	}
	if reports, err = store.AssistantRunCompletions(t.Context(), other); err != nil || len(reports) != 0 {
		t.Fatalf("different conversation reports = %+v, err = %v", reports, err)
	}
	stored, ok := store.AssistantSession(source.UserID, source.ID)
	if !ok || len(stored.Messages) != 1 || stored.Messages[0].Content != source.Messages[0].Content {
		t.Fatalf("stored conversation was replaced: %+v", stored.Messages)
	}
	if err := store.DeleteRun(run.ID); err != nil {
		t.Fatal(err)
	}
	if reports, err = store.AssistantRunCompletions(t.Context(), source); err != nil || len(reports) != 1 || reports[0].RunAvailable {
		t.Fatalf("historical reports after run deletion = %+v, err = %v", reports, err)
	}
}
