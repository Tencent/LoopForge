package httpapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

// Only portable LOOP fields are copied. Never inherit ownership, publishing,
// credential, runner, notification or platform-tool settings from a package.
type workflowImportRequest struct {
	CreateSandbox   bool   `json:"createSandbox"`
	Reviewed        bool   `json:"reviewed"`
	ConfirmedWrites bool   `json:"confirmedWrites"`
	ProjectID       string `json:"projectId"`
	Name            string `json:"name"`
	Sandbox         string `json:"sandboxProfileId"`
	Package         struct {
		Metadata struct {
			SchemaVersion int `json:"schemaVersion"`
		} `json:"metadata"`
		MCPServers []domain.MCPRequirement
		Sandbox    *struct {
			Name       string
			Driver     string
			Dockerfile *domain.SandboxDockerfile
		}
		Workflow domain.WorkflowDefinition
		Agents   []domain.AgentDefinition
		Rules    []domain.RuleDefinition
		Skills   []struct {
			ID, Name, Description, Content string
			Files                          map[string]string
			FileRefs                       []domain.SkillFileRef
		}
	} `json:"package"`
	Executors map[string]struct{ ID, Model string } `json:"executors"`
	Bindings  struct {
		Rules, Skills, MCPServers map[string]string
	} `json:"bindings"`
}

func (h *catalogHandlers) importWorkflow(c *gin.Context) {
	var req workflowImportRequest
	if !decode(c, &req) {
		return
	}
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	if !h.requireProjectWriter(c, req.ProjectID) {
		return
	}
	if _, ok := h.repo.Project(req.ProjectID); req.ProjectID == "" || !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择有效的目标项目"})
		return
	}
	pkg, err := h.prepareWorkflowImport(req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var sandbox *domain.SandboxProfile
	if req.CreateSandbox {
		spec := req.Package.Sandbox
		if spec == nil || spec.Driver != "docker" || spec.Dockerfile == nil || req.Sandbox != "" || !req.Reviewed {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请检查并确认 Dockerfile 和构建上下文"})
			return
		}
		sandbox = &domain.SandboxProfile{ID: "sandbox-" + randomID(), Name: strings.TrimSpace(spec.Name), Driver: "docker", Dockerfile: spec.Dockerfile, ProjectID: req.ProjectID}
		if err := domain.ValidateSandboxAssets(*sandbox); err != nil || sandbox.Name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请检查沙箱名称、Dockerfile 和构建文件"})
			return
		}
		pkg.Workflow.SandboxProfileID = sandbox.ID
		pkg.Workflow.AutoSelectSandbox = false
	}
	saved, err := h.repo.CreateWorkflowPackage(pkg, sandbox)
	if err != nil {
		respondWorkflowSaveError(c, err)
		return
	}
	c.JSON(http.StatusCreated, saved)
}

// A blank selection explicitly defers a dependency. A missing selection is
// an error, so the importer cannot silently discard unresolved references.
func importReferences(refs []string, bundled, selected map[string]string, usable func(string) bool) ([]string, error) {
	var resolved []string
	seen := map[string]bool{}
	for _, ref := range refs {
		id, ok := bundled[ref]
		if !ok {
			id, ok = selected[ref]
			if !ok || (id != "" && !usable(id)) {
				return nil, fmt.Errorf("请为 %q 选择可用的项目资源，或选择稍后配置", ref)
			}
		}
		if id != "" && !seen[id] {
			seen[id] = true
			resolved = append(resolved, id)
		}
	}
	return resolved, nil
}

