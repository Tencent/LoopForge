package runtime

import (
	"agentflow/internal/domain"
	"agentflow/internal/observability"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

func upsertEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	found := false
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			if !found {
				out = append(out, prefix+value)
				found = true
			}
			continue
		}
		out = append(out, kv)
	}
	if !found {
		out = append(out, prefix+value)
	}
	return out
}

// missingCredential returns the error bindCommand reports when the
// responsible user has no key for binding. Kiro CLI uses its subscription
// login and never needs one.
func missingCredential(provider string, binding CredentialBinding, credentials RunCredentials) error {
	switch binding {
	case BindCodeBuddy:
		if strings.TrimSpace(credentials.CodeBuddy.APIKey) == "" {
			return fmt.Errorf("需求责任人未配置 CodeBuddy API Key，请在个人配置中配置")
		}
	case BindCodex:
		if strings.TrimSpace(credentials.Codex.APIKey) == "" {
			return fmt.Errorf("需求责任人未配置 Codex API Key，请在个人配置中配置")
		}
	case BindClaudeCode:
		if strings.TrimSpace(credentials.ClaudeCode.APIKey) == "" {
			return fmt.Errorf("需求责任人未配置 Claude Code API Key，请在个人配置中配置")
		}
	case BindAgentCLI:
		return agentCLIKeyMissing(provider, credentials.AgentCLI[provider])
	}
	return nil
}

// checkProviderCredential runs missingCredential for the key binding the
// provider's Prepare will request, using the credentials on the run sandbox.
// Sandboxes that carry no credentials bind them elsewhere and are skipped.
func checkProviderCredential(sb Sandbox, provider string) error {
	var credentials RunCredentials
	found := false
	for sb != nil && !found {
		if managed, ok := sb.(*managedSandbox); ok && managed != nil {
			managed.credentialsMu.RLock()
			credentials, found = managed.credentials, true
			managed.credentialsMu.RUnlock()
			break
		}
		unwrapper, ok := sb.(interface{ Unwrap() Sandbox })
		if !ok || unwrapper.Unwrap() == sb {
			break
		}
		sb = unwrapper.Unwrap()
	}
	if !found {
		return nil
	}
	return MissingProviderCredential(provider, credentials)
}

// MissingProviderCredential runs missingCredential for the key binding the
// executor kind's Prepare will request. The engine calls it before building
// a sandbox image, which can take minutes.
func MissingProviderCredential(kind string, credentials RunCredentials) error {
	provider := providerForKind(kind).Kind()
	binding := map[string]CredentialBinding{"codebuddy": BindCodeBuddy, "codex": BindCodex, "claude-code": BindClaudeCode}[provider]
	if slices.Contains(AgentCLIKinds, provider) {
		binding = BindAgentCLI
	}
	return missingCredential(provider, binding, credentials)
}

