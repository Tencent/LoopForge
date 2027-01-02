package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/runtime"
)

// roleSubagent is a mentioned role with the rules and skills it is bound to,
// resolved for the conversation's project the way a LOOP node resolves them.
type roleSubagent struct {
	Role       domain.AgentDefinition
	Rules      []domain.RuleDefinition
	Skills     []domain.SkillDefinition
	SkillFiles map[string]map[string][]byte
}

// resolveRoleSubagent attaches the role's own rules and skills. MCP servers
// are not attached: chat only proxies the project's HTTP MCP through the
// session gateway and never starts stdio commands on the control plane.
func (h *assistantHandlers) resolveRoleSubagent(role domain.AgentDefinition, projectID string, userID int64) roleSubagent {
	out := roleSubagent{Role: role}
	if h.engine == nil {
		return out
	}
	// Keep the bindings on out.Role, but skip resolving unused LOOP servers
	// and reading their uploaded packages for each offered chat role.
	role.MCPServers = nil
	role.PlatformMCP = false
	assets := h.engine.RoleAssets(role, projectID, userID)
	bound := map[string]bool{}
	for _, id := range role.Rules {
		bound[id] = true
	}
	// The knowledge toggle adds a usage rule for an MCP chat does not mount.
	for _, rule := range assets.Rules {
		if bound[rule.ID] {
			out.Rules = append(out.Rules, rule)
		}
	}
	out.Skills, out.SkillFiles = assets.Skills, assets.SkillFiles
	return out
}

// roleSubagentName is the native subagent type a mentioned role runs as.
// Pure ASCII IDs keep their readable "role-<slug>" form; IDs containing
// non-ASCII characters (such as Chinese role IDs) or sanitizing to empty
// include a deterministic hash of the original ID so distinct roles never
// collide on "role-" or share the same ASCII fragment.
func roleSubagentName(id string) string {
	name := strings.Trim(roleSubagentUnsafe.ReplaceAllString(strings.ToLower(id), "-"), "-")
	if name == "" || hasNonASCII(id) {
		sum := sha256.Sum256([]byte(id))
		digest := hex.EncodeToString(sum[:6])
		if name == "" {
			return "role-" + digest
		}
		return "role-" + name + "-" + digest
	}
	return "role-" + name
}

func hasNonASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return true
		}
	}
	return false
}

var roleSubagentUnsafe = regexp.MustCompile(`[^a-z0-9]+`)

// roleAgentFile renders a role as a CodeBuddy agent definition: frontmatter
// with the subagent name, description and the role's skills (already written
// to the CLI home), then the role's brief followed by its rules.
func roleAgentFile(item roleSubagent) string {
	return renderConversationRoleMarkdown(item, false, "")
}

func renderConversationRoleMarkdown(item roleSubagent, workspace bool, provider string) string {
	role := item.Role
	quote := func(v string) string {
		raw, _ := json.Marshal(v)
		return string(raw)
	}
	var b strings.Builder
	b.WriteString("---\nname: " + roleSubagentName(role.ID) + "\n")
	b.WriteString("description: " + quote(roleAgentDescription(role)) + "\n")
	if provider == runtime.AgentCLIAntigravity {
		b.WriteString("subagent: true\nmainAgent: false\n")
	}
	// Submitting the reply ends Main Bot's whole turn with the subagent's
	// text; a write that needs the user's confirmation goes back to Main Bot.
	if provider == runtime.AgentCLIOpenCode {
		b.WriteString("mode: subagent\npermission:\n")
	} else {
		b.WriteString("disallowedTools:\n")
	}
	for _, tool := range subagentBlockedTools {
		if !workspace && tool == subagentPlatformModeTool {
			continue
		}
		if provider == runtime.AgentCLIOpenCode {
			b.WriteString("  '*" + strings.TrimPrefix(tool, "mcp__agentflow_session__") + "': deny\n")
		} else {
			b.WriteString("  - " + tool + "\n")
		}
	}
	if provider == "" && len(item.Skills) > 0 {
		b.WriteString("skills:\n")
		for _, skill := range item.Skills {
			b.WriteString("  - " + runtime.SkillName(skill.ID) + "\n")
		}
	}
	b.WriteString("---\n")
	b.WriteString(roleAgentInstructions(item, workspace))
	if provider != "" {
		b.WriteString(roleSkillInstructions(item.Skills, ""))
	}
	// The body is rendered by the CLI on the control plane like a skill.
	if workspace {
		return b.String()
	}
	return runtime.InertCLIText(b.String())
}

