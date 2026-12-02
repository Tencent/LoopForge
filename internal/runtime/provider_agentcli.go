package runtime

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"agentflow/internal/domain"
)

// agentCLIProvider runs one of the agent CLIs (AgentCLIKinds) in its native
// headless mode. The role's MCP servers go into the CLI's own configuration
// inside a per-Agent private HOME; ApplyAgentCLICredential adds the model configuration
// and the user's key there at launch.
type agentCLIProvider struct{ baseProvider }

func newAgentCLIProvider(kind string) agentCLIProvider {
	return agentCLIProvider{baseProvider{kind: kind, parser: protocolTranslated, adapter: "agent-cli-stream-v1"}}
}

func (p agentCLIProvider) Materialize(ctx *providerMaterializeContext) error {
	entries, err := mcpConfigEntries(ctx.MCPServers)
	if err != nil {
		return err
	}
	name := AgentCLIPrivateHomeKey(p.kind, ctx.AgentID)
	if _, err := EnsureControlDirectory(ctx.Workspace, "private-home", name); err != nil {
		return err
	}
	if err := WriteAgentCLIMCPConfig(p.kind, WorkspaceAgentCLIHome(ctx.Workspace, name), entries, AgentCLIMCPOptions{}); err != nil {
		return err
	}
	ctx.Compiled.SystemPrompt = string(ctx.Content)
	return nil
}

// agentCLINativeSystemPrompt marks CLIs that load the system prompt file
// themselves; the others receive it ahead of the task.
func agentCLINativeSystemPrompt(kind string) bool {
	return kind == AgentCLIOpenCode || kind == AgentCLIPi
}

// AgentCLITaskPrompt prefixes the system prompt for CLIs without a system
// prompt option. An oversized prompt is referenced by path instead.
func AgentCLITaskPrompt(system, systemFile, task string) string {
	system = strings.TrimSpace(system)
	if system == "" {
		return task
	}
	if len(system)+len(task) > maxArgvPromptBytes && systemFile != "" {
		return "先完整阅读并严格遵守 `" + systemFile + "` 中的系统指令，然后完成下面的任务。\n\n" + task
	}
	return "<system_instructions>\n" + system + "\n</system_instructions>\n\n" + task
}

func newAgentCLISessionID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func (p agentCLIProvider) Prepare(in providerInvocation) (CommandSpec, error) {
	systemFile := ""
	if in.Compiled.AgentRoot != "" {
		systemFile = filepath.ToSlash(filepath.Join(in.Compiled.AgentRoot, "agent-system.md"))
	}
	command := AgentCLICommand(p.kind, AgentCLICommandOptions{
		Binary: in.Executor.Binary, Model: in.Executor.Model, Effort: in.Executor.Effort,
		Resume: in.Options.ResumeSessionID, Prompt: positionalPrompt(in),
		SystemPrompt: in.Compiled.SystemPrompt, SystemPromptFile: systemFile, Extra: in.Executor.Args,
		RunnerLogin: in.Options.RunnerLogin,
	})
	command.CredentialBindings = []CredentialBinding{BindAgentCLI, BindGit, BindMCP}
	command.PrivateHome = true
	command.PrivateHomeKey = AgentCLIPrivateHomeKey(p.kind, in.Compiled.AgentID)
	return command, nil
}

// AgentCLICommandOptions describes one headless agent CLI turn.
type AgentCLICommandOptions struct {
	Binary, Model, Effort string
	// Resume is the CLI's own session ID to continue; empty starts one.
	Resume string
	Prompt string
	// ImagePaths are already staged in the conversation's attachment directory.
	ImagePaths []string
	// Historical images remain available through the session journal or path.
	ImageInput bool
	// SystemPrompt is the system prompt body; SystemPromptFile is the same
	// text as a path the process can read.
	SystemPrompt, SystemPromptFile string
	Extra                          []string
	// Chat runs the CLI for AI 对话 on the control plane: MCP tools stay
	// available, shell, file writes and web access do not. The MCP
	// configuration (WriteAgentCLIMCPConfig ReadOnly) completes the policy.
	Chat        bool
	Workspace   bool
	RunnerLogin bool
	// MCPOnly is a call that needs no built-in tool (approval review, run
	// eval, title, Bot reply, SOP report): Kiro CLI trusts only the
	// MCPServers, so headless it cancels every other call. Other CLIs ignore it.
	MCPOnly bool
	// ReadRoots adds Kiro CLI's read-only file tools (read, grep, glob) to
	// MCPOnly, confined to these directories (AgentCLIOptions.ReadRoots):
	// requirement clarification reads the checked-out code and reports
	// through MCP, and needs no shell, write, web or sub-agent tool.
	ReadRoots []string
	// AgentFile is Kimi Code's chat agent definition (WriteKimiChatAgent).
	AgentFile string
	// MCPServers are the configured MCP server IDs; Kiro CLI trusts them by
	// name in AI 对话 (it cannot trust all MCP tools at once).
	MCPServers []string
	// CursorACP keeps a resumed Cursor session on its original transport.
	CursorACP bool
}

