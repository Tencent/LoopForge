package engine

import (
	"context"
	"slices"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// A terminal run can still have a scheduler releasing its lease or a preview
// publisher writing files. Register after the store and workspace cleanups so
// both remain available until all engine work has stopped, even on Fatal.
func newWorkflowTestEngine(t *testing.T, store *repo.Store, manager *runtime.Manager) *Engine {
	t.Helper()
	e := New(store, manager)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := e.Drain(ctx); err != nil {
			t.Errorf("drain workflow engine before removing workspace: %v", err)
		}
	})
	return e
}

func TestAutomaticSOPSandboxRunsSelectedToolchain(t *testing.T) {
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	e, store := retryEngine(t)
	profile := domain.SandboxProfile{
		ID: "project-toolchain", Name: "Project toolchain", ProjectID: "platform", Driver: domain.SandboxDriverNative,
		Environment: map[string]string{"SOP_TOOLCHAIN_TEST": "selected"},
	}
	if err := store.PutSandbox(profile); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "run-with-selected-tools", Name: "Run with selected tools", ProjectID: "platform", AutoSelectSandbox: true,
		Nodes: []domain.WorkflowNode{{ID: "verify", Name: "Verify", Type: "script", Script: `test "$SOP_TOOLCHAIN_TEST" = selected`}}}
	if err := store.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e.SelectSOPSandbox = func(context.Context, SOPSandboxSelection) string { return profile.ID }
	run, err := e.Start(wf.ID, "Verify project toolchain")
	if err != nil {
		t.Fatal(err)
	}
	finished := waitRun(t, store, run.ID, 8*time.Second, func(r domain.Run) bool { return domain.TerminalRunStatus(r.Status) })
	if finished.Status != "succeeded" || finished.WorkflowSnapshot.SandboxProfileID != profile.ID {
		t.Fatalf("run state=%s, chosen profile=%s, node=%+v", finished.Status, finished.WorkflowSnapshot.SandboxProfileID, finished.Nodes["verify"])
	}
}

func TestAutomaticSOPSandboxUsesCompatibleCloudRunner(t *testing.T) {
	e, store := retryEngine(t)
	const label = "pool=sop"
	e.ConfigureCloudRunnerPool(CloudRunnerPool{Label: label, Projects: []string{"platform"}, Required: true})
	docker := domain.Runner{ID: "docker", OS: "linux", Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionGitSSH, Labels: []string{label}}
	native := docker
	native.ID, native.NativeSandboxAvailable = "native", true
	old := native
	old.ID, old.RunnerVersion = "old-native", domain.RunnerVersionIntegrate
	for _, runner := range []domain.Runner{docker, native, old} {
		if err := store.PutRunner(runner); err != nil {
			t.Fatal(err)
		}
	}
	const privilegedID = "privileged-docker"
	if err := store.PutSandbox(domain.SandboxProfile{
		ID: privilegedID, Name: "Privileged Docker", ProjectID: "platform", Driver: domain.SandboxDriverDocker,
		Privileged: true, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine"},
	}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ProjectID: "platform", AutoSelectSandbox: true}
	repositories := []domain.RepositoryContext{{Provider: domain.RepositoryProviderSSH}}
	for _, tc := range []struct {
		name, initialRunner, wantSandbox, wantRunner string
		pinned, nativeGoesOffline                    bool
	}{
		{name: "unbound", wantSandbox: repo.TestNativeSandboxID, wantRunner: native.ID},
		{name: "assigned docker runner", initialRunner: docker.ID, wantSandbox: repo.TestNativeSandboxID, wantRunner: native.ID},
		{name: "pinned", initialRunner: docker.ID, pinned: true, wantSandbox: repo.DefaultSandboxProfileID, wantRunner: docker.ID},
		{name: "native runner disappears during selection", initialRunner: docker.ID, nativeGoesOffline: true, wantSandbox: repo.DefaultSandboxProfileID, wantRunner: docker.ID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ec := domain.TelemetryContext{ProjectID: "platform", ExecutionPool: domain.ExecutionModeCloud, ExecutionRunnerID: tc.initialRunner, ExecutionPinned: tc.pinned}
			called := false
			e.SelectSOPSandbox = func(_ context.Context, selection SOPSandboxSelection) string {
				called = true
				if slices.ContainsFunc(selection.Candidates, func(c SOPSandboxCandidate) bool { return c.ID == privilegedID }) {
					t.Fatalf("privileged sandbox offered for automatic selection: %+v", selection.Candidates)
				}
				offersNative := slices.ContainsFunc(selection.Candidates, func(c SOPSandboxCandidate) bool { return c.ID == repo.TestNativeSandboxID })
				if offersNative == tc.pinned {
					t.Fatalf("unexpected candidates: %+v", selection.Candidates)
				}
				if tc.nativeGoesOffline {
					offline := native
					offline.Status = domain.RunnerStatusOffline
					if err := store.PutRunner(offline); err != nil {
						t.Fatal(err)
					}
				}
				return repo.TestNativeSandboxID
			}
			sandbox, _, err := e.selectSOPSandbox(context.Background(), wf, &ec, repositories, "", "", false)
			if err != nil {
				t.Fatal(err)
			}
			if (!tc.pinned && !called) || sandbox.ID != tc.wantSandbox || ec.ExecutionRunnerID != tc.wantRunner {
				t.Fatalf("called selector=%v, sandbox=%q, runner=%q; want sandbox=%q, runner=%q", called, sandbox.ID, ec.ExecutionRunnerID, tc.wantSandbox, tc.wantRunner)
			}
		})
	}
}

