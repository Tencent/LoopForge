package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

// newBranchRemote builds a bare remote whose master branch has one commit and
// that also carries feature/existing, so a create-mode workspace can be asked
// to reuse a name that is already taken.
func newBranchRemote(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	source, remote := filepath.Join(root, "source"), filepath.Join(root, "remote.git")
	if err := os.MkdirAll(source, 0o700); err != nil {
		t.Fatal(err)
	}
	mustGit(t, source, "init", "-q", "-b", "master")
	mustGit(t, source, "config", "user.email", "test@example.com")
	mustGit(t, source, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(source, "README.md"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustGit(t, source, "add", ".")
	mustGit(t, source, "commit", "-qm", "base")
	mustGit(t, source, "branch", "feature/existing")
	mustGit(t, source, "commit", "--allow-empty", "-qm", "next base")
	mustGit(t, "", "clone", "--bare", source, remote)
	return remote
}

func TestPrepareRepositoryCreatesCallerNamedBranchOnly(t *testing.T) {
	ctx := context.Background()
	remote := newBranchRemote(t)
	base := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, BaseBranch: "master", DefaultBranch: "master"}

	create := base
	create.WorkBranch = "feature/caller-named"
	create.CreateNewWorkBranch = true
	workspace := filepath.Join(t.TempDir(), "workspace")
	if err := prepareRepository(ctx, workspace, create); err != nil {
		t.Fatalf("create a new work branch: %v", err)
	}
	if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(branch) != create.WorkBranch {
		t.Fatalf("work branch = %q, want %q", branch, create.WorkBranch)
	}
	if count, err := gitC(ctx, workspace, "rev-list", "--count", "HEAD"); err != nil || count != "1" {
		t.Fatalf("fresh checkout should have one commit: count=%q err=%v", count, err)
	}
	if _, ok := gitRevParse(ctx, workspace, "origin/"+create.WorkBranch); ok {
		t.Fatal("a new work branch must not be published by the checkout")
	}

	// Reusing a name that already exists remotely is an error, never a silent
	// continuation on someone else's branch.
	existing := base
	existing.WorkBranch = "feature/existing"
	existing.CreateNewWorkBranch = true
	if err := prepareRepository(ctx, filepath.Join(t.TempDir(), "taken"), existing); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("existing remote branch accepted as new: %v", err)
	}

	// Shared baselines are never a work branch, even a freshly named one.
	shared := base
	shared.WorkBranch = "master"
	shared.CreateNewWorkBranch = true
	if err := prepareRepository(ctx, filepath.Join(t.TempDir(), "shared"), shared); err == nil {
		t.Fatal("shared branch accepted as a new work branch")
	}

	// Continuing and creating are mutually exclusive.
	both := existing
	both.RequireExistingWorkBranch = true
	if err := prepareRepository(ctx, filepath.Join(t.TempDir(), "both"), both); err == nil {
		t.Fatal("continue+create accepted")
	}

	// Reusing the checkout keeps the branch this workspace created; the remote
	// copy (if the workspace was pushed) is ours and is not treated as a clash.
	if err := prepareRepository(ctx, workspace, create); err != nil {
		t.Fatalf("resume a created work branch: %v", err)
	}
}

