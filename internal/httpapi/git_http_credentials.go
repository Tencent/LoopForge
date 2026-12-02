package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/gitegress"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// gitHTTPVerifyClient reaches user-configured hosts; tests replace it.
var gitHTTPVerifyClient = gitegress.Client

type gitHTTPCredentialInput struct {
	ID       string `json:"id"`
	Host     string `json:"host"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Username string `json:"username"`
	Token    string `json:"token"`
}

func (h *usersHandlers) gitHTTPCredentials(c *gin.Context) {
	id, ok := h.gitHTTPCredentialOwner(c)
	if !ok {
		return
	}
	switch c.Request.Method {
	case http.MethodPut:
		var input gitHTTPCredentialInput
		if !decodeLimit(c, &input, 16<<10) {
			return
		}
		cred, err := h.gitHTTPCredentialFromInput(c.Request.Context(), id, input)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err := h.repo.SaveGitHTTPCredential(id, input.ID, cred); err != nil {
			respondGitHTTPCredentialError(c, err)
			return
		}
	case http.MethodDelete:
		if err := h.repo.DeleteGitHTTPCredential(id, c.Param("credID")); err != nil {
			respondGitHTTPCredentialError(c, err)
			return
		}
	}
	creds, err := h.repo.GitHTTPCredentials(id)
	if err != nil {
		respond(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, creds)
}

func (h *usersHandlers) gitHTTPCredentialOwner(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid user id is required"})
		return 0, false
	}
	if user, ok := h.requestUser(c.Request, false); !ok || user.ID != id {
		c.JSON(http.StatusForbidden, gin.H{"error": "只能管理当前登录用户的 Git 访问令牌"})
		return 0, false
	}
	return id, true
}

func respondGitHTTPCredentialError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repo.ErrGitHTTPTokenRequired), errors.Is(err, repo.ErrGitHTTPCredentialManaged):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, repo.ErrGitHTTPCredentialExists):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, repo.ErrGitHTTPHostUnauthorized):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "此主机的访问令牌已不存在"})
	default:
		respond(c, err)
	}
}

// gitHTTPCredentialFromInput validates the form. The platform defaults to
// GitHub for github.com and "other" elsewhere.
func (h *usersHandlers) gitHTTPCredentialFromInput(ctx context.Context, userID int64, input gitHTTPCredentialInput) (domain.GitHTTPCredentialSecret, error) {
	endpoint, err := domain.ParseGitHTTPEndpoint(input.Host)
	if err != nil {
		return domain.GitHTTPCredentialSecret{}, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return domain.GitHTTPCredentialSecret{}, errors.New("请输入 1 到 80 个字符的凭据名称")
	}
	host := endpoint.Scope()
	platform := domain.GitPlatformOther
	if host == "github.com" {
		platform = domain.GitPlatformGitHub
	}
	if endpoint.Scheme != "http" && strings.TrimSpace(input.Platform) != "" {
		var ok bool
		if platform, ok = domain.NormalizeGitPlatform(input.Platform); !ok {
			return domain.GitHTTPCredentialSecret{}, errors.New("平台只能是 github、gitlab 或 other")
		}
	}
	username := strings.TrimSpace(input.Username)
	if len(username) > 128 || strings.ContainsRune(username, ':') || strings.IndexFunc(username, unicode.IsControl) >= 0 {
		return domain.GitHTTPCredentialSecret{}, errors.New("用户名不超过 128 个字符，且不能包含冒号或控制字符")
	}
	token := strings.TrimSpace(input.Token)
	if len(token) > 4096 || strings.IndexFunc(token, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return domain.GitHTTPCredentialSecret{}, errors.New("访问令牌不超过 4096 个字符，且不能包含空白或控制字符")
	}
	return domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{
			Name: name, Platform: platform, Host: host, Username: username},
		Token: token,
	}, nil
}

// verifyGitHTTPCredential checks the provider account or read access to a
// plaintext Git repository.
func (h *usersHandlers) verifyGitHTTPCredential(c *gin.Context) {
	id, ok := h.gitHTTPCredentialOwner(c)
	if !ok {
		return
	}
	cred, ok := h.repo.GitHTTPCredentialByID(c.Request.Context(), id, c.Param("credID"))
	if !ok {
		c.JSON(http.StatusNotFound, gitTokenVerifyResult{Error: "此主机的访问令牌已不存在"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	if strings.HasPrefix(cred.Host, "http://") {
		var input struct {
			RepoURL string `json:"repoUrl"`
		}
		if !decodeLimit(c, &input, 8<<10) {
			return
		}
		c.JSON(http.StatusOK, h.verifyPlainGitRepository(ctx, cred, input.RepoURL))
		return
	}
	c.JSON(http.StatusOK, verifyGitHTTPToken(ctx, cred, gitHTTPVerifyClient(h.repo.PlatformGitHTTPSAddresses)))
}

func (h *usersHandlers) verifyPlainGitRepository(ctx context.Context, cred domain.GitHTTPCredentialSecret, raw string) gitTokenVerifyResult {
	remote, _, err := gitwork.GitHTTPRepositoryURL(raw)
	if err != nil {
		return gitTokenVerifyResult{Error: err.Error()}
	}
	endpoint, ok := gitwork.GitHTTPRemoteEndpoint(remote)
	if !ok || endpoint.Scope() != cred.Host || endpoint.Scheme != "http" {
		return gitTokenVerifyResult{Error: "仓库地址必须与此令牌的 HTTP 主机和端口一致"}
	}
	authorized, err := h.repo.PlatformGitHTTPHostAuthorized(ctx, endpoint.Authority)
	if err != nil {
		return gitTokenVerifyResult{Error: "暂时无法读取 Git 主机授权，请稍后重试"}
	}
	if !authorized {
		return gitTokenVerifyResult{Error: repo.ErrGitHTTPHostUnauthorized.Error()}
	}
	workspace, err := os.MkdirTemp("", "loopforge-git-access-")
	if err != nil {
		return gitTokenVerifyResult{Error: "暂时无法创建 Git 校验目录"}
	}
	defer os.RemoveAll(workspace)
	ctx = gitwork.WithHTTPCredentials(ctx, map[string]gitwork.HTTPCredential{
		cred.Host: {Username: cred.GitUsername(), Token: cred.Token},
	})
	if _, err := gitwork.Run(ctx, workspace, "ls-remote", "--", remote); err != nil {
		return gitTokenVerifyResult{Error: "无法读取仓库，请检查仓库地址、HTTP 主机授权与令牌的读取权限"}
	}
	return gitTokenVerifyResult{RepositoryReadable: true}
}

func verifyGitHTTPToken(ctx context.Context, cred domain.GitHTTPCredentialSecret, client *http.Client) gitTokenVerifyResult {
	if cred.Managed {
		return verifyGongfengToken(ctx, cred.Token)
	}
	base := cred.APIBase()
	if base == "" {
		return gitTokenVerifyResult{Error: "该平台不支持在线校验，令牌会在 Git 操作时使用"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/user", nil)
	if err != nil {
		return gitTokenVerifyResult{Error: "无效的校验请求"}
	}
	req.Header.Set(cred.APIAuthHeader())
	if cred.Platform == domain.GitPlatformGitHub {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	res, err := client.Do(req)
	switch {
	case errors.Is(err, gitegress.ErrNonPublicAddress):
		return gitTokenVerifyResult{Error: "此 Git HTTPS 主机尚未授权，请联系平台管理员在「Git 主机信任」中登记。"}
	case errors.Is(err, gitegress.ErrHTTPSAddressChanged):
		return gitTokenVerifyResult{Error: "Git 主机解析地址已变更，请联系平台管理员更新该主机的 HTTPS 授权。"}
	case errors.Is(err, gitegress.ErrHTTPSHostLookup):
		return gitTokenVerifyResult{Error: "暂时无法读取 Git 主机授权，请稍后重试。"}
	case err != nil:
		return gitTokenVerifyResult{Error: fmt.Sprintf("无法连接 %s：%v", cred.Host, err)}
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusForbidden && cred.Platform == domain.GitPlatformGitLab {
		// A repository-only PAT (read_/write_repository) cannot call /user
		// but still clones and pushes; ask the token about itself instead.
		return verifyGitLabTokenScopes(ctx, cred, client, base)
	}
	if res.StatusCode != http.StatusOK {
		return gitTokenVerifyResult{Error: fmt.Sprintf("%s 返回 HTTP %d，请检查令牌", cred.Host, res.StatusCode)}
	}
	var user struct {
		Login    string `json:"login"`
		Username string `json:"username"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&user) != nil {
		return gitTokenVerifyResult{Error: fmt.Sprintf("%s 返回了无法识别的响应", cred.Host)}
	}
	login := user.Login
	if cred.Platform == domain.GitPlatformGitLab {
		login = user.Username
	}
	if login == "" {
		return gitTokenVerifyResult{Error: fmt.Sprintf("%s 返回了无法识别的响应", cred.Host)}
	}
	// Repository permissions are per repository; /user proves identity only.
	return gitTokenVerifyResult{Valid: true, Login: login}
}

