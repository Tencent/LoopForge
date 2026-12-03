package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
)

const gitRepositoryAccountBodyLimit = 8 << 10

type gitRepositoryAccountInput struct {
	RepositoryID string `json:"repositoryId"`
	CredentialID string `json:"credentialId"`
}

// gitRepositoryAccounts serves a member's own per-repository GitHub account
// choices. Nobody else can read or write them, platform administrators
// included.
func (h *usersHandlers) gitRepositoryAccounts(c *gin.Context) {
	userID, ok := h.gitHTTPCredentialOwner(c)
	if !ok {
		return
	}
	if c.Request.Method == http.MethodPut {
		h.saveGitRepositoryAccount(c, userID)
		return
	}
	selections, err := h.repo.GitRepositoryAccounts(userID)
	if err != nil {
		respond(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, selections)
}

func (h *usersHandlers) saveGitRepositoryAccount(c *gin.Context, userID int64) {
	var input gitRepositoryAccountInput
	if !decodeLimit(c, &input, gitRepositoryAccountBodyLimit) {
		return
	}
	repositoryID := strings.TrimSpace(input.RepositoryID)
	credentialID := strings.TrimSpace(input.CredentialID)
	if repositoryID == "" || len(repositoryID) > 64 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "repositoryId 必须是 1 到 64 个字符"})
		return
	}
	repository, ok := h.repo.Repository(repositoryID)
	if !ok || repository.ID != repositoryID {
		respond(c, apperr.New(apperr.NotFound, "仓库不存在或你不是该项目成员").
			With("code", domain.GitAccountRepositoryMissing))
		return
	}
	if use, _ := h.projectCredentialAccess(c.Request, repository.ProjectID, userID); !use {
		respond(c, apperr.New(apperr.NotFound, "仓库不存在或你不是该项目成员").
			With("code", domain.GitAccountRepositoryMissing))
		return
	}
	host, repoPath, github := gitHubRepositoryOf(repository)
	if !github {
		respond(c, apperr.New(apperr.Invalid, "本期只支持为 GitHub 仓库指定账号").
			With("code", domain.GitAccountNotGitHub))
		return
	}

	if credentialID == "" {
		if err := h.repo.SaveGitRepositoryAccount(userID, host, repoPath, ""); err != nil {
			respond(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"host": host, "repoPath": repoPath, "selection": nil})
		return
	}

	credential, found := h.repo.GitHTTPCredentialByID(c.Request.Context(), userID, credentialID)
	if !found || credential.Host != host || credentialID == domain.ManagedGitHTTPCredentialID {
		respond(c, apperr.New(apperr.NotFound, "所选账号不存在，请刷新后重新选择").
			With("code", domain.GitAccountAccountMissing))
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	access := checkGitHubRepositoryAccess(ctx, credential, repoPath, gitHTTPVerifyClient(h.repo.PlatformGitHTTPSAddresses))
	switch access.code {
	case domain.GitAccountExpired:
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"error":    fmt.Sprintf("GitHub 账号 %s 授权已过期，请重新连接", credential.Name),
			"code":     domain.GitAccountExpired,
			"repoPath": repoPath,
			"account":  credential.Name,
		})
		return
	case domain.GitAccountNoAccess:
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"error":    fmt.Sprintf("GitHub 账号 %s 无权访问 %s。请确认该账号已加入仓库所在组织或被添加为协作者，令牌包含该仓库的 Contents 与 Pull requests 权限，组织已批准该 OAuth App", credential.Name, repoPath),
			"code":     domain.GitAccountNoAccess,
			"repoPath": repoPath,
			"account":  credential.Name,
		})
		return
	case domain.GitAccountUnreachable:
		respond(c, apperr.New(apperr.Upstream, "暂时无法连接 GitHub，未保存，请稍后重试").
			With("code", domain.GitAccountUnreachable))
		return
	}

	if err := h.repo.SaveGitRepositoryAccount(userID, host, repoPath, credentialID); err != nil {
		respond(c, err)
		return
	}
	// The read-back carries the stored timestamp; if it fails the response still
	// names when the choice was saved instead of dropping the field.
	selection := domain.GitRepositoryAccount{Host: host, RepoPath: repoPath, CredentialID: credentialID, UpdatedAt: time.Now().UTC()}
	if saved, err := h.repo.GitRepositoryAccounts(userID); err == nil {
		for _, item := range saved {
			if item.Host == host && item.RepoPath == repoPath {
				selection = item
			}
		}
	}
	body := gin.H{"host": host, "repoPath": repoPath, "selection": selection}
	if !access.writable {
		body["warningCode"] = domain.GitAccountReadOnlyWarning
		body["warning"] = "该账号对仓库只有读权限，推送和创建 PR 会失败"
	}
	c.JSON(http.StatusOK, body)
}

// gitHubRepositoryOf names the GitHub repository a platform repository points
// at, preferring the normalized "github:" project id and falling back to the
// clone URL.
func gitHubRepositoryOf(repository domain.Repository) (host, repoPath string, ok bool) {
	if strings.EqualFold(strings.TrimSpace(repository.Provider), "github") {
		if project := strings.TrimSpace(repository.GongfengProjectID); strings.HasPrefix(project, "github:") {
			path := domain.NormalizeGitHubRepoPath(strings.TrimPrefix(project, "github:"))
			if path != "" {
				return domain.GitRepositoryHostGitHub, path, true
			}
		}
	}
	return domain.GitHubRepositoryKey(repository.CloneURL)
}

