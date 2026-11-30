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
func putCancelledRun(t *testing.T, store *repo.Store, remote, mrBody string) domain.Run {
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
	eng.FindBranchMR = func(project, branch string) (domain.DeliveryMR, bool, error) {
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
	eng.FindBranchMR = func(project, branch string) (domain.DeliveryMR, bool, error) {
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
	eng.FindBranchMR = func(project, branch string) (domain.DeliveryMR, bool, error) {
		return domain.DeliveryMR{}, false, errors.New("github: 502 bad gateway")
	}

	eng.cleanupCancelledRunBranches(run)

	if !remoteHasBranch(t, remote, cancelledWorkBranch) {
		t.Fatal("an unknown review state must not be treated as no review")
	}
}
