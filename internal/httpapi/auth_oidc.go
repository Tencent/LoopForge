package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"agentflow/internal/auth"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	oidcLoginTTL = 10 * time.Minute
	oidcTimeout  = 10 * time.Second
)

func (h *authHandlers) oidcAvailable(r *http.Request) bool {
	// h.oidc is nil when AGENTFLOW_OIDC_* is unset, so an installation
	// without enterprise sign-in never reaches the client.
	return h.oidc != nil && h.oidc.MatchesHost(r.Host) && (!h.oidc.Secure() || secureRequest(r))
}

// oidcLinkURL tells a signed-in page whether the account can bind an
// enterprise identity from where it is. The login page's bind panel is only
// reachable while someone is still on /login.html, and every password sign-in
// redirects straight into the app, so that panel is effectively dead. The
// profile popover reads this flag and runs the bind flow itself instead.
func (h *authHandlers) oidcLinkURL(r *http.Request) string {
	if !h.oidcAvailable(r) || !authRequired() {
		return ""
	}
	return "/api/auth/oidc/link"
}

func (h *authHandlers) oidcStart(c *gin.Context) {
	if !h.oidcAvailable(c.Request) {
		c.Status(http.StatusNotFound)
		return
	}
	oidcResponseHeaders(c)
	returnPath := h.oidcReturnPath(c.Request)
	ctx, cancel := context.WithTimeout(c.Request.Context(), oidcTimeout)
	defer cancel()

	cookieName := h.oidcBrowserCookieName()
	browser, _ := c.Cookie(cookieName)
	if len(browser) != 43 {
		browser = newOIDCValue()
	}
	state, nonce, verifier := newOIDCValue(), newOIDCValue(), newOIDCValue()
	location, err := h.oidc.AuthorizationURL(ctx, state, nonce, verifier)
	if err != nil {
		c.Redirect(http.StatusSeeOther, oidcLoginPage(returnPath, "unavailable"))
		return
	}
	now := time.Now().UTC()
	login := repo.OIDCLogin{
		State: oidcDigest(state), Browser: oidcDigest(browser), Nonce: nonce, Verifier: verifier,
		ReturnPath: returnPath, ExpiresAt: now.Add(oidcLoginTTL),
	}
	if err := h.repo.CreateOIDCLogin(ctx, login, now); err != nil {
		c.Redirect(http.StatusSeeOther, oidcLoginPage(returnPath, "unavailable"))
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: cookieName, Value: browser, Path: "/", HttpOnly: true, Secure: h.oidc.Secure(),
		SameSite: http.SameSiteLaxMode, MaxAge: int(oidcLoginTTL.Seconds()),
	})
	c.Redirect(http.StatusFound, location)
}

// beginLink starts the provider round-trip for an account that already proved
// its local password. The browser cookie and one-time state are the same as a
// normal sign-in, so the callback cannot be replayed into a session.
func (h *authHandlers) beginLink(ctx context.Context, c *gin.Context, userID int64) (string, error) {
	cookieName := h.oidcBrowserCookieName()
	browser, _ := c.Cookie(cookieName)
	if len(browser) != 43 {
		browser = newOIDCValue()
	}
	state, nonce, verifier := newOIDCValue(), newOIDCValue(), newOIDCValue()
	location, err := h.oidc.AuthorizationURL(ctx, state, nonce, verifier)
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	login := repo.OIDCLogin{
		State: oidcDigest(state), Browser: oidcDigest(browser), Nonce: nonce, Verifier: verifier,
		ReturnPath: "/", ExpiresAt: now.Add(oidcLoginTTL), LinkUserID: userID,
	}
	if err := h.repo.CreateOIDCLogin(ctx, login, now); err != nil {
		return "", err
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: cookieName, Value: browser, Path: "/", HttpOnly: true, Secure: h.oidc.Secure(),
		SameSite: http.SameSiteLaxMode, MaxAge: int(oidcLoginTTL.Seconds()),
	})
	return location, nil
}

