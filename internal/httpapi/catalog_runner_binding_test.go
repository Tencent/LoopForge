package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestCatalogRunnerBindingsRequireProjectSharing(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "runner-bindings", Name: "Runner bindings", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	machine := domain.Runner{ID: "catalog-binding-machine", OwnerUserID: f.user.ID}
	if err := f.s.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	role := domain.AgentDefinition{ID: "runner-binding-role", Name: "Build role", ProjectID: project.ID, ExecutionRunnerID: machine.ID}
	workflow := domain.WorkflowDefinition{
		ID: "runner-binding-workflow", Name: "Runner workflow", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "build", Name: "Build", Type: "script", Script: "true", ExecutionRunnerID: machine.ID}},
	}
	put := func(path string, body any, status int) []byte {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPut, path, body, true)
		if rec.Code != status {
			t.Fatalf("PUT %s = %d, want %d: %s", path, rec.Code, status, rec.Body)
		}
		return rec.Body.Bytes()
	}
	put("/api/agents", role, http.StatusForbidden)
	put("/api/workflows", workflow, http.StatusForbidden)
	if err := f.s.SetRunnerSharedProjects(machine.ID, f.user.ID, []string{project.ID}); err != nil {
		t.Fatal(err)
	}
	var savedRole domain.AgentDefinition
	if err := json.Unmarshal(put("/api/agents", role, http.StatusOK), &savedRole); err != nil || savedRole.ExecutionRunnerID != machine.ID {
		t.Fatalf("saved role = %+v, error = %v", savedRole, err)
	}
	var savedWorkflow domain.WorkflowDefinition
	if err := json.Unmarshal(put("/api/workflows", workflow, http.StatusOK), &savedWorkflow); err != nil || len(savedWorkflow.Nodes) != 1 || savedWorkflow.Nodes[0].ExecutionRunnerID != machine.ID {
		t.Fatalf("saved workflow = %+v, error = %v", savedWorkflow, err)
	}
	workflow.Nodes[0].Type = "approval"
	put("/api/workflows", workflow, http.StatusBadRequest)
}

func TestWorkflowApproversMustBeWritableProjectMembers(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	reviewer := domain.User{ID: 240, LoginName: "approver-member"}
	watcher := domain.User{ID: 241, LoginName: "approver-viewer"}
	for _, user := range []domain.User{reviewer, watcher} {
		if err := f.s.PutUser(user); err != nil {
			t.Fatal(err)
		}
	}
	project := domain.Project{ID: "approver-check", Name: "Approvers", OwnerID: f.user.ID, Members: []domain.ProjectMember{
		{UserID: reviewer.ID, Role: "member"}, {UserID: watcher.ID, Role: "viewer"},
	}}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	workflow := func(userIDs ...int64) domain.WorkflowDefinition {
		return domain.WorkflowDefinition{
			ID: "approver-check-workflow", Name: "Approvers", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
			Nodes: []domain.WorkflowNode{{ID: "gate", Name: "Release gate", Type: "approval", Approval: domain.ApprovalPolicy{UserIDs: userIDs}}},
		}
	}
	for _, tc := range []struct {
		name    string
		userIDs []int64
		want    int
	}{
		{"viewer", []int64{watcher.ID}, http.StatusBadRequest},
		{"outsider", []int64{999}, http.StatusBadRequest},
		{"owner and member", []int64{f.user.ID, reviewer.ID}, http.StatusOK},
	} {
		if rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", workflow(tc.userIDs...), true); rec.Code != tc.want {
			t.Errorf("%s: PUT = %d, want %d: %s", tc.name, rec.Code, tc.want, rec.Body)
		}
	}
}
