package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

// previewHostHandlers owns the platform compose preview host
// (docs/proposals/compose-preview-environments.md §9): platform
// administrators pick a runner started with --preview-host on the 执行机器
// page, and that runner fetches the shared secret over its own session. The
// secret is returned by no other endpoint and never logged.
//
//	g.GET("/api/preview-host", h.get)
//	g.PUT("/api/runners/:id/preview-host", h.set)
//	g.DELETE("/api/runners/:id/preview-host", h.clear)
//	g.POST("/api/runners/:id/preview-host/rotate-secret", h.rotate)
//	g.GET("/runners/self/preview-config", h.selfConfig)   (runner session)
type previewHostHandlers struct {
	*deps
	runners *runnersHandlers // runner session authentication
}

type previewHostView struct {
	// Source is env (AGENTFLOW_COMPOSE_PREVIEW_*, the page cannot change it),
	// settings (chosen on the 执行机器 page) or empty (not configured).
	Source           string         `json:"source"`
	Enabled          bool           `json:"enabled"`
	Problem          string         `json:"problem,omitempty"`
	RunnerID         string         `json:"runnerId,omitempty"`
	Runner           *domain.Runner `json:"runner,omitempty"`
	BaseURL          string         `json:"baseUrl,omitempty"`
	SecretSet        bool           `json:"secretSet"`
	Version          int64          `json:"version"`
	UpdatedAt        *time.Time     `json:"updatedAt,omitempty"`
	CanManage        bool           `json:"canManage"`
	MinRunnerVersion string         `json:"minRunnerVersion"`
	LiveEnvironments int            `json:"liveEnvironments,omitempty"`
}

func (h *previewHostHandlers) view(c *gin.Context) previewHostView {
	cfg := h.engine.ComposePreview()
	problem := cfg.Problem()
	admin := !authRequired() || h.isPlatformAdmin(c.Request)
	v := previewHostView{
		Source: cfg.Source, Enabled: problem == "", Problem: problem, RunnerID: cfg.RunnerID, BaseURL: cfg.BaseURL,
		SecretSet: len(cfg.Secret) > 0, Version: cfg.Version, MinRunnerVersion: domain.RunnerVersionComposePreview,
		CanManage: cfg.Source != engine.ComposePreviewSourceEnv && admin,
	}
	if cfg.Source == engine.ComposePreviewSourceSettings {
		if host, ok := h.repo.ComposePreviewHost(); ok {
			v.UpdatedAt = &host.UpdatedAt
		}
	}
	if runner, ok := h.repo.Runner(cfg.RunnerID); ok && cfg.RunnerID != "" {
		public := previewHostPublicRunner(domain.PublicRunner(runner), admin)
		v.Runner = &public
	}
	return v
}

// previewHostPublicRunner drops the edge error text, which can carry host
// details, for callers other than platform administrators.
func previewHostPublicRunner(r domain.Runner, admin bool) domain.Runner {
	if r.PreviewHost != nil && !admin {
		report := *r.PreviewHost
		report.Error = ""
		r.PreviewHost = &report
	}
	return r
}

// composePreviewTicketConfig picks the secret a ticket is signed with. While
// the preview host still verifies with an older configuration than the
// current one (just set or rotated, synced on its next heartbeat), a
// rotation's previous secret is used within its grace window, so previews
// keep opening; without one the ticket is refused with a reason.
func composePreviewTicketConfig(store *repo.Store, cfg engine.ComposePreviewConfig) (engine.ComposePreviewConfig, string) {
	if cfg.Source != engine.ComposePreviewSourceSettings || cfg.RunnerID == "" {
		return cfg, ""
	}
	runner, ok := store.Runner(cfg.RunnerID)
	if !ok || runner.PreviewHost == nil || runner.PreviewHost.SecretSource == domain.PreviewSecretExplicit || runner.PreviewHost.ConfigVersion == cfg.Version {
		return cfg, ""
	}
	if len(cfg.PreviousSecret) > 0 {
		cfg.Secret = cfg.PreviousSecret
		return cfg, ""
	}
	return cfg, "预览主机正在同步新密钥，请约 1 分钟后再试"
}

// get returns the preview host without its secret.
func (h *previewHostHandlers) get(c *gin.Context) {
	if authRequired() {
		if _, ok := h.requestUser(c.Request, true); !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
			return
		}
	}
	c.JSON(http.StatusOK, h.view(c))
}

// manageable gates the write endpoints: platform administrators, and only
// while AGENTFLOW_COMPOSE_PREVIEW_* does not override the page.
func (h *previewHostHandlers) manageable(c *gin.Context) bool {
	if !h.requirePlatformAdmin(c) {
		return false
	}
	if h.engine.ComposePreview().Source == engine.ComposePreviewSourceEnv {
		c.JSON(http.StatusConflict, gin.H{"error": "预览主机已由环境变量 AGENTFLOW_COMPOSE_PREVIEW_* 配置，页面设置不生效；请先在控制面移除这些变量并重启"})
		return false
	}
	return true
}

func (h *previewHostHandlers) actorID(c *gin.Context) int64 {
	if user, ok := h.requestUser(c.Request, true); ok && user != nil {
		return user.ID
	}
	return 0
}

func newPreviewHostSecret() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

