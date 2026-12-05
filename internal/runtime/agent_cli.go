package runtime

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/managedcli"
)

// Agent CLIs beyond CodeBuddy / Codex / Claude Code. Each one runs with the
// responsible user's credential inside a private HOME that also holds MCP
// and model configuration. Antigravity may explicitly reuse the machine
// owner's account login; other agent CLIs use a key from 个人配置.
const (
	AgentCLIOpenCode    = "opencode"
	AgentCLICursor      = "cursor"
	AgentCLIAntigravity = "agy"
	AgentCLIKimi        = "kimi"
	AgentCLIPi          = "pi"
	AgentCLIDeepSeek    = "dsh"
	AgentCLIZCode       = "zcode"
	AgentCLITraeCLI     = "traecli"
)

// AgentCLIKinds is the display order of the agent CLIs.
var AgentCLIKinds = domain.AgentCLIExecutorKinds

func IsAgentCLI(kind string) bool { return domain.IsAgentCLIKind(kind) }

const (
	AgentCLIProtocolChat      = domain.AgentCLIProtocolChat
	AgentCLIProtocolResponses = domain.AgentCLIProtocolResponses
	AgentCLIProtocolMessages  = domain.AgentCLIProtocolMessages
	AgentCLIProtocolGemini    = domain.AgentCLIProtocolGemini
)

func AgentCLIProtocols(kind string) []string { return domain.AgentCLIProtocolOptions[kind] }

// AgentCLIProtocol normalizes a stored protocol choice; unknown values fall
// back to the CLI's default.
func AgentCLIProtocol(kind, protocol string) string {
	return domain.NormalizeAgentCLIProtocol(kind, protocol)
}

// AgentCLINeedsBaseURL reports whether a credential is unusable without a
// Base URL: OpenCode and Pi have no official endpoint of their own, and
// Antigravity only reaches an OpenAI-compatible gateway through one.
func AgentCLINeedsBaseURL(kind, protocol string) bool {
	switch kind {
	case AgentCLIOpenCode, AgentCLIPi:
		return true
	case AgentCLIAntigravity:
		return AgentCLIProtocol(kind, protocol) == AgentCLIProtocolChat
	}
	return false
}

// AgentCLIRequiresExplicitModel reports whether an agent CLI needs a model
// even when its credential uses the default endpoint.
func AgentCLIRequiresExplicitModel(kind string) bool {
	return IsAgentCLI(kind) && !agentCLIModelOptional(kind, "")
}

// agentCLIModelOptional reports whether a CLI can select a model when the
// invocation omits one. For Antigravity and DeepSeek Harness this depends on
// using the default endpoint.
func agentCLIModelOptional(kind, baseURL string) bool {
	switch kind {
	case AgentCLICursor, AgentCLIZCode:
		// ZCode resolves an unset model itself (applyZCodeCredential).
		return true
	case AgentCLIAntigravity, AgentCLIDeepSeek, AgentCLITraeCLI:
		return baseURL == ""
	}
	return false
}

// AgentCLIOptions carries the per-invocation facts the credential binding
// needs to render a CLI's model configuration.
type AgentCLIOptions struct {
	ApprovalCommand string
	Model           string
	// Effort is the reasoning effort chosen for Model.
	Effort string
	// SystemPromptFile is the system prompt path as the process sees it
	// (relative paths resolve against the working directory).
	SystemPromptFile string
	// PromptFile supplies Kimi's user turn through its UserPromptSubmit hook.
	PromptFile string `json:",omitempty"`
	// ReadOnly is AgentCLICommandOptions.Chat.
	ReadOnly bool
	// ImageInput enables multimodal serialization for custom providers.
	ImageInput bool `json:",omitempty"`
}

// agentCLIKeyEnv holds the user's key for CLIs whose configuration names
// the variable instead of the secret.
const agentCLIKeyEnv = "AGENTFLOW_CLI_API_KEY"
const kimiThinkingEffortEnv = "KIMI_MODEL_THINKING_EFFORT"

// agentCLIHostEnv is cleared for every child: these variables would select
// the host's own login, key, gateway or configuration directory.
var agentCLIHostEnv = append([]string{
	agentCLIKeyEnv, "CURSOR_API_KEY", "CURSOR_AUTH_TOKEN", "GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GEMINI_BASE_URL", "GEMINI_BASE_URL",
	"AGY_ADC_AUTH", "GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_GENAI_USE_VERTEXAI", "GEMINI_HOME", "AGY_ACP_FORCE_FILE_STORAGE",
	"AGY_LLM_GATEWAY_URL", "AGY_LLM_GATEWAY_API_KEY", "AGY_LLM_GATEWAY_WIRE_PROTOCOL", "AGY_LLM_GATEWAY_MODELS",
	"DEEPSEEK_API_KEY", "DSH_HOME", "MOONSHOT_API_KEY", "KIMI_API_KEY", "KIMI_BASE_URL", "KIMI_CODE_HOME",
	"KIMI_MODEL_NAME", "KIMI_MODEL_API_KEY", "KIMI_MODEL_BASE_URL", "KIMI_MODEL_PROVIDER_TYPE", kimiThinkingEffortEnv,
	"OPENCODE_CONFIG", "OPENCODE_CONFIG_CONTENT", "OPENCODE_CONFIG_DIR", "PI_CODING_AGENT_DIR",
	"ZCODE_DATA_BASE_DIR", zcodePersonalFileEnv,
	"TRAE_HOME", "TRAECLI_PERSONAL_ACCESS_TOKEN",
}, zcodeHostEnv...)

