package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

const gitTokenEnv = gitwork.TokenEnv

type gitIdentityCtxKey struct{}

type gitIdentity struct {
	name  string
	email string
}

func (e *Engine) withSSHKnownHosts(ctx context.Context) context.Context {
	return gitwork.WithSSHKnownHostsLookup(ctx, e.repo.PlatformSSHKnownHosts)
}

func withRepositoryGit(ctx context.Context, repository domain.RepositoryContext) context.Context {
	if repository.Provider == domain.RepositoryProviderSSH || gitwork.IsSSHReference(repository.CloneURL) {
		return gitwork.WithSSHRemote(ctx, repository.CloneURL)
	}
	return gitwork.WithHTTPRemote(ctx, repository.CloneURL)
}

func withRunGitCredentials(ctx context.Context, credentials runtime.RunCredentials) context.Context {
	hosts := map[string]gitwork.HTTPCredential{}
	for host, credential := range credentials.GitHTTPCredentials {
		hosts[host] = gitwork.HTTPCredential{Username: credential.GitUsername(), Token: credential.Token}
	}
	return gitwork.WithHTTPCredentials(ctx, hosts)
}

// RunGitHTTPCredentials resolves the caller's and project's available HTTPS
// credentials for the frozen repositories of this execution. Each GitHub
// repository also gets a repository key, holding the account the responsible
// member chose for it, so the relay can answer per repository.
func RunGitHTTPCredentials(ctx context.Context, store *repo.Store, run domain.Run, userID int64) map[string]domain.GitHTTPExecutionCredential {
	if run.ExecutionContext.IsEvolutionReplay() {
		return nil
	}
	projectID := run.ExecutionContext.ProjectID
	if projectID == "" && run.ExecutionContext.IssueID != "" {
		if issue, ok := store.Issue(run.ExecutionContext.IssueID); ok {
			projectID = issue.ProjectID
		}
	}
	var remotes []string
	for _, repository := range run.RepositoryContexts() {
		remotes = append(remotes, repository.CloneURL)
	}
	return withRepositoryGitCredentials(ctx, store, userID, remotes, store.ExecutionGitHTTPCredentials(ctx, projectID, userID, remotes))
}

// withRepositoryGitCredentials adds one map entry per GitHub repository,
// holding the account its actor chose. The entry is written even when it
// equals the current account, so the snapshot is deterministic.
func withRepositoryGitCredentials(ctx context.Context, store *repo.Store, userID int64, remotes []string, credentials map[string]domain.GitHTTPExecutionCredential) map[string]domain.GitHTTPExecutionCredential {
	if store == nil || userID <= 0 {
		return credentials
	}
	if credentials == nil {
		credentials = map[string]domain.GitHTTPExecutionCredential{}
	}
	for _, remote := range remotes {
		host, repoPath, ok := domain.GitHubRepositoryKey(remote)
		if !ok {
			continue
		}
		secret, _, found := store.GitHTTPCredentialForRepository(ctx, userID, remote)
		if !found || secret.Token == "" {
			continue
		}
		credentials[domain.GitRepositoryCredentialKey(host, repoPath)] = domain.GitHTTPExecutionCredential{
			GitHTTPCredential: secret.GitHTTPCredential,
			Token:             secret.Token,
			ExpiresAt:         secret.ExpiresAt,
		}
	}
	return credentials
}

func sshRepositoryURLs(repositories []domain.RepositoryContext) []string {
	var urls []string
	for _, repository := range repositories {
		if repository.Provider == domain.RepositoryProviderSSH || gitwork.IsSSHReference(repository.CloneURL) {
			urls = append(urls, repository.CloneURL)
		}
	}
	return urls
}

func cloneRemoteForGit(ctx context.Context, remote string) string {
	// The command-scoped credential helper authenticates HTTP(S). Keep tokens
	// out of clone arguments and the origin URL written by Git.
	return remote
}

func withGitIdentity(ctx context.Context, name, email string) context.Context {
	identity := gitIdentity{name: strings.TrimSpace(name), email: strings.TrimSpace(email)}
	if identity.name == "" || identity.email == "" {
		return ctx
	}
	return context.WithValue(ctx, gitIdentityCtxKey{}, identity)
}

func gitIdentityFrom(ctx context.Context) gitIdentity {
	if ctx != nil {
		if identity, ok := ctx.Value(gitIdentityCtxKey{}).(gitIdentity); ok {
			return identity
		}
	}
	return gitIdentity{}
}

