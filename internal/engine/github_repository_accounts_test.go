package engine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func repositoryAccountStore(t *testing.T) (*repo.Store, int64, string, string) {
	t.Helper()
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if err := store.PutUser(domain.User{ID: 801, LoginName: "engine-account-alice"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutProject(domain.Project{ID: "proj-engine", Name: "Engine", OwnerID: 801}); err != nil {
		t.Fatal(err)
	}
	for _, repository := range []domain.Repository{
		{ID: "repo-x", ProjectID: "proj-engine", Name: "x", Provider: "github", GongfengProjectID: "github:acme/x", CloneURL: "https://github.com/acme/x.git", DefaultBranch: "main"},
		{ID: "repo-y", ProjectID: "proj-engine", Name: "y", Provider: "github", GongfengProjectID: "github:acme/y", CloneURL: "https://github.com/acme/y.git", DefaultBranch: "main"},
	} {
		if err := store.PutRepository(repository); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SaveGitHTTPCredential(801, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub · current", Host: "github.com", Platform: domain.GitPlatformGitHub},
		Token:             "current-token",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveGitHTTPCredential(801, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub · chosen", Host: "github.com", Platform: domain.GitPlatformGitHub},
		Token:             "chosen-token",
	}); err != nil {
		t.Fatal(err)
	}
	credentials, err := store.GitHTTPCredentials(801)
	if err != nil {
		t.Fatal(err)
	}
	chosen := ""
	for _, credential := range credentials {
		if credential.Name == "GitHub · chosen" {
			chosen = credential.ID
		}
	}
	if chosen == "" {
		t.Fatal("chosen account missing")
	}
	if err := store.SaveGitRepositoryAccount(801, "github.com", "acme/x", chosen); err != nil {
		t.Fatal(err)
	}
	return store, 801, "current-token", "chosen-token"
}

func TestRunGitHTTPCredentialsAddsRepositoryKeys(t *testing.T) {
	store, userID, currentToken, chosenToken := repositoryAccountStore(t)
	run := domain.Run{
		ExecutionContext: domain.TelemetryContext{ProjectID: "proj-engine", ResponsibleUserID: userID},
		Repositories: []domain.RepositoryContext{
			{RepositoryID: "repo-x", CloneURL: "https://github.com/acme/x.git"},
			{RepositoryID: "repo-y", CloneURL: "https://github.com/acme/y.git"},
		},
	}
	credentials := RunGitHTTPCredentials(context.Background(), store, run, userID)
	if got := credentials[domain.GitRepositoryCredentialKey("github.com", "acme/x")].Token; got != chosenToken {
		t.Fatalf("X token = %q, want the chosen account", got)
	}
	if got := credentials[domain.GitRepositoryCredentialKey("github.com", "acme/y")].Token; got != currentToken {
		t.Fatalf("Y token = %q, want the current account", got)
	}
	if got := credentials["github.com"].Token; got != currentToken {
		t.Fatalf("host token = %q", got)
	}
}

func TestResolveGitIdentityPerRepository(t *testing.T) {
	store, userID, currentToken, chosenToken := repositoryAccountStore(t)
	e := New(store, nil)
	e.ResolveGitCommitIdentity = func(_ context.Context, _ int64, cred domain.GitHTTPCredentialSecret) (string, string) {
		switch cred.Token {
		case chosenToken:
			return "Chosen", "chosen@example.test"
		case currentToken:
			return "Current", "current@example.test"
		}
		return "", ""
	}
	run := domain.Run{
		ExecutionContext: domain.TelemetryContext{ProjectID: "proj-engine", ResponsibleUserID: userID},
		Repositories: []domain.RepositoryContext{
			{RepositoryID: "repo-x", CloneURL: "https://github.com/acme/x.git"},
			{RepositoryID: "repo-y", CloneURL: "https://github.com/acme/y.git"},
		},
	}
	credentials := RunGitHTTPCredentials(context.Background(), store, run, userID)
	x := e.resolveRepositoryGitIdentity(userID, "https://github.com/acme/x.git", credentials)
	if x.name != "Chosen" || x.email != "chosen@example.test" {
		t.Fatalf("X identity = %+v", x)
	}
	y := e.resolveRepositoryGitIdentity(userID, "https://github.com/acme/y.git", credentials)
	if y.name != "Current" || y.email != "current@example.test" {
		t.Fatalf("Y identity = %+v", y)
	}
	identities := e.repositoryGitIdentities(run, credentials)
	if identities["github.com/acme/x"][1] != "chosen@example.test" || identities["github.com/acme/y"][1] != "current@example.test" {
		t.Fatalf("identities = %+v", identities)
	}
}

// A rejected account stops the checkout: the error names the reason and keeps
// the original failure, and no other credential is tried.
func TestGitHubAuthFailureStopsWithoutFallback(t *testing.T) {
	store, userID, _, _ := repositoryAccountStore(t)
	e := New(store, nil)
	classified := 0
	e.ClassifyGitHubAccountFailure = func(_ context.Context, cred domain.GitHTTPCredentialSecret, repoPath string, write bool) string {
		classified++
		if repoPath != "acme/x" || write {
			t.Errorf("classify(%q, write=%v)", repoPath, write)
		}
		return domain.GitAccountNoAccess
	}
	run := domain.Run{
		ExecutionContext: domain.TelemetryContext{ProjectID: "proj-engine", ResponsibleUserID: userID},
		Repository:       domain.RepositoryContext{RepositoryID: "repo-x", CloneURL: "https://github.com/acme/x.git"},
	}
	credentials := RunGitHTTPCredentials(context.Background(), store, run, userID)
	err := e.explainCheckoutAuthFailure(context.Background(),
		errors.New("repository checkout: fatal: Authentication failed for 'https://github.com/acme/x'"), run, credentials)
	var accountErr *domain.GitHubAccountError
	if !errors.As(err, &accountErr) {
		t.Fatalf("error = %v, want a GitHubAccountError", err)
	}
	if accountErr.Code != domain.GitAccountNoAccess || accountErr.RepositoryID != "repo-x" || accountErr.ProjectID != "proj-engine" {
		t.Fatalf("error = %+v", accountErr)
	}
	if classified != 1 {
		t.Fatalf("classification ran %d times, want exactly once", classified)
	}
	if issue := accountErr.Issue(); issue == nil || issue.Code != domain.GitAccountNoAccess {
		t.Fatalf("issue = %+v", issue)
	}
}

func TestExplainCheckoutAuthFailureWithoutAccount(t *testing.T) {
	store, userID, _, _ := repositoryAccountStore(t)
	e := New(store, nil)
	run := domain.Run{
		ExecutionContext: domain.TelemetryContext{ProjectID: "proj-engine", ResponsibleUserID: userID},
		Repository:       domain.RepositoryContext{RepositoryID: "repo-y", CloneURL: "https://github.com/acme/y.git"},
	}
	// An empty snapshot means the actor has no account for the repository.
	err := e.explainCheckoutAuthFailure(context.Background(),
		errors.New("repository checkout: fatal: could not read Username for 'https://github.com'"), run, nil)
	var accountErr *domain.GitHubAccountError
	if !errors.As(err, &accountErr) || accountErr.Code != domain.GitAccountNoAccount {
		t.Fatalf("error = %v", err)
	}
}

func TestRunnerRequiresGitHubRepositoryAccountsVersion(t *testing.T) {
	store, userID, _, _ := repositoryAccountStore(t)
	e := New(store, nil)
	if err := store.PutRunner(domain.Runner{ID: "old", Status: domain.RunnerStatusOnline, RunnerVersion: "0.13.4"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRunner(domain.Runner{ID: "new", Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionGitHubRepositoryAccounts}); err != nil {
		t.Fatal(err)
	}
	repositories := []domain.RepositoryContext{
		{RepositoryID: "repo-x", CloneURL: "https://github.com/acme/x.git"},
		{RepositoryID: "repo-y", CloneURL: "https://github.com/acme/y.git"},
	}
	if err := e.requireRunnerGitHubRepositoryAccounts("old", userID, repositories); !errors.Is(err, errors.New(domain.RunnerGitHubRepositoryAccountsUpgradeMessage)) && (err == nil || err.Error() != domain.RunnerGitHubRepositoryAccountsUpgradeMessage) {
		t.Fatalf("old runner with a differing choice = %v", err)
	}
	if err := e.requireRunnerGitHubRepositoryAccounts("new", userID, repositories); err != nil {
		t.Fatalf("new runner = %v", err)
	}
	// Only the repository using the current account: no upgrade required.
	if err := e.requireRunnerGitHubRepositoryAccounts("old", userID, repositories[1:]); err != nil {
		t.Fatalf("current account on an old runner = %v", err)
	}
}

// A push rejected for lack of permission must name the account that cannot
// write. The read path stays as it was: the same rejected push is never
// explained as a checkout problem.
func TestPushFailureStopsWithoutPushPermission(t *testing.T) {
	store, userID, _, _ := repositoryAccountStore(t)
	e := New(store, nil)
	e.ClassifyGitHubAccountFailure = func(_ context.Context, cred domain.GitHTTPCredentialSecret, repoPath string, write bool) string {
		if !write {
			return ""
		}
		if repoPath != "acme/x" || cred.Token != "chosen-token" {
			t.Errorf("classify(%q, token %q)", repoPath, cred.Token)
		}
		return domain.GitAccountNoAccess
	}
	run := domain.Run{
		ExecutionContext: domain.TelemetryContext{ProjectID: "proj-engine", ResponsibleUserID: userID},
		Repositories:     []domain.RepositoryContext{{RepositoryID: "repo-x", CloneURL: "https://github.com/acme/x.git"}},
	}
	credentials := RunGitHTTPCredentials(context.Background(), store, run, userID)
	pushErr := errors.New("acme/x: git push work: remote: Permission to acme/x.git denied to acme-user\nfatal: unable to access 'https://github.com/acme/x/': The requested URL returned error: 403")
	if read := e.repositoryAuthFailure(context.Background(), pushErr, run, nil, credentials, repositoryAuthCheck{}); read != nil {
		t.Fatalf("a read check classified a rejected push: %v", read)
	}
	err := e.repositoryAuthFailure(context.Background(), pushErr, run, nil, credentials, repositoryAuthCheck{write: true, dialogue: true})
	var accountErr *domain.GitHubAccountError
	if !errors.As(err, &accountErr) {
		t.Fatalf("error = %v, want a GitHubAccountError", err)
	}
	if accountErr.Code != domain.GitAccountNoAccess || !accountErr.Dialogue {
		t.Fatalf("error = %+v", accountErr)
	}
	if !strings.Contains(err.Error(), "GitHub 账号 GitHub · chosen 无权访问 acme/x") {
		t.Fatalf("error text = %q", err.Error())
	}
	issue := accountErr.Issue()
	if issue == nil || issue.Code != domain.GitAccountNoAccess || issue.RepositoryID != "repo-x" || issue.ProjectID != "proj-engine" {
		t.Fatalf("issue = %+v", issue)
	}
	// The account really is present, so nothing may report "no account".
	if issue.Code == domain.GitAccountNoAccount || issue.Account != "GitHub · chosen" {
		t.Fatalf("issue account = %+v", issue)
	}
}

// Only a push counts as a write: a checkout failure must never be explained by
// a missing push permission.
func TestGitWriteFailureRecognizesOnlyPushes(t *testing.T) {
	for _, message := range []string{
		"acme/x: git push work: remote rejected",
		"acme/x: 直推 integrate: failed",
		"remote: pre-receive hook declined",
	} {
		if !gitWriteFailure.MatchString(message) {
			t.Errorf("%q not recognized as a write", message)
		}
	}
	for _, message := range []string{
		"repository checkout: fatal: Authentication failed for 'https://github.com/acme/x'",
		"git fetch origin: could not read Username for 'https://github.com'",
	} {
		if gitWriteFailure.MatchString(message) {
			t.Errorf("%q wrongly recognized as a write", message)
		}
	}
}
