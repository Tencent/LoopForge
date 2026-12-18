package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

func undeliveredGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// undeliveredCheckout clones a pushed repository into workspace/dir, the way
// a LOOP checkout starts on the base branch.
func undeliveredCheckout(t *testing.T, workspace, dir string) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "remote.git")
	seed := t.TempDir()
	undeliveredGit(t, t.TempDir(), "init", "--bare", "-b", "main", remote)
	undeliveredGit(t, seed, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(seed, "index.html"), []byte("<h1>old</h1>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	undeliveredGit(t, seed, "add", ".")
	undeliveredGit(t, seed, "commit", "-m", "init")
	undeliveredGit(t, seed, "push", remote, "main")
	checkout := filepath.Join(workspace, dir)
	undeliveredGit(t, workspace, "clone", remote, checkout)
	return checkout
}

func putUndeliveredRun(t *testing.T, e *Engine, put func(domain.Run) error, repos ...domain.RepositoryContext) domain.Run {
	t.Helper()
	now := time.Now().UTC()
	run := domain.Run{ID: "run-undelivered-" + strings.ReplaceAll(t.Name(), "/", "-"), WorkflowID: "wf", Status: "running", CreatedAt: now, UpdatedAt: now,
		Repositories: repos, Nodes: map[string]*domain.NodeRun{"deliver": {NodeID: "deliver", Status: "succeeded", Attempt: 1}}}
	if err := put(run); err != nil {
		t.Fatal(err)
	}
	return run
}

func TestArchiveUndeliveredWorkKeepsDiffAndWarns(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	workspace := t.TempDir()
	web := undeliveredCheckout(t, workspace, "web")
	undeliveredCheckout(t, workspace, "docs")
	if err := os.WriteFile(filepath.Join(web, "index.html"), []byte("<h1>new</h1>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(web, "app.js"), []byte("console.log(1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run := putUndeliveredRun(t, e, s.PutRun,
		domain.RepositoryContext{RepositoryID: "repo-web", Name: "web", CloneURL: "https://example.com/web.git", WorkspaceDir: "web"},
		domain.RepositoryContext{RepositoryID: "repo-docs", Name: "docs", CloneURL: "https://example.com/docs.git", WorkspaceDir: "docs"},
	)

	e.archiveUndeliveredWork(run, workspace)

	got, ok := s.Run(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	var artifacts []domain.Artifact
	for _, a := range got.Artifacts {
		if a.Name == undeliveredChangesArtifact {
			artifacts = append(artifacts, a)
		}
	}
	if len(artifacts) != 1 {
		t.Fatalf("undelivered artifacts = %+v, want one for the dirty repository", artifacts)
	}
	a := artifacts[0]
	if a.NodeID != "deliver" || a.Attempt != 1 || got.ArtifactIsStale(a) || a.RepositoryDir != "web" || a.Path != "undelivered-web.patch" || a.MediaType != "text/x-diff" {
		t.Fatalf("artifact metadata = %+v", a)
	}
	if !strings.Contains(a.Content, "+<h1>new</h1>") || !strings.Contains(a.Content, "+console.log(1)") {
		t.Fatalf("artifact is not the full diff:\n%s", a.Content)
	}
	var warning string
	for _, ev := range got.Events {
		if ev.Type == domain.RunEventUndeliveredChanges {
			warning = ev.Message
		}
	}
	head, err := exec.Command("git", "-C", web, "rev-parse", "--short=12", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	base := "origin/main 上的提交 " + strings.TrimSpace(string(head))
	for _, want := range []string{"仓库 web 有 2 个文件改动", "app.js", "index.html", base, "任选其一", undeliveredChangesArtifact, "恢复工作区"} {
		if !strings.Contains(warning, want) {
			t.Fatalf("warning %q missing %q", warning, want)
		}
	}
	if strings.Contains(warning, "docs") {
		t.Fatalf("clean repository reported: %q", warning)
	}

	// The archived diff restores the work on a fresh clone.
	patch := filepath.Join(t.TempDir(), "undelivered.patch")
	if err := os.WriteFile(patch, []byte(a.Content), 0o644); err != nil {
		t.Fatal(err)
	}
	fresh := undeliveredCheckout(t, t.TempDir(), "fresh")
	undeliveredGit(t, fresh, "apply", patch)
	if raw, _ := os.ReadFile(filepath.Join(fresh, "app.js")); string(raw) != "console.log(1)\n" {
		t.Fatalf("app.js after apply = %q", raw)
	}
}

func TestArchiveUndeliveredWorkSilentWhenDelivered(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	workspace := t.TempDir()
	web := undeliveredCheckout(t, workspace, "web")
	readOnly := undeliveredCheckout(t, workspace, "ref")
	if err := os.WriteFile(filepath.Join(readOnly, "scratch.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	undeliveredGit(t, web, "checkout", "-b", "agentflow/issue-1")
	if err := os.WriteFile(filepath.Join(web, "app.js"), []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	undeliveredGit(t, web, "add", ".")
	undeliveredGit(t, web, "commit", "-m", "deliver")
	undeliveredGit(t, web, "push", "-u", "origin", "agentflow/issue-1")
	run := putUndeliveredRun(t, e, s.PutRun,
		domain.RepositoryContext{RepositoryID: "repo-web", Name: "web", CloneURL: "https://example.com/web.git", WorkspaceDir: "web"},
		domain.RepositoryContext{RepositoryID: "repo-ref", Name: "ref", CloneURL: "https://example.com/ref.git", WorkspaceDir: "ref", ReadOnly: true},
	)

	e.archiveUndeliveredWork(run, workspace)

	got, ok := s.Run(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	for _, a := range got.Artifacts {
		if a.Name == undeliveredChangesArtifact {
			t.Fatalf("pushed work archived as undelivered: %+v", a)
		}
	}
	for _, ev := range got.Events {
		if ev.Type == domain.RunEventUndeliveredChanges {
			t.Fatalf("pushed work warned: %q", ev.Message)
		}
	}
}

func TestArchiveUndeliveredWorkWarnsInRunLanguage(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	workspace := t.TempDir()
	web := undeliveredCheckout(t, workspace, "web")
	if err := os.WriteFile(filepath.Join(web, "app.js"), []byte("console.log(1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run := putUndeliveredRun(t, e, func(r domain.Run) error {
		r.ExecutionContext.Language = "en"
		return s.PutRun(r)
	}, domain.RepositoryContext{RepositoryID: "repo-web", Name: "web", CloneURL: "https://example.com/web.git", WorkspaceDir: "web"})
	run.ExecutionContext.Language = "en"

	e.archiveUndeliveredWork(run, workspace)

	got, ok := s.Run(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	var warning string
	for _, ev := range got.Events {
		if ev.Type == domain.RunEventUndeliveredChanges {
			warning = ev.Message
		}
	}
	for _, want := range []string{"repository web has 1 changed files", "app.js", "on origin/main: git checkout", undeliveredChangesArtifact, "Restore workspace"} {
		if !strings.Contains(warning, want) {
			t.Fatalf("warning %q missing %q", warning, want)
		}
	}
	if locale.ContainsHan(warning) {
		t.Fatalf("English run got a Chinese warning: %q", warning)
	}
}