// #80: a cached workspace that has only checked out the base must apply the
// same new-branch contract as a fresh clone when it is resumed.
func TestResumeRejectsRemoteBranchCreatedElsewhere(t *testing.T) {
	ctx := context.Background()
	remote := newBranchRemote(t)
	base := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, BaseBranch: "master", DefaultBranch: "master"}
	workspace := filepath.Join(t.TempDir(), "workspace")
	if err := prepareRepository(ctx, workspace, base); err != nil {
		t.Fatalf("prepare base-only workspace: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("local work\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Someone else publishes the name after the workspace was cached.
	other := filepath.Join(t.TempDir(), "other")
	mustGit(t, "", "clone", "-q", remote, other)
	mustGit(t, other, "config", "user.email", "other@example.com")
	mustGit(t, other, "config", "user.name", "Other")
	mustGit(t, other, "checkout", "-q", "-b", "feature/later")
	if err := os.WriteFile(filepath.Join(other, "theirs.txt"), []byte("not ours\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustGit(t, other, "add", ".")
	mustGit(t, other, "commit", "-qm", "unrelated work")
	mustGit(t, other, "push", "-q", "origin", "feature/later")

	create := base
	create.WorkBranch = "feature/later"
	create.CreateNewWorkBranch = true
	if err := prepareRepository(ctx, workspace, create); err == nil || !strings.Contains(err.Error(), "远端已存在分支") {
		t.Fatalf("resume attached to a remote branch created elsewhere: %v", err)
	}
	if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(branch) == create.WorkBranch {
		t.Fatal("resume switched to the colliding branch")
	}
	if _, err := os.Stat(filepath.Join(workspace, "theirs.txt")); err == nil {
		t.Fatal("resume checked out someone else's files")
	}
	if body, err := os.ReadFile(filepath.Join(workspace, "notes.txt")); err != nil || string(body) != "local work\n" {
		t.Fatalf("resume discarded local work: %q %v", body, err)
	}

	// A fresh name still works on resume, and the branch this workspace then
	// created and pushed is resumed rather than reported as a collision.
	fresh := base
	fresh.WorkBranch = "feature/mine"
	fresh.CreateNewWorkBranch = true
	if err := prepareRepository(ctx, workspace, fresh); err != nil {
		t.Fatalf("resume creating a fresh branch: %v", err)
	}
	mustGit(t, workspace, "config", "user.email", "test@example.com")
	mustGit(t, workspace, "config", "user.name", "Test")
	mustGit(t, workspace, "add", "notes.txt")
	mustGit(t, workspace, "commit", "-qm", "mine")
	mustGit(t, workspace, "push", "-q", "origin", "feature/mine")
	if err := prepareRepository(ctx, workspace, fresh); err != nil {
		t.Fatalf("resume of the branch this workspace created: %v", err)
	}
	if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(branch) != fresh.WorkBranch {
		t.Fatalf("work branch = %q, want %q", branch, fresh.WorkBranch)
	}

	// Continuing an existing branch is unchanged.
	continued := base
	continued.WorkBranch = "feature/later"
	continued.RequireExistingWorkBranch = true
	if err := prepareRepository(ctx, workspace, continued); err != nil {
		t.Fatalf("continue existing branch on resume: %v", err)
	}
	if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(branch) != continued.WorkBranch {
		t.Fatalf("continued branch = %q", branch)
	}
}

// The host cache produces an independent checkout with the same branch scope
// as the normal platform clone.
func TestPrepareRepositoryClonesFromRepositoryCache(t *testing.T) {
	remote := newBranchRemote(t)
	root := t.TempDir()
	ctx := gitwork.WithRepositoryCache(context.Background(), root)
	create := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, BaseBranch: "master", DefaultBranch: "master", WorkBranch: "feature/cached", CreateNewWorkBranch: true}
	workspace := filepath.Join(t.TempDir(), "workspace")
	if err := prepareRepository(ctx, workspace, create); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "repo.git", "objects")); err != nil {
		t.Fatalf("host cache was not used: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".git", "objects", "info", "alternates")); !os.IsNotExist(err) {
		t.Fatalf("checkout depends on the host cache: %v", err)
	}
	if shallow, err := gitwork.IsShallowRepository(ctx, workspace); err != nil || !shallow {
		t.Fatalf("workspace cloned from the bare cache should be shallow: shallow=%t err=%v", shallow, err)
	}
	if origin, _ := gitC(ctx, workspace, "remote", "get-url", "origin"); strings.TrimSpace(origin) != remote {
		t.Fatalf("origin = %q, want %q", origin, remote)
	}
	if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(branch) != create.WorkBranch {
		t.Fatalf("work branch = %q", branch)
	}
	if _, ok := gitRevParse(ctx, workspace, "origin/feature/existing"); ok {
		t.Fatal("platform checkout fetched branches outside its requested ref")
	}
}

func TestPrepareRepositoryFreshCloneUsesFetchedBaseline(t *testing.T) {
	remote := newBranchRemote(t)
	workspace := filepath.Join(t.TempDir(), "workspace")
	fetches := 0
	ctx := gitwork.WithWorkspaceExecutor(t.Context(), func(_ context.Context, dir string, command gitwork.WorkspaceCommand) (string, error) {
		if command.Args[0] == "fetch" {
			fetches++
		}
		return gitwork.RunWorkspaceCommand(t.Context(), dir, command)
	})
	repository := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, BaseBranch: "master"}
	if err := prepareRepository(ctx, workspace, repository); err != nil {
		t.Fatal(err)
	}
	if fetches != 0 {
		t.Fatalf("fresh checkout fetched the baseline again %d times", fetches)
	}
	base, _ := gitRevParse(ctx, workspace, "refs/remotes/origin/master")
	head, _ := gitRevParse(ctx, workspace, "HEAD")
	baseline, err := os.ReadFile(gitwork.BaselinePath(workspace))
	if err != nil || base == "" || head != base || string(baseline) != base {
		t.Fatalf("unexpected checkout baseline: ref=%q HEAD=%q frozen=%q error=%v", base, head, baseline, err)
	}
}

func TestFreshNativeCheckoutSkipsOnlyTheInitialMountCheck(t *testing.T) {
	remote := newBranchRemote(t)
	bin := t.TempDir()
	logPath := filepath.Join(bin, "inspect")
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\necho \"$*\" >> \"$INSPECT_LOG\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("INSPECT_LOG", logPath)

	for _, tc := range []struct {
		name                          string
		native, existing, retry, skip bool
	}{
		{name: "new native", native: true, skip: true},
		{name: "existing native", native: true, existing: true},
		{name: "unknown driver"},
		{name: "retry after failed clone", native: true, retry: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "repo")
			if tc.existing {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "draft"), []byte("keep"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			ctx := t.Context()
			if tc.native {
				ctx = context.WithValue(ctx, nativeCheckoutRootKey{}, root)
			}
			rc := domain.RepositoryContext{RepositoryID: "repo", WorkspaceDir: "repo", CloneURL: remote, BaseBranch: "master", ExplicitBaseBranch: true}
			if tc.retry {
				rc.BaseBranch = "missing"
			}
			if err := os.WriteFile(logPath, nil, 0600); err != nil {
				t.Fatal(err)
			}
			err := prepareRepository(ctx, dir, rc)
			if tc.retry || tc.existing {
				if err == nil {
					t.Fatal("unexpectedly cloned a missing branch or an occupied mount")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if tc.existing {
				if data, err := os.ReadFile(filepath.Join(dir, "draft")); err != nil || string(data) != "keep" {
					t.Fatalf("mounted checkout changed: %q, %v", data, err)
				}
			}
			got, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatal(err)
			}
			want := "inspect agentflow-repo\n"
			if tc.skip {
				want = ""
			}
			if string(got) != want {
				t.Fatalf("Docker commands = %q, want %q", got, want)
			}
		})
	}
}
