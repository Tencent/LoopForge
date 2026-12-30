package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestSpaceRerunUsesLinkedRequirement(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	f.e.ConfigureExecution("", "", 0, false)
	setTestDispatchRepository(t, f.s, "platform")
	wf := domain.WorkflowDefinition{
		ID: "space-test", Name: "验收", ProjectID: "platform", Status: "published", Version: 1, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "gate", Name: "人工验收", Type: "approval"}},
	}
	if err := f.s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	space := requestJSONAuthed[spaceView](t, f.h, f.user, http.MethodPost, "/api/spaces",
		map[string]any{"projectId": "platform", "title": "验收方案"}, http.StatusCreated)
	base := "/api/spaces/" + space.ID
	dispatch := func(rerun bool) roomIssueResult {
		body := map[string]any{"workflowId": wf.ID}
		if rerun {
			body["rerun"] = true
		}
		return requestJSONAuthed[roomIssueResult](t, f.h, f.user, http.MethodPost, base+"/sops", body, http.StatusCreated)
	}
	requestJSONAuthed[map[string]string](t, f.h, f.user, http.MethodPost, base+"/sops",
		map[string]any{"workflowId": wf.ID, "rerun": true}, http.StatusBadRequest)
	if saved, _ := f.s.Space(space.ID); saved.IssueID != "" || len(f.s.Tasks()) != 0 {
		t.Fatal("a rerun without a linked issue must not create one")
	}
	first := dispatch(false)
	if first.Task == nil || first.Task.DispatchMode != "primary" {
		t.Fatalf("first dispatch: %s", first.DispatchError)
	}
	issue := first.Issue
	issue.Description = "改为评审验收报告"
	requestJSONAuthed[domain.Issue](t, f.h, f.user, http.MethodPut, "/api/issues", issue, http.StatusOK)
	if duplicate := dispatch(false); duplicate.Task != nil || duplicate.DispatchError == "" {
		t.Fatal("implicit repeat must not create a second run")
	}
	again := dispatch(true)
	if again.Task == nil || again.Task.DispatchMode != "rerun" || again.Task.RunID == first.Task.RunID || again.Task.IssueID != issue.ID {
		t.Fatalf("explicit rerun failed: %s", again.DispatchError)
	}
	run, ok := f.s.RunState(again.Task.RunID)
	if !ok || !strings.Contains(run.Input, issue.Description) || again.Message.RunID != run.ID {
		t.Fatalf("rerun did not freeze the edited requirement or link its dispatch card")
	}
}
