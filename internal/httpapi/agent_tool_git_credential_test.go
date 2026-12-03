package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitegress"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestGatewayGitCredentialServesOnlyTheSpeakersConfiguredHost(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	save := func(userID int64, host, platform, token string, expose bool) {
		t.Helper()
		err := f.s.SaveGitHTTPCredential(userID, "", domain.GitHTTPCredentialSecret{
			GitHTTPCredential: domain.GitHTTPCredential{Name: host, Platform: platform, Host: host},
			Token:             token,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	save(f.user.ID, "github.com", domain.GitPlatformGitHub, "speaker-github", true)
	save(f.user.ID, "gitlab.example.org:8443", domain.GitPlatformGitLab, "speaker-gitlab", true)
	save(f.user.ID, "hidden.example.org", domain.GitPlatformOther, "speaker-hidden", false)
	save(f.user.ID+1, "ghe.example.com", domain.GitPlatformGitHub, "other-user", true)

	gateway := &agentToolGateway{deps: &deps{repo: f.s}}
	s := &AgentToolSession{Token: "git-session", UserID: f.user.ID, RuntimeMode: domain.AssistantModeWorkspace, ChatSessionID: "chat"}
	ask := func(session *AgentToolSession, params map[string]string) gitCredentialResult {
		t.Helper()
		raw, _ := json.Marshal(params)
		response := gateway.handleRPC(withAgentToolToken(context.Background(), session.Token), session, agentToolRPCRequest{
			JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: agentGitCredentialMethod, Params: raw,
		})
		if response == nil {
			t.Fatal("gitCredential RPC returned no response")
		}
		if response.Error != nil {
			return gitCredentialResult{}
		}
		result, ok := response.Result.(gitCredentialResult)
		if !ok {
			t.Fatalf("unexpected result %T", response.Result)
		}
		return result
	}

	got := ask(s, map[string]string{"protocol": "https", "host": "github.com", "caller": "git"})
	if got.Username != domain.GitTokenHTTPUser || got.Password != "speaker-github" || got.Platform != domain.GitPlatformGitHub {
		t.Fatalf("github.com credential = %+v", got)
	}
	if got := ask(s, map[string]string{"protocol": "https", "host": "gitlab.example.org:8443"}); got.Password != "speaker-gitlab" {
		t.Fatalf("host with port = %+v", got)
	}
	if got := ask(s, map[string]string{"protocol": "https", "host": "hidden.example.org"}); got.Password != "speaker-hidden" {
		t.Fatal("all configured hosts must be available")
	}
	for name, params := range map[string]map[string]string{
		"plain http":          {"protocol": "http", "host": "github.com"},
		"different port":      {"protocol": "https", "host": "gitlab.example.org"},
		"another user's host": {"protocol": "https", "host": "ghe.example.com"},
		"unconfigured":        {"protocol": "https", "host": "evil.example.net"},
		"injected attributes": {"protocol": "https", "host": "github.com\nhost=evil.example.net"},
	} {
		if got := ask(s, params); got != (gitCredentialResult{}) {
			t.Errorf("%s must get no credential, got %+v", name, got)
		}
	}
	hosts := s.requestedGitHosts()
	if len(hosts) != 3 || hosts["github.com"] != domain.GitPlatformGitHub || hosts["gitlab.example.org:8443"] != domain.GitPlatformGitLab {
		t.Fatalf("requested hosts = %v", hosts)
	}
	basic := base64.StdEncoding.EncodeToString([]byte(domain.GitTokenHTTPUser + ":speaker-github"))
	leaked := "token speaker-github, url https://x:speaker-gitlab@h, Authorization: Basic " + basic + " other-user"
	for _, text := range []string{redactAssistantSecrets(leaked, domain.User{}), sanitizeAssistantDiagnostic(leaked, domain.User{}, 4096)} {
		if strings.Contains(text, "speaker-") || strings.Contains(text, strings.TrimRight(basic, "=")) || !strings.Contains(text, "other-user") {
			t.Fatalf("issued tokens must be redacted from any output, only those: %s", text)
		}
	}

	platform := &AgentToolSession{Token: "platform-session", UserID: f.user.ID, RuntimeMode: domain.AssistantModePlatform}
	if got := ask(platform, map[string]string{"protocol": "https", "host": "github.com"}); got != (gitCredentialResult{}) {
		t.Fatal("a platform-mode turn must not receive Git tokens")
	}
	closed := &AgentToolSession{Token: "closed-session", UserID: f.user.ID, RuntimeMode: domain.AssistantModeWorkspace}
	closed.closed.Store(true)
	if got := ask(closed, map[string]string{"protocol": "https", "host": "github.com"}); got != (gitCredentialResult{}) {
		t.Fatal("a finished turn must not receive Git tokens")
	}
}

// The workspace command carries the exposed hosts and the session gateway,
// never a token; a runner too old for the helper gets neither.
func TestBindWorkspaceGitCarriesHostsNotTokens(t *testing.T) {
	prevClient := gitHostClient
	gitHostClient = func(gitegress.HTTPSHostLookup) *http.Client {
		return &http.Client{Transport: githubTestTransport(func(*http.Request) (*http.Response, error) {
			return nil, fmt.Errorf("offline test transport")
		})}
	}
	defer func() { gitHostClient = prevClient }()

	f := cvBNewHTTPFixture(t)
	err := f.s.SaveGitHTTPCredential(f.user.ID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub", Platform: domain.GitPlatformGitHub, Host: "github.com"},
		Token:             "speaker-github",
	})
	if err != nil {
		t.Fatal(err)
	}
	const plainHost = "git.example.org:8080"
	if err := f.s.CreatePlatformGitHTTPHost(t.Context(), &repo.PlatformGitHTTPHost{Host: plainHost}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SaveGitHTTPCredential(f.user.ID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "Internal Git", Host: "http://" + plainHost},
		Token:             "speaker-http",
	}); err != nil {
		t.Fatal(err)
	}
	for _, r := range []domain.Runner{{ID: "old", RunnerVersion: "0.10.1"}, {ID: "base", RunnerVersion: "0.11.2"}, {ID: "new", RunnerVersion: domain.RunnerVersionGitPlainHTTP}} {
		if err := f.s.PutRunner(r); err != nil {
			t.Fatal(err)
		}
	}
	h := &assistantHandlers{deps: &deps{repo: f.s}}
	for _, tc := range []struct {
		runner       string
		https, plain bool
	}{{"", true, true}, {"new", true, true}, {"base", true, false}, {"old", false, false}} {
		s := &AgentToolSession{Token: "bind-" + tc.runner, UserID: f.user.ID, User: f.user, ExecutionRunnerID: tc.runner}
		command, credentials := h.bindWorkspaceGit(context.Background(), s, runtime.CommandSpec{}, runtime.RunCredentials{GitHTTPCredentials: map[string]domain.GitHTTPExecutionCredential{"github.com": {Token: "must-not-travel-with-main-bot-command"}}})
		env := runtime.CommandEnvironment(command)
		if credentials.GitHTTPCredentials != nil || !slices.Contains(command.CredentialBindings, runtime.BindGitWorkspace) {
			t.Fatalf("runner %q: credentials %v, bindings %v", tc.runner, credentials.GitHTTPCredentials, command.CredentialBindings)
		}
		if got := credentials.GitHTTPHosts["github.com"] == domain.GitPlatformGitHub && env[runtime.SessionGatewayEnv] == agentToolMCPURL(s.Token); got != tc.https {
			t.Fatalf("runner %q: hosts %v, gateway %q", tc.runner, credentials.GitHTTPHosts, env[runtime.SessionGatewayEnv])
		}
		if got := credentials.GitHTTPHosts["http://"+plainHost] == domain.GitPlatformOther; got != tc.plain {
			t.Fatalf("runner %q: unexpected HTTP authorization in %v", tc.runner, credentials.GitHTTPHosts)
		}
		for key, value := range env {
			if strings.Contains(value, "speaker-github") || strings.Contains(value, "speaker-http") {
				t.Fatalf("runner %q: %s carries the token", tc.runner, key)
			}
		}
	}
}