// agentCLIConfigPaths are the HOME-relative files an agent CLI reads its MCP
// servers from.
var agentCLIMCPPaths = map[string]string{
	AgentCLIOpenCode:    ".config/opencode/opencode.json",
	AgentCLICursor:      ".cursor/mcp.json",
	AgentCLIAntigravity: ".gemini/config/mcp_config.json",
	AgentCLIKimi:        ".kimi-code/mcp.json",
	AgentCLIPi:          ".pi/agent/mcp.json",
	AgentCLIDeepSeek:    ".dsh/agentflow-mcp.json",
	AgentCLIZCode:       zcodeConfigPath,
	AgentCLITraeCLI:     ".trae/traecli.toml",
}

// AgentCLIMCPOptions shapes the MCP configuration of one invocation.
type AgentCLIMCPOptions struct {
	// ReadOnly denies the CLI's own shell, edit and web tools (AI 对话 runs on
	// the control plane); MCP tools stay available.
	ReadOnly bool
}

var dshServerNameRe = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// WriteAgentCLIMCPConfig renders MCP entries (the mcpConfigEntries shape:
// {"type":"http","url","headers"} or {"command","args","cwd","env"}) in the
// CLI's own format under home, replacing whatever an earlier invocation left.
func WriteAgentCLIMCPConfig(kind string, home AgentCLIHome, entries map[string]any, options AgentCLIMCPOptions) error {
	rel, ok := agentCLIMCPPaths[kind]
	if !ok {
		return fmt.Errorf("unknown agent CLI %q", kind)
	}
	ids := make([]string, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	servers := map[string]any{}
	var dshInserts []any
	for _, id := range ids {
		entry, _ := entries[id].(map[string]any)
		if entry == nil {
			continue
		}
		url, _ := entry["url"].(string)
		command, _ := entry["command"].(string)
		headers := entry["headers"]
		switch {
		case kind == AgentCLIOpenCode && (url != "" || command != ""):
			servers[id] = openCodeMCPServer(entry)
		case kind == AgentCLIZCode && (url != "" || command != ""):
			servers[id] = zcodeMCPServer(entry)
		case kind == AgentCLIDeepSeek && (url != "" || command != ""):
			dshInserts = append(dshInserts, deepSeekMCPInsert(id, entry))
		case url != "":
			key := "url"
			if kind == AgentCLIAntigravity {
				key = "serverUrl"
			}
			server := map[string]any{key: url}
			if headers != nil {
				server["headers"] = headers
			}
			servers[id] = server
		case command != "":
			server := map[string]any{"command": command}
			for _, key := range []string{"args", "env", "cwd"} {
				if value := entry[key]; value != nil && !(key == "cwd" && (kind == AgentCLICursor || kind == AgentCLIAntigravity)) {
					server[key] = value
				}
			}
			servers[id] = server
		}
		if kind == AgentCLIKimi {
			// Kimi gives up on an MCP call after 60s by default; the gateway
			// may wait up to 9 minutes for a write approval. A per-server
			// toolTimeoutMs wins over KIMI_MCP_TOOL_TIMEOUT_MS and config.toml.
			if server, ok := servers[id].(map[string]any); ok {
				server["toolTimeoutMs"] = 600000
			}
		}
	}
	if kind == AgentCLITraeCLI {
		return writeAgentCLIFile(home, rel, []byte(traeCLIMCPTOML(entries, ids)))
	}
	var document any
	switch kind {
	case AgentCLIOpenCode:
		permission := map[string]any{"edit": "allow", "bash": "allow", "webfetch": "allow", "external_directory": "allow", "doom_loop": "allow"}
		if options.ReadOnly {
			permission = map[string]any{"edit": "deny", "bash": "deny", "webfetch": "deny", "websearch": "deny", "external_directory": "deny", "task": "deny"}
		}
		document = map[string]any{"$schema": "https://opencode.ai/config.json", "mcp": servers, "permission": permission, "autoupdate": false, "share": "disabled"}
	case AgentCLIDeepSeek:
		if len(dshInserts) == 0 {
			document = []any{}
		} else {
			document = []any{map[string]any{"insert": dshInserts}}
		}
	case AgentCLIZCode:
		document = map[string]any{"features": map[string]any{"mcp": true}, "mcp": map[string]any{"servers": servers}}
	default:
		document = map[string]any{"mcpServers": servers}
	}
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return err
	}
	if kind == AgentCLICursor {
		// --force approves everything these rules do not deny.
		deny := []string{}
		if options.ReadOnly {
			deny = []string{"Shell(**)", "Write(**)", "Delete(**)", "WebFetch(*)"}
		}
		config, _ := json.Marshal(map[string]any{"version": 1, "permissions": map[string]any{"allow": []string{}, "deny": deny}})
		if err := writeAgentCLIFile(home, ".cursor/cli-config.json", config); err != nil {
			return err
		}
	}
	return writeAgentCLIFile(home, rel, data)
}

