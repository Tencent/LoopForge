package engine

// TEMPORARY endpoint-level probe for PR #1785. ZZ_ENDPOINTS names the
// instance built from this code. The probe mirrors planIssueDispatch +
// PreflightSOPRun + StartWithRepositoriesContext with the platform's real
// wiring. Not part of the PR.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func zzGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := args
	if dir != "" {
		full = append([]string{"-C", dir}, args...)
	}
	out, err := exec.Command("git", full...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v: %s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestZZPR1785Endpoint(t *testing.T) {
	base := strings.TrimSpace(os.Getenv("ZZ_ENDPOINTS"))
	url := strings.TrimSpace(os.Getenv("ZZ_GIT_URL"))
	token := strings.TrimSpace(os.Getenv("ZZ_GIT_TOKEN"))
	wsRoot := strings.TrimSpace(os.Getenv("ZZ_WS_ROOT"))
	tag := strings.TrimSpace(os.Getenv("ZZ_TAG"))
	if base == "" || url == "" || token == "" || wsRoot == "" || tag == "" {
		t.Skip("ZZ_ENDPOINTS / ZZ_GIT_URL / ZZ_GIT_TOKEN / ZZ_WS_ROOT / ZZ_TAG not set")
	}
	t.Setenv("AGENTFLOW_SESSION_SECRET", "zz-probe-session-secret")
	basic := "https://x-access-token:" + token + "@" + strings.TrimPrefix(url, "https://")
	root := t.TempDir()
	src := filepath.Join(root, "src")
	zzGit(t, "", "clone", "-q", basic, src)
	zzGit(t, src, "config", "user.email", "probe@example.com")
	zzGit(t, src, "config", "user.name", "probe")
	os.RemoveAll(wsRoot)
	os.MkdirAll(wsRoot, 0o755)
	if err := runtime.SetRepositoryCacheRoot(wsRoot); err != nil {
		t.Fatal(err)
	}
	eng := zzNewEngine(t)
	if r, ok := eng.repo.Repository("zz-gh"); ok {
		_ = r
	}
	ctx := context.Background()

	start := func(n int) domain.Run {
		t.Helper()
		rc := domain.RepositoryContext{
			RepositoryID: "zz-gh", Name: "zz", Provider: "github", CloneURL: url,
			DefaultBranch: "main", BaseBranch: "main", WorkBranch: fmt.Sprintf("codex/%s-run%d", tag, n),
		}
		repos := []domain.RepositoryContext{rc}
		domain.AssignRepositoryDirs(repos)
		ec := domain.TelemetryContext{ProjectID: "proj-stale-1785", ResponsibleUserID: 900001, ExecutionMode: "cloud"}
		pre, err := eng.PreflightSOPRun(ctx, "zz-backend", repos, ec)
		if err != nil {
			t.Fatalf("preflight: %v", err)
		}
		t.Logf("preflight target=%s machine=%s sandbox=%s warnings=%v", pre.Target, pre.Machine, pre.Sandbox, pre.Warnings)
		// The platform's dispatch prompt (httpapi/dispatch.go).
		input := "probe requirement\n"
		for _, rc := range repos {
			input += fmt.Sprintf("\n- repository: %s (%s)\n  - provider: %s\n  - base branch: %s\n  - clone URL: %s\n  - local directory: ./%s (code changes for this repository MUST be written inside this directory)", rc.Name, rc.GongfengProjectID, rc.Provider, rc.BaseBranch, domain.StripURLCredentials(rc.CloneURL), rc.WorkspaceDir)
			input += fmt.Sprintf("\n  - merge request target branch: %s", rc.BaseBranch)
		}
		input += "\n\nRepository context (frozen): the repository is checked out in a first-level subdirectory; LOOP deliverables stay at the workspace root"
		run, err := eng.StartWithRepositoriesContext("zz-backend", input, repos, ec)
		if err != nil {
			t.Fatalf("start: %v", err)
		}
		deadline := time.Now().Add(90 * time.Second)
		for time.Now().Before(deadline) {
			if r, ok := eng.repo.RunState(run.ID); ok {
				switch r.Status {
				case "succeeded", "failed", "cancelled", "waiting":
					return r
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
		r, _ := eng.repo.RunState(run.ID)
		return r
	}
	summarize := func(r domain.Run) string {
		var b strings.Builder
		for id, n := range r.Nodes {
			fmt.Fprintf(&b, "%s:%s ", id, n.Status)
			if n.Error != "" {
				fmt.Fprintf(&b, "(%s) ", strings.SplitN(n.Error, "\n", 2)[0])
			}
		}
		return b.String()
	}

	r1 := start(1)
	t.Logf("round1 status=%s ws=%s nodes=%s", r1.Status, r1.WorkspaceRoot, summarize(r1))
	repoDir := filepath.Join(r1.WorkspaceRoot, "zz")
	base1 := zzGit(t, repoDir, "rev-parse", "agentflow-base")
	work1 := zzGit(t, repoDir, "branch", "--show-current")
	t.Logf("round1 base=%s branch=%s gap=%q", base1, work1, zzGit(t, repoDir, "rev-list", "--count", "agentflow-base..HEAD"))

	// The requirement merges into main on GitHub; the work branch is deleted.
	zzGit(t, src, "fetch", "-q", "origin", work1)
	zzGit(t, src, "merge", "--no-ff", "-q", "-m", "merge "+work1, "origin/"+work1)
	zzGit(t, src, "push", "-q", "origin", "HEAD:main")
	zzGit(t, src, "push", "-q", "origin", "--delete", work1)
	os.WriteFile(filepath.Join(src, "base-moved-"+tag+".txt"), []byte("v2\n"), 0o600)
	zzGit(t, src, "add", ".")
	zzGit(t, src, "commit", "-qm", "base moved "+tag)
	zzGit(t, src, "push", "-q", "origin", "HEAD:main")
	want := zzGit(t, src, "rev-parse", "HEAD")
	t.Logf("remote main=%s", want)

	r2 := start(2)
	repoDir2 := filepath.Join(r2.WorkspaceRoot, "zz")
	t.Logf("round2 status=%s nodes=%s", r2.Status, summarize(r2))
	got := "n/a"
	if _, err := os.Stat(filepath.Join(repoDir2, ".git")); err == nil {
		got = zzGit(t, repoDir2, "rev-parse", "agentflow-base")
		t.Logf("round2 agentflow-base=%s want=%s", got, want)
		t.Logf("round2 log:\n%s", zzGit(t, repoDir2, "log", "--oneline", "-n", "5", "agentflow-base"))
	}
	t.Logf("RESULT stale=%v", got != want)
	if got != want {
		t.Fatalf("round2 baseline %s != current main %s", got, want)
	}
}
func zzNewEngine(t *testing.T) *Engine {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("ZZ_DSN"))
	if dsn == "" {
		t.Fatal("ZZ_DSN not set")
	}
	st, err := repoOpen(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st, runtime.NewManager(filepath.Join(t.TempDir(), "eng-ws")))
}

var repoOpen = repo.Open
