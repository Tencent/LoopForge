package runtime

import (
	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type compiledConfig struct {
	Args        []string
	AgentRoot   string
	RuntimeRoot string
	HookFile    string
	HookOutput  string
	Hooks       []compiledHook
	HasSkills   bool
	HasMCP      bool
	AgentID     string
	// SystemPrompt is the agent-system.md body for providers that send it
	// with the task.
	SystemPrompt string

	codexMCPHeaderEnv map[string]string
}

func materialize(workspace, invocationID string, ex domain.ExecutorDefinition, a domain.AgentDefinition, assets domain.AgentAssetBundle) (compiledConfig, error) {
	return materializeInvocation(workspace, invocationID, ex, a, assets, InvocationOptions{})
}

func materializeInvocation(workspace, invocationID string, ex domain.ExecutorDefinition, a domain.AgentDefinition, assets domain.AgentAssetBundle, options InvocationOptions) (compiledConfig, error) {
	return materializeInvocationForDriver(workspace, invocationID, ex, a, assets, options, "local")
}

func materializeInvocationForDriver(workspace, invocationID string, ex domain.ExecutorDefinition, a domain.AgentDefinition, assets domain.AgentAssetBundle, options InvocationOptions, driver string) (compiledConfig, error) {
	invocationID = safeID(invocationID)
	if invocationID == "" {
		return compiledConfig{}, fmt.Errorf("empty invocation id")
	}
	// Parallel branches materialize different Agents into one checkout; the
	// shared rules/skills/mcp catalogs and git excludes are written one
	// invocation at a time.
	unlock := lockWorkspace(workspace)
	defer unlock()
	agentID := safeID(a.ID)
	if agentID == "" {
		return compiledConfig{}, fmt.Errorf("agent id is required for runtime isolation")
	}
	if reservedAgentID(agentID) {
		return compiledConfig{}, fmt.Errorf("agent id %q conflicts with an AgentFlow control directory", agentID)
	}
	effectiveHookDefinitions, err := mergeAgentHookDefinitions(providerForKind(ex.Kind).SystemHooks(), a.Hooks)
	if err != nil {
		return compiledConfig{}, err
	}
	agentRel := filepath.Join(".agentflow", agentID)
	runtimeRel := filepath.Join(".agentflow", "runtime", invocationID)
	compiled := compiledConfig{AgentRoot: filepath.ToSlash(agentRel), RuntimeRoot: filepath.ToSlash(runtimeRel), HasSkills: len(assets.Skills) > 0, AgentID: agentID}
	// run-context.json is a debugging artifact; keep binary skill payloads
	// out of it (they travel with the bundle, not the workspace dump).
	slimAssets := assets
	slimAssets.SkillFiles = nil
	slimAssets.MCPFiles = nil
	pkg := map[string]any{"agent": a, "assets": slimAssets, "executor": ex, "compiledAt": time.Now().UTC()}
	raw, _ := json.MarshalIndent(pkg, "", "  ")
	root, err := prepareRuntimeRoot(workspace, invocationID)
	if err != nil {
		return compiled, err
	}
	if err := os.WriteFile(filepath.Join(root, "run-context.json"), raw, 0o600); err != nil {
		return compiled, err
	}
	if len(effectiveHookDefinitions) > 0 || ex.Kind == "codebuddy" {
		observationRoot := filepath.Join(root, "observability")
		if err := os.MkdirAll(observationRoot, 0o700); err != nil {
			return compiled, err
		}
		compiled.HookFile = filepath.Join(observationRoot, "hooks.ndjson")
		compiled.HookOutput = filepath.ToSlash(filepath.Join(runtimeRel, "observability", "hooks.ndjson"))
	}
	for _, dir := range []string{"skills", "rules", "mcp", "hooks", "config", "bindings"} {
		if _, err := EnsureControlDirectory(workspace, dir); err != nil {
			return compiled, err
		}
	}
	bindingRoot, err := resetControlDirectory(workspace, "bindings", agentID)
	if err != nil {
		return compiled, err
	}
	configRoot, err := resetControlDirectory(workspace, "config", agentID)
	if err != nil {
		return compiled, err
	}
	compiled.Hooks, err = materializeAgentHooks(workspace, configRoot, agentRel, ex.Kind, effectiveHookDefinitions)
	if err != nil {
		return compiled, err
	}
	agentRoot, err := resetControlDirectory(workspace, agentID)
	if err != nil {
		return compiled, err
	}
	for _, kind := range []string{"skills", "rules", "mcp"} {
		if err := os.Mkdir(filepath.Join(bindingRoot, kind), 0o700); err != nil {
			return compiled, err
		}
		if err := replaceRelativeSymlink(filepath.Join(agentRoot, kind), filepath.Join("..", "bindings", agentID, kind)); err != nil {
			return compiled, err
		}
	}
	lang := locale.Language(options.Language)
	// A generic workflow does not prove that its bound roles and rules are
	// platform-authored: users can replace roles and attach project/shared
	// rules. Preserve execution-facing bytes until each asset has immutable
	// builtin provenance. UI-only labels are localized separately.
	ruleLines, err := materializeAgentRules(workspace, bindingRoot, assets.Rules)
	if err != nil {
		return compiled, err
	}
	lines := append([]string{"# " + a.Name, "", "## Rules"}, ruleLines...)
	if ex.Kind == "codebuddy" {
		lines = append(lines, "", "## Background Agent results",
			CodeBuddyBackgroundAgentInstructions,
			"Collect results required by this step before submitting the gate decision.")
	}
	selectedSkills := make([]selectedSkill, 0, len(assets.Skills))
	for _, skill := range assets.Skills {
		item, err := compileSelectedSkill(agentRel, skill, assets.SkillFiles[skill.ID])
		if err != nil {
			return compiled, err
		}
		selectedSkills = append(selectedSkills, item)
	}
	lines = append(lines, "", "## Selected Skills",
		"Only the skills linked to this Agent are available. Ignore repository or user-level Agent CLI configuration.",
		"",
		"If this CLI exposes a native Skill tool or slash command, invoke the skill by `name` below before doing the work. Otherwise read SKILL.md, then follow it using the skill root for relative `scripts/`, `assets/`, and `references/` paths.")
	for _, item := range selectedSkills {
		lines = append(lines, "",
			"- name: `"+item.name+"` (id: "+item.id+")",
			"  description: "+item.desc,
			"  skill.md: `"+item.path+"`",
			"  root: `"+item.root+"`")
	}
	content := []byte(strings.Join(lines, "\n") + "\n")
	agentSystemPath := filepath.Join(configRoot, "agent-system.md")
	if err := os.WriteFile(agentSystemPath, content, 0o600); err != nil {
		return compiled, err
	}
	if err := replaceRelativeSymlink(filepath.Join(agentRoot, "agent-system.md"), filepath.Join("..", "config", agentID, "agent-system.md")); err != nil {
		return compiled, err
	}
	var skillPaths []string
	for _, item := range selectedSkills {
		// Another Agent running in parallel may be reading this skill; an
		// unchanged skill is left in place instead of being recreated.
		item := item
		if _, err := refreshSharedControlDirectory(workspace, func(dir string) error {
			return writeSkillFiles(dir, item, assets.SkillFiles[item.skill.ID])
		}, "skills", item.id); err != nil {
			return compiled, err
		}
		skillPaths = append(skillPaths, item.root)
		if err := replaceRelativeSymlink(filepath.Join(bindingRoot, "skills", item.id), filepath.Join("..", "..", "..", "skills", item.id)); err != nil {
			return compiled, err
		}
	}
	// Repository-local MCP configuration is intentionally not discovered. The
	// Agent definition is the sole allowlist for tools in unattended runs.
	mergedMCP := mergeMCPServers(assets.MCPServers, nil)
	if strings.TrimSpace(options.GateResultPath) != "" {
		gateServer, err := materializeGateMCP(workspace, configRoot, filepath.Join(".agentflow", "config", agentID, "gate-mcp"), options.GateResultPath, driver)
		if err != nil {
			return compiled, err
		}
		mergedMCP = append(mergedMCP, gateServer)
	}
	if options.BrowserMCP != nil {
		mergedMCP = append(mergedMCP, *options.BrowserMCP)
	}
	compiled.HasMCP = len(mergedMCP) > 0
	if hint := mcpUsageHint(ex.Kind, mergedMCP, lang); hint != "" {
		content = append(content, []byte("\n"+hint+browserUsageHint(mergedMCP, lang))...)
		if err := os.WriteFile(agentSystemPath, content, 0o600); err != nil {
			return compiled, err
		}
	}
	if err := materializeMCPDefinitions(workspace, bindingRoot, mergedMCP); err != nil {
		return compiled, err
	}
	runtimeMCP := prepareMCPServersForDriver(mergedMCP, driver)
	entries, err := mcpConfigEntries(runtimeMCP)
	if err != nil {
		return compiled, err
	}
	mcpRaw, _ := json.MarshalIndent(map[string]any{"mcpServers": entries}, "", "  ")
	if err := os.WriteFile(filepath.Join(configRoot, "mcp.json"), mcpRaw, 0o600); err != nil {
		return compiled, err
	}
	if err := replaceRelativeSymlink(filepath.Join(agentRoot, "mcp.json"), filepath.Join("..", "config", agentID, "mcp.json")); err != nil {
		return compiled, err
	}
	provider := providerForKind(ex.Kind)
	err = provider.Materialize(&providerMaterializeContext{
		Workspace: workspace, AgentID: agentID, AgentRel: agentRel, RuntimeRel: runtimeRel,
		ConfigRoot: configRoot, AgentRoot: agentRoot, Content: content, SkillPaths: skillPaths,
		MCPServers: runtimeMCP, GateMCP: strings.TrimSpace(options.GateResultPath) != "",
		Assets: assets, Compiled: &compiled,
	})
	return compiled, err
}

// materializeAgentRules writes each rule into the shared .agentflow/rules
// catalog, links it from the Agent's bindings, and returns the rule sections
// for agent-system.md. Rules are sorted in place by descending priority.
func materializeAgentRules(workspace, bindingRoot string, rules []domain.RuleDefinition) ([]string, error) {
	sort.Slice(rules, func(i, j int) bool { return rules[i].Priority > rules[j].Priority })
	var lines []string
	for _, v := range rules {
		ruleID := safeID(v.ID)
		if ruleID == "" {
			return nil, fmt.Errorf("rule id is required")
		}
		ruleFile := filepath.Join(workspace, ".agentflow", "rules", ruleID+".md")
		if err := writeManagedFile(workspace, ruleFile, []byte(v.Content), 0o600); err != nil {
			return nil, err
		}
		if err := replaceRelativeSymlink(filepath.Join(bindingRoot, "rules", ruleID+".md"), filepath.Join("..", "..", "..", "rules", ruleID+".md")); err != nil {
			return nil, err
		}
		lines = append(lines, "", "### "+v.Name, v.Content)
	}
	return lines, nil
}

// materializeMCPDefinitions writes each MCP server definition into the shared
// .agentflow/mcp catalog and links it from the Agent's bindings.
func materializeMCPDefinitions(workspace, bindingRoot string, servers []domain.MCPServerDefinition) error {
	for _, server := range servers {
		serverID := safeID(server.ID)
		if serverID == "" {
			return fmt.Errorf("MCP server id is required")
		}
		definition, _ := json.MarshalIndent(server, "", "  ")
		if err := writeManagedFile(workspace, filepath.Join(workspace, ".agentflow", "mcp", serverID+".json"), definition, 0o600); err != nil {
			return err
		}
		if err := replaceRelativeSymlink(filepath.Join(bindingRoot, "mcp", serverID+".json"), filepath.Join("..", "..", "..", "mcp", serverID+".json")); err != nil {
			return err
		}
	}
	return nil
}

func ensureDirectoryNoSymlink(path string, mode os.FileMode) error {
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("runtime path is not a real directory: %s", path)
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	return os.Mkdir(path, mode)
}

func reservedAgentID(id string) bool {
	switch id {
	case "skills", "rules", "mcp", "hooks", "config", "bindings", "runtime", "inputs", "isolation", "environment", "docker":
		return true
	default:
		return false
	}
}

func resetControlDirectory(workspace string, elements ...string) (string, error) {
	if len(elements) == 0 {
		return "", fmt.Errorf("missing AgentFlow control directory")
	}
	parent, err := EnsureControlDirectory(workspace, elements[:len(elements)-1]...)
	if err != nil {
		return "", err
	}
	name := elements[len(elements)-1]
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return "", fmt.Errorf("invalid AgentFlow control path segment %q", name)
	}
	target := filepath.Join(parent, name)
	root, rel, err := openWorkspacePath(workspace, target)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if info, err := root.Lstat(rel); err == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("managed path is not a real directory: %s", target)
		}
		if err := root.RemoveAll(rel); err != nil {
			return "", err
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := root.Mkdir(rel, 0o700); err != nil {
		return "", err
	}
	return target, nil
}

