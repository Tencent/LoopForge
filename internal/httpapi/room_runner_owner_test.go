package httpapi

import (
	"net/http"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestRoomManualOwnerUsesPrivateDefault(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	f.e.ConfigureExecution("", "", 0, false)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const p = "sample"
	check(f.s.PutProject(domain.Project{ID: p, Name: p, OwnerID: f.user.ID}))
	setTestDispatchRepository(t, f.s, p)
	m := domain.Runner{ID: "personal", OwnerUserID: f.user.ID, RunnerVersion: domain.RunnerVersionConversationCLI, Status: domain.RunnerStatusOnline, OS: "darwin", NativeSandboxAvailable: true}
	check(f.s.PutRunner(m))
	check(f.s.SetProjectDefaultRunner(f.user.ID, p, m.ID))
	wf := domain.WorkflowDefinition{ID: "room-sample", Name: "Sample", ProjectID: p, Status: "published", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "gate", Name: "Gate", Type: "approval", MaxAttempts: 1}}}
	check(f.s.PutWorkflow(wf))
	room := requestJSONAuthed[domain.ChatRoomView](t, f.h, f.user, http.MethodPost, "/api/rooms", map[string]any{"projectId": p, "name": "Sample"}, http.StatusCreated)
	dispatched := requestJSONAuthed[roomIssueResult](t, f.h, f.user, http.MethodPost, "/api/rooms/"+room.ID+"/issues", map[string]any{"title": "Room", "workflowId": wf.ID}, http.StatusCreated)
	actual, ok := f.s.RunState(dispatched.Message.RunID)
	if !ok || actual.ExecutionContext.ExecutionRunnerID != m.ID || actual.ExecutionContext.PrivateRunnerOwnerID != f.user.ID {
		t.Fatalf("wrong manual target: %q %s", actual.ExecutionContext.ExecutionRunnerID, dispatched.DispatchError)
	}
}
