package httpapi

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

type approverFixture struct {
	store                        *repo.Store
	api                          http.Handler
	owner, designated, bystander domain.User
}

func newApproverFixture(t *testing.T) approverFixture {
	t.Helper()
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	st := openPassTestStore(t)
	users := map[string]domain.User{}
	for _, login := range []string{"approver-owner", "approver-designated", "approver-bystander"} {
		if err := st.PutUser(domain.User{LoginName: login, ChineseName: strings.TrimPrefix(login, "approver-")}); err != nil {
			t.Fatal(err)
		}
		users[login], _ = st.UserByLoginName(login)
	}
	f := approverFixture{store: st, owner: users["approver-owner"], designated: users["approver-designated"], bystander: users["approver-bystander"]}
	project := domain.Project{ID: "approver-project", Name: "Approvers", OwnerID: f.owner.ID, Members: []domain.ProjectMember{
		{UserID: f.designated.ID, Role: domain.ProjectRoleMember},
		{UserID: f.bystander.ID, Role: domain.ProjectRoleMember},
	}}
	if err := st.PutProject(project); err != nil {
		t.Fatal(err)
	}
	e := engine.New(st, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("", "", 0, false)
	f.api = New(st, e, tracker.NewService(), "", "")
	return f
}

func (f approverFixture) waitingRun(t *testing.T, id string) domain.Run {
	t.Helper()
	now := time.Now().UTC()
	run := domain.Run{ID: id, Status: "waiting", CreatedAt: now, UpdatedAt: now,
		ExecutionContext: domain.TelemetryContext{ProjectID: "approver-project"},
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "accept", Name: "Accept", Nodes: []domain.WorkflowNode{
			{ID: "build", Name: "Build", Type: "script"},
			{ID: "gate", Name: "产品验收", Type: "approval", RejectTo: "build", Approvers: &domain.NodeApprovers{UserIDs: []int64{f.designated.ID}}},
		}, Edges: []domain.WorkflowEdge{{ID: "e1", Source: "build", Target: "gate", When: "success"}}},
		Nodes: map[string]*domain.NodeRun{
			"build": {NodeID: "build", Status: "succeeded", Attempt: 1},
			"gate":  {NodeID: "gate", Status: "waiting_approval", Attempt: 1},
		},
	}
	if err := f.store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	return run
}

func TestApprovalNodeDesignatedUsersDecide(t *testing.T) {
	f := newApproverFixture(t)
	f.waitingRun(t, "approver-run")
	path := "/api/runs/approver-run"

	detail := requestJSONAuthed[domain.Run](t, f.api, f.bystander, http.MethodGet, path, nil, http.StatusOK)
	if got := detail.Nodes["gate"].Approvers; got == nil || !got.Allows(f.designated.ID, domain.Project{}, 0) || got.Allows(f.bystander.ID, domain.Project{}, 0) {
		t.Fatalf("run detail approvers = %+v", got)
	}
	summaries := requestJSONAuthed[[]domain.Run](t, f.api, f.bystander, http.MethodGet, "/api/runs", nil, http.StatusOK)
	found := false
	for _, run := range summaries {
		if run.ID == "approver-run" {
			found = true
			if got := run.Nodes["gate"].Approvers; got == nil || !got.Allows(f.designated.ID, domain.Project{}, 0) {
				t.Fatalf("run summary approvers = %+v", got)
			}
			if len(run.WorkflowSnapshot.Nodes) != 0 {
				t.Fatal("run summaries must keep dropping the workflow graph")
			}
		}
	}
	if !found {
		t.Fatal("waiting run missing from summaries")
	}

	for _, action := range []struct {
		path string
		body map[string]any
	}{
		{path + "/approve", map[string]any{"nodeId": "gate"}},
		{path + "/reject", map[string]any{"nodeId": "gate", "targetId": "build", "reason": "no"}},
		{path + "/retry", map[string]any{"nodeId": "gate"}},
		// Declining a retry fails the node, so it is a decision like the rest.
		{path + "/decline-retry", map[string]any{"nodeId": "gate"}},
	} {
		for _, user := range []domain.User{f.bystander, f.owner} {
			resp := requestJSONAuthed[map[string]any](t, f.api, user, http.MethodPost, action.path, action.body, http.StatusForbidden)
			if msg, _ := resp["error"].(string); !strings.Contains(msg, "产品验收") || !strings.Contains(msg, "approver-designated(designated)") {
				t.Fatalf("%s by %s: %v", action.path, user.LoginName, resp)
			}
		}
	}
	if stored, _ := f.store.Run("approver-run"); stored.Nodes["gate"].Status != "waiting_approval" {
		t.Fatalf("denied decisions changed the run: %+v", stored.Nodes["gate"])
	}

	requestJSONAuthed[map[string]any](t, f.api, f.designated, http.MethodPost, path+"/decline-retry", map[string]any{"nodeId": "gate"}, http.StatusOK)
	if stored, _ := f.store.Run("approver-run"); stored.Nodes["gate"].Status != "failed" {
		t.Fatalf("designated decline not recorded: %+v", stored.Nodes["gate"])
	}

	decline := f.waitingRun(t, "approver-decline-run")
	requestJSONAuthed[map[string]any](t, f.api, f.owner, http.MethodPost, "/api/runs/approver-decline-run/decline-retry", map[string]any{"nodeId": "gate"}, http.StatusForbidden)
	requestJSONAuthed[map[string]any](t, f.api, f.designated, http.MethodPost, "/api/runs/approver-decline-run/decline-retry", map[string]any{"nodeId": "gate"}, http.StatusOK)
	if stored, _ := f.store.Run(decline.ID); stored.Nodes["gate"].Status != "failed" {
		t.Fatalf("decline-retry status = %+v", stored.Nodes["gate"])
	}

	approve := f.waitingRun(t, "approver-approve-run")
	requestJSONAuthed[map[string]any](t, f.api, f.designated, http.MethodPost, "/api/runs/approver-approve-run/approve", map[string]any{"nodeId": "gate"}, http.StatusOK)
	if stored, _ := f.store.Run(approve.ID); stored.Nodes["gate"].Status != "succeeded" {
		t.Fatalf("designated approval not recorded: %+v", stored.Nodes["gate"])
	}
}

