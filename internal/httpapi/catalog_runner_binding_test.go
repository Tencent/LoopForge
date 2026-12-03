package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestCatalogRunnerBindingsRequireProjectSharing(t *testing.T) {
	enableRunnerBindings(t)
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

func TestCrossProjectSharedWorkflowApprovers(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	f.e.ConfigureExecution("approval-api", "test", time.Minute, false)
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	ownerA := domain.User{ID: 250, LoginName: "project-a-owner"}
	bob := domain.User{ID: 251, LoginName: "project-a-bob"}
	alice := domain.User{ID: 252, LoginName: "project-b-alice"}
	daveViewer := domain.User{ID: 253, LoginName: "project-b-viewer"}
	carol := domain.User{ID: 254, LoginName: "project-b-carol"}
	for _, user := range []domain.User{ownerA, bob, alice, daveViewer, carol} {
		if err := f.s.PutUser(user); err != nil {
			t.Fatal(err)
		}
	}
	projectA := domain.Project{ID: "proj-a", Name: "Project A", OwnerID: ownerA.ID, Members: []domain.ProjectMember{{UserID: bob.ID, Role: "member"}}}
	// Project B initially has only a viewer with the "testing" duty, which cannot approve.
	projectB := domain.Project{ID: "proj-b", Name: "Project B", OwnerID: alice.ID, Members: []domain.ProjectMember{
		{UserID: daveViewer.ID, Role: "viewer", Duties: []string{"testing"}},
		{UserID: carol.ID, Role: "member"},
	}}
	for _, project := range []domain.Project{projectA, projectB} {
		if err := f.s.PutProject(project); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.s.PutSandbox(domain.SandboxProfile{ID: "shared-native", Name: "Shared Native", Driver: "native", Shared: true}); err != nil {
		t.Fatal(err)
	}
	sharedWF := domain.WorkflowDefinition{
		ID: "shared-approval-wf", Name: "Shared Approval", ProjectID: projectA.ID, Shared: true,
		SandboxProfileID: "shared-native",
		Nodes: []domain.WorkflowNode{{
			ID: "gate", Name: "人工审批", Type: "approval",
			Approval: domain.ApprovalPolicy{UserIDs: []int64{bob.ID}, Duties: []string{"testing"}},
		}},
	}
	saved := requestJSONAuthed[domain.WorkflowDefinition](t, f.h, ownerA, http.MethodPut, "/api/workflows", sharedWF, http.StatusOK)
	requestJSONAuthed[domain.WorkflowDefinition](t, f.h, ownerA, http.MethodPost, "/api/workflows/"+saved.ID+"/publish", map[string]any{}, http.StatusOK)

	// Cross-project clone strips source-project designated member IDs while keeping portable duties.
	copiedB := requestJSONAuthed[domain.WorkflowDefinition](t, f.h, alice, http.MethodPost, "/api/workflows/"+saved.ID+"/clone", map[string]any{
		"id": "proj-b-copy", "name": "Copy in B", "projectId": projectB.ID,
	}, http.StatusCreated)
	if len(copiedB.Nodes) != 1 || len(copiedB.Nodes[0].Approval.UserIDs) != 0 || !slices.Equal(copiedB.Nodes[0].Approval.Duties, []string{"testing"}) {
		t.Fatalf("cross-project clone should clear UserIDs and keep Duties: %+v", copiedB.Nodes)
	}
	// Copy in B can be saved and published while keeping its duty requirement.
	requestJSONAuthed[domain.WorkflowDefinition](t, f.h, alice, http.MethodPut, "/api/workflows", copiedB, http.StatusOK)
	requestJSONAuthed[domain.WorkflowDefinition](t, f.h, alice, http.MethodPost, "/api/workflows/"+copiedB.ID+"/publish", map[string]any{}, http.StatusOK)

	// Preflight and start of the duty-only copy in B are blocked until a writable member holds the duty.
	preflightCopyB := requestJSONAuthed[map[string]any](t, f.h, alice, http.MethodPost, "/api/runs/preflight", map[string]any{
		"workflowId": copiedB.ID, "projectId": projectB.ID,
	}, http.StatusOK)
	if blocker, _ := preflightCopyB["blocker"].(string); !strings.Contains(blocker, "testing") {
		t.Fatalf("duty-only preflight blocker = %q, want missing duty error", blocker)
	}
	dutyErr := requestJSONAuthed[map[string]string](t, f.h, alice, http.MethodPost, "/api/runs", map[string]any{
		"workflowId": copiedB.ID, "projectId": projectB.ID,
	}, http.StatusBadRequest)
	if !strings.Contains(dutyErr["error"], "testing") {
		t.Fatalf("duty-only start error = %q, want missing duty error", dutyErr["error"])
	}

	// Assigning the "testing" duty to a writable member in B unblocks both preflight and start.
	currentB, _ := f.s.Project(projectB.ID)
	for i := range currentB.Members {
		if currentB.Members[i].UserID == carol.ID {
			currentB.Members[i].Duties = []string{"testing"}
		}
	}
	if err := f.s.PutProject(currentB); err != nil {
		t.Fatal(err)
	}
	preflightCopyBOK := requestJSONAuthed[map[string]any](t, f.h, alice, http.MethodPost, "/api/runs/preflight", map[string]any{
		"workflowId": copiedB.ID, "projectId": projectB.ID,
	}, http.StatusOK)
	if blocker, _ := preflightCopyBOK["blocker"].(string); blocker != "" {
		t.Fatalf("preflight after assigning duty should succeed, got blocker = %q", blocker)
	}
	runCopyB := requestJSONAuthed[domain.Run](t, f.h, alice, http.MethodPost, "/api/runs", map[string]any{
		"workflowId": copiedB.ID, "projectId": projectB.ID,
	}, http.StatusCreated)
	if runCopyB.ID == "" {
		t.Fatal("expected run of copied workflow in project B to start after assigning duty")
	}

	// Same-project clone keeps designated approvers.
	copiedA := requestJSONAuthed[domain.WorkflowDefinition](t, f.h, ownerA, http.MethodPost, "/api/workflows/"+saved.ID+"/clone", map[string]any{
		"id": "proj-a-copy", "name": "Copy in A", "projectId": projectA.ID,
	}, http.StatusCreated)
	if len(copiedA.Nodes) != 1 || !slices.Equal(copiedA.Nodes[0].Approval.UserIDs, []int64{bob.ID}) {
		t.Fatalf("same-project clone should keep UserIDs: %+v", copiedA.Nodes)
	}

	// Running A's shared LOOP directly from B is blocked in both preflight and start.
	preflightB := requestJSONAuthed[map[string]any](t, f.h, alice, http.MethodPost, "/api/runs/preflight", map[string]any{
		"workflowId": saved.ID, "projectId": projectB.ID,
	}, http.StatusOK)
	if blocker, _ := preflightB["blocker"].(string); !strings.Contains(blocker, "审批人") {
		t.Fatalf("cross-project preflight blocker = %q, want approver error", blocker)
	}
	errResp := requestJSONAuthed[map[string]string](t, f.h, alice, http.MethodPost, "/api/runs", map[string]any{
		"workflowId": saved.ID, "projectId": projectB.ID,
	}, http.StatusBadRequest)
	if !strings.Contains(errResp["error"], "审批人") {
		t.Fatalf("cross-project start error = %q, want approver error", errResp["error"])
	}

	// Running A's shared LOOP inside A succeeds because Bob is a writable member of A.
	runA := requestJSONAuthed[domain.Run](t, f.h, ownerA, http.MethodPost, "/api/runs", map[string]any{
		"workflowId": saved.ID, "projectId": projectA.ID,
	}, http.StatusCreated)
	if runA.ID == "" {
		t.Fatal("expected run in project A to start")
	}

	// Removing Bob from Project A blocks publishing, restoring, and starting with Bob still designated.
	currentA, _ := f.s.Project(projectA.ID)
	currentA.Members = []domain.ProjectMember{}
	if err := f.s.PutProject(currentA); err != nil {
		t.Fatal(err)
	}
	requestJSONAuthed[map[string]string](t, f.h, ownerA, http.MethodPost, "/api/workflows/"+saved.ID+"/publish", map[string]any{}, http.StatusBadRequest)
	requestJSONAuthed[map[string]string](t, f.h, ownerA, http.MethodPost, "/api/runs", map[string]any{
		"workflowId": saved.ID, "projectId": projectA.ID,
	}, http.StatusBadRequest)
	revs := requestJSONAuthed[[]struct {
		ID string `json:"id"`
	}](t, f.h, ownerA, http.MethodGet, "/api/workflows/"+saved.ID+"/revisions", nil, http.StatusOK)
	if len(revs) == 0 {
		t.Fatal("expected workflow revision to exist")
	}
	requestJSONAuthed[map[string]string](t, f.h, ownerA, http.MethodPost, "/api/workflows/"+saved.ID+"/revisions/"+revs[0].ID+"/restore", map[string]any{}, http.StatusBadRequest)
}