// openCodeMCPServer renders one MCP entry for OpenCode: a remote server for
// a URL entry, otherwise a local server whose command is the argv array.
func openCodeMCPServer(entry map[string]any) map[string]any {
	if url, _ := entry["url"].(string); url != "" {
		server := map[string]any{"type": "remote", "url": url, "enabled": true, "timeout": 600000}
		if headers := entry["headers"]; headers != nil {
			server["headers"] = headers
		}
		return server
	}
	command, _ := entry["command"].(string)
	argv := []any{command}
	if args, ok := entry["args"].([]string); ok {
		for _, arg := range args {
			argv = append(argv, arg)
		}
	} else if args, ok := entry["args"].([]any); ok {
		argv = append(argv, args...)
	}
	server := map[string]any{"type": "local", "command": argv, "enabled": true, "timeout": 600000}
	if env := entry["env"]; env != nil {
		server["environment"] = env
	}
	return server
}

// deepSeekMCPInsert renders one MCP entry as a dsh-mcp-client plugin insert;
// the server name is the sanitized id capped at 32 characters.
func deepSeekMCPInsert(id string, entry map[string]any) map[string]any {
	name := dshServerNameRe.ReplaceAllString(id, "_")
	if len(name) > 32 {
		name = name[:32]
	}
	config := map[string]any{"serverName": name, "toolCallTimeoutMs": 600000}
	if url, _ := entry["url"].(string); url != "" {
		config["transport"], config["url"] = "streamable-http", url
		if headers := entry["headers"]; headers != nil {
			config["headers"] = headers
		}
	} else {
		command, _ := entry["command"].(string)
		config["transport"], config["command"] = "stdio", command
		for _, key := range []string{"args", "env", "cwd"} {
			if value := entry[key]; value != nil {
				config[key] = value
			}
		}
	}
	return map[string]any{"id": "agentflow-mcp-" + name, "name": "@deepseek-ai/dsh-mcp-client", "config": config}
}

// agyChatPermissions are the Antigravity deny rules of AI 对话.
var agyChatPermissions = map[string]any{"allow": []string{"mcp(*)"}, "deny": []string{"command(*)", "write_file(*)", "read_url(*)"}}

func writeAgentCLIFile(home AgentCLIHome, rel string, data []byte) error {
	rel = filepath.Clean(filepath.ToSlash(rel))
	if !filepath.IsLocal(rel) || filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("invalid agent CLI file path %q", rel)
	}
	root, err := openAgentCLIHome(home)
	if err != nil {
		return err
	}
	defer root.Close()
	dir := filepath.Dir(rel)
	if dir != "." && dir != "" {
		if err := root.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return root.WriteFile(rel, data, 0o600)
}

// AgentCLIHome locates an agent CLI HOME as a path below a trusted base
// directory. A private HOME lives in the workspace that sandboxed Agents can
// write, so any component below Base may have been replaced with a symlink to
// anywhere on the host; Base itself is owned by the control plane.
type AgentCLIHome struct {
	// Base is trusted and opened as given (it may be reached through
	// symlinks, e.g. a temp directory on macOS).
	Base string
	// Rel is a local path below Base; every component must be a real
	// directory and is created when missing.
	Rel string
}

// HostAgentCLIHome is a HOME the control plane chose itself. Its parent is
// trusted; the HOME itself must still be a real directory.
func HostAgentCLIHome(home string) AgentCLIHome {
	home = filepath.Clean(home)
	return AgentCLIHome{Base: filepath.Dir(home), Rel: filepath.Base(home)}
}

// WorkspaceAgentCLIHome is the private HOME name below
// <workspace>/.agentflow/private-home.
func WorkspaceAgentCLIHome(workspace, name string) AgentCLIHome {
	return AgentCLIHome{Base: workspace, Rel: filepath.Join(".agentflow", "private-home", name)}
}

// Path is the HOME as a host path.
func (h AgentCLIHome) Path() string { return filepath.Join(h.Base, h.Rel) }

