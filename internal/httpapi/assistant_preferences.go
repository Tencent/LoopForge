package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// preferences handles GET/PUT /api/assistant/preferences: the signed-in
// user's Main Bot settings.
func (h *assistantHandlers) preferences(c *gin.Context) {
	lang := locale.Request(c.Request)
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 {
		c.JSON(401, gin.H{"error": lang.Text("请先登录", "Sign in first.")})
		return
	}
	if c.Request.Method == "GET" {
		c.JSON(200, h.repo.AssistantPreferences(user.ID).Sanitized())
		return
	}
	var request struct {
		domain.AssistantPreferences
		WorkspaceDriver *string   `json:"workspaceDriver"`
		Skills          *[]string `json:"skills"`
		MemoryEnabled   *bool     `json:"memoryEnabled"`
		Memory          *string   `json:"memory"`
		MemoryUpdatedAt *string   `json:"memoryUpdatedAt"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(400, gin.H{"error": lang.Text("设置格式不正确", "Invalid settings format.")})
		return
	}
	body := request.AssistantPreferences
	if utf8.RuneCountInString(body.Instructions) > domain.AssistantPreferencesInstructionsMax {
		c.JSON(400, gin.H{"error": fmt.Sprintf(lang.Text("自定义规则最多 %d 字", "Custom instructions cannot exceed %d characters."), domain.AssistantPreferencesInstructionsMax)})
		return
	}
	existing := h.repo.AssistantPreferences(user.ID)
	body.WorkspaceDriver = existing.WorkspaceDriver
	if request.WorkspaceDriver != nil {
		body.WorkspaceDriver = strings.TrimSpace(*request.WorkspaceDriver)
		if !domain.ValidAssistantWorkspaceDriver(body.WorkspaceDriver) {
			c.JSON(400, gin.H{"error": lang.Text("对话工作区倾向只能是 docker、native 或留空", "Workspace preference must be docker, native, or empty.")})
			return
		}
	}
	// Clients that predate a field leave it out; keep what was saved.
	body.Skills, body.MemoryEnabled, body.Memory = existing.Skills, existing.MemoryEnabled, existing.Memory
	if request.MemoryEnabled != nil {
		body.MemoryEnabled = *request.MemoryEnabled
	}
	if request.Memory != nil {
		body.Memory = strings.TrimSpace(*request.Memory)
		if utf8.RuneCountInString(body.Memory) > domain.AssistantPreferencesMemoryMax {
			c.JSON(400, gin.H{"error": fmt.Sprintf(lang.Text("记忆最多 %d 字", "Memory cannot exceed %d characters."), domain.AssistantPreferencesMemoryMax)})
			return
		}
	}
	if request.Skills != nil {
		skills, err := h.assistantBindableSkills(c, user.ID, *request.Skills, lang)
		if err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		body.Skills = skills
	}
	normalized, err := normalizeAndValidateAssistantPreferences(body, existing, lang)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	keep := repo.AssistantPreferencesKeep{Skills: request.Skills == nil, MemoryEnabled: request.MemoryEnabled == nil, Memory: request.Memory == nil}
	if request.Memory != nil && request.MemoryUpdatedAt != nil {
		// The page sends the memory version it showed; the save then keeps a
		// memory Main Bot wrote after that version.
		seen, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(*request.MemoryUpdatedAt))
		if err != nil {
			c.JSON(400, gin.H{"error": lang.Text("设置格式不正确", "Invalid settings format.")})
			return
		}
		keep.MemoryUpdatedAt = seen
	}
	saved, err := h.repo.SaveAssistantPreferences(user.ID, normalized, keep)
	if err != nil {
		c.JSON(500, gin.H{"error": lang.Text("保存设置失败，请重试", "Could not save settings. Try again.")})
		return
	}
	c.JSON(200, saved.Sanitized())
}

// assistantBindableSkill is one entry of the settings page's skill picker.
type assistantBindableSkill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	ProjectID   string `json:"projectId,omitempty"`
	ProjectName string `json:"projectName,omitempty"`
	Shared      bool   `json:"shared"`
}

// skillBindable reports whether the user may bind skill to Main Bot: shared
// skills, and skills of projects whose conversations the user can open,
// since a project skill only loads in that project's conversations. The
// settings picker (bindableSkills) and binding validation share this rule,
// so every listed skill can be bound and every bound skill can load.
func (h *assistantHandlers) skillBindable(c *gin.Context, skill domain.SkillDefinition, userID int64) bool {
	if skill.Shared {
		return true
	}
	return skill.ProjectID != "" && h.workbenchProjectAllowed(c, skill.ProjectID, userID)
}

// bindableSkills handles GET /api/assistant/preferences/skills: the skills
// the signed-in user can bind to Main Bot.
func (h *assistantHandlers) bindableSkills(c *gin.Context) {
	lang := locale.Request(c.Request)
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 {
		c.JSON(401, gin.H{"error": lang.Text("请先登录", "Sign in first.")})
		return
	}
	projectNames := map[string]string{}
	for _, p := range h.repo.Projects() {
		projectNames[p.ID] = p.Name
	}
	out := []assistantBindableSkill{}
	for _, skill := range h.repo.Skills() {
		if !h.skillBindable(c, skill, user.ID) {
			continue
		}
		out = append(out, assistantBindableSkill{ID: skill.ID, Name: skill.Name, Description: skill.Description, ProjectID: skill.ProjectID, ProjectName: projectNames[skill.ProjectID], Shared: skill.Shared})
	}
	c.JSON(200, out)
}

// assistantBindableSkills dedupes the skills to bind to Main Bot and keeps
// them to ones skillBindable allows.
func (h *assistantHandlers) assistantBindableSkills(c *gin.Context, userID int64, ids []string, lang locale.Language) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		skill, ok := h.repo.Skill(id)
		if !ok || !h.skillBindable(c, skill, userID) {
			return nil, fmt.Errorf(lang.Text("技能 %s 不存在或你没有权限使用", "Skill %s does not exist or you cannot use it."), id)
		}
		out = append(out, id)
	}
	if len(out) > domain.AssistantPreferencesSkillsMax {
		return nil, fmt.Errorf(lang.Text("最多绑定 %d 个技能", "You can bind up to %d skills."), domain.AssistantPreferencesSkillsMax)
	}
	return out, nil
}

// probeApprovalReviewModels backs 「获取可用模型」 in the "帮我批准审查模型 →
// 自定义 API 和模型" settings panel. Unsaved form fields override stored ones
// so the user can fetch models before saving; nothing is persisted.
func (h *assistantHandlers) probeApprovalReviewModels(c *gin.Context) {
	lang := locale.Request(c.Request)
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 {
		c.JSON(http.StatusUnauthorized, cliModelProbeResult{Error: lang.Text("请先登录", "Sign in first.")})
		return
	}
	var req struct {
		Protocol    string  `json:"protocol"`
		BaseURL     *string `json:"baseUrl"`
		APIKey      string  `json:"apiKey"`
		APIKeyClear bool    `json:"apiKeyClear"`
	}
	if !decode(c, &req) {
		return
	}
	protocol := strings.TrimSpace(req.Protocol)
	switch protocol {
	case runtime.AgentCLIProtocolChat, runtime.AgentCLIProtocolResponses, runtime.AgentCLIProtocolMessages, runtime.AgentCLIProtocolGemini:
	default:
		c.JSON(http.StatusOK, cliModelProbeResult{Error: lang.Text("请选择支持的接口协议（Chat Completions / Responses / Messages / Gemini）", "Select a supported API protocol (Chat Completions, Responses, Messages, or Gemini).")})
		return
	}
	var existingAPI *domain.ApprovalReviewAPIConfig
	if h.repo != nil {
		existingAPI = h.repo.AssistantPreferences(user.ID).ApprovalReviewAPI
	}
	baseURL := ""
	if existingAPI != nil {
		baseURL = strings.TrimSpace(existingAPI.BaseURL)
	}
	if req.BaseURL != nil {
		baseURL = strings.TrimSpace(*req.BaseURL)
	}
	if baseURL != "" {
		if err := validateApprovalReviewBaseURL(baseURL, lang); err != nil {
			c.JSON(http.StatusOK, cliModelProbeResult{Error: err.Error()})
			return
		}
	}
	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey == "" && !req.APIKeyClear && existingAPI != nil && strings.TrimSpace(existingAPI.APIKey) != "" {
		if approvalReviewSameOrigin(existingAPI.Protocol, existingAPI.BaseURL, protocol, baseURL) {
			apiKey = strings.TrimSpace(existingAPI.APIKey)
		} else {
			c.JSON(http.StatusOK, cliModelProbeResult{Error: lang.Text("API 地址已跨源变更，请重新填写自定义审查 API Key", "API origin changed. Re-enter the custom review API key.")})
			return
		}
	}
	if apiKey == "" {
		c.JSON(http.StatusOK, cliModelProbeResult{Error: lang.Text("请先填写自定义审查 API Key", "Enter the custom review API key first.")})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	models, err := discoverApprovalReviewAPIModels(ctx, protocol, apiKey, baseURL)
	if err != nil {
		c.JSON(http.StatusOK, cliModelProbeResult{Error: lang.Text("获取模型列表失败：", "Could not load models: ") + err.Error()})
		return
	}
	if len(models) == 0 {
		c.JSON(http.StatusOK, cliModelProbeResult{Error: lang.Text("服务没有返回可用模型，可以手动填写模型 ID", "The provider returned no models. You can enter a model ID manually.")})
		return
	}
	c.JSON(http.StatusOK, cliModelProbeResult{Models: cliModelsOf(models), Source: "remote"})
}

// approvalReviewEffectiveOrigin returns the canonical scheme://host:port that a
// custom review API config connects to (mapping empty BaseURL to the protocol's
// official endpoint). It is used to prevent reusing a stored key across origins.
func approvalReviewEffectiveOrigin(protocol, rawBaseURL string) string {
	baseURL := strings.TrimSpace(rawBaseURL)
	if baseURL == "" {
		switch strings.TrimSpace(protocol) {
		case runtime.AgentCLIProtocolMessages:
			baseURL = assistantAnthropicAPIBase
		case runtime.AgentCLIProtocolChat, runtime.AgentCLIProtocolResponses:
			baseURL = "https://api.openai.com/v1"
		case runtime.AgentCLIProtocolGemini:
			baseURL = "https://generativelanguage.googleapis.com"
		default:
			return ""
		}
	}
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		if scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return fmt.Sprintf("%s://%s:%s", scheme, host, port)
}

func approvalReviewSameOrigin(protoA, baseA, protoB, baseB string) bool {
	originA := approvalReviewEffectiveOrigin(protoA, baseA)
	originB := approvalReviewEffectiveOrigin(protoB, baseB)
	return originA != "" && originA == originB
}

func normalizeAndValidateAssistantPreferences(body, existing domain.AssistantPreferences, languages ...locale.Language) (domain.AssistantPreferences, error) {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	out := body
	rawMode := strings.TrimSpace(body.ApprovalReviewMode)
	modeExplicit := rawMode != ""
	mode := rawMode
	if mode == "" {
		switch {
		case body.ApprovalReviewAPI != nil && (strings.TrimSpace(body.ApprovalReviewAPI.Model) != "" || strings.TrimSpace(body.ApprovalReviewAPI.APIKey) != "" || strings.TrimSpace(body.ApprovalReviewAPI.BaseURL) != ""):
			mode = domain.ApprovalReviewModeAPI
		case strings.TrimSpace(body.ApprovalReviewModel) != "":
			mode = domain.ApprovalReviewModeCLI
		default:
			// Legacy clients omit the approvalReview* fields when saving other
			// settings; preserve the existing review mode instead of resetting.
			mode = existing.EffectiveApprovalReviewMode()
		}
	}
	switch mode {
	case domain.ApprovalReviewModeFollow, domain.ApprovalReviewModeCLI, domain.ApprovalReviewModeAPI:
	default:
		return out, fmt.Errorf("%s", lang.Text("审查模式不受支持", "Unsupported review mode."))
	}
	out.ApprovalReviewMode = mode

	if strings.TrimSpace(body.ApprovalReviewModel) != "" {
		reviewModel, err := validateApprovalReviewModel(body.ApprovalReviewModel, lang)
		if err != nil {
			return out, err
		}
		out.ApprovalReviewModel = reviewModel
	} else if modeExplicit && mode == domain.ApprovalReviewModeCLI {
		return out, fmt.Errorf("%s", lang.Text("请选择或填写自定义审查模型 ID", "Select or enter a custom review model ID."))
	} else {
		out.ApprovalReviewModel = existing.ApprovalReviewModel
	}

	originChangedWithoutKey := false
	if body.ApprovalReviewAPI != nil {
		cfg := domain.ApprovalReviewAPIConfig{
			Protocol: strings.TrimSpace(body.ApprovalReviewAPI.Protocol),
			BaseURL:  strings.TrimSpace(body.ApprovalReviewAPI.BaseURL),
			Model:    strings.TrimSpace(body.ApprovalReviewAPI.Model),
		}
		switch {
		case body.ApprovalReviewAPI.APIKeyClear:
			cfg.APIKey = ""
		case strings.TrimSpace(body.ApprovalReviewAPI.APIKey) != "":
			cfg.APIKey = strings.TrimSpace(body.ApprovalReviewAPI.APIKey)
		case existing.ApprovalReviewAPI != nil && strings.TrimSpace(existing.ApprovalReviewAPI.APIKey) != "":
			if approvalReviewSameOrigin(existing.ApprovalReviewAPI.Protocol, existing.ApprovalReviewAPI.BaseURL, cfg.Protocol, cfg.BaseURL) {
				cfg.APIKey = strings.TrimSpace(existing.ApprovalReviewAPI.APIKey)
			} else {
				originChangedWithoutKey = true
			}
		}
		if cfg.Protocol == "" && cfg.BaseURL == "" && cfg.Model == "" && cfg.APIKey == "" {
			out.ApprovalReviewAPI = nil
		} else {
			out.ApprovalReviewAPI = &cfg
		}
	} else {
		out.ApprovalReviewAPI = existing.ApprovalReviewAPI
	}

	if mode == domain.ApprovalReviewModeAPI {
		if err := validateApprovalReviewAPIShape(out.ApprovalReviewAPI, lang); err != nil {
			return out, err
		}
		if originChangedWithoutKey {
			return out, fmt.Errorf("%s", lang.Text("API 地址已跨源变更，请重新填写自定义审查 API Key", "API origin changed. Re-enter the custom review API key."))
		}
		if err := validateApprovalReviewAPIKey(out.ApprovalReviewAPI, lang); err != nil {
			return out, err
		}
	} else if out.ApprovalReviewAPI != nil && out.ApprovalReviewAPI.BaseURL != "" {
		if err := validateApprovalReviewBaseURL(out.ApprovalReviewAPI.BaseURL, lang); err != nil {
			return out, err
		}
	}
	return out, nil
}

func validateApprovalReviewAPIShape(cfg *domain.ApprovalReviewAPIConfig, languages ...locale.Language) error {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	if cfg == nil {
		return fmt.Errorf("%s", lang.Text("请填写自定义审查 API 配置", "Enter the custom review API settings."))
	}
	switch cfg.Protocol {
	case runtime.AgentCLIProtocolChat, runtime.AgentCLIProtocolResponses, runtime.AgentCLIProtocolMessages, runtime.AgentCLIProtocolGemini:
	default:
		return fmt.Errorf("%s", lang.Text("请选择支持的接口协议（Chat Completions / Responses / Messages / Gemini）", "Select a supported API protocol (Chat Completions, Responses, Messages, or Gemini)."))
	}
	if cfg.BaseURL != "" {
		if err := validateApprovalReviewBaseURL(cfg.BaseURL, lang); err != nil {
			return err
		}
	}
	if cfg.Model == "" {
		return fmt.Errorf("%s", lang.Text("请填写自定义审查模型 ID", "Enter the custom review model ID."))
	}
	if len(cfg.Model) > 160 || !assistantValidEngineModel(cfg.Model) {
		return fmt.Errorf("%s", lang.Text("自定义审查模型 ID 格式不正确", "Invalid custom review model ID."))
	}
	return nil
}

func validateApprovalReviewAPIKey(cfg *domain.ApprovalReviewAPIConfig, languages ...locale.Language) error {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	if cfg == nil || cfg.APIKey == "" {
		return fmt.Errorf("%s", lang.Text("请填写自定义审查 API Key", "Enter the custom review API key."))
	}
	if len(cfg.APIKey) > 512 || strings.ContainsAny(cfg.APIKey, "\r\n") {
		return fmt.Errorf("%s", lang.Text("自定义审查 API Key 格式不正确", "Invalid custom review API key format."))
	}
	return nil
}

func validateApprovalReviewBaseURL(raw string, languages ...locale.Language) error {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	if len(raw) > 512 || strings.ContainsAny(raw, " \t\r\n") {
		return fmt.Errorf("%s", lang.Text("Base URL 格式不正确", "Invalid Base URL format."))
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return fmt.Errorf("%s", lang.Text("Base URL 必须以 https:// 开头", "Base URL must start with https://."))
	}
	if u.Scheme == "http" && len(approvalAllowedEgressPrefixes()) == 0 {
		return fmt.Errorf(lang.Text("自定义审查 Base URL 仅支持 https://（如需通过 http:// 访问内网网关，请配置 %s）", "Custom review Base URL requires https:// (to allow an internal http:// gateway, configure %s)."), approvalEgressAllowCIDRsEnv)
	}
	return nil
}

func validateApprovalReviewModel(raw string, languages ...locale.Language) (string, error) {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if rest, ok := strings.CutPrefix(value, assistantEngineCodeBuddy+":"); ok {
		value = strings.TrimSpace(rest)
		if value == "" {
			return "", fmt.Errorf("%s", lang.Text("审查模型 ID 不能为空", "Review model ID cannot be empty."))
		}
	}
	if len(value) > 160 {
		return "", fmt.Errorf("%s", lang.Text("审查模型 ID 过长", "Review model ID is too long."))
	}
	if strings.Contains(value, ":") && !assistantModelHasEnginePrefix(value) {
		return "", fmt.Errorf("%s", lang.Text("审查模型 CLI 前缀不受支持，请从已配置模型选择或使用 <CLI>:<模型ID> 格式", "Unsupported CLI prefix for review model. Choose a configured model or use <CLI>:<model-id>."))
	}
	_, modelID := assistantModelEngine(value)
	if !assistantValidEngineModel(modelID) {
		return "", fmt.Errorf("%s", lang.Text("审查模型 ID 格式不正确", "Invalid review model ID."))
	}
	return value, nil
}