func bindCommand(ctx context.Context, sandbox Sandbox, workspace string, command CommandSpec, credentials RunCredentials) (CommandSpec, error) {
	if command.bindingsPrepared {
		return command, nil
	}
	bound := command
	bound.environment = make(map[string]string, len(command.environment)+16)
	for key, value := range command.environment {
		bound.environment[key] = value
	}
	// Known host credentials are cleared for every child by default. A provider
	// receives them only by explicitly requesting a controlled binding.
	bound.environment["CODEBUDDY_API_KEY"] = ""
	bound.environment["CODEBUDDY_BASE_URL"] = ""
	bound.environment["CODEBUDDY_INTERNET_ENVIRONMENT"] = ""
	bound.environment["AGENTFLOW_GIT_TOKEN"] = ""
	bound.environment["GH_TOKEN"] = ""
	bound.environment["GITHUB_TOKEN"] = ""
	bound.environment[workspaceGitBinsEnv] = ""
	for _, key := range workspaceGitSecretEnvironment {
		bound.environment[key] = ""
	}
	gitBinding := false
	for _, binding := range command.CredentialBindings {
		if binding == BindGit || binding == BindGitWorkspace {
			gitBinding = true
		}
	}
	if !gitBinding {
		bound.environment["GIT_CONFIG_COUNT"] = "1"
		bound.environment["GIT_CONFIG_KEY_0"] = "credential.helper"
		bound.environment["GIT_CONFIG_VALUE_0"] = ""
		bound.environment["GIT_CONFIG_GLOBAL"] = os.DevNull
		bound.environment["GIT_CONFIG_SYSTEM"] = os.DevNull
	}
	for _, key := range []string{"OPENAI_API_KEY", "CODEX_API_KEY", "OPENAI_BASE_URL", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY"} {
		bound.environment[key] = ""
	}
	if command.Provider == "codebuddy" {
		// Every conversation and workspace gets its own CLI home, and CodeBuddy
		// downloads its built-in plugin marketplaces (about 71 MB) into each one.
		// LoopForge writes skills and agents itself and installs no plugins.
		bound.environment["CODEBUDDY_SKIP_BUILTIN_MARKETPLACE"] = "1"
	}
	// Validate every private-home component before any credential binding can
	// write configuration. The sandbox may have replaced a parent with a symlink.
	if command.PrivateHome {
		provider := PrivateHomeName(command)
		hostHome, err := EnsureControlDirectory(workspace, "private-home", provider)
		if err != nil {
			return CommandSpec{}, fmt.Errorf("create private home: %w", err)
		}
		hostTmp, err := EnsureControlDirectory(workspace, "tmp", provider)
		if err != nil {
			return CommandSpec{}, fmt.Errorf("create private temp: %w", err)
		}
		if sandboxDriver(sandbox) == "docker" {
			bound.environment["HOME"] = filepath.ToSlash(filepath.Join("/workspace", ".agentflow", "private-home", provider))
			bound.environment["TMPDIR"] = filepath.ToSlash(filepath.Join("/workspace", ".agentflow", "tmp", provider))
		} else {
			bound.environment["HOME"] = hostHome
			bound.environment["TMPDIR"] = hostTmp
		}
		if command.Provider == "codex" || command.Provider == "claude-code" {
			dir, key := ".codex", "CODEX_HOME"
			if command.Provider == "claude-code" {
				dir, key = ".claude", "CLAUDE_CONFIG_DIR"
			}
			if _, err := EnsureControlDirectory(workspace, "private-home", provider, dir); err != nil {
				return CommandSpec{}, err
			}
			bound.environment[key] = filepath.ToSlash(filepath.Join(bound.environment["HOME"], dir))
		}
	}
	for _, binding := range command.CredentialBindings {
		switch binding {
		case BindCodeBuddy:
			// Clearing an endpoint restores CodeBuddy's official address for this edition.
			bound.environment["CODEBUDDY_API_KEY"] = strings.TrimSpace(credentials.CodeBuddy.APIKey)
			if err := missingCredential(command.Provider, binding, credentials); err != nil {
				return CommandSpec{}, err
			}
			bound.environment["CODEBUDDY_INTERNET_ENVIRONMENT"] = strings.TrimSpace(credentials.CodeBuddy.InternetEnvironment)
			bound.environment["CODEBUDDY_BASE_URL"] = strings.TrimSpace(credentials.CodeBuddy.BaseURL)
		case BindGit, BindGitWorkspace:
			if err := bindWorkspaceGitEnvironment(ctx, sandbox, workspace, bound.environment, credentials); err != nil {
				return CommandSpec{}, err
			}
			// A direct native command can resolve its executable before the
			// bound PATH takes effect. Launch the same Git shim as a shell would.
			if len(bound.Argv) > 0 && bound.Argv[0] == "git" && sandboxDriver(sandbox) != "docker" {
				httpBin, _, _ := strings.Cut(bound.environment[workspaceGitBinsEnv], string(os.PathListSeparator))
				if filepath.Base(httpBin) == workspaceGitHTTPBin {
					bound.Argv = append([]string{filepath.Join(httpBin, "git")}, bound.Argv[1:]...)
				}
			}
		case BindExtra:
			// Missing credentials export as empty strings on purpose: a child
			// must not inherit the AgentFlow host process's own value for a
			// variable the deployment routes through Extra credentials.
			for envName, credName := range command.ExtraCredentialEnv {
				bound.environment[envName] = credentials.Extra[credName]
				bound.credentialEnvKeys = append(bound.credentialEnvKeys, envName)
			}
		case BindFeishu:
			bindFeishuEnvironment(bound.environment, credentials.Feishu)
		case BindMCP:
			if err := bindMCPCallEnvironment(ctx, sandbox, workspace, bound.environment, credentials.MCPServers); err != nil {
				return CommandSpec{}, err
			}
			bound.Argv = BindMCPCallArgv(sandbox, bound.Argv)
		case BindCodex:
			bound.environment["CODEX_API_KEY"] = strings.TrimSpace(credentials.Codex.APIKey)
			if err := missingCredential(command.Provider, binding, credentials); err != nil {
				return CommandSpec{}, err
			}
			argv, err := CodexUserProviderArgv(bound.Argv, credentials.Codex.BaseURL)
			if err != nil {
				return CommandSpec{}, err
			}
			bound.Argv = argv
		case BindClaudeCode:
			if err := missingCredential(command.Provider, binding, credentials); err != nil {
				return CommandSpec{}, err
			}
			if !BindClaudeCodeCredential(bound.environment, credentials.ClaudeCode.APIKey, credentials.ClaudeCode.BaseURL) {
				return CommandSpec{}, fmt.Errorf("需求责任人未配置 Claude Code API Key，请在个人配置中配置")
			}
		case BindAgentCLI:
			var home AgentCLIHome
			homeEnv := bound.environment["HOME"]
			if command.PrivateHome {
				home = WorkspaceAgentCLIHome(workspace, PrivateHomeName(command))
			} else {
				homeEnv = command.environment["HOME"]
				if strings.TrimSpace(homeEnv) == "" {
					return CommandSpec{}, fmt.Errorf("%s 需要独立的 HOME 目录", AgentCLILabel(command.Provider))
				}
				home = HostAgentCLIHome(homeEnv)
			}
			options := command.AgentCLI
			driver := sandboxDriver(sandbox)
			options.Docker, options.Sandboxed = driver == "docker", driver != "local"
			argv, env, err := ApplyAgentCLICredential(command.Provider, credentials.AgentCLI[command.Provider], options, home, homeEnv, bound.Argv)
			if err != nil {
				return CommandSpec{}, err
			}
			bound.Argv = argv
			for _, key := range agentCLIHostEnv {
				bound.environment[key] = ""
			}
			for key, value := range env {
				bound.environment[key] = value
			}
		default:
			return CommandSpec{}, fmt.Errorf("unsupported credential binding %q", binding)
		}
	}
	if command.HookOutput != "" {
		bound.environment["AGENTFLOW_HOOK_OUTPUT"] = command.HookOutput
	}
	bindTelemetryEnvironment(bound.environment, command.Telemetry, command.Provider)
	return bound, nil
}

