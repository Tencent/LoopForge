package httpapi

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

func TestRunReviewDiffWorkingMCP(t *testing.T) {
	f, run, _, head := targetReviewFixture(t)
	root, reason := f.e.LocalRunWorkspace(run)
	if reason != "" {
		t.Fatal(reason)
	}
	dir := filepath.Join(root, run.Repository.WorkspaceDir)
	mustWriteWorkspaceFile(t, filepath.Join(dir, "ours.go"), "staged via MCP\n")
	mustRunWorkspaceGit(t, dir, "add", "ours.go")
	mustWriteWorkspaceFile(t, filepath.Join(dir, "ours.go"), "unstaged via MCP\n")
	mustWriteWorkspaceFile(t, filepath.Join(dir, ".env"), "credential-fixture\n")
	call := func(q map[string]string, want int) workingSection {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "runs_review_diff", "arguments": map[string]any{"path": map[string]string{"id": run.ID}, "query": q}}}, true)
		var rpc struct {
			Result struct {
				Content struct {
					Status int
					Data   struct {
						Base, Scope  string
						Repositories []workingSection
					}
				} `json:"structuredContent"`
			}
		}
		if json.Unmarshal(rec.Body.Bytes(), &rpc) != nil || rpc.Result.Content.Status != want || strings.Contains(rec.Body.String(), "credential-fixture") {
			t.Fatal(rec.Body.String())
		}
		if want != 200 {
			return workingSection{}
		}
		if rpc.Result.Content.Data.Base != "working" || rpc.Result.Content.Data.Scope != q["scope"] || len(rpc.Result.Content.Data.Repositories) != 1 {
			t.Fatal(rec.Body.String())
		}
		return rpc.Result.Content.Data.Repositories[0]
	}
	first := call(map[string]string{"base": "working", "scope": "staged", "maxBytes": "32"}, 200)
	if first.Problem != "" || first.HeadSHA != head || first.State == "" || first.NextOffset == 0 {
		t.Fatal(first)
	}
	q := map[string]string{"base": "working", "scope": "staged", "repositoryId": run.Repository.RepositoryID, "offset": strconv.Itoa(first.NextOffset), "headSha": head, "state": first.State}
	if tail := call(q, 200); !strings.Contains(tail.Diff, "+staged via MCP") {
		t.Fatal(tail)
	}
	unstaged := call(map[string]string{"base": "working", "scope": "unstaged"}, 200)
	if !strings.Contains(unstaged.Diff, "+unstaged via MCP") || strings.Contains(unstaged.Diff, "+staged via MCP") {
		t.Fatal(unstaged)
	}
	run.WorkflowSnapshot = domain.WorkflowDefinition{ID: "delivery", Nodes: []domain.WorkflowNode{{ID: "accept", Type: "approval"}, {ID: "mr", Type: "agent"}}, Edges: []domain.WorkflowEdge{{Source: "accept", Target: "mr"}}}
	run.Nodes = map[string]*domain.NodeRun{"accept": {NodeID: "accept", Status: "waiting_approval", Attempt: 1}}
	if err := f.s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	mustWriteWorkspaceFile(t, filepath.Join(dir, "ours.go"), "new staged\n")
	mustRunWorkspaceGit(t, dir, "add", "ours.go")
	call(q, 409)
	body := map[string]any{"nodeId": "accept", "expected": map[string]any{"status": "waiting_approval", "attempt": 1, "reworkCount": 0}, "reviewedCode": map[string]string{"repo-a": first.State}}
	rec := cvBRequest(t, f, http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": map[string]any{"name": "runs_approve", "arguments": map[string]any{"path": map[string]string{"id": run.ID}, "body": body}}}, true)
	if !strings.Contains(rec.Body.String(), "暂存内容已变化") {
		t.Fatal(rec.Body.String())
	}
}

func TestRunReviewDiffTargetMCP(t *testing.T) {
	f, run, base, head := targetReviewFixture(t)
	call := func(q map[string]string, want int) targetSection {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "runs_review_diff", "arguments": map[string]any{"path": map[string]string{"id": run.ID}, "query": q}}}, true)
		var v struct {
			Result struct {
				Content struct {
					Status int
					Data   struct {
						Base         string
						Repositories []targetSection
					}
				} `json:"structuredContent"`
			}
		}
		if json.Unmarshal(rec.Body.Bytes(), &v) != nil || v.Result.Content.Status != want {
			t.Fatal(rec.Body.String())
		}
		if want != 200 {
			return targetSection{}
		}
		if v.Result.Content.Data.Base != "target" || len(v.Result.Content.Data.Repositories) != 1 {
			t.Fatal(rec.Body.String())
		}
		return v.Result.Content.Data.Repositories[0]
	}
	got := call(map[string]string{"base": "target", "maxBytes": "32"}, 200)
	if got.TargetSHA != base || got.HeadSHA != head || got.NextOffset != 32 || len(got.Files) != 1 || got.Files[0].Path != "ours.go" {
		t.Fatal(got)
	}
	q := map[string]string{"base": "target", "repositoryId": run.Repository.RepositoryID, "offset": "32", "headSha": head, "targetSha": base}
	if tail := call(q, 200); !strings.Contains(tail.Diff, "+change") || tail.NextOffset != 0 {
		t.Fatal(tail)
	}
	q["targetSha"] = head
	call(q, 409)
}

