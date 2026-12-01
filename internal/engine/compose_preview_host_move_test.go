package engine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
)

// B1: changing the preview host must not orphan an environment on the old
// one. A redeploy tears it down on the recorded runner first, and refuses
// (keeping runner_id) when that runner cannot do it.
func TestComposePreviewRedeployAfterHostChangeTearsDownOldHost(t *testing.T) {
	e, _ := cvEEngine(t)
	cfg := previewTestConfig()
	newHost := domain.Runner{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}
	oldHost := domain.Runner{ID: "old-host", Status: domain.RunnerStatusOffline, RunnerVersion: domain.RunnerVersionComposePreview}
	for _, r := range []domain.Runner{newHost, oldHost} {
		if err := e.repo.PutRunner(r); err != nil {
			t.Fatal(err)
		}
	}
	bare, withSHA, withoutSHA := previewTestRepo(t)
	fake := startFakePreviewRunner(t, e, func(task domain.RunnerTask) (string, string, string) {
		status := domain.PreviewEnvReady
		if task.Action == domain.RunnerTaskActionPreviewTeardown {
			status = domain.PreviewEnvDestroyed
		}
		raw, _ := json.Marshal(domain.RunnerPreviewResult{Status: status, SHA: task.Preview.SHA, Leftover: &domain.RunnerPreviewLeftover{}})
		return domain.RunnerTaskSuccess, string(raw), ""
	})
	envID := domain.PreviewEnvID("issue-1", "repo-a")
	if err := repo.SeedPreviewEnvironment(e.repo, domain.PreviewEnvironment{ID: envID, ProjectID: "proj", IssueID: "issue-1", RepositoryID: "repo-a", RunnerID: oldHost.ID, LastRunID: "run-old", Status: domain.PreviewEnvReady, AdminPassword: "pw"}, ""); err != nil {
		t.Fatal(err)
	}
	run := previewTestRun(bare, "with", "without")
	ctx := context.Background()

	// Old host offline: refused, nothing dispatched, the record keeps it.
	_, err := e.deployComposePreviews(ctx, run, domain.PreviewDeployNodeID, cfg, newHost, previewHeads(run, withSHA, withoutSHA))
	if err == nil || !strings.Contains(err.Error(), "旧预览主机 old-host 上的环境") || !strings.Contains(err.Error(), "不在线") {
		t.Fatalf("offline old host err = %v", err)
	}
	if env, _ := e.repo.PreviewEnvironment(envID); env.RunnerID != oldHost.ID || env.Status != domain.PreviewEnvReady || len(fake.dispatched()) != 0 {
		t.Fatalf("refused redeploy changed the record: %+v, %d tasks", env, len(fake.dispatched()))
	}

	// Old host back: teardown there first, then deploy on the new host.
	oldHost.Status = domain.RunnerStatusOnline
	if err := e.repo.PutRunner(oldHost); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deployComposePreviews(ctx, run, domain.PreviewDeployNodeID, cfg, newHost, previewHeads(run, withSHA, withoutSHA)); err != nil {
		t.Fatal(err)
	}
	tasks := fake.dispatched()
	if len(tasks) != 2 || tasks[0].Action != domain.RunnerTaskActionPreviewTeardown || tasks[0].RunnerID != oldHost.ID ||
		tasks[1].Action != domain.RunnerTaskActionPreviewDeploy || tasks[1].RunnerID != newHost.ID {
		t.Fatalf("tasks = %+v", tasks)
	}
	if env, _ := e.repo.PreviewEnvironment(envID); env.RunnerID != newHost.ID || env.Status != domain.PreviewEnvReady || env.AdminPassword != "pw" {
		t.Fatalf("moved env = %+v", env)
	}

	// A failed teardown on the old host also refuses and keeps runner_id.
	if err := repo.SeedPreviewEnvironment(e.repo, domain.PreviewEnvironment{ID: envID, ProjectID: "proj", IssueID: "issue-1", RepositoryID: "repo-a", RunnerID: oldHost.ID, LastRunID: "run-old", Status: domain.PreviewEnvReady}, ""); err != nil {
		t.Fatal(err)
	}
	failing := startFakePreviewRunner(t, e, func(domain.RunnerTask) (string, string, string) {
		return domain.RunnerTaskFailed, "", "docker compose down: boom"
	})
	fake.stop <- struct{}{} // only the failing runner answers from now on
	if _, err := e.deployComposePreviews(ctx, run, domain.PreviewDeployNodeID, cfg, newHost, previewHeads(run, withSHA, withoutSHA)); err == nil || !strings.Contains(err.Error(), "尚未清理") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("failed old teardown err = %v", err)
	}
	if env, _ := e.repo.PreviewEnvironment(envID); env.RunnerID != oldHost.ID {
		t.Fatalf("failed teardown rewrote runner_id: %+v", env)
	}
	if n := len(failing.dispatched()); n != 1 {
		t.Fatalf("failing runner got %d tasks", n)
	}
}

