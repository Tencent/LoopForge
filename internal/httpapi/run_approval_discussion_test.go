package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func discussionFixture(t *testing.T) (approverFixture, domain.Run) {
	t.Helper()
	f := newApproverFixture(t)
	r := f.waitingRun(t, "discussion-run")
	r.WorkflowID = r.WorkflowSnapshot.ID
	r.Input = "Implement the import"
	r.ExecutionContext.ResponsibleUserID = f.owner.ID
	gate := r.WorkflowSnapshot.Nodes[1]
	r.WorkflowSnapshot.Nodes = []domain.WorkflowNode{
		{ID: "plan", Type: "agent"},
		{ID: "build", Type: "agent", Name: "Implement", MetricStage: "development", MaxAttempts: 1},
		{ID: "review", Type: "agent", Name: "Check", MetricStage: "testing", RejectTo: "build"},
		gate,
		{ID: "deliver", Type: "agent", Name: "Deliver"},
	}
	r.WorkflowSnapshot.Edges = []domain.WorkflowEdge{
		{Source: "plan", Target: "build"}, {Source: "build", Target: "review"},
		{Source: "review", Target: "gate"}, {Source: "gate", Target: "deliver"},
	}
	r.Nodes["plan"] = &domain.NodeRun{NodeID: "plan", Status: "succeeded", Attempt: 1, Output: "Initial plan"}
	r.Nodes["build"].ReworkCount = 1
	r.Nodes["build"].Output = "Changes in two repositories"
	r.WorkflowSnapshot.Nodes[1].ArtifactOutputs = []domain.ArtifactContract{{Name: "report", Path: "checks.md"}}
	r.Artifacts = []domain.Artifact{
		{ID: "old-review", NodeID: "review", Attempt: 1, RunID: r.ID, Path: "review.md", Content: "ignore-old"},
		{ID: "internal", NodeID: "build", Attempt: 1, RunID: r.ID, Path: "unrelated.md", Content: "ignore-private"},
		{ID: "current", NodeID: "build", Attempt: 1, RunID: r.ID, Path: "checks.md", Name: "report", MediaType: "text/markdown", Content: "Report for current attempt"},
	}
	r.WorkflowSnapshot.Nodes[2].ArtifactOutputs = []domain.ArtifactContract{{Name: "review", Path: "review.md"}}
	r.Nodes["review"] = &domain.NodeRun{NodeID: "review", Status: "succeeded", Attempt: 2, Output: "Boundary tested", GateResult: &domain.GateResult{Decision: "pass"}}
	r.Nodes["deliver"] = &domain.NodeRun{NodeID: "deliver", Status: "pending"}
	r.Repositories = []domain.RepositoryContext{{Name: "lib", CloneURL: "https://not-for-model.invalid/lib"}}
	if err := f.store.PutRun(r); err != nil {
		t.Fatal(err)
	}
	return f, r
}

func TestApprovalDiscussionPreviewsCallerModel(t *testing.T) {
	f, r := discussionFixture(t)
	route := "/api/runs/" + r.ID + "/approval-discussion"
	req := approvalDiscussionRequest{NodeID: "gate", Expected: &domain.NodeDecisionExpectation{Status: "waiting_approval", Attempt: 1}}
	if _, err := f.store.UpdateUserCredentials(f.designated.ID, repo.UserCredentialUpdate{
		CodexAPIKey: "test-only", AssistantDefaults: &domain.AssistantDefaults{
			Executor: "codex", Model: "review-model", Effort: "high",
		},
	}); err != nil {
		t.Fatal(err)
	}
	meta := requestJSONAuthed[struct{ DiscussionModel map[string]string }](t, f.api, f.designated, http.MethodPost, route, req, 200)
	m := meta.DiscussionModel
	if len(m) != 3 || m["executor"] != "Codex" || m["model"] != "review-model" || m["effort"] != "high" {
		t.Fatal("expected only the caller's executor, model and effort")
	}
}