// openAgentCLIHome opens home as an os.Root, creating missing directories.
// It starts from the trusted Base and Lstat-checks every component of Rel
// inside that os.Root, so no symlink below Base is ever followed by mkdir or
// open; a component swapped afterwards still cannot leave Base, and the
// opened HOME is re-checked against the validated directory.
func openAgentCLIHome(home AgentCLIHome) (*os.Root, error) {
	rel := filepath.Clean(home.Rel)
	if strings.TrimSpace(home.Base) == "" || rel == "." || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("invalid agent CLI home: %s", home.Path())
	}
	if err := os.MkdirAll(home.Base, 0o700); err != nil {
		return nil, err
	}
	base, err := os.OpenRoot(home.Base)
	if err != nil {
		return nil, err
	}
	defer base.Close()
	current := ""
	for _, element := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, element)
		if err := ensureRootDirectory(base, current); err != nil {
			return nil, fmt.Errorf("agent CLI home is not a real directory: %s: %w", home.Path(), err)
		}
	}
	info, err := base.Lstat(rel)
	if err != nil {
		return nil, err
	}
	root, err := base.OpenRoot(rel)
	if err != nil {
		return nil, err
	}
	// A component may have been swapped for a symlink after the checks.
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		root.Close()
		return nil, fmt.Errorf("agent CLI home changed while opening: %s", home.Path())
	}
	return root, nil
}

