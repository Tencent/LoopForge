package httpapi

import (
	"net/http"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestRunnerDispatchDenialLeavesIssueUntouched(t *testing.T) {
	f := newApproverFixture(t)
	s := f.store
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const p = "approver-project"
	setTestDispatchRepository(t, s, p)
	m := domain.Runner{ID: "personal", OwnerUserID: f.owner.ID, RunnerVersion: domain.RunnerVersionConversationCLI, Status: domain.RunnerStatusOnline}
	check(s.PutRunner(m))
	check(s.SetRunnerSharing(m.ID, f.owner.ID, nil, map[string][]int64{p: {f.designated.ID}}))
	check(s.SetProjectDefaultRunner(f.designated.ID, p, m.ID))
	wf := domain.WorkflowDefinition{ID: "sample-loop", Name: "Sample", ProjectID: p, SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "gate", Name: "Gate", Type: "approval"}}}
	check(s.PutWorkflow(wf))
	item := domain.Issue{ID: "review-issue", ProjectID: p, Title: "Sample", Status: "todo", WorkflowID: wf.ID, AssigneeUserID: f.designated.ID, SOPBindings: []domain.IssueSOPBinding{{ID: "step", WorkflowID: wf.ID, AssigneeUserID: f.designated.ID}}}
	check(s.PutIssue(item))
	actor := cvBHTTPFixture{h: f.api, s: s, user: f.bystander}
	res := cvBRequest(t, actor, http.MethodPost, "/api/issues/"+item.ID+"/dispatch", map[string]any{}, true)
	after, _ := s.Issue(item.ID)
	if res.Code != 403 || after.Status != item.Status || after.LatestTaskID != "" || s.IssueHasTaskForWorkflow(item.ID, wf.ID) {
		t.Fatalf("rejected dispatch changed issue: %d %s %s", res.Code, after.Status, after.LatestTaskID)
	}
	run := f.waitingRun(t, "retry")
	run.Status = "failed"
	run.Nodes["build"].Status = "failed"
	run.Nodes["gate"].Status = "pending"
	run.ExecutionContext.ExecutionRunnerID = m.ID
	run.ExecutionContext.ExecutionMode = domain.ExecutionModeRunner
	run.ExecutionContext.ResponsibleUserID = f.designated.ID
	check(s.PutRun(run))
	res = cvBRequest(t, actor, http.MethodPost, "/api/runs/"+run.ID+"/retry", map[string]any{"nodeId": "build"}, true)
	current, _ := s.RunState(run.ID)
	if res.Code != 403 || current.Status != "failed" {
		t.Fatalf("ungranted retry: %d, status=%s", res.Code, current.Status)
	}
}