func resolveGitIdentity(s *repo.Store, userID int64) gitIdentity {
	if s == nil || userID <= 0 {
		return gitIdentity{}
	}
	user, ok := s.User(userID)
	if !ok {
		return gitIdentity{}
	}
	login := strings.TrimSpace(user.LoginName)
	if login == "" {
		return gitIdentity{}
	}
	// Local platform accounts do not establish corporate or GitHub identity.
	// Use a non-deliverable address rather than inventing an employer email.
	return gitIdentity{name: login, email: login + "@users.noreply.loopforge.invalid"}
}

func (e *Engine) resolveGitIdentityForRun(run domain.Run, creds map[string]domain.GitHTTPExecutionCredential) gitIdentity {
	var store *repo.Store
	if e != nil {
		store = e.repo
	}
	fallback := resolveGitIdentity(store, run.ExecutionContext.ResponsibleUserID)
	// A GitHub repository commits as the account chosen for it, never as
	// another host's account. The first such repository also supplies the
	// run-level default; per-repository identities override it.
	for _, rc := range run.RepositoryContexts() {
		if _, _, github := domain.GitHubRepositoryKey(rc.CloneURL); !github {
			continue
		}
		if identity := e.resolveRepositoryGitIdentity(run.ExecutionContext.ResponsibleUserID, rc.CloneURL, creds); identity.email != "" {
			return identity
		}
		break
	}
	if fallback == (gitIdentity{}) || len(creds) == 0 || e == nil || e.ResolveGitCommitIdentity == nil {
		return fallback
	}
	for _, host := range runGitCredentialHostOrder(run, creds) {
		cred, ok := creds[host]
		if !ok || cred.Token == "" || cred.ProjectShared || (cred.APIBase() == "" && !cred.Managed) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		name, email := e.ResolveGitCommitIdentity(ctx, run.ExecutionContext.ResponsibleUserID, domain.GitHTTPCredentialSecret{
			GitHTTPCredential: cred.GitHTTPCredential, Token: cred.Token, ExpiresAt: cred.ExpiresAt,
		})
		cancel()
		if email = strings.TrimSpace(email); email != "" {
			name = strings.TrimSpace(name)
			if name == "" {
				name = fallback.name
			}
			return gitIdentity{name: name, email: email}
		}
	}
	return fallback
}

func runGitCredentialHostOrder(run domain.Run, creds map[string]domain.GitHTTPExecutionCredential) []string {
	var out []string
	seen := make(map[string]bool, len(creds)+2)
	add := func(host string) {
		host = strings.TrimSpace(host)
		if host == "" || seen[host] {
			return
		}
		if _, ok := creds[host]; !ok {
			return
		}
		seen[host] = true
		out = append(out, host)
	}
	for _, rc := range run.RepositoryContexts() {
		if ep, ok := gitwork.GitHTTPRemoteEndpoint(rc.CloneURL); ok {
			add(ep.Scope())
		} else if sshRef, err := gitwork.ParseSSHRemote(rc.CloneURL); err == nil {
			add(sshRef.Host)
		}
	}
	add("github.com")
	rest := make([]string, 0, len(creds))
	for host := range creds {
		if !seen[host] {
			rest = append(rest, host)
		}
	}
	slices.Sort(rest)
	for _, host := range rest {
		add(host)
	}
	return out
}

func applyWorkspaceGitIdentity(ctx context.Context, workspace string) error {
	identity := gitIdentityFrom(ctx)
	if identity.name == "" || identity.email == "" {
		return nil
	}
	for _, item := range []struct {
		key, value string
	}{
		{key: "user.name", value: identity.name},
		{key: "user.email", value: identity.email},
	} {
		if _, err := gitC(ctx, workspace, "config", "--local", item.key, item.value); err != nil {
			return fmt.Errorf("configure git %s: %w", item.key, err)
		}
	}
	return nil
}

func resolveGitHubToken(s *repo.Store, userID int64) string {
	if s != nil && userID > 0 {
		if credential, ok := s.GitHTTPCredentialForHost(context.Background(), userID, "github.com"); ok {
			return credential.Token
		}
	}
	return ""
}

var (
	gitCommandFailure = regexp.MustCompile(`(?i)repository checkout|git (clone|fetch|pull|push|ls-remote)`)
	gitAuthFailure    = regexp.MustCompile(`(?i)could not read Username|Authentication failed|HTTP Basic: Access denied|requested URL returned error: 40[13]|Invalid username or password|Permission to \S+ denied to `)
	// gitWriteFailure recognizes the pushes whose rejection an account's
	// missing push permission explains. A checkout never matches, so a read
	// failure is never explained as "cannot push".
	gitWriteFailure = regexp.MustCompile(`(?i)git push|直推|remote rejected|pre-receive|protected branch`)
)

const gitTokenFixHint = "请责任人到「个人配置 → Git 访问令牌」为仓库的协议、主机和端口配置令牌，并填写该平台要求的用户名、确认仓库权限，然后重试本节点"

