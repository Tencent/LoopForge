package repo

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func openGitRepositoryAccountsStore(t *testing.T) (*Store, int64, int64) {
	t.Helper()
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if err := store.PutUser(domain.User{ID: 701, LoginName: "repo-account-alice"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(domain.User{ID: 702, LoginName: "repo-account-bob"}); err != nil {
		t.Fatal(err)
	}
	return store, 701, 702
}

func saveGitHubAccount(t *testing.T, store *Store, userID int64, name, token string) string {
	t.Helper()
	if err := store.SaveGitHTTPCredential(userID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: name, Host: "github.com", Platform: domain.GitPlatformGitHub},
		Token:             token,
	}); err != nil {
		t.Fatal(err)
	}
	credentials, err := store.GitHTTPCredentials(userID)
	if err != nil {
		t.Fatal(err)
	}
	for _, credential := range credentials {
		if credential.Name == name {
			return credential.ID
		}
	}
	t.Fatalf("account %q was not saved", name)
	return ""
}

func TestGitRepositoryAccountTableMigrates(t *testing.T) {
	store, _, _ := openGitRepositoryAccountsStore(t)
	if !store.DB.Migrator().HasTable("user_git_repository_accounts") {
		t.Fatal("user_git_repository_accounts was not created")
	}
}

func TestSaveGitRepositoryAccountRequiresOwnCredential(t *testing.T) {
	store, alice, bob := openGitRepositoryAccountsStore(t)
	aliceAccount := saveGitHubAccount(t, store, alice, "GitHub · alice", "alice-token")
	if err := store.SaveGitRepositoryAccount(alice, "github.com", "Acme/API", aliceAccount); err != nil {
		t.Fatal(err)
	}
	// Bob cannot point at Alice's account.
	if err := store.SaveGitRepositoryAccount(bob, "github.com", "acme/api", aliceAccount); !errors.Is(err, ErrGitRepositoryAccountUnknownCredential) {
		t.Fatalf("foreign credential error = %v", err)
	}
	if err := store.SaveGitRepositoryAccount(bob, "github.com", "acme/api", "does-not-exist"); !errors.Is(err, ErrGitRepositoryAccountUnknownCredential) {
		t.Fatalf("unknown credential error = %v", err)
	}
	if err := store.SaveGitRepositoryAccount(alice, "github.com", "  ", aliceAccount); !errors.Is(err, ErrGitRepositoryAccountPathRequired) {
		t.Fatalf("empty path error = %v", err)
	}
}

func TestGitRepositoryAccountsArePerUser(t *testing.T) {
	store, alice, bob := openGitRepositoryAccountsStore(t)
	aliceAccount := saveGitHubAccount(t, store, alice, "GitHub · alice", "alice-token")
	bobAccount := saveGitHubAccount(t, store, bob, "GitHub · bob", "bob-token")
	if err := store.SaveGitRepositoryAccount(alice, "github.com", "shared/repo", aliceAccount); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveGitRepositoryAccount(bob, "github.com", "shared/repo", bobAccount); err != nil {
		t.Fatal(err)
	}
	aliceSelections, err := store.GitRepositoryAccounts(alice)
	if err != nil || len(aliceSelections) != 1 || aliceSelections[0].CredentialID != aliceAccount {
		t.Fatalf("alice selections = %+v (%v)", aliceSelections, err)
	}
	bobSelections, err := store.GitRepositoryAccounts(bob)
	if err != nil || len(bobSelections) != 1 || bobSelections[0].CredentialID != bobAccount {
		t.Fatalf("bob selections = %+v (%v)", bobSelections, err)
	}
}

func TestSaveGitRepositoryAccountEmptyFollowsCurrent(t *testing.T) {
	store, alice, _ := openGitRepositoryAccountsStore(t)
	account := saveGitHubAccount(t, store, alice, "GitHub · alice", "alice-token")
	if err := store.SaveGitRepositoryAccount(alice, "github.com", "acme/api", account); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveGitRepositoryAccount(alice, "github.com", "acme/api", ""); err != nil {
		t.Fatal(err)
	}
	selections, err := store.GitRepositoryAccounts(alice)
	if err != nil || len(selections) != 0 {
		t.Fatalf("selections after follow-current = %+v (%v)", selections, err)
	}
}