func roleAgentDescription(role domain.AgentDefinition) string {
	description := strings.TrimSpace(role.Description)
	if description == "" {
		description = role.Name
	}
	return "角色「" + role.Name + "」：" + description
}

func roleAgentInstructions(item roleSubagent, workspace bool) string {
	role := item.Role
	notes := subagentChatNotes
	if workspace {
		notes = subagentWorkspaceNotes
	}
	return "你是「" + role.Name + "」，由 Main Bot 派发来完成一项任务。按以下角色定义工作，完成后简要汇报做了什么、改了哪些文件、结果如何；做不到时如实说明原因。\n\n" +
		notes + subagentRolePrompt(role.Prompt) + subagentRules(item.Rules) + "\n"
}

func roleSkillInstructions(skills []domain.SkillDefinition, lang locale.Language) string {
	if len(skills) == 0 {
		return ""
	}
	names := make([]string, 0, len(skills))
	for _, skill := range skills {
		names = append(names, runtime.SkillName(skill.ID))
	}
	return lang.Text("\n按任务需要，用原生技能机制加载角色绑定的技能："+strings.Join(names, "、")+"。\n",
		"\nLoad the role's bound skills when needed. "+strings.Join(names, ", ")+"\n")
}

// Codex discovers TOML profiles in CODEX_HOME/agents. Skills are already
// staged in the same home and can be loaded on demand by the child.
func codexRoleAgentFile(item roleSubagent, workspace bool) ([]byte, error) {
	instructions := roleAgentInstructions(item, workspace) + roleSkillInstructions(item.Skills, "")
	return toml.Marshal(map[string]string{
		"name":                   roleSubagentName(item.Role.ID),
		"description":            roleAgentDescription(item.Role),
		"developer_instructions": instructions,
	})
}

const subagentPlatformModeTool = "mcp__agentflow_session__workbench_platform_mode"

// subagentBlockedTools are Main Bot's alone: submitting the reply ends the
// whole turn, opening a workspace switches the one Main Bot is bound to, and
// memory is what Main Bot keeps for the user.
var subagentBlockedTools = []string{
	"mcp__agentflow_session__" + submitAssistantReplyTool,
	"mcp__agentflow_session__workbench_workspace_open",
	subagentPlatformModeTool,
	"mcp__agentflow_session__" + assistantMemoryTool,
}

// subagentChatNotes gives the child the workbench context it needs to work.
const subagentChatNotes = `## 在对话里工作

- 这是对话里的派发，不是 LOOP 节点：以 Main Bot 交给你的任务为准。角色定义里要求的交付物文件照常写到工作区根目录下对应的路径（如 archive.md），你结束后平台会自动收集并展示给用户，不用再附加；只有 Main Bot 的任务明确说不要写文件时才不写。产物校验脚本、门禁命令和 {{…}} 输入输出是 LOOP 节点才有的，对话里不适用。
- 当前是平台模式，CLI 在会话绑定机器的缓存目录内运行，不能在这里搜索或修改项目代码。需要读写代码或跑命令时请向 Main Bot 汇报，让它先打开工作区并交接模式，再派发编程任务。你不能打开或切换工作区（workbench_workspace_open 对你不可用），也不能切换运行模式。LOOP 执行中的文件只能由 Main Bot 查看。
- 写操作被拒绝、提示需要用户确认或放入 drafts 时，不要自己提交回复或草稿：在汇报里写明要做的操作和完整参数，由 Main Bot 交给用户确认。

`