// AgentCLICommand builds the command for an agent CLI turn; the caller adds
// credential bindings and the HOME policy.
func AgentCLICommand(kind string, o AgentCLICommandOptions) CommandSpec {
	command, _ := agentCLICommand(kind, o, nil)
	return command
}

// AgentCLIConversationInput holds prompt data handled by the caller or staged
// as a native attachment for the duration of one conversation turn.
type AgentCLIConversationInput struct {
	ACPPrompt  *string
	root       string
	dir        string
	paths      []string
	promptFile string
}

func (i *AgentCLIConversationInput) Close() {
	if i.dir != "" {
		_ = os.RemoveAll(i.dir)
	}
}

// StageAgentCLIConversationCommand prepares the native command and any
// long-prompt input the caller must drive or clean up after execution.
func StageAgentCLIConversationCommand(root, kind string, o AgentCLICommandOptions) (CommandSpec, *AgentCLIConversationInput, error) {
	input := &AgentCLIConversationInput{root: root}
	command, err := agentCLICommand(kind, o, input)
	if err != nil {
		input.Close()
		return CommandSpec{}, nil, err
	}
	return command, input, nil
}

func (i *AgentCLIConversationInput) stageText(prompt string, limit int) error {
	parent := filepath.Join(i.root, conversationPromptInputDir)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	var err error
	i.dir, err = os.MkdirTemp(parent, "turn-")
	if err != nil {
		return err
	}
	for len(prompt) > 0 {
		end := ConversationTextChunkLen(prompt, limit, i.root)
		path := filepath.Join(i.dir, "prompt-"+strconv.Itoa(len(i.paths)+1)+".md")
		if err := os.WriteFile(path, []byte(prompt[:end]), 0o600); err != nil {
			return err
		}
		i.paths = append(i.paths, path)
		prompt = prompt[end:]
	}
	return nil
}