// verifyGitLabTokenScopes reads GET /personal_access_tokens/self for a GitLab
// token that /user rejected with 403. A token with a repository scope is
// valid for Git; one GitLab will not describe is reported as unverified,
// not invalid, because Git operations may still accept it.
func verifyGitLabTokenScopes(ctx context.Context, cred domain.GitHTTPCredentialSecret, client *http.Client, base string) gitTokenVerifyResult {
	unverified := gitTokenVerifyResult{Note: fmt.Sprintf("%s 不允许该令牌调用 API（缺少 read_user 或 api 范围），无法在线确认；令牌仍可能可用于 Git 读写，可在 Git 操作中确认", cred.Host)}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/personal_access_tokens/self", nil)
	if err != nil {
		return unverified
	}
	req.Header.Set(cred.APIAuthHeader())
	res, err := client.Do(req)
	if err != nil {
		return unverified
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return gitTokenVerifyResult{Error: fmt.Sprintf("%s 返回 HTTP 401，令牌无效或已过期", cred.Host)}
	}
	if res.StatusCode != http.StatusOK {
		return unverified
	}
	var token struct {
		Active  bool     `json:"active"`
		Revoked bool     `json:"revoked"`
		Scopes  []string `json:"scopes"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&token) != nil {
		return unverified
	}
	if token.Revoked || !token.Active {
		return gitTokenVerifyResult{Scopes: token.Scopes, Error: fmt.Sprintf("%s 上的令牌已撤销或已过期", cred.Host)}
	}
	for _, scope := range token.Scopes {
		if scope == "read_repository" || scope == "write_repository" {
			return gitTokenVerifyResult{Valid: true, Scopes: token.Scopes, Note: "令牌可用于仓库读写（" + strings.Join(token.Scopes, ", ") + "），但没有 API 范围，无法读取账号；创建 MR 等 API 操作需要 api 范围"}
		}
	}
	return gitTokenVerifyResult{Scopes: token.Scopes, Missing: []string{"read_repository"}, Error: fmt.Sprintf("%s 上的令牌没有仓库读写范围（read_repository / write_repository）", cred.Host)}
}