func replaceRelativeSymlink(path, target string) error {
	if filepath.IsAbs(target) {
		return fmt.Errorf("AgentFlow link target must be relative: %s", target)
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("Agent binding path is not a symlink: %s", path)
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Symlink(target, path)
}

// EnsureControlRoot validates the only repository-adjacent directory the
// control plane writes before the sandboxed executor starts.
func EnsureControlRoot(workspace string) error {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := ensureRootDirectory(root, ".agentflow"); err != nil {
		return err
	}
	return EnsureAgentFlowGitExcludes(workspace)
}

func ensureRootDirectory(root *os.Root, rel string) error {
	info, err := root.Lstat(rel)
	if os.IsNotExist(err) {
		err = root.Mkdir(rel, 0o700)
		if err == nil {
			return nil
		}
		if !os.IsExist(err) {
			return err
		}
		// Another worker may have created it after Lstat. Revalidate the winner;
		// an existing symlink or non-directory must still fail closed.
		info, err = root.Lstat(rel)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("runtime path is not a real directory: %s", rel)
	}
	return nil
}

// EnsureControlDirectory creates a directory below .agentflow while rejecting
// symlinks in every control-plane-owned path component. os.Root confines mkdir
// even if a sandbox replaces a checked ancestor before it is used.
func EnsureControlDirectory(workspace string, elements ...string) (string, error) {
	for _, element := range elements {
		if element == "" || element == "." || element == ".." || filepath.Base(element) != element {
			return "", fmt.Errorf("invalid AgentFlow control path segment %q", element)
		}
	}
	if err := EnsureControlRoot(workspace); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return "", err
	}
	defer root.Close()
	current := ".agentflow"
	if err := ensureRootDirectory(root, current); err != nil {
		return "", err
	}
	for _, element := range elements {
		current = filepath.Join(current, element)
		if err := ensureRootDirectory(root, current); err != nil {
			return "", err
		}
	}
	return filepath.Join(workspace, current), nil
}

