package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestGitHubRepositoryKey(t *testing.T) {
	cases := []struct {
		remote, host, path string
		ok                 bool
	}{
		{"https://github.com/Org/Repo.git", "github.com", "org/repo", true},
		{"https://github.com/Org/Repo", "github.com", "org/repo", true},
		{"git@github.com:org/repo.git", "github.com", "org/repo", true},
		{"ssh://git@github.com/org/repo.git", "github.com", "org/repo", true},
		{"github:org/repo", "github.com", "org/repo", true},
		{"https://gitlab.com/org/repo.git", "", "", false},
		{"git@gitlab.example.com:group/app.git", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		host, path, ok := GitHubRepositoryKey(c.remote)
		if ok != c.ok || host != c.host || path != c.path {
			t.Errorf("GitHubRepositoryKey(%q) = %q, %q, %v; want %q, %q, %v", c.remote, host, path, ok, c.host, c.path, c.ok)
		}
	}
}

func TestLookupGitHTTPCredentialPrefersRepositoryKey(t *testing.T) {
	credentials := map[string]GitHTTPExecutionCredential{
		"github.com":          {GitHTTPCredential: GitHTTPCredential{ID: "current", Host: "github.com"}, Token: "current-token"},
		"github.com/acme/api": {GitHTTPCredential: GitHTTPCredential{ID: "chosen", Host: "github.com"}, Token: "chosen-token"},
	}
	if got, ok := LookupGitHTTPCredential(credentials, "github.com", "ACME/API.git"); !ok || got.Token != "chosen-token" {
		t.Fatalf("repository key: %+v %v", got, ok)
	}
	if got, ok := LookupGitHTTPCredential(credentials, "github.com", "acme/other"); !ok || got.Token != "current-token" {
		t.Fatalf("host fallback: %+v %v", got, ok)
	}
	if got, ok := LookupGitHTTPCredential(credentials, "github.com", ""); !ok || got.Token != "current-token" {
		t.Fatalf("no repository: %+v %v", got, ok)
	}
	if _, ok := LookupGitHTTPCredential(nil, "github.com", "acme/api"); ok {
		t.Fatal("an empty map must not resolve")
	}
}

func TestGitHubMCPCredential(t *testing.T) {
	credentials := map[string]GitHTTPExecutionCredential{
		"github.com":            {GitHTTPCredential: GitHTTPCredential{ID: "current"}, Token: "current-token"},
		"github.com/acme/api":   {GitHTTPCredential: GitHTTPCredential{ID: "alice"}, Token: "alice-token"},
		"github.com/acme/web":   {GitHTTPCredential: GitHTTPCredential{ID: "alice"}, Token: "alice-token"},
		"github.com/acme/other": {GitHTTPCredential: GitHTTPCredential{ID: "bob"}, Token: "bob-token"},
	}
	if token, ambiguous := GitHubMCPCredential(credentials, []string{"https://github.com/acme/api.git", "https://github.com/acme/web"}); ambiguous || token != "alice-token" {
		t.Fatalf("single account = %q %v", token, ambiguous)
	}
	if token, ambiguous := GitHubMCPCredential(credentials, []string{"https://github.com/acme/api", "https://github.com/acme/other"}); !ambiguous || token != "" {
		t.Fatalf("multiple accounts = %q %v", token, ambiguous)
	}
	if token, ambiguous := GitHubMCPCredential(credentials, nil); ambiguous || token != "current-token" {
		t.Fatalf("no repository = %q %v", token, ambiguous)
	}
}

func TestGitHubAccountErrorMessages(t *testing.T) {
	noAccount := (&GitHubAccountError{Code: GitAccountNoAccount, RepoPath: "acme/api"}).Error()
	if !strings.Contains(noAccount, "运行责任人未连接可用的 GitHub 账号，无法访问 acme/api") {
		t.Fatalf("no_account = %q", noAccount)
	}
	if dialogue := (&GitHubAccountError{Code: GitAccountNoAccount, RepoPath: "acme/api", Dialogue: true}).Error(); !strings.HasPrefix(dialogue, "你未连接可用的 GitHub 账号") {
		t.Fatalf("dialogue = %q", dialogue)
	}
	expired := (&GitHubAccountError{Code: GitAccountExpired, Account: "GitHub · alice"}).Error()
	if !strings.HasPrefix(expired, "GitHub 账号 GitHub · alice 授权已过期，请重新连接") {
		t.Fatalf("expired = %q", expired)
	}
	noAccess := (&GitHubAccountError{Code: GitAccountNoAccess, Account: "GitHub · alice", RepoPath: "acme/api"}).Error()
	if !strings.HasPrefix(noAccess, "GitHub 账号 GitHub · alice 无权访问 acme/api") {
		t.Fatalf("no_access = %q", noAccess)
	}
	cause := errors.New("fatal: Authentication failed")
	wrapped := &GitHubAccountError{Code: GitAccountNoAccess, Account: "a", RepoPath: "acme/api", Err: cause}
	if !strings.Contains(wrapped.Error(), "fatal: Authentication failed") || !errors.Is(wrapped, cause) {
		t.Fatalf("wrapped = %q", wrapped.Error())
	}
}

func TestGitHubAccountErrorIssue(t *testing.T) {
	issue := (&GitHubAccountError{
		Code: GitAccountNoAccess, Host: "github.com", RepoPath: "acme/api",
		RepositoryID: "repo-1", ProjectID: "proj-1", Account: "GitHub · alice",
	}).Issue()
	if issue.Code != GitAccountNoAccess || issue.RepositoryID != "repo-1" || issue.ProjectID != "proj-1" || issue.Account != "GitHub · alice" {
		t.Fatalf("issue = %+v", issue)
	}
	noAccount := (&GitHubAccountError{Code: GitAccountNoAccount, RepoPath: "acme/api", Account: "ignored"}).Issue()
	if noAccount.Account != "" || noAccount.Host != "github.com" {
		t.Fatalf("no_account issue = %+v", noAccount)
	}
}