const subagentWorkspaceNotes = "你和 Main Bot 在同一工作区，沙箱内的文件和命令直接执行。平台写入以及 git push、gh pr create 等外部写入遵守当前审批模式。由 Main Bot 回复用户、提交草稿和打开或切换工作区。需要这些操作时向 Main Bot 汇报。\n\n"

// labelRoleSubagent names the role an Agent dispatch runs as, so the UI shows
// the role instead of its subagent type.
func labelRoleSubagent(event assistantStreamEvent, roles []roleSubagent) assistantStreamEvent {
	if event.Subagent == "" {
		return event
	}
	for _, role := range roles {
		if roleSubagentName(role.Role.ID) == event.Subagent {
			event.Role = role.Role.Name
			break
		}
	}
	return event
}

// roleAgentIDs maps each subagent type to the agent ID of its latest finished
// dispatch in the stored transcript, so a later turn can resume it.
func roleAgentIDs(messages []domain.AssistantMessage) map[string]string {
	out := map[string]string{}
	for _, message := range messages {
		types := map[string]string{}
		for _, event := range message.Activity {
			if event.Kind == "tool" && event.Subagent != "" && event.ID != "" {
				types[event.ID] = event.Subagent
			}
			if event.Kind == "toolDone" && event.AgentID != "" && !event.Failed {
				if kind := types[event.ID]; kind != "" {
					out[kind] = event.AgentID
				}
			}
		}
	}
	return out
}

// subagentRules renders rules like a LOOP node's agent-system.md, highest
// priority first.
func subagentRules(rules []domain.RuleDefinition) string {
	if len(rules) == 0 {
		return ""
	}
	sorted := append([]domain.RuleDefinition(nil), rules...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Priority > sorted[j].Priority })
	var b strings.Builder
	b.WriteString("\n\n## Rules")
	for _, rule := range sorted {
		b.WriteString("\n\n### " + rule.Name + "\n" + rule.Content)
	}
	return b.String()
}

// subagentRolePrompt shows a role's run brief to a chat subagent, where no
// run is bound, so runtime placeholders such as {{input}} have no value.
func subagentRolePrompt(prompt string) string {
	return rolePromptPlaceholder.ReplaceAllString(strings.TrimSpace(prompt), "（运行时提供）")
}

var rolePromptPlaceholder = regexp.MustCompile(`\{\{[^{}]+\}\}`)

