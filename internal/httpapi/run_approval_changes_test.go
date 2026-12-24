package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/gitwork"
	"agentflow/internal/runtime"
)

func discussionPatchForTest(file, text string) string {
	return "diff --git a/" + file + " b/" + file + "\n@@ -1 +1 @@\n+" + text + "\n"
}

func TestApprovalDiscussionSharesAndTruncation(t *testing.T) {
	// The small repository must release the unused part of its share to
	// both large ones, even if it appears last. Count runes, not bytes.
	var repos []discussionRepoDiff
	for _, name := range []string{"first", "second", "small"} {
		repo := discussionRepoDiff{coverage: discussionDiffCoverage{Repository: name}}
		content := "ok"
		if name != "small" {
			content = strings.Repeat("界", 15000)
		}
		repo.addSource("working tree", gitwork.ReviewDiff{Diff: discussionPatchForTest(name+".go", content)})
		repos = append(repos, repo)
	}
	got := distributeDiscussionDiff(repos, discussionDiffBudget)
	if !utf8.ValidString(got.Text) || utf8.RuneCountInString(got.Text) != discussionDiffBudget {
		t.Fatalf("wrong output size: %d", utf8.RuneCountInString(got.Text))
	}
	if len(got.Coverage) != 3 || !strings.Contains(got.Text, "small.go (working tree)") || len(got.Coverage[2].Truncated) != 0 {
		t.Fatalf("small repository lost: %+v", got.Coverage)
	}
	for i, name := range []string{"first", "second"} {
		row := got.Coverage[i]
		if row.Included != 1 || len(row.Truncated) != 1 || row.Truncated[0] != name+".go (working tree)" {
			t.Fatalf("coverage: %+v", row)
		}
	}
	_, rest, _ := strings.Cut(got.Text, "first:\n")
	first, rest, _ := strings.Cut(rest, "second:\n")
	second, _, _ := strings.Cut(rest, "small:\n")
	a, b := strings.Count(first, "界"), strings.Count(second, "界")
	if min(a, b) < 5500 || max(a, b)-min(a, b) > 5 {
		t.Fatalf("spare budget not shared: %d / %d", a, b)
	}
}

func TestApprovalDiscussionGroupsWorkingAndCommittedFiles(t *testing.T) {
	var repo discussionRepoDiff
	repo.coverage.Repository = "app"
	repo.addSource("working tree", gitwork.ReviewDiff{Diff: discussionPatchForTest("config.php", "hidden") + discussionPatchForTest("a.go", strings.Repeat("a", 5000))})
	repo.addSource("committed", gitwork.ReviewDiff{Truncated: true, Diff: discussionPatchForTest("b.go", "visible") + discussionPatchForTest("c.js", "cut")})
	got := distributeDiscussionDiff([]discussionRepoDiff{repo}, 700)
	row := got.Coverage[0]
	if row.Included != 3 || !row.GitTruncated || row.Filtered != 1 || len(row.Truncated) != 2 || !strings.Contains(got.Text, "visible") || strings.Contains(got.Text, "hidden") {
		t.Fatalf("partial coverage: %+v", got)
	}
	got = distributeDiscussionDiff([]discussionRepoDiff{repo}, 120)
	if got.Coverage[0].Included != 1 || len(got.Coverage[0].Omitted) != 2 || got.Coverage[0].Omitted[0] != "b.go (committed)" {
		t.Fatalf("omissions not recorded: %+v", got)
	}
}

func TestApprovalDiscussionRepositorySelection(t *testing.T) {
	repos := []domain.RepositoryContext{{Name: "app", WorkspaceDir: "one"}, {Name: "app", WorkspaceDir: "two"}}
	options := discussionRepoOptions(repos)
	if options[0].Key == options[1].Key {
		t.Fatal("ambiguous keys for legacy checkouts")
	}
	for _, tc := range []struct {
		name   string
		legacy bool
		keys   []string
		valid  bool
		count  int
	}{
		{"omitted", false, nil, true, 0},
		{"legacy all", true, nil, true, 2},
		{"explicit none", true, []string{}, true, 0},
		{"narrow", true, []string{options[1].Key}, true, 1},
		{"unknown", false, []string{options[0].Key, "other"}, false, 0},
		{"duplicate", true, []string{options[0].Key, options[0].Key}, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := approvalDiscussionRequest{IncludeDiff: tc.legacy, DiffRepositoryKeys: tc.keys}
			got, ok := req.selectedRepos(repos)
			if ok != tc.valid || ok && (len(got) != tc.count || tc.count == 1 && got[0].WorkspaceDir != "two") {
				t.Fatalf("unexpected selection: %v, valid=%v", got, ok)
			}
		})
	}
}