func TestGitHTTPCredentialForRepositoryPrefersSelection(t *testing.T) {
	store, alice, _ := openGitRepositoryAccountsStore(t)
	// The first account is the current one; a second account is chosen for X.
	_ = saveGitHubAccount(t, store, alice, "GitHub · current", "current-token")
	chosen := saveGitHubAccount(t, store, alice, "GitHub · chosen", "chosen-token")
	if err := store.SaveGitRepositoryAccount(alice, "github.com", "acme/x", chosen); err != nil {
		t.Fatal(err)
	}
	x, source, ok := store.GitHTTPCredentialForRepository(t.Context(), alice, "https://github.com/Acme/X.git")
	if !ok || x.Token != "chosen-token" || source != domain.GitAccountSourceSelected {
		t.Fatalf("X = %+v %q %v", x, source, ok)
	}
	y, source, ok := store.GitHTTPCredentialForRepository(t.Context(), alice, "https://github.com/acme/y.git")
	if !ok || y.Token != "current-token" || source != domain.GitAccountSourceCurrent {
		t.Fatalf("Y = %+v %q %v", y, source, ok)
	}
	// A dangling choice follows the current account instead of failing.
	if err := store.DB.Model(&gitRepositoryAccountRow{}).
		Where("user_id = ? AND repo_path = ?", alice, "acme/x").
		Update("credential_id", "deleted-account").Error; err != nil {
		t.Fatal(err)
	}
	x, source, ok = store.GitHTTPCredentialForRepository(t.Context(), alice, "https://github.com/acme/x.git")
	if !ok || x.Token != "current-token" || source != domain.GitAccountSourceCurrent {
		t.Fatalf("dangling X = %+v %q %v", x, source, ok)
	}
}

func TestDeleteGitHTTPCredentialClearsRepositorySelections(t *testing.T) {
	store, alice, _ := openGitRepositoryAccountsStore(t)
	_ = saveGitHubAccount(t, store, alice, "GitHub · current", "current-token")
	chosen := saveGitHubAccount(t, store, alice, "GitHub · chosen", "chosen-token")
	for _, path := range []string{"acme/x", "acme/y"} {
		if err := store.SaveGitRepositoryAccount(alice, "github.com", path, chosen); err != nil {
			t.Fatal(err)
		}
	}
	paths, err := store.GitRepositoryAccountCredentialIDs(alice, chosen)
	if err != nil || len(paths) != 2 {
		t.Fatalf("affected repositories = %v (%v)", paths, err)
	}
	if err := store.DeleteGitHTTPCredential(alice, chosen); err != nil {
		t.Fatal(err)
	}
	selections, err := store.GitRepositoryAccounts(alice)
	if err != nil || len(selections) != 0 {
		t.Fatalf("selections after delete = %+v (%v)", selections, err)
	}
	credential, source, ok := store.GitHTTPCredentialForRepository(t.Context(), alice, "https://github.com/acme/x")
	if !ok || source != domain.GitAccountSourceCurrent || credential.Token != "current-token" {
		t.Fatalf("after delete = %+v %q %v", credential, source, ok)
	}
}

func TestGitHTTPCredentialsExposeAuthKind(t *testing.T) {
	store, alice, _ := openGitRepositoryAccountsStore(t)
	_ = saveGitHubAccount(t, store, alice, "GitHub · token", "token-value")
	if err := store.SaveGitHubOAuthCredential(alice, 42, "alice-corp", "oauth-value"); err != nil {
		t.Fatal(err)
	}
	credentials, err := store.GitHTTPCredentials(alice)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]string{}
	for _, credential := range credentials {
		kinds[credential.Name] = credential.AuthKind
	}
	if kinds["GitHub · token"] != domain.GitAuthKindToken || kinds["GitHub · alice-corp"] != domain.GitAuthKindOAuth {
		t.Fatalf("auth kinds = %v", kinds)
	}
}