// explainGitAuthFailure says what to fix when git rejects the clone or push.
// LOOP runs use the responsible user's Git Token, which git's own
// "could not read Username" never mentions. The raw error stays appended.
func explainGitAuthFailure(err error, tokenConfigured bool) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.Contains(msg, "Git Token") || !gitCommandFailure.MatchString(msg) || !gitAuthFailure.MatchString(msg) {
		return err
	}
	if !tokenConfigured {
		return fmt.Errorf("运行责任人未配置 Git Token，无法拉取仓库。%s。原始错误：%w", gitTokenFixHint, err)
	}
	return fmt.Errorf("运行责任人的 Git Token 无效、已过期或权限不足，无法拉取仓库。%s；并确认责任人对该仓库有权限。原始错误：%w", gitTokenFixHint, err)
}

// resolveRepositoryGitIdentity is the commit author for one repository. For a
// GitHub repository it uses only the account that repository resolves to; a
// missing identity falls back to the platform login, never to another account
// or another host's identity.
func (e *Engine) resolveRepositoryGitIdentity(userID int64, remote string, creds map[string]domain.GitHTTPExecutionCredential) gitIdentity {
	var store *repo.Store
	if e != nil {
		store = e.repo
	}
	fallback := resolveGitIdentity(store, userID)
	host, repoPath, github := domain.GitHubRepositoryKey(remote)
	if !github || e == nil || e.ResolveGitCommitIdentity == nil {
		return fallback
	}
	credential, found := domain.LookupGitHTTPCredential(creds, host, repoPath)
	if !found || credential.ProjectShared {
		return fallback
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	name, email := e.ResolveGitCommitIdentity(ctx, userID, domain.GitHTTPCredentialSecret{
		GitHTTPCredential: credential.GitHTTPCredential, Token: credential.Token, ExpiresAt: credential.ExpiresAt,
	})
	if email = strings.TrimSpace(email); email == "" {
		return fallback
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = fallback.name
	}
	return gitIdentity{name: name, email: email}
}

// explainRepositoryAuthFailure stops a failed checkout or push with the reason
// the actor's GitHub account could not be used. GitHub operations never fall
// back to another account: the error is classified once, after the failure.
func (e *Engine) explainRepositoryAuthFailure(ctx context.Context, err error, run domain.Run, rc domain.RepositoryContext, creds map[string]domain.GitHTTPExecutionCredential, write bool) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.Contains(msg, "GitHub 账号") || strings.Contains(msg, "未连接可用的 GitHub 账号") {
		return err
	}
	if !gitCommandFailure.MatchString(msg) || !gitAuthFailure.MatchString(msg) {
		return err
	}
	host, repoPath, github := domain.GitHubRepositoryKey(rc.CloneURL)
	if !github {
		return explainGitAuthFailure(err, len(creds) > 0)
	}
	credential, found := domain.LookupGitHTTPCredential(creds, host, repoPath)
	issue := &domain.GitHubAccountError{
		Host:         host,
		RepoPath:     repoPath,
		RepositoryID: rc.RepositoryID,
		ProjectID:    run.ExecutionContext.ProjectID,
		Err:          err,
	}
	if !found {
		issue.Code = domain.GitAccountNoAccount
		return issue
	}
	issue.Account = credential.Name
	if e != nil && e.ClassifyGitHubAccountFailure != nil {
		code := e.ClassifyGitHubAccountFailure(ctx, domain.GitHTTPCredentialSecret{
			GitHTTPCredential: credential.GitHTTPCredential, Token: credential.Token, ExpiresAt: credential.ExpiresAt,
		}, repoPath, write)
		switch code {
		case domain.GitAccountExpired, domain.GitAccountNoAccess, domain.GitAccountNoAccount:
			issue.Code = code
			return issue
		}
	}
	return explainGitAuthFailure(err, true)
}

// repositoryAuthCheck says how a failed git operation reached its
// repositories, which changes what a failure means.
type repositoryAuthCheck struct {
	// write marks an operation that pushed or delivered. An account that can
	// read but not push then explains the failure; a read failure never does.
	write bool
	// dialogue marks a workspace turn, which speaks to one member ("你").
	dialogue bool
}

