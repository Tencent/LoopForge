package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
)

type usersHandlers struct {
	*deps
}

func (h *usersHandlers) users(c *gin.Context) {
	if h.repo == nil {
		c.JSON(http.StatusOK, []domain.User{})
		return
	}
	c.JSON(http.StatusOK, domain.PublicUsers(h.repo.Users()))
}

func (h *usersHandlers) user(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "valid user id is required"})
		return
	}
	current, ok := h.requestUser(c.Request, false)
	if !ok || current.ID != id {
		c.JSON(http.StatusForbidden, map[string]string{"error": "只能配置当前登录用户的凭据"})
		return
	}
	var body repo.UserCredentialUpdate
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if raw := body.CodeBuddyInternetEnvironment; raw != nil {
		environment, ok := domain.NormalizeCodeBuddyInternetEnvironment(*raw)
		if !ok {
			c.JSON(http.StatusBadRequest, map[string]string{"error": "CodeBuddy 网络环境只能是国际站（留空）、国内站（internal）或 iOA（ioa）"})
			return
		}
		body.CodeBuddyInternetEnvironment = &environment
	}
	if body.CodeBuddyInternetEnvironment == nil && !body.CodeBuddyAPIKeyClear && strings.TrimSpace(body.CodeBuddyAPIKey) != "" {
		stored, _ := h.repo.User(id)
		baseURL := stored.CodeBuddyBaseURL
		if body.CodeBuddyBaseURL != nil {
			baseURL = *body.CodeBuddyBaseURL
		}
		if strings.TrimSpace(stored.CodeBuddyAPIKey) == "" && strings.TrimSpace(baseURL) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请选择签发 CodeBuddy API Key 的站点"})
			return
		}
	}
	baseURLs := []*string{body.CodeBuddyBaseURL, body.CodexBaseURL, body.ClaudeCodeBaseURL}
	for _, cred := range body.AgentCLICredentials {
		baseURLs = append(baseURLs, cred.BaseURL)
	}
	for _, raw := range baseURLs {
		if raw != nil && !validCLIBaseURL(*raw) {
			c.JSON(http.StatusBadRequest, map[string]string{"error": errInvalidCLIBaseURL})
			return
		}
	}
	if defaults := body.AssistantDefaults; defaults != nil {
		defaults.Executor = strings.TrimSpace(defaults.Executor)
		defaults.Model = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(defaults.Model), defaults.Executor+":"))
		defaults.Effort = strings.TrimSpace(defaults.Effort)
		defaults.Approval = strings.TrimSpace(defaults.Approval)
		if defaults.Model != "" && (!assistantValidEngineModel(defaults.Model) || defaults.Model == assistantDefaultModel ||
			defaults.Executor == assistantEngineCodeBuddy && codeBuddyIsDefaultModel(defaults.Model)) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请选择具体的默认模型"})
			return
		}
		if defaults.Effort != "" {
			if defaults.Model == "" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请先选择默认模型"})
				return
			}
			user, _ := h.repo.User(id)
			if err := validateAssistantEffort(c.Request.Context(), user, defaults.Executor+":"+defaults.Model, defaults.Effort); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
		}
		// Kiro CLI has no key: it can be the personal default only where this
		// account can run it, on the platform's or one of its machines' login.
		if defaults.Executor == runtime.AgentCLIKiro {
			if key, _ := assistantEngineCredential(domain.User{ID: id}, runtime.AgentCLIKiro); key == "" {
				c.JSON(http.StatusBadRequest, gin.H{"error": repo.ErrAssistantDefaultExecutorUnavailable.Error()})
				return
			}
		}
		switch defaults.Approval {
		case "", AssistantApprovalConfirm, AssistantApprovalAssisted, AssistantApprovalAuto:
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "请选择有效的操作确认方式"})
			return
		}
	}
	saved, err := h.repo.UpdateUserCredentials(id, body)
	if err != nil {
		if errors.Is(err, repo.ErrAssistantDefaultExecutorUnavailable) ||
			errors.Is(err, domain.ErrInvalidClaudeCodeAuthMode) ||
			errors.Is(err, domain.ErrInvalidClaudeCodeBearerCredential) ||
			errors.Is(err, domain.ErrClaudeCodeCredentialRequired) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		respond(c, err)
		return
	}
	c.JSON(http.StatusOK, domain.PublicUser(saved))
}

const errInvalidCLIBaseURL = "Base URL 必须为 HTTP(S) 服务地址，不能包含账号密码、查询参数或片段"

// validCLIBaseURL accepts an empty value (the CLI's official endpoint) or a
// plain HTTP(S) service address.
func validCLIBaseURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && len(raw) <= 2048
}

func (h *usersHandlers) platformAdmins(c *gin.Context) {
	if !h.isPlatformAdmin(c.Request) {
		c.JSON(http.StatusForbidden, map[string]string{"error": "只有平台管理员可以管理该名单"})
		return
	}
	if h.repo == nil {
		c.JSON(http.StatusOK, []repo.PlatformAdminRecord{})
		return
	}
	if c.Request.Method == http.MethodGet {
		c.JSON(http.StatusOK, h.repo.ListPlatformAdmins())
		return
	}
	var req struct {
		LoginName string `json:"loginName"`
		Role      string `json:"role"`
	}
	if !decode(c, &req) {
		return
	}
	login := strings.TrimSpace(req.LoginName)
	if login == "" {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "loginName is required"})
		return
	}
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if role == "" || role == "none" || role == "revoke" {
		if err := h.repo.RevokePlatformAdmin(login); err != nil {
			respond(c, err)
			return
		}
		c.JSON(http.StatusOK, h.repo.ListPlatformAdmins())
		return
	}
	if role != domain.PlatformRoleAdmin {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "role 只支持 admin 或空（撤销）"})
		return
	}
	if _, err := h.repo.GrantPlatformAdmin(login); err != nil {
		respond(c, err)
		return
	}
	c.JSON(http.StatusOK, h.repo.ListPlatformAdmins())
}
