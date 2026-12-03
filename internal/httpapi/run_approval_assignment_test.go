package httpapi

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestDesignatedRunApprovers(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	f.e.ConfigureExecution("approval-api", "test", time.Minute, false)
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	owner := domain.User{ID: 210, LoginName: "approval-owner"}
	tester := domain.User{ID: 211, LoginName: "approval-tester", ChineseName: "测试同事"}
	named := domain.User{ID: 212, LoginName: "approval-named"}
	viewer := domain.User{ID: 213, LoginName: "approval-viewer"}
	for _, user := range []domain.User{owner, tester, named, viewer} {
		if err := f.s.PutUser(user); err != nil {
			t.Fatal(err)
		}
	}
	project := domain.Project{ID: "approval-test", Name: "Review team", OwnerID: owner.ID, Members: []domain.ProjectMember{
		{UserID: tester.ID, Role: "member", Duties: []string{"testing", "custom review"}},
		{UserID: named.ID, Role: "member"},
		{UserID: viewer.ID, Role: "viewer", Duties: []string{"testing"}},
	}}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	newRun := func(id string, policy domain.ApprovalPolicy) domain.Run {
		now := time.Now().UTC()
		run := domain.Run{
			ID: id, WorkflowID: "approval-test-workflow", Status: "waiting",
			ExecutionContext: domain.TelemetryContext{ProjectID: project.ID, ResponsibleUserID: owner.ID},
			WorkflowSnapshot: domain.WorkflowDefinition{ID: "approval-test-workflow", Name: "Approval", ProjectID: project.ID, Nodes: []domain.WorkflowNode{
				{ID: "gate", Type: "approval", Approval: policy},
				{ID: "next", Type: "script", Script: "true"},
			}},
			Nodes: map[string]*domain.NodeRun{
				"gate": {NodeID: "gate", Status: "waiting_approval", Approval: policy, Attempt: 1},
				"next": {NodeID: "next", Status: "pending"},
			},
			CreatedAt: now, UpdatedAt: now,
		}
		if err := f.s.PutRun(run); err != nil {
			t.Fatal(err)
		}
		return run
	}
	dutyRun := newRun("duty-approval-run", domain.ApprovalPolicy{Duties: []string{"testing"}})
	rejectedRun := newRun("named-approval-run", domain.ApprovalPolicy{UserIDs: []int64{named.ID}})

	for _, test := range []struct {
		user domain.User
		run  string
	}{
		{owner, ""},
		{tester, dutyRun.ID},
		{named, rejectedRun.ID},
		{viewer, ""},
	} {
		pending := requestJSONAuthed[[]domain.Run](t, f.h, test.user, http.MethodGet, "/api/runs?approval=me", nil, http.StatusOK)
		if (test.run == "" && len(pending) != 0) || (test.run != "" && (len(pending) != 1 || pending[0].ID != test.run)) {
			t.Errorf("inbox for %s: %+v", test.user.LoginName, pending)
		}
	}
	for _, user := range []domain.User{owner, viewer} {
		requestJSONAuthed[map[string]any](t, f.h, user, http.MethodPost, "/api/runs/"+dutyRun.ID+"/approve",
			domain.HumanDecision{NodeID: "gate"}, http.StatusForbidden)
	}
	requestJSONAuthed[map[string]any](t, f.h, tester, http.MethodPost, "/api/runs/"+dutyRun.ID+"/approve",
		domain.HumanDecision{NodeID: "gate"}, http.StatusOK)
	accepted, ok := f.s.RunState(dutyRun.ID)
	if !ok || !slices.ContainsFunc(accepted.Events, func(event domain.RunEvent) bool {
		return event.Type == "gate.approved" && event.Approver != nil && event.Approver.UserID == tester.ID &&
			slices.Equal(event.Approver.Duties, []string{"testing", "custom review"})
	}) {
		t.Fatalf("approval decision did not record the actor and duties: %+v", accepted.Events)
	}

	rejection := domain.RejectRequest{NodeID: "gate", EndRun: true, Reason: "待修改后重新发起"}
	requestJSONAuthed[map[string]any](t, f.h, owner, http.MethodPost, "/api/runs/"+rejectedRun.ID+"/reject", rejection, http.StatusForbidden)
	requestJSONAuthed[map[string]any](t, f.h, named, http.MethodPost, "/api/runs/"+rejectedRun.ID+"/reject", rejection, http.StatusOK)
	rejected, ok := f.s.RunState(rejectedRun.ID)
	if !ok || rejected.Status != "failed" || rejected.Nodes["gate"].Status != "failed" || rejected.Nodes["next"].Status != "cancelled" {
		t.Fatalf("rejection must end the run before a downstream step starts: %+v", rejected)
	}
	if !slices.ContainsFunc(rejected.Events, func(event domain.RunEvent) bool {
		return event.Type == "gate.rejected" && event.Approver != nil && event.Approver.UserID == named.ID
	}) {
		t.Fatalf("rejection did not record the actor: %+v", rejected.Events)
	}

	// Reassigning a duty changes the current inbox for an already-waiting run.
	reassigned := newRun("approval-after-duty-change", domain.ApprovalPolicy{Duties: []string{"testing"}})
	current, _ := f.s.Project(project.ID)
	updated := current
	for i := range updated.Members {
		switch updated.Members[i].UserID {
		case tester.ID:
			updated.Members[i].Duties = []string{}
		case named.ID:
			updated.Members[i].Duties = []string{"testing"}
		}
	}
	if err := f.s.PutProject(updated); err != nil {
		t.Fatal(err)
	}
	pending := requestJSONAuthed[[]domain.Run](t, f.h, tester, http.MethodGet, "/api/runs?approval=me", nil, http.StatusOK)
	if len(pending) != 0 {
		t.Fatal("former approver still has a pending decision")
	}
	pending = requestJSONAuthed[[]domain.Run](t, f.h, named, http.MethodGet, "/api/runs?approval=me", nil, http.StatusOK)
	if len(pending) != 1 || pending[0].ID != reassigned.ID {
		t.Fatal("current approver did not receive the waiting decision")
	}
	decision := domain.HumanDecision{NodeID: "gate"}
	requestJSONAuthed[map[string]any](t, f.h, tester, http.MethodPost, "/api/runs/"+reassigned.ID+"/approve", decision, http.StatusForbidden)
	requestJSONAuthed[map[string]any](t, f.h, named, http.MethodPost, "/api/runs/"+reassigned.ID+"/approve", decision, http.StatusOK)

	analytics := f.s.Analytics(domain.AnalyticsFilter{Scope: "dashboard", ProjectID: project.ID})
	if analytics.Dashboard == nil || analytics.Dashboard.HumanDecisionsByDuty["testing"].Approvals != 2 ||
		analytics.Dashboard.HumanDecisionsByDuty["custom review"].Approvals != 1 {
		t.Fatalf("dashboard lost the duties recorded at approval time: %+v", analytics.Dashboard)
	}
}
