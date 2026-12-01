package engine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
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
