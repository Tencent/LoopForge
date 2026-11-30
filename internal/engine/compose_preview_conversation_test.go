package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
)

func waitPreviewStatus(t *testing.T, e *Engine, id, status string) domain.PreviewEnvironment {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		env, _ := e.repo.PreviewEnvironment(id)
		if env.Status == status {
			return env
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s status = %s, want %s", id, env.Status, status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// cloneAt clones bare at branch into a fresh workspace root, as an agent
// does in a conversation workspace, and returns the root.
func cloneAt(t *testing.T, bare, branch string) string {
	t.Helper()
	root := t.TempDir()
	if out, err := exec.Command("git", "clone", "-q", "-b", branch, bare, filepath.Join(root, "app")).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v %s", err, out)
	}
	return root
}

func TestConversationComposePreview(t *testing.T) {
	e, st := cvEEngine(t)
	cfg := previewTestConfig()
	e.SetComposePreview(cfg)
	if err := st.PutRunner(domain.Runner{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
		t.Fatal(err)
	}
	bare, withSHA, _ := previewTestRepo(t)
	gate := make(chan struct{})
	fail := false
	fake := startFakePreviewRunner(t, e, func(task domain.RunnerTask) (string, string, string) {
		<-gate
		if fail {
			return domain.RunnerTaskFailed, "", "compose up: boom"
		}
		raw, _ := json.Marshal(domain.RunnerPreviewResult{Status: domain.PreviewEnvReady, SHA: task.Preview.SHA})
		return domain.RunnerTaskSuccess, string(raw), ""
	})
	run := domain.Run{ID: "ws-conv", Kind: domain.RunKindWorkspace, Status: "waiting", Nodes: map[string]*domain.NodeRun{},
		ExecutionContext: domain.TelemetryContext{ProjectID: "proj", ResponsibleUserID: 1}}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	root := cloneAt(t, bare, "with")
	repos := []domain.RepositoryContext{{RepositoryID: "repo-a", Name: "repo-a", CloneURL: bare, BaseBranch: "main", DefaultBranch: "main"}}
	request := func(issueID string) ConversationPreviewRequest {
		return ConversationPreviewRequest{ConversationID: "conv-1", ProjectID: "proj", IssueID: issueID, WorkspaceRunID: run.ID, RequesterID: 1, Repositories: repos,
			Checkouts: func(ctx context.Context, _ domain.Run) ([]gitwork.Checkout, error) {
				return gitwork.Checkouts(ctx, root), nil
			}}
	}
	ctx := context.Background()

	// Unbound conversation: keyed by the conversation, deploys the pushed
	// branch whose tip is the local head, in the background.
	res, err := e.StartConversationPreview(ctx, request(""))
	envID := domain.PreviewEnvID("conv-1", "repo-a")
	if err != nil || len(res.Items) != 1 || res.Items[0].ID != envID || res.Items[0].Status != domain.PreviewEnvDeploying || res.Items[0].ConversationID != "conv-1" || res.Items[0].Branch != "with" {
		t.Fatalf("start = %+v %v", res, err)
	}
	// The same conversation publishing again while it deploys is refused.
	if _, err := e.StartConversationPreview(ctx, request("")); !errors.As(err, new(PreviewEnvBusyError)) || !strings.Contains(err.Error(), "正在部署") {
		t.Fatalf("concurrent start err = %v", err)
	}
	gate <- struct{}{}
	env := waitPreviewStatus(t, e, envID, domain.PreviewEnvReady)
	if env.SHA != withSHA || env.AdminPassword == "" || env.LastRunID != run.ID {
		t.Fatalf("ready env = %+v", env)
	}
	tasks := fake.dispatched()
	if len(tasks) != 1 || tasks[0].Preview.Ref != "with" || tasks[0].Preview.SHA != withSHA || tasks[0].Invocation.GitHTTPUserID != 1 {
		t.Fatalf("tasks = %+v", tasks)
	}

	// A failed deploy is recorded on the environment.
	fail = true
	if _, err := e.StartConversationPreview(ctx, request("")); err != nil {
		t.Fatal(err)
	}
	gate <- struct{}{}
	if failed := waitPreviewStatus(t, e, envID, domain.PreviewEnvFailed); !strings.Contains(failed.LastError, "boom") || failed.AdminPassword != env.AdminPassword {
		t.Fatalf("failed env = %+v", failed)
	}
	fail = false

	// Bound to a requirement: the SOP's environment id and URL.
	res, err = e.StartConversationPreview(ctx, request("issue-1"))
	if err != nil || len(res.Items) != 1 || res.Items[0].ID != domain.PreviewEnvID("issue-1", "repo-a") || res.Items[0].IssueID != "issue-1" {
		t.Fatalf("bound start = %+v %v", res, err)
	}
	gate <- struct{}{}
	waitPreviewStatus(t, e, res.Items[0].ID, domain.PreviewEnvReady)

	// No compose file in the pushed commit: nothing is claimed.
	root = cloneAt(t, bare, "without")
	before := len(fake.dispatched())
	if _, err := e.StartConversationPreview(ctx, request("")); err == nil || errors.As(err, new(PreviewEnvBusyError)) || !strings.Contains(err.Error(), domain.PreviewDefaultComposeFile) {
		t.Fatalf("no compose err = %v", err)
	}
	// A local commit that was not pushed matches no remote branch.
	root = cloneAt(t, bare, "with")
	dir := filepath.Join(root, "app")
	testGit(t, dir, "-c", "user.email=t@example.com", "-c", "user.name=T", "commit", "-q", "--allow-empty", "-m", "local")
	if _, err := e.StartConversationPreview(ctx, request("")); err == nil || !strings.Contains(err.Error(), "没有已推送的工作分支") {
		t.Fatalf("unpushed err = %v", err)
	}
	if n := len(fake.dispatched()); n != before {
		t.Fatalf("refused deploys dispatched %d tasks", n-before)
	}

	// No run-level view of the conversation workspace carries a password.
	e.flushAllObservations()
	telemetry, err := st.QueryRunTelemetry(run.ID, "", "", 0, 0, false, false, 1000)
	if err != nil || len(telemetry.Events) == 0 {
		t.Fatalf("telemetry = %+v %v", telemetry, err)
	}
	raw, _ := json.Marshal(telemetry)
	for _, env := range st.PreviewEnvironmentsByConversation("conv-1", "issue-1") {
		if strings.Contains(string(raw), env.AdminPassword) {
			t.Fatal("conversation telemetry exposes the admin password")
		}
	}
}

func TestConversationComposePreviewRefusals(t *testing.T) {
	e, st := cvEEngine(t)
	if _, err := e.StartConversationPreview(context.Background(), ConversationPreviewRequest{ConversationID: "c"}); err == nil || !strings.Contains(err.Error(), "未启用") {
		t.Fatalf("disabled err = %v", err)
	}
	cfg := previewTestConfig()
	e.SetComposePreview(cfg)
	if err := st.PutRunner(domain.Runner{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.StartConversationPreview(context.Background(), ConversationPreviewRequest{ConversationID: "c", WorkspaceRunID: "missing"}); err == nil || !strings.Contains(err.Error(), "工作区") {
		t.Fatalf("missing workspace err = %v", err)
	}
	// A borrowed SOP that is still running deploys through its own node.
	sop := domain.Run{ID: "sop-running", Status: "running", Nodes: map[string]*domain.NodeRun{},
		Repositories: []domain.RepositoryContext{{RepositoryID: "r", Name: "r", CloneURL: "https://example.test/r.git", WorkBranch: "w"}}}
	if err := st.PutRun(sop); err != nil {
		t.Fatal(err)
	}
	if _, err := e.StartConversationPreview(context.Background(), ConversationPreviewRequest{ConversationID: "c", WorkspaceRunID: sop.ID}); err == nil || !strings.Contains(err.Error(), "SOP 正在执行") {
		t.Fatalf("running SOP err = %v", err)
	}
}

func TestConversationPreviewTeardown(t *testing.T) {
	e, st := cvEEngine(t)
	cfg := previewTestConfig()
	e.SetComposePreview(cfg)
	if err := st.PutRunner(domain.Runner{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
		t.Fatal(err)
	}
	_ = startFakePreviewRunner(t, e, func(domain.RunnerTask) (string, string, string) {
		raw, _ := json.Marshal(domain.RunnerPreviewResult{Status: domain.PreviewEnvDestroyed})
		return domain.RunnerTaskSuccess, string(raw), ""
	})
	for _, id := range []string{"live", "old", "archived", "deleted-now"} {
		if err := st.PutAssistantSession(1, domain.AssistantSession{ID: id, Title: id}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SetAssistantSessionArchived(1, "archived", true); err != nil {
		t.Fatal(err)
	}
	if err := st.PutIssue(domain.Issue{ID: "open", ProjectID: "proj", Title: "open", Status: "in_progress"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	old := now.Add(-composePreviewConversationTTL - time.Hour)
	envs := map[string]domain.PreviewEnvironment{
		"pe-live":     {ConversationID: "live", Status: domain.PreviewEnvReady, DeployedAt: now},
		"pe-old":      {ConversationID: "old", Status: domain.PreviewEnvReady, DeployedAt: old},
		"pe-archived": {ConversationID: "archived", Status: domain.PreviewEnvReady, DeployedAt: now},
		"pe-gone":     {ConversationID: "gone", Status: domain.PreviewEnvFailed},
		// A requirement environment follows the requirement, not the conversation.
		"pe-issue": {ConversationID: "gone", IssueID: "open", Status: domain.PreviewEnvReady, DeployedAt: old},
		"pe-del":   {ConversationID: "deleted-now", Status: domain.PreviewEnvReady, DeployedAt: now},
	}
	for id, env := range envs {
		env.ID, env.RunnerID = id, cfg.RunnerID
		if err := repo.SeedPreviewEnvironment(st, env, ""); err != nil {
			t.Fatal(err)
		}
	}
	if started := e.SweepPreviewTeardowns(); started != 3 {
		t.Fatalf("sweep started %d", started)
	}
	for _, id := range []string{"pe-old", "pe-archived", "pe-gone"} {
		waitPreviewStatus(t, e, id, domain.PreviewEnvDestroyed)
	}
	for _, id := range []string{"pe-live", "pe-issue", "pe-del"} {
		if env, _ := st.PreviewEnvironment(id); env.Status != domain.PreviewEnvReady {
			t.Fatalf("%s = %s", id, env.Status)
		}
	}
	// Deleting a conversation tears its unbound environments down at once.
	if started := e.TeardownConversationPreviews("deleted-now"); started != 1 {
		t.Fatalf("delete teardown started %d", started)
	}
	waitPreviewStatus(t, e, "pe-del", domain.PreviewEnvDestroyed)
	if started := e.TeardownConversationPreviews("gone"); started != 0 {
		t.Fatalf("requirement environment torn down with its conversation")
	}
}