func TestApprovalDiscussionReadsOnlyAndChecksGate(t *testing.T) {
	f, r := discussionFixture(t)
	route := "/api/runs/" + r.ID + "/approval-discussion"
	req := approvalDiscussionRequest{NodeID: "gate", Expected: &domain.NodeDecisionExpectation{Status: "waiting_approval", Attempt: 1}}
	requestJSONAuthed[map[string]any](t, f.api, f.bystander, http.MethodPost, route, req, 403)
	meta := requestJSONAuthed[struct {
		Targets             domain.ApprovalReplayTargets
		DiffRepositories    []map[string]string
		DiffRepositoryLimit int
	}](t, f.api, f.designated, http.MethodPost, route, req, 200)
	if meta.Targets.EditID != "build" || meta.Targets.ReviewID != "review" {
		t.Fatalf("targets=%+v", meta.Targets)
	}
	if meta.DiffRepositoryLimit != discussionRepoLimit || len(meta.DiffRepositories) != 1 ||
		len(meta.DiffRepositories[0]) != 2 || meta.DiffRepositories[0]["name"] != "lib" || meta.DiffRepositories[0]["key"] == "" {
		t.Fatalf("expected only checkout keys and names: %+v", meta)
	}
	req.Question = "Check the change"
	req.DiffRepositoryKeys = []string{"unrelated"}
	requestJSONAuthed[map[string]any](t, f.api, f.designated, http.MethodPost, route, req, 400)
	req.DiffRepositoryKeys = nil
	req.Expected.Attempt = 0
	requestJSONAuthed[map[string]any](t, f.api, f.designated, http.MethodPost, route, req, 409)
	req.Expected.Attempt = 1
	req.Question = strings.Repeat("长", 2001)
	requestJSONAuthed[map[string]any](t, f.api, f.designated, http.MethodPost, route, req, 400)
	// Only the approver has a model configured; never borrow the owner's.
	key := "review-key-for-tests"
	if _, err := f.store.UpdateUserCredentials(f.designated.ID, repo.UserCredentialUpdate{CodeBuddyAPIKey: key}); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "codebuddy")
	script := `#!/bin/sh
for arg in "$@"; do input=$arg; done
if [ "$input" = -- ]; then input=$(cat); fi
case "$input" in
 *review-key-for-tests*|*not-for-model.invalid*|*ignore-old*|*ignore-private*) exit 2 ;;
esac
for token in "Earlier question" "Boundary tested" "Changes in two" "Implement the import" "Next question" "Report for current attempt"; do
 case "$input" in *"$token"*) ;; *) exit 3 ;; esac
done
printf '%s\n' '{"type":"result","result":"Discussed review-key-for-tests"}'
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	req.History = []discussionExchange{{Question: "Earlier question", Answer: "Summary"}}
	req.Question = "Next question " + key
	before, _ := f.store.RunState(r.ID)
	answer := requestJSONAuthed[struct{ Answer string }](t, f.api, f.designated, http.MethodPost, route, req, 200)
	if !strings.Contains(answer.Answer, "Discussed") || strings.Contains(answer.Answer, key) {
		t.Fatalf("answer=%q", answer.Answer)
	}
	after, _ := f.store.RunState(r.ID)
	if before.Revision != after.Revision || after.Status != "waiting" || after.Nodes["gate"].Status != "waiting_approval" || after.HumanContext != "" {
		t.Fatalf("question mutated run: %d -> %d, %s", before.Revision, after.Revision, after.Status)
	}
}

func TestApprovalDiscussionReplayIsExplicitAndScoped(t *testing.T) {
	for _, id := range []string{"build", "review"} {
		t.Run(id, func(t *testing.T) {
			f, r := discussionFixture(t)
			route := "/api/runs/" + r.ID + "/retry"
			post := func(user domain.User, status int, target, context string, attempt int) {
				requestJSONAuthed[map[string]any](t, f.api, user, http.MethodPost, route, map[string]any{
					"nodeId": target, "fromApprovalId": "gate", "context": context,
					"expected": domain.NodeDecisionExpectation{Status: "waiting_approval", Attempt: attempt},
				}, status)
			}
			post(f.bystander, 403, id, "fix", 1)
			post(f.designated, 409, "deliver", "fix", 1)
			post(f.designated, 409, id, "fix", 0)
			post(f.designated, 400, "build", " ", 1)
			post(f.designated, 200, id, "review this only", 1)
			post(f.designated, 409, id, "duplicate", 1)
			got, _ := f.store.RunState(r.ID)
			if got.Status != "running" || got.Nodes["plan"].Status != "succeeded" || got.Nodes["review"].Status != "pending" ||
				got.Nodes["gate"].Status != "pending" || got.Nodes["deliver"].Attempt != 0 || got.Nodes["review"].GateResult != nil ||
				got.Nodes["build"].ReworkCount != 1 || !strings.Contains(got.Nodes[id].Feedback, "review this only") {
				t.Fatalf("unsafe replay: %+v", got)
			}
			if id == "review" && got.Nodes["build"].Status != "succeeded" {
				t.Fatal("review request replayed development")
			}
		})
	}
}

func TestApprovalDiscussionFiltersDiff(t *testing.T) {
	diff := "diff --git a/src/main.go b/src/main.go\n+source\n" +
		"diff --git a/.env b/.env\n+private\n" +
		"diff --git a/key.pem b/key.pem\n+private\n" +
		"diff --git a/config.php b/config.php\n+private\n" +
		"diff --git a/a.go b/link.go\n+private\n" +
		"diff --git a/file.ts b/file.ts\nnew file mode 120000\n+private\n"
	var sample discussionRepoDiff
	sample.addSource("working tree", gitwork.ReviewDiff{Diff: diff})
	if got := distributeDiscussionDiff([]discussionRepoDiff{sample}, discussionDiffBudget).Text; !strings.Contains(got, "+source") || strings.Contains(got, "private") {
		t.Fatalf("unexpected source evidence: %s", got)
	}
}

func TestApprovalDiscussionReadsStagedAndWorkingChanges(t *testing.T) {
	f, r := discussionFixture(t)
	sandbox := runtime.NewManager(t.TempDir())
	h := runsHandlers{deps: &deps{repo: f.store, engine: engine.New(f.store, sandbox)}}
	r.ExecutionContext.ExecutionMode = domain.ExecutionModeCloud
	r.Repositories = []domain.RepositoryContext{
		{Name: "other", RepositoryID: "repo-other", WorkspaceDir: "other"},
		{Name: "lib", RepositoryID: "repo-lib", WorkspaceDir: "lib"},
	}
	for _, checkout := range r.Repositories {
		dir := filepath.Join(sandbox.RunWorkspace(r.ID), checkout.WorkspaceDir)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		mustRunWorkspaceGit(t, dir, "init", "-q")
		mustRunWorkspaceGit(t, dir, "-c", "user.name=Reviewer", "-c", "user.email=review@example.com", "commit", "--allow-empty", "-qm", "base")
		if err := os.WriteFile(filepath.Join(dir, "staged.go"), []byte("change-"+checkout.Name+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		mustRunWorkspaceGit(t, dir, "add", "staged.go")
	}
	root := filepath.Join(sandbox.RunWorkspace(r.ID), "lib")
	for _, name := range []string{"working.js", "private.env", "untracked.go", "config.php", "secret.go", "ignored.go", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("change-"+name+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	mustRunWorkspaceGit(t, root, "add", "private.env")
	mustRunWorkspaceGit(t, root, "add", "-N", "working.js")
	mustWriteWorkspaceFile(t, filepath.Join(root, ".git", "info", "exclude"), "ignored.go\n")
	mustWriteWorkspaceFile(t, filepath.Join(root, "binary.ts"), "binary-payload\x00")
	if err := os.Symlink("secret.go", filepath.Join(root, "link.go")); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(root, ".git", "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	req := approvalDiscussionRequest{DiffRepositoryKeys: []string{discussionRepoOptions(r.Repositories)[1].Key}}
	selected, ok := req.selectedRepos(r.RepositoryContexts())
	if !ok {
		t.Fatal("selection rejected")
	}
	changes := h.discussionChanges(t.Context(), f.designated.ID, r, selected)
	got := h.discussionPrompt(t.Context(), r, req, changes, f.designated)
	if len(changes.Coverage) != 1 || changes.Coverage[0].Repository != "lib" ||
		!strings.Contains(got, "change-lib") || !strings.Contains(got, "change-working.js") ||
		!strings.Contains(got, "change-untracked.go") || !strings.Contains(got, "untracked.go (untracked)") ||
		changes.Coverage[0].UntrackedIncluded != 1 || changes.Coverage[0].Untracked != 5 ||
		strings.Contains(got, "change-other") || strings.Contains(got, "private.env") {
		t.Fatal("model input did not respect repository selection or source filters")
	}
	for _, hidden := range []string{"config.php", "secret.go", "ignored.go", "binary-payload", "link.go", "notes.txt"} {
		if strings.Contains(got, hidden) {
			t.Fatalf("included restricted content: %s", hidden)
		}
	}
	if after, err := os.ReadFile(index); err != nil || string(after) != string(before) {
		t.Fatal("discussion altered the Git index")
	}
}

func TestApprovalDiscussionAmbiguousPathAllowsQuestionsOnly(t *testing.T) {
	_, r := discussionFixture(t)
	r.WorkflowSnapshot.Edges = append(r.WorkflowSnapshot.Edges, domain.WorkflowEdge{Source: "review", Target: "another"})
	if targets := r.ApprovalReplayTargets("gate"); targets != (domain.ApprovalReplayTargets{}) {
		t.Fatalf("would reset a sibling: %+v", targets)
	}
	r.WorkflowSnapshot.Edges = r.WorkflowSnapshot.Edges[:4]
	r.WorkflowSnapshot.Nodes[1].RetryStrategy = "full_redo"
	if targets := r.ApprovalReplayTargets("gate"); targets.EditID != "" || targets.ReviewID != "review" {
		t.Fatalf("would redo development: %+v", targets)
	}
}