// bindTelemetryEnvironment points the child CLI's OpenTelemetry exporter at
// the AgentFlow collector and tags its spans with the run and node. A nil
// telemetry leaves env untouched.
func bindTelemetryEnvironment(env map[string]string, telemetry *InvocationOptions, provider string) {
	if telemetry == nil {
		return
	}
	runID, nodeID := telemetry.RunID, telemetry.NodeID
	env["AGENTFLOW_RUN_ID"] = runID
	env["AGENTFLOW_NODE_ID"] = nodeID
	switch provider {
	case "codebuddy":
		env["CODEBUDDY_CODE_ENABLE_TELEMETRY"] = "1"
	case "claude-code":
		env["CLAUDE_CODE_ENABLE_TELEMETRY"] = "1"
	}
	env["OTEL_TRACES_EXPORTER"] = "otlp"
	env["OTEL_EXPORTER_OTLP_PROTOCOL"] = "http/protobuf"
	env["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"] = observability.CollectorTracesURL()
	env["OTEL_LOG_TOOL_DETAILS"] = "1"
	attributes := fmt.Sprintf("agentflow.run_id=%s,agentflow.node_id=%s", runID, nodeID)
	if provider == "" {
		attributes += ",service.name=agentflow"
	} else {
		attributes += fmt.Sprintf(",agentflow.executor_kind=%s,service.name=agentflow-%s", provider, provider)
	}
	env["OTEL_RESOURCE_ATTRIBUTES"] = attributes
}

