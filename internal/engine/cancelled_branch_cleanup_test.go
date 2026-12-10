package engine

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

const cancelledWorkBranch = "feature/requirement-7-20261201-0000"

func cancelledBranchGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=tester", "GIT_AUTHOR_EMAIL=tester@example.com",
		"GIT_COMMITTER_NAME=tester", "GIT_COMMITTER_EMAIL=tester@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// cancelledBranchRemote is a bare remote holding main and a pushed LOOP work branch.
func cancelledBranchRemote(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	remote, work := filepath.Join(tmp, "remote.git"), filepath.Join(tmp, "work")
	for _, dir := range []string{remote, work} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cancelledBranchGit(t, remote, "init", "--bare", "-b", "main")
	cancelledBranchGit(t, work, "init", "-b", "main")
	cancelledBranchGit(t, work, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cancelledBranchGit(t, work, "add", "README.md")
	cancelledBranchGit(t, work, "commit", "-m", "base")
	cancelledBranchGit(t, work, "push", "origin", "main")
	cancelledBranchGit(t, work, "checkout", "-b", cancelledWorkBranch)
	if err := os.WriteFile(filepath.Join(work, "fix.txt"), []byte("work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cancelledBranchGit(t, work, "add", "fix.txt")
	cancelledBranchGit(t, work, "commit", "-m", "work")
	cancelledBranchGit(t, work, "push", "origin", cancelledWorkBranch)
	return remote
}

func remoteHasBranch(t *testing.T, remote, branch string) bool {
	t.Helper()
	return cancelledBranchGit(t, remote, "branch", "--list", branch) != ""
}

// putCancelledRun stores a cancelled run on the pushed work branch. mrBody, when
// set, is the MR node's artifact quoting the review it opened.
func putCancelledRun(t *testing.T, store *repo.Store, remote, mrBody string, mutate ...func(*domain.Run)) domain.Run {
	t.Helper()
	now := time.Now().UTC()
	run := domain.Run{
		ID:     "run-cancelled-branch",
		Status: "cancelled",
		Nodes: map[string]*domain.NodeRun{
			"mr":     {NodeID: "mr", Status: "succeeded", Attempt: 1},
			"review": {NodeID: "review", Status: "cancelled", Attempt: 1},
		},
		Repository: domain.RepositoryContext{
			RepositoryID:      "repo-1",
			Name:              "demo",
			GongfengProjectID: "github:acme/demo",
			CloneURL:          remote,
			BaseBranch:        "main",
			WorkBranch:        cancelledWorkBranch,
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if mrBody != "" {
		run.Artifacts = []domain.Artifact{{ID: "artifact-mr-body", RunID: run.ID, NodeID: "mr", Attempt: 1, Name: "mr-body", Path: "mr-body.md", MediaType: "text/markdown", Content: mrBody, Size: int64(len(mrBody)), CreatedAt: now}}
	}
	for _, m := range mutate {
		m(&run)
	}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	return run
}

func TestCancelledRunBranchCleanupDeletesUnreviewedBranch(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	remote := cancelledBranchRemote(t)
	run := putCancelledRun(t, store, remote, "")
	eng := New(store, nil)
	eng.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		return domain.DeliveryMR{}, false, nil
	}

	eng.cleanupCancelledRunBranches(run)

	if remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatal("a cancelled run's unreviewed work branch must still be removed")
	}
}

// The sweep hands cleanup a row-and-nodes snapshot without artifacts; the MR
// quoted by the MR node must still protect its branch.
func TestCancelledRunBranchCleanupKeepsBranchQuotedByStoredMRArtifact(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	remote := cancelledBranchRemote(t)
	putCancelledRun(t, store, remote, "PR: https://github.com/acme/demo/pull/12\n")
	swept, err := store.RunWithNodes("run-cancelled-branch")
	if err != nil || len(swept.Artifacts) != 0 {
		t.Fatalf("sweep snapshot unexpectedly carries artifacts: %d, %v", len(swept.Artifacts), err)
	}
	eng := New(store, nil)

	eng.cleanupCancelledRunBranches(swept)

	if !remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatal("cleanup deleted the head branch of the MR the run delivered")
	}
}

// A review opened on the code host but not quoted by any artifact (a custom
// PR node, a person, or an agent cancelled before writing its artifact) is
// still open on that branch; deleting the branch would close it.
func TestCancelledRunBranchCleanupKeepsBranchWithReviewOnCodeHost(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	remote := cancelledBranchRemote(t)
	run := putCancelledRun(t, store, remote, "")
	eng := New(store, nil)
	var asked []string
	eng.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		asked = append(asked, project+" "+branch)
		return domain.DeliveryMR{Project: project, IID: 5, URL: "https://github.com/acme/demo/pull/5", GongfengState: "opened"}, true, nil
	}

	eng.cleanupCancelledRunBranches(run)

	if !remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatal("cleanup deleted a branch that has an open review on the code host")
	}
	if len(asked) != 1 || asked[0] != "github:acme/demo "+cancelledWorkBranch {
		t.Fatalf("code host lookup = %v", asked)
	}
}

