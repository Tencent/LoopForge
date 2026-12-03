package domain

import (
	"fmt"
	"strings"
)

// Reasons a GitHub account is unusable or a repository choice cannot be
// saved. The same values are used by the save endpoint, the token verify
// endpoint and a run's credentialIssue, always as the JSON field "code".
const (
	GitAccountNoAccount   = "no_account"
	GitAccountExpired     = "expired"
	GitAccountNoAccess    = "no_access"
	GitAccountUnreachable = "unreachable"

	// Save-request problems. They never describe a runtime failure.
	GitAccountNotGitHub         = "not_github"
	GitAccountRepositoryMissing = "repository_not_found"
	GitAccountAccountMissing    = "account_not_found"

	// GitAccountReadOnlyWarning is the warningCode of a saved choice whose
	// account can read but not push to the repository.
	GitAccountReadOnlyWarning = "read_only"
)

// GitHubAccountError stops an operation because the account resolved for a
// repository is unusable. Operations never fall back to another account, a
// project-shared token or the project owner's token.
type GitHubAccountError struct {
	Code         string // one of the runtime reasons above; never unreachable
	Host         string
	RepoPath     string
	RepositoryID string
	ProjectID    string
	Account      string // account display name, never a token
	Dialogue     bool   // a workspace turn speaks to one member: "you"
	Err          error
}

func (e *GitHubAccountError) Error() string {
	if e == nil {
		return ""
	}
	host := strings.TrimSpace(e.Host)
	if host == "" {
		host = GitRepositoryHostGitHub
	}
	account := strings.TrimSpace(e.Account)
	subject := "运行责任人"
	if e.Dialogue {
		subject = "你"
	}
	var message string
	switch e.Code {
	case GitAccountNoAccount:
		if e.Dialogue {
			message = fmt.Sprintf("你未连接可用的 GitHub 账号，无法访问 %s", e.RepoPath)
		} else {
			message = fmt.Sprintf("运行责任人未连接可用的 GitHub 账号，无法访问 %s", e.RepoPath)
		}
	case GitAccountExpired:
		message = fmt.Sprintf("GitHub 账号 %s 授权已过期，请重新连接", account)
	case GitAccountNoAccess:
		message = fmt.Sprintf("GitHub 账号 %s 无权访问 %s", account, e.RepoPath)
	default:
		message = fmt.Sprintf("%s 无法使用 GitHub 账号访问 %s", subject, e.RepoPath)
	}
	if e.Err != nil {
		return message + "。原始错误：" + e.Err.Error()
	}
	return message
}

func (e *GitHubAccountError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Issue converts the failure into the run record's credentialIssue. It holds
// no token and no URL, only what the reminder card needs to pick a target.
func (e *GitHubAccountError) Issue() *CredentialIssue {
	if e == nil {
		return nil
	}
	host := strings.TrimSpace(e.Host)
	if host == "" {
		host = GitRepositoryHostGitHub
	}
	issue := &CredentialIssue{
		Code:         e.Code,
		Host:         host,
		RepoPath:     e.RepoPath,
		RepositoryID: e.RepositoryID,
		ProjectID:    e.ProjectID,
	}
	if e.Code != GitAccountNoAccount {
		issue.Account = e.Account
	}
	return issue
}

// CredentialIssue is recorded on a node that failed because no usable GitHub
// account could reach its repository. The reminder card reads it to offer the
// right settings page.
type CredentialIssue struct {
	Code         string `json:"code"`
	Host         string `json:"host"`
	RepoPath     string `json:"repoPath"`
	RepositoryID string `json:"repositoryId,omitempty"`
	ProjectID    string `json:"projectId,omitempty"`
	Account      string `json:"account,omitempty"`
}
