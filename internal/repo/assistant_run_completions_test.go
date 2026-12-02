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

func TestAssistantRunCompletionsTrackSeparateTerminalAttempts(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	const userID = 42
	session := domain.AssistantSession{ID: "personal-origin-chat", UserID: userID}
	if err := store.PutAssistantSession(userID, session); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	origin := &domain.AssistantRunOrigin{SessionID: session.ID, OwnerID: session.UserID}
	run := domain.Run{
		ID: "run-attempts", Status: "failed", CreatedAt: now, UpdatedAt: now,
		ExecutionContext: domain.TelemetryContext{AssistantOrigin: origin},
		WorkflowSnapshot: domain.WorkflowDefinition{Nodes: []domain.WorkflowNode{{ID: "report", Name: "Report"}, {ID: "verify", Name: "Verify"}}},
		Nodes: map[string]*domain.NodeRun{
			"report": {Status: "succeeded", Output: "raw runner output", GateResult: &domain.GateResult{Summary: "Report saved"}},
			"verify": {Status: "failed", Error: "technical diagnostics"},
		},
		Events: []domain.RunEvent{{ID: "attempt-failed", Type: "run.failed", Timestamp: now}},
	}
	wrongProject := run
	wrongProject.ID = "run-other-project"
	wrongProject.ExecutionContext.ProjectID = "other-project"
	child := run
	child.ID = "run-child-attempt"
	child.ExecutionContext.ParentRunID = run.ID
	for _, candidate := range []domain.Run{run, wrongProject, child} {
		if err := store.PutRun(candidate); err != nil {
			t.Fatal(err)
		}
	}
	run.Status = "cancelled"
	run.UpdatedAt = now.Add(time.Second)
	run.Events = append(run.Events,
		domain.RunEvent{ID: "attempt-restarted", Type: "run.started", Timestamp: now},
		domain.RunEvent{ID: "attempt-cancelled", Type: "run.cancelled", Timestamp: run.UpdatedAt},
	)
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	reports, err := store.AssistantRunCompletions(t.Context(), session)
	if err != nil || len(reports) != 2 || reports[0].RunID != run.ID || reports[1].RunID != run.ID ||
		reports[0].Status != "failed" || reports[1].Status != "cancelled" || reports[0].Result != "Report saved" ||
		len(reports[0].FailedNodes) != 1 || reports[0].FailedNodes[0] != "Verify" {
		t.Fatalf("failed and cancelled attempt reports = %+v, err = %v", reports, err)
	}
	if err := store.DeleteAssistantSession(userID, session.ID); err != nil {
		t.Fatal(err)
	}
	if reports, err = store.AssistantRunCompletions(t.Context(), session); err != nil || len(reports) != 0 {
		t.Fatalf("reports after deletion of the originating session = %+v, err = %v", reports, err)
	}
}
