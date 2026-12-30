package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"agentflow/internal/apperr"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/gitwork"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
)

type catalogHandlers struct {
	*deps
	notifications *notificationHandlers
}

// canManageProjectRepositories mirrors project settings: only the project
// owner or a platform administrator may change its repositories.
func (h *catalogHandlers) canManageProjectRepositories(c *gin.Context, projectID string) bool {
	if !authRequired() {
		return true
	}
	user, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录"})
		return false
	}
	if h.isPlatformAdmin(c.Request) {
		return true
	}
	if project, ok := h.repo.Project(projectID); ok && project.OwnerID == user.ID {
		return true
	}
	c.JSON(403, gin.H{"error": "只有项目 Owner 或平台管理员可以管理项目仓库"})
	return false
}

func (h *catalogHandlers) repositories(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		repos := h.repo.Repositories()
		if allowedProjects, restricted := h.visibleProjectIDSet(c.Request); restricted {
			visible := make([]domain.Repository, 0, len(repos))
			for _, r := range repos {
				if r.ProjectID == "" || allowedProjects[r.ProjectID] {
					visible = append(visible, r)
				}
			}
			repos = visible
		}
		c.JSON(200, domain.PublicRepositories(repos))
		return
	}
	if c.Request.Method == http.MethodDelete {
		id := strings.TrimSpace(c.Query("id"))
		if id == "" {
			c.JSON(400, map[string]string{"error": "id is required"})
			return
		}
		if existing, ok := h.repo.Repository(id); ok && !h.canManageProjectRepositories(c, existing.ProjectID) {
			return
		}
		if err := h.repo.DeleteRepository(id); err != nil {
			respond(c, err)
			return
		}
		// 清除引用了该仓库的项目默认仓库设置
		for _, p := range h.repo.Projects() {
			if p.DefaultRepositoryID == id {
				p.DefaultRepositoryID = ""
				_ = h.repo.PutProject(p)
			}
		}
		c.JSON(200, map[string]string{"status": "deleted"})
		return
	}
	if c.Request.Method != http.MethodPost && c.Request.Method != http.MethodPut {
		return
	}
	var body struct {
		domain.Repository
		RepoURL            string  `json:"repoUrl"`
		URL                string  `json:"url"`
		PreferredSandboxID *string `json:"preferredSandboxId"`
	}
	if !decode(c, &body) {
		return
	}
	v := body.Repository
	if v.ID == "" {
		v.ID = fmt.Sprintf("repo-%d", time.Now().UnixNano())
	}
	v.ID = strings.TrimSpace(v.ID)
	v.ProjectID = strings.TrimSpace(v.ProjectID)
	v.Name = strings.TrimSpace(v.Name)
	v.GongfengProjectID = strings.TrimSpace(v.GongfengProjectID)
	v.DefaultBranch = strings.TrimSpace(v.DefaultBranch)
	v.WebURL = strings.TrimSpace(v.WebURL)
	v.CloneURL = strings.TrimSpace(v.CloneURL)
	v.IntegrateBranch = domain.NormalizeIntegrateBranch(v.IntegrateBranch)
	existing, exists := h.repo.Repository(v.ID)
	if exists && !h.canManageProjectRepositories(c, existing.ProjectID) {
		return
	}
	if !h.canManageProjectRepositories(c, v.ProjectID) {
		return
	}
	if body.PreferredSandboxID != nil {
		v.PreferredSandboxID = strings.TrimSpace(*body.PreferredSandboxID)
	} else if exists {
		v.PreferredSandboxID = existing.PreferredSandboxID
	} else {
		v.PreferredSandboxID = ""
	}
	if v.WorkBranchNaming != nil {
		naming, err := repo.NormalizeRepositoryWorkBranchNaming(*v.WorkBranchNaming)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		v.WorkBranchNaming = &naming
	} else if exists {
		v.WorkBranchNaming = existing.WorkBranchNaming
	}
	// localPath copies a directory from the executing host into the task
	// workspace, so only platform administrators may set it.
	if authRequired() && !h.isPlatformAdmin(c.Request) {
		v.LocalPath = ""
		if existing, ok := h.repo.Repository(v.ID); ok {
			v.LocalPath = existing.LocalPath
		}
	}
	primary := strings.TrimSpace(body.RepoURL)
	if primary == "" {
		primary = strings.TrimSpace(body.URL)
	}
	sshReference := primary
	if sshReference == "" {
		sshReference = v.CloneURL
	}
	// An explicitly supplied SSH clone address keeps SSH transport.
	githubShorthand := primary != "" && strings.HasPrefix(strings.TrimPrefix(primary, "git clone "), "github:")
	if v.Provider == domain.RepositoryProviderSSH || (gitwork.IsSSHReference(sshReference) && !githubShorthand) {
		remote, err := gitwork.ParseSSHRemote(sshReference)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		// Repository definitions can be saved before SSH is configured. Actual
		// Git operations validate the user's key and the pinned host keys.
		if body.RepoURL != "" && body.URL != "" {
			if other, err := gitwork.ParseSSHRemote(body.URL); err != nil || other.URL != remote.URL {
				c.JSON(http.StatusBadRequest, gin.H{"error": "repoUrl 与 url 指向不同仓库"})
				return
			}
		}
		if !validCLIBaseURL(v.WebURL) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "仓库网页地址必须是无凭据的 HTTP(S) 地址"})
			return
		}
		v.Provider, v.CloneURL, v.GongfengProjectID = domain.RepositoryProviderSSH, remote.URL, ""
		if v.Name == "" {
			v.Name = strings.TrimSuffix(remote.Path[strings.LastIndex(remote.Path, "/")+1:], ".git")
		}
		if v.DefaultBranch == "" {
			v.DefaultBranch = "main"
		}
		h.saveRepository(c, v)
		return
	}
	// One pasted repository reference (web / SSH / clone / git clone)
	// A generic web Git URL uses Git transport without a hosting adapter.
	reference, cloneCommand := strings.CutPrefix(sshReference, "git clone ")
	reference = strings.ToLower(strings.TrimSpace(reference))
	plainHTTP := strings.HasPrefix(reference, "http://")
	_, knownHost := domain.ParseRepositoryURL(sshReference)
	if v.Provider == domain.RepositoryProviderHTTPS || v.Provider == domain.RepositoryProviderHTTP ||
		plainHTTP && cloneCommand || !knownHost && (plainHTTP || strings.HasPrefix(reference, "https://")) {
		remote, name, err := gitwork.GitHTTPRepositoryURL(sshReference)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		for _, candidate := range []string{body.RepoURL, body.URL, v.CloneURL} {
			if candidate == "" {
				continue
			}
			other, _, err := gitwork.GitHTTPRepositoryURL(candidate)
			if err != nil || other != remote {
				c.JSON(http.StatusBadRequest, gin.H{"error": "仓库地址与 cloneUrl 不一致"})
				return
			}
		}
		if !validCLIBaseURL(v.WebURL) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "仓库网页地址必须是不含凭据的 HTTP(S) 地址"})
			return
		}
		endpoint, _ := gitwork.GitHTTPRemoteEndpoint(remote)
		if (v.Provider == domain.RepositoryProviderHTTPS || v.Provider == domain.RepositoryProviderHTTP) && v.Provider != endpoint.Scheme {
			c.JSON(http.StatusBadRequest, gin.H{"error": "仓库地址与所选 HTTP(S) 协议不一致"})
			return
		}
		v.Provider, v.CloneURL, v.GongfengProjectID = endpoint.Scheme, remote, ""
		if v.WebURL == "" {
			v.WebURL = strings.TrimSuffix(remote, ".git")
		}
		if v.Name == "" {
			v.Name = name
		}
		if v.DefaultBranch == "" {
			v.DefaultBranch = "main"
		}
		h.saveRepository(c, v)
		return
	}
	// One pasted repository reference (web / SSH / clone / git clone)
	// is enough. Prefer repoUrl so an SSH paste keeps an SSH clone URL.
	var parsed domain.GongfengRepoInfo
	var parsedOK bool
	for _, candidate := range []string{strings.TrimSpace(body.RepoURL), strings.TrimSpace(body.URL), v.CloneURL, v.WebURL, v.GongfengProjectID} {
		if info, ok := domain.ParseRepositoryURL(candidate); ok {
			parsed, parsedOK = info, true
			break
		}
	}
	// An explicit pasted URL is authoritative. Generated identity/web/clone
	// fields must not silently redirect a correct URL to another repository.
	if primary != "" {
		info, ok := domain.ParseRepositoryURL(primary)
		if !ok {
			c.JSON(400, gin.H{"error": "请填写完整的 GitHub、HTTP(S) 或 Git SSH 仓库地址"})
			return
		}
		if body.RepoURL != "" && body.URL != "" {
			other, ok := domain.ParseRepositoryURL(body.URL)
			if !ok || other.Project != info.Project {
				c.JSON(400, gin.H{"error": "repoUrl 与 url 指向不同仓库"})
				return
			}
		}
		parsed, parsedOK = info, true
		v.GongfengProjectID = info.Project
		v.WebURL = info.WebURL
		v.CloneURL = info.CloneURL
	}
	// A link-shaped project id that fails to parse (github.com, malformed URL)
	// is rejected loudly: storing it as a project path would silently break
	// sync, branching and MR calls. Bare paths and numeric ids stay compatible.
	if v.GongfengProjectID != "" {
		if info, ok := domain.ParseRepositoryURL(v.GongfengProjectID); ok {
			v.GongfengProjectID = info.Project
		} else if info, ok := domain.ParseGongfengRepoURL(v.GongfengProjectID); ok && !strings.ContainsAny(v.GongfengProjectID, ":@") {
			// An explicit legacy project ID is different from a pasted repoUrl.
			v.GongfengProjectID = info.Project
			if !parsedOK {
				parsed, parsedOK = info, true
			}
		} else if !strings.HasPrefix(v.GongfengProjectID, "github:") && !domain.IsSafeGongfengProjectID(v.GongfengProjectID) {
			c.JSON(400, map[string]string{"error": "仓库链接无法识别：请提供有效的 GitHub 仓库地址"})
			return
		}
	}
	if parsedOK {
		if v.GongfengProjectID == "" {
			v.GongfengProjectID = parsed.Project
		}
		if v.WebURL == "" {
			v.WebURL = parsed.WebURL
		}
		if v.CloneURL == "" {
			v.CloneURL = parsed.CloneURL
		}
		if v.Name == "" {
			v.Name = parsed.Name
		}
	}
	if v.GongfengProjectID != "" {
		if v.WebURL == "" {
			v.WebURL = "https://" + domain.GongfengRepositoryHost() + "/" + v.GongfengProjectID
		}
		if v.CloneURL == "" {
			v.CloneURL = v.WebURL + ".git"
		}
		if v.Name == "" {
			v.Name = v.GongfengProjectID[strings.LastIndex(v.GongfengProjectID, "/")+1:]
		}
	}
	if v.ProjectID == "" || v.Name == "" || v.GongfengProjectID == "" {
		c.JSON(400, map[string]string{"error": "请提供 projectId 和 GitHub 仓库地址 repoUrl，名称和仓库标识会自动识别"})
		return
	}
	if strings.HasPrefix(v.GongfengProjectID, "github:") {
		v.Provider = "github"
		if v.DefaultBranch == "" {
			v.DefaultBranch = "main"
		}
	}
	if v.Provider == "" {
		v.Provider = "gongfeng"
	}
	if v.Provider != "gongfeng" && v.Provider != "github" {
		c.JSON(400, map[string]string{"error": "provider must be github or gongfeng"})
		return
	}
	if v.DefaultBranch == "" {
		v.DefaultBranch = "master"
	}
	if domain.URLHasCredentials(v.WebURL) {
		c.JSON(400, map[string]string{"error": "webUrl 不能包含账号、密码或 Token，请去掉 @ 前的部分"})
		return
	}
	if v.CloneURL != "" {
		if domain.URLHasCredentials(v.CloneURL) {
			c.JSON(400, map[string]string{"error": "cloneUrl 不能包含账号、密码或 Token，请去掉 @ 前的部分，并在个人配置中填写 Git Token"})
			return
		}
		if err := gitwork.ValidateRemoteURL(v.CloneURL, !authRequired() || h.isPlatformAdmin(c.Request)); err != nil {
			c.JSON(400, map[string]string{"error": "cloneUrl 无效：" + err.Error()})
			return
		}
	}
	h.saveRepository(c, v)
}

