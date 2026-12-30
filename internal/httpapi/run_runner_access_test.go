package httpapi

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
)

func TestRunnerControlAndWorkspaceRequireCurrentGrant(t *testing.T) {
	f := newApproverFixture(t)
	s := f.store
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	run := f.waitingRun(t, "actor")
	owner, member, writer := f.owner, f.designated, f.bystander
	p := run.ExecutionContext.ProjectID
	m := domain.Runner{ID: "personal", OwnerUserID: owner.ID, RunnerVersion: domain.RunnerVersionConversationCLI, Status: domain.RunnerStatusOnline, Runtimes: []domain.RunnerRuntime{{Provider: "terminal", Status: "online"}}}
	check(s.PutRunner(m))
	run.ExecutionContext.ExecutionRunnerID = m.ID
	run.ExecutionContext.ExecutionMode = domain.ExecutionModeRunner
	run.ExecutionContext.ResponsibleUserID = owner.ID
	run.ExecutionContext.PrivateRunnerOwnerID = owner.ID
	check(s.PutRun(run))
	e := engine.New(s, nil)
	e.ConfigureExecution("", "", 0, false)
	h := &runsHandlers{deps: &deps{repo: s, engine: e}}
	probe := func(u domain.User, want bool, actions int) {
		t.Helper()
		ctx, _ := workbenchContext(u, http.MethodGet, "/", bytes.NewBuffer(nil))
		_, status, _ := h.workspaceEditAccess(ctx.Request, run)
		if (status == 0) != want || (status != 0 && status != 403) {
			t.Fatalf("workspace user %d: status=%d", u.ID, status)
		}
		if got := h.runControlPayload(ctx, run)["allowedActions"].([]string); len(got) != actions {
			t.Fatalf("user %d: actions=%v", u.ID, got)
		}
		if h.allowRunnerControl(ctx, run) != want {
			t.Fatalf("control user %d", u.ID)
		}
	}
	probe(owner, true, 0)
	probe(member, false, 0)
	_, err := s.GrantPlatformAdmin(writer.LoginName)
	check(err)
	probe(writer, false, 0)
	check(s.SetRunnerSharedProjects(m.ID, owner.ID, []string{p}))
	probe(member, false, 0) // later sharing does not open a private run
	run.ExecutionContext.PrivateRunnerOwnerID = 0
	run.ExecutionContext.ResponsibleUserID = member.ID
	check(s.PutRun(run))
	probe(member, true, 2)
	check(s.SetRunnerSharedProjects(m.ID, owner.ID, nil))
	probe(member, false, 0)
	req := cvBHTTPFixture{h: f.api, s: s, user: member}
	for _, action := range []string{"retry", "approve", "reject", "pass", "refresh-sop", "resume", "workspace/takeover", "workspace/restore", "workspace/file", "workspace/terminal"} {
		method := http.MethodPost
		if action == "workspace/file" {
			method = http.MethodPut
		}
		res := cvBRequest(t, req, method, "/api/runs/"+run.ID+"/"+action, map[string]any{"nodeId": "gate", "operation": "open"}, true)
		if res.Code != 403 {
			t.Fatalf("%s: %d %s", action, res.Code, res.Body)
		}
	}
	if current, _ := s.RunState(run.ID); current.Nodes["gate"].Status != "waiting_approval" {
		t.Fatal("denied control changed the gate")
	}
}

func TestRunnerPreflightBlocksIncompatibleApprover(t *testing.T) {
	f := newApproverFixture(t)
	run := f.waitingRun(t, "gate-config")
	e := engine.New(f.store, nil)
	e.ConfigureExecution("", "", 0, false)
	m := domain.Runner{ID: "private", OwnerUserID: f.owner.ID, Status: "online", RunnerVersion: domain.RunnerVersionConversationCLI, OS: "darwin", NativeSandboxAvailable: true}
	if err := f.store.PutRunner(m); err != nil {
		t.Fatal(err)
	}
	wf := run.WorkflowSnapshot
	wf.ProjectID = run.ExecutionContext.ProjectID
	wf.Nodes = wf.Nodes[1:]
	wf.Nodes[0].RejectTo = ""
	wf.Edges = nil
	wf.SandboxProfileID = "test-native"
	ec := domain.TelemetryContext{ProjectID: wf.ProjectID, ResponsibleUserID: f.owner.ID, ExecutionRunnerID: m.ID, ExecutionMode: domain.ExecutionModeRunner, ExecutionPinned: true, PrivateRunnerOwnerID: f.owner.ID}
	if _, err := e.PreflightSOPDefinition(context.Background(), wf, nil, ec); err == nil || !bytes.Contains([]byte(err.Error()), []byte("审批人")) {
		t.Fatalf("incompatible gate: %v", err)
	}
	wf.Nodes[0].Approvers = &domain.NodeApprovers{Roles: []string{domain.ApproverRoleResponsible}}
	if _, err := e.PreflightSOPDefinition(context.Background(), wf, nil, ec); err != nil {
		t.Fatal(err)
	}
}
