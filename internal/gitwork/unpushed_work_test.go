package gitwork

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestUnpushedWork(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	source, remote, checkout := filepath.Join(root, "source"), filepath.Join(root, "remote.git"), filepath.Join(root, "checkout")
	if err := os.Mkdir(source, 0o700); err != nil {
		t.Fatal(err)
	}
	workBranchGit(t, source, "init", "-q", "-b", "main")
	write := func(dir, name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(source, "app.js", "base\n")
	workBranchGit(t, source, "add", ".")
	workBranchGit(t, source, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "base")
	workBranchGit(t, root, "clone", "-q", "--bare", source, remote)
	workBranchGit(t, root, "clone", "-q", "--single-branch", "--branch", "main", remote, checkout)
	workBranchGit(t, checkout, "checkout", "-q", "-b", "feature/fix")

	check := func(wantFiles []string, wantCommits int) {
		t.Helper()
		files, commits, err := UnpushedWork(ctx, checkout, "feature/fix")
		if err != nil || !reflect.DeepEqual(files, wantFiles) || commits != wantCommits {
			t.Fatalf("UnpushedWork = %q, %d, %v; want %q, %d", files, commits, err, wantFiles, wantCommits)
		}
	}
	check(nil, 0)

	write(checkout, "app.js", "fixed\n")
	write(checkout, "src/new page.js", "new\n")
	write(checkout, "fix-report.md", "report\n")
	write(checkout, ".agentflow/gate.json", "{}\n")
	write(checkout, "node_modules/x/index.js", "dep\n")
	check([]string{"src/new page.js", "app.js"}, 0)

	workBranchGit(t, checkout, "add", "app.js", "src")
	workBranchGit(t, checkout, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "fix")
	check(nil, 1)

	// The single-branch clone's fetch refspec gives no tracking ref for the
	// pushed work branch, so only origin can tell it was pushed.
	workBranchGit(t, checkout, "push", "-q", "origin", "HEAD")
	if _, ok := RevParse(ctx, checkout, "refs/remotes/origin/feature/fix"); ok {
		t.Fatal("fixture unexpectedly has a tracking ref for the work branch")
	}
	check(nil, 0)
}