func TestProjectGitCredentialsSkipGitHub(t *testing.T) {
	store, alice, _ := openGitRepositoryAccountsStore(t)
	if err := store.PutProject(domain.Project{ID: "proj-gh", Name: "GH", OwnerID: alice}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRepository(domain.Repository{
		ID: "repo-gh", ProjectID: "proj-gh", Name: "api", Provider: "github",
		GongfengProjectID: "github:acme/api", CloneURL: "https://github.com/acme/api.git", DefaultBranch: "main",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveProjectGitCredential(t.Context(), "proj-gh", domain.ProjectGitCredentialInput{
		Host: "github.com", Username: "shared", Token: "shared-token",
	}); err == nil {
		t.Fatal("github.com must no longer accept a project-shared credential")
	}
	if hosts := store.ProjectGitCredentialHosts(t.Context(), "proj-gh"); len(hosts) != 0 {
		t.Fatalf("project hosts = %v", hosts)
	}
	credentials := store.ExecutionGitHTTPCredentials(t.Context(), "proj-gh", alice, []string{"https://github.com/acme/api.git"})
	if credential, ok := credentials["github.com"]; ok && credential.ProjectShared {
		t.Fatalf("github.com project-shared fallback = %+v", credential)
	}
}

// The reminder card reads credentialIssue from a run's list summary too, so
// "no_access" can point at the repository's account settings without parsing
// the error text. The summary projection whitelists fields in SQL, which is
// exactly where the field can get lost.
func TestRunSummariesKeepCredentialIssue(t *testing.T) {
	store, _, _ := openGitRepositoryAccountsStore(t)
	runID := fmt.Sprintf("credential-issue-%d", time.Now().UnixNano())
	issue := &domain.CredentialIssue{
		Code: domain.GitAccountNoAccess, Host: domain.GitRepositoryHostGitHub, RepoPath: "acme/api",
		RepositoryID: "repo-gh", ProjectID: "proj-gh", Account: "GitHub · chosen",
	}
	if err := store.PutRun(domain.Run{ID: runID, Status: "failed", Nodes: map[string]*domain.NodeRun{
		"n": {NodeID: "n", Status: "failed", Error: "GitHub 账号 GitHub · chosen 无权访问 acme/api", CredentialIssue: issue},
	}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.DeleteRun(runID) })

	summaries, err := store.runNodeSummaries([]string{runID})
	if err != nil {
		t.Fatal(err)
	}
	node := summaries[runID]["n"]
	if node == nil {
		t.Fatal("missing summary node")
	}
	if node.CredentialIssue == nil {
		t.Fatal("summary dropped credentialIssue")
	}
	if *node.CredentialIssue != *issue {
		t.Fatalf("summary credentialIssue = %+v, want %+v", node.CredentialIssue, issue)
	}
	view, ok := store.RunView(runID)
	if !ok || view.Nodes["n"] == nil || view.Nodes["n"].CredentialIssue == nil || view.Nodes["n"].CredentialIssue.Code != domain.GitAccountNoAccess {
		t.Fatalf("run view credentialIssue = %+v", view.Nodes["n"])
	}
	if node := view.Nodes["n"]; node.CredentialIssue.RepositoryID != "repo-gh" || node.CredentialIssue.ProjectID != "proj-gh" {
		t.Fatalf("run view target = %+v", node.CredentialIssue)
	}
}

// The GitHub opt-out is by hostname, so an explicit http:// scope of the same
// endpoint cannot slip past it.
func TestProjectGitSharedPolicyMatchesByHostname(t *testing.T) {
	for _, scope := range []string{"github.com", "GitHub.com", " http://github.com ", "https://github.com", "github.com:443"} {
		if projectGitSharedAllowed(scope) {
			t.Errorf("scope %q still allows a project-shared GitHub token", scope)
		}
	}
	for _, scope := range []string{"gitlab.com", "http://git.example.test:8080", "scm.example.test"} {
		if !projectGitSharedAllowed(scope) {
			t.Errorf("scope %q lost its project-shared token", scope)
		}
	}
}
