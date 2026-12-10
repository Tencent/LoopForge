package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

type requestUserContextKey struct{}

// accountDisabledMessage is shown wherever a 停用 account tries to sign in.
const accountDisabledMessage = "账号已停用，请联系平台管理员"

// loginDisabled reports whether a stored login has been 停用.
func (d deps) loginDisabled(login string) bool {
	if d.repo == nil || strings.TrimSpace(login) == "" {
		return false
	}
	stored, ok := d.repo.UserByLoginName(login)
	return ok && stored.Disabled()
}

func authRequired() bool {
	value := strings.TrimSpace(os.Getenv("AGENTFLOW_AUTH_REQUIRED"))
	if value == "" {
		return false
	}
	required, err := strconv.ParseBool(value)
	return err == nil && required
}

type tokenHandlers struct {
	*deps
}

// userAccessAuth protects public API and MCP calls when explicitly enabled.
// Studio assets and the login exchange remain public so a guest can reach the
// sign-in flow. Token-management handlers always enforce interactive login.
func (h *tokenHandlers) userAccessAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		// Always attach the signed-in actor when present. LocalInvoker and
		// background generation hops reuse this request context; without the
		// key, login-gated tools (runs_cancel, etc.) see an anonymous
		// call and return 请先登录 even though the outer /mcp or generation
		// request was authenticated via cookie.
		user, ok, err := h.accessUser(c.Request)
		if authRequired() && protectedAccessPath(c.Request.URL.Path) && !ok {
			if err != nil {
				// A database failure is not a bad credential: answer 503 so
				// clients retry instead of discarding a valid token.
				log.Printf("[auth] api token lookup failed for %s: %v", c.Request.URL.Path, err)
				c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "authentication temporarily unavailable"})
				c.Abort()
				return
			}
			c.Header("WWW-Authenticate", `Bearer realm="AgentFlow"`)
			c.JSON(http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			c.Abort()
			return
		}
		if ok {
			c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), requestUserContextKey{}, user))
		}
		c.Next()
	}
}

func isKnowledgeOAuthCallbackPath(path string) bool {
	if path == "/api/knowledge/oauth/callback" {
		return true
	}
	rest, ok := strings.CutPrefix(path, "/api/knowledge/oauth/")
	if !ok {
		return false
	}
	typ, ok := strings.CutSuffix(rest, "/callback")
	if !ok || typ == "" {
		return false
	}
	return !strings.Contains(typ, "/")
}

func protectedAccessPath(path string) bool {
	// Ingestion always checks its own project-scoped credential.
	if path == insightIngestPath {
		return false
	}
	// OAuth callbacks arrive in a fresh tab without a platform session; the
	// signed state parameter is the credential.
	if isKnowledgeOAuthCallbackPath(path) {
		return false
	}
	if path == "/mcp" {
		return true
	}
	if !strings.HasPrefix(path, "/api/") {
		return false
	}
	// Runner-agent endpoints carry their own bootstrap/session credentials.
	if isRunnerAgentPath(path) {
		return false
	}
	switch path {
	// gongfeng/start checks the session itself so a signed-out browser
	// gets a page that says so, not a bare JSON 401.
	case "/api/health", "/api/auth/password", "/api/auth/setup", "/api/auth/register", "/api/auth/current", "/api/auth/exchange", "/api/auth/logout", "/api/auth/local", "/api/auth/photo", "/api/auth/gongfeng/start", "/api/auth/gongfeng/callback":
		return false
	default:
		if strings.HasPrefix(path, "/api/auth/photo/") {
			return false
		}
		return path != "/api/auth/tokens" && !strings.HasPrefix(path, "/api/auth/tokens/")
	}
}

// requestUser 挂 deps（token 鉴权与多个领域共用）。It resolves a signed
// browser session or a user API token. Gateway identity headers are resolved
// by authCurrent, which exchanges them for the signed HttpOnly browser cookie.
func (d deps) requestUser(r *http.Request, allowBearer bool) (*auth.User, bool) {
	if current, ok := r.Context().Value(requestUserContextKey{}).(*auth.User); ok && current != nil && !current.IsGuest {
		return current, true
	}
	if allowBearer {
		if raw, ok := bearerToken(r); ok {
			user, ok, _ := d.bearerUser(raw)
			return user, ok
		}
	}
	cookie, err := r.Cookie(authCookieName)
	if err != nil || cookie.Value == "" {
		return d.previewLocalAuthUser()
	}
	user, err := d.getAuthClient().ParseSignedUser(cookie.Value)
	if err != nil || user == nil || user.IsGuest || strings.TrimSpace(user.LoginName) == "" {
		return d.previewLocalAuthUser()
	}
	if authSessionExpired(user) {
		return d.previewLocalAuthUser()
	}
	if stored, exists := d.repo.UserByLoginName(user.LoginName); exists {
		// Sessions are signed cookies, so 停用 ends them here: the account is
		// looked up on every request and a disabled one is no longer signed in.
		if stored.Disabled() {
			return nil, false
		}
		user.ID = stored.ID
		user.StaffID = stored.StaffID
		user.ChineseName = stored.ChineseName
		user.DeptID = stored.DeptID
		user.DeptName = stored.DeptName
	}
	return user, true
}