func prepareRuntimeRoot(workspace, invocationID string) (string, error) {
	return resetControlDirectory(workspace, "runtime", invocationID)
}

func mergeMCPServers(assets, local []domain.MCPServerDefinition) []domain.MCPServerDefinition {
	merged := append([]domain.MCPServerDefinition{}, assets...)
	seen := map[string]bool{}
	for _, m := range merged {
		if m.ID != "" {
			seen[m.ID] = true
		}
	}
	for _, m := range local {
		if m.ID == "" || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		merged = append(merged, m)
	}
	for _, m := range assets {
		for _, alias := range mcpAliases(m) {
			if seen[alias] {
				continue
			}
			seen[alias] = true
			cp := m
			cp.ID = alias
			merged = append(merged, cp)
		}
	}
	return merged
}

func mcpAliases(m domain.MCPServerDefinition) []string {
	if m.Transport != "http" {
		return nil
	}
	key := strings.ToLower(m.ID + " " + m.URL)
	var out []string
	if m.ID == "gongfeng-delivery" || strings.Contains(key, "gongfeng") {
		out = append(out, "gongfeng")
	}
	return out
}

func mcpConfigEntries(servers []domain.MCPServerDefinition) (map[string]any, error) {
	out := map[string]any{}
	for _, m := range servers {
		if m.ID == "" {
			continue
		}
		entry := map[string]any{}
		if m.Transport == "http" {
			entry["type"] = "http"
			entry["url"] = m.URL
			headers, err := httpMCPHeaders(m)
			if err != nil {
				return nil, err
			}
			if len(headers) > 0 {
				entry["headers"] = headers
			}
		} else {
			entry["command"] = m.Command
			// Some MCP clients reject null for this optional field.
			if len(m.Args) > 0 {
				entry["args"] = m.Args
			}
			if cwd := MCPRuntimeWorkingDirectory(m); cwd != "" {
				entry["cwd"] = cwd
			}
			if env := resolveMap(m.Environment); len(env) > 0 {
				entry["env"] = env
			}
		}
		out[m.ID] = entry
	}
	return out, nil
}