func (h *authHandlers) oidcCallback(c *gin.Context) {
	if !h.oidcAvailable(c.Request) {
		c.Status(http.StatusNotFound)
		return
	}
	oidcResponseHeaders(c)
	browser, _ := c.Cookie(h.oidcBrowserCookieName())
	state := c.Query("state")
	if len(state) != 43 || len(browser) != 43 {
		c.Redirect(http.StatusSeeOther, oidcLoginPage("/", "invalid"))
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), oidcTimeout)
	defer cancel()
	login, err := h.repo.ConsumeOIDCLogin(ctx, oidcDigest(state), oidcDigest(browser), time.Now().UTC())
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.Redirect(http.StatusSeeOther, oidcLoginPage("/", "invalid"))
		return
	}
	if err != nil {
		c.Redirect(http.StatusSeeOther, oidcLoginPage("/", "unavailable"))
		return
	}
	code := c.Query("code")
	if code == "" || c.Query("error") != "" {
		c.Redirect(http.StatusSeeOther, oidcLoginPage(login.ReturnPath, "invalid"))
		return
	}
	claims, err := h.oidc.Exchange(ctx, code, login.Nonce, login.Verifier)
	if err != nil {
		c.Redirect(http.StatusSeeOther, oidcLoginPage(login.ReturnPath, "invalid"))
		return
	}
	if login.LinkUserID != 0 {
		// A link round-trip carries an account id and must never issue a
		// session: the account already proved its password before the redirect.
		// Both outcomes go back into the app, not to the password page: the
		// person is signed in, and oidcLoginPage("/", ...) always resolves to
		// /login.html, which would strand them on a second login form.
		if err := h.repo.LinkOIDCIdentity(ctx, claims.Issuer, claims.Subject, login.LinkUserID, "self-service", time.Now().UTC()); err != nil {
			c.Redirect(http.StatusSeeOther, oidcAppNoticePath("linkfailed"))
			return
		}
		c.Redirect(http.StatusSeeOther, oidcAppNoticePath("linked"))
		return
	}
	// Signing in provisions the account on first use, the way the other
	// internal services do, instead of making people create a password account
	// and link it afterwards. The provider identity is the key; the login
	// name in the token only labels the new account.
	user, err := h.repo.EnsureOIDCAccount(ctx, claims.Issuer, claims.Subject, claims.LoginName, claims.DisplayName)
	// Refuse, and say which name blocked it: the account that holds the name
	// may well be the person's own, so the login page can name it and send them
	// down the manual bind route instead of leaving them on a blank form.
	var taken repo.OIDCLoginTakenError
	if errors.As(err, &taken) {
		c.Redirect(http.StatusSeeOther, oidcLoginPageNamed(login.ReturnPath, "nametaken", taken.LoginName))
		return
	}
	if err != nil {
		c.Redirect(http.StatusSeeOther, oidcLoginPage(login.ReturnPath, "unavailable"))
		return
	}
	// A 停用 account must not sign in through the provider either: authLocal,
	// authPassword and the cookie path all refuse it, and the identity mapping
	// outlives the disablement. The account keeps its link; only the session is
	// refused, with a reason the login page can show instead of an empty form.
	if user.Disabled() {
		c.Redirect(http.StatusSeeOther, oidcLoginPage(login.ReturnPath, "disabled"))
		return
	}
	sessionUser := domainUserToAuth(user)
	sessionUser.AuthMethod = auth.AuthMethodOIDC
	token, err := h.getAuthClient().SignUser(sessionUser)
	if err != nil {
		c.Redirect(http.StatusSeeOther, oidcLoginPage(login.ReturnPath, "unavailable"))
		return
	}
	h.setAuthCookie(c.Writer, c.Request, token)
	c.Redirect(http.StatusSeeOther, login.ReturnPath)
}

func (h *authHandlers) oidcBrowserCookieName() string {
	if h.oidc.Secure() {
		return "__Host-agentflow_oidc"
	}
	return "agentflow_oidc"
}

func newOIDCValue() string {
	var value [32]byte
	rand.Read(value[:])
	return base64.RawURLEncoding.EncodeToString(value[:])
}

func oidcDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func oidcResponseHeaders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
}

func (h *authHandlers) oidcReturnPath(r *http.Request) string {
	for _, candidate := range []string{r.URL.Query().Get("return_url"), r.Referer()} {
		if path := oidcSameOriginPath(h.oidc.Origin(), candidate); path != "" {
			return path
		}
	}
	return "/"
}

func oidcSameOriginPath(origin, raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" {
		return ""
	}
	if u.IsAbs() || u.Host != "" {
		if u.Scheme == "" || !strings.EqualFold(u.Scheme+"://"+u.Host, origin) {
			return ""
		}
	}
	if !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") ||
		strings.ContainsAny(u.Path, "\\\r\n\t") || u.Path == "/login.html" || strings.HasPrefix(u.Path, "/api/auth/") {
		return ""
	}
	u.Scheme, u.Host = "", ""
	return u.String()
}

func oidcLoginPage(path, reason string) string {
	return oidcLoginPageNamed(path, reason, "")
}

// oidcAppNoticePath sends a finished link round-trip back into the app with a
// one-shot notice. /login.html is the wrong destination for it: the person is
// signed in, so the page's own bind panel is unreachable there anyway, and
// landing on it shows a second password form.
func oidcAppNoticePath(notice string) string {
	if notice == "" {
		return "/"
	}
	return "/?" + url.Values{"oidc_notice": {notice}}.Encode()
}

// oidcLoginPageNamed also carries the login name that blocked provisioning, so
// the page can pre-fill the password form and point at the bind panel. The name
// is echoed into a query string, so it is constrained to the same alphabet the
// provisioning path accepts; anything else is dropped rather than encoded, and
// the page still works without it.
func oidcLoginPageNamed(path, reason, loginName string) string {
	query := url.Values{}
	if path != "/" {
		query.Set("return_url", path)
	}
	if reason != "" {
		query.Set("oidc_error", reason)
	}
	if loginName = safeOIDCLoginHint(loginName); loginName != "" {
		query.Set("oidc_login", loginName)
	}
	if len(query) == 0 {
		return "/login.html"
	}
	return "/login.html?" + query.Encode()
}

// safeOIDCLoginHint mirrors the alphabet normaliseOIDCLogin produces, so what
// comes back out of the query string is exactly what was looked up.
func safeOIDCLoginHint(raw string) string {
	if len(raw) == 0 || len(raw) > 64 {
		return ""
	}
	for _, r := range raw {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '.' || r == '-'
		if !ok {
			return ""
		}
	}
	return raw
}