func agentCLICommand(kind string, o AgentCLICommandOptions, input *AgentCLIConversationInput) (CommandSpec, error) {
	binary := strings.TrimSpace(o.Binary)
	if binary == "" {
		binary = AgentCLIBinary(kind)
	}
	model := strings.TrimSpace(o.Model)
	effort := strings.TrimSpace(o.Effort)
	resume := strings.TrimSpace(o.Resume)
	prompt := o.Prompt
	// A chat session keeps the prompt of its first turn; LOOP invocations
	// are independent processes that each receive it.
	inline := !agentCLINativeSystemPrompt(kind) && !(o.Chat && kind == AgentCLIKimi)
	if inline && !(o.Chat && resume != "") {
		prompt = AgentCLITaskPrompt(o.SystemPrompt, o.SystemPromptFile, prompt)
	}
	stage := input
	if kind == AgentCLIKiro && o.MCPOnly && len(o.ReadRoots) == 0 {
		// No read tool to open a staged file: keep the prompt on argv.
		stage = nil
	}
	promptArgs, stdin, err := agentCLIPromptInput(kind, prompt, stage, o.CursorACP)
	if err != nil {
		return CommandSpec{}, err
	}
	extra := append([]string{}, o.Extra...)
	var argv []string
	acp := input != nil && input.ACPPrompt != nil
	readOnly := o.Chat && !o.Workspace
	options := AgentCLIOptions{Model: model, Effort: effort, ReadOnly: readOnly}
	if input != nil {
		options.PromptFile = input.promptFile
	}
	switch kind {
	case AgentCLIOpenCode, AgentCLIPi, AgentCLIKimi, AgentCLIDeepSeek:
		options.ImageInput = o.ImageInput || len(o.ImagePaths) > 0
	}
	switch kind {
	case AgentCLIOpenCode:
		argv = []string{binary, "run", "--format", "json", "--thinking"}
		if model != "" {
			argv = append(argv, "-m", "agentflow/"+model)
		}
		if resume != "" {
			argv = append(argv, "-s", resume)
		}
		if effort != "" {
			argv = append(argv, "--variant", effort)
		}
		options.SystemPromptFile = o.SystemPromptFile
		argv = append(argv, extra...)
		if len(o.ImagePaths) > 0 {
			for _, path := range o.ImagePaths {
				argv = append(argv, "--file", path)
			}
			// --file accepts an array. Keep the prompt out of that array.
			argv = append(argv, "--")
		}
		argv = append(argv, promptArgs...)
	case AgentCLICursor:
		// Chat relies on the deny rules of .cursor/cli-config.json; --force
		// still approves the MCP tools.
		argv = []string{binary, "-p", "--output-format", "stream-json", "--stream-partial-output", "--trust", "--force", "--approve-mcps"}
		if acp {
			argv = []string{binary, "--trust", "--force", "--approve-mcps"}
		}
		if model != "" {
			// ApplyAgentCLICredential re-resolves this against the owner's
			// saved catalog, which only the credential carries.
			argv = append(argv, "--model", CursorModelID(model, effort, nil))
		}
		if resume != "" && !acp {
			argv = append(argv, "--resume", resume)
		}
		argv = append(append(argv, extra...), promptArgs...)
	case AgentCLIAntigravity:
		// Chat deny rules travel as --settings (ApplyAgentCLICredential);
		// they hold even with --dangerously-skip-permissions.
		argv = []string{binary, "--output-format", "stream-json", "--dangerously-skip-permissions", "--disable-slash-commands"}
		if family := agyClaudeFamily(model); o.RunnerLogin && family != "" && slices.Contains(AgyAccountModelEfforts(family), effort) {
			model, effort = family+"-"+effort, ""
		}
		if model != "" && AgyModelEfforts(model) == nil {
			effort = ""
		}
		if model != "" {
			argv = append(argv, "--model", agyModelForEffort(model, effort))
		}
		if effort != "" {
			argv = append(argv, "--effort", effort)
		}
		if resume != "" {
			argv = append(argv, "--conversation", resume)
		}
		argv = append(append(argv, extra...), promptArgs...)
	case AgentCLIKimi:
		argv = []string{binary, "--output-format", "stream-json"}
		if resume != "" {
			argv = append(argv, "-S", resume)
		}
		if o.AgentFile != "" && resume == "" {
			// The session keeps the agent, so resumed turns cannot pass it again.
			argv = append(argv, "--agent-file", o.AgentFile)
		}
		argv = append(append(argv, extra...), promptArgs...)
	case AgentCLIPi:
		session := resume
		if session == "" {
			session = newAgentCLISessionID()
		}
		argv = []string{binary, "--mode", "json", "--session-id", session}
		if model != "" {
			argv = append(argv, "--model", "agentflow/"+model)
		}
		if effort != "" {
			argv = append(argv, "--thinking", effort)
		}
		if o.SystemPromptFile != "" {
			argv = append(argv, "--append-system-prompt", o.SystemPromptFile)
		}
		if o.Chat {
			// Pi restores its last declared tool loadout from the journal when
			// --tools is omitted. Explicitly reset it on every mode handoff.
			tools := "read,codemode"
			if o.Workspace {
				tools = "read,bash,edit,write,codemode"
			}
			argv = append(argv, "--tools", tools)
		}
		if readOnly {
			argv = append(argv, "--exclude-tools", "bash,edit,write")
		}
		argv = append(argv, extra...)
		if len(o.ImagePaths) > 0 {
			for _, path := range o.ImagePaths {
				argv = append(argv, "@"+path)
			}
		}
		argv = append(argv, promptArgs...)
	case AgentCLIDeepSeek:
		mode := "danger-full-access"
		if readOnly {
			mode = "read-only"
		}
		argv = []string{binary, "--profile", "headless", "--json", "--permission-mode", mode, "--approval-policy", "never"}
		if resume != "" {
			argv = append(argv, "--session-id", resume)
		}
		argv = append(append(argv, extra...), promptArgs...)
	case AgentCLIZCode:
		disallowed := zcodeSOPDisallowedTools
		if readOnly {
			disallowed = zcodeChatDisallowedTools
		}
		argv = append([]string{binary}, promptArgs...)
		argv = append(argv, "--output-format", "stream-json", "--mode", "yolo", "--no-color", "--disallowed-tools", disallowed)
		if resume != "" {
			argv = append(argv, "--resume", resume)
		}
		for _, path := range o.ImagePaths {
			argv = append(argv, "--attach", path)
		}
		argv = append(argv, extra...)
	case AgentCLIKiro:
		// --v3 pins the engine: headless runs otherwise pick V2 or V3 from
		// flags and settings. Without --trust-workspace a repository's own
		// .kiro hooks, agents and MCP servers stay unloaded. Headless Kiro
		// cancels every call it does not trust, so AI 对话 trusts only the
		// read tools and the MCP servers; the PreToolUse hook
		// (InstallConversationApproval) still sees each call.
		// Headless kiro-cli only connects an MCP server it can name in
		// --trust-tools; the bare --trust-all-tools leaves a configured
		// mcp.json server unloaded (verified against kiro-cli 3.4.0: a
		// workspace turn then reports agentflow__*/workbench_tool_schema/
		// submit_assistant_reply unavailable and makes no gateway request), so
		// every chat mode names the session MCP server even when it trusts the
		// full built-in tool set a workspace turn needs. An SOP node keeps
		// --trust-all-tools (its role MCP servers are not the platform session).
		trust := "--trust-all-tools"
		mcpTrust := func(base []string) string {
			tools := append([]string{}, base...)
			for _, id := range o.MCPServers {
				if kiroServerIDRe.MatchString(id) {
					tools = append(tools, "@"+id)
				}
			}
			return "--trust-tools=" + strings.Join(tools, ",")
		}
		switch {
		case o.MCPOnly:
			// A call that needs no built-in tool (approval review, run eval,
			// title, Bot reply, SOP report), optionally with read-only file
			// tools for requirement clarification.
			var base []string
			if len(o.ReadRoots) > 0 {
				options.ReadRoots = o.ReadRoots
				if input != nil && input.dir != "" {
					// A staged long prompt must stay readable.
					options.ReadRoots = append(append([]string{}, o.ReadRoots...), input.dir)
				}
				base = []string{"read", "grep", "glob"}
			}
			trust = mcpTrust(base)
		case readOnly:
			// 平台模式 AI 对话：只读文件工具 + MCP 服务。disclose_context loads a
			// skill, invoke_sub_agent dispatches a role; a sub-agent's own calls
			// still pass this policy and the hook.
			trust = mcpTrust([]string{"read", "grep", "glob", "disclose_context", "invoke_sub_agent"})
		case o.Workspace:
			// 工作区模式是完整的编码 agent：@builtin 信任全部内置工具（含
			// web_fetch/web_search，以及 Kiro 以后新增的工具，无需维护清单），
			// 同时点名每个 MCP 服务。必须经由 --trust-tools 点名 MCP：headless
			// kiro-cli 只会连接能在 --trust-tools 里点到的 MCP 服务，裸
			// --trust-all-tools 会让平台会话网关在沙箱里不被加载（见上面的注释），
			// 而 @builtin + @server 与平台/澄清模式加载 MCP 的形式一致。平台写入
			// 仍以草稿等待人工确认（网关目录与草稿流程保证），与此处的信任范围无关。
			trust = mcpTrust([]string{"@builtin"})
		}
		argv = []string{binary, "chat", "--v3", "--no-interactive", "--output-format", "stream-json", trust}
		if model != "" {
			argv = append(argv, "--model", model)
		}
		if effort != "" {
			argv = append(argv, "--effort", effort)
		}
		if resume != "" {
			argv = append(argv, "--resume-id", resume)
		}
		argv = append(append(argv, extra...), promptArgs...)
	}
	return CommandSpec{Argv: argv, Stdin: stdin, Provider: kind, AgentCLI: options}, nil
}

