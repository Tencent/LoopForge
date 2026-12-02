package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

var (
	registerMu   sync.Mutex
	loginPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{1,63}$`)
)

const (
	signupClosedMessage       = "自助注册已关闭，请联系管理员创建账号"
	signupClosedFeishuMessage = "自助注册已关闭，请使用飞书登录，或联系管理员创建账号"
)

// envSwitchOff reports whether the environment variable name is explicitly
// turned off ("0", "false", "no" or "off", case-insensitive).
func envSwitchOff(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "0", "false", "no", "off":
		return true
	}
	return false
}

// signupEnabled reports whether visitors may create accounts after the first
// administrator exists, through any self-service path (password sign-up or
// Feishu auto-provisioning). Defaults to on; public deployments should
// disable it.
func signupEnabled() bool { return !envSwitchOff("AGENTFLOW_ALLOW_SIGNUP") }

// passwordSignupEnabled reports whether the password sign-up form is open.
// AGENTFLOW_ALLOW_PASSWORD_SIGNUP can only tighten AGENTFLOW_ALLOW_SIGNUP:
// unset, empty or any other value inherits it.
func passwordSignupEnabled() bool {
	return signupEnabled() && !envSwitchOff("AGENTFLOW_ALLOW_PASSWORD_SIGNUP")
}

// passwordSignupClosedMessage points visitors at Feishu only when Feishu
// sign-in can actually create their account.
func passwordSignupClosedMessage() string {
	if signupEnabled() && feishuSignInEnabled() {
		return signupClosedFeishuMessage
	}
	return signupClosedMessage
}

// Local browser enrollment belongs to password installations. An external
// identity deployment may never create a password account through this path.
// SSO counts only when both the app token and login URL are set, the same
// condition under which auth.Client.LoginURL leaves the password login page.
// externalIdentityOnly reports a deployment whose users sign in through a
// trusted gateway or SSO, where browser password sign-up is never offered.
func (h *authHandlers) externalIdentityOnly() bool {
	cfg := h.getAuthClient().Config()
	sso := strings.TrimSpace(cfg.AppToken) != "" && strings.TrimSpace(cfg.LoginURL) != ""
	return trustGatewayIdentityHeaders() || sso
}

// firstAccountBecomesAdmin reports whether the next account created (browser
// setup or Feishu provisioning) is the installation's first account and so
// becomes the platform administrator: the database has no user and operators
// did not name the admins (AGENTFLOW_PLATFORM_ADMINS or the built-in list),
// in which case only listed accounts are administrators (upstream rule).
func (h *authHandlers) firstAccountBecomesAdmin() bool {
	return h.repo.UserCount() == 0 && len(repo.EnvPlatformAdmins()) == 0 && len(repo.BuiltinPlatformAdmins) == 0
}

// localSignupOptions reports whether the browser setup step (first account)
// is pending and whether the password sign-up form is open. The first account
// follows firstAccountBecomesAdmin, the rule Feishu provisioning shares
// (resolveFeishuUser).
func (h *authHandlers) localSignupOptions() (needsSetup, allowed bool, err error) {
	if h.externalIdentityOnly() {
		return false, false, nil
	}
	needsSetup = h.firstAccountBecomesAdmin()
	return needsSetup, needsSetup || passwordSignupEnabled(), nil
}

func (h *authHandlers) authSetup(c *gin.Context) {
	needsSetup, passwordAllowed, err := h.localSignupOptions()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "无法读取注册状态"})
		return
	}
	local := !h.externalIdentityOnly()
	c.JSON(http.StatusOK, gin.H{
		"needsSetup":            needsSetup,
		"signupEnabled":         needsSetup || (local && signupEnabled()),
		"passwordSignupEnabled": passwordAllowed,
		"feishuEnabled":         feishuSignInEnabled(),
	})
}

const welcomeProjectID = "welcome"

// joinWelcomeProject makes the seeded demo project usable by new accounts so
// the onboarding path works before they create a project of their own.
func (h *authHandlers) joinWelcomeProject(userID int64) { joinWelcomeProject(h.repo, userID) }

func joinWelcomeProject(store *repo.Store, userID int64) {
	project, ok := store.Project(welcomeProjectID)
	if !ok {
		return
	}
	for _, m := range project.Members {
		if m.UserID == userID {
			return
		}
	}
	project.Members = append(project.Members, domain.ProjectMember{UserID: userID, Role: "member"})
	if err := store.PutProject(project); err != nil {
		log.Printf("join welcome project: %v", err)
	}
}

func (h *authHandlers) authRegister(c *gin.Context) {
	origin, err := url.Parse(c.GetHeader("Origin"))
	if err != nil || origin.Host != c.Request.Host || (origin.Scheme != "http" && origin.Scheme != "https") {
		c.JSON(http.StatusForbidden, gin.H{"error": "invalid request origin"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var input struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if c.ShouldBindJSON(&input) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid registration request"})
		return
	}
	input.Login = strings.TrimSpace(input.Login)
	if !loginPattern.MatchString(input.Login) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名需 2–64 位，以字母或数字开头，只能包含字母、数字、_ . -"})
		return
	}
	if len(input.Password) < repo.MinPasswordLength || len(input.Password) > repo.MaxPasswordLength {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("密码需 %d–%d 个字符", repo.MinPasswordLength, repo.MaxPasswordLength)})
		return
	}
	// A closed sign-up is refused before it spends the shared password budget.
	// The check under registerMu below stays authoritative.
	if !passwordSignupEnabled() && h.repo.UserCount() != 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": passwordSignupClosedMessage()})
		return
	}
	// Only a valid request reaches the accounts, so only it spends the shared
	// password budget (see passwordLimiter).
	if !h.allowPasswordAttempt(c.RemoteIP()) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "Too many attempts. Try again in a minute."})
		return
	}
	registerMu.Lock()
	first, allowed, err := h.localSignupOptions()
	if err != nil {
		registerMu.Unlock()
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "无法读取注册状态"})
		return
	}
	if !allowed {
		registerMu.Unlock()
		c.JSON(http.StatusForbidden, gin.H{"error": passwordSignupClosedMessage()})
		return
	}
	if repo.IsAllowlistedPlatformAdmin(input.Login) {
		registerMu.Unlock()
		c.JSON(http.StatusForbidden, gin.H{"error": "该用户名是已配置的平台管理员，请由运维用账号命令创建，不能在浏览器中注册"})
		return
	}
	u, err := h.repo.CreateLocalAccount(input.Login, input.Password, first)
	if err == nil && !first {
		h.joinWelcomeProject(u.ID)
	}
	registerMu.Unlock()
	if errors.Is(err, repo.ErrLoginTaken) {
		c.JSON(http.StatusConflict, gin.H{"error": "该用户名已被使用"})
		return
	}
	if err != nil {
		respond(c, err)
		return
	}
	user := domainUserToAuth(u)
	token, err := h.getAuthClient().SignUser(user)
	if err != nil {
		respond(c, err)
		return
	}
	h.setAuthCookie(c.Writer, c.Request, token)
	c.JSON(http.StatusOK, gin.H{"user": h.annotateUser(user), "admin": first})
}
