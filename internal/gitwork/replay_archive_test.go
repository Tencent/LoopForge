package gitwork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplayArchiveUsesExactCommitOfflineWithoutGitMetadata(t *testing.T) {
	origin, cache, workspace := t.TempDir(), t.TempDir(), t.TempDir()
	cacheTestGit(t, origin, "init", "-q", "-b", "main")
	first := cacheTestCommit(t, origin, "initial")
	cacheTestCommit(t, origin, "future")
	bare := RepositoryCachePath(cache, "repo")
	cacheTestGit(t, origin, "clone", "--bare", "--no-hardlinks", origin, bare)
	if err := os.Rename(origin, origin+"-hidden"); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(origin+"-hidden", origin)
	export := func(sha, dir, remote string) error {
		return ExportReplayTree(t.Context(), cache, "repo", remote, sha, workspace, dir)
	}
	if err := export(first, "snapshot", origin); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(workspace, "snapshot", "initial"))
	if err != nil || string(got) != "initial" {
		t.Fatalf("incorrect snapshot %q %v", got, err)
	}
	for _, name := range []string{".git", "future"} {
		if _, err := os.Stat(filepath.Join(workspace, "snapshot", name)); !os.IsNotExist(err) {
			t.Fatalf("leaked %s", name)
		}
	}
	for _, invalid := range []string{"HEAD", "main", first[:9], strings.Repeat("b", 40), "--help", first + "^"} {
		if err := export(invalid, "new", origin); err == nil {
			t.Fatalf("unsafe revision %q", invalid)
		}
	}
	if export(first, "snapshot", origin) == nil || export(first, "../bad", origin) == nil || export(first, "other", "forged") == nil {
		t.Fatal("accepted existing, escaped or foreign checkout")
	}
}

func TestReplayArchiveRejectsSecretsAndLinks(t *testing.T) {
	for _, file := range []string{".env", "alias"} {
		t.Run(file, func(t *testing.T) {
			origin, cache, workspace := t.TempDir(), t.TempDir(), t.TempDir()
			cacheTestGit(t, origin, "init", "-q", "-b", "main")
			if file == "alias" {
				if err := os.Symlink("../other", filepath.Join(origin, file)); err != nil {
					t.Fatal(err)
				}
				cacheTestGit(t, origin, "add", file)
				cacheTestGit(t, origin, "commit", "-qm", "link")
			} else {
				cacheTestCommit(t, origin, file)
			}
			sha := cacheTestGit(t, origin, "rev-parse", "HEAD")
			cacheTestGit(t, origin, "clone", "--bare", "--no-hardlinks", origin, RepositoryCachePath(cache, "repo"))
			if err := ExportReplayTree(t.Context(), cache, "repo", origin, sha, workspace, "snapshot"); err == nil {
				t.Fatal("unsafe archive accepted")
			}
			if files, _ := os.ReadDir(workspace); len(files) != 0 {
				t.Fatalf("partial export remains %v", files)
			}
		})
	}
}