// CodexUserProviderArgv inserts a dedicated "agentflow_user" model provider
// before the final argv element (the prompt). An empty baseURL falls back to
// the OpenAI API. The key stays in the process environment as CODEX_API_KEY;
// only its variable name is written to argv, and the dedicated provider
// prevents a fallback to the host login. The input slice is not modified.
func CodexUserProviderArgv(argv []string, baseURL string) ([]string, error) {
	if len(argv) < 2 {
		return nil, fmt.Errorf("invalid Codex invocation")
	}
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	config := []string{
		"-c", `model_provider="agentflow_user"`,
		"-c", `model_providers.agentflow_user.name="User API"`,
		"-c", "model_providers.agentflow_user.base_url=" + strconv.Quote(baseURL),
		"-c", `model_providers.agentflow_user.env_key="CODEX_API_KEY"`,
		"-c", `model_providers.agentflow_user.wire_api="responses"`,
		"-c", "model_providers.agentflow_user.requires_openai_auth=false",
	}
	out := make([]string, 0, len(argv)+len(config))
	out = append(out, argv[:len(argv)-1]...)
	out = append(out, config...)
	return append(out, argv[len(argv)-1]), nil
}

// PrivateHomeName is the directory under .agentflow/private-home that a
// PrivateHome command runs with as HOME.
func PrivateHomeName(command CommandSpec) string {
	name := safeID(command.PrivateHomeKey)
	if name == "" {
		name = safeID(command.Provider)
	}
	if name == "" {
		name = "process"
	}
	return name
}

// AgentCLIPrivateHomeKey is the PrivateHomeKey of an agent CLI invocation:
// one HOME per CLI and Agent, so concurrent Agents keep their own MCP
// configuration and sessions.
func AgentCLIPrivateHomeKey(kind, agentID string) string {
	return safeID(kind + "-" + agentID)
}

// BindAgentCLICommand is the runner-side BindAgentCLI: it renders the agent
// CLI's configuration into the command's private HOME and returns argv with
// the environment (HOME and TMPDIR included) to run it with. Agent CLIs always
// run in that HOME, sandboxed or not, because their MCP configuration is there.
func BindAgentCLICommand(sandbox Sandbox, workspace string, command CommandSpec, cred ProviderCredential, argv []string) ([]string, map[string]string, error) {
	name := PrivateHomeName(command)
	_, homeEnv := privateHomePaths(sandbox, workspace, command)
	// Every level is Lstat-checked: the workspace is writable from the sandbox,
	// so .agentflow, private-home or the home itself may have become a symlink.
	if _, err := EnsureControlDirectory(workspace, "private-home", name); err != nil {
		return nil, nil, fmt.Errorf("create private home: %w", err)
	}
	tmp, err := EnsureControlDirectory(workspace, "tmp", name)
	if err != nil {
		return nil, nil, fmt.Errorf("create private temp: %w", err)
	}
	options := command.AgentCLI
	driver := sandboxDriver(sandbox)
	options.Docker, options.Sandboxed = driver == "docker", driver != "local"
	argv, bound, err := ApplyAgentCLICredential(command.Provider, cred, options, WorkspaceAgentCLIHome(workspace, name), homeEnv, argv)
	if err != nil {
		return nil, nil, err
	}
	env := map[string]string{}
	for _, key := range agentCLIHostEnv {
		env[key] = ""
	}
	env["HOME"] = homeEnv
	env["TMPDIR"] = tmp
	if options.Docker {
		env["TMPDIR"] = filepath.ToSlash(filepath.Join("/workspace", ".agentflow", "tmp", name))
	}
	// Kiro CLI keeps the machine's own HOME, where its login lives.
	for key, value := range bound {
		env[key] = value
	}
	return argv, env, nil
}