// accessUser is requestUser(r, true) for userAccessAuth: it also reports a
// failed API token lookup instead of treating it like an invalid token.
func (d deps) accessUser(r *http.Request) (*auth.User, bool, error) {
	if current, ok := r.Context().Value(requestUserContextKey{}).(*auth.User); ok && current != nil && !current.IsGuest {
		return current, true, nil
	}
	if raw, ok := bearerToken(r); ok {
		return d.bearerUser(raw)
	}
	user, ok := d.requestUser(r, false)
	return user, ok, nil
}

// bearerUser resolves a user API token. err is non-nil only when the token
// lookup itself failed.
func (d deps) bearerUser(raw string) (*auth.User, bool, error) {
	sum := sha256.Sum256([]byte(raw))
	token, valid, err := d.repo.ActiveAPITokenByHash(hex.EncodeToString(sum[:]), time.Now().UTC())
	if err != nil || !valid {
		return nil, false, err
	}
	// A 停用 account's API tokens stop working with its sessions.
	if stored, exists := d.repo.User(token.UserID); exists && !stored.Disabled() {
		return domainUserToAuth(stored), true, nil
	}
	return nil, false, nil
}

func bearerToken(r *http.Request) (string, bool) {
	value := strings.TrimSpace(r.Header.Get("Authorization"))
	scheme, raw, ok := strings.Cut(value, " ")
	raw = strings.TrimSpace(raw)
	return raw, ok && strings.EqualFold(scheme, "Bearer") && raw != ""
}

// previewLocalAuthUser signs the configured local acceptance user into this
// process only. It stays off unless the preview start script sets
// AGENTFLOW_PREVIEW_LOCAL_LOGIN=1, authentication is not required, and
// AGENTFLOW_LOCAL_LOGIN_USER names an existing user.
func (d deps) previewLocalAuthUser() (*auth.User, bool) {
	if strings.TrimSpace(os.Getenv("AGENTFLOW_PREVIEW_LOCAL_LOGIN")) != "1" || authRequired() || d.repo == nil {
		return nil, false
	}
	login := strings.TrimSpace(os.Getenv("AGENTFLOW_LOCAL_LOGIN_USER"))
	if login == "" {
		return nil, false
	}
	stored, ok := d.repo.UserByLoginName(login)
	if !ok || stored.Disabled() {
		return nil, false
	}
	user := domainUserToAuth(stored)
	user.AvatarURL = auth.AvatarURL(stored.LoginName, 100)
	return user, true
}

func domainUserToAuth(user domain.User) *auth.User {
	return &auth.User{
		ID:              user.ID,
		StaffID:         user.StaffID,
		LoginName:       user.LoginName,
		ChineseName:     user.ChineseName,
		DeptID:          user.DeptID,
		DeptName:        user.DeptName,
		IsGuest:         false,
		IsPlatformAdmin: repo.IsAllowlistedPlatformAdmin(user.LoginName) || domain.IsPlatformAdmin(user),
		AuthTime:        time.Now().UTC(),
	}
}

// annotateUser fills IsPlatformAdmin from the store / builtin allowlist.
// The flag is computed on every response so a cookie never becomes the source of truth.
func (d deps) annotateUser(user *auth.User) *auth.User {
	if user == nil || user.IsGuest {
		return user
	}
	if d.repo != nil {
		user.IsPlatformAdmin = d.repo.IsPlatformAdmin(user.LoginName)
		return user
	}
	user.IsPlatformAdmin = repo.IsAllowlistedPlatformAdmin(user.LoginName)
	return user
}

func (d deps) isPlatformAdmin(r *http.Request) bool {
	user, ok := d.requestUser(r, true)
	if !ok || user == nil {
		return false
	}
	if d.repo != nil {
		return d.repo.IsPlatformAdmin(user.LoginName)
	}
	return repo.IsAllowlistedPlatformAdmin(user.LoginName)
}