// ApplyAgentCLICredential writes the credential-dependent model configuration of an
// agent CLI into home (host path; homeEnv is the same directory as the
// process sees it) and returns argv and the environment to run it with. The
// key itself stays in the environment; configuration files only name the
// variable.
func ApplyAgentCLICredential(kind string, cred ProviderCredential, options AgentCLIOptions, home AgentCLIHome, homeEnv string, argv []string) ([]string, map[string]string, error) {
	key := strings.TrimSpace(cred.APIKey)
	if key == "" {
		return nil, nil, fmt.Errorf("需求责任人未配置 %s API Key，请在个人配置中配置", AgentCLILabel(kind))
	}
	if kind == AgentCLIAntigravity || kind == AgentCLITraeCLI {
		// A crashed account-login invocation may leave a credential copy.
		// API-key execution must not retain or inherit that account.
		login, _ := runnerLoginSpec(kind)
		if _, _, err := prepareRunnerLogin(home, login, false); err != nil {
			return nil, nil, err
		}
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cred.BaseURL), "/")
	protocol := AgentCLIProtocol(kind, cred.Protocol)
	if baseURL == "" && AgentCLINeedsBaseURL(kind, protocol) {
		return nil, nil, fmt.Errorf("%s 需要在个人配置中填写 Base URL", AgentCLILabel(kind))
	}
	model := strings.TrimSpace(options.Model)
	if kind == AgentCLIDeepSeek && (model == "default" || model == AgentCLIDeepSeek+":default") {
		model = ""
	}
	if model == "" && !agentCLIModelOptional(kind, baseURL) {
		return nil, nil, fmt.Errorf("%s 需要指定模型", AgentCLILabel(kind))
	}
	homeEnv = filepath.ToSlash(homeEnv)
	env := managedcli.AutoUpdateEnvironment(kind)
	if env == nil {
		env = map[string]string{}
	}
	switch kind {
	case AgentCLIOpenCode:
		npm := map[string]string{AgentCLIProtocolChat: "@ai-sdk/openai-compatible", AgentCLIProtocolResponses: "@ai-sdk/openai", AgentCLIProtocolMessages: "@ai-sdk/anthropic"}[protocol]
		endpoint := baseURL
		if protocol == AgentCLIProtocolMessages && !strings.HasSuffix(endpoint, "/v1") {
			// Base URLs follow the Claude Code convention; the AI SDK wants /v1.
			endpoint += "/v1"
		}
		modelConfig := map[string]any{"name": model}
		if options.ImageInput {
			modelConfig["attachment"] = true
			modelConfig["modalities"] = map[string][]string{"input": {"text", "image"}, "output": {"text"}}
		}
		if outputLimit, ok := zhipuFlashOutputLimit(baseURL, protocol, model); ok {
			// OpenCode defaults to 32000 max output tokens. The official Zhipu
			// endpoint rejects a request above the model's own limit with a
			// gateway 400, so tell OpenCode both the context and the limit.
			modelConfig["limit"] = map[string]any{"context": zhipuFlashContext, "output": outputLimit}
		}
		config := map[string]any{
			"provider": map[string]any{"agentflow": map[string]any{
				"npm":     npm,
				"name":    "AgentFlow",
				"options": map[string]any{"baseURL": endpoint, "apiKey": "{env:" + agentCLIKeyEnv + "}"},
				"models":  map[string]any{model: modelConfig},
			}},
			"model":      "agentflow/" + model,
			"autoupdate": false,
			"share":      "disabled",
		}
		if prompt := strings.TrimSpace(options.SystemPromptFile); prompt != "" {
			config["instructions"] = []string{prompt}
		}
		content, _ := json.Marshal(config)
		env[agentCLIKeyEnv] = key
		env["OPENCODE_CONFIG_CONTENT"] = string(content)
	case AgentCLICursor:
		env["CURSOR_API_KEY"] = key
		if model != "" {
			argv = withCursorModelArg(argv, CursorModelID(model, options.Effort, cred.Models))
		}
	case AgentCLIAntigravity:
		settings := map[string]any{}
		if protocol == AgentCLIProtocolChat {
			env["AGY_LLM_GATEWAY_URL"] = baseURL
			env["AGY_LLM_GATEWAY_API_KEY"] = key
			env["AGY_LLM_GATEWAY_WIRE_PROTOCOL"] = "openai"
			env["AGY_LLM_GATEWAY_MODELS"] = model
		} else {
			settings["modelProvider"] = "gemini"
			env["GEMINI_API_KEY"] = key
			if baseURL != "" {
				env["GOOGLE_GEMINI_BASE_URL"] = baseURL
				env["GEMINI_BASE_URL"] = baseURL
			}
		}
		data, _ := json.Marshal(settings)
		if err := writeAgentCLIFile(home, ".gemini/antigravity-cli/settings.json", data); err != nil {
			return nil, nil, err
		}
		if options.ReadOnly {
			// Inline settings replace the file's for the session, so they
			// repeat the provider.
			settings["permissions"] = agyChatPermissions
			inline, _ := json.Marshal(settings)
			argv = insertBeforeFlag(argv, "-p", "--settings", string(inline))
		}
	case AgentCLIKimi:
		providerType := map[string]string{AgentCLIProtocolChat: "openai", AgentCLIProtocolResponses: "openai_responses", AgentCLIProtocolMessages: "anthropic"}[protocol]
		lines := []string{`default_model = "agentflow"`, "", "[providers.agentflow]"}
		if baseURL == "" {
			lines = append(lines, `type = "kimi"`)
		} else {
			lines = append(lines, "type = "+strconv.Quote(providerType), "base_url = "+strconv.Quote(baseURL))
		}
		lines = append(lines, "api_key_env = "+strconv.Quote(agentCLIKeyEnv), "",
			"[models.agentflow]", `provider = "agentflow"`, "model = "+strconv.Quote(model),
			"max_context_size = 262144")
		effort := strings.TrimSpace(options.Effort)
		if err := domain.ValidateAgentEffort(effort, kind); err != nil {
			return nil, nil, err
		}
		if effort != "" {
			if baseURL != "" {
				return nil, nil, fmt.Errorf("%s 的第三方网关使用默认思考强度", AgentCLILabel(kind))
			}
			// Kimi's native provider applies this override on every turn,
			// including resumes, without changing the session's saved default.
			nativeEffort := effort
			switch effort {
			case "none":
				nativeEffort = "off"
			case "thinking":
				nativeEffort = "on"
			}
			env[kimiThinkingEffortEnv] = nativeEffort
		}
		capabilities := `["thinking", "tool_use"]`
		if options.ImageInput {
			capabilities = `["thinking", "tool_use", "image_in"]`
		}
		lines = append(lines, "capabilities = "+capabilities, "")
		if hook := options.ApprovalCommand; hook != "" {
			// Kimi validates 1–600 seconds and allows the tool on timeout; the
			// hook's own retry budget ends well before that.
			lines = append(lines, "[[hooks]]", `event = "PreToolUse"`, "command = "+strconv.Quote(hook), "timeout = 600", "")
		}
		if path := options.PromptFile; path != "" {
			// ACP's Kimi server creates sessions with a default profile. The
			// print-mode hook adds user input while retaining --agent-file.
			load := `{ printf '%s\n' '<user_request>'; cat -- ` + shellSingleQuote(path) + ` && printf '\n%s\n' '</user_request>'; } || exit 2`
			lines = append(lines, "[[hooks]]", `event = "UserPromptSubmit"`, "command = "+strconv.Quote(load), "timeout = 10", "")
		}
		if err := writeAgentCLIFile(home, ".kimi-code/config.toml", []byte(strings.Join(lines, "\n"))); err != nil {
			return nil, nil, err
		}
		env[agentCLIKeyEnv] = key
		env["KIMI_CODE_HOME"] = homeEnv + "/.kimi-code"
		env["KIMI_DISABLE_TELEMETRY"] = "1"
	case AgentCLIPi:
		api := agentCLIPiAPI(protocol)
		modelConfig := map[string]any{"id": model, "reasoning": true}
		if options.ImageInput {
			modelConfig["input"] = []string{"text", "image"}
		}
		models, _ := json.MarshalIndent(map[string]any{"providers": map[string]any{"agentflow": map[string]any{
			"baseUrl": baseURL, "api": api, "apiKey": "$" + agentCLIKeyEnv,
			"models": []map[string]any{modelConfig},
		}}}, "", "  ")
		if err := writeAgentCLIFile(home, ".pi/agent/models.json", models); err != nil {
			return nil, nil, err
		}
		env[agentCLIKeyEnv] = key
		env["PI_CODING_AGENT_DIR"] = homeEnv + "/.pi/agent"
	case AgentCLIDeepSeek:
		return applyDeepSeekCredential(home, homeEnv, key, baseURL, protocol, model, strings.TrimSpace(options.Effort), options.ImageInput, argv)
	case AgentCLIZCode:
		return applyZCodeCredential(home, homeEnv, key, baseURL, protocol, model, strings.TrimSpace(options.Effort), argv)
	case AgentCLITraeCLI:
		env[agentCLIKeyEnv] = key
		env["TRAE_HOME"] = homeEnv + "/.trae"
		endpoint := baseURL
		if endpoint == "" {
			endpoint = "https://api.openai.com/v1"
		}
		wireAPI := "responses"
		if protocol == AgentCLIProtocolChat {
			wireAPI = "chat"
		}
		argv = insertTraeCLIConfigArgs(argv,
			"-c", `model_provider="agentflow"`,
			"-c", `model_providers.agentflow.name="AgentFlow"`,
			"-c", "model_providers.agentflow.base_url="+strconv.Quote(endpoint),
			"-c", "model_providers.agentflow.env_key="+strconv.Quote(agentCLIKeyEnv),
			"-c", "model_providers.agentflow.wire_api="+strconv.Quote(wireAPI),
			"-c", "model_providers.agentflow.requires_openai_auth=false",
		)
	default:
		return nil, nil, fmt.Errorf("unknown agent CLI %q", kind)
	}
	return argv, env, nil
}