// repositoryAuthFailure names the repository account that explains a failed
// push, delivery or merge. A write touches every repository of the run, so the
// first repository whose account explains the failure names the fix; it
// returns nil when nothing is classifiable, leaving the caller's own fallback.
func (e *Engine) repositoryAuthFailure(ctx context.Context, err error, run domain.Run, repositories []domain.RepositoryContext, creds map[string]domain.GitHTTPExecutionCredential, check repositoryAuthCheck) error {
	if err == nil {
		return nil
	}
	if len(repositories) == 0 {
		repositories = run.RepositoryContexts()
	}
	for _, rc := range repositories {
		if _, _, github := domain.GitHubRepositoryKey(rc.CloneURL); !github {
			continue
		}
		explained := e.explainRepositoryAuthFailure(ctx, err, run, rc, creds, check.write)
		var accountErr *domain.GitHubAccountError
		if !errors.As(explained, &accountErr) {
			continue
		}
		if check.dialogue {
			accountErr.Dialogue = true
		}
		return explained
	}
	return nil
}

// repositoryGitIdentities resolves the commit author of every GitHub
// repository of a run, keyed by its repository credential key.
func (e *Engine) repositoryGitIdentities(run domain.Run, creds map[string]domain.GitHTTPExecutionCredential) map[string][2]string {
	var out map[string][2]string
	for _, rc := range run.RepositoryContexts() {
		host, repoPath, github := domain.GitHubRepositoryKey(rc.CloneURL)
		if !github {
			continue
		}
		identity := e.resolveRepositoryGitIdentity(run.ExecutionContext.ResponsibleUserID, rc.CloneURL, creds)
		if identity.name == "" || identity.email == "" {
			continue
		}
		if out == nil {
			out = map[string][2]string{}
		}
		out[domain.GitRepositoryCredentialKey(host, repoPath)] = [2]string{identity.name, identity.email}
	}
	return out
}

// applyRepositoryGitIdentities stamps each dispatched repository with the
// commit author of the account that repository resolves to. Older runners
// ignore the fields and keep the invocation-level identity.
func (e *Engine) applyRepositoryGitIdentities(invocation *domain.RunnerInvocation, run domain.Run, creds map[string]domain.GitHTTPExecutionCredential) {
	if invocation == nil || run.ExecutionContext.IsEvolutionReplay() {
		return
	}
	for i := range invocation.Repositories {
		repository := &invocation.Repositories[i]
		identity := e.resolveRepositoryGitIdentity(run.ExecutionContext.ResponsibleUserID, repository.CloneURL, creds)
		if identity.email == "" {
			continue
		}
		repository.GitUserName = identity.name
		repository.GitUserEmail = identity.email
	}
}

// runGitHubMCPCredential is the single account a run's GitHub MCP servers may
// bind, or ambiguous when its repositories resolve to different accounts.
func runGitHubMCPCredential(run domain.Run, creds map[string]domain.GitHTTPExecutionCredential) (string, bool) {
	var remotes []string
	for _, rc := range run.RepositoryContexts() {
		remotes = append(remotes, rc.CloneURL)
	}
	return domain.GitHubMCPCredential(creds, remotes)
}

// explainCheckoutAuthFailure picks the repository whose GitHub account
// explains a failed multi-repository checkout, then falls back to the generic
// Git Token hint.
func (e *Engine) explainCheckoutAuthFailure(ctx context.Context, err error, run domain.Run, creds map[string]domain.GitHTTPExecutionCredential) error {
	for _, rc := range run.RepositoryContexts() {
		if _, _, github := domain.GitHubRepositoryKey(rc.CloneURL); !github {
			continue
		}
		explained := e.explainRepositoryAuthFailure(ctx, err, run, rc, creds, false)
		var accountErr *domain.GitHubAccountError
		if errors.As(explained, &accountErr) {
			return explained
		}
	}
	return explainGitAuthFailure(err, len(creds) > 0)
}

const gitAuthIncludeFile = "agentflow.auth"
const gitAskPassFile = "agentflow-askpass"
const gitAskPassSecretFile = "agentflow-askpass-secret"

// applyWorkspaceGitAuth removes credentials persisted by older AgentFlow
// versions. Git authentication is now supplied only to the relevant child
// process, so user tokens never become part of the run workspace.
func applyWorkspaceGitAuth(ctx context.Context, workspace string) error {
	gitDir := filepath.Join(workspace, ".git")
	info, err := os.Stat(gitDir)
	if err != nil || !info.IsDir() {
		return nil
	}
	for _, name := range []string{gitAuthIncludeFile, gitAskPassFile, gitAskPassSecretFile} {
		if err := os.Remove(filepath.Join(gitDir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	configured, _ := gitC(ctx, workspace, "config", "--local", "--get-all", "include.path")
	_, _ = gitC(ctx, workspace, "config", "--local", "--unset-all", "include.path")
	for _, include := range strings.Split(configured, "\n") {
		include = strings.TrimSpace(include)
		if include == "" || include == gitAuthIncludeFile {
			continue
		}
		if _, err := gitC(ctx, workspace, "config", "--local", "--add", "include.path", include); err != nil {
			return err
		}
	}
	return nil
}