// set makes the runner the preview host. baseUrl defaults to the current
// template of the same runner, else the sslip.io template built from the
// host IP and edge port the runner reported. Choosing a different runner
// creates a new secret.
func (h *previewHostHandlers) set(c *gin.Context) {
	if !h.manageable(c) {
		return
	}
	var input struct {
		BaseURL string `json:"baseUrl"`
	}
	if !decodeOptional(c, &input) {
		return
	}
	runner, ok := h.repo.Runner(strings.TrimSpace(c.Param("id")))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "执行机器不存在"})
		return
	}
	if reason := runner.PreviewHostBlocker(); reason != "" {
		c.JSON(http.StatusConflict, gin.H{"error": reason})
		return
	}
	if runner.PreviewHost != nil && runner.PreviewHost.SecretSource == domain.PreviewSecretExplicit {
		c.JSON(http.StatusConflict, gin.H{"error": "这台机器配置了 LOOPFORGE_PREVIEW_SECRET，不会使用平台生成的密钥：请删除该变量并重启 runner 后再设为预览主机，或改用控制面的 AGENTFLOW_COMPOSE_PREVIEW_* 配置"})
		return
	}
	baseURL := strings.TrimSpace(input.BaseURL)
	if baseURL == "" {
		if current, ok := h.repo.ComposePreviewHost(); ok && current.RunnerID == runner.ID {
			baseURL = current.BaseURL
		} else if runner.PreviewHost != nil {
			baseURL = domain.DefaultPreviewBaseURL(runner.PreviewHost.HostIP, runner.PreviewHost.EdgePort)
		}
	}
	if baseURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "这台机器还没有上报预览主机信息（是否以 --preview-host 接入？），请填写访问地址模板，例如 http://{id}.192-0-2-10.sslip.io:8088"})
		return
	}
	secret, err := newPreviewHostSecret()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成密钥失败"})
		return
	}
	check := engine.ComposePreviewConfig{RunnerID: runner.ID, BaseURL: baseURL, Secret: []byte(secret), Source: engine.ComposePreviewSourceSettings}
	if problem := check.Problem(); problem != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": problem})
		return
	}
	if _, err := h.repo.SetComposePreviewHost(runner.ID, baseURL, secret, h.actorID(c)); err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.view(c))
}

// clear turns compose previews off. Environments already deployed stay on
// the runner until a preview host is set again and the sweep removes them.
func (h *previewHostHandlers) clear(c *gin.Context) {
	if !h.manageable(c) {
		return
	}
	runnerID := strings.TrimSpace(c.Param("id"))
	if err := h.repo.ClearComposePreviewHost(runnerID, h.actorID(c)); err != nil {
		h.writeError(c, err)
		return
	}
	v := h.view(c)
	for _, env := range h.repo.LivePreviewEnvironments() {
		if env.RunnerID == runnerID {
			v.LiveEnvironments++
		}
	}
	c.JSON(http.StatusOK, v)
}

// rotate replaces the secret; the runner picks it up on its next heartbeat.
// By default the old secret keeps working for previewenv.RotationGrace so
// previews stay open; immediate (?immediate=1 or {"immediate":true}, for a
// suspected leak) keeps nothing, so old tickets and cookies stop working as
// soon as the host has synced.
func (h *previewHostHandlers) rotate(c *gin.Context) {
	if !h.manageable(c) {
		return
	}
	var input struct {
		Immediate bool `json:"immediate"`
	}
	if !decodeOptional(c, &input) {
		return
	}
	immediate := input.Immediate || c.Query("immediate") == "1" || c.Query("immediate") == "true"
	secret, err := newPreviewHostSecret()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成密钥失败"})
		return
	}
	if _, err := h.repo.RotateComposePreviewSecret(strings.TrimSpace(c.Param("id")), secret, h.actorID(c), immediate); err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.view(c))
}

func (h *previewHostHandlers) writeError(c *gin.Context, err error) {
	if errors.Is(err, repo.ErrPreviewHostChanged) {
		c.JSON(http.StatusConflict, gin.H{"error": "这台机器不是当前预览主机，或预览主机刚被修改，请刷新后重试"})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}

// selfConfig gives the calling runner its preview configuration, including
// the secret, only while it is the preview host.
func (h *previewHostHandlers) selfConfig(c *gin.Context) {
	runner, ok := h.runners.runnerSessionAuth(c)
	if !ok {
		return
	}
	c.Header("Cache-Control", "no-store")
	cfg := h.engine.ComposePreview()
	if previewConfigVersion(cfg, runner.ID) == 0 {
		c.JSON(http.StatusOK, gin.H{"previewHost": false, "version": 0})
		return
	}
	// grace tells the runner whether cookies of the replaced secret may stay
	// valid (a graceful rotation) or must stop at once (immediate rotation).
	c.JSON(http.StatusOK, gin.H{"previewHost": true, "version": cfg.Version, "secret": string(cfg.Secret), "baseUrl": cfg.BaseURL, "grace": len(cfg.PreviousSecret) > 0})
}

// previewConfigVersion is what a heartbeat tells runnerID: the version of
// its preview configuration, or 0 when it is not the preview host.
func previewConfigVersion(cfg engine.ComposePreviewConfig, runnerID string) int64 {
	if runnerID == "" || cfg.RunnerID != runnerID || len(cfg.Secret) == 0 {
		return 0
	}
	return cfg.Version
}