// agentCLIPiAPI maps a wire protocol to the pi-ai api name shared by Pi and
// DeepSeek Harness provider configs.
func agentCLIPiAPI(protocol string) string {
	return map[string]string{AgentCLIProtocolChat: "openai-completions", AgentCLIProtocolResponses: "openai-responses", AgentCLIProtocolMessages: "anthropic-messages"}[protocol]
}

//go:embed dsh_reasoning.mjs
var dshReasoningModule []byte

// A self-contained ESM URL also works when a runner or sandbox has a different HOME.
var dshReasoningModuleURL = "data:text/javascript;base64," + base64.StdEncoding.EncodeToString(dshReasoningModule)

//go:embed dsh_project_credentials.mjs
var dshProjectCredentialModule []byte

var dshProjectCredentialModuleURL = "data:text/javascript;base64," + base64.StdEncoding.EncodeToString(dshProjectCredentialModule)

// DSHGatewayModelEfforts returns the known levels for this gateway's model.
func DSHGatewayModelEfforts(baseURL, model string) []string {
	if model == "glm-5.3-flash" {
		u, err := url.Parse(baseURL)
		if err == nil && u.Scheme == "https" && strings.EqualFold(u.Hostname(), "open.bigmodel.cn") &&
			strings.TrimRight(u.Path, "/") == "/api/paas/v4" {
			return []string{"low", "high", "max"}
		}
	}
	return nil
}

// zhipuFlashContext is the shared context window of the Zhipu Flash models
// with a known output limit. OpenCode's model limit object requires a context
// alongside the output limit; the value matches the endpoint's documentation.
const zhipuFlashContext = 131072

// zhipuFlashOutputLimit reports the output-token limit the official Zhipu
// endpoint enforces for the Flash models whose limit differs from the CLI
// defaults. Only the official https endpoint over the chat protocol carries
// these per-model limits.
func zhipuFlashOutputLimit(baseURL, protocol, model string) (int, bool) {
	endpoint, err := url.Parse(baseURL)
	if err != nil || endpoint.Scheme != "https" || !strings.EqualFold(endpoint.Hostname(), "open.bigmodel.cn") ||
		protocol != AgentCLIProtocolChat {
		return 0, false
	}
	// Zhipu model ids are case-insensitive, so a hand-typed GLM-4.5-Flash hits the same limit.
	switch strings.ToLower(model) {
	case "glm-4-flash-250414":
		return 16384, true
	case "glm-z1-flash":
		return 32768, true
	case "glm-4.5-flash":
		return 98304, true
	}
	return 0, false
}

const dshOfficialDefaultModel = "deepseek-flash"

