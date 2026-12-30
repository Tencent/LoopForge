package runner

import (
	"context"
	"errors"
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

func TestCheckoutSameRunPushedBranchOnFreshAndCachedCheckouts(t *testing.T) {
	remote := bareRemoteWithBaseline(t)
	firstWS := t.TempDir()
	inv := &domain.RunnerInvocation{
		Repositories: []domain.RunnerRepository{{
			RepositoryID:        "repo-a",
			Name:                "app",
			CloneURL:            remote,
			Ref:                 "master",
			WorkBranch:          "feature/same-run",
			CreateNewWorkBranch: true,
			ShallowClone:        true,
			Dir:                 "app",
		}},
	}
	initialHeads := snapshotWorkBranchHeads(inv)
	if err := checkoutInvocationRepositories(context.Background(), firstWS, inv); err != nil {
		t.Fatalf("initial checkout: %v", err)
	}
	if !inv.Repositories[0].WorkBranchEstablished {
		t.Fatal("expected WorkBranchEstablished to be set after initial checkout")
	}
	appDir := filepath.Join(firstWS, "app")
	if err := os.WriteFile(filepath.Join(appDir, "step1.txt"), []byte("from mr\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitT(t, appDir, "add", "step1.txt")
	runGitT(t, appDir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "step1")
	firstSHA := runGitT(t, appDir, "rev-parse", "HEAD")
	runGitT(t, appDir, "push", "-u", "-q", "origin", "feature/same-run")

	// Advance master remotely so resuming must check out the pushed branch head, not base.
	advanceCheckoutRemote(t, remote)

	// Collect outputs even when ReportOutputs is false (e.g. failure after push).
	out := applyWorkBranchOutputs(firstWS, inv, initialHeads, collectTaskOutputs(firstWS, inv))
	if out == nil || len(out.WorkBranches) != 1 {
		t.Fatalf("expected 1 work-branch state, got %+v", out)
	}
	gotState := out.WorkBranches[0]
	if !gotState.WorkBranchEstablished || gotState.WorkBranchHead != firstSHA || gotState.Dir != "app" || gotState.WorkBranch != "feature/same-run" {
		t.Fatalf("unexpected work-branch state: %+v (want sha %s)", gotState, firstSHA)
	}

	// Downstream node runs on a brand-new checkout missing local refs/heads/feature/same-run.
	for _, attempt := range []string{"fresh-deliver", "retry-deliver"} {
		deliverWS := t.TempDir()
		deliverInv := &domain.RunnerInvocation{
			Repositories: []domain.RunnerRepository{{
				RepositoryID:          "repo-a",
				Name:                  "app",
				CloneURL:              remote,
				Ref:                   "master",
				WorkBranch:            "feature/same-run",
				CreateNewWorkBranch:   true,
				WorkBranchEstablished: gotState.WorkBranchEstablished,
				WorkBranchHead:        gotState.WorkBranchHead,
				ShallowClone:          true,
				Dir:                   "app",
			}},
		}
		deliverInitial := snapshotWorkBranchHeads(deliverInv)
		if err := checkoutInvocationRepositories(context.Background(), deliverWS, deliverInv); err != nil {
			t.Fatalf("%s checkout failed: %v", attempt, err)
		}
		deliverDir := filepath.Join(deliverWS, "app")
		if branch := runGitT(t, deliverDir, "branch", "--show-current"); branch != "feature/same-run" {
			t.Fatalf("%s branch = %q", attempt, branch)
		}
		if head := runGitT(t, deliverDir, "rev-parse", "HEAD"); head != firstSHA {
			t.Fatalf("%s HEAD = %q, want %q", attempt, head, firstSHA)
		}
		// Without a new push, unchanged HEAD is omitted so parallel siblings cannot regress a newer head.
		unchanged := collectWorkBranchStates(deliverWS, deliverInv, deliverInitial)
		if len(unchanged) != 1 || unchanged[0].WorkBranchHead != "" {
			t.Fatalf("%s expected empty WorkBranchHead when unchanged, got %+v", attempt, unchanged)
		}
	}

	// Cached checkout missing the local branch resumes cleanly with matching provenance.
	cachedWS := t.TempDir()
	runGitT(t, cachedWS, "clone", "-q", "--single-branch", "-b", "master", remote, ".")
	cachedRepo := &domain.RunnerRepository{
		RepositoryID:          "repo-a",
		Name:                  "app",
		CloneURL:              remote,
		Ref:                   "master",
		WorkBranch:            "feature/same-run",
		CreateNewWorkBranch:   true,
		WorkBranchEstablished: true,
		WorkBranchHead:        firstSHA,
	}
	if err := checkoutRepositoryForPreparation(context.Background(), cachedWS, cachedRepo, false); err != nil {
		t.Fatalf("cached checkout with matching provenance failed: %v", err)
	}
	if head := runGitT(t, cachedWS, "rev-parse", "HEAD"); head != firstSHA {
		t.Fatalf("cached HEAD = %q, want %q", head, firstSHA)
	}

	// Pushing a second commit advances the reported head.
	if err := os.WriteFile(filepath.Join(cachedWS, "step2.txt"), []byte("from deliver\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitT(t, cachedWS, "add", "step2.txt")
	runGitT(t, cachedWS, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "step2")
	secondSHA := runGitT(t, cachedWS, "rev-parse", "HEAD")
	runGitT(t, cachedWS, "push", "-q", "origin", "feature/same-run")
	advancedInv := &domain.RunnerInvocation{Repositories: []domain.RunnerRepository{*cachedRepo}}
	advanced := collectWorkBranchStates(cachedWS, advancedInv, []string{firstSHA})
	if len(advanced) != 1 || advanced[0].WorkBranchHead != secondSHA {
		t.Fatalf("expected advanced head %s, got %+v", secondSHA, advanced)
	}

	// PreserveCheckout with missing local branch also honors provenance.
	preserveWS := t.TempDir()
	runGitT(t, preserveWS, "clone", "-q", remote, ".")
	preserveCtx := gitwork.WithWorkspaceExecutor(context.Background(), func(_ context.Context, dir string, command gitwork.WorkspaceCommand) (string, error) {
		return gitwork.RunWorkspaceCommand(context.Background(), dir, command)
	})
	preserveRepo := *cachedRepo
	preserveRepo.PreserveCheckout = true
	preserveRepo.WorkBranchHead = secondSHA
	if err := checkoutRepositoryForPreparation(preserveCtx, preserveWS, &preserveRepo, false); err != nil {
		t.Fatalf("preserve checkout failed: %v", err)
	}
	if head := runGitT(t, preserveWS, "rev-parse", "HEAD"); head != secondSHA {
		t.Fatalf("preserve HEAD = %q, want %q", head, secondSHA)
	}

	// Diverged remote SHA fails closed without attaching.
	divergedRepo := *cachedRepo
	divergedRepo.WorkBranchHead = firstSHA // remote is now at secondSHA
	divergedWS := t.TempDir()
	if err := checkoutRepositoryForPreparation(context.Background(), divergedWS, &divergedRepo, false); !errors.Is(err, gitwork.ErrWorkBranchDiverged) {
		t.Fatalf("diverged checkout error = %v, want ErrWorkBranchDiverged", err)
	}
	if branch := runGitT(t, divergedWS, "branch", "--show-current"); branch == divergedRepo.WorkBranch {
		t.Fatal("diverged checkout attached to work branch")
	}

	// Empty WorkBranchHead (legacy runner) fails closed with ErrWorkBranchExists.
	legacyRepo := *cachedRepo
	legacyRepo.WorkBranchHead = ""
	if err := checkoutRepositoryForPreparation(context.Background(), t.TempDir(), &legacyRepo, false); !errors.Is(err, gitwork.ErrWorkBranchExists) {
		t.Fatalf("empty WorkBranchHead error = %v, want ErrWorkBranchExists", err)
	}
}

func TestCheckoutMultiRepoPartialPushPreservesEstablishedRepo(t *testing.T) {
	remoteA := bareRemoteWithBaseline(t)
	remoteB := bareRemoteWithBaseline(t)

	// Push repo A's branch as part of this run.
	pubA := t.TempDir()
	runGitT(t, pubA, "clone", "-q", remoteA, ".")
	runGitT(t, pubA, "checkout", "-q", "-b", "feature/multi")
	runGitT(t, pubA, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-qm", "repo-a")
	shaA := runGitT(t, pubA, "rev-parse", "HEAD")
	runGitT(t, pubA, "push", "-q", "origin", "feature/multi")

	// Externally create a colliding branch on repo B.
	pubB := t.TempDir()
	runGitT(t, pubB, "clone", "-q", remoteB, ".")
	runGitT(t, pubB, "checkout", "-q", "-b", "feature/multi")
	runGitT(t, pubB, "-c", "user.name=Other", "-c", "user.email=other@example.com", "commit", "--allow-empty", "-qm", "external-b")
	runGitT(t, pubB, "push", "-q", "origin", "feature/multi")

	workspace := t.TempDir()
	inv := &domain.RunnerInvocation{
		Repositories: []domain.RunnerRepository{
			{RepositoryID: "repo-a", Name: "a", CloneURL: remoteA, Ref: "master", WorkBranch: "feature/multi", CreateNewWorkBranch: true, WorkBranchEstablished: true, WorkBranchHead: shaA, Dir: "a"},
			{RepositoryID: "repo-b", Name: "b", CloneURL: remoteB, Ref: "master", WorkBranch: "feature/multi", CreateNewWorkBranch: true, Dir: "b"},
		},
	}
	err := checkoutInvocationRepositories(context.Background(), workspace, inv)
	if !errors.Is(err, gitwork.ErrWorkBranchExists) {
		t.Fatalf("expected repo-b collision error, got %v", err)
	}
	if !inv.Repositories[0].WorkBranchEstablished || inv.Repositories[1].WorkBranchEstablished {
		t.Fatalf("unexpected established flags: repoA=%t repoB=%t", inv.Repositories[0].WorkBranchEstablished, inv.Repositories[1].WorkBranchEstablished)
	}
	if head := runGitT(t, filepath.Join(workspace, "a"), "rev-parse", "HEAD"); head != shaA {
		t.Fatalf("repo-a HEAD = %q, want %q", head, shaA)
	}
	states := collectWorkBranchStates(workspace, inv, nil)
	if len(states) != 1 || states[0].RepositoryID != "repo-a" || states[0].WorkBranchHead != shaA {
		t.Fatalf("unexpected partial provenance states: %+v", states)
	}
}

func TestSyncTaskWorkBranchesReportsCreateProvenanceOnPartialFailure(t *testing.T) {
	remoteA := bareRemoteWithBaseline(t)
	remoteB := bareRemoteWithBaseline(t)
	workspace := t.TempDir()
	dirA := filepath.Join(workspace, "a")
	dirB := filepath.Join(workspace, "b")
	runGitT(t, workspace, "clone", "-q", remoteA, dirA)
	runGitT(t, dirA, "checkout", "-q", "-b", "feature/sync")
	if err := os.WriteFile(filepath.Join(dirA, "a.txt"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitT(t, dirA, "add", "a.txt")
	runGitT(t, dirA, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "a")
	shaA := runGitT(t, dirA, "rev-parse", "HEAD")

	// Repo B has changes on the wrong branch, so RequireOnWorkBranch fails after Repo A pushes.
	runGitT(t, workspace, "clone", "-q", remoteB, dirB)
	if err := os.WriteFile(filepath.Join(dirB, "b.txt"), []byte("b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	inv := &domain.RunnerInvocation{
		Repositories: []domain.RunnerRepository{
			{RepositoryID: "repo-a", Name: "a", CloneURL: remoteA, Ref: "master", WorkBranch: "feature/sync", CreateNewWorkBranch: true, SyncWorkBranch: true, Dir: "a"},
			{RepositoryID: "repo-b", Name: "b", CloneURL: remoteB, Ref: "master", WorkBranch: "feature/sync", CreateNewWorkBranch: true, SyncWorkBranch: true, Dir: "b"},
		},
	}
	heads, states, err := syncTaskWorkBranchesWithState(context.Background(), workspace, inv, true, "sync")
	if err == nil {
		t.Fatal("expected repo-b push failure")
	}
	if len(heads) != 1 || heads[0].Head != shaA {
		t.Fatalf("heads = %+v, want repo-a %s", heads, shaA)
	}
	if len(states) != 1 || !states[0].WorkBranchEstablished || states[0].WorkBranchHead != shaA || states[0].Dir != "a" {
		t.Fatalf("states = %+v, want repo-a %s", states, shaA)
	}
}
