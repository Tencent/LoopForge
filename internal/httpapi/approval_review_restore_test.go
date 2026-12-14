package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/gitwork"
	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
)

// Exercise the exact recorded-baseline endpoint used at an approval. A
// comparison against HEAD or a previously rendered patch would both be wrong.
func TestApprovalReviewDiffAfterCheckpointRestore(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	a, owner, member, outsider, _ := sharedWorkbenchFixture(t)
	a.engine = engine.New(a.repo, runtime.NewManager(t.TempDir()))
	a.engine.ConfigureExecution("review-api", "review-api", time.Minute, false)
	run, _ := a.repo.RunState("shared-run")
	run.ExecutionContext.ResponsibleUserID = owner.ID
	run.ExecutionContext.ExecutionMode = domain.ExecutionModeCloud
	run.WorkflowSnapshot.Nodes = []domain.WorkflowNode{{ID: "review", Type: "approval"}}
	run.Nodes = map[string]*domain.NodeRun{"review": {NodeID: "review", Status: "waiting_approval"}}
	run.Repositories = []domain.RepositoryContext{{RepositoryID: "service", Name: "Review service", WorkspaceDir: "service", BaseBranch: "main"}}
	if err := a.repo.PutRun(run); err != nil {
		t.Fatal(err)
	}
	root := a.engine.RunWorkspace(run.ID)
	checkout := filepath.Join(root, "service")
	write := func(name, content string) {
		t.Helper()
		mustWriteWorkspaceFile(t, filepath.Join(checkout, name), content)
	}
	git := func(args ...string) { t.Helper(); mustRunWorkspaceGit(t, checkout, args...) }
	commit := func(msg string) {
		t.Helper()
		git("add", "-f", "--", ".")
		git("-c", "user.name=Review", "-c", "user.email=review@example.org", "commit", "--no-gpg-sign", "-qm", msg)
	}
	write("service.go", "old baseline\n")
	git("init", "-q", "-b", "main")
	commit("baseline")
	if err := gitwork.RecordBaseline(checkout, "main"); err != nil {
		t.Fatal(err)
	}
	write("service.go", "approved version\n")
	write("docs/usage.txt", "usage change\n")
	write(".env.local", "secret fixture\n")
	commit("deliver")
	git("gc", "--quiet")
	write("service.go", "draft in working tree\n")

	h := &runsHandlers{deps: a.deps}
	router := gin.New()
	router.Use(h.runWriteGuard())
	router.GET("/api/runs/:id/workspace/diff", h.runWorkspace)
	router.POST("/api/runs/:id/workspace/restore", h.workspaceRestore)
	request := func(user domain.User, method, suffix string, status int) []byte {
		t.Helper()
		c, rec := workbenchContext(user, method, "/api/runs/"+run.ID+"/workspace/"+suffix, bytes.NewBuffer(nil))
		router.ServeHTTP(rec, c.Request)
		if rec.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, suffix, rec.Code, status, rec.Body)
		}
		if method == http.MethodGet && !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("diff response may be cached")
		}
		if status != 200 && strings.Contains(rec.Body.String(), "approved version") {
			t.Fatal("old approval exposed")
		}
		return rec.Body.Bytes()
	}
	const recorded = "diff?base=recorded"
	review := func(actor domain.User) gitwork.ReviewDiff {
		t.Helper()
		var results []gitwork.ReviewDiff
		raw := request(actor, http.MethodGet, recorded, http.StatusOK)
		if err := json.Unmarshal(raw, &results); err != nil || len(results) != 1 {
			t.Fatalf("diff: %s, %v", raw, err)
		}
		return results[0]
	}
	before := review(member)
	if before.Problem != "" || before.Truncated || before.Repository != "Review service" || !strings.Contains(before.Diff, "+approved version") || !strings.Contains(before.Diff, "+usage change") || strings.Contains(before.Diff, "secret fixture") || strings.Contains(before.Diff, "draft in working tree") {
		t.Fatalf("incorrect approval evidence %+v", before)
	}
	snapshot, err := runtime.CreateWorkspaceCheckpoint(root)
	if err != nil {
		t.Fatal(err)
	}
	token, err := a.engine.BeginConversationWorkspaceUse(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := a.repo.FinishWorkspaceUse(run.ID, token, now, snapshot, ""); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	run.WorkspaceCleanedAt = now
	if err := a.repo.PutRun(run); err != nil {
		t.Fatal(err)
	}
	request(member, http.MethodGet, recorded, http.StatusGone)
	request(outsider, http.MethodPost, "restore", http.StatusForbidden)
	request(owner, http.MethodPost, "restore", http.StatusOK)
	after := review(member)
	if after != before {
		t.Fatalf("approval changed on restore: %+v", after)
	}
	if draft, err := os.ReadFile(filepath.Join(checkout, "service.go")); err != nil || string(draft) != "draft in working tree\n" {
		t.Fatalf("lost draft %q, %v", draft, err)
	}
	request(outsider, http.MethodGet, recorded, http.StatusForbidden)
	project, _ := a.repo.Project("workbench")
	project.Members = []domain.ProjectMember{}
	if err := a.repo.PutProject(project); err != nil {
		t.Fatal(err)
	}
	request(member, http.MethodGet, recorded, http.StatusForbidden)
	if err := os.Remove(gitwork.BaselinePath(checkout)); err != nil {
		t.Fatal(err)
	}
	if missing := review(owner); missing.Problem != "baseline_unavailable" || missing.Diff != "" {
		t.Fatalf("stale approval: %+v", missing)
	}
}