// 路由: g.GET("/api/auth/tokens", h.authTokens)
//
//	g.POST("/api/auth/tokens", h.authTokens)
func (h *tokenHandlers) authTokens(c *gin.Context) {
	lang := locale.Request(c.Request)
	user, ok := h.interactiveTokenOwner(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, map[string]string{"error": lang.Text("请先登录后管理个人 Token", "Sign in to manage personal API tokens.")})
		return
	}
	if user.ID <= 0 {
		if err := h.repo.PutUser(user.ToDomain()); err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": lang.Text("保存登录用户失败", "Could not save signed-in user.")})
			return
		}
		if stored, exists := h.repo.UserByLoginName(user.LoginName); exists {
			user.ID = stored.ID
		}
	}

	switch c.Request.Method {
	case http.MethodGet:
		c.JSON(http.StatusOK, h.repo.APITokens(user.ID))
	case http.MethodPost:
		var input struct {
			Name          string `json:"name"`
			ExpiresInDays int    `json:"expiresInDays"`
		}
		if !decode(c, &input) {
			return
		}
		name := strings.TrimSpace(input.Name)
		if name == "" {
			c.JSON(http.StatusBadRequest, map[string]string{"error": lang.Text("Token 名称不能为空", "Token name is required.")})
			return
		}
		if len([]rune(name)) > 128 {
			c.JSON(http.StatusBadRequest, map[string]string{"error": lang.Text("Token 名称不能超过 128 个字符", "Token name cannot exceed 128 characters.")})
			return
		}
		days := input.ExpiresInDays
		if days == 0 {
			days = 90
		}
		if days < 1 || days > 365 {
			c.JSON(http.StatusBadRequest, map[string]string{"error": lang.Text("有效期必须在 1 到 365 天之间", "Expiration must be between 1 and 365 days.")})
			return
		}
		plain, err := newAPIToken()
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": lang.Text("生成 Token 失败", "Could not generate token.")})
			return
		}
		now := time.Now().UTC()
		expires := now.Add(time.Duration(days) * 24 * time.Hour)
		sum := sha256.Sum256([]byte(plain))
		tokenID := "tok-" + randomID()
		sealed, err := h.repo.SealAPIToken(user.ID, tokenID, plain)
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": lang.Text("加密 Token 失败", "Could not encrypt token.")})
			return
		}
		token := domain.APIToken{
			ID:          tokenID,
			UserID:      user.ID,
			Name:        name,
			Prefix:      tokenPrefix(plain),
			TokenHash:   hex.EncodeToString(sum[:]),
			SealedToken: sealed,
			Retrievable: sealed != "",
			ExpiresAt:   &expires,
			CreatedAt:   now,
		}
		if err := h.repo.PutAPIToken(token); err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": lang.Text("保存 Token 失败", "Could not save token.")})
			return
		}
		c.JSON(http.StatusCreated, map[string]any{"token": plain, "metadata": token})
	}
}

// 路由: g.POST("/api/auth/tokens/:id/reveal", h.authTokenReveal)
func (h *tokenHandlers) authTokenReveal(c *gin.Context) {
	lang := locale.Request(c.Request)
	user, ok := h.interactiveTokenOwner(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, map[string]string{"error": lang.Text("请先登录后管理个人 Token", "Sign in to manage personal API tokens.")})
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, map[string]string{"error": lang.Text("Token ID 不能为空", "Token ID is required.")})
		return
	}
	plain, err := h.repo.RevealAPIToken(id, user.ID, time.Now().UTC())
	if err != nil {
		switch {
		case errors.Is(err, repo.ErrAPITokenNotFound):
			c.JSON(http.StatusNotFound, map[string]string{"error": lang.Text("访问密钥不存在或已失效", "Access key not found or expired.")})
		case errors.Is(err, repo.ErrAPITokenNotRetrievable):
			c.JSON(http.StatusConflict, map[string]string{"error": lang.Text("该访问密钥未保存可取回密文，请重新创建", "This access key cannot be revealed because no encrypted copy was stored. Create a new key.")})
		case errors.Is(err, repo.ErrAPITokenDecrypt):
			c.JSON(http.StatusServiceUnavailable, map[string]string{"error": lang.Text("无法解密访问密钥，请检查平台加密密钥或重新创建", "Could not decrypt the access key. Check the platform encryption key or create a new key.")})
		default:
			c.JSON(http.StatusInternalServerError, map[string]string{"error": lang.Text("读取访问密钥失败", "Could not read the access key.")})
		}
		return
	}
	c.JSON(http.StatusOK, map[string]string{"token": plain})
}

// 路由: g.DELETE("/api/auth/tokens/:id", h.authToken)
func (h *tokenHandlers) authToken(c *gin.Context) {
	lang := locale.Request(c.Request)
	user, ok := h.interactiveTokenOwner(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, map[string]string{"error": lang.Text("请先登录后管理个人 Token", "Sign in to manage personal API tokens.")})
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, map[string]string{"error": lang.Text("Token ID 不能为空", "Token ID is required.")})
		return
	}
	if !h.repo.RevokeAPIToken(id, user.ID, time.Now().UTC()) {
		c.JSON(http.StatusNotFound, map[string]string{"error": lang.Text("Token 不存在或已撤销", "Token not found or already revoked.")})
		return
	}
	c.JSON(http.StatusOK, map[string]bool{"ok": true})
}

// interactiveTokenOwner resolves the browser-session user for token
// management. userAccessAuth already attaches Bearer callers to the request
// context, so requestUser(…, false) alone would still accept an API token and
// let a leaked token mint replacements that outlive its revocation.
func (h *tokenHandlers) interactiveTokenOwner(c *gin.Context) (*auth.User, bool) {
	if _, bearer := bearerToken(c.Request); bearer {
		return nil, false
	}
	return h.requestUser(c.Request, false)
}

func newAPIToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return "afp_" + base64.RawURLEncoding.EncodeToString(raw), nil
}

func randomID() string {
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

func tokenPrefix(token string) string {
	if len(token) <= 12 {
		return token
	}
	return token[:12]
}
