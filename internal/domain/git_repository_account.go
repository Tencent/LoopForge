package domain

import (
	"strings"
	"time"
)

// GitRepositoryHostGitHub is the only host this release offers per-repository
// account choices for.
const GitRepositoryHostGitHub = "github.com"

// GitRepositoryAccount is one member's account choice for one repository.
// No record means "follow the current account for the host".
type GitRepositoryAccount struct {
	Host         string    `json:"host"`
	RepoPath     string    `json:"repoPath"`
	CredentialID string    `json:"credentialId"`
	UpdatedAt    time.Time `json:"updatedAt,omitzero"`
}

// GitAccountSource says how a credential for a repository was resolved. It is
// server-internal: it never reaches a run record or a public response.
type GitAccountSource string

const (
	// GitAccountSourceSelected is the account the member chose for the repository.
	GitAccountSourceSelected GitAccountSource = "selected"
	// GitAccountSourceCurrent is the member's current account for the host.
	GitAccountSourceCurrent GitAccountSource = "current"
)

// GitHubRepositoryKey returns github.com and the lowercase owner/repo of a
// GitHub remote (HTTPS, git@, ssh:// or "github:owner/repo").
func GitHubRepositoryKey(remote string) (host, repoPath string, ok bool) {
	info, ok := ParseRepositoryURL(remote)
	if !ok || !strings.HasPrefix(info.Project, "github:") {
		return "", "", false
	}
	path := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(info.Project, "github:"), ".git"))
	path = strings.Trim(path, "/")
	if path == "" {
		return "", "", false
	}
	return GitRepositoryHostGitHub, path, true
}

// NormalizeGitHubRepoPath lowercases an owner/repo path already known to be
// GitHub's and drops a trailing .git, matching GitHubRepositoryKey.
func NormalizeGitHubRepoPath(repoPath string) string {
	path := strings.ToLower(strings.TrimSpace(repoPath))
	path = strings.TrimSuffix(path, ".git")
	return strings.Trim(path, "/")
}

// GitRepositoryCredentialKey is the execution-map key that overrides a host
// key. The host key keeps serving repositories without a choice.
func GitRepositoryCredentialKey(host, repoPath string) string {
	return host + "/" + repoPath
}

// SplitGitRepositoryCredentialKey reports whether key is a repository key and
// returns its parts.
func SplitGitRepositoryCredentialKey(key string) (host, repoPath string, ok bool) {
	host, repoPath, ok = strings.Cut(key, "/")
	if !ok || host == "" || repoPath == "" {
		return "", "", false
	}
	return host, repoPath, true
}

// LookupGitHTTPCredential prefers the repository key, then the host key.
// repoPath may be empty for a request that names no repository.
func LookupGitHTTPCredential(m map[string]GitHTTPExecutionCredential, scope, repoPath string) (GitHTTPExecutionCredential, bool) {
	repoPath = NormalizeGitHubRepoPath(repoPath)
	if scope != "" && repoPath != "" {
		if credential, ok := m[GitRepositoryCredentialKey(scope, repoPath)]; ok && credential.Token != "" {
			return credential, true
		}
	}
	credential, ok := m[scope]
	if !ok || credential.Token == "" {
		return GitHTTPExecutionCredential{}, false
	}
	return credential, true
}

// GitHubMCPCredential picks the one token a single-token GitHub MCP server may
// bind for a run: the account every GitHub repository of the run resolves to.
// A run with no GitHub repository binds the current github.com account. When
// the repositories resolve to different accounts, ambiguous is true and the
// caller skips github-token MCP servers instead of using the wrong account.
func GitHubMCPCredential(credentials map[string]GitHTTPExecutionCredential, remotes []string) (token string, ambiguous bool) {
	ids := map[string]bool{}
	byID := map[string]string{}
	for _, remote := range remotes {
		host, repoPath, ok := GitHubRepositoryKey(remote)
		if !ok {
			continue
		}
		credential, found := LookupGitHTTPCredential(credentials, host, repoPath)
		if !found || credential.ProjectShared {
			continue
		}
		id := credential.ID
		if id == "" {
			id = GitRepositoryCredentialKey(host, repoPath)
		}
		ids[id] = true
		byID[id] = credential.Token
	}
	if len(ids) > 1 {
		return "", true
	}
	for id := range ids {
		return byID[id], false
	}
	if credential, found := LookupGitHTTPCredential(credentials, GitRepositoryHostGitHub, ""); found && !credential.ProjectShared {
		return credential.Token, false
	}
	return "", false
}