func TestApprovalDiscussionRunnerSeparatesRepositories(t *testing.T) {
	f, r := discussionFixture(t)
	hub := quietRunnerHub()
	conn := testRunnerConn("review-machine")
	registerTestConn(hub, conn)
	if err := f.store.PutRunner(domain.Runner{ID: conn.runnerID, Status: domain.RunnerStatusOnline}); err != nil {
		t.Fatal(err)
	}
	h := runsHandlers{deps: &deps{repo: f.store, engine: engine.New(f.store, runtime.NewManager(t.TempDir()))}, runnerControls: hub}
	r.ExecutionContext.ExecutionMode = domain.ExecutionModeRunner
	r.ExecutionContext.ExecutionRunnerID = conn.runnerID
	// An unchecked checkout must never reach the Runner or use up its read limit.
	wanted := []domain.RepositoryContext{{Name: "api", WorkspaceDir: "api"}, {Name: "ui", WorkspaceDir: "ui"}, {Name: "lib", WorkspaceDir: "lib"}}
	r.Repositories = append(make([]domain.RepositoryContext, discussionRepoLimit), wanted...)
	options := discussionRepoOptions(r.Repositories)[discussionRepoLimit:]
	req := approvalDiscussionRequest{DiffRepositoryKeys: []string{options[2].Key, options[1].Key, options[0].Key}}
	selected, ok := req.selectedRepos(r.Repositories)
	if !ok {
		t.Fatal("valid repository selection rejected")
	}
	done := make(chan discussionDiff, 1)
	go func() { done <- h.discussionChanges(t.Context(), f.designated.ID, r, selected) }()
	// No remote or credential is available. Only working-tree diffs may
	// be requested, not the obsolete recorded checkout comparison.
	for range len(wanted) {
		select {
		case message := <-conn.send:
			req := message.WorkspaceRequest
			if req == nil || len(req.Repositories) != 1 {
				t.Fatalf("unlabelled multi-repository request: %+v", req)
			}
			name := req.Repositories[0].Name
			if name == "" {
				t.Fatal("read an unchecked checkout")
			}
			patch := gitwork.ReviewDiff{Repository: name, Diff: discussionPatchForTest(name+".ts", strings.Repeat("x", 15000))}
			if req.Operation != domain.RunnerWorkspaceOperationDiff {
				t.Fatal(req.Operation)
			}
			body, err := json.Marshal(patch)
			if err != nil {
				t.Fatal(err)
			}
			hub.resolveWorkspace(conn, message.RequestID, domain.RunnerWorkspaceResponse{Payload: body})
		case <-time.After(3 * time.Second):
			t.Fatal("missing runner request")
		}
	}
	got := <-done
	if len(got.Coverage) != len(wanted) || got.SkippedRepositories != 0 {
		t.Fatalf("missing diff: %+v", got.Coverage)
	}
	for i, repo := range wanted {
		row := got.Coverage[i]
		if row.Repository != repo.Name || !row.CommittedUnavailable || row.Included != 1 || len(row.Truncated) != 1 || !strings.Contains(got.Text, repo.Name+".ts") {
			t.Fatalf("incomplete or out-of-order report: %+v", row)
		}
	}
}

func TestApprovalDiscussionUsesVerifiedTarget(t *testing.T) {
	f, run, base, head := targetReviewFixture(t)
	h := runsHandlers{deps: &deps{repo: f.s, engine: f.e}}
	got := h.discussionChanges(t.Context(), f.user.ID, run, run.Repositories)
	if len(got.Coverage) != 1 || got.Coverage[0].CommittedUnavailable || got.Coverage[0].HeadSHA != head || got.Coverage[0].TargetSHA != base || !strings.Contains(got.Text, "ours.go") || strings.Contains(got.Text, "upstream.go") {
		t.Fatal("wrong discussion target", got)
	}
	unverified := h.discussionChanges(t.Context(), 9999, run, run.Repositories)
	if len(unverified.Coverage) != 1 || !unverified.Coverage[0].CommittedUnavailable || unverified.Text != "" {
		t.Fatal("borrowed credentials or recorded diff", unverified)
	}
}