func (h *catalogHandlers) prepareWorkflowImport(req workflowImportRequest) (repo.GenericTemplate, error) {
	var pkg repo.GenericTemplate
	project := req.ProjectID
	if v := req.Package.Metadata.SchemaVersion; v != 0 && v != 1 {
		return pkg, fmt.Errorf("不支持的模板包版本 %d", v)
	}
	declared := make(map[string]domain.MCPRequirement)
	for _, m := range req.Package.MCPServers {
		if err := m.Validate(); err != nil {
			return pkg, err
		}
		if _, ok := declared[m.ID]; ok {
			return pkg, fmt.Errorf("MCP 依赖 %q 重复", m.ID)
		}
		m.ServerID = req.Bindings.MCPServers[m.ID]
		declared[m.ID] = m
	}
	visible := func(owner string, shared bool) bool { return owner == "" || owner == project || shared }
	if req.Sandbox != "" {
		if sb, ok := h.repo.Sandbox(req.Sandbox); !ok || !visible(sb.ProjectID, sb.Shared) {
			return pkg, fmt.Errorf("所选沙箱对目标项目不可用")
		}
	}
	source := req.Package.Workflow
	w := &pkg.Workflow
	*w = domain.WorkflowDefinition{ID: "sop-" + randomID(), ProjectID: project, Name: strings.TrimSpace(req.Name),
		Description: source.Description, Version: 1, Status: "draft", SandboxProfileID: req.Sandbox,
		AutoSelectSandbox: req.Sandbox == "", Edges: source.Edges}
	if w.Name == "" || len(source.Nodes) == 0 {
		return pkg, fmt.Errorf("请填写 LOOP 名称并提供至少一个节点")
	}
	for _, tag := range source.Tags {
		if !strings.HasPrefix(tag, "generic-source:") {
			w.Tags = append(w.Tags, tag)
		}
	}
	rules, skills, roles := map[string]string{}, map[string]string{}, map[string]string{}
	for _, r := range req.Package.Rules {
		if strings.TrimSpace(r.ID) == "" || rules[r.ID] != "" || strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.Content) == "" {
			return pkg, fmt.Errorf("规则 %q 重复或内容不完整", r.ID)
		}
		rules[r.ID] = "rule-" + randomID()
		pkg.Rules = append(pkg.Rules, domain.RuleDefinition{ID: rules[r.ID], ProjectID: project, Name: r.Name, Description: r.Description, Content: r.Content, Priority: r.Priority})
	}
	seenSkills := map[string]bool{}
	for _, s := range req.Package.Skills {
		if strings.TrimSpace(s.ID) == "" || seenSkills[s.ID] || strings.TrimSpace(s.Name) == "" {
			return pkg, fmt.Errorf("技能 %q 重复或内容不完整", s.ID)
		}
		seenSkills[s.ID] = true
		if len(s.FileRefs) > 0 {
			return pkg, fmt.Errorf("技能 %q 含外部文件，请提供完整文本或绑定项目技能", s.ID)
		}
		if len(s.Files) == 0 && strings.TrimSpace(s.Content) == "" {
			continue // A reference to a project skill.
		}
		if strings.ContainsRune(s.Content, '\x00') {
			return pkg, fmt.Errorf("技能 %q 的正文必须为文本", s.ID)
		}
		if len(s.Files) > 0 {
			if s.Content != "" || strings.TrimSpace(s.Files["SKILL.md"]) == "" || len(s.Files) > domain.SkillMaxFileCount {
				return pkg, fmt.Errorf("技能 %q 应包含唯一的 SKILL.md 入口，文件数量不能超出限制", s.ID)
			}
			for name, text := range s.Files {
				if domain.ValidateRelativeFilePath(name) != nil || name != strings.TrimSpace(name) || strings.ContainsAny(name, "\\\x00") || strings.ContainsRune(text, '\x00') {
					return pkg, fmt.Errorf("技能 %q 的文件路径或文本无效", s.ID)
				}
				if !strings.HasSuffix(name, ".md") && !strings.HasSuffix(name, ".txt") && !req.Reviewed {
					return pkg, fmt.Errorf("请先审阅技能 %q 的附加文件", s.Name)
				}
			}
		}
		skills[s.ID] = "skill-" + randomID()
		pkg.Skills = append(pkg.Skills, domain.SkillDefinition{ID: skills[s.ID], ProjectID: project, Name: s.Name, Description: s.Description, Content: s.Content, Files: s.Files})
	}
	for _, a := range req.Package.Agents {
		choice, ok := req.Executors[a.ExecutorID]
		if strings.TrimSpace(a.ID) == "" || roles[a.ID] != "" || strings.TrimSpace(a.Name) == "" || !ok {
			return pkg, fmt.Errorf("角色 %q 重复或缺少执行器配置", a.ID)
		}
		role := domain.AgentDefinition{ID: "agent-" + randomID(), ProjectID: project, Name: a.Name, Version: 1, Description: a.Description,
			Prompt: a.Prompt, ExecutorID: choice.ID, Model: choice.Model, Loop: a.Loop, Verification: a.Verification}
		if len(a.Hooks) > 0 || len(a.Interventions) > 0 {
			return pkg, fmt.Errorf("角色 %q 包含暂不支持的 Hook 或人工干预", a.Name)
		}
		if err := domain.ValidateVerificationGates(role.Verification); err != nil {
			return pkg, err
		}
		for _, gate := range role.Verification {
			if len(gate.Commands) > 0 && !req.Reviewed {
				return pkg, fmt.Errorf("请先检查并确认门禁命令")
			}
		}
		seen := map[string]bool{}
		for _, key := range a.MCPServers {
			if seen[key] {
				continue
			}
			seen[key] = true
			m, ok := declared[key]
			if !ok && req.Package.Metadata.SchemaVersion == 1 {
				return pkg, fmt.Errorf("缺少 MCP %q 的声明", key)
			}
			if !ok {
				m = domain.MCPRequirement{ID: key, Name: key, Type: "private", Required: true, ServerID: req.Bindings.MCPServers[key]}
				if err := m.Validate(); err != nil {
					return pkg, err
				}
			}
			if m.ServerID != "" && !req.ConfirmedWrites && slices.ContainsFunc(m.Tools, func(t domain.MCPToolRequirement) bool { return t.Access == "write" }) {
				return pkg, fmt.Errorf("请确认 MCP %q 的写入操作", m.Name)
			}
			role.MCPRequirements = append(role.MCPRequirements, m)
		}
		if err := validateCatalogAgentExecutor(&role); err != nil {
			return pkg, err
		}
		var err error
		role.Rules, err = importReferences(a.Rules, rules, req.Bindings.Rules, func(id string) bool {
			r, ok := h.repo.Rule(id)
			return ok && visible(r.ProjectID, r.Shared)
		})
		if err != nil {
			return pkg, err
		}
		role.Skills, err = importReferences(a.Skills, skills, req.Bindings.Skills, func(id string) bool {
			s, ok := h.repo.Skill(id)
			return ok && visible(s.ProjectID, s.Shared)
		})
		if err != nil {
			return pkg, err
		}
		role.MCPServers, err = importReferences(a.MCPServers, nil, req.Bindings.MCPServers, func(id string) bool {
			m, ok := h.repo.MCPServer(id)
			return ok && m.Scope == "project" && m.ProjectID == project
		})
		if err != nil {
			return pkg, err
		}
		roles[a.ID] = role.ID
		pkg.Agents = append(pkg.Agents, role)
	}
	for _, n := range source.Nodes {
		if domain.ValidateResourceID(n.ID) != nil || domain.IsPreviewBuildNode(n.ID) || strings.TrimSpace(n.Name) == "" {
			return pkg, fmt.Errorf("无效的节点 %q", n.ID)
		}
		node := domain.WorkflowNode{ID: n.ID, Name: n.Name, Type: n.Type, Position: n.Position, RejectTo: n.RejectTo,
			MaxAttempts: n.MaxAttempts, MaxReworks: n.MaxReworks, ArtifactOutputs: n.ArtifactOutputs, NodePrompt: n.NodePrompt,
			JoinRule: n.JoinRule, DefaultTarget: n.DefaultTarget, OnFailure: n.OnFailure, RetryStrategy: n.RetryStrategy}
		if n.Approvers != nil || len(n.CredentialEnv) > 0 {
			return pkg, fmt.Errorf("步骤 %q 包含不可移植的审批或凭据绑定", n.Name)
		}
		switch n.Type {
		case "agent":
			node.AgentID = roles[n.AgentID]
			if node.AgentID == "" {
				return pkg, fmt.Errorf("节点「%s」缺少角色 %q", n.Name, n.AgentID)
			}
		case "approval":
			node.TaskPrompt = n.TaskPrompt
		case "script":
			if !req.Reviewed {
				return pkg, fmt.Errorf("请先检查并确认脚本来源")
			}
			node.Script, node.ScriptLanguage, node.ExecutionScope = n.Script, n.ScriptLanguage, n.ExecutionScope
		default:
			return pkg, fmt.Errorf("暂不支持导入 %q 类型的节点", n.Type)
		}
		for _, out := range node.ArtifactOutputs {
			if out.Name == "" || domain.ValidateRelativeFilePath(out.Path) != nil || strings.Contains(out.Path, `\`) {
				return pkg, fmt.Errorf("节点「%s」的产物名称或路径无效", n.Name)
			}
		}
		w.Nodes = append(w.Nodes, node)
	}
	engine.NormalizeWorkflowRoutingEdgeIDs(w)
	for _, validate := range []func(domain.WorkflowDefinition) error{
		domain.ValidateWorkflowRejectTargets, engine.ValidateWorkflowDraft,
	} {
		if err := validate(*w); err != nil {
			return pkg, err
		}
	}
	return pkg, nil
}

// An edit can rebind a requirement, but cannot silently remove it or change
// its declared tool contract. Older clients omit the field on unrelated edits.
func (h *catalogHandlers) updateImportedMCPBindings(role *domain.AgentDefinition, existing domain.AgentDefinition) error {
	updates := map[string]string{}
	for _, m := range role.MCPRequirements {
		updates[m.ID] = m.ServerID
	}
	role.MCPRequirements = slices.Clone(existing.MCPRequirements)
	for i, m := range role.MCPRequirements {
		id, changed := updates[m.ID]
		if !changed {
			id = m.ServerID
		}
		if id != "" && !slices.Contains(role.MCPServers, id) {
			id = ""
		}
		if id != "" {
			server, ok := h.repo.MCPServer(id)
			if !ok || server.Scope != "project" || server.ProjectID != role.ProjectID {
				return fmt.Errorf("请为 %q 选择当前项目中的 MCP", m.Name)
			}
		}
		role.MCPRequirements[i].ServerID = id
	}
	return nil
}
