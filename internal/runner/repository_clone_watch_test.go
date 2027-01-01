package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/procwatch"
)

// installFakeRunnerClone puts a git first on PATH whose `clone` runs
// cloneScript; every other git command goes to the real git.
func installFakeRunnerClone(t *testing.T, cloneScript string) {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	bin := t.TempDir()
	script := "#!/bin/sh\nfor a in \"$@\"; do\n  if [ \"$a\" = clone ]; then\n" + cloneScript + "\n  fi\ndone\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// Issue #124 on an execution machine: the clone ran with --quiet and a fixed
// 10 minute limit, so a hung transfer held preparation for the full 10 minutes
// and the error said only "signal: killed".
func TestRunnerCloneStopsAStalledTransferAndKeepsItsLastOutput(t *testing.T) {
	t.Setenv(gitwork.CloneStallEnv, "2s")
	const token = "tok-runner-secret"
	installFakeRunnerClone(t, `    echo "Receiving objects:  27% (270/1000), 2.70 MiB | 30.00 KiB/s https://x:`+token+`@github.com/a.git" >&2
    exec sleep 60`)
	repo := &domain.RunnerRepository{Name: "web", CloneURL: "https://git.example.invalid/team/web.git", GitToken: token}
	started := time.Now()
	err := cloneRepository(context.Background(), t.TempDir(), repo)
	if elapsed := time.Since(started); elapsed > 6*time.Second {
		t.Fatalf("stalled clone held preparation for %s", elapsed)
	}
	if !procwatch.Stopped(err) || !strings.Contains(err.Error(), "克隆仓库 web 已 2s 没有任何输出") || !strings.Contains(err.Error(), gitwork.CloneStallEnv) {
		t.Fatalf("stall not explained: %v", err)
	}
	if !strings.Contains(err.Error(), "Receiving objects:  27%") {
		t.Fatalf("error lacks git's last output: %v", err)
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("error leaked the token: %v", err)
	}
}

func TestRunnerCloneKeepsItsTotalLimitConfigurable(t *testing.T) {
	if got := runnerCloneWatch(&domain.RunnerRepository{CloneURL: "https://github.com/Tencent/LoopForge.git"}); got.Timeout != 10*time.Minute || got.Stall != 5*time.Minute || got.Label != "克隆仓库 LoopForge" {
		t.Fatalf("defaults = %+v", got)
	}
	t.Setenv(gitwork.CloneTimeoutEnv, "500ms")
	installFakeRunnerClone(t, `    while :; do echo "Receiving objects: 1%" >&2; sleep 0.05; done`)
	err := cloneRepository(context.Background(), t.TempDir(), &domain.RunnerRepository{Name: "web", CloneURL: "https://git.example.invalid/team/web.git"})
	if !procwatch.Stopped(err) || !strings.Contains(err.Error(), "超过 500ms 仍未完成") || !strings.Contains(err.Error(), gitwork.CloneTimeoutEnv) {
		t.Fatalf("err = %v", err)
	}
}

func TestRunnerCloneFallsBackWhenDepthIsUnsupported(t *testing.T) {
	remote := bareRemoteWithBaseline(t)
	installFakeRunnerClone(t, `    for flag in "$@"; do
      if [ "$flag" = "--depth=1" ]; then
        echo "fatal: dumb http transport does not support shallow capabilities" >&2
        exit 128
      fi
    done
    break`)
	workspace := t.TempDir()
	repository := &domain.RunnerRepository{CloneURL: remote, Ref: "master", WorkBranch: "feature/generated", ShallowClone: true}
	if err := cloneRepository(t.Context(), workspace, repository); err != nil {
		t.Fatal(err)
	}
	if shallow := runGitT(t, workspace, "rev-parse", "--is-shallow-repository"); shallow != "false" {
		t.Fatalf("fallback checkout should have full history: %s", shallow)
	}
}

func TestRunnerRepositoryCacheDoesNotRetryAStoppedTransfer(t *testing.T) {
	t.Setenv(gitwork.CloneTimeoutEnv, "500ms")
	installFakeRunnerClone(t, `    exec sleep 60`)
	// The shared timeout starts before Git is spawned. Count each dispatch
	// synchronously, since a busy host can kill the shell before its first
	// write. Keep the actual child process and its original watchdog.
	var calls [][]string
	ctx := gitwork.WithWorkspaceExecutor(t.Context(), func(ctx context.Context, dir string, cmd gitwork.WorkspaceCommand) (string, error) {
		if cmd.Watch == nil {
			t.Fatalf("unwatched Git command: %v", cmd.Args)
		}
		calls = append(calls, cmd.Args)
		return gitwork.Watch(gitwork.WithWorkspaceExecutor(ctx, nil), dir, *cmd.Watch, cmd.Args...)
	})
	ctx = gitwork.WithRepositoryCache(ctx, t.TempDir())
	repo := &domain.RunnerRepository{RepositoryID: "web", Ref: "main", CloneURL: "https://git.example.invalid/team/web.git"}
	err := cloneRepository(ctx, t.TempDir(), repo)
	if !procwatch.Stopped(err) || !strings.Contains(err.Error(), gitwork.CloneTimeoutEnv) {
		t.Fatalf("want clone timeout, got %v", err)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != -1 {
		t.Fatalf("want a terminated clone process, got %v", err)
	}
	if len(calls) != 1 || len(calls[0]) == 0 || calls[0][0] != "clone" || !slices.Contains(calls[0], "--bare") {
		t.Fatalf("want exactly one bare clone, got %v", calls)
	}
}