// privateHomePaths returns a PrivateHome command's HOME on the host and as
// the process sees it.
func privateHomePaths(sandbox Sandbox, workspace string, command CommandSpec) (host, env string) {
	name := PrivateHomeName(command)
	host = filepath.Join(workspace, ".agentflow", "private-home", name)
	if sandboxDriver(sandbox) == "docker" {
		return host, filepath.ToSlash(filepath.Join("/workspace", ".agentflow", "private-home", name))
	}
	return host, host
}

// bindWorkspaceGitEnvironment installs the standard host-scoped helper.
// It requests credentials through a live relay rather than writing tokens.
func bindWorkspaceGitEnvironment(ctx context.Context, sandbox Sandbox, workspace string, environment map[string]string, credentials RunCredentials) error {
	environment["GIT_TERMINAL_PROMPT"] = "0"
	runtimeHost, err := EnsureControlDirectory(workspace, "runtime")
	if err != nil {
		return fmt.Errorf("create git runtime dir: %w", err)
	}
	runtimeHost, err = filepath.Abs(runtimeHost)
	if err != nil {
		return fmt.Errorf("resolve git runtime dir: %w", err)
	}
	runtimePath := func(rel string) string {
		if sandboxDriver(sandbox) == "docker" {
			return mcpCallGuestPath(rel)
		}
		return filepath.Join(runtimeHost, filepath.FromSlash(rel))
	}
	// The requester's identity is the lowest-precedence (system) default, so
	// the agent can still set its own with git config --global or --local.
	if identity := workspaceGitIdentity(credentials.GitUserName, credentials.GitUserEmail); identity != "" {
		if err := writeManagedFile(workspace, filepath.Join(runtimeHost, "gitconfig-system"), []byte(identity), 0o600); err != nil {
			return fmt.Errorf("write git identity: %w", err)
		}
		environment["GIT_CONFIG_SYSTEM"] = runtimePath("gitconfig-system")
		environment["GIT_CONFIG_NOSYSTEM"] = "0"
	}
	// gh and glab keep logins of a previous speaker in their config
	// directories; each turn starts with empty ones.
	for key, dir := range map[string]string{"GH_CONFIG_DIR": "gh-config", "GLAB_CONFIG_DIR": "glab-config"} {
		if _, err := resetControlDirectory(workspace, "runtime", dir); err != nil {
			return fmt.Errorf("reset %s: %w", dir, err)
		}
		environment[key] = runtimePath(dir)
	}
	gateway := strings.TrimSpace(environment[SessionGatewayEnv])
	hosts := workspaceGitHosts(credentials.GitHTTPHosts)
	environment[GitHostsEnv] = hosts
	environment["GIT_CONFIG_COUNT"] = "1"
	environment["GIT_CONFIG_KEY_0"] = "credential.helper"
	environment["GIT_CONFIG_VALUE_0"] = ""
	environment[workspaceGitBinsEnv] = ""
	if gateway == "" || hosts == "" {
		delete(environment, SessionGatewayEnv)
		environment[GitHostsEnv] = ""
		return nil
	}
	hasPlainHTTP := strings.Contains(","+hosts, ",http://")
	tools, httpBin, err := prepareWorkspaceGitTools(ctx, sandbox, workspace, hasPlainHTTP)
	if err != nil {
		return fmt.Errorf("prepare Runner Git helpers: %w", err)
	}
	bin := filepath.Join(tools, "bin")
	helper := filepath.Join(bin, "agentflow-helper")
	// The empty helper entry drops every helper configured before it (system,
	// global, repository), so a stored credential never answers instead.
	environment["GIT_CONFIG_KEY_0"] = "credential.helper"
	environment["GIT_CONFIG_VALUE_0"] = ""
	environment["GIT_CONFIG_KEY_1"] = "credential.helper"
	environment["GIT_CONFIG_VALUE_1"] = "!" + shellSingleQuote(helper) + " git-credential"
	environment["GIT_CONFIG_COUNT"] = "2"
	bins := bin
	if hasPlainHTTP {
		environment[workspaceGitHTTPOriginEnv] = ""
		environment[workspaceGitHTTPSystemGitEnv] = ""
	}
	if httpBin != "" {
		bins = httpBin + string(os.PathListSeparator) + bins
	}
	environment[workspaceGitBinsEnv] = bins
	if sandboxDriver(sandbox) != "docker" {
		// Login shells can reset PATH before the agent calls Git.
		if httpBin != "" {
			environment["GIT_EXEC_PATH"] = filepath.Join(tools, workspaceGitDistribution, "exec")
		}
		base := environment["PATH"]
		if base == "" {
			base = sandboxBasePath(sandbox)
		}
		environment["PATH"] = bins + string(os.PathListSeparator) + base
	}
	return nil
}