func (h *catalogHandlers) saveRepository(c *gin.Context, v domain.Repository) {
	if _, ok := h.repo.Project(v.ProjectID); !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "project not found"})
		return
	}
	if err := h.repo.PutRepositoryWithSandboxCheck(v); err != nil {
		respond(c, localizeSandboxSelectionError(locale.Request(c.Request), err))
		return
	}
	stored, _ := h.repo.Repository(v.ID)
	c.JSON(200, domain.PublicRepository(stored))
}

func (h *catalogHandlers) repository(c *gin.Context) {
	repository, ok := h.repo.Repository(c.Param("id"))
	if !ok {
		c.JSON(http.StatusNotFound, map[string]string{"error": "repository not found"})
		return
	}
	if !h.requireProjectReader(c, repository.ProjectID) {
		return
	}
	c.JSON(http.StatusOK, domain.PublicRepository(repository))
}

func (h *catalogHandlers) agents(c *gin.Context) {
	lang := locale.Request(c.Request)
	if c.Request.Method == http.MethodGet {
		agents := h.repo.Agents()
		if projectID := strings.TrimSpace(c.Query("projectId")); projectID != "" {
			agents = filterAgentsForProject(agents, projectID)
		}
		if lang == locale.English {
			localized := make([]domain.AgentDefinition, len(agents))
			for i, agent := range agents {
				if isBuiltInTemplateAgent(agent) {
					agent = agent.LocalizedTemplateRole(lang)
				}
				localized[i] = agent
			}
			agents = localized
		}
		c.JSON(200, agents)
		return
	}
	if c.Request.Method == http.MethodPut {
		var v domain.AgentDefinition
		if decode(c, &v) && v.ID != "" {
			v.ID, v.ProjectID = strings.TrimSpace(v.ID), strings.TrimSpace(v.ProjectID)
			if existing, ok := h.repo.Agent(v.ID); ok {
				// A role without a project is platform-wide: every project can
				// use it, so only administrators may change it, as for rules
				// and skills (assetWriteGuard).
				if strings.TrimSpace(existing.ProjectID) == "" && !h.requirePlatformAdmin(c) {
					return
				}
				if v.ProjectID == "" {
					v.ProjectID = strings.TrimSpace(existing.ProjectID)
				}
				if existing.ProjectID != "" && existing.ProjectID != v.ProjectID {
					c.JSON(http.StatusConflict, map[string]string{"error": lang.Text("角色标识已被其他项目使用", "This role ID is already used by another project.")})
					return
				}
			} else if err := domain.ValidateResourceID(v.ID); err != nil {
				c.JSON(http.StatusBadRequest, map[string]string{"error": lang.Text("角色", "Role ") + err.Error()})
				return
			}
			if v.ProjectID == "" {
				c.JSON(http.StatusBadRequest, map[string]string{"error": lang.Text("角色需要 projectId", "Role requires projectId.")})
				return
			}
			if _, ok := h.repo.Project(v.ProjectID); !ok {
				c.JSON(http.StatusNotFound, map[string]string{"error": "project not found"})
				return
			}
			if !h.requireProjectWriter(c, v.ProjectID) {
				return
			}
			if err := validateCatalogAgentExecutor(&v); err != nil {
				c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			v.ExecutionRunnerID = strings.TrimSpace(v.ExecutionRunnerID)
			if !h.validateRoleRunnerBinding(c, v) {
				return
			}
			if err := domain.ValidateVerificationGates(v.Verification); err != nil {
				c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			existing, hadExisting := h.repo.Agent(v.ID)
			if hadExisting && existing.Shared && !v.Shared {
				if h.sharedWorkflowUsesAgent(existing) {
					c.JSON(http.StatusConflict, map[string]string{"error": lang.Text("该角色仍被共享 LOOP 引用，不能取消共享", "This role is still referenced by a shared LOOP and cannot be unshared.")})
					return
				}
				if h.blockSharedScheduleUnshare(c, "agent", v.ID, lang.Text("该角色仍被共享任务引用，不能取消共享", "This role is still referenced by a shared task and cannot be unshared.")) {
					return
				}
			}
			if v.Version == 0 {
				v.Version = 1
			}
			if err := h.repo.PutAgentWithSharing(v); err != nil {
				respond(c, err)
				return
			}
			if hadExisting && existing.Prompt != v.Prompt {
				source, note := catalogEditSource(c.Request.Context())
				var uid int64
				if user, ok := h.requestUser(c.Request, true); ok {
					uid = user.ID
				}
				_, _, _ = h.repo.RecordAssetEdit(domain.EvoAssetAgent, v.ID, existing.Prompt, v.Prompt, source, note, uid)
			}
			stored, _ := h.repo.Agent(v.ID)
			c.JSON(200, stored)
		}
	}
}

// requireAgentWriter allows changes to a stored role. Project roles follow
// project write access; platform-wide roles (no project) are shared by every
// project and are limited to platform administrators.
func (h *catalogHandlers) requireAgentWriter(c *gin.Context, agent domain.AgentDefinition) bool {
	if strings.TrimSpace(agent.ProjectID) == "" {
		return h.requirePlatformAdmin(c)
	}
	return h.requireProjectWriter(c, agent.ProjectID)
}

func validateCatalogAgentExecutor(agent *domain.AgentDefinition) error {
	agent.ExecutorID = strings.TrimSpace(agent.ExecutorID)
	agent.Model = strings.TrimSpace(agent.Model)
	agent.Effort = strings.TrimSpace(agent.Effort)
	if agent.ExecutorID == "" {
		if (agent.Model == "" || agent.Model == "default") && agent.Effort == "" {
			agent.Model = ""
			return nil
		}
		// Old API callers could pin a CodeBuddy model or effort using only its ID.
		agent.ExecutorID = "codebuddy"
	}
	executor, ok := repo.BuiltInExecutor(agent.ExecutorID)
	if !ok {
		return fmt.Errorf("不支持的 CLI：%s", agent.ExecutorID)
	}
	if runtime.AgentCLIRequiresExplicitModel(executor.Kind) && (agent.Model == "" || agent.Model == "default") {
		return fmt.Errorf("%s 需要指定模型", executor.Name)
	}
	return domain.ValidateAgentEffort(agent.Effort, executor.Kind)
}

func filterAgentsForProject(agents []domain.AgentDefinition, projectID string) []domain.AgentDefinition {
	out := make([]domain.AgentDefinition, 0, len(agents))
	for _, agent := range agents {
		owner := strings.TrimSpace(agent.ProjectID)
		if owner == projectID || (owner != "" && agent.Shared) {
			out = append(out, agent)
		}
	}
	return out
}

func (h *catalogHandlers) validateWorkflowAgentScopes(workflow domain.WorkflowDefinition) error {
	return h.repo.ValidateWorkflowAgentScopes(workflow)
}

func (h *catalogHandlers) agent(c *gin.Context) {
	id := c.Param("id")
	current, ok := h.repo.Agent(id)
	if !ok {
		c.JSON(404, map[string]string{"error": "agent not found"})
		return
	}
	if c.Request.Method != http.MethodGet && c.FullPath() != "/api/agents/:id/clone" && !h.requireAgentWriter(c, current) {
		return
	}
	switch c.FullPath() {
	case "/api/agents/:id":
		if c.Request.Method == http.MethodDelete {
			v, _ := h.repo.Agent(id)
			if v.Shared {
				c.JSON(http.StatusConflict, map[string]string{"error": "共享状态的角色不能删除，请先取消共享"})
				return
			}
			if referencing := h.repo.WorkflowNamesUsingAgent(v); len(referencing) > 0 {
				c.JSON(http.StatusConflict, map[string]string{"error": fmt.Sprintf("角色仍被 %d 个流程引用（%s），请先解除引用", len(referencing), strings.Join(referencing, ", "))})
				return
			}
			if err := h.repo.DeleteAgent(id); err != nil {
				respond(c, err)
				return
			}
			c.Status(http.StatusNoContent)
			return
		}
		v, _ := h.repo.Agent(id)
		c.JSON(200, v)
	case "/api/agents/:id/revisions":
		c.JSON(200, h.repo.Revisions("agent", id))
	case "/api/agents/:id/revisions/:rev":
		revision, ok := h.repo.Revision(c.Param("rev"))
		if !ok || revision.Kind != "agent" || revision.EntityID != id {
			c.JSON(http.StatusNotFound, map[string]string{"error": "agent revision not found"})
			return
		}
		c.JSON(http.StatusOK, revision)
	case "/api/agents/:id/revisions/:rev/restore":
		revision, ok := h.repo.Revision(c.Param("rev"))
		if !ok || revision.Kind != "agent" || revision.EntityID != id {
			c.JSON(http.StatusBadRequest, map[string]string{"error": "agent revision not found"})
			return
		}
		var restored domain.AgentDefinition
		if json.Unmarshal(revision.Payload, &restored) != nil {
			c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid agent revision"})
			return
		}
		restored.ID, restored.ProjectID = current.ID, current.ProjectID
		if !h.validateRoleRunnerBinding(c, restored) {
			return
		}
		if current.Shared && !restored.Shared {
			if h.sharedWorkflowUsesAgent(current) {
				c.JSON(http.StatusConflict, map[string]string{"error": "该角色仍被共享 LOOP 引用，不能取消共享"})
				return
			}
			if h.blockSharedScheduleUnshare(c, "agent", id, "该角色仍被共享任务引用，不能取消共享") {
				return
			}
		}
		stored, err := h.repo.RestoreAgentRevision(c.Param("rev"))
		if err != nil {
			respond(c, err)
			return
		}
		c.JSON(200, stored)
	case "/api/agents/:id/clone":
		var req struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			ProjectID string `json:"projectId"`
		}
		if !decode(c, &req) {
			return
		}
		if req.ID == "" || req.Name == "" {
			c.JSON(400, map[string]string{"error": "id and name are required"})
			return
		}
		if _, exists := h.repo.Agent(req.ID); !exists {
			if err := domain.ValidateResourceID(req.ID); err != nil {
				c.JSON(http.StatusBadRequest, map[string]string{"error": "角色" + err.Error()})
				return
			}
		}
		v := current
		targetProject := strings.TrimSpace(req.ProjectID)
		if _, ok := h.repo.Project(targetProject); !ok {
			c.JSON(http.StatusNotFound, map[string]string{"error": "project not found"})
			return
		}
		if !h.requireProjectWriter(c, targetProject) {
			return
		}
		if taken, exists := h.repo.Agent(req.ID); exists && !h.requireAgentWriter(c, taken) {
			return
		}
		userID := int64(0)
		if user, ok := h.requestUser(c.Request, true); ok {
			userID = user.ID
		}
		sourceWritable := h.projectWriterAllowed(c, v.ProjectID, userID)
		if !v.Shared && !sourceWritable {
			project, ok := h.repo.Project(v.ProjectID)
			if !ok || userID <= 0 || !slices.ContainsFunc(project.Members, func(member domain.ProjectMember) bool {
				return member.UserID == userID
			}) {
				c.JSON(http.StatusForbidden, gin.H{"error": "无权复制源项目中未共享的角色"})
				return
			}
		}
		if v.Shared && sourceWritable {
			if err := h.shareAgentAssets(v); err != nil {
				respond(c, err)
				return
			}
		}
		mcpServers, err := h.cloneAgentMCPServers(v.MCPServers, targetProject, userID, func(projectID string) bool {
			_, exists := h.repo.Project(projectID)
			return exists && h.projectWriterAllowed(c, projectID, userID)
		})
		if err != nil {
			if errors.Is(err, errPersonalMCPCloneRequiresLogin) {
				c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			} else {
				respondMCPWriteError(c, err)
			}
			return
		}
		v.ID, v.Name = req.ID, req.Name
		if v.ProjectID != targetProject {
			v.ExecutionRunnerID = ""
		}
		v.ProjectID = targetProject
		v.MCPServers = mcpServers
		v.Shared = false
		v.Version = 1
		v.UpdatedAt = time.Time{}
		if err := h.repo.PutAgent(v); err != nil {
			respond(c, err)
			return
		}
		stored, _ := h.repo.Agent(v.ID)
		c.JSON(201, stored)
	default:
		c.Status(http.StatusNotFound)
	}
}

func (h *catalogHandlers) shareAgentAssets(agent domain.AgentDefinition) error {
	return h.repo.ShareAgentAssets(agent)
}

var errPersonalMCPCloneRequiresLogin = errors.New("复制包含个人 MCP 的角色前请先登录")

func (h *catalogHandlers) cloneAgentMCPServers(ids []string, projectID string, userID int64, canCopyProject func(string) bool) ([]string, error) {
	out := make([]string, 0, len(ids))
	var changes []repo.MCPServerChange
	for _, id := range ids {
		source, ok := h.repo.MCPServer(id)
		if !ok {
			continue
		}
		switch source.Scope {
		case "personal":
			if userID <= 0 {
				return nil, errPersonalMCPCloneRequiresLogin
			}
			if source.OwnerUserID == userID {
				out = append(out, source.ID)
			}
			continue
		case "project":
			if source.ProjectID == projectID {
				out = append(out, source.ID)
				continue
			}
		default:
			continue
		}
		if source.MarketID != "" {
			servers := h.repo.MCPServers()
			index := slices.IndexFunc(servers, func(existing domain.MCPServerDefinition) bool {
				return existing.Scope == "project" && existing.ProjectID == projectID && existing.MarketID == source.MarketID
			})
			if index >= 0 {
				out = append(out, servers[index].ID)
				continue
			}
		}
		if !canCopyProject(source.ProjectID) {
			// A market entry carries no project settings. Install it from
			// the catalog when the source project's copy is not readable.
			if source.MarketID != "" {
				if installed, _, err := installMarketMCP(h.repo, source.MarketID, projectID); err == nil {
					if !slices.Contains(out, installed.ID) {
						out = append(out, installed.ID)
					}
				} else if !errors.Is(err, errMCPMarketItemMissing) {
					return nil, err
				}
			}
			continue
		}
		source.ID = destinationMCPInstallID(h.repo, h.mcpInstallIDKey(), "clone-"+source.ID, "project", projectID)
		if slices.Contains(out, source.ID) {
			continue
		}
		if _, exists := h.repo.MCPServer(source.ID); !exists {
			source.ProjectID, source.OwnerUserID = projectID, 0
			changes = append(changes, repo.MCPServerChange{Definition: source})
		}
		out = append(out, source.ID)
	}
	if len(changes) > 0 {
		if _, err := h.repo.SaveMCPServers(changes...); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// normalizeGlobalRule keeps workflow bindings only while the rule is global.
// Each id must be a LOOP this project can run: its own, a shared LOOP, or a
// generic template. Turning the switch off drops the bindings.
func normalizeGlobalRule(st *repo.Store, v *domain.RuleDefinition) error {
	if v == nil {
		return nil
	}
	if !v.Global {
		v.WorkflowIDs = nil
		return nil
	}
	seen := map[string]struct{}{}
	ids := make([]string, 0, len(v.WorkflowIDs))
	for _, raw := range v.WorkflowIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		wf, ok := st.Workflow(id)
		if !ok {
			return fmt.Errorf("LOOP %q 不存在", id)
		}
		if !wf.Generic && wf.ProjectID != v.ProjectID && !wf.Shared {
			return fmt.Errorf("LOOP %q 不属于当前项目", id)
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	v.WorkflowIDs = ids
	return nil
}

func (h *catalogHandlers) rules(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		items := h.repo.Rules()
		if projectID := strings.TrimSpace(c.Query("projectId")); projectID != "" {
			items = filterOwnedByProject(items, projectID, func(item domain.RuleDefinition) string { return item.ProjectID })
		}
		c.JSON(200, items)
		return
	}
	if c.Request.Method == http.MethodDelete {
		h.deleteCatalogAsset(c, "规则", "rule not found", func(id string) (bool, bool) {
			item, ok := h.repo.Rule(id)
			return item.Shared, ok
		}, func(id string) ([]string, error) { return h.agentNamesReferencing("rule", id), nil }, "角色", h.repo.DeleteRule)
		return
	}
	if c.Request.Method == http.MethodPut {
		var v domain.RuleDefinition
		if decode(c, &v) {
			v.ID, v.ProjectID = strings.TrimSpace(v.ID), strings.TrimSpace(v.ProjectID)
			if v.ID == "" || v.Name == "" || v.ProjectID == "" {
				c.JSON(400, map[string]string{"error": "id, name and projectId are required"})
				return
			}
			if _, ok := h.repo.Project(v.ProjectID); !ok {
				c.JSON(404, map[string]string{"error": "project not found"})
				return
			}
			existing, hadExisting := h.repo.Rule(v.ID)
			if hadExisting && existing.ProjectID != "" && existing.ProjectID != v.ProjectID {
				c.JSON(409, map[string]string{"error": "rule id is already used by another project"})
				return
			} else if hadExisting && existing.Shared && !v.Shared && h.sharedAgentReferences("rule", v.ID) {
				c.JSON(409, map[string]string{"error": "该规则仍被共享角色引用，不能取消共享"})
				return
			}
			if err := normalizeGlobalRule(h.repo, &v); err != nil {
				c.JSON(400, map[string]string{"error": err.Error()})
				return
			}
			if err := h.repo.PutRule(v); err != nil {
				respond(c, err)
				return
			}
			if hadExisting && existing.Content != v.Content {
				source, note := catalogEditSource(c.Request.Context())
				var uid int64
				if user, ok := h.requestUser(c.Request, true); ok {
					uid = user.ID
				}
				_, _, _ = h.repo.RecordAssetEdit(domain.EvoAssetRule, v.ID, existing.Content, v.Content, source, note, uid)
			}
			respond(c, nil)
		}
	}
}
func (h *catalogHandlers) skills(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		items := h.repo.Skills()
		if projectID := strings.TrimSpace(c.Query("projectId")); projectID != "" {
			if c.Query("includeShared") == "true" {
				items = filterProjectCatalog(items, projectID, func(item domain.SkillDefinition) (string, bool) { return item.ProjectID, item.Shared })
			} else {
				items = filterOwnedByProject(items, projectID, func(item domain.SkillDefinition) string { return item.ProjectID })
			}
		}
		c.JSON(200, items)
		return
	}
	if c.Request.Method == http.MethodDelete {
		h.deleteCatalogAsset(c, "技能", "skill not found", func(id string) (bool, bool) {
			item, ok := h.repo.Skill(id)
			return item.Shared, ok
		}, func(id string) ([]string, error) { return h.agentNamesReferencing("skill", id), nil }, "角色", h.repo.DeleteSkill)
		return
	}
	if c.Request.Method == http.MethodPut {
		var v domain.SkillDefinition
		if decodeSkillDefinition(c, &v) {
			v.ID, v.ProjectID = strings.TrimSpace(v.ID), strings.TrimSpace(v.ProjectID)
			if v.ID == "" || v.Name == "" || v.ProjectID == "" {
				c.JSON(400, map[string]string{"error": "id, name and projectId are required"})
				return
			}
			if _, ok := h.repo.Project(v.ProjectID); !ok {
				c.JSON(404, map[string]string{"error": "project not found"})
				return
			}
			existing, ok := h.repo.Skill(v.ID)
			if ok && existing.ProjectID != "" && existing.ProjectID != v.ProjectID {
				c.JSON(409, map[string]string{"error": "skill id is already used by another project"})
				return
			} else if ok && existing.Shared && !v.Shared {
				if h.sharedAgentReferences("skill", v.ID) {
					c.JSON(http.StatusConflict, map[string]string{"error": "该技能仍被共享角色或共享任务引用，不能取消共享"})
					return
				}
				if h.blockSharedScheduleUnshare(c, "skill", v.ID, "该技能仍被共享角色或共享任务引用，不能取消共享") {
					return
				}
			}
			// Metadata updates preserve stored files and their source.
			if ok {
				// A SkillHub skill is read-only apart from sharing: its name and
				// description come from the installed version.
				if existing.Source != nil && existing.Source.Provider == "skillhub" && (v.Name != existing.Name || v.Description != existing.Description) {
					c.JSON(http.StatusConflict, gin.H{"error": "来自 SkillHub 的技能只读，名称和描述随版本更新，不能直接修改"})
					return
				}
				v.FileRefs = existing.FileRefs
				v.Files = existing.Files
				v.Content = existing.Content
				v.Source = existing.Source
				respond(c, h.repo.PutSkill(v))
				return
			}
			v.Files = nil
			v.Source = nil
			err := h.repo.CreateSkill(v)
			if errors.Is(err, repo.ErrSkillExists) {
				c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
				return
			}
			respond(c, err)
		}
	}
}

func (h *catalogHandlers) sharedAgentReferences(kind, id string) bool {
	for _, agent := range h.repo.Agents() {
		if !agent.Shared {
			continue
		}
		refs := agent.Rules
		if kind == "skill" {
			refs = agent.Skills
		}
		if slices.Contains(refs, id) {
			return true
		}
	}
	return false
}

func (h *catalogHandlers) sharedScheduleReferences(kind, id string) (bool, error) {
	items, err := h.repo.SharedScheduleTasks()
	if err != nil {
		return false, err
	}
	for _, latest := range items {
		if latest.HasAsset(kind, id) {
			return true, nil
		}
	}
	return false, nil
}

func (h *catalogHandlers) blockSharedScheduleUnshare(c *gin.Context, kind, id, conflictMessage string) bool {
	referenced, err := h.sharedScheduleReferences(kind, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return true
	}
	if referenced {
		c.JSON(http.StatusConflict, map[string]string{"error": conflictMessage})
		return true
	}
	return false
}

func catalogAssetKindLabel(kind string, lang locale.Language) string {
	switch kind {
	case "沙箱":
		return lang.Text("沙箱", "sandbox")
	case "规则":
		return lang.Text("规则", "rule")
	case "技能":
		return lang.Text("技能", "skill")
	case "角色":
		return lang.Text("角色", "role")
	case "流程":
		return lang.Text("流程", "LOOP")
	default:
		return kind
	}
}

func (h *catalogHandlers) deleteCatalogAsset(c *gin.Context, kind, notFound string, lookup func(id string) (shared bool, ok bool), refs func(id string) ([]string, error), refKind string, del func(id string) error) {
	lang := locale.Request(c.Request)
	id := strings.TrimSpace(c.Query("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "id is required"})
		return
	}
	shared, ok := lookup(id)
	if !ok {
		c.JSON(http.StatusNotFound, map[string]string{"error": notFound})
		return
	}
	if kind == "沙箱" && (strings.EqualFold(id, "local") || strings.EqualFold(id, repo.GenericDockerSandboxID)) {
		c.JSON(http.StatusConflict, map[string]string{"error": fmt.Sprintf(lang.Text("内置沙箱 %s 不能删除", "Built-in sandbox %s cannot be deleted."), id)})
		return
	}
	if shared {
		c.JSON(http.StatusConflict, map[string]string{"error": fmt.Sprintf(lang.Text("共享状态的%s不能删除，请先取消共享", "Shared %s cannot be deleted. Unshare it first."), catalogAssetKindLabel(kind, lang))})
		return
	}
	names, err := refs(id)
	if err != nil {
		respond(c, err)
		return
	}
	if len(names) > 0 {
		c.JSON(http.StatusConflict, map[string]string{"error": fmt.Sprintf(lang.Text("%s仍被 %d 个%s引用（%s），请先解除引用", "This %s is still referenced by %d %s (%s). Remove those references first."), catalogAssetKindLabel(kind, lang), len(names), catalogAssetKindLabel(refKind, lang), strings.Join(names, ", "))})
		return
	}
	if err := del(id); err != nil {
		respond(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *catalogHandlers) agentNamesReferencing(kind, id string) []string {
	var names []string
	for _, agent := range h.repo.Agents() {
		refs := agent.Rules
		if kind == "skill" {
			refs = agent.Skills
		}
		for _, ref := range refs {
			if ref == id {
				names = append(names, agent.Name)
				break
			}
		}
	}
	return names
}

func (h *catalogHandlers) executors(c *gin.Context) {
	c.JSON(200, repo.BuiltInExecutors())
}

// sandboxReferencesPayload is the impact view behind the confirmation dialog
// (Q21) and the GET /api/sandboxes/references endpoint.
type sandboxReferencesPayload struct {
	Loops        []domain.SandboxLoopReference        `json:"loops"`
	ScheduleJobs []domain.SandboxScheduleJobReference `json:"scheduleJobs"`
	Repositories []domain.SandboxRepositoryReference  `json:"repositories"`
	Total        int                                  `json:"total"`
}

func sandboxReferencesPayloadOf(refs domain.SandboxReferences) sandboxReferencesPayload {
	return sandboxReferencesPayload{
		Loops:        refs.Loops,
		ScheduleJobs: refs.ScheduleJobs,
		Repositories: refs.Repositories,
		Total:        refs.Total(),
	}
}

// sandboxReferenceItem is one flat blocker entry of the driver-switch 409.
type sandboxReferenceItem struct {
	Kind string `json:"kind"` // loop | scheduleJob
	ID   string `json:"id"`
	Name string `json:"name"`
}

// sandboxImpactFieldsChanged reports whether the incoming save touches one of
// the fields referenced consumers depend on (Q21). Name, description, sharing
// and the Docker-only switches are catalog copy, not impact fields.
func sandboxImpactFieldsChanged(existing, incoming domain.SandboxProfile) bool {
	if domain.SandboxDriverKey(existing.Driver) != domain.SandboxDriverKey(incoming.Driver) {
		return true
	}
	if existing.Toolchain != incoming.Toolchain ||
		existing.CPUMillicores != incoming.CPUMillicores ||
		existing.MemoryMiB != incoming.MemoryMiB ||
		existing.StorageMiB != incoming.StorageMiB ||
		existing.DependencyCache != incoming.DependencyCache {
		return true
	}
	if !maps.Equal(existing.Environment, incoming.Environment) {
		return true
	}
	existingRecipe, incomingRecipe := existing.Dockerfile, incoming.Dockerfile
	if (existingRecipe == nil) != (incomingRecipe == nil) {
		return true
	}
	if existingRecipe != nil {
		return existingRecipe.Content != incomingRecipe.Content || !maps.Equal(existingRecipe.Files, incomingRecipe.Files)
	}
	return false
}

func (h *catalogHandlers) sandboxReferences(c *gin.Context) {
	id := strings.TrimSpace(c.Query("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "id is required"})
		return
	}
	profile, ok := h.repo.Sandbox(id)
	if !ok {
		c.JSON(http.StatusNotFound, map[string]string{"error": "sandbox not found"})
		return
	}
	// 依赖信息仅向有权用户展示：查询复用项目写权限（D8）。
	if !h.requireProjectWriter(c, profile.ProjectID) {
		return
	}
	refs, err := h.repo.SandboxReferences(profile.ID)
	if err != nil {
		respond(c, err)
		return
	}
	c.JSON(http.StatusOK, sandboxReferencesPayloadOf(refs))
}

func (h *catalogHandlers) sandboxes(c *gin.Context) {
	lang := locale.Request(c.Request)
	if c.Request.Method == http.MethodGet {
		items := h.repo.Sandboxes()
		if projectID := strings.TrimSpace(c.Query("projectId")); projectID != "" {
			items = filterProjectCatalog(items, projectID, func(item domain.SandboxProfile) (string, bool) { return item.ProjectID, item.Shared })
		}
		c.JSON(200, items)
		return
	}
	if c.Request.Method == http.MethodDelete {
		h.deleteCatalogAsset(c, "沙箱", "sandbox not found", func(id string) (bool, bool) {
			item, ok := h.repo.Sandbox(id)
			return item.Shared, ok
		}, func(id string) ([]string, error) {
			// Q6/Q19：阻塞删除的是 LOOP 显式绑定与启用定时任务；仓库首选不阻止，
			// 删除后首选处保留失效标识。
			refs, err := h.repo.SandboxReferences(id)
			if err != nil {
				return nil, err
			}
			names := make([]string, 0, len(refs.Loops)+len(refs.ScheduleJobs))
			for _, loop := range refs.Loops {
				names = append(names, loop.Name)
			}
			for _, job := range refs.ScheduleJobs {
				names = append(names, job.Name+"（定时任务）")
			}
			return names, nil
		}, "流程", h.repo.DeleteSandbox)
		return
	}
	if c.Request.Method == http.MethodPut {
		var body struct {
			domain.SandboxProfile
			// Shadow quota fields capture the raw JSON values so an explicit 0
			// is distinguishable from an omitted field (Q16: blank means the
			// runtime default). Fractional numbers fail the int64 decode.
			CPUMillicores         *int64 `json:"cpuMillicores"`
			MemoryMiB             *int64 `json:"memoryMiB"`
			StorageMiB            *int64 `json:"storageMiB"`
			AcknowledgeReferences bool   `json:"acknowledgeReferences"`
		}
		if !decode(c, &body) {
			return
		}
		v := body.SandboxProfile
		v.ID, v.ProjectID = strings.TrimSpace(v.ID), strings.TrimSpace(v.ProjectID)
		for _, quota := range []struct {
			name   string
			value  *int64
			target *int64
		}{{"cpuMillicores", body.CPUMillicores, &v.CPUMillicores}, {"memoryMiB", body.MemoryMiB, &v.MemoryMiB}, {"storageMiB", body.StorageMiB, &v.StorageMiB}} {
			if quota.value == nil {
				continue
			}
			if *quota.value == 0 {
				c.JSON(http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("%s 不能为 0：留空表示使用运行时默认，请直接省略该字段", quota.name)})
				return
			}
			*quota.target = *quota.value
		}
		reserved, err := h.repo.IsReservedSandboxID(v.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		existing, exists := h.repo.Sandbox(v.ID)
		if reserved {
			// The built-in profile exposes a synthetic platform owner.
			if v.ProjectID == "" {
				v.ProjectID = existing.ProjectID
			}
		} else if err := h.validateEnvironmentAsset(v.ID, v.Name, v.ProjectID, "沙箱"); err != nil {
			respond(c, err)
			return
		}
		if exists && existing.ProjectID != "" && existing.ProjectID != v.ProjectID {
			c.JSON(http.StatusConflict, map[string]string{"error": lang.Text("沙箱标识已被其他项目使用", "This sandbox ID is already used by another project.")})
			return
		}
		// Reference checks and the write must share one transaction on the locked
		// sandbox row so concurrent LOOP sharing cannot interleave between the
		// reference scan and PutSandbox (AC-12 / NFR-003).
		err = h.repo.PutSandboxWithGuard(v, func(txRepo *repo.CatalogRepo, locked domain.SandboxProfile, lockedExists bool) error {
			var references domain.SandboxReferences
			if lockedExists {
				refs, refErr := txRepo.SandboxReferences(v.ID)
				if refErr != nil {
					return HTTPError{Status: http.StatusInternalServerError, Message: refErr.Error()}
				}
				references = refs
				// Q15/Q19：切换驱动前须解除全部阻塞依赖，二次确认不能绕过。
				if domain.SandboxDriverKey(locked.Driver) != domain.SandboxDriverKey(v.Driver) && references.BlockerCount() > 0 {
					blockers := make([]sandboxReferenceItem, 0, references.BlockerCount())
					for _, loop := range references.Loops {
						blockers = append(blockers, sandboxReferenceItem{Kind: "loop", ID: loop.ID, Name: loop.Name})
					}
					for _, job := range references.ScheduleJobs {
						blockers = append(blockers, sandboxReferenceItem{Kind: "scheduleJob", ID: job.ID, Name: job.Name})
					}
					return apperr.Newf(apperr.Conflict, "该沙箱仍被 %d 个 LOOP 或定时任务依赖，请先解除绑定后再切换驱动", references.BlockerCount()).
						With("code", "sandbox-driver-blocked").With("blockers", blockers)
				}
			}
			if !v.Shared && (reserved || lockedExists && locked.Shared) {
				// 内置默认沙箱沿用 dev 的取消共享保护（AC-18）。
				if reserved || sharedWorkflowUsesSandboxIn(txRepo, v.ID) {
					return apperr.New(apperr.Conflict, lang.Text("该沙箱正在被共享 LOOP 引用，请先解除引用或取消相关 LOOP 的共享。", "This sandbox is referenced by a shared LOOP. Remove the reference or unshare the related LOOP first."))
				}
				// Q6：已发布共享定时任务依赖时阻止取消共享。
				for _, job := range references.ScheduleJobs {
					if job.Kind == "shared" {
						return apperr.New(apperr.Conflict, lang.Text("该沙箱仍被共享定时任务依赖，不能取消共享", "This sandbox is still referenced by a shared scheduled task and cannot be unshared."))
					}
				}
			}
			// Q21：已引用资产修改影响字段时须先确认影响范围；确认请求按当下引用
			// 重新计算，阻塞规则不可绕过。
			if lockedExists && !body.AcknowledgeReferences && references.Total() > 0 && sandboxImpactFieldsChanged(locked, v) {
				return apperr.Newf(apperr.Conflict, "该沙箱被 %d 个资产引用，修改会影响它们；请确认影响范围后再保存", references.Total()).
					With("code", "sandbox-references-impact").With("impact", sandboxReferencesPayloadOf(references))
			}
			return nil
		})
		respond(c, err)
	}
}

func filterProjectCatalog[T any](items []T, projectID string, scope func(T) (string, bool)) []T {
	out := make([]T, 0, len(items))
	for _, item := range items {
		owner, shared := scope(item)
		if owner == projectID || shared {
			out = append(out, item)
		}
	}
	return out
}

// filterOwnedByProject keeps items owned by projectID and returns an empty
// slice when there are no matches, so list endpoints return [] instead of null.
func filterOwnedByProject[T any](items []T, projectID string, owner func(T) string) []T {
	out := make([]T, 0, len(items))
	for _, item := range items {
		if owner(item) == projectID {
			out = append(out, item)
		}
	}
	return out
}

func (h *catalogHandlers) validateEnvironmentAsset(id, name, projectID, kind string) error {
	if id == "" || strings.TrimSpace(name) == "" || projectID == "" {
		return fmt.Errorf("%s 需要 id、name 和 projectId", kind)
	}
	if _, ok := h.repo.Project(projectID); !ok {
		return fmt.Errorf("项目不存在")
	}
	return nil
}

// sandboxReferenceReader lets the shared-LOOP reference scan run either on the
// catalog store or on a transaction-scoped CatalogRepo copy holding the sandbox
// row lock.
type sandboxReferenceReader interface {
	Workflows() []domain.WorkflowDefinition
	Sandbox(string) (domain.SandboxProfile, bool)
}

func sharedWorkflowUsesSandboxIn(r sandboxReferenceReader, id string) bool {
	id = strings.TrimSpace(id)
	canonicalID := id
	if profile, ok := r.Sandbox(id); ok && strings.TrimSpace(profile.ID) != "" {
		canonicalID = strings.TrimSpace(profile.ID)
	}
	for _, workflow := range r.Workflows() {
		if !workflow.Shared || workflow.AutoSelectSandbox {
			continue
		}
		ref := strings.TrimSpace(workflow.SandboxProfileID)
		if strings.EqualFold(ref, id) || strings.EqualFold(ref, canonicalID) {
			return true
		}
	}
	return false
}

func (h *catalogHandlers) sharedWorkflowUsesAgent(agent domain.AgentDefinition) bool {
	for _, workflow := range h.repo.Workflows() {
		if !workflow.Shared || workflow.Generic {
			continue
		}
		if h.repo.AgentShadowsTemplateOutside(agent, workflow.ProjectID) {
			continue
		}
		for _, node := range workflow.Nodes {
			if node.Type == "agent" && strings.TrimSpace(node.AgentID) == agent.ID {
				return true
			}
		}
	}
	return false
}

type workflowCatalogEntry struct {
	domain.WorkflowDefinition
	SourceProjectName string `json:"sourceProjectName,omitempty"`
}

func workflowCatalogEntries(workflows []domain.WorkflowDefinition, projects []domain.Project, languages ...locale.Language) []workflowCatalogEntry {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	projectNames := make(map[string]string, len(projects))
	for _, project := range projects {
		projectNames[project.ID] = project.Name
	}
	entries := make([]workflowCatalogEntry, 0, len(workflows))
	for _, workflow := range workflows {
		entry := workflowCatalogEntry{WorkflowDefinition: workflow.LocalizedTemplate(lang)}
		if workflow.Shared && !workflow.Generic {
			entry.SourceProjectName = projectNames[workflow.ProjectID]
		}
		entries = append(entries, entry)
	}
	return entries
}

func (h *catalogHandlers) workflowArchiveBlocker(id string, languages ...locale.Language) (string, error) {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	for _, project := range h.repo.Projects() {
		if project.WorkflowID == id {
			return lang.Text("该 LOOP 仍是项目默认流程，请先修改默认 LOOP", "This LOOP is still a project's default workflow. Change the default LOOP first."), nil
		}
		for _, playbook := range project.Playbooks() {
			for _, binding := range playbook.Bindings {
				if binding.WorkflowID == id {
					return lang.Text("该 LOOP 仍被项目流程组合使用，请先解除绑定", "This LOOP is still used by a project playbook. Unbind it first."), nil
				}
			}
		}
	}
	for _, issue := range h.repo.Issues() {
		if issue.Status == "closed" {
			continue
		}
		if issue.WorkflowID == id {
			return lang.Text("该 LOOP 仍被未关闭的需求使用，请先解除绑定", "This LOOP is still used by an open requirement. Unbind it first."), nil
		}
		for _, binding := range issue.SOPBindings {
			if binding.WorkflowID == id {
				return lang.Text("该 LOOP 仍被未关闭的需求使用，请先解除绑定", "This LOOP is still used by an open requirement. Unbind it first."), nil
			}
		}
	}
	for _, workflow := range h.repo.Workflows() {
		if workflow.ID == id || workflow.Status == "archived" {
			continue
		}
		for _, node := range workflow.Nodes {
			if node.Type == "sop" && node.SOPWorkflowID == id {
				return lang.Text("该 LOOP 仍被其他 LOOP 的节点引用，请先解除引用", "This LOOP is still referenced by a step in another LOOP. Remove that reference first."), nil
			}
		}
	}
	for _, job := range h.repo.ScheduleJobs() {
		if job.Enabled && job.WorkflowID == id {
			return lang.Text("该 LOOP 仍有启用的自动派发，请先更新触发配置", "This LOOP still has an enabled automatic dispatch trigger. Update the trigger settings first."), nil
		}
	}
	referenced, err := h.sharedScheduleReferences("sop", id)
	if err != nil {
		return "", err
	}
	if referenced {
		return lang.Text("该 LOOP 仍被共享任务引用", "This LOOP is still referenced by a shared task."), nil
	}
	return "", nil
}

func (h *catalogHandlers) workflows(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		projectID := strings.TrimSpace(c.Query("projectId"))
		needle := strings.ToLower(strings.TrimSpace(c.Query("q")))
		includeShared := c.Query("includeShared") == "true"
		all := h.repo.Workflows()
		lang := locale.Request(c.Request)
		allowedProjects, restricted := h.visibleProjectIDSet(c.Request)
		if !restricted && projectID == "" && needle == "" {
			c.JSON(200, workflowCatalogEntries(all, h.repo.Projects(), lang))
			return
		}
		out := make([]domain.WorkflowDefinition, 0, len(all))
		for _, wf := range all {
			if !h.workflowVisible(wf, allowedProjects, restricted) {
				continue
			}
			if projectID != "" && wf.ProjectID != projectID && !wf.Generic && !(includeShared && wf.Shared) {
				continue
			}
			view := wf.LocalizedTemplate(lang)
			if needle != "" && !strings.Contains(strings.ToLower(view.ID+" "+view.Name+" "+view.Description), needle) {
				continue
			}
			out = append(out, wf)
		}
		c.JSON(200, workflowCatalogEntries(out, h.repo.Projects(), lang))
		return
	}
	if c.Request.Method == http.MethodPut {
		var raw json.RawMessage
		if !decode(c, &raw) {
			return
		}
		var v domain.WorkflowDefinition
		var opts struct {
			ConfirmShareSandbox bool `json:"confirmShareSandbox"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := json.Unmarshal(raw, &opts); err != nil {
			c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if v.ID != "" {
			v.Sharing = nil
			needsNotificationAccess := len(v.Notifications) > 0
			for _, node := range v.Nodes {
				if len(node.Notifications) > 0 {
					needsNotificationAccess = true
				}
			}
			projectID := v.ProjectID
			previousProjectID := ""
			if previous, exists := h.repo.Workflow(v.ID); exists {
				previousProjectID = previous.ProjectID
				if (needsNotificationAccess || len(previous.Notifications) > 0) && !h.notifications.access(c, previous.ProjectID, true) {
					return
				}
				if projectID == "" {
					projectID = previous.ProjectID
				}
				if len(previous.Notifications) > 0 {
					needsNotificationAccess = true
				}
				for _, node := range previous.Nodes {
					if len(node.Notifications) > 0 {
						needsNotificationAccess = true
					}
				}
			}
			if needsNotificationAccess && !h.notifications.access(c, projectID, true) {
				return
			}
			if !h.requireProjectWriter(c, v.ProjectID, previousProjectID) {
				return
			}
			if v.Status == "archived" {
				previous, exists := h.repo.Workflow(v.ID)
				if exists && previous.Generic {
					c.JSON(http.StatusConflict, gin.H{"error": "平台通用模板不能归档"})
					return
				}
				if !exists || previous.Status != "archived" {
					reason, err := h.workflowArchiveBlocker(v.ID, locale.Request(c.Request))
					if err != nil {
						c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
						return
					}
					if reason != "" {
						c.JSON(http.StatusConflict, gin.H{"error": reason})
						return
					}
				}
			}
			if previous, exists := h.repo.Workflow(v.ID); exists && previous.Shared && !v.Shared && h.blockSharedScheduleUnshare(c, "sop", v.ID, "该 LOOP 仍被共享任务引用，不能取消共享") {
				return
			}

			if id := v.Preview.SelectedExecutorID(); v.Preview.Static() && id != "" {
				if _, supported := repo.BuiltInExecutor(id); !supported {
					c.JSON(http.StatusBadRequest, gin.H{"error": "前端预览使用了不支持的 CLI：" + id})
					return
				}
			}
			if err := domain.ValidateWorkflowPreparation(v); err != nil {
				c.JSON(400, gin.H{"error": err.Error()})
				return
			}
			if err := domain.ValidateWorkflowKnowledge(v); err != nil {
				c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if err := domain.ValidateWorkflowMetricStages(v); err != nil {
				c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if !h.validateWorkflowApprovers(c, v) {
				return
			}
			engine.NormalizeWorkflowRoutingEdgeIDs(&v)
			if err := engine.ValidateWorkflowRoutingWithStore(h.repo, v); err != nil {
				c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			// The built-in baseline-align LOOP reworks its resolver in place.
			if v.ID != engine.BaselineAlignWorkflowID {
				if err := domain.ValidateWorkflowRejectTargets(v); err != nil {
					c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
					return
				}
			}
			if !h.validateWorkflowProjectCredentials(c, v) || !h.validateWorkflowRunnerBindings(c, v) {
				return
			}
			if _, generic := h.repo.GenericTemplateByWorkflow(v.ID); generic {
				if !h.isPlatformAdmin(c.Request) {
					c.JSON(http.StatusConflict, map[string]string{"error": "通用模板为只读，请先复制到本项目再修改"})
					return
				}
				if _, ok := h.requireWorkflowSandbox(c, v); !ok {
					return
				}
				v, err := domain.AttachPreviewBuild(v)
				if err != nil {
					c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
					return
				}
				stored, err := h.repo.UpdateGenericWorkflow(v)
				if err != nil {
					respondWorkflowSaveError(c, err)
					return
				}
				c.JSON(200, stored)
				return
			}
			if err := h.validateWorkflowAgentScopes(v); err != nil {
				c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			v, err := domain.AttachPreviewBuild(v)
			if err != nil {
				c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if v.Version == 0 {
				v.Version = 1
			}
			// A payload that already carries a revision is an update. PutWorkflow
			// treats a missing row as a create, which would resurrect a deleted
			// LOOP from a stale editor tab (and, with no projectId left on the
			// payload, list it in the shared catalog). Brand-new templates are
			// saved with revision 0. Internal callers may still seed a row with
			// a revision; only this client save is rejected.
			if v.Revision > 0 {
				if _, exists := h.repo.Workflow(v.ID); !exists {
					c.JSON(http.StatusConflict, map[string]string{"error": fmt.Sprintf("workflow %s not found", v.ID)})
					return
				}
			} else {
				v.SourceTemplateVersion = 0
			}
			if v.Shared {
				if user, ok := h.requestUser(c.Request, true); ok {
					name := strings.TrimSpace(user.ChineseName)
					if name == "" {
						name = user.LoginName
					}
					v.Sharing = &domain.WorkflowSharing{By: name}
				}
			}
			// Resolve user and project-write permissions before entering the
			// repository transaction so the closure performs no out-of-tx DB reads.
			preAuth := authRequired()
			preUser, preHasUser := h.requestUser(c.Request, true)
			preAdmin := h.isPlatformAdmin(c.Request)
			preProjectWrite := true
			if preAuth && preHasUser {
				preProjectWrite = preAdmin || h.projectWriterAllowed(c, projectID, preUser.ID)
			}
			canShareSandbox := func(profile domain.SandboxProfile) bool {
				if strings.EqualFold(strings.TrimSpace(profile.ID), repo.DefaultSandboxProfileID) || strings.TrimSpace(profile.ProjectID) == "" {
					return !preAuth || !preHasUser || preAdmin
				}
				return preProjectWrite
			}
			if err := h.repo.PutWorkflowWithSandboxSharing(v, opts.ConfirmShareSandbox, canShareSandbox); err != nil {
				if strings.Contains(err.Error(), "revision conflict") {
					respondWorkflowSaveError(c, err)
				} else {
					respond(c, localizeSandboxSelectionError(locale.Request(c.Request), err))
				}
				return
			}
			stored, _ := h.repo.Workflow(v.ID)
			c.JSON(200, stored)
		}
	}
}

func localizeSandboxSelectionError(lang locale.Language, err error) error {
	ae, ok := apperr.As(err)
	if !ok {
		return err
	}
	var en string
	switch ae.Message {
	case repo.SandboxUnavailableWorkflowMessage:
		en = "The selected sandbox is unavailable. Choose another sandbox or Agent-selected sandbox."
	case repo.SandboxUnavailableRepoMessage:
		en = "The preferred sandbox is unavailable. Choose another sandbox or Follow LOOP settings."
	case repo.SandboxShareConfirmMessage:
		en = "A shared LOOP bound to a private sandbox requires confirmation to share the sandbox too."
	case repo.SandboxShareDeniedMessage:
		en = "You do not have permission to share this sandbox. Contact the sandbox maintainer or choose another shared sandbox."
	default:
		return err
	}
	out := apperr.New(ae.Kind, lang.Text(ae.Message, en))
	for k, v := range ae.Fields {
		out = out.With(k, v)
	}
	return out
}

// requireWorkflowSandbox 校验固定沙箱：标识必填且档案必须存在。
// 校验失败时已写好 400 响应，调用方直接返回即可。
func (h *catalogHandlers) requireWorkflowSandbox(c *gin.Context, wf domain.WorkflowDefinition) (domain.SandboxProfile, bool) {
	if wf.AutoSelectSandbox {
		return domain.SandboxProfile{}, true
	}
	if strings.TrimSpace(wf.SandboxProfileID) == "" {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "workflow sandboxProfileId is required"})
		return domain.SandboxProfile{}, false
	}
	profile, exists := h.repo.Sandbox(wf.SandboxProfileID)
	if !exists {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "sandbox profile not found"})
		return domain.SandboxProfile{}, false
	}
	return profile, true
}

// respondWorkflowSaveError 统一 LOOP 保存失败响应：版本冲突回 409，其余交给 respond。
func respondWorkflowSaveError(c *gin.Context, err error) {
	if strings.Contains(err.Error(), "revision conflict") {
		c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	respond(c, err)
}

func (h *catalogHandlers) workflow(c *gin.Context) {
	id := c.Param("id")
	// Generic template ids are reserved: the built-in catalog always wins so a
	// legacy store row with the same id can never shadow the template.
	v, ok := h.repo.Workflow(id)
	if !ok {
		c.JSON(404, map[string]string{"error": "workflow not found"})
		return
	}
	if (c.Request.Method == http.MethodGet || c.FullPath() == "/api/workflows/:id/clone") && !v.Generic && !v.Shared && !h.requireProjectReader(c, v.ProjectID) {
		return
	}
	if c.Request.Method != http.MethodGet && workflowHasNotifications(v) && !h.notifications.access(c, v.ProjectID, true) {
		return
	}
	if c.Request.Method != http.MethodGet && c.FullPath() != "/api/workflows/:id/clone" && !h.requireProjectWriter(c, v.ProjectID) {
		return
	}
	switch c.FullPath() {
	case "/api/workflows/:id":
		if c.Request.Method == http.MethodGet {
			entry := workflowCatalogEntry{WorkflowDefinition: v.LocalizedTemplate(locale.Request(c.Request))}
			if v.Shared && !v.Generic {
				if source, ok := h.repo.Project(v.ProjectID); ok && source.ArchivedAt == nil {
					entry.SourceProjectName = source.Name
				}
			}
			c.JSON(200, entry)
			return
		}
		lang := locale.Request(c.Request)
		if v.Generic {
			// Ordinary users cannot edit or delete a platform template in place.
			// Platform admins save via PUT /api/workflows; delete stays forbidden.
			c.JSON(http.StatusConflict, map[string]string{"error": lang.Text("通用模板不可删除，平台管理员请直接保存修改", "Built-in templates cannot be deleted. Platform administrators can edit and save them directly.")})
			return
		}
		for _, run := range h.repo.ActiveWorkflowRuns(id) {
			if run.Status == "running" || run.Status == "waiting" {
				c.JSON(409, map[string]string{"error": lang.Text("该 LOOP 还有进行中的运行，请先终止后再删除", "This LOOP still has active runs. Stop them before deleting.")})
				return
			}
		}
		var boundIssues []string
		for _, issue := range h.repo.Issues() {
			if issue.WorkflowID == id && issue.Status != "closed" {
				boundIssues = append(boundIssues, issue.ID)
			}
		}
		if len(boundIssues) > 0 {
			c.JSON(409, map[string]string{"error": fmt.Sprintf(lang.Text("该 LOOP 仍被 %d 个未关闭的 Issue 绑定（%s），请先改绑", "This LOOP is still bound to %d open issues (%s). Reassign them first."), len(boundIssues), strings.Join(boundIssues, ", "))})
			return
		}
		if err := h.repo.DeleteWorkflow(id); err != nil {
			respond(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	case "/api/workflows/:id/revisions":
		c.JSON(200, h.repo.Revisions("workflow", id))
	case "/api/workflows/:id/revisions/:rev":
		rev, ok := h.repo.Revision(c.Param("rev"))
		if !ok || rev.EntityID != id {
			c.JSON(404, map[string]string{"error": "revision not found"})
			return
		}
		c.JSON(200, rev)
	case "/api/workflows/:id/revisions/:rev/restore":
		revision, exists := h.repo.Revision(c.Param("rev"))
		if !exists || revision.EntityID != id {
			c.JSON(404, gin.H{"error": "revision not found"})
			return
		}
		var restored domain.WorkflowDefinition
		if json.Unmarshal(revision.Payload, &restored) != nil {
			c.JSON(400, gin.H{"error": "invalid workflow revision"})
			return
		}
		if workflowHasNotifications(restored) && !h.notifications.access(c, v.ProjectID, true) {
			return
		}
		if !h.validateWorkflowProjectCredentials(c, restored) || !h.validateWorkflowRunnerBindings(c, restored) {
			return
		}
		if v.Shared && !restored.Shared && h.blockSharedScheduleUnshare(c, "sop", id, locale.Request(c.Request).Text("该 LOOP 仍被共享任务引用，不能取消共享", "This LOOP is still referenced by a shared task and cannot be unshared.")) {
			return
		}
		stored, err := h.repo.RestoreWorkflowRevision(c.Param("rev"))
		if err != nil {
			respond(c, err)
			return
		}
		c.JSON(200, stored)
	case "/api/workflows/:id/executor-requirements":
		if !v.Generic {
			c.JSON(http.StatusNotFound, gin.H{"error": "generic template not found"})
			return
		}
		var userID int64
		projectID := strings.TrimSpace(c.Query("projectId"))
		if user, ok := h.requestUser(c.Request, true); ok {
			userID = user.ID
		} else if project, ok := h.repo.Project(projectID); ok && !authRequired() {
			userID = project.OwnerID
		}
		rows, err := h.engine.SOPExecutorRequirements(v, userID, projectID)
		if err != nil {
			respond(c, err)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.JSON(http.StatusOK, rows)
	case "/api/workflows/:id/agents":
		template, ok := h.repo.GenericTemplateByWorkflow(id)
		if !ok {
			c.JSON(http.StatusNotFound, map[string]string{"error": "generic template not found"})
			return
		}
		if c.Request.Method == http.MethodGet {
			agents := make([]domain.AgentDefinition, len(template.Agents))
			for i, agent := range template.Agents {
				agents[i] = agent.LocalizedTemplateRole(locale.Request(c.Request))
			}
			c.JSON(200, agents)
			return
		}
		if !h.isPlatformAdmin(c.Request) {
			c.JSON(http.StatusConflict, map[string]string{"error": locale.Request(c.Request).Text("只有平台管理员可以编辑通用模板角色", "Only platform administrators can edit built-in template roles.")})
			return
		}
		var agent domain.AgentDefinition
		if !decode(c, &agent) {
			return
		}
		if !h.requireRunnerBinding(c, "", agent.ExecutionRunnerID, "") {
			return
		}
		if err := validateCatalogAgentExecutor(&agent); err != nil {
			c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := domain.ValidateVerificationGates(agent.Verification); err != nil {
			c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		saved, err := h.repo.UpdateGenericAgent(id, agent)
		if err != nil {
			if strings.Contains(err.Error(), "不属于") {
				c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
				return
			}
			respond(c, err)
			return
		}
		c.JSON(200, saved)
	case "/api/workflows/:id/publish":
		lang := locale.Request(c.Request)
		if v.Status == "archived" {
			c.JSON(http.StatusConflict, gin.H{"error": lang.Text("请先恢复已归档的 LOOP", "Restore the archived LOOP first.")})
			return
		}
		if !h.validateWorkflowProjectCredentials(c, v) {
			return
		}
		if v.ID != engine.BaselineAlignWorkflowID {
			if err := domain.ValidateWorkflowRejectTargets(v); err != nil {
				c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
		}
		if v.Generic {
			if !h.isPlatformAdmin(c.Request) {
				c.JSON(http.StatusConflict, map[string]string{"error": lang.Text("通用模板为只读，请先复制到本项目再修改", "Built-in templates are read-only. Copy it to your project to edit.")})
				return
			}
			stored, err := h.repo.PublishGenericWorkflow(id)
			if err != nil {
				respond(c, err)
				return
			}
			c.JSON(200, stored)
			return
		}
		stored, err := h.repo.PublishWorkflow(id)
		if err != nil {
			respond(c, err)
			return
		}
		c.JSON(200, stored)
	case "/api/workflows/:id/clone":
		lang := locale.Request(c.Request)
		var req struct {
			ID                string `json:"id"`
			Name              string `json:"name"`
			Owner             string `json:"owner"`
			ProjectID         string `json:"projectId"`
			SandboxProfileID  string `json:"sandboxProfileId"`
			AutoSelectSandbox bool   `json:"autoSelectSandbox"`
		}
		if !decode(c, &req) {
			return
		}
		if req.ID == "" || req.Name == "" {
			c.JSON(400, map[string]string{"error": "id and name are required"})
			return
		}
		// A generic template id is reserved: no clone, whether its source is a
		// regular LOOP or the template itself, may occupy it, otherwise the
		// store row would shadow the built-in catalog entry.
		if _, taken := h.repo.GenericTemplateByWorkflow(req.ID); taken {
			c.JSON(http.StatusConflict, map[string]string{"error": lang.Text("该 ID 与平台通用模板冲突，请换一个 ID", "This ID conflicts with a built-in platform template. Choose a different ID.")})
			return
		}
		req.ProjectID = strings.TrimSpace(req.ProjectID)
		if req.ProjectID == "" {
			req.ProjectID = strings.TrimSpace(v.ProjectID)
		}
		taken, _ := h.repo.Workflow(req.ID)
		if !h.requireProjectWriter(c, req.ProjectID, taken.ProjectID) {
			return
		}
		if req.AutoSelectSandbox {
			v.AutoSelectSandbox, v.SandboxProfileID = true, ""
		} else if req.SandboxProfileID != "" {
			profile, ok := h.repo.Sandbox(req.SandboxProfileID)
			if !ok || !domain.CatalogVisible(profile.ProjectID, profile.Shared, req.ProjectID) {
				c.JSON(http.StatusBadRequest, map[string]string{"error": lang.Text("所选运行沙箱已不可用，请刷新后重新选择。", "The selected sandbox is no longer available. Refresh and pick another one.")})
				return
			}
			v.AutoSelectSandbox, v.SandboxProfileID = false, profile.ID
		} else if v.Generic && !v.AutoSelectSandbox {
			v.SandboxProfileID = h.genericTemplateSandbox(v.SandboxProfileID, req.ProjectID)
		}
		if v.Generic {
			stored, err := h.adoptGenericWorkflow(v, req.ID, req.Name, req.Owner, req.ProjectID, locale.Request(c.Request))
			if err != nil {
				respond(c, err)
				return
			}
			c.JSON(http.StatusCreated, stored)
			return
		}
		v.ID, v.Name, v.Owner = req.ID, req.Name, req.Owner
		if v.ProjectID != req.ProjectID {
			for i := range v.Nodes {
				v.Nodes[i].ExecutionRunnerID = ""
			}
		}
		v.ProjectID = req.ProjectID
		v.Shared = false
		v.ProjectCredentialIDs = nil
		v.Status, v.Version, v.Revision = "draft", 1, 0
		v.CreatedAt, v.UpdatedAt = time.Time{}, time.Time{}
		if err := h.repo.PutWorkflow(v); err != nil {
			respond(c, err)
			return
		}
		stored, _ := h.repo.Workflow(v.ID)
		c.JSON(201, stored)
	default:
		c.Status(http.StatusNotFound)
	}
}

func (h *catalogHandlers) validateWorkflowProjectCredentials(c *gin.Context, wf domain.WorkflowDefinition) bool {
	if len(wf.ProjectCredentialIDs) == 0 {
		return true
	}
	if _, generic := h.repo.GenericTemplateByWorkflow(wf.ID); generic || wf.Generic {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请复制通用模板到当前项目后绑定项目凭据"})
		return false
	}
	user, ok := h.requestUser(c.Request, true)
	use, _ := h.projectCredentialAccess(c.Request, wf.ProjectID, user.ID)
	if !ok || !use {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权在该 LOOP 中绑定项目凭据"})
		return false
	}
	if _, err := h.repo.ProjectCredentialVariableNames(c.Request.Context(), wf.ProjectID, wf.ProjectCredentialIDs); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	return true
}

func (h *catalogHandlers) validateWorkflowApprovers(c *gin.Context, wf domain.WorkflowDefinition) bool {
	if err := domain.ValidateWorkflowApprovers(wf); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	for _, node := range wf.Nodes {
		if node.Approvers == nil {
			continue
		}
		for _, id := range node.Approvers.UserIDs {
			if _, found := h.repo.User(id); !found {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("「%s」指定的确认人（用户 %d）不存在，请重新选择", fallbackName(node.Name, node.ID), id)})
				return false
			}
		}
	}
	return true
}

func workflowHasNotifications(workflow domain.WorkflowDefinition) bool {
	if len(workflow.Notifications) > 0 {
		return true
	}
	for _, node := range workflow.Nodes {
		if len(node.Notifications) > 0 {
			return true
		}
	}
	return false
}
