package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/procwatch"
)

func TestRunnerCloneFromRepositoryCachePropagatesAuthError(t *testing.T) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	origin := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command(gitBin, append([]string{"-C", origin}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	runGit("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(origin, "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit("add", "a.txt")
	runGit("commit", "-q", "-m", "init")

	if err := gitwork.CloneFromRepositoryCache(context.Background(), root, "repo-1", "file://"+origin, "main", t.TempDir(), gitwork.CloneOptions{}, procwatch.Options{}); err != nil {
		t.Fatal(err)
	}

	bin := t.TempDir()
	script := `#!/bin/sh
case "$*" in
  *" fetch --progress "*)
    echo "fatal: Authentication failed for 'https://git.example.com/repo.git/'" >&2
    exit 128
    ;;
esac
exec "$LOOPFORGE_TEST_REAL_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOOPFORGE_TEST_REAL_GIT", gitBin)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	ctx := gitwork.WithRepositoryCache(context.Background(), root)
	cached, err := cloneFromRepositoryCache(ctx, t.TempDir(), &domain.RunnerRepository{
		RepositoryID: "repo-1",
		CloneURL:     "file://" + origin,
		Ref:          "main",
	}, gitwork.CloneOptions{}, procwatch.Options{})
	if cached {
		t.Fatalf("cached = true, want false")
	}
	if err == nil || !gitwork.IsAuthError(err) {
		t.Fatalf("err = %v, want auth error", err)
	}
}