func TestBindWorkspaceGitResolvesCommitIdentityAndFallsBack(t *testing.T) {
	gitCommitIdentityCache.reset()
	t.Cleanup(gitCommitIdentityCache.reset)

	now := time.Date(2026, 11, 27, 7, 0, 0, 0, time.UTC)
	prevNow := gitCommitIdentityNow
	gitCommitIdentityNow = func() time.Time { return now }
	defer func() { gitCommitIdentityNow = prevNow }()

	glBody := `{"username":"gluser","name":"GL User","commit_email":"gl@example.com"}`
	glCalls := 0
	failCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/gitlab/user" && (r.Header.Get("PRIVATE-TOKEN") == "gl-token" || r.Header.Get("PRIVATE-TOKEN") == "gl-token-2"):
			glCalls++
			_, _ = w.Write([]byte(glBody))
		case r.URL.Path == "/github/user" && r.Header.Get("Authorization") == "Bearer gh-token":
			_, _ = w.Write([]byte(`{"id":7,"login":"octo","name":"Octo","email":"octo@example.com"}`))
		case r.URL.Path == "/flaky/user":
			failCalls++
			w.WriteHeader(http.StatusBadGateway)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()

	prevBase, prevClient := gitHostAPIBase, gitHostClient
	gitHostAPIBase = func(cred domain.GitHTTPCredential) string {
		switch cred.Host {
		case "gitlab.example.com":
			return srv.URL + "/gitlab"
		case "github.com":
			return srv.URL + "/github"
		case "flaky.example.com":
			return srv.URL + "/flaky"
		default:
			return ""
		}
	}
	gitHostClient = func(gitegress.HTTPSHostLookup) *http.Client { return srv.Client() }
	defer func() { gitHostAPIBase, gitHostClient = prevBase, prevClient }()

	f := cvBNewHTTPFixture(t)
	if err := f.s.PutProject(domain.Project{ID: "proj-gl", Name: "GL", DefaultRepositoryID: "repo-gl"}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRepository(domain.Repository{ID: "repo-gl", ProjectID: "proj-gl", Name: "GL App", CloneURL: "https://gitlab.example.com/group/app.git"}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SaveGitHTTPCredential(f.user.ID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub", Platform: domain.GitPlatformGitHub, Host: "github.com"},
		Token:             "gh-token",
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SaveGitHTTPCredential(f.user.ID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "GitLab", Platform: domain.GitPlatformGitLab, Host: "gitlab.example.com"},
		Token:             "gl-token",
	}); err != nil {
		t.Fatal(err)
	}

	h := &assistantHandlers{deps: &deps{repo: f.s}}
	s := &AgentToolSession{Token: "ws-gl", UserID: f.user.ID, User: f.user, ProjectID: "proj-gl"}
	_, creds := h.bindWorkspaceGit(context.Background(), s, runtime.CommandSpec{}, runtime.RunCredentials{})
	if creds.GitUserName != "GL User" || creds.GitUserEmail != "gl@example.com" || glCalls != 1 {
		t.Fatalf("resolved workspace identity = %q <%s>, glCalls=%d", creds.GitUserName, creds.GitUserEmail, glCalls)
	}

	// Within the 1h TTL, consecutive turns reuse the memory cache without calling /user again.
	glBody = `{"username":"gluser","name":"GL Updated","commit_email":"gl-new@example.com"}`
	_, credsCached := h.bindWorkspaceGit(context.Background(), s, runtime.CommandSpec{}, runtime.RunCredentials{})
	if credsCached.GitUserName != "GL User" || credsCached.GitUserEmail != "gl@example.com" || glCalls != 1 {
		t.Fatalf("cached workspace identity = %q <%s>, glCalls=%d", credsCached.GitUserName, credsCached.GitUserEmail, glCalls)
	}

	// After TTL expires, remote changes take effect without rotating the token.
	now = now.Add(gitCommitIdentityCacheTTL + time.Second)
	_, credsRefreshed := h.bindWorkspaceGit(context.Background(), s, runtime.CommandSpec{}, runtime.RunCredentials{})
	if credsRefreshed.GitUserName != "GL Updated" || credsRefreshed.GitUserEmail != "gl-new@example.com" || glCalls != 2 {
		t.Fatalf("refreshed workspace identity = %q <%s>, glCalls=%d", credsRefreshed.GitUserName, credsRefreshed.GitUserEmail, glCalls)
	}

	// Rotating the token immediately invalidates the cache key.
	credsList, _ := f.s.GitHTTPCredentials(f.user.ID)
	var glID string
	for _, c := range credsList {
		if c.Host == "gitlab.example.com" {
			glID = c.ID
		}
	}
	if err := f.s.SaveGitHTTPCredential(f.user.ID, glID, domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "GitLab", Platform: domain.GitPlatformGitLab, Host: "gitlab.example.com"},
		Token:             "gl-token-2",
	}); err != nil {
		t.Fatal(err)
	}
	glBody = `{"username":"gluser2","name":"GL Rotated","commit_email":"gl-rotated@example.com"}`
	_, credsRotated := h.bindWorkspaceGit(context.Background(), s, runtime.CommandSpec{}, runtime.RunCredentials{})
	if credsRotated.GitUserName != "GL Rotated" || credsRotated.GitUserEmail != "gl-rotated@example.com" || glCalls != 3 {
		t.Fatalf("rotated-token workspace identity = %q <%s>, glCalls=%d", credsRotated.GitUserName, credsRotated.GitUserEmail, glCalls)
	}

	// Unreachable/erroring hosts use short negative TTL to avoid per-turn timeouts, and retry after expiry.
	if err := f.s.PutUser(domain.User{ID: 902, LoginName: "flaky-user"}); err != nil {
		t.Fatal(err)
	}
	flakyUser, _ := f.s.User(902)
	if err := f.s.SaveGitHTTPCredential(flakyUser.ID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "Flaky", Platform: domain.GitPlatformGitHub, Host: "flaky.example.com"},
		Token:             "flaky-tok",
	}); err != nil {
		t.Fatal(err)
	}
	sFlaky := &AgentToolSession{Token: "ws-flaky", UserID: flakyUser.ID, User: flakyUser}
	_, credsFlaky := h.bindWorkspaceGit(context.Background(), sFlaky, runtime.CommandSpec{}, runtime.RunCredentials{})
	if credsFlaky.GitUserEmail != "flaky-user@users.noreply.loopforge.invalid" || failCalls != 1 {
		t.Fatalf("flaky fallback = %q <%s>, failCalls=%d", credsFlaky.GitUserName, credsFlaky.GitUserEmail, failCalls)
	}
	_, _ = h.bindWorkspaceGit(context.Background(), sFlaky, runtime.CommandSpec{}, runtime.RunCredentials{})
	if failCalls != 1 {
		t.Fatalf("negative cache should skip repeat call within TTL, failCalls=%d", failCalls)
	}
	now = now.Add(gitCommitIdentityNegativeCacheTTL + time.Second)
	_, _ = h.bindWorkspaceGit(context.Background(), sFlaky, runtime.CommandSpec{}, runtime.RunCredentials{})
	if failCalls != 2 {
		t.Fatalf("negative cache should retry after expiry, failCalls=%d", failCalls)
	}

	// User without extractable credentials falls back to <login>@users.noreply.loopforge.invalid,
	// while the workspace system prompt documents Tier 2 agent extraction.
	if err := f.s.PutUser(domain.User{ID: 901, LoginName: "plain-user"}); err != nil {
		t.Fatal(err)
	}
	plainUser, _ := f.s.User(901)
	if err := f.s.SaveGitHTTPCredential(plainUser.ID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "Other", Platform: domain.GitPlatformOther, Host: "git.custom.example"},
		Token:             "other-tok",
	}); err != nil {
		t.Fatal(err)
	}
	sPlain := &AgentToolSession{Token: "ws-plain", UserID: plainUser.ID, User: plainUser}
	_, credsPlain := h.bindWorkspaceGit(context.Background(), sPlain, runtime.CommandSpec{}, runtime.RunCredentials{})
	if credsPlain.GitUserName != "plain-user" || credsPlain.GitUserEmail != "plain-user@users.noreply.loopforge.invalid" {
		t.Fatalf("tier-3 fallback = %q <%s>", credsPlain.GitUserName, credsPlain.GitUserEmail)
	}
	if !strings.Contains(assistantWorkspaceSystemPrompt, ".loopforge.invalid") || !strings.Contains(assistantWorkspaceSystemPrompt, "git config --local") {
		t.Fatalf("workspace prompt missing Tier 2 Git identity instructions")
	}
}