func TestGateTraceRecordsActingUser(t *testing.T) {
	f := newApproverFixture(t)
	for action, want := range map[string]string{"approve": "gate.approved", "reject": "gate.rejected"} {
		t.Run(action, func(t *testing.T) {
			run := f.waitingRun(t, "actor-"+action)
			run.ExecutionContext.ResponsibleUserID = f.owner.ID
			if err := f.store.PutRun(run); err != nil {
				t.Fatal(err)
			}
			path := "/api/runs/" + run.ID
			body := map[string]any{"nodeId": "gate", "reason": "review", "context": "handoff"}
			requestJSONAuthed[map[string]any](t, f.api, f.designated, http.MethodPost, path+"/"+action, body, http.StatusOK)
			for _, query := range []string{"", "&expanded=true"} {
				page := requestJSONAuthed[repo.TelemetryPage](t, f.api, f.owner, http.MethodGet, path+"/telemetry?nodeId=gate"+query, nil, http.StatusOK)
				if len(page.Events) != 1 || page.Events[0].Name != want || page.Events[0].ActorUserID != f.designated.ID {
					t.Fatalf("decision trace %s = %+v, want reviewer %d", query, page.Events, f.designated.ID)
				}
			}
		})
	}
}

func TestApprovalNodeApproversPlatformAdminAndOpenNodes(t *testing.T) {
	f := newApproverFixture(t)
	if _, err := f.store.GrantPlatformAdmin(f.bystander.LoginName); err != nil {
		t.Fatal(err)
	}
	f.waitingRun(t, "approver-admin-run")
	requestJSONAuthed[map[string]any](t, f.api, f.bystander, http.MethodPost, "/api/runs/approver-admin-run/approve", map[string]any{"nodeId": "gate"}, http.StatusOK)

	run := f.waitingRun(t, "approver-open-run")
	run.WorkflowSnapshot.Nodes[1].Approvers = nil
	if err := f.store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	requestJSONAuthed[map[string]any](t, f.api, f.owner, http.MethodPost, "/api/runs/approver-open-run/approve", map[string]any{"nodeId": "gate"}, http.StatusOK)
}

