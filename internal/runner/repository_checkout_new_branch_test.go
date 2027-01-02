package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

func TestCloneRepositoryCreatesOnlyNewWorkBranch(t *testing.T) {
	remote := bareRemoteWithBaseline(t)
	repo := &domain.RunnerRepository{RepositoryID: "repo", CloneURL: remote, Ref: "master", WorkBranch: "feature/caller", CreateNewWorkBranch: true, ShallowClone: true}
	workspace := t.TempDir()
	if err := cloneRepository(context.Background(), workspace, repo); err != nil {
		t.Fatalf("create new work branch: %v", err)
	}
	if branch := runGitT(t, workspace, "branch", "--show-current"); branch != "feature/caller" {
		t.Fatalf("work branch = %q", branch)
	}
	if shallow := runGitT(t, workspace, "rev-parse", "--is-shallow-repository"); shallow != "true" {
		t.Fatalf("new work branch should be shallow: %s", shallow)
	}
	// Publish it, then ask for the same name as a new branch: the runner must
	// refuse instead of attaching to the branch it just pushed.
	runGitT(t, workspace, "push", "-q", "origin", "feature/caller")
	if err := cloneRepository(context.Background(), t.TempDir(), repo); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("existing remote branch accepted as new: %v", err)
	}
}

func TestCloneRepositoryResumesPublishedGeneratedBranchWithHistory(t *testing.T) {
	remote := bareRemoteWithBaseline(t)
	repository := &domain.RunnerRepository{CloneURL: remote, Ref: "master", WorkBranch: "feature/generated", ShallowClone: true}
	workspace := t.TempDir()
	if err := checkoutRepository(t.Context(), workspace, repository); err != nil {
		t.Fatal(err)
	}
	if shallow := runGitT(t, workspace, "rev-parse", "--is-shallow-repository"); shallow != "true" {
		t.Fatalf("new generated branch should be shallow: %s", shallow)
	}
	runGitT(t, workspace, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-qm", "work")
	runGitT(t, workspace, "push", "-qu", "origin", repository.WorkBranch)
	head := runGitT(t, workspace, "rev-parse", "HEAD")
	if upstream := runGitT(t, workspace, "rev-parse", "@{upstream}"); upstream != head {
		t.Fatalf("push -u left the upstream at %s, want %s", upstream, head)
	}

	rebuilt := t.TempDir()
	if err := checkoutRepository(t.Context(), rebuilt, repository); err != nil {
		t.Fatal(err)
	}
	if got := runGitT(t, rebuilt, "rev-parse", "HEAD"); got != head {
		t.Fatalf("rebuilt checkout lost published work: got %s, want %s", got, head)
	}
	if shallow := runGitT(t, rebuilt, "rev-parse", "--is-shallow-repository"); shallow != "false" {
		t.Fatalf("published work branch should have full history: %s", shallow)
	}
}

func TestCloneRepositoryWithoutShallowDecisionUsesFullHistory(t *testing.T) {
	repository := &domain.RunnerRepository{CloneURL: bareRemoteWithBaseline(t), Ref: "master", WorkBranch: "feature/generated"}
	workspace := t.TempDir()
	if err := checkoutRepository(t.Context(), workspace, repository); err != nil {
		t.Fatal(err)
	}
	if shallow := runGitT(t, workspace, "rev-parse", "--is-shallow-repository"); shallow != "false" {
		t.Fatalf("legacy invocation should use full history: %s", shallow)
	}
}

func TestCheckoutRepositoryFinishesInterruptedShallowClone(t *testing.T) {
	remote := bareRemoteWithBaseline(t)
	workspace := t.TempDir()
	runGitT(t, workspace, "clone", "-q", "--depth=1", "--no-local", "-b", "master", remote, ".")
	repository := &domain.RunnerRepository{CloneURL: remote, Ref: "master", WorkBranch: "feature/generated"}
	if err := checkoutRepository(t.Context(), workspace, repository); err != nil {
		t.Fatal(err)
	}
	if branch := runGitT(t, workspace, "branch", "--show-current"); branch != repository.WorkBranch {
		t.Fatalf("checkout left on %s, want %s", branch, repository.WorkBranch)
	}
	if spec := runGitT(t, workspace, "config", "--get", "remote.origin.fetch"); spec != "+refs/heads/*:refs/remotes/origin/*" {
		t.Fatalf("checkout kept the narrow fetch refspec: %s", spec)
	}
}

// The runner uses its cache and produces an independent checkout. A branch
// the repository lacks still fails after the direct clone fallback.
func TestCloneRepositoryStartsFromRepositoryCache(t *testing.T) {
	remote := bareRemoteWithBaseline(t)
	root := t.TempDir()
	ctx := gitwork.WithRepositoryCache(context.Background(), root)
	repo := &domain.RunnerRepository{RepositoryID: "repo", CloneURL: remote, Ref: "master", WorkBranch: "feature/cached", CreateNewWorkBranch: true, ShallowClone: true}
	workspace := t.TempDir()
	if err := cloneRepository(ctx, workspace, repo); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "repo.git", "objects")); err != nil {
		t.Fatalf("host cache was not used: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".git", "objects", "info", "alternates")); !os.IsNotExist(err) {
		t.Fatalf("checkout depends on the host cache: %v", err)
	}
	if shallow := runGitT(t, workspace, "rev-parse", "--is-shallow-repository"); shallow != "true" {
		t.Fatalf("workspace cloned from the bare cache should be shallow: %s", shallow)
	}
	if origin := runGitT(t, workspace, "remote", "get-url", "origin"); origin != remote {
		t.Fatalf("origin = %q, want %q", origin, remote)
	}
	if branch := runGitT(t, workspace, "branch", "--show-current"); branch != "feature/cached" {
		t.Fatalf("work branch = %q", branch)
	}
	missing := &domain.RunnerRepository{RepositoryID: "repo", CloneURL: remote, Ref: "no-such-branch"}
	if err := cloneRepository(ctx, t.TempDir(), missing); err == nil {
		t.Fatal("missing branch cloned")
	}
}