func TestCancelledRunBranchCleanupKeepsBranchWhenReviewLookupFails(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	remote := cancelledBranchRemote(t)
	run := putCancelledRun(t, store, remote, "")
	eng := New(store, nil)
	eng.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		return domain.DeliveryMR{}, false, errors.New("github: 502 bad gateway")
	}

	eng.cleanupCancelledRunBranches(run)

	if !remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatal("an unknown review state must not be treated as no review")
	}
}

// cancelledBranchEngine stores a cancelled run on a pushed work branch and an
// engine able to clean its workspace.
func cancelledBranchEngine(t *testing.T, mutate ...func(*domain.Run)) (*repo.Store, *Engine, domain.Run, string) {
	t.Helper()
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	remote := cancelledBranchRemote(t)
	run := putCancelledRun(t, store, remote, "", mutate...)
	return store, New(store, runtime.NewManager(t.TempDir())), run, remote
}

func branchEvents(t *testing.T, store *repo.Store, runID, typ string) []string {
	t.Helper()
	run, ok := store.RunProgress(runID)
	if !ok {
		t.Fatalf("run %s missing", runID)
	}
	var out []string
	for _, event := range run.Events {
		if event.Type == typ {
			out = append(out, event.Message)
		}
	}
	return out
}

func branchKeptEvents(t *testing.T, store *repo.Store, runID string) []string {
	t.Helper()
	return branchEvents(t, store, runID, cancelledBranchKeptEvent)
}

func pendingBranchRetries(e *Engine) int {
	e.cancelledBranches.mu.Lock()
	defer e.cancelledBranches.mu.Unlock()
	return len(e.cancelledBranches.pending)
}

// A lookup that failed once (timeout, 5xx) must be asked again: the cleanup
// claim is written on the first pass, so no later cancel or sweep reaches the
// run's branches without a retry.
func TestCancelledRunBranchCleanupRetriesTransientLookupFailure(t *testing.T) {
	store, eng, run, remote := cancelledBranchEngine(t)
	lookups := 0
	eng.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		lookups++
		if lookups == 1 {
			return domain.DeliveryMR{}, false, errors.New("dial tcp: i/o timeout")
		}
		return domain.DeliveryMR{}, false, nil
	}

	eng.cleanupRunWorkspace(run.ID)
	eng.reconcileTerminalWorkspaceCleanup()
	if lookups != 1 || !remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatalf("first pass: lookups=%d, branch must be kept while its review state is unknown", lookups)
	}
	now := time.Now().UTC()
	eng.retryCancelledRunBranches(now)
	if lookups != 1 {
		t.Fatalf("a retry ran before its backoff: lookups=%d", lookups)
	}
	eng.retryCancelledRunBranches(now.Add(cancelledBranchRetryFirst + time.Second))
	if lookups != 2 {
		t.Fatalf("the due retry did not ask the code host again: lookups=%d", lookups)
	}
	if remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatal("a branch confirmed to have no review on retry must be deleted")
	}
	if pendingBranchRetries(eng) != 0 {
		t.Fatal("a settled run must leave the retry queue")
	}
	retries := branchEvents(t, store, run.ID, cancelledBranchRetryEvent)
	settled := branchEvents(t, store, run.ID, cancelledBranchSettledEvent)
	if len(retries) != 1 || !strings.Contains(retries[0], "i/o timeout") || len(settled) != 1 || !strings.Contains(settled[0], "已删除") || len(branchKeptEvents(t, store, run.ID)) != 0 {
		t.Fatalf("events: retry=%q settled=%q", retries, settled)
	}
}