func agentCLIPromptInput(kind, prompt string, input *AgentCLIConversationInput, cursorACP bool) ([]string, io.Reader, error) {
	long := !PromptFitsArgv(len(prompt))
	if kind == AgentCLICursor && input != nil && (long || cursorACP) {
		input.ACPPrompt = &prompt
		return []string{"acp"}, nil, nil
	}
	if long {
		switch kind {
		case AgentCLIOpenCode, AgentCLIPi, AgentCLIDeepSeek:
			return nil, strings.NewReader(prompt), nil
		case AgentCLIAntigravity:
			if input != nil {
				message, _ := json.Marshal(map[string]any{
					"event": "user", "message": map[string]string{"content": prompt},
				})
				return []string{"--input-format", "stream-json"}, bytes.NewReader(append(message, '\n')), nil
			}
		case AgentCLIZCode:
			if input != nil {
				// ZCode previews files above its per-file token budget.
				if err := input.stageText(prompt, 16<<10); err != nil {
					return nil, nil, err
				}
				args := []string{"--prompt", "The text attachments contain the user request in order. Respond to the full request."}
				for _, path := range input.paths {
					args = append(args, "--attach", path)
				}
				return args, nil, nil
			}
		case AgentCLIKiro:
			// Fork: Kiro CLI takes the prompt only on argv. Stage it as one
			// file and reference it; its read tool pages through the file.
			// An MCPOnly call without read tools keeps the prompt on argv
			// (agentCLICommand passes no input); ReadRoots gain the file.
			if input != nil {
				if err := input.stageText(prompt, len(prompt)); err != nil {
					return nil, nil, err
				}
				return []string{"先用 read 工具（不要使用 shell）完整阅读 `" + input.paths[0] + "`：文件很长，请按 offset/limit 分段读取直到文件末尾，其中包含系统指令、对话上下文与本轮任务；读完后完成其中的任务。不要等待更多输入。"}, nil, nil
			}
		case AgentCLIKimi:
			if input != nil {
				if err := input.stageText(prompt, len(prompt)); err != nil {
					return nil, nil, err
				}
				input.promptFile = input.paths[0]
				return []string{"-p", "The <user_request> block contains the original user request. Respond to it."}, nil, nil
			}
		}
	}
	switch kind {
	case AgentCLIAntigravity, AgentCLIKimi:
		return []string{"-p", prompt}, nil, nil
	case AgentCLIZCode:
		return []string{"--prompt", prompt}, nil, nil
	default:
		return []string{prompt}, nil, nil
	}
}