func TestApprovalNodeDesignatedRolesDecide(t *testing.T) {
	f := newApproverFixture(t)
	project, _ := f.store.Project("approver-project")
	project.Members[0].Role = domain.ProjectRoleMaintainer
	if err := f.store.PutProject(project); err != nil {
		t.Fatal(err)
	}
	roleRun := func(id string) {
		run := f.waitingRun(t, id)
		run.ExecutionContext.ResponsibleUserID = f.bystander.ID
		run.WorkflowSnapshot.Nodes[1].Approvers = &domain.NodeApprovers{Roles: []string{domain.ApproverRoleMaintainer, domain.ApproverRoleResponsible}}
		if err := f.store.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	roleRun("approver-role-run")
	denied := requestJSONAuthed[map[string]any](t, f.api, f.owner, http.MethodPost, "/api/runs/approver-role-run/approve", map[string]any{"nodeId": "gate"}, http.StatusForbidden)
	if msg, _ := denied["error"].(string); !strings.Contains(msg, "项目维护者、运行负责人（approver-bystander(bystander)）") {
		t.Fatalf("role denial = %v", denied)
	}
	summaries := requestJSONAuthed[[]domain.Run](t, f.api, f.owner, http.MethodGet, "/api/runs", nil, http.StatusOK)
	for _, run := range summaries {
		if run.ID == "approver-role-run" && (run.Nodes["gate"].Approvers == nil || len(run.Nodes["gate"].Approvers.Roles) != 2) {
			t.Fatalf("run summary role approvers = %+v", run.Nodes["gate"].Approvers)
		}
	}
	requestJSONAuthed[map[string]any](t, f.api, f.designated, http.MethodPost, "/api/runs/approver-role-run/approve", map[string]any{"nodeId": "gate"}, http.StatusOK)

	roleRun("approver-responsible-run")
	requestJSONAuthed[map[string]any](t, f.api, f.bystander, http.MethodPost, "/api/runs/approver-responsible-run/approve", map[string]any{"nodeId": "gate"}, http.StatusOK)
}

func TestWorkflowSaveValidatesApprovers(t *testing.T) {
	f := newApproverFixture(t)
	workflow := func(node domain.WorkflowNode) domain.WorkflowDefinition {
		return domain.WorkflowDefinition{ID: "approver-loop", Name: "Approvers", ProjectID: "approver-project", SandboxProfileID: repo.DefaultSandboxProfileID,
			Nodes: []domain.WorkflowNode{node}}
	}
	missing := requestJSONAuthed[map[string]any](t, f.api, f.owner, http.MethodPut, "/api/workflows",
		workflow(domain.WorkflowNode{ID: "gate", Name: "研发交接", Type: "approval", Approvers: &domain.NodeApprovers{UserIDs: []int64{987654}}}), http.StatusBadRequest)
	if msg, _ := missing["error"].(string); !strings.Contains(msg, "研发交接") {
		t.Fatalf("missing approver error = %v", missing)
	}
	requestJSONAuthed[map[string]any](t, f.api, f.owner, http.MethodPut, "/api/workflows",
		workflow(domain.WorkflowNode{ID: "script", Name: "Build", Type: "script", Script: "true", Approvers: &domain.NodeApprovers{UserIDs: []int64{f.designated.ID}}}), http.StatusBadRequest)
	saved := requestJSONAuthed[domain.WorkflowDefinition](t, f.api, f.owner, http.MethodPut, "/api/workflows",
		workflow(domain.WorkflowNode{ID: "gate", Name: "研发交接", Type: "approval", Approvers: &domain.NodeApprovers{UserIDs: []int64{f.designated.ID, f.designated.ID}}}), http.StatusOK)
	if got := saved.Nodes[0].Approvers; got == nil || len(got.UserIDs) != 1 || got.UserIDs[0] != f.designated.ID {
		t.Fatalf("saved approvers = %+v", got)
	}
	requestJSONAuthed[map[string]any](t, f.api, f.owner, http.MethodPut, "/api/workflows",
		workflow(domain.WorkflowNode{ID: "gate", Name: "研发交接", Type: "approval", Approvers: &domain.NodeApprovers{Roles: []string{"viewer"}}}), http.StatusBadRequest)
	roles := workflow(domain.WorkflowNode{ID: "gate", Name: "研发交接", Type: "approval", Approvers: &domain.NodeApprovers{Roles: []string{"owner", "responsible", "owner"}}})
	roles.Revision = saved.Revision
	saved = requestJSONAuthed[domain.WorkflowDefinition](t, f.api, f.owner, http.MethodPut, "/api/workflows", roles, http.StatusOK)
	if got := saved.Nodes[0].Approvers; got == nil || len(got.Roles) != 2 || got.UserIDs != nil {
		t.Fatalf("saved role approvers = %+v", got)
	}
}