// Retries stop at the retry window; the branch is kept and the run says why.
func TestCancelledRunBranchCleanupGivesUpAfterRetryWindow(t *testing.T) {
	store, eng, run, remote := cancelledBranchEngine(t)
	lookups := 0
	eng.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		lookups++
		return domain.DeliveryMR{}, false, errors.New("github: 502 bad gateway")
	}

	eng.cleanupRunWorkspace(run.ID)
	now := time.Now().UTC()
	for i := 0; i < 40; i++ {
		now = now.Add(5 * time.Minute)
		eng.retryCancelledRunBranches(now)
	}

	if !remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatal("an unknown review state must never delete the branch")
	}
	if lookups < 3 || lookups > 15 {
		t.Fatalf("lookups = %d, want a bounded number of retries", lookups)
	}
	if pendingBranchRetries(eng) != 0 {
		t.Fatal("retries must stop after the retry window")
	}
	events := branchKeptEvents(t, store, run.ID)
	if len(events) != 1 || !strings.Contains(events[0], cancelledWorkBranch) || !strings.Contains(events[0], "502 bad gateway") || !strings.Contains(events[0], "手动删除") {
		t.Fatalf("kept-branch events = %q", events)
	}
}

type unboundGongfengProjects struct{}

func (unboundGongfengProjects) Projects() []domain.Project {
	return []domain.Project{{ID: "p1", OwnerID: 1}}
}
func (unboundGongfengProjects) Project(id string) (domain.Project, bool) {
	return domain.Project{ID: "p1", OwnerID: 1}, id == "p1"
}
func (unboundGongfengProjects) Repositories() []domain.Repository {
	return []domain.Repository{{ID: "repo-1", ProjectID: "p1", Provider: "gongfeng", GongfengProjectID: "group/demo"}}
}
func (unboundGongfengProjects) User(id int64) (domain.User, bool) {
	return domain.User{ID: id, LoginName: "owner"}, true
}
func (unboundGongfengProjects) MCPServers() []domain.MCPServerDefinition { return nil }

// A project without a Gongfeng MCP can never answer the lookup. The branch is
// kept without useless retries, and the run tells a person to remove it.
func TestCancelledRunBranchCleanupReportsUnavailableLookup(t *testing.T) {
	store, eng, run, remote := cancelledBranchEngine(t, func(r *domain.Run) {
		r.Repository.GongfengProjectID = "group/demo"
		r.ExecutionContext.ProjectID = "p1"
	})
	svc := tracker.NewService()
	svc.ConfigureWithStore(domain.SyncConfig{}, unboundGongfengProjects{})
	eng.FindRunBranchMR = svc.FindRunBranchMR

	eng.cleanupRunWorkspace(run.ID)
	eng.reconcileTerminalWorkspaceCleanup()
	eng.cleanupCancelledRunBranches(run)

	if !remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatal("a branch whose review state cannot be read must be kept")
	}
	if pendingBranchRetries(eng) != 0 {
		t.Fatal("a lookup that cannot succeed must not be retried")
	}
	events := branchKeptEvents(t, store, run.ID)
	if len(events) != 1 || !strings.Contains(events[0], "未配置 工蜂 MCP 地址") || !strings.Contains(events[0], "手动删除") {
		t.Fatalf("kept-branch events = %q", events)
	}
}

// Pending retries live in memory; after a restart the sweep takes the runs
// cancelled inside the retry window again.
func TestCancelledRunBranchCleanupRetryResumesAfterRestart(t *testing.T) {
	store, eng, run, remote := cancelledBranchEngine(t)
	eng.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		return domain.DeliveryMR{}, false, errors.New("dial tcp: i/o timeout")
	}
	eng.cleanupRunWorkspace(run.ID)
	if !remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatal("branch deleted before its review state was known")
	}

	restarted := New(store, runtime.NewManager(t.TempDir()))
	lookups := 0
	restarted.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		lookups++
		return domain.DeliveryMR{}, false, nil
	}
	restarted.retryCancelledRunBranches(time.Now().UTC())

	if lookups != 1 || remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatalf("restart did not resume the branch retry: lookups=%d", lookups)
	}

	again := New(store, runtime.NewManager(t.TempDir()))
	again.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		t.Fatal("a settled run must not be taken up again after another restart")
		return domain.DeliveryMR{}, false, nil
	}
	again.retryCancelledRunBranches(time.Now().UTC())
}

