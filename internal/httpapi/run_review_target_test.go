package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitegress"
	"agentflow/internal/gitwork"
)

func targetReviewFixture(t *testing.T) (cvBHTTPFixture, domain.Run, string, string) {
	t.Helper()
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	const remote = "https://github.com/example/project.git"
	rc := domain.RepositoryContext{Name: "app", RepositoryID: "repo-a", CloneURL: remote, WorkspaceDir: "app", BaseBranch: "main", WorkBranch: "feature/test"}
	run := domain.Run{ID: "target-review", Status: "waiting", Repository: rc, Repositories: []domain.RepositoryContext{rc}, ExecutionContext: domain.TelemetryContext{ProjectID: "review-project"}}
	if err := f.s.PutProject(domain.Project{ID: "review-project", Name: "Review", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRepository(domain.Repository{ID: rc.RepositoryID, Name: rc.Name, ProjectID: "review-project", CloneURL: remote, DefaultBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SaveGitHTTPCredential(f.user.ID, "", domain.GitHTTPCredentialSecret{GitHTTPCredential: domain.GitHTTPCredential{Host: "github.com", Name: "Test", Platform: domain.GitPlatformGitHub}, Token: "review-fixture"}); err != nil {
		t.Fatal(err)
	}
	root, reason := f.e.LocalRunWorkspace(run)
	if reason != "" {
		t.Fatal(reason)
	}
	dir := filepath.Join(root, rc.WorkspaceDir)
	commit := func(path string) string {
		mustWriteWorkspaceFile(t, filepath.Join(dir, path), "change\n")
		mustRunWorkspaceGit(t, dir, "add", ".")
		mustRunWorkspaceGit(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-qm", "fixture")
		tip, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(tip))
	}
	mustWriteWorkspaceFile(t, filepath.Join(dir, "initial"), "base")
	mustRunWorkspaceGit(t, dir, "init", "-q", "-b", rc.WorkBranch)
	commit("base.go")
	if err := gitwork.RecordBaseline(dir, ""); err != nil {
		t.Fatal(err)
	}
	base := commit("upstream.go")
	head := commit("ours.go")
	old := gitHostClient
	t.Cleanup(func() { gitHostClient = old })
	gitHostClient = func(gitegress.HTTPSHostLookup) *http.Client {
		return &http.Client{Transport: githubTestTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer review-fixture" {
				return nil, fmt.Errorf("bad identity")
			}
			var body string
			switch r.URL.Path {
			case "/repos/example/project/pulls":
				body = fmt.Sprintf(`[{"number":7,"head":{"ref":"feature/test","sha":"%s","repo":{"id":1}},"base":{"ref":"release/v2","repo":{"id":1}}}]`, head)
			case "/repos/example/project/branches/release/v2":
				body = fmt.Sprintf(`{"name":"release/v2","commit":{"sha":"%s"}}`, base)
			case "/repos/example/project/branches/feature/test":
				body = fmt.Sprintf(`{"name":"feature/test","commit":{"sha":"%s"}}`, head)
			default:
				return nil, fmt.Errorf("unexpected route %s", r.URL.Path)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
	}
	return f, run, base, head
}

func TestTargetReviewWorkspaceHTTP(t *testing.T) {
	f, run, base, head := targetReviewFixture(t)
	path := "/api/runs/" + run.ID + "/workspace/diff?base=target"
	load := func(query string) targetSection {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodGet, path+query, nil, true)
		var data struct {
			Base         string
			Repositories []targetSection
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &data) != nil || data.Base != "target" || len(data.Repositories) != 1 {
			t.Fatal(rec.Body.String())
		}
		return data.Repositories[0]
	}
	section := load("")
	if section.Problem != "" || section.TargetBranch != "release/v2" || section.Pull != 7 || section.HeadSHA != head || section.RemoteHead != head || section.MergeBase != base || len(section.Files) != 1 || section.Files[0].Path != "ours.go" {
		t.Fatalf("wrong comparison %+v", section)
	}
	first := load("&maxBytes=32")
	if !first.Truncated || first.NextOffset != 32 || len(first.Files) != 1 {
		t.Fatal(first)
	}
	q := "&repositoryId=repo-a&offset=32&headSha=" + head + "&targetSha="
	rest := load(q + base)
	if first.Diff+rest.Diff != section.Diff {
		t.Fatal("inconsistent pages")
	}
	if rec := cvBRequest(t, f, http.MethodGet, path+q+head, nil, true); rec.Code != 409 {
		t.Fatal("switched page revisions", rec.Code)
	}
	if rec := cvBRequest(t, f, http.MethodGet, path+"&repositoryId=foreign", nil, true); rec.Code != 404 {
		t.Fatal(rec.Code)
	}
	legacy := cvBRequest(t, f, http.MethodGet, strings.Replace(path, "base=target", "base=recorded", 1), nil, true)
	if legacy.Code != 200 || !strings.Contains(legacy.Body.String(), "upstream.go") {
		t.Fatal("lost recorded baseline")
	}
	if err := f.s.PutRepository(domain.Repository{ID: run.Repository.RepositoryID, ProjectID: run.ExecutionContext.ProjectID, Name: "app", CloneURL: "https://github.com/example/replaced.git"}); err != nil {
		t.Fatal(err)
	}
	if section := load(""); section.Problem != "target_unavailable" || section.Diff != "" {
		t.Fatal("stale repository accepted", section)
	}
}

func TestTargetReviewBeforePullAndAmbiguousTargets(t *testing.T) {
	sha := strings.Repeat("a", 40)
	list := "[]"
	host := reviewHost{cred: domain.GitHTTPCredentialSecret{GitHTTPCredential: domain.GitHTTPCredential{Host: "github.com", Platform: domain.GitPlatformGitHub}}, project: "example/project"}
	host.client = &http.Client{Transport: githubTestTransport(func(r *http.Request) (*http.Response, error) {
		body := list
		switch r.URL.Path {
		case "/repos/example/project/pulls":
		case "/repos/example/project/branches/main":
			body = fmt.Sprintf(`{"name":"main","commit":{"id":"%s"}}`, sha)
		case "/repos/example/project/branches/feature":
			return &http.Response{StatusCode: 404, Body: http.NoBody}, nil
		case "/repos/example/project/commits":
			if r.URL.Query().Get("sha") != sha {
				t.Fatal("used moving ref")
			}
			body = fmt.Sprintf(`[{"sha":"%s","parents":[{"sha":"%s"}]}]`, sha, strings.Repeat("b", 40))
		default:
			t.Fatal("unregistered route")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	out := targetSection{WorkBranch: "feature", TargetBranch: "main"}
	if !host.resolve(t.Context(), &out) || out.Pull != 0 || out.RemoteHead != "" || out.TargetSHA != sha {
		t.Fatal("unpublished local branch", out)
	}
	if len(host.parents(t.Context(), sha)[sha]) != 1 {
		t.Fatal("missing parents")
	}
	list = `[{"number":1,"head":{"ref":"feature","repo_id":2},"base":{"ref":"main","repo_id":2}},{"number":2,"head":{"ref":"feature","repo_id":2},"base":{"ref":"other","repo_id":2}}]`
	if host.resolve(t.Context(), &out) {
		t.Fatal("ambiguous PR accepted")
	}
}

func TestTargetReviewCappedPullPages(t *testing.T) {
	// Older compatible hosts do not filter by branch, return commit.id
	// and may impose a lower page size than the client's requested limit.
	const work = "feature/change"
	base, head := strings.Repeat("a", 40), strings.Repeat("b", 40)
	prev := gitHostAPIBase
	t.Cleanup(func() { gitHostAPIBase = prev })
	gitHostAPIBase = func(domain.GitHTTPCredential) string { return "https://git.example.test/api/v1" }
	host := reviewHost{project: "team/app"}
	host.client = &http.Client{Transport: githubTestTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/api/v1/repos/team/app/pulls":
			switch r.URL.Query().Get("page") {
			case "1":
				body = `[{"number":10,"head":{"ref":"other"}}]`
			case "2":
				body = fmt.Sprintf(`[{"number":11,"head":{"ref":"feature/change","sha":"%s","repo_id":5},"base":{"ref":"release","repo_id":5}}]`, head)
			default:
				body = "[]"
			}
		case "/api/v1/repos/team/app/branches/feature/change":
			body = fmt.Sprintf(`{"name":"feature/change","commit":{"id":"%s"}}`, head)
		case "/api/v1/repos/team/app/branches/release":
			body = fmt.Sprintf(`{"name":"release","commit":{"id":"%s"}}`, base)
		default:
			t.Fatalf("unexpected request %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	out := targetSection{WorkBranch: work, TargetBranch: "main"}
	if !host.resolve(t.Context(), &out) || out.Pull != 11 || out.TargetSHA != base || out.RemoteHead != head || out.TargetBranch != "release" {
		t.Fatal(out)
	}
}

func TestTargetReviewOldRunnerRejected(t *testing.T) {
	f, run, _, _ := targetReviewFixture(t)
	hub := quietRunnerHub()
	conn := testRunnerConn("legacy-review")
	registerTestConn(hub, conn)
	if err := f.s.PutRunner(domain.Runner{ID: conn.runnerID, Status: "online"}); err != nil {
		t.Fatal(err)
	}
	h := runsHandlers{deps: &deps{repo: f.s, engine: f.e}, runnerControls: hub}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	done := make(chan targetSection, 1)
	go func() { done <- h.targetReview(ctx, f.user.ID, run, run.Repository, "", conn.runnerID, 0, 65536) }()
	select {
	case msg := <-conn.send:
		req := msg.WorkspaceRequest
		if req == nil || req.Operation != domain.RunnerWorkspaceOperationTargetReview || req.ReviewTarget == nil {
			t.Fatal("no target proof requested")
		}
		hub.resolveWorkspace(conn, msg.RequestID, domain.RunnerWorkspaceResponse{Payload: json.RawMessage(`[{"repository":"app","diff":"legacy"}]`)})
	case <-ctx.Done():
		t.Fatal("missing request")
	}
	if got := <-done; got.Problem != "runner_unavailable" || got.Diff != "" {
		t.Fatal("accepted legacy data", got)
	}
}
