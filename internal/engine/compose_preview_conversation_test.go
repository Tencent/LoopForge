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
			// Container logs can echo the injected password.
			return domain.RunnerTaskFailed, "", "compose up: boom PREVIEW_ADMIN_PASSWORD=" + task.Preview.Env["PREVIEW_ADMIN_PASSWORD"]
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
	if failed := waitPreviewStatus(t, e, envID, domain.PreviewEnvFailed); !strings.Contains(failed.LastError, "boom PREVIEW_ADMIN_PASSWORD=***") || strings.Contains(failed.LastError, env.AdminPassword) || failed.AdminPassword != env.AdminPassword {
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
	if _, err := e.StartConversationPreview(ctx, request("")); err == nil || !strings.Contains(err.Error(), "当前分支 with 的最新提交还没推送") {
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
	if _, err := e.StartConversationPreview(context.Background(), ConversationPreviewRequest{ConversationID: "c", WorkspaceRunID: sop.ID}); err == nil || !strings.Contains(err.Error(), "LOOP 正在执行") {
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

func TestParseRemoteBranchTips(t *testing.T) {
	tips, head := parseRemoteBranchTips("ref: refs/heads/develop\tHEAD\naaa\tHEAD\naaa\trefs/heads/develop\nbbb\trefs/heads/feature\nccc\trefs/tags/v1\n")
	if head != "develop" || len(tips) != 2 || tips["feature"] != "bbb" {
		t.Fatalf("tips = %v head = %q", tips, head)
	}
	if _, head := parseRemoteBranchTips("aaa\trefs/heads/main\n"); head != "" {
		t.Fatalf("head without symref = %q", head)
	}
}

// S3: a fresh clone of the remote default branch is not a work branch, even
// when the registered default branch says otherwise. B1: the idle sweep
// cannot reclaim a workspace while a publish holds its lease.
func TestConversationPreviewRemoteDefaultAndLease(t *testing.T) {
	e, st := cvEEngine(t)
	cfg := previewTestConfig()
	e.SetComposePreview(cfg)
	if err := st.PutRunner(domain.Runner{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
		t.Fatal(err)
	}
	bare, _, _ := previewTestRepo(t)
	testGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/with")
	run := domain.Run{ID: "ws-default", Kind: domain.RunKindWorkspace, Status: "waiting", Nodes: map[string]*domain.NodeRun{}, ExecutionContext: domain.TelemetryContext{ProjectID: "proj", ResponsibleUserID: 1}}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	root := cloneAt(t, bare, "with")
	token, err := e.BeginConversationWorkspaceUse(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	reclaimed := true
	_, err = e.StartConversationPreview(context.Background(), ConversationPreviewRequest{ConversationID: "conv-d", ProjectID: "proj", WorkspaceRunID: run.ID, RequesterID: 1,
		// Registered as main: only the remote HEAD says "with" is the default.
		Repositories: []domain.RepositoryContext{{RepositoryID: "repo-a", Name: "repo-a", CloneURL: bare, BaseBranch: "main", DefaultBranch: "main"}},
		Checkouts: func(ctx context.Context, current domain.Run) ([]gitwork.Checkout, error) {
			// The idle sweep saves before it reclaims, and its save claim
			// is refused while the publish holds the lease.
			_, saveErr := st.BeginWorkspaceCheckpointSave(current.ID, time.Now().UTC())
			reclaimed = saveErr == nil
			return gitwork.Checkouts(ctx, root), nil
		}})
	if err == nil || !strings.Contains(err.Error(), "没有已推送的工作分支") {
		t.Fatalf("remote default branch deployed: %v", err)
	}
	if reclaimed {
		t.Fatal("idle sweep reclaimed a workspace during a publish")
	}
	// This engine has no workspace directory, so the release's save fails.
	_ = e.EndConversationWorkspaceUse(context.Background(), run.ID, token)
}

// S5: SOP node lines follow repository order.
func TestDeployComposePreviewsKeepsRepositoryOrder(t *testing.T) {
	e, st := cvEEngine(t)
	cfg := previewTestConfig()
	runner := domain.Runner{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}
	if err := st.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	bare, withSHA, _ := previewTestRepo(t)
	_ = startFakePreviewRunner(t, e, func(task domain.RunnerTask) (string, string, string) {
		raw, _ := json.Marshal(domain.RunnerPreviewResult{Status: domain.PreviewEnvReady, SHA: task.Preview.SHA})
		return domain.RunnerTaskSuccess, string(raw), ""
	})
	run := previewTestRun(bare, "with", "with")
	heads := []domain.RunnerWorkBranchHead{{RepositoryID: "repo-b", Head: withSHA}} // repo-a unchanged
	out, err := e.deployComposePreviews(context.Background(), run, domain.PreviewDeployNodeID, cfg, runner, heads)
	if err != nil {
		t.Fatal(err)
	}
	a, b := strings.Index(out, "repo-a：已跳过"), strings.Index(out, "- repo-b：http")
	if a < 0 || b < 0 || a > b {
		t.Fatalf("output order = %s", out)
	}
}

// ls-remote asks for HEAD and branches only; other refs (pull heads, tags)
// are not branches and do not reach the result.
func TestRemoteBranchTipsListsHeadAndBranches(t *testing.T) {
	e, _ := cvEEngine(t)
	bare, withSHA, withoutSHA := previewTestRepo(t)
	testGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/without")
	testGit(t, bare, "update-ref", "refs/pull/1/head", withSHA)
	testGit(t, bare, "update-ref", "refs/tags/v1", withSHA)
	tips, head, err := e.remoteBranchTips(context.Background(), 0, domain.RepositoryContext{RepositoryID: "r", Name: "r", CloneURL: bare})
	if err != nil {
		t.Fatal(err)
	}
	if head != "without" || len(tips) != 2 || tips["with"] != withSHA || tips["without"] != withoutSHA {
		t.Fatalf("tips = %v head = %q", tips, head)
	}
}

// D1 (E2E): the agent clones the baseline branch, creates a new branch and
// pushes it, so baseline, new branch and other remote branches share one
// commit. The checked-out branch wins; a default-branch checkout falls back
// to local heads; what stays ambiguous returns the candidates.
func TestConversationPreviewPicksCheckedOutBranch(t *testing.T) {
	e, st := cvEEngine(t)
	cfg := previewTestConfig()
	e.SetComposePreview(cfg)
	if err := st.PutRunner(domain.Runner{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
		t.Fatal(err)
	}
	bare, withSHA, _ := previewTestRepo(t)
	testGit(t, bare, "update-ref", "refs/heads/other-same", withSHA)
	_ = startFakePreviewRunner(t, e, func(task domain.RunnerTask) (string, string, string) {
		raw, _ := json.Marshal(domain.RunnerPreviewResult{Status: domain.PreviewEnvReady, SHA: task.Preview.SHA})
		return domain.RunnerTaskSuccess, string(raw), ""
	})
	run := domain.Run{ID: "ws-pick", Kind: domain.RunKindWorkspace, Status: "waiting", Nodes: map[string]*domain.NodeRun{}, ExecutionContext: domain.TelemetryContext{ProjectID: "proj", ResponsibleUserID: 1}}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	var root string
	start := func(conv string) (ConversationPreviewResult, error) {
		return e.StartConversationPreview(context.Background(), ConversationPreviewRequest{ConversationID: conv, ProjectID: "proj", WorkspaceRunID: run.ID, RequesterID: 1,
			Repositories: []domain.RepositoryContext{{RepositoryID: "repo-a", Name: "repo-a", CloneURL: bare, BaseBranch: "main", DefaultBranch: "main"}},
			Checkouts: func(ctx context.Context, _ domain.Run) ([]gitwork.Checkout, error) {
				return gitwork.Checkouts(ctx, root), nil
			}})
	}
	root = cloneAt(t, bare, "with")
	dir := filepath.Join(root, "app")
	testGit(t, dir, "checkout", "-q", "-b", "e2e/chat-preview")
	testGit(t, dir, "push", "-q", "origin", "e2e/chat-preview")
	res, err := start("conv-pick-1")
	if err != nil || len(res.Items) != 1 || res.Items[0].Branch != "e2e/chat-preview" {
		t.Fatalf("checked-out branch = %+v %v", res, err)
	}
	waitPreviewStatus(t, e, res.Items[0].ID, domain.PreviewEnvReady)

	// Detached HEAD: local heads with and e2e/chat-preview match three
	// remote branches; the caller is asked to choose.
	testGit(t, dir, "checkout", "-q", "--detach")
	_, err = start("conv-pick-2")
	var choice PreviewBranchChoiceError
	if !errors.As(err, &choice) || len(choice.Choices) != 1 || strings.Join(choice.Choices[0].Branches, ",") != "e2e/chat-preview,other-same,with" || !strings.Contains(err.Error(), "body.branch") {
		t.Fatalf("detached = %v", err)
	}

	// Checked out on the remote default branch: fall back to local heads,
	// the default branch excluded.
	testGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/with")
	root = cloneAt(t, bare, "with")
	dir = filepath.Join(root, "app")
	testGit(t, dir, "branch", "pushed-side")
	testGit(t, dir, "push", "-q", "origin", "pushed-side")
	_, err = start("conv-pick-3")
	if !errors.As(err, &choice) || strings.Join(choice.Choices[0].Branches, ",") != "e2e/chat-preview,other-same,pushed-side" {
		t.Fatalf("default checkout = %v", err)
	}
}

// Several ambiguous repositories: one choice per repository, and
// Branches publishes each from its own branch (Branch still covers the rest).
func TestConversationPreviewBranchesPerRepository(t *testing.T) {
	e, st := cvEEngine(t)
	cfg := previewTestConfig()
	e.SetComposePreview(cfg)
	if err := st.PutRunner(domain.Runner{ID: cfg.RunnerID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
		t.Fatal(err)
	}
	_ = startFakePreviewRunner(t, e, func(task domain.RunnerTask) (string, string, string) {
		raw, _ := json.Marshal(domain.RunnerPreviewResult{Status: domain.PreviewEnvReady, SHA: task.Preview.SHA})
		return domain.RunnerTaskSuccess, string(raw), ""
	})
	run := domain.Run{ID: "ws-multi", Kind: domain.RunKindWorkspace, Status: "waiting", Nodes: map[string]*domain.NodeRun{}, ExecutionContext: domain.TelemetryContext{ProjectID: "proj", ResponsibleUserID: 1}}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	var repos []domain.RepositoryContext
	for _, name := range []string{"web", "api"} {
		bare, withSHA, _ := previewTestRepo(t)
		testGit(t, bare, "update-ref", "refs/heads/"+name+"-alt", withSHA)
		dir := filepath.Join(root, name)
		if out, err := exec.Command("git", "clone", "-q", "-b", "with", bare, dir).CombinedOutput(); err != nil {
			t.Fatalf("clone: %v %s", err, out)
		}
		testGit(t, dir, "branch", name+"-alt", "origin/"+name+"-alt")
		testGit(t, dir, "checkout", "-q", "--detach")
		repos = append(repos, domain.RepositoryContext{RepositoryID: "repo-" + name, Name: name, CloneURL: bare, BaseBranch: "main", DefaultBranch: "main"})
	}
	start := func(conv string, branch string, branches map[string]string) (ConversationPreviewResult, error) {
		return e.StartConversationPreview(context.Background(), ConversationPreviewRequest{ConversationID: conv, ProjectID: "proj", WorkspaceRunID: run.ID, RequesterID: 1,
			Repositories: repos, Branch: branch, Branches: branches,
			Checkouts: func(ctx context.Context, _ domain.Run) ([]gitwork.Checkout, error) { return gitwork.Checkouts(ctx, root), nil }})
	}
	_, err := start("conv-multi-1", "", nil)
	var choice PreviewBranchChoiceError
	if !errors.As(err, &choice) || len(choice.Choices) != 2 || choice.Choices[0].RepositoryID != "repo-web" || choice.Choices[1].RepositoryID != "repo-api" ||
		strings.Join(choice.Choices[0].Branches, ",") != "web-alt,with" || !strings.Contains(err.Error(), "body.branches") {
		t.Fatalf("choices = %+v %v", choice, err)
	}
	res, err := start("conv-multi-2", "", map[string]string{"repo-web": "web-alt", "repo-api": "with"})
	if err != nil || len(res.Items) != 2 {
		t.Fatalf("per-repository start = %+v %v", res, err)
	}
	got := map[string]string{}
	for _, item := range res.Items {
		got[item.RepositoryID] = item.Branch
	}
	if got["repo-web"] != "web-alt" || got["repo-api"] != "with" {
		t.Fatalf("branches = %v", got)
	}
	// Branch covers repositories without an entry in Branches.
	res, err = start("conv-multi-3", "with", map[string]string{"repo-api": "api-alt"})
	got = map[string]string{}
	for _, item := range res.Items {
		got[item.RepositoryID] = item.Branch
	}
	if err != nil || got["repo-web"] != "with" || got["repo-api"] != "api-alt" {
		t.Fatalf("mixed = %v %v", got, err)
	}
}