func TestRunReviewDiffMCP(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "review-project", Name: "Review", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{ID: "review-run", Status: "waiting", ExecutionContext: domain.TelemetryContext{ProjectID: project.ID}}
	root, reason := f.e.LocalRunWorkspace(run)
	if reason != "" {
		t.Fatal(reason)
	}
	for _, name := range []string{"api", "web"} {
		dir := filepath.Join(root, name)
		file := filepath.Join(dir, "example.txt")
		mustWriteWorkspaceFile(t, file, "base\n")
		mustRunWorkspaceGit(t, dir, "init", "-b", "main")
		commit := func() {
			mustRunWorkspaceGit(t, dir, "add", ".")
			mustRunWorkspaceGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--no-gpg-sign", "-m", "update")
		}
		commit()
		if err := gitwork.RecordBaseline(dir, "main"); err != nil {
			t.Fatal(err)
		}
		mustWriteWorkspaceFile(t, file, name+strings.Repeat("变更", 100)+"\n")
		mustWriteWorkspaceFile(t, filepath.Join(dir, ".env"), "hidden-fixture\n")
		commit()
		mustWriteWorkspaceFile(t, file, "hidden-draft\n")
		run.Repositories = append(run.Repositories, domain.RepositoryContext{RepositoryID: "repo-" + name, Name: name, WorkspaceDir: name})
	}
	if err := f.s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	type result struct {
		Truncated    bool
		Repositories []struct {
			RepositoryID, Diff, Problem string
			Truncated                   bool
		}
	}
	review := func(query map[string]string, status int) result {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "runs_review_diff", "arguments": map[string]any{"path": map[string]string{"id": run.ID}, "query": query}}}, true)
		if status == 409 && !strings.Contains(rec.Body.String(), "离线") {
			t.Fatalf("missing offline reason: %s", rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "hidden-") {
			t.Fatal("unexpected sensitive or uncommitted content")
		}
		var rpc struct {
			Result struct {
				Content struct {
					Status int
					Data   result
				} `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rpc); err != nil || rpc.Result.Content.Status != status {
			t.Fatalf("want HTTP %d, got %s", status, rec.Body.String())
		}
		return rpc.Result.Content.Data
	}
	all := review(map[string]string{}, 200)
	if all.Truncated || len(all.Repositories) != 2 || !strings.Contains(all.Repositories[0].Diff, "+api") || !strings.Contains(all.Repositories[1].Diff, "+web") {
		t.Fatalf("wrong diff %+v", all)
	}
	limited := review(map[string]string{"maxBytes": "190"}, 200)
	if !limited.Truncated || len(limited.Repositories) != 2 || !limited.Repositories[1].Truncated || len(limited.Repositories[0].Diff)+len(limited.Repositories[1].Diff) > 190 {
		t.Fatalf("expected a shared diff budget: %+v", limited)
	}
	only := review(map[string]string{"repositoryId": "repo-web", "maxBytes": "190"}, 200)
	if !only.Truncated || len(only.Repositories) != 1 || !only.Repositories[0].Truncated || only.Repositories[0].RepositoryID != "repo-web" || len(only.Repositories[0].Diff) > 190 || !utf8.ValidString(only.Repositories[0].Diff) || !strings.Contains(only.Repositories[0].Diff, "+web") {
		t.Fatalf("invalid truncation %+v", only)
	}
	review(map[string]string{"repositoryId": "unknown"}, 404)
	review(map[string]string{"maxBytes": "1048577"}, 400)
	owner := f.user
	if err := f.s.PutUser(domain.User{LoginName: "outsider"}); err != nil {
		t.Fatal(err)
	}
	f.user, _ = f.s.UserByLoginName("outsider")
	review(map[string]string{}, 403)
	f.user = owner
	run.WorkspaceCleanedAt = time.Now().UTC()
	if err := f.s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	review(map[string]string{}, 410)
	run.ID = "offline-run"
	run.WorkspaceCleanedAt = time.Time{}
	run.ExecutionContext.ExecutionMode = domain.ExecutionModeRunner
	run.ExecutionContext.ExecutionRunnerID = "offline-runner"
	if err := f.s.PutRunner(domain.Runner{ID: "offline-runner", Status: domain.RunnerStatusOffline, OwnerUserID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	review(map[string]string{}, 409)
}