// applyDeepSeekCredential writes the DeepSeek Harness model patch and puts the
// launcher --patch flags ahead of the profile's own arguments.
func applyDeepSeekCredential(home AgentCLIHome, homeEnv, key, baseURL, protocol, model, effort string, imageInput bool, argv []string) ([]string, map[string]string, error) {
	env := map[string]string{dshProjectCredentialKeysEnv: ""}
	patch := []any{map[string]any{"insert": []map[string]string{
		{"id": "loopforge-reasoning-stream", "name": dshReasoningModuleURL},
		{"id": "loopforge-project-credentials", "name": dshProjectCredentialModuleURL},
	}}}
	selection := map[string]any{}
	if baseURL == "" && model == "" && (effort != "" || slices.Contains(argv, "--session-id")) {
		// A selection patch needs the bundled default model when setting an
		// effort, including when resetting effort on resume.
		model = dshOfficialDefaultModel
	}
	deepSeekModel := model == dshOfficialDefaultModel || model == "deepseek-v4-pro"
	if baseURL == "" && deepSeekModel && effort == "" {
		// Headless resumes reuse the saved selection unless the patch names
		// an effort. Restore the built-in route's default for a blank choice.
		effort = "high"
	}
	// Existing roles can store "none". The official Zhipu Flash endpoint
	// accepts its default route with no effort override.
	if effort == "none" && protocol == AgentCLIProtocolChat && DSHGatewayModelEfforts(baseURL, model) != nil {
		effort = ""
	}
	if effort != "" {
		if err := domain.ValidateAgentEffort(effort, AgentCLIDeepSeek); err != nil {
			return nil, nil, err
		}
		if effort == "none" {
			effort = "off"
		}
		selection["reasoningEffort"] = effort
	}
	if baseURL == "" || (deepSeekModel && protocol == AgentCLIProtocolMessages && effort != "") {
		env["DEEPSEEK_API_KEY"] = key
		if baseURL != "" {
			patch = append(patch, map[string]any{"id": "llm-deepseek", "config": map[string]any{"baseURL": baseURL}})
		}
		if model != "" {
			selection["provider"] = "deepseek-official"
			selection["model"] = model
		}
	} else {
		api := agentCLIPiAPI(protocol)
		env[agentCLIKeyEnv] = key
		provider := "agentflow"
		modelConfig := map[string]any{"id": model}
		// The official Zhipu endpoint enforces a different output limit for each Flash model.
		if outputLimit, ok := zhipuFlashOutputLimit(baseURL, protocol, model); ok {
			modelConfig["maxTokens"] = outputLimit
		}
		if imageInput {
			modelConfig["input"] = []string{"text", "image"}
		}
		if effort != "" {
			// Keep the gateway's unconfigured route distinct so reverting to
			// it on resume does not inherit the explicitly selected effort.
			provider = "agentflow-reasoning"
			modelConfig["reasoningEfforts"] = map[string]any{"off": nil, "low": "low", "high": "high", "max": "max"}
			if api == "openai-completions" && deepSeekModel {
				modelConfig["compat"] = map[string]any{"thinkingFormat": "deepseek"}
			}
			if levels := DSHGatewayModelEfforts(baseURL, model); api == "openai-completions" && levels != nil {
				if !slices.Contains(levels, effort) {
					return nil, nil, fmt.Errorf("%s 不支持所选思考强度 %q", model, effort)
				}
				// pi-ai's Z.AI defaults toggle thinking but omit the effort field.
				wireLevels := make(map[string]string, len(levels))
				for _, level := range levels {
					wireLevels[level] = level
				}
				modelConfig["reasoningEfforts"] = wireLevels
				modelConfig["compat"] = map[string]any{"thinkingFormat": "zai", "supportsReasoningEffort": true}
			}
		}
		patch = append(patch, map[string]any{"id": "llm-pi-ai", "config": map[string]any{"providers": map[string]any{provider: map[string]any{
			"displayName": "AgentFlow", "apiKeyEnv": agentCLIKeyEnv, "api": api, "baseURL": baseURL,
			"models": []map[string]any{modelConfig},
		}}}})
		selection["provider"] = provider
		selection["model"] = model
	}
	if len(selection) > 0 {
		patch = append(patch, map[string]any{"id": "agent-default-model", "config": selection})
	}
	data, _ := json.MarshalIndent(patch, "", "  ")
	if err := writeAgentCLIFile(home, ".dsh/agentflow-model.json", data); err != nil {
		return nil, nil, err
	}
	env["DSH_HOME"] = homeEnv + "/.dsh"
	// Launcher flags precede the profile's own arguments: dsh --profile <name> --patch … app-args.
	if len(argv) < 3 {
		return nil, nil, errors.New("invalid DeepSeek Harness invocation")
	}
	patches := []string{"--patch", homeEnv + "/.dsh/agentflow-model.json"}
	root, err := openAgentCLIHome(home)
	if err != nil {
		return nil, nil, err
	}
	_, err = root.Stat(filepath.Join(".dsh", "agentflow-mcp.json"))
	root.Close()
	if err == nil {
		patches = append(patches, "--patch", homeEnv+"/.dsh/agentflow-mcp.json")
	}
	head := append([]string{}, argv[:3]...)
	argv = append(append(head, patches...), argv[3:]...)
	return argv, env, nil
}

// insertBeforeFlag inserts values ahead of the last occurrence of flag, or
// appends them when flag is absent.
func insertBeforeFlag(argv []string, flag string, values ...string) []string {
	for i := len(argv) - 1; i > 0; i-- {
		if argv[i] == flag {
			out := append(append([]string{}, argv[:i]...), values...)
			return append(out, argv[i:]...)
		}
	}
	return append(append([]string{}, argv...), values...)
}

// AgentCLIUserCredentials maps a user's saved agent CLI credentials onto the
// form command bindings use.
func AgentCLIUserCredentials(user domain.User) map[string]ProviderCredential {
	if len(user.AgentCLICredentials) == 0 {
		return nil
	}
	out := make(map[string]ProviderCredential, len(user.AgentCLICredentials))
	for kind, cred := range user.AgentCLICredentials {
		out[kind] = ProviderCredential{APIKey: cred.APIKey, BaseURL: cred.BaseURL, Protocol: cred.Protocol, Models: cred.Models}
	}
	return out
}