// gitHubRepositoryAccess is the outcome of asking GitHub about one account and
// one repository. code is empty when the account can read the repository.
type gitHubRepositoryAccess struct {
	code     string
	writable bool
}

// checkGitHubRepositoryAccess asks GitHub whether the account can read the
// repository. A 401 on the repository endpoint is confirmed against /user so
// "the token expired" is not reported for a repository the account simply
// cannot see.
func checkGitHubRepositoryAccess(ctx context.Context, cred domain.GitHTTPCredentialSecret, repoPath string, client *http.Client) gitHubRepositoryAccess {
	if strings.TrimSpace(cred.Token) == "" {
		return gitHubRepositoryAccess{code: domain.GitAccountNoAccess}
	}
	status, permissions, err := gitHubRepositoryPermissions(ctx, cred, repoPath, client)
	if err != nil {
		return gitHubRepositoryAccess{code: domain.GitAccountUnreachable}
	}
	switch {
	case status == http.StatusOK:
		writable, known := permissions.push()
		return gitHubRepositoryAccess{writable: !known || writable}
	case status == http.StatusUnauthorized:
		userStatus, userErr := gitHubUserStatus(ctx, cred, client)
		if userErr != nil {
			return gitHubRepositoryAccess{code: domain.GitAccountUnreachable}
		}
		if userStatus == http.StatusUnauthorized {
			return gitHubRepositoryAccess{code: domain.GitAccountExpired}
		}
		return gitHubRepositoryAccess{code: domain.GitAccountNoAccess}
	case status == http.StatusForbidden || status == http.StatusNotFound:
		return gitHubRepositoryAccess{code: domain.GitAccountNoAccess}
	default:
		return gitHubRepositoryAccess{code: domain.GitAccountUnreachable}
	}
}

// classifyGitHubAccountFailure names why a GitHub operation failed, after the
// operation already failed. It never runs on a healthy path and never falls
// back to another credential. An empty result means "not classifiable" and the
// caller keeps the original error text.
func classifyGitHubAccountFailure(ctx context.Context, cred domain.GitHTTPCredentialSecret, repoPath string, write bool, client *http.Client) string {
	if strings.TrimSpace(cred.Token) == "" {
		return domain.GitAccountNoAccount
	}
	userStatus, err := gitHubUserStatus(ctx, cred, client)
	switch {
	case err != nil:
		return ""
	case userStatus == http.StatusUnauthorized:
		return domain.GitAccountExpired
	}
	if strings.TrimSpace(repoPath) == "" {
		if write {
			return domain.GitAccountNoAccess
		}
		return ""
	}
	status, permissions, err := gitHubRepositoryPermissions(ctx, cred, repoPath, client)
	if err != nil {
		return ""
	}
	switch {
	case status == http.StatusForbidden || status == http.StatusNotFound:
		return domain.GitAccountNoAccess
	case status == http.StatusOK:
		if writable, known := permissions.push(); write && known && !writable {
			return domain.GitAccountNoAccess
		}
	}
	return ""
}

// gitHubPermissions distinguishes "GitHub says false" from "GitHub did not say".
type gitHubPermissions struct {
	pushAllowed *bool
}

func (p gitHubPermissions) push() (value, known bool) {
	if p.pushAllowed == nil {
		return false, false
	}
	return *p.pushAllowed, true
}

func gitHubRepositoryPermissions(ctx context.Context, cred domain.GitHTTPCredentialSecret, repoPath string, client *http.Client) (int, gitHubPermissions, error) {
	base := gitHubAPIBaseOf(cred)
	if base == "" {
		return 0, gitHubPermissions{}, errors.New("no github api base")
	}
	repoPath = domain.NormalizeGitHubRepoPath(repoPath)
	if repoPath == "" {
		return 0, gitHubPermissions{}, errors.New("no repository path")
	}
	res, err := gitHubGET(ctx, cred, client, base+"/repos/"+repoPath)
	if err != nil {
		return 0, gitHubPermissions{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		return res.StatusCode, gitHubPermissions{}, nil
	}
	var body struct {
		Permissions struct {
			Push *bool `json:"push"`
		} `json:"permissions"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 256<<10)).Decode(&body) != nil {
		return res.StatusCode, gitHubPermissions{}, nil
	}
	return res.StatusCode, gitHubPermissions{pushAllowed: body.Permissions.Push}, nil
}

func gitHubUserStatus(ctx context.Context, cred domain.GitHTTPCredentialSecret, client *http.Client) (int, error) {
	base := gitHubAPIBaseOf(cred)
	if base == "" {
		return 0, errors.New("no github api base")
	}
	res, err := gitHubGET(ctx, cred, client, base+"/user")
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	return res.StatusCode, nil
}

func gitHubGET(ctx context.Context, cred domain.GitHTTPCredentialSecret, client *http.Client, rawURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(cred.APIAuthHeader())
	req.Header.Set("Accept", "application/vnd.github+json")
	if client == nil {
		client = gitHTTPVerifyClient(nil)
	}
	return client.Do(req)
}

func gitHubAPIBaseOf(cred domain.GitHTTPCredentialSecret) string {
	if base := strings.TrimSpace(cred.APIBase()); base != "" {
		return base
	}
	if cred.Host == domain.GitRepositoryHostGitHub {
		return "https://api.github.com"
	}
	return ""
}
