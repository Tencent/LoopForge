package tracker

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// githubAccountFixture gives the project Owner two github.com accounts and
// chooses the second one for acme/api.
func githubAccountFixture(t *testing.T) (*repo.Store, int64, string, string) {
	t.Helper()
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if err := store.PutUser(domain.User{ID: 901, LoginName: "tracker-owner"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutProject(domain.Project{ID: "proj-tracker", Name: "Tracker", OwnerID: 901}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRepository(domain.Repository{
		ID: "repo-api", ProjectID: "proj-tracker", Name: "api", Provider: "github",
		GongfengProjectID: "github:acme/api", CloneURL: "https://github.com/acme/api.git", DefaultBranch: "main",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveGitHTTPCredential(901, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub · current", Host: "github.com", Platform: domain.GitPlatformGitHub},
		Token:             "current-token",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveGitHTTPCredential(901, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub · chosen", Host: "github.com", Platform: domain.GitPlatformGitHub},
		Token:             "chosen-token",
	}); err != nil {
		t.Fatal(err)
	}
	credentials, err := store.GitHTTPCredentials(901)
	if err != nil {
		t.Fatal(err)
	}
	chosen := ""
	for _, credential := range credentials {
		if credential.Name == "GitHub · chosen" {
			chosen = credential.ID
		}
	}
	if err := store.SaveGitRepositoryAccount(901, "github.com", "acme/api", chosen); err != nil {
		t.Fatal(err)
	}
	return store, 901, "current-token", "chosen-token"
}

// trackerGitHubServer records the token of every request and answers the merge
// workflow.
func trackerGitHubServer(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var tokens []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		tokens = append(tokens, r.Header.Get("Authorization"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/api/pulls":
			if r.URL.Query().Get("base") == "main" {
				_, _ = w.Write([]byte(`[{"number":7,"state":"open","head":{"ref":"feature/work","sha":"head-sha"},"base":{"ref":"main"}}]`))
				return
			}
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/acme/api/pulls":
			_, _ = w.Write([]byte(`{"number":7,"state":"open","head":{"ref":"feature/work","sha":"head-sha"},"base":{"ref":"main"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/api/pulls/7/merge":
			_ = json.NewEncoder(w).Encode(map[string]bool{"merged": true})
		default:
			t.Logf("unexpected request %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	get := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), tokens...)
	}
	return srv, get
}

func TestGitHubMergeUsesResponsibleRepositoryAccount(t *testing.T) {
	store, ownerID, currentToken, chosenToken := githubAccountFixture(t)
	srv, tokens := trackerGitHubServer(t)
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, store)
	s.githubAPIBase = srv.URL

	if _, err := s.EnsureAndMergeBranchMRAs(ownerID, "github:acme/api", "feature/work", "main", "Title", ""); err != nil {
		t.Fatalf("merge as the responsible member: %v", err)
	}
	for _, token := range tokens() {
		if token != "Bearer "+chosenToken {
			t.Fatalf("merge used %q, want the chosen repository account", token)
		}
	}

	// The legacy entry point (no actor) resolves the Owner, whose choice for
	// the repository still decides the account.
	s2 := NewService()
	s2.ConfigureWithStore(domain.SyncConfig{}, store)
	s2.githubAPIBase = srv.URL
	if _, err := s2.EnsureAndMergeBranchMR("github:acme/api", "feature/work", "main", "Title", ""); err != nil {
		t.Fatalf("legacy merge: %v", err)
	}
	all := tokens()
	if got := all[len(all)-1]; got != "Bearer "+chosenToken {
		t.Fatalf("legacy merge used %q, want the Owner's repository account", got)
	}
	_ = currentToken
}

func TestFindBranchMRsIntoUsesRepositoryAccount(t *testing.T) {
	store, ownerID, currentToken, chosenToken := githubAccountFixture(t)
	srv, tokens := trackerGitHubServer(t)
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, store)
	s.githubAPIBase = srv.URL

	mrs, err := s.FindBranchMRsInto(domain.BranchMRQuery{
		ProjectID: "proj-tracker", RemoteProject: "github:acme/api",
		SourceBranch: "feature/work", TargetBranch: "main",
		ResponsibleUserID: ownerID, GitToken: "ignored-run-token",
	})
	if err != nil || len(mrs) != 1 {
		t.Fatalf("mrs = %+v (%v)", mrs, err)
	}
	all := tokens()
	if len(all) == 0 || all[0] != "Bearer "+chosenToken {
		t.Fatalf("verification used %v, want the repository account (current is %q)", all, currentToken)
	}
	if all[0] == "Bearer ignored-run-token" {
		t.Fatal("the run token must no longer authenticate GitHub reads")
	}
}

func TestGitHubClientNeverUsesOwnerTokenForAnotherMember(t *testing.T) {
	store, _, _, _ := githubAccountFixture(t)
	// A member without an account cannot borrow the Owner's token.
	if err := store.PutUser(domain.User{ID: 902, LoginName: "tracker-member"}); err != nil {
		t.Fatal(err)
	}
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, store)
	if _, _, err := s.githubClientAs("github:acme/api", 902); err == nil {
		t.Fatal("a member without a github.com account must not authenticate as the Owner")
	}
}

func TestPullGitHubIssuesUsesOwnerRepositoryAccount(t *testing.T) {
	store, _, _, chosenToken := githubAccountFixture(t)
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		if r.URL.Path != "/repos/acme/api/issues" {
			t.Logf("unexpected request %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": 1, "number": 2, "title": "Imported", "body": "Body", "state": "open", "html_url": "https://github.com/acme/api/issues/2"},
		})
	}))
	defer srv.Close()
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, store)
	s.githubAPIBase = srv.URL
	_, _ = url.Parse("https://github.com/acme/api")
	repository, _ := store.Repository("repo-api")
	if _, err := s.pullGitHubIssues(store, repository); err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(seen) == 0 || seen[0] != "Bearer "+chosenToken {
		t.Fatalf("import used %v, want the Owner's chosen repository account", seen)
	}
}
