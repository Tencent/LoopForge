package tracker

// Opt-in real GitHub acceptance. Uses two throwaway branches; never merges
// into the default branch. The caller must explicitly authorize the repository.
import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestGitHubLiveImportAndDelivery(t *testing.T) {
	if os.Getenv("AGENTFLOW_GITHUB_LIVE_WRITE") != "1" {
		t.Skip("opt in with AGENTFLOW_GITHUB_LIVE_WRITE=1 and a disposable repository/token file")
	}
	path := os.Getenv("AGENTFLOW_GITHUB_LIVE_REPO")
	info, ok := domain.ParseRepositoryURL("https://github.com/" + path)
	if !ok || strings.EqualFold(path, "Tencent/LoopForge") || info.Project != "github:"+path {
		t.Fatal("an explicitly authorized test repository is required")
	}
	raw, err := os.ReadFile(os.Getenv("AGENTFLOW_GITHUB_LIVE_TOKEN_FILE"))
	if err != nil || strings.TrimSpace(string(raw)) == "" {
		t.Fatal("a protected GitHub token file is required")
	}
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.PutUser(domain.User{LoginName: "live-owner"}); err != nil {
		t.Fatal(err)
	}
	u, _ := st.UserByLoginName("live-owner")
	if err := st.SaveGitHTTPCredential(u.ID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub", Host: "github.com", Platform: domain.GitPlatformGitHub},
		Token:             strings.TrimSpace(string(raw)),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutProject(domain.Project{ID: "live-github", Name: "GitHub live test", OwnerID: u.ID}); err != nil {
		t.Fatal(err)
	}
	r := domain.Repository{ID: "live-repository", ProjectID: "live-github", Provider: "github", Name: info.Name, GongfengProjectID: info.Project, WebURL: info.WebURL, DefaultBranch: "main"}
	if err := st.PutRepository(r); err != nil {
		t.Fatal(err)
	}
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	g, err := s.githubClient(info.Project)
	if err != nil {
		t.Fatal(err)
	}
	if g.token == "" {
		t.Fatal("GitHub credential did not resolve for repository owner")
	}
	call := func(method, suffix string, in, out any) {
		t.Helper()
		if err := g.request(method, suffix, in, out); err != nil {
			t.Fatalf("%s %s: %v", method, suffix, err)
		}
	}
	var remote struct {
		DefaultBranch string `json:"default_branch"`
		Private       bool   `json:"private"`
		FullName      string `json:"full_name"`
	}
	call("GET", "", nil, &remote)
	if !remote.Private || !strings.EqualFold(remote.FullName, path) || remote.DefaultBranch == "" {
		t.Fatal("live delivery requires a private test repository matching the configured name")
	}
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	call("GET", "/git/ref/heads/"+url.PathEscape(remote.DefaultBranch), nil, &ref)
	if ref.Object.SHA == "" {
		t.Fatal("missing default branch revision")
	}
	stamp := fmt.Sprintf("codex/loopforge-e2e-%d", time.Now().UnixNano())
	base, head := stamp+"-base", stamp+"-change"
	for _, branch := range []string{base, head} {
		call("POST", "/git/refs", map[string]any{"ref": "refs/heads/" + branch, "sha": ref.Object.SHA}, nil)
		defer func(branch string) {
			if err := g.request("DELETE", "/git/refs/heads/"+url.PathEscape(branch), nil, nil); err != nil {
				t.Errorf("cleanup branch: %v", err)
			}
		}(branch)
	}
	var issue struct {
		Number int `json:"number"`
	}
	call("POST", "/issues", map[string]any{"title": "LoopForge live acceptance " + stamp, "body": "Disposable integration fixture; automatically closed."}, &issue)
	defer func() {
		if err := g.request("PATCH", fmt.Sprintf("/issues/%d", issue.Number), map[string]string{"state": "closed"}, nil); err != nil {
			t.Errorf("cleanup issue: %v", err)
		}
	}()
	id := fmt.Sprintf("gh-%s-%d", r.ID, issue.Number)
	// GitHub's issue listing can lag a successful create/close response.
	awaitIssue := func(status string) domain.Issue {
		t.Helper()
		for attempt := 0; attempt < 25; attempt++ {
			if _, err := s.pullGitHubIssues(st, r); err != nil {
				t.Fatal(err)
			}
			local, found := st.Issue(id)
			if found && local.Source == "github" && local.Status == status {
				return local
			}
			time.Sleep(time.Second)
		}
		t.Fatalf("GitHub listing did not synchronize %s to %s", id, status)
		return domain.Issue{}
	}
	local := awaitIssue("todo")
	t.Logf("Imported private test issue #%d", issue.Number)
	local.Description = "Locally clarified brief"
	if err := st.PutIssue(local); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pullGitHubIssues(st, r); err != nil {
		t.Fatal(err)
	}
	local, _ = st.Issue(id)
	if local.Description != "Locally clarified brief" {
		t.Fatal("sync overwrote local clarification")
	}
	if os.Getenv("AGENTFLOW_GITHUB_LIVE_FIELDS") == "1" {
		ctx := context.Background()
		writer := githubFields{base: g.base, project: r.ProjectID, Token: g.token, Repositories: map[string]string{r.ID: path}, WriteBack: true}
		plan, err := PreviewFields(ctx, writer, local, u.ID)
		if err != nil || len(plan.Changes) != 1 {
			t.Fatalf("field preview failed: %v", err)
		}
		var lease int64
		updated, err := ApplyFields(ctx, writer, local, u.ID, plan.Revision, func() error {
			var e error
			lease, e = st.BeginTrackerPush(ctx, local, u, plan.Revision)
			return e
		})
		if err != nil || lease == 0 || updated.Description != local.Description {
			t.Fatalf("field read-back failed: %v", err)
		}
		if err := st.FinishTrackerPush(ctx, local, u, lease, updated, false); err != nil {
			t.Fatal(err)
		}
		local, _ = st.Issue(id)
		if preview, err := PreviewFields(ctx, writer, local, u.ID); err != nil || !preview.Unchanged {
			t.Fatalf("field update not idempotent: %v", err)
		}
		local.Title = "Local title " + stamp
		if err := st.PutIssue(local); err != nil {
			t.Fatal(err)
		}
		stale, err := PreviewFields(ctx, writer, local, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		call("PATCH", fmt.Sprintf("/issues/%d", issue.Number), map[string]string{"title": "Independent edit " + stamp}, nil)
		if _, err := ApplyFields(ctx, writer, local, u.ID, stale.Revision, func() error { t.Fatal("stale update reached reservation"); return nil }); !errors.Is(err, ErrPushConflict) {
			t.Fatalf("conflict not detected: %v", err)
		}
		if _, err := s.pullGitHubIssues(st, r); err != nil {
			t.Fatal(err)
		}
		if saved, _ := st.Issue(id); saved.Title != local.Title {
			t.Fatal("sync overwrote local title")
		}
		t.Log("Verified confirmed body update, idempotence, concurrent edit rejection and local title preservation")
	}
	filename := "loopforge-e2e-" + strings.TrimPrefix(stamp, "codex/loopforge-e2e-") + ".txt"
	call("PUT", "/contents/"+filename, map[string]string{"message": "test: isolated LoopForge delivery", "branch": head, "content": base64.StdEncoding.EncodeToString([]byte("live-delivery-ok\n"))}, nil)
	verifyBranch := base
	if os.Getenv("AGENTFLOW_GITHUB_LIVE_DRAFT") == "1" {
		verifyBranch = head
		var draft struct {
			Number int  `json:"number"`
			Draft  bool `json:"draft"`
		}
		call("POST", "/pulls", map[string]any{"title": "LoopForge private test " + stamp, "head": head, "base": base, "draft": true}, &draft)
		defer func() {
			if err := g.request("PATCH", fmt.Sprintf("/pulls/%d", draft.Number), map[string]string{"state": "closed"}, nil); err != nil {
				t.Errorf("cleanup test draft: %v", err)
			}
		}()
		d, found, err := s.FindBranchMR(info.Project, head)
		if err != nil || !draft.Draft || !found || d.State != "opened" || d.TargetBranch != base || d.IID != draft.Number {
			t.Fatalf("draft not found or mismatched, found=%v err=%v", found, err)
		}
		t.Logf("Verified test draft #%d on isolated branches", draft.Number)
	} else {
		pr, err := s.EnsureAndMergeBranchMR(info.Project, head, base, "LoopForge isolated delivery acceptance", "Only merges disposable test branches. Default branch remains unchanged.")
		if err != nil {
			t.Fatal(err)
		}
		delivery, found, err := s.FindBranchMR(info.Project, head)
		if err != nil || !found || delivery.State != "merged" {
			t.Fatalf("delivery state: %+v found=%v err=%v", delivery, found, err)
		}
		t.Log("Created acceptance PR:", delivery.URL)
		if again, err := s.EnsureAndMergeBranchMR(info.Project, head, base, "", ""); err != nil || again != pr {
			t.Fatalf("idempotent merge: %s %v", again, err)
		}
	}
	var content struct {
		Content string `json:"content"`
	}
	call("GET", "/contents/"+filename+"?ref="+url.QueryEscape(verifyBranch), nil, &content)
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(content.Content, "\n", ""))
	if err != nil || string(decoded) != "live-delivery-ok\n" {
		t.Fatal("delivery content mismatch")
	}
	call("PATCH", fmt.Sprintf("/issues/%d", issue.Number), map[string]string{"state": "closed"}, nil)
	awaitIssue("closed")
	t.Log("Verified local description preservation and closed issue sync")
	var unchanged struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	call("GET", "/git/ref/heads/"+url.PathEscape(remote.DefaultBranch), nil, &unchanged)
	if unchanged.Object.SHA != ref.Object.SHA {
		t.Fatal("default branch changed during acceptance")
	}
}