// workspaceGitHosts renders host→platform as the sorted "host=platform" list
// of GitHostsEnv, skipping anything that is not a canonical Git endpoint.
func workspaceGitHosts(hosts map[string]string) string {
	pairs := make([]string, 0, len(hosts))
	for host, platform := range hosts {
		endpoint, err := domain.ParseGitHTTPEndpoint(host)
		if err != nil || endpoint.Scope() != host {
			continue
		}
		var ok bool
		if platform, ok = domain.NormalizeGitPlatform(platform); !ok {
			platform = domain.GitPlatformOther
		}
		pairs = append(pairs, host+"="+platform)
	}
	sort.Strings(pairs)
	return strings.Join(pairs, ",")
}

// sandboxBasePath is the PATH a process in sandbox starts with: the profile's
// (which carries an activated environment's tools) or the host's.
func sandboxBasePath(sandbox Sandbox) string {
	switch sb := unwrapSandbox(sandbox).(type) {
	case *processSandbox:
		if path := sb.profile.Environment["PATH"]; path != "" {
			return path
		}
	case *localSandbox:
		if path := sb.environment["PATH"]; path != "" {
			return path
		}
	}
	return os.Getenv("PATH")
}

func workspaceGitIdentity(name, email string) string {
	clean := strings.NewReplacer("\n", " ", "\r", " ", "\"", "", "\\", "")
	name, email = strings.TrimSpace(clean.Replace(name)), strings.TrimSpace(clean.Replace(email))
	if name == "" && email == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("[user]\n")
	if name != "" {
		fmt.Fprintf(&b, "\tname = \"%s\"\n", name)
	}
	if email != "" {
		fmt.Fprintf(&b, "\temail = \"%s\"\n", email)
	}
	return b.String()
}

const gitAskPassScript = `#!/bin/sh
case "$1" in
  *[Uu]sername*) printf '%s\n' "${AGENTFLOW_GIT_USER:-private}" ;;
  *) printf '%s\n' "${AGENTFLOW_GIT_TOKEN-}" ;;
esac
`

func writeGitAskPass(workspace, path string) error {
	if _, err := EnsureControlDirectory(workspace, "runtime"); err != nil {
		return fmt.Errorf("create git askpass dir: %w", err)
	}
	if err := writeManagedFile(workspace, path, []byte(gitAskPassScript), 0o700); err != nil {
		return fmt.Errorf("write git askpass: %w", err)
	}
	return nil
}