// AgyModelEfforts returns the separate effort choices for Gemini API models.
func AgyModelEfforts(model string) []string {
	model, _ = SplitAgyModelEffort(strings.TrimSpace(model))
	switch model {
	case "gemini-4-neon", "gemini-4-hydrogen":
		return []string{"low", "medium", "high", "xhigh"}
	case "gemini-4-carbon", "gemini-4-argon", "gemini-3.8-flash", "gemini-3.7-flash", "gemini-3.6-flash":
		return []string{"low", "medium", "high"}
	case "gemini-3.1-pro", "gemini-3.1-pro-preview":
		return []string{"low", "high"}
	}
	if strings.HasPrefix(model, "gemini-") && !strings.HasPrefix(model, "gemini-pro-orchestrator") {
		return domain.ExecutorEffortLevels[AgentCLIAntigravity]
	}
	return nil
}

// agyModelForEffort replaces the effort suffix of an Antigravity model ID
// (gemini-3.8-flash-medium) with the requested effort: agy rejects a model
// whose suffix differs from --effort.
func agyModelForEffort(model, effort string) string {
	if effort == "" {
		return model
	}
	if base, existing := SplitAgyModelEffort(model); existing != "" {
		return base + "-" + effort
	}
	return model
}

// kimiChatDisallowedTools are Kimi Code's tools that act outside the chat's
// MCP gateway or spawn further agents.
var kimiChatDisallowedTools = []string{"Bash", "Edit", "Write", "FetchURL", "WebSearch", "Agent", "AgentSwarm", "CronCreate", "CronDelete", "CronList", "TaskOutput", "TaskStop", "WaitFor"}

// WriteKimiChatAgent writes the Kimi Code agent definition for AI 对话: the
// system prompt as its body and the chat's tool restrictions.
func WriteKimiChatAgent(path, systemPrompt string) error {
	return WriteKimiConversationAgent(path, systemPrompt, true)
}

func WriteKimiConversationAgent(path, systemPrompt string, readOnly bool) error {
	body := strings.TrimSpace(systemPrompt)
	if body == "" {
		body = "You are the AgentFlow assistant."
	}
	denied := ""
	if readOnly {
		denied = strings.Join(kimiChatDisallowedTools, ", ")
	}
	content := "---\nname: agentflow-chat\ndescription: Loopool AI 对话\ndisallowedTools: [" + denied + "]\n---\n" + body + "\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o600)
}

func (p agentCLIProvider) SandboxRequirements() SandboxRequirements {
	return SandboxRequirements{PrivateHome: true}
}
