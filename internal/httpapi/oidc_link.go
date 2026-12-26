package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"agentflow/internal/repo"
)

// Upstream's feature/enterprise-sso records (issuer, subject) -> user_id but
// ships no way to create that row: a verified identity that is not already
// linked lands on oidc_error=unlinked, and an operator would have to INSERT
// into oidc_identities by hand. These two endpoints close that gap so a
// self-hosted deployment can be used without touching the database.

// oidcLinkRequest carries a re-confirmation of the signed-in account's local
// password. The identity itself is never supplied by the caller: it arrives
// from the identity provider, so typing an issuer/subject pair cannot claim
// someone else's identity.
type oidcLinkRequest struct {
	Password string `json:"password"`
}

// oidcLinkStart starts the provider round-trip for the signed-in account.
// The route sits behind userAccessAuth, so the session names the account; the
// password is a second factor against a hijacked tab, not the account
// selector. The callback binds whatever identity the provider returns to this
// account id and never issues a second session.
func (h *authHandlers) oidcLinkStart(c *gin.Context) {
	if !h.oidcAvailable(c.Request) {
		c.Status(http.StatusNotFound)
		return
	}
	if !authRequired() {
		c.JSON(http.StatusConflict, gin.H{"error": "平台未启用强制登录，无需关联企业账号"})
		return
	}
	current, ok := h.requestUser(c.Request, false)
	if !ok || current.ID == 0 || current.IsGuest {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	var body oidcLinkRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	if !h.allowPasswordAttempt(c.RemoteIP()) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "尝试次数过多，请稍后再试"})
		return
	}
	// Re-read the account so a disabled or deleted one cannot link, and so the
	// link targets what the password check actually proved.
	u, found := h.repo.User(current.ID)
	if !found || u.Disabled() {
		c.JSON(http.StatusForbidden, gin.H{"error": accountDisabledMessage, "code": "account_disabled"})
		return
	}
	if !h.repo.CheckLocalPassword(u.ID, body.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "密码不正确"})
		return
	}
	location, err := h.beginLink(c.Request.Context(), c, u.ID)
	if err != nil {
		if errors.Is(err, repo.ErrOIDCIdentityLinked) {
			c.JSON(http.StatusConflict, gin.H{"error": "该企业账号已关联到其他平台账号"})
			return
		}
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "企业登录暂时不可用，请稍后重试"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"redirectUrl": location})
}

// oidcLinkUnlink removes the identity link for the signed-in account, so the
// account falls back to password sign-in. It deliberately does not delete the
// user or any project data.
func (h *usersHandlers) oidcUnlink(c *gin.Context) {
	current, ok := h.requestUser(c.Request, false)
	if !ok || current.ID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	removed, err := h.repo.DeleteOIDCIdentityByUser(context.Background(), current.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "解除关联失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"unlinked": removed})
}

// oidcLinks lists the identities bound to the signed-in account, so a person
// can see which provider sign-in reaches them.
func (h *usersHandlers) oidcLinks(c *gin.Context) {
	current, ok := h.requestUser(c.Request, false)
	if !ok || current.ID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	links, err := h.repo.OIDCIdentitiesByUser(context.Background(), current.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取关联失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"identities": links})
}