// Each speaker gets their own account for the same repository, and a
// repository without a choice falls back to the speaker's current account.
func TestAgentGitCredentialPerSpeakerRepository(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutUser(domain.User{ID: 2, LoginName: "second-speaker"}); err != nil {
		t.Fatal(err)
	}
	seed := func(userID int64, current, chosen string) {
		t.Helper()
		for _, name := range []string{"current-" + current, "chosen-" + chosen} {
			token := current
			if strings.HasPrefix(name, "chosen") {
				token = chosen
			}
			if err := f.s.SaveGitHTTPCredential(userID, "", domain.GitHTTPCredentialSecret{
				GitHTTPCredential: domain.GitHTTPCredential{Name: name, Platform: domain.GitPlatformGitHub, Host: "github.com"},
				Token:             token,
			}); err != nil {
				t.Fatal(err)
			}
		}
		credentials, err := f.s.GitHTTPCredentials(userID)
		if err != nil {
			t.Fatal(err)
		}
		for _, credential := range credentials {
			if strings.HasPrefix(credential.Name, "chosen") {
				if err := f.s.SaveGitRepositoryAccount(userID, "github.com", "acme/api", credential.ID); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	seed(f.user.ID, "alice-current", "alice-chosen")
	seed(2, "bob-current", "bob-chosen")

	gateway := &agentToolGateway{deps: &deps{repo: f.s}}
	ask := func(userID int64, params map[string]string) (gitCredentialResult, *AgentToolSession) {
		t.Helper()
		session := &AgentToolSession{Token: fmt.Sprintf("session-%d", userID), UserID: userID, RuntimeMode: domain.AssistantModeWorkspace, ChatSessionID: "chat"}
		raw, _ := json.Marshal(params)
		response := gateway.handleRPC(withAgentToolToken(context.Background(), session.Token), session, agentToolRPCRequest{
			JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: agentGitCredentialMethod, Params: raw,
		})
		if response == nil || response.Error != nil {
			t.Fatalf("gitCredential RPC for user %d failed", userID)
		}
		result, ok := response.Result.(gitCredentialResult)
		if !ok {
			t.Fatalf("unexpected result %T", response.Result)
		}
		return result, session
	}

	alice, _ := ask(f.user.ID, map[string]string{"protocol": "https", "host": "github.com", "path": "acme/api.git", "caller": "git"})
	if alice.Password != "alice-chosen" {
		t.Fatalf("alice repository credential = %+v", alice)
	}
	bob, _ := ask(2, map[string]string{"protocol": "https", "host": "github.com", "path": "acme/api.git", "caller": "git"})
	if bob.Password != "bob-chosen" {
		t.Fatalf("bob repository credential = %+v", bob)
	}
	other, _ := ask(f.user.ID, map[string]string{"protocol": "https", "host": "github.com", "path": "acme/other", "caller": "git"})
	if other.Password != "alice-current" {
		t.Fatalf("repository without a choice = %+v", other)
	}
	hostOnly, _ := ask(f.user.ID, map[string]string{"protocol": "https", "host": "github.com", "caller": "gh"})
	if hostOnly.Password != "alice-current" {
		t.Fatalf("host request = %+v", hostOnly)
	}
	// A speaker without any github.com account gets nothing, and the turn
	// tells them where to fix it.
	missing, session := ask(3, map[string]string{"protocol": "https", "host": "github.com", "path": "acme/api", "caller": "git"})
	if missing != (gitCredentialResult{}) {
		t.Fatalf("missing account = %+v", missing)
	}
	if note := session.gitAccountIssueNote(); !strings.Contains(note, "acme/api") || !strings.Contains(note, "Git 访问令牌") {
		t.Fatalf("note = %q", note)
	}
}