// ResolveMCPHeaders expands ${secret:} placeholders in an HTTP MCP's Headers.
func ResolveMCPHeaders(m domain.MCPServerDefinition) (map[string]string, error) {
	return httpMCPHeaders(m)
}

func httpMCPHeaders(m domain.MCPServerDefinition) (map[string]string, error) {
	for k, v := range m.Headers {
		if strings.Contains(v, "${secret:") {
			if _, ok := resolveSecretString(v); !ok {
				return nil, fmt.Errorf("MCP %s header %s: ${secret:} is empty (put the Bearer token in this MCP's Headers JSON)", m.ID, k)
			}
		}
	}
	out := resolveMap(m.Headers)
	if _, ok := headerLookup(out, "X-Username"); !ok {
		if user := strings.TrimSpace(os.Getenv("AGENTFLOW_MCP_USERNAME")); user != "" {
			if out == nil {
				out = map[string]string{}
			}
			out["X-Username"] = user
		}
	}
	return out, nil
}

func headerLookup(headers map[string]string, name string) (string, bool) {
	for k, v := range headers {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return "", false
}

func mcpUsageHint(kind string, servers []domain.MCPServerDefinition, lang locale.Language) string {
	var ids []string
	hasGongfeng := false
	for _, m := range servers {
		if strings.TrimSpace(m.ID) != "" {
			ids = append(ids, m.ID)
		}
		if m.Transport != "http" {
			continue
		}
		key := strings.ToLower(m.ID + " " + m.URL)
		if m.ID == "gongfeng" || m.ID == "gongfeng-delivery" || strings.Contains(key, "gongfeng") {
			hasGongfeng = true
		}
	}
	if len(ids) == 0 {
		return ""
	}
	if lang == locale.Vietnamese {
		var b strings.Builder
		b.WriteString("## Cách dùng MCP\n\n")
		b.WriteString("Các công cụ MCP được nền tảng cấp cho node này theo danh sách cho phép của Agent: ")
		b.WriteString(strings.Join(ids, ", "))
		b.WriteString(". Bí danh: gongfeng-delivery=gongfeng.\n")
		b.WriteString(mcpDeliveryHintVietnamese(kind))
		b.WriteString("\nChỉ dựa vào danh sách công cụ gốc của CLI để xác định công cụ nào khả dụng; không suy đoán qua đối số `--mcp-config` hoặc biến môi trường (AGENTFLOW_MCP_CONFIG chỉ dành cho `agentflow mcp call`). Gọi công cụ trực tiếp. Không dùng curl gọi HTTP MCP gateway, không dùng Bash mcporter: nội dung JSON body và tham số có thể bị mất hoặc cắt ngầm. Không tiết lộ thông tin xác thực của MCP.\n")
		if hasGongfeng {
			b.WriteString("\n### Gongfeng: kiểm tra MR và Checkers\n")
			b.WriteString("Trạng thái commit mới là căn cứ xác thực; báo cáo review SUCCESS không đồng nghĩa mọi check đã đạt.\n")
			b.WriteString("1. Đọc mr-body.md, ghi project (group/repo), IID và head SHA.\n")
			b.WriteString("2. Dùng công cụ gốc `get_commit_combined_status` với SHA của HEAD hiện tại. Kiểm tra tối đa 20 lần, cách nhau 90 giây, đến khi các check bắt buộc kết thúc.\n")
			b.WriteString("3. Với check thất bại, đọc `search_merge_request_notes` qua các trang để đối chiếu góp ý. `get_review_intelligent_result` chỉ cung cấp ý kiến review, không chứng minh pipeline MR xanh.\n")
			b.WriteString("4. Tạo MR mới bằng `create_merge_request`; chỉ cập nhật MR hiện hữu của công việc này bằng `update_merge_request`; phản hồi bằng `create_merge_request_note`.\n")
			b.WriteString("Lỗi 401 hoặc no permission của check review tự động mà không có kết luận về mã nguồn được ghi SKIP_INFRA, không coi là lỗi nghiệp vụ.\n")
		}
		return b.String()
	}
	if lang == locale.English {
		hint := "## MCP tools\n\nEnabled tools for this node: " + strings.Join(ids, ", ") + ". Alias: gongfeng-delivery=gongfeng.\n"
		hint += "Find and call them in your CLI's native tool list. Availability depends on that list, not launch flags or environment variables. Do not call an HTTP MCP gateway with curl or expose its credentials.\n"
		if hasGongfeng {
			hint += `
### Gongfeng MR checks
Read mr-body.md for the project, IID, and head SHA. Use get_commit_combined_status for the actual HEAD and poll up to 20 times, 90 seconds apart, until required checks finish. For failed checks read search_merge_request_notes; get_review_intelligent_result supplies review feedback only. Use create_merge_request for a new MR, update_merge_request for the existing MR for this work, and create_merge_request_note for comments. Record automated review authentication errors without findings as SKIP_INFRA.
`
		}
		return hint
	}
	var b strings.Builder
	b.WriteString("## MCP 怎么用\n\n")
	b.WriteString("本节点的平台 MCP 配置已按 Agent allowlist 严格注入：")
	b.WriteString(strings.Join(ids, "、"))
	b.WriteString("。别名：gongfeng-delivery=gongfeng。\n")
	b.WriteString(mcpDeliveryHint(kind))
	b.WriteString("工具是否可用以当前工具列表为准，不要根据进程命令行有没有 `--mcp-config` 或环境变量推断（AGENTFLOW_MCP_CONFIG 只给 `agentflow mcp call` 用）。直接调原生工具。HTTP MCP 禁止用 curl 打网关，禁止 Bash mcporter：JSON body 容易丢，参数会被静默截断。\n")
	if hasGongfeng {
		b.WriteString("\n### 工蜂：看 MR / Checkers\n")
		b.WriteString("真值是 commit status，不是审查报告是否 SUCCESS。\n")
		b.WriteString("1. 读 mr-body.md，记下 project（group/repo）、iid、head SHA。\n")
		b.WriteString("2. 原生 `get_commit_combined_status`（sha=当前 HEAD）。这是 Checkers 列表。轮询最多 20 轮、间隔 90s，直到应等项终态。\n")
		b.WriteString("3. 失败项再 `search_merge_request_notes` 翻页对齐建议；`get_review_intelligent_result` 只表示审查意见，**不等于** MR审查 pipeline 绿。\n")
		b.WriteString("4. 创建 MR 用 `create_merge_request`；更新已有本轮 MR 才 `update_merge_request`；讨论区回评用 `create_merge_request_note`。\n")
		b.WriteString("自动代码审查类检查失败若是 401 / no permission 等鉴权错误且没有代码审查结论，记 SKIP_INFRA，不要当成业务缺陷打回。\n")
	}
	return b.String()
}

// mcpDeliveryHint tells the Agent where its CLI loads the MCP servers from.
// Only Claude Code and CodeBuddy take --mcp-config.
// mcpDeliveryHintVietnamese localizes only platform-authored CLI directions.
// Tool identifiers, flags, configuration paths and provider/user IDs stay raw.
func mcpDeliveryHintVietnamese(kind string) string {
	switch {
	case kind == "claude-code" || kind == "codebuddy":
		return "MCP đã được ghi vào `--mcp-config .agentflow/config/<agent>/mcp.json` và xuất hiện dưới dạng công cụ gốc (tên thường có dạng mcp__<server>__*)."
	case kind == "codex":
		return "MCP đã được cấp qua tham số khởi động Codex `-c mcp_servers.<server>.*` và xuất hiện dưới dạng công cụ gốc."
	case kind == AgentCLICursor:
		return "MCP đã được ghi vào `$HOME/" + agentCLIMCPPaths[kind] + "` mà Cursor CLI tự đọc (HOME là thư mục riêng được nền tảng cấp cho Agent). Cursor CLI không có `--mcp-config`; không thấy đường dẫn trên dòng lệnh là bình thường. Cursor gọi MCP theo dịch vụ và công cụ, tên thường ở dạng <server>-<tool> (ví dụ agentflow-gate-submit_gate_result). Nếu chưa thấy công cụ, hãy liệt kê công cụ của dịch vụ trước."
	case IsAgentCLI(kind):
		if rel := agentCLIMCPPaths[kind]; rel != "" {
			return "MCP đã được ghi vào `$HOME/" + rel + "` mà " + AgentCLILabel(kind) + " tự đọc (HOME là thư mục riêng của Agent); CLI này không dùng `--mcp-config` và hiển thị MCP dưới dạng công cụ gốc."
		}
	}
	return "MCP được nền tảng cấp theo cơ chế riêng của executor hiện tại và hiển thị dưới dạng công cụ gốc."
}

func mcpDeliveryHint(kind string) string {
	switch {
	case kind == "claude-code" || kind == "codebuddy":
		return "这些 MCP 已写入 `--mcp-config .agentflow/config/<agent>/mcp.json`，会以原生工具出现（名称常为 mcp__<server>__*）。"
	case kind == "codex":
		return "这些 MCP 已通过 Codex 启动参数 `-c mcp_servers.<server>.*` 注入，会以原生工具出现。"
	case kind == AgentCLICursor:
		return "这些 MCP 已写入 Cursor CLI 自己读取的 `$HOME/" + agentCLIMCPPaths[kind] + "`（HOME 是平台为本 Agent 准备的私有目录）；Cursor CLI 没有 `--mcp-config` 参数，命令行里看不到属于正常情况。Cursor 按「服务 + 工具」调用 MCP，工具列表里名称形如 <server>-<tool>（例如 agentflow-gate-submit_gate_result）；没直接看到时先列出该服务的工具再调用。"
	case IsAgentCLI(kind):
		if rel := agentCLIMCPPaths[kind]; rel != "" {
			return "这些 MCP 已写入 " + AgentCLILabel(kind) + " 自己读取的 `$HOME/" + rel + "`（HOME 是平台为本 Agent 准备的私有目录），该 CLI 不使用 `--mcp-config` 参数，会以原生工具出现。"
		}
	}
	return "这些 MCP 已按当前执行器的原生方式注入，会以原生工具出现。"
}

var secretPlaceholder = regexp.MustCompile(`\$\{secret:([^}]+)\}`)

func resolveMap(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		resolved, ok := resolveSecretString(v)
		if !ok {
			continue
		}
		out[k] = resolved
	}
	return out
}

// resolveSecretString expands ${secret:NAME} anywhere in the value using the
// process environment. Headers are often "Bearer ${secret:FOO}", not just
// "${secret:FOO}". Empty or unresolved placeholders are omitted so mcp.json
// never ships the literal ${secret:...} string (that 401s mcpgw).
func resolveSecretString(value string) (string, bool) {
	if !strings.Contains(value, "${secret:") {
		return value, true
	}
	missing := false
	resolved := secretPlaceholder.ReplaceAllStringFunc(value, func(match string) string {
		parts := secretPlaceholder.FindStringSubmatch(match)
		if len(parts) < 2 {
			missing = true
			return ""
		}
		actual := strings.TrimSpace(os.Getenv(parts[1]))
		if actual == "" {
			missing = true
			return ""
		}
		return actual
	})
	if missing || strings.Contains(resolved, "${secret:") {
		return "", false
	}
	return resolved, true
}
