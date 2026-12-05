package tracker

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGitHubImportPreservesLocalWorkAndMergeChecksConfirmation(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutUser(domain.User{LoginName: "github-owner", GitToken: "project-owner-token"}); err != nil {
		t.Fatal(err)
	}
	u, _ := st.UserByLoginName("github-owner")
	if err := st.SaveGitHTTPCredential(u.ID, "", domain.GitHTTPCredentialSecret{GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub", Host: "github.com", Platform: domain.GitPlatformGitHub}, Token: "project-owner-token"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutProject(domain.Project{ID: "public", Name: "Public", OwnerID: u.ID}); err != nil {
		t.Fatal(err)
	}
	r := domain.Repository{ID: "github-repo", ProjectID: "public", Provider: "github", Name: "repo", GongfengProjectID: "github:example/repo", DefaultBranch: "main", WebURL: "https://github.com/example/repo"}
	if err := st.PutRepository(r); err != nil {
		t.Fatal(err)
	}
	mergeAllowed := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer project-owner-token" {
			t.Errorf("wrong actor credential")
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/repos/example/repo/issues":
			_, _ = w.Write([]byte(`[{"id":10,"number":2,"title":"Remote issue","body":"Original brief","state":"open","html_url":"https://github.com/example/repo/issues/2"},{"id":11,"number":3,"title":"PR","pull_request":{}}]`))
		case r.Method == "GET" && r.URL.Path == "/repos/example/repo/pulls":
			_, _ = w.Write([]byte(`[{"number":7,"state":"open","head":{"ref":"feature/work","sha":"expected-head"},"base":{"ref":"main"}}]`))
		case r.Method == "PUT" && r.URL.Path == "/repos/example/repo/pulls/7/merge":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["sha"] != "expected-head" {
				t.Error("merge must bind to the observed head")
			}
			_ = json.NewEncoder(w).Encode(map[string]bool{"merged": mergeAllowed})
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	s.githubAPIBase = srv.URL
	if n, err := s.pullGitHubIssues(st, r); err != nil || n != 1 {
		t.Fatalf("import: %d %v", n, err)
	}
	issue, ok := st.Issue("gh-github-repo-2")
	if !ok || issue.Source != "github" {
		t.Fatalf("issue: %+v", issue)
	}
	issue.Description = "Locally clarified requirement"
	issue.Status = "in_progress"
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pullGitHubIssues(st, r); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Issue(issue.ID); got.Description != issue.Description || got.Status != "in_progress" {
		t.Fatalf("local work overwritten: %+v", got)
	}
	if _, err := s.EnsureAndMergeBranchMR(r.GongfengProjectID, "feature/work", "main", "Title", "", ""); err == nil {
		t.Fatal("HTTP success without merged=true was reported as merged")
	}
	mergeAllowed = true
	if ref, err := s.EnsureAndMergeBranchMR(r.GongfengProjectID, "feature/work", "main", "Title", "", ""); err != nil || ref != "#7" {
		t.Fatalf("merge: %s %v", ref, err)
	}
}

func TestGitHubPullMergedRefAndDeliveryState(t *testing.T) {
	at := time.Date(2026, 11, 13, 4, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		pull   githubPull
		merged bool
		state  string
	}{
		{"merged flag", githubPull{Number: 7, Merged: true, State: "closed"}, true, "merged"},
		{"merged_at only", githubPull{Number: 7, MergedAt: &at, State: "closed"}, true, "merged"},
		{"closed unmerged", githubPull{Number: 7, State: "closed"}, false, "closed"},
		{"open", githubPull{Number: 7, State: "open"}, false, "opened"},
	}
	for _, c := range cases {
		if got := c.pull.merged(); got != c.merged {
			t.Fatalf("%s: merged()=%v want %v", c.name, got, c.merged)
		}
		if got := c.pull.delivery("github:example/repo").State; got != c.state {
			t.Fatalf("%s: delivery state=%q want %q", c.name, got, c.state)
		}
		if got := c.pull.ref(); got != "#7" {
			t.Fatalf("%s: ref()=%q", c.name, got)
		}
	}
}

func TestGitHubMergeBranchShortCircuitsMergedPullAndReopensClosed(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutUser(domain.User{LoginName: "github-owner", GitToken: "project-owner-token"}); err != nil {
		t.Fatal(err)
	}
	u, _ := st.UserByLoginName("github-owner")
	if err := st.SaveGitHTTPCredential(u.ID, "", domain.GitHTTPCredentialSecret{GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub", Host: "github.com", Platform: domain.GitPlatformGitHub}, Token: "project-owner-token"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutProject(domain.Project{ID: "public", Name: "Public", OwnerID: u.ID}); err != nil {
		t.Fatal(err)
	}
	r := domain.Repository{ID: "github-repo", ProjectID: "public", Provider: "github", Name: "repo", GongfengProjectID: "github:example/repo", DefaultBranch: "main", WebURL: "https://github.com/example/repo"}
	if err := st.PutRepository(r); err != nil {
		t.Fatal(err)
	}
	pulls := map[string]string{
		"merged-flag": `[{"number":11,"state":"closed","merged":true,"head":{"ref":"merged-flag","sha":"a"},"base":{"ref":"main"}}]`,
		"merged-at":   `[{"number":12,"state":"closed","merged_at":"2026-11-13T04:00:00Z","head":{"ref":"merged-at","sha":"b"},"base":{"ref":"main"}}]`,
		"closed":      `[{"number":13,"state":"closed","head":{"ref":"closed","sha":"c"},"base":{"ref":"main"}}]`,
	}
	var writes []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/repos/example/repo/pulls":
			head := r.URL.Query().Get("head")
			if r.URL.Query().Get("base") != "main" {
				t.Errorf("findPull must filter by target base, got %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(pulls[head[len("example:"):]]))
		case r.Method == "POST" && r.URL.Path == "/repos/example/repo/pulls":
			writes = append(writes, "POST")
			_, _ = w.Write([]byte(`{"number":21,"state":"open","head":{"ref":"closed","sha":"new-head"},"base":{"ref":"main"}}`))
		case r.Method == "PUT" && r.URL.Path == "/repos/example/repo/pulls/21/merge":
			writes = append(writes, "PUT 21")
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["sha"] != "new-head" {
				t.Errorf("merge must bind to the reopened pull head, got %v", body["sha"])
			}
			_ = json.NewEncoder(w).Encode(map[string]bool{"merged": true})
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	s.githubAPIBase = srv.URL

	for branch, want := range map[string]string{"merged-flag": "#11", "merged-at": "#12"} {
		ref, err := s.EnsureAndMergeBranchMR(r.GongfengProjectID, branch, "main", "Title", "", "")
		if err != nil || ref != want {
			t.Fatalf("%s: ref=%q err=%v want %q", branch, ref, err, want)
		}
	}
	if len(writes) != 0 {
		t.Fatalf("already merged pulls must not be re-created or re-merged: %v", writes)
	}
	ref, err := s.EnsureAndMergeBranchMR(r.GongfengProjectID, "closed", "main", "", "", "")
	if err != nil || ref != "#21" {
		t.Fatalf("closed unmerged pull: ref=%q err=%v want #21", ref, err)
	}
	if len(writes) != 2 || writes[0] != "POST" || writes[1] != "PUT 21" {
		t.Fatalf("closed unmerged pull must be re-opened then merged: %v", writes)
	}
}

// Two projects can bind the same GitHub repository. Each import must use the
// Owner of the project it imports into, never the Owner of whichever project
// sorts first.
func TestGitHubImportUsesTheImportingProjectOwnersToken(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	owner := func(login, token string) int64 {
		if err := st.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
		u, _ := st.UserByLoginName(login)
		if token != "" {
			if err := st.SaveGitHTTPCredential(u.ID, "", domain.GitHTTPCredentialSecret{GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub", Host: "github.com", Platform: domain.GitPlatformGitHub}, Token: token}); err != nil {
				t.Fatal(err)
			}
		}
		return u.ID
	}
	// "a-*" sorts before "z-*", so the old code used the a-project Owner's
	// token for every project that binds the repository.
	projects := []struct{ id, login, token string }{
		{"a-no-token", "owner-no-token", ""},
		{"m-member", "owner-with-access", "access-token"},
		{"z-other", "owner-other", "other-token"},
	}
	repos := map[string]domain.Repository{}
	for _, p := range projects {
		if err := st.PutProject(domain.Project{ID: p.id, Name: p.id, OwnerID: owner(p.login, p.token)}); err != nil {
			t.Fatal(err)
		}
		r := domain.Repository{ID: "repo-" + p.id, ProjectID: p.id, Provider: "github", Name: "private", GongfengProjectID: "github:example/private", DefaultBranch: "main", WebURL: "https://github.com/example/private"}
		if err := st.PutRepository(r); err != nil {
			t.Fatal(err)
		}
		repos[p.id] = r
	}
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		seen = append(seen, auth)
		if auth != "Bearer access-token" && auth != "Bearer other-token" {
			w.WriteHeader(http.StatusNotFound) // GitHub hides private repositories
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":10,"number":2,"title":"Private issue","body":"secret","state":"open"}]`))
	}))
	defer srv.Close()
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	s.githubAPIBase = srv.URL

	for _, c := range []struct {
		project, auth string
		imported      bool
	}{
		{"m-member", "Bearer access-token", true},
		{"z-other", "Bearer other-token", true},
		{"a-no-token", "", false},
	} {
		seen = nil
		n, err := s.pullGitHubIssues(st, repos[c.project])
		if len(seen) != 1 || seen[0] != c.auth {
			t.Fatalf("%s: GitHub saw Authorization %q, want %q", c.project, seen, c.auth)
		}
		_, stored := st.Issue("gh-repo-" + c.project + "-2")
		if c.imported != (err == nil && n == 1 && stored) {
			t.Fatalf("%s: imported=%d stored=%v err=%v, want imported=%v", c.project, n, stored, err, c.imported)
		}
	}
}

// A project created without an Owner (a platform administrator may create
// one) has no project-owner GitHub credential. The engine hands the merge and
// resolution paths the Git token the run pushed its work branch with, so both
// still authenticate instead of going out unauthenticated.
func TestGitHubMergeAndFindUseRunTokenWhenProjectHasNoOwner(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutProject(domain.Project{ID: "public", Name: "Public"}); err != nil {
		t.Fatal(err)
	}
	r := domain.Repository{ID: "github-repo", ProjectID: "public", Provider: "github", Name: "repo", GongfengProjectID: "github:example/repo", DefaultBranch: "main", WebURL: "https://github.com/example/repo"}
	if err := st.PutRepository(r); err != nil {
		t.Fatal(err)
	}
	var auth []string
	created := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		auth = append(auth, req.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method == "GET" && req.URL.Path == "/repos/example/repo/pulls":
			_, _ = w.Write([]byte(`[{"number":7,"state":"open","head":{"ref":"feature/work","sha":"head-sha"},"base":{"ref":"main"}}]`))
		case req.Method == "POST" && req.URL.Path == "/repos/example/repo/pulls":
			created++
			_, _ = w.Write([]byte(`{"number":7,"state":"open","head":{"ref":"feature/work","sha":"head-sha"},"base":{"ref":"main"}}`))
		case req.Method == "PUT" && req.URL.Path == "/repos/example/repo/pulls/7/merge":
			_ = json.NewEncoder(w).Encode(map[string]bool{"merged": true})
		default:
			t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	s.githubAPIBase = srv.URL

	ref, err := s.EnsureAndMergeBranchMR(r.GongfengProjectID, "feature/work", "main", "Title", "Body", "run-token")
	if err != nil || ref != "#7" {
		t.Fatalf("merge: ref=%q err=%v", ref, err)
	}
	delivery, found, err := s.FindBranchMR(r.GongfengProjectID, "feature/work", "run-token")
	if err != nil || !found || delivery.IID != 7 {
		t.Fatalf("find: found=%v iid=%v err=%v", found, delivery.IID, err)
	}
	if len(auth) == 0 {
		t.Fatal("no requests reached GitHub")
	}
	for _, header := range auth {
		if header != "Bearer run-token" {
			t.Fatalf("GitHub saw Authorization %q, want the run's token", header)
		}
	}
}

// An ownerless project with no pull open yet creates the PR with the run's
// token too (review follow-up: the GET stub always answered with an existing
// PR, so the POST /pulls create path was never exercised).
func TestGitHubMergeCreatesPullWithRunTokenWhenNoneExists(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutProject(domain.Project{ID: "public", Name: "Public"}); err != nil {
		t.Fatal(err)
	}
	r := domain.Repository{ID: "github-repo", ProjectID: "public", Provider: "github", Name: "repo", GongfengProjectID: "github:example/repo", DefaultBranch: "main", WebURL: "https://github.com/example/repo"}
	if err := st.PutRepository(r); err != nil {
		t.Fatal(err)
	}
	var auth []string
	created := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		auth = append(auth, req.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method == "GET" && req.URL.Path == "/repos/example/repo/pulls":
			_, _ = w.Write([]byte(`[]`))
		case req.Method == "POST" && req.URL.Path == "/repos/example/repo/pulls":
			created++
			_, _ = w.Write([]byte(`{"number":13,"state":"open","head":{"ref":"feature/work","sha":"head-sha"},"base":{"ref":"main"}}`))
		case req.Method == "PUT" && req.URL.Path == "/repos/example/repo/pulls/13/merge":
			_ = json.NewEncoder(w).Encode(map[string]bool{"merged": true})
		default:
			t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	s.githubAPIBase = srv.URL

	ref, err := s.EnsureAndMergeBranchMR(r.GongfengProjectID, "feature/work", "main", "Title", "Body", "run-token")
	if err != nil || ref != "#13" {
		t.Fatalf("merge: ref=%q err=%v", ref, err)
	}
	if created != 1 {
		t.Fatalf("created %d pull requests, want 1", created)
	}
	for _, header := range auth {
		if header != "Bearer run-token" {
			t.Fatalf("GitHub saw Authorization %q, want the run's token", header)
		}
	}
}

// A failed merge names the credential that actually sent the request. The run
// token is used when the run pushed with one, so the error must not send the
// user to the project Owner's (unused, possibly absent) token, and a run token
// must never leak into the message.
func TestGitHubMergeErrorNamesTheRunToken(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutProject(domain.Project{ID: "public", Name: "Public"}); err != nil {
		t.Fatal(err)
	}
	r := domain.Repository{ID: "github-repo", ProjectID: "public", Provider: "github", Name: "repo", GongfengProjectID: "github:example/repo", DefaultBranch: "main", WebURL: "https://github.com/example/repo"}
	if err := st.PutRepository(r); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method == "GET" && req.URL.Path == "/repos/example/repo/pulls":
			_, _ = w.Write([]byte(`[{"number":9,"state":"open","head":{"ref":"feature/work","sha":"head-sha"},"base":{"ref":"main"}}]`))
		case req.Method == "PUT" && req.URL.Path == "/repos/example/repo/pulls/9/merge":
			w.WriteHeader(http.StatusForbidden) // the token may push but not merge
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	s.githubAPIBase = srv.URL

	_, err = s.EnsureAndMergeBranchMR(r.GongfengProjectID, "feature/work", "main", "Title", "Body", "run-token")
	if err == nil {
		t.Fatal("merge should fail with HTTP 403")
	}
	if !strings.Contains(err.Error(), "本轮责任人的 Git Token") || !strings.Contains(err.Error(), "#9") {
		t.Fatalf("merge error should name the run token and the PR, got %q", err)
	}
	if strings.Contains(err.Error(), "run-token") {
		t.Fatalf("merge error leaks the token: %q", err)
	}
	if strings.Contains(err.Error(), "project owner") {
		t.Fatalf("merge error still points at the project Owner's token: %q", err)
	}
}
