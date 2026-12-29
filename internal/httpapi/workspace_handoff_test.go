package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"agentflow/internal/application"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestWorkspaceHandoffAccessAndConfirmation(t *testing.T) {
	f, r := discussionFixture(t)
	r.ExecutionContext.ExecutionMode = domain.ExecutionModeCloud
	r.WorkflowSnapshot.SandboxSnapshot = &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{ID: "native", Driver: "native"}}
	if err := f.store.PutRun(r); err != nil {
		t.Fatal(err)
	}
	e := engine.New(f.store, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("", "", 0, false)
	f.api = New(f.store, e, tracker.NewService(), "", "")
	root := e.RunWorkspace(r.ID)
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "draft"), []byte("initial"), 0600); err != nil {
		t.Fatal(err)
	}
	base := "/api/runs/" + r.ID
	type control struct {
		Revision          int
		WorkspaceHandoff  engine.WorkspaceHandoff
		WorkspaceTakeover *domain.WorkspaceTakeover
		AllowedActions    []string
	}
	get := func(u domain.User) control {
		return requestJSONAuthed[control](t, f.api, u, http.MethodGet, base+"/control", nil, 200)
	}
	post := func(u domain.User, rev int, action string, confirm bool, status int) {
		requestJSONAuthed[map[string]any](t, f.api, u, http.MethodPost, base+"/workspace/handoff", map[string]any{"action": action, "revision": rev, "confirm": confirm}, status)
	}
	// Even the designated approver cannot reserve a platform host without
	// native path permission; the API never exposes the path via MCP.
	c := get(f.designated)
	if len(c.WorkspaceHandoff.Actions) > 0 {
		t.Fatal("machine path permission skipped")
	}
	post(f.designated, c.Revision, "claim", true, 403)
	post(f.bystander, c.Revision, "claim", true, 403)
	if err := f.store.SetUserPlatformRole(f.designated.ID, domain.PlatformRoleAdmin); err != nil {
		t.Fatal(err)
	}
	c = get(f.designated)
	if !slices.Equal(c.WorkspaceHandoff.Actions, []string{"claim"}) {
		t.Fatalf("%+v", c)
	}
	post(f.designated, c.Revision, "claim", false, 400)
	post(f.designated, c.Revision, "claim", true, 200)
	post(f.designated, c.Revision, "claim", true, 409)
	held := get(f.designated)
	if !slices.Equal(held.AllowedActions, []string{"runs_workspace_handoff"}) || held.WorkspaceTakeover.OwnerID != f.designated.ID || !slices.Contains(held.WorkspaceHandoff.Actions, "review") {
		t.Fatalf("%+v", held)
	}
	if len(get(f.bystander).AllowedActions) != 0 {
		t.Fatal("other user can control a claimed run")
	}
	for _, op := range []string{"approve", "reject", "retry", "pause", "resume", "pass", "refresh-sop", "decline-retry"} {
		requestJSONAuthed[map[string]any](t, f.api, f.designated, "POST", base+"/"+op, map[string]any{"nodeId": "gate"}, 409)
	}
	requestJSONAuthed[map[string]any](t, f.api, f.designated, "POST", base+"/workspace/release", nil, 200)
	post(f.designated, held.Revision, "develop", true, 400)
	post(f.designated, held.Revision, "review", true, 200)
	final, _ := f.store.RunState(r.ID)
	if final.WorkspaceTakeover != nil || !final.Nodes["review"].ApprovalReviewOnly || final.Nodes["gate"].Status != "pending" {
		t.Fatalf("bad replay: %+v", final.Nodes)
	}
}

func TestWorkspaceHandoffMCPManifest(t *testing.T) {
	var found int
	for _, op := range application.PublicOperations() {
		switch op.Name {
		case "runs_control_get":
			if !op.ReadOnly {
				t.Fatal("read became write")
			}
			found++
		case "runs_workspace_handoff":
			if op.ReadOnly || op.Method != "POST" || op.Path != "/api/runs/{id}/workspace/handoff" || !assistantRiskyToolName(op.Name) || !assistantDeferredSOPTool(op.Name) {
				t.Fatalf("%+v", op)
			}
			found++
		}
	}
	if found != 2 {
		t.Fatalf("missing operations: %d", found)
	}
}

func TestWorkspaceHandoffCancelRequiresOwnerAndSecondConfirmation(t *testing.T) {
	f, r := discussionFixture(t)
	r.ExecutionContext.ExecutionMode = domain.ExecutionModeCloud
	r.WorkflowSnapshot.SandboxSnapshot = &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{ID: "native", Driver: "native"}}
	if err := f.store.PutRun(r); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SetUserPlatformRole(f.designated.ID, domain.PlatformRoleAdmin); err != nil {
		t.Fatal(err)
	}
	e := engine.New(f.store, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("", "", 0, false)
	f.api = New(f.store, e, tracker.NewService(), "", "")
	root := e.RunWorkspace(r.ID)
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("content"), 0600); err != nil {
		t.Fatal(err)
	}
	r, _ = f.store.RunState(r.ID)
	path := "/api/runs/" + r.ID + "/workspace/handoff"
	requestJSONAuthed[map[string]any](t, f.api, f.designated, "POST", path, map[string]any{"action": "claim", "revision": r.Revision, "confirm": true}, 200)
	r, _ = f.store.RunState(r.ID)
	if err := os.Rename(root, root+"-missing"); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"action": "cancel", "revision": r.Revision, "confirm": true}
	requestJSONAuthed[map[string]any](t, f.api, f.designated, "POST", path, body, 400)
	body["confirmCancel"] = true
	requestJSONAuthed[map[string]any](t, f.api, f.bystander, "POST", path, body, 403)
	requestJSONAuthed[map[string]any](t, f.api, f.designated, "POST", path, body, 200)
	requestJSONAuthed[map[string]any](t, f.api, f.designated, "POST", path, body, 409)
	got, _ := f.store.RunState(r.ID)
	if got.Status != "cancelled" || got.Nodes["deliver"].Attempt != 0 || got.WorkspaceTakeover != nil {
		t.Fatal("not safely stopped")
	}
}