// writeConversationAssets rewrites the conversation's CLI home each turn:
// skills holds the project's own skills and the shared skills, plus those of
// its roles and the mentioned ones, and agents holds one subagent per role,
// so Main Bot and its subagents use them natively. Every shared skill is
// installed on every turn, including a conversation without a project, so a
// scheduled task can call one without mentioning it; it brings only its
// SKILL.md unless it is also the project's own, bound or mentioned. A turn
// with no project, no shared skills and no mentioned roles gets empty
// directories.
func (h *assistantHandlers) writeConversationAssets(root string, req assistantRequest, reportSkillLinks func([]string)) error {
	removed, err := runtime.RemoveConversationSkillLinks(root)
	if err != nil {
		return err
	}
	if len(removed) > 0 && reportSkillLinks != nil {
		reportSkillLinks(removed)
	}
	if err := writeConversationAttachments(root, req); err != nil {
		return err
	}
	if err := writeConversationIssueAttachments(root, h.repo, req); err != nil {
		return err
	}
	var skills []domain.SkillDefinition
	files := map[string]map[string][]byte{}
	seen := map[string]bool{}
	add := func(skill domain.SkillDefinition, contents map[string][]byte) {
		if seen[skill.ID] {
			return
		}
		seen[skill.ID] = true
		skills = append(skills, skill)
		if len(contents) > 0 {
			files[skill.ID] = contents
		}
	}
	project := strings.TrimSpace(req.ProjectID)
	load := func(skill domain.SkillDefinition) {
		var contents map[string][]byte
		if len(skill.FileRefs) > 0 {
			contents = h.repo.SkillFileContents(skill.ID)
		}
		add(skill, contents)
	}
	var shared []domain.SkillDefinition
	for _, skill := range h.repo.Skills() {
		switch {
		case project != "" && skill.ProjectID == project:
			load(skill)
		case skill.Shared:
			shared = append(shared, skill)
		}
	}
	for _, role := range req.roles {
		for _, skill := range role.Skills {
			add(skill, role.SkillFiles[skill.ID])
		}
	}
	for _, skill := range req.skills {
		load(skill)
	}
	// A shared skill nobody bound or mentioned gets only its SKILL.md: its
	// other files would be copied into every conversation on the platform
	// each turn. Mentioning it or binding it to a role installs them.
	sort.Slice(shared, func(i, j int) bool { return shared[i].ID < shared[j].ID })
	for _, skill := range shared {
		if seen[skill.ID] {
			continue
		}
		var contents map[string][]byte
		if data, ok := h.repo.SkillFileContent(skill.ID, "SKILL.md"); ok {
			contents = map[string][]byte{"SKILL.md": data}
		}
		skill.Files = nil
		skill.FileRefs = nil
		add(skill, contents)
	}
	engine, _ := assistantModelEngine(req.Model)
	home := filepath.Join(root, "home", assistantEngineConfigDir(engine))
	if runtime.IsAgentCLI(engine) {
		home = filepath.Join(root, "home", ".agents")
	}
	if engine == runtime.AgentCLIPi {
		home = filepath.Join(root, "home", ".pi", "agent")
	}
	if engine == runtime.AgentCLIAntigravity {
		home = filepath.Join(root, "home", ".gemini", "config")
	}
	writer := runtime.WriteInertSkillTree
	if req.workspaceMode {
		writer = runtime.WriteSkillTree
	}
	if _, err := writer(filepath.Join(home, "skills"), skills, files); err != nil {
		return err
	}
	agents := filepath.Join(home, "agents")
	roleProvider := ""
	if rel := runtime.AgentCLIConversationRoleDirectory(engine); rel != "" {
		agents = filepath.Join(root, rel)
		roleProvider = engine
	}
	roleRoot := agents
	if engine == runtime.AgentCLICursor {
		roleRoot = filepath.Join(root, runtime.ConversationCursorRolePlugin)
	}
	if err := os.RemoveAll(roleRoot); err != nil {
		return err
	}
	if engine == runtime.AgentCLIDeepSeek {
		return writeDeepSeekConversationRolePatch(root, req.roles, req.workspaceMode)
	}
	if len(req.roles) == 0 {
		return nil
	}
	if err := os.MkdirAll(agents, 0o755); err != nil {
		return err
	}
	if engine == runtime.AgentCLICursor {
		manifest := filepath.Join(roleRoot, ".cursor-plugin", "plugin.json")
		if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(manifest, []byte(`{"name":"loopforge-roles","description":"Conversation roles from LoopForge"}`), 0o644); err != nil {
			return err
		}
	}
	for _, role := range req.roles {
		name := roleSubagentName(role.Role.ID)
		filename := name + ".md"
		var body []byte
		if engine == assistantEngineCodex {
			filename = name + ".toml"
			body, err = codexRoleAgentFile(role, req.workspaceMode)
			if err != nil {
				return err
			}
		} else {
			body = []byte(renderConversationRoleMarkdown(role, req.workspaceMode, roleProvider))
		}
		if err := os.WriteFile(filepath.Join(agents, filename), body, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func writeDeepSeekConversationRolePatch(root string, roles []roleSubagent, workspace bool) error {
	target := filepath.Join(root, runtime.ConversationDeepSeekRolePatch)
	if len(roles) == 0 {
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	const defaultPreset = "loopforge-default"
	allowed := []string{defaultPreset}
	presets := []map[string]any{
		{"id": "agent-preset-registry", "name": "@deepseek-ai/dsh-agent-preset-registry", "config": map[string]string{"default": defaultPreset}},
		{"id": "loopforge-default-preset", "name": "@deepseek-ai/dsh-agent-preset", "config": map[string]any{"id": defaultPreset, "plugins": []any{}}},
	}
	for _, role := range roles {
		name := roleSubagentName(role.Role.ID)
		allowed = append(allowed, name)
		// The preset persona treats double braces as template variables.
		// LOOP placeholders have no value inside a conversation.
		instructions := subagentRolePrompt(roleAgentInstructions(role, workspace) + roleSkillInstructions(role.Skills, ""))
		if !workspace {
			instructions = runtime.InertCLIText(instructions)
		}
		persona := map[string]any{"name": "@deepseek-ai/dsh-persona", "config": map[string]string{"prefix": instructions}}
		presets = append(presets, map[string]any{
			"id": "preset-" + name, "name": "@deepseek-ai/dsh-agent-preset",
			"config": map[string]any{"id": name, "name": role.Role.Name, "description": roleAgentDescription(role.Role), "plugins": []any{persona}},
		})
	}
	patch, err := json.Marshal([]map[string]any{
		{"insert": presets},
		{"id": "tool-subagent", "config": map[string]any{
			"provider": "spawn", "toolName": "subagent", "agentPreset": defaultPreset, "allowedAgentPresets": allowed,
		}},
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	return os.WriteFile(target, patch, 0o600)
}

type roleDeliverableKey struct{}

// collectRoleDeliverables does for a finished role dispatch what a LOOP node
// does after it runs: the files the role's artifactOutputs name are read
// from the conversation workspace and attached to this turn's reply. Each
// one becomes a step under the dispatch, so the subagent's 产物 tab lists it;
// a required file that is missing is a failed step. Nothing is retried.
func (h *assistantHandlers) collectRoleDeliverables(ctx context.Context, s *AgentToolSession, dispatchID, subagent string, roles []roleSubagent) []assistantStreamEvent {
	if s == nil || dispatchID == "" || subagent == "" || s.workspaceRun() == "" {
		return nil
	}
	var role *domain.AgentDefinition
	for i := range roles {
		if roleSubagentName(roles[i].Role.ID) == subagent {
			role = &roles[i].Role
			break
		}
	}
	if role == nil || len(role.ArtifactOutputs) == 0 {
		return nil
	}
	gateway := &agentToolGateway{deps: h.deps}
	ctx = context.WithValue(ctx, roleDeliverableKey{}, true)
	var out []assistantStreamEvent
	for i, contract := range role.ArtifactOutputs {
		rel := path.Clean(strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(contract.Path), "\\", "/"), "./"))
		if rel == "." || rel == "" || path.IsAbs(rel) || strings.HasPrefix(rel, "..") {
			continue
		}
		id := fmt.Sprintf("deliverable-%s-%d", dispatchID, i)
		_, err := gateway.callMainBotWorkspace(ctx, s, workspaceAttachInternal, map[string]any{"path": rel})
		if err != nil && !contract.Required {
			continue
		}
		step := assistantStreamEvent{Kind: "tool", ID: id, Parent: dispatchID, Tool: "交付物", Detail: path.Base(rel), Text: "已收集交付物 · " + rel}
		done := assistantStreamEvent{Kind: "toolDone", ID: id, Parent: dispatchID}
		if err != nil {
			step.Text = "缺少必需交付物 · " + rel
			done.Failed = true
			log.Printf("assistant deliverable session=%s role=%s path=%s: %v", s.ChatSessionID, role.ID, rel, err)
		}
		out = append(out, step, done)
	}
	return out
}

func conversationRoleAgentFile(role roleSubagent, workspace bool) string {
	return renderConversationRoleMarkdown(role, workspace, "")
}