func TestExplicitBaseBranchCreatesFromReleaseHead(t *testing.T) {
	remote := bareRemoteWithBaseline(t)
	source := t.TempDir()
	runGitT(t, source, "clone", "-q", remote, ".")
	runGitT(t, source, "switch", "-c", "release/1.0")
	runGitT(t, source, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-m", "release only")
	releaseHead := runGitT(t, source, "rev-parse", "HEAD")
	runGitT(t, source, "push", "-q", "origin", "release/1.0")
	runGitT(t, source, "tag", "tag-only")
	runGitT(t, source, "push", "-q", "origin", "tag-only")

	for _, cached := range []bool{false, true} {
		workspace := t.TempDir()
		if cached {
			runGitT(t, workspace, "clone", "-q", "--single-branch", "-b", "master", remote, ".")
		}
		repository := &domain.RunnerRepository{CloneURL: remote, Ref: "release/1.0", WorkBranch: "fix/issue", ExplicitBaseBranch: true, CreateNewWorkBranch: true, ShallowClone: true}
		if err := checkoutRepositoryForPreparation(context.Background(), workspace, repository, false); err != nil {
			t.Fatal(err)
		}
		if head := runGitT(t, workspace, "rev-parse", "HEAD"); head != releaseHead {
			t.Fatalf("cached=%t: work branch starts at %s, want %s", cached, head, releaseHead)
		}
		if branch := runGitT(t, workspace, "branch", "--show-current"); branch != "fix/issue" {
			t.Fatalf("cached=%t: work branch = %s", cached, branch)
		}
	}
	repository := &domain.RunnerRepository{CloneURL: remote, Ref: "tag-only", WorkBranch: "fix/issue", ExplicitBaseBranch: true, CreateNewWorkBranch: true}
	if err := checkoutRepositoryForPreparation(context.Background(), t.TempDir(), repository, false); err == nil || !strings.Contains(err.Error(), "tag-only") {
		t.Fatalf("a Git tag must not be accepted as a base branch: %v", err)
	}
}