// After the preview host is cleared, a finished requirement's environment is
// still torn down on the runner recorded for it.
func TestComposePreviewSweepWithoutHostUsesRecordedRunner(t *testing.T) {
	e, _ := cvEEngine(t)
	if e.ComposePreview().Problem() == "" {
		t.Fatal("preview host configured")
	}
	if err := e.repo.PutRunner(domain.Runner{ID: "old-host", Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
		t.Fatal(err)
	}
	if err := e.repo.PutIssue(domain.Issue{ID: "done", ProjectID: "proj", Title: "t", Status: "done"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SeedPreviewEnvironment(e.repo, domain.PreviewEnvironment{ID: "pe-left", IssueID: "done", RunnerID: "old-host", Status: domain.PreviewEnvReady}, ""); err != nil {
		t.Fatal(err)
	}
	fake := startFakePreviewRunner(t, e, func(domain.RunnerTask) (string, string, string) {
		raw, _ := json.Marshal(domain.RunnerPreviewResult{Status: domain.PreviewEnvDestroyed, Leftover: &domain.RunnerPreviewLeftover{}})
		return domain.RunnerTaskSuccess, string(raw), ""
	})
	if started := e.SweepPreviewTeardowns(); started != 1 {
		t.Fatalf("sweep started %d", started)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if env, _ := e.repo.PreviewEnvironment("pe-left"); env.Status == domain.PreviewEnvDestroyed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("environment not destroyed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if tasks := fake.dispatched(); len(tasks) != 1 || tasks[0].RunnerID != "old-host" {
		t.Fatalf("tasks = %+v", tasks)
	}
}

// A conversation publish whose environment still lives on a previous preview
// host answers deploying at once; the teardown there and the deploy on the
// new host happen in the background. An unreachable old host leaves the
// environment failed, still recorded on it, with the reason.
func TestConversationPreviewMovesFromOldHostInBackground(t *testing.T) {
	e, st := cvEEngine(t)
	cfg := previewTestConfig()
	e.SetComposePreview(cfg)
	oldHost := domain.Runner{ID: "old-host", Status: domain.RunnerStatusOffline, RunnerVersion: domain.RunnerVersionComposePreview}
	for _, r := range []domain.Runner{{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}, oldHost} {
		if err := st.PutRunner(r); err != nil {
			t.Fatal(err)
		}
	}
	bare, withSHA, _ := previewTestRepo(t)
	gate := make(chan struct{}, 4)
	fake := startFakePreviewRunner(t, e, func(task domain.RunnerTask) (string, string, string) {
		<-gate
		status := domain.PreviewEnvReady
		if task.Action == domain.RunnerTaskActionPreviewTeardown {
			status = domain.PreviewEnvDestroyed
		}
		raw, _ := json.Marshal(domain.RunnerPreviewResult{Status: status, SHA: task.Preview.SHA, Leftover: &domain.RunnerPreviewLeftover{}})
		return domain.RunnerTaskSuccess, string(raw), ""
	})
	run := domain.Run{ID: "ws-move", Kind: domain.RunKindWorkspace, Status: "waiting", Nodes: map[string]*domain.NodeRun{},
		ExecutionContext: domain.TelemetryContext{ProjectID: "proj", ResponsibleUserID: 1}}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	root := cloneAt(t, bare, "with")
	req := ConversationPreviewRequest{ConversationID: "conv-move", ProjectID: "proj", WorkspaceRunID: run.ID, RequesterID: 1,
		Repositories: []domain.RepositoryContext{{RepositoryID: "repo-a", Name: "repo-a", CloneURL: bare, BaseBranch: "main", DefaultBranch: "main"}},
		Checkouts: func(ctx context.Context, _ domain.Run) ([]gitwork.Checkout, error) { return gitwork.Checkouts(ctx, root), nil }}
	envID := domain.PreviewEnvID("conv-move", "repo-a")
	seed := func() {
		t.Helper()
		if err := repo.SeedPreviewEnvironment(st, domain.PreviewEnvironment{ID: envID, ProjectID: "proj", ConversationID: "conv-move", RepositoryID: "repo-a", RunnerID: oldHost.ID, LastRunID: run.ID, Status: domain.PreviewEnvReady, AdminPassword: "pw"}, ""); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()

	// Old host offline: the request still answers deploying, the background
	// marks the environment failed on the old host and dispatches nothing.
	seed()
	res, err := e.StartConversationPreview(ctx, req)
	if err != nil || len(res.Items) != 1 || res.Items[0].Status != domain.PreviewEnvDeploying || res.Items[0].RunnerID != cfg.RunnerID {
		t.Fatalf("offline start = %+v %v", res, err)
	}
	failed := waitPreviewStatus(t, e, envID, domain.PreviewEnvFailed)
	if failed.RunnerID != oldHost.ID || !strings.Contains(failed.LastError, "旧预览主机 old-host 上的环境") || !strings.Contains(failed.LastError, "尚未清理") || len(fake.dispatched()) != 0 {
		t.Fatalf("offline move = %+v, %d tasks", failed, len(fake.dispatched()))
	}

	// Old host online: the request returns before the teardown runs.
	oldHost.Status = domain.RunnerStatusOnline
	if err := st.PutRunner(oldHost); err != nil {
		t.Fatal(err)
	}
	seed()
	start := time.Now()
	res, err = e.StartConversationPreview(ctx, req)
	if err != nil || len(res.Items) != 1 || res.Items[0].Status != domain.PreviewEnvDeploying || time.Since(start) > 5*time.Second {
		t.Fatalf("online start = %+v %v", res, err)
	}
	gate <- struct{}{} // teardown on the old host
	gate <- struct{}{} // deploy on the new host
	var ready domain.PreviewEnvironment
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if ready, _ = st.PreviewEnvironment(envID); ready.RunnerID == cfg.RunnerID && ready.Status == domain.PreviewEnvReady {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not moved: %+v", ready)
		}
	}
	tasks := fake.dispatched()
	if ready.RunnerID != cfg.RunnerID || ready.SHA != withSHA || ready.AdminPassword != "pw" || len(tasks) != 2 ||
		tasks[0].Action != domain.RunnerTaskActionPreviewTeardown || tasks[0].RunnerID != oldHost.ID ||
		tasks[1].Action != domain.RunnerTaskActionPreviewDeploy || tasks[1].RunnerID != cfg.RunnerID {
		t.Fatalf("moved env = %+v tasks = %+v", ready, tasks)
	}
}

// A failed move writes last_error with the admin password masked, as a
// failed deploy does.
func TestConversationPreviewMoveFailureRedactsPassword(t *testing.T) {
	e, st := cvEEngine(t)
	cfg := previewTestConfig()
	e.SetComposePreview(cfg)
	for _, r := range []domain.Runner{{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}, {ID: "old-host", Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}} {
		if err := st.PutRunner(r); err != nil {
			t.Fatal(err)
		}
	}
	const password = "s3cret-admin-pw"
	startFakePreviewRunner(t, e, func(domain.RunnerTask) (string, string, string) {
		return domain.RunnerTaskFailed, "", "docker compose down: PREVIEW_ADMIN_PASSWORD=" + password
	})
	bare, _, _ := previewTestRepo(t)
	run := domain.Run{ID: "ws-redact", Kind: domain.RunKindWorkspace, Status: "waiting", Nodes: map[string]*domain.NodeRun{},
		ExecutionContext: domain.TelemetryContext{ProjectID: "proj", ResponsibleUserID: 1}}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	root := cloneAt(t, bare, "with")
	envID := domain.PreviewEnvID("conv-redact", "repo-a")
	if err := repo.SeedPreviewEnvironment(st, domain.PreviewEnvironment{ID: envID, ProjectID: "proj", ConversationID: "conv-redact", RepositoryID: "repo-a", RunnerID: "old-host", LastRunID: run.ID, Status: domain.PreviewEnvReady, AdminPassword: password}, ""); err != nil {
		t.Fatal(err)
	}
	req := ConversationPreviewRequest{ConversationID: "conv-redact", ProjectID: "proj", WorkspaceRunID: run.ID, RequesterID: 1,
		Repositories: []domain.RepositoryContext{{RepositoryID: "repo-a", Name: "repo-a", CloneURL: bare, BaseBranch: "main", DefaultBranch: "main"}},
		Checkouts: func(ctx context.Context, _ domain.Run) ([]gitwork.Checkout, error) { return gitwork.Checkouts(ctx, root), nil }}
	if _, err := e.StartConversationPreview(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	failed := waitPreviewStatus(t, e, envID, domain.PreviewEnvFailed)
	if failed.RunnerID != "old-host" || !strings.Contains(failed.LastError, "尚未清理") || !strings.Contains(failed.LastError, "PREVIEW_ADMIN_PASSWORD=***") || strings.Contains(failed.LastError, password) {
		t.Fatalf("failed env = %+v", failed)
	}
}