// A cancelled run whose branches were settled on the first pass is not
// looked up again after a restart.
func TestCancelledRunBranchRestartSkipsSettledRuns(t *testing.T) {
	store, eng, run, remote := cancelledBranchEngine(t)
	eng.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		return domain.DeliveryMR{URL: "https://github.com/acme/demo/pull/3"}, true, nil
	}
	eng.cleanupRunWorkspace(run.ID)

	restarted := New(store, runtime.NewManager(t.TempDir()))
	restarted.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		t.Fatal("restart looked up a run without a pending retry")
		return domain.DeliveryMR{}, false, nil
	}
	restarted.retryCancelledRunBranches(time.Now().UTC())
	if !remoteHasBranch(t, remote, cancelledWorkBranch) || pendingBranchRetries(restarted) != 0 {
		t.Fatal("restart touched a settled run")
	}
}

// A run that is no longer cancelled, or whose workspace was claimed again,
// is not the run the retry was scheduled for.
func TestCancelledRunBranchRetryDropsRunThatChanged(t *testing.T) {
	store, eng, run, remote := cancelledBranchEngine(t)
	lookups := 0
	eng.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		lookups++
		if lookups == 1 {
			return domain.DeliveryMR{}, false, errors.New("dial tcp: i/o timeout")
		}
		return domain.DeliveryMR{}, false, nil
	}
	eng.cleanupRunWorkspace(run.ID)
	stored, _ := store.RunProgress(run.ID)
	stored.Status = "running"
	if err := store.PutRun(stored); err != nil {
		t.Fatal(err)
	}

	eng.retryCancelledRunBranches(time.Now().UTC().Add(time.Hour))

	if lookups != 1 || !remoteHasBranch(t, remote, cancelledWorkBranch) || pendingBranchRetries(eng) != 0 {
		t.Fatalf("retry touched a run that is no longer cancelled: lookups=%d", lookups)
	}
}

// The lookup runs as the run did: its project and its responsible user's
// GitHub token, not whichever project Owner bound the repository first.
func TestCancelledRunBranchCleanupLooksUpWithRunCredentials(t *testing.T) {
	store, eng, run, remote := cancelledBranchEngine(t, func(r *domain.Run) {
		r.ExecutionContext.ProjectID = "p-run"
		r.ExecutionContext.ResponsibleUserID = 22
	})
	if err := store.PutUser(domain.User{ID: 22, LoginName: "responsible"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveGitHTTPCredential(22, "", domain.GitHTTPCredentialSecret{GitHTTPCredential: domain.GitHTTPCredential{Host: "github.com", Name: "GitHub", Platform: domain.GitPlatformGitHub}, Token: "tok_responsible"}); err != nil {
		t.Fatal(err)
	}
	var asked []domain.BranchMRQuery
	eng.FindRunBranchMR = func(q domain.BranchMRQuery) (domain.DeliveryMR, bool, error) {
		asked = append(asked, q)
		return domain.DeliveryMR{URL: "https://github.com/acme/demo/pull/9"}, true, nil
	}
	eng.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		t.Fatal("the Owner-token lookup must not be used when the run-credential lookup exists")
		return domain.DeliveryMR{}, false, nil
	}

	eng.cleanupRunWorkspace(run.ID)

	if !remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatal("cleanup deleted a branch that backs a PR")
	}
	want := domain.BranchMRQuery{ProjectID: "p-run", RemoteProject: "github:acme/demo", SourceBranch: cancelledWorkBranch, GitToken: "tok_responsible", ResponsibleUserID: 22}
	if len(asked) != 1 || asked[0] != want {
		t.Fatalf("lookup = %+v, want %+v", asked, want)
	}
}