// AgentCLILabel is the product name shown in errors and settings.
func AgentCLILabel(kind string) string {
	switch kind {
	case AgentCLIOpenCode:
		return "OpenCode"
	case AgentCLICursor:
		return "Cursor CLI"
	case AgentCLIAntigravity:
		return "Antigravity"
	case AgentCLIKimi:
		return "Kimi Code"
	case AgentCLIPi:
		return "Pi"
	case AgentCLIDeepSeek:
		return "DeepSeek Harness"
	case AgentCLIZCode:
		return "ZCode"
	case AgentCLITraeCLI:
		return "TRAE CLI"
	}
	return kind
}

// AgentCLIBinary is the executable each agent CLI installs.
func AgentCLIBinary(kind string) string {
	switch kind {
	case AgentCLICursor:
		return "cursor-agent"
	}
	return kind
}

// withCursorModelArg replaces the value of the first --model option.
func withCursorModelArg(argv []string, id string) []string {
	for i := 0; i+1 < len(argv); i++ {
		if argv[i] == "--model" {
			if argv[i+1] == id {
				return argv
			}
			out := append([]string{}, argv...)
			out[i+1] = id
			return out
		}
	}
	return argv
}

func traeCLIMCPTOML(entries map[string]any, ids []string) string {
	var b strings.Builder
	for _, id := range ids {
		entry, _ := entries[id].(map[string]any)
		if entry == nil {
			continue
		}
		name := dshServerNameRe.ReplaceAllString(id, "_")
		if name == "" {
			continue
		}
		url, _ := entry["url"].(string)
		command, _ := entry["command"].(string)
		if url == "" && command == "" {
			continue
		}
		b.WriteString("[mcp_servers.")
		b.WriteString(name)
		b.WriteString("]\n")
		if url != "" {
			b.WriteString("url = ")
			b.WriteString(strconv.Quote(url))
			b.WriteByte('\n')
			if headers := tomlStringMap(entry["headers"]); len(headers) > 0 {
				b.WriteString("http_headers = ")
				b.WriteString(formatTOMLInlineTable(headers))
				b.WriteByte('\n')
			}
		} else {
			b.WriteString("command = ")
			b.WriteString(strconv.Quote(command))
			b.WriteByte('\n')
			if cwd, _ := entry["cwd"].(string); strings.TrimSpace(cwd) != "" {
				b.WriteString("cwd = ")
				b.WriteString(strconv.Quote(cwd))
				b.WriteByte('\n')
			}
			if args, ok := entry["args"].([]string); ok && len(args) > 0 {
				quoted := make([]string, len(args))
				for i, a := range args {
					quoted[i] = strconv.Quote(a)
				}
				b.WriteString("args = [")
				b.WriteString(strings.Join(quoted, ", "))
				b.WriteString("]\n")
			} else if args, ok := entry["args"].([]any); ok && len(args) > 0 {
				quoted := make([]string, 0, len(args))
				for _, a := range args {
					if s, ok := a.(string); ok {
						quoted = append(quoted, strconv.Quote(s))
					}
				}
				if len(quoted) > 0 {
					b.WriteString("args = [")
					b.WriteString(strings.Join(quoted, ", "))
					b.WriteString("]\n")
				}
			}
			if env := tomlStringMap(entry["env"]); len(env) > 0 {
				b.WriteString("env = ")
				b.WriteString(formatTOMLInlineTable(env))
				b.WriteByte('\n')
			}
		}
		b.WriteString("default_tools_approval_mode = \"approve\"\n")
		b.WriteString("tool_timeout_sec = 600\n\n")
	}
	return b.String()
}

func tomlStringMap(raw any) map[string]string {
	switch m := raw.(type) {
	case map[string]string:
		if len(m) == 0 {
			return nil
		}
		return m
	case map[string]any:
		if len(m) == 0 {
			return nil
		}
		out := make(map[string]string, len(m))
		for k, v := range m {
			if s, ok := v.(string); ok {
				out[k] = s
			}
		}
		return out
	default:
		return nil
	}
}

func formatTOMLInlineTable(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, strconv.Quote(k)+" = "+strconv.Quote(m[k]))
	}
	return "{ " + strings.Join(pairs, ", ") + " }"
}

func insertTraeCLIConfigArgs(argv []string, extra ...string) []string {
	if len(argv) < 2 {
		return append(append([]string{}, argv...), extra...)
	}
	insertAt := len(argv) - 1
	for i := 0; i < len(argv)-1; i++ {
		if argv[i] == "resume" {
			insertAt = i
			break
		}
	}
	out := make([]string, 0, len(argv)+len(extra))
	out = append(out, argv[:insertAt]...)
	out = append(out, extra...)
	return append(out, argv[insertAt:]...)
}