func TestAutomaticSOPSandboxFallbackAndFrozenRefresh(t *testing.T) {
	e, store := retryEngine(t)
	e.ConfigureExecution("api-only", "test", 30*time.Second, false)
	const projectID = "platform"
	profile := domain.SandboxProfile{
		ID: "conversation-python", Name: "Existing Python", ProjectID: projectID, Driver: domain.SandboxDriverDocker,
		Dockerfile: &domain.SandboxDockerfile{Content: "FROM python:3.12"},
	}
	if err := store.PutSandbox(profile); err != nil {
		t.Fatal(err)
	}
	foreign := profile
	foreign.ID, foreign.ProjectID = "private-foreign", "other-project"
	if err := store.PutSandbox(foreign); err != nil {
		t.Fatal(err)
	}
	owner, err := e.StartConversationWorkspace("Inspect existing work", domain.TelemetryContext{ProjectID: projectID}, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "automatic", Name: "Automatic", ProjectID: projectID, AutoSelectSandbox: true,
		Nodes: []domain.WorkflowNode{{ID: "check", Name: "Check", Type: "script", Script: "true"}}}
	if err := store.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	calls := 0
	e.SelectSOPSandbox = func(_ context.Context, selection SOPSandboxSelection) string {
		calls++
		// The execution process is API-only, so it cannot probe native
		// isolation on the worker that will execute the LOOP.
		if len(selection.Candidates) != 2 || selection.DefaultSandboxID != profile.ID ||
			slices.ContainsFunc(selection.Candidates, func(c SOPSandboxCandidate) bool { return c.ID == foreign.ID }) {
			t.Fatalf("unexpected candidates: %+v", selection)
		}
		return foreign.ID
	}
	run, err := e.StartWithRepositoriesContext(wf.ID, "Continue", nil, domain.TelemetryContext{ProjectID: projectID, WorkspaceRunID: owner.ID})
	if err != nil {
		t.Fatal(err)
	}
	if run.WorkflowSnapshot.SandboxProfileID != profile.ID || run.ExecutionContext.WorkspaceRunID != owner.ID {
		t.Fatalf("invalid choice displaced the workspace sandbox: %+v", run.WorkflowSnapshot)
	}
	run.Status, run.Nodes["check"].Status = "failed", "failed"
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	modified, _ := store.Workflow(wf.ID)
	modified.AutoSelectSandbox, modified.SandboxProfileID = false, repo.DefaultSandboxProfileID
	if err := store.PutWorkflow(modified); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteSandbox(profile.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.RefreshRunSOP(run.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.Retry(run.ID, "check", "", ""); err != nil {
		t.Fatal(err)
	}
	frozen, _ := store.RunState(run.ID)
	snapshot := frozen.WorkflowSnapshot.SandboxSnapshot
	if !frozen.WorkflowSnapshot.AutoSelectSandbox || frozen.WorkflowSnapshot.SandboxProfileID != profile.ID ||
		snapshot == nil || snapshot.Dockerfile == nil || snapshot.Dockerfile.Content != profile.Dockerfile.Content || calls != 1 {
		t.Fatalf("refresh/retry changed the selected profile: snapshot=%+v selector calls=%d", frozen.WorkflowSnapshot, calls)
	}
}

func TestLegacyLocalWorkflowStartsAndPreflightsWithDefaultSandbox(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	const projectID = "legacy-local-project"
	if err := store.PutProject(domain.Project{ID: projectID, Key: "LEG", Name: "Legacy", OwnerID: 1}); err != nil {
		t.Fatal(err)
	}
	e := New(store, nil)
	e.executeRuns = false

	// Simulate an unmigrated pre-041 workflow whose payload still references "local"
	// with no "local" row in the sandboxes table.
	payload := `{"id":"legacy-local-wf","name":"Legacy SOP","projectId":"legacy-local-project","version":1,"revision":1,"status":"published","sandboxProfileId":"local","nodes":[{"id":"approve","name":"Approve","type":"approval","maxAttempts":1}],"edges":[]}`
	if err := store.DB.Table("workflows").Create(map[string]any{
		"id": "legacy-local-wf", "name": "Legacy SOP", "version": 1, "revision": 1, "status": "published", "payload": payload,
	}).Error; err != nil {
		t.Fatal(err)
	}

	preflight, err := e.PreflightSOPRun(context.Background(), "legacy-local-wf", nil, domain.TelemetryContext{ProjectID: projectID})
	if err != nil {
		t.Fatalf("PreflightSOPRun failed for legacy local workflow: %v", err)
	}
	if preflight.Sandbox == "" {
		t.Fatalf("expected resolved default sandbox in preflight, got %+v", preflight)
	}

	run, err := e.StartWithRepositoriesContext("legacy-local-wf", "run legacy", nil, domain.TelemetryContext{ProjectID: projectID})
	if err != nil {
		t.Fatalf("StartWithRepositoriesContext failed for legacy local workflow: %v", err)
	}
	if run.WorkflowSnapshot.SandboxProfileID != repo.DefaultSandboxProfileID {
		t.Fatalf("run SandboxProfileID = %q, want %s", run.WorkflowSnapshot.SandboxProfileID, repo.DefaultSandboxProfileID)
	}
	if run.WorkflowSnapshot.SandboxSnapshot == nil || run.WorkflowSnapshot.SandboxSnapshot.Profile.ID != repo.DefaultSandboxProfileID {
		t.Fatalf("run SandboxSnapshot = %+v, want %s", run.WorkflowSnapshot.SandboxSnapshot, repo.DefaultSandboxProfileID)
	}

	// Legacy run snapshots without SandboxSnapshot also resolve "local" -> default.
	profile, _, err := e.workspaceSandboxProfile(domain.Run{WorkflowSnapshot: domain.WorkflowDefinition{SandboxProfileID: "local"}})
	if err != nil || profile.ID != repo.DefaultSandboxProfileID {
		t.Fatalf("workspaceSandboxProfile(local) = %+v, err=%v; want %s", profile, err, repo.DefaultSandboxProfileID)
	}
	if _, _, err := e.workspaceSandboxProfile(domain.Run{WorkflowSnapshot: domain.WorkflowDefinition{SandboxProfileID: "missing-box"}}); err == nil {
		t.Fatal("missing sandbox profile must still fail")
	}

	// Evolution replay's command-gate check resolves legacy "local" the same way execution does.
	if !e.workflowSupportsIsolatedCommandGate(domain.WorkflowDefinition{SandboxProfileID: "local"}) {
		t.Fatal("legacy local workflow must pass the isolated command gate via the default sandbox")
	}
	if e.workflowSupportsIsolatedCommandGate(domain.WorkflowDefinition{SandboxProfileID: "missing-box"}) {
		t.Fatal("missing sandbox must not pass the isolated command gate")
	}

	// Auto-assign path also resolves legacy "local" workflow without returning "sandbox profile not found".
	const poolLabel = "legacy-auto-pool"
	e.ConfigureCloudRunnerPool(CloudRunnerPool{Label: poolLabel, Projects: []string{projectID}})
	if err := store.PutRunner(domain.Runner{
		ID: "legacy-docker-runner", Name: "Docker Runner", OS: "linux",
		Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionGitSSH, Labels: []string{poolLabel},
	}); err != nil {
		t.Fatal(err)
	}
	wf, _ := store.Workflow("legacy-local-wf")
	candidates, resolved, _, err := e.prepareAutoAssign(context.Background(), wf, domain.TelemetryContext{
		ProjectID: projectID, ResponsibleUserID: 1, ExecutionPool: domain.ExecutionPoolProjectAuto,
	}, nil, "auto-assign legacy", true)
	if err != nil || len(candidates) == 0 || resolved.ID != repo.DefaultSandboxProfileID {
		t.Fatalf("prepareAutoAssign legacy local = candidates:%d profile:%+v err:%v", len(candidates), resolved, err)
	}
}
