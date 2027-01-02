package runtime

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"agentflow/internal/domain"

	"github.com/pelletier/go-toml/v2"
)

const codexCoreShellEnvironment = `shell_environment_policy.inherit="core"`

type codexProvider struct{ baseProvider }

func (codexProvider) Kind() string { return "codex" }

func (codexProvider) Materialize(ctx *providerMaterializeContext) error {
	args, headerEnv, mcpEnv, err := codexConfigArgs(string(ctx.Content), ctx.SkillPaths, ctx.MCPServers, ctx.ProjectCredentialEnv)
	if err != nil {
		return err
	}
	ctx.Compiled.Args = append(ctx.Compiled.Args, args...)
	if ctx.GateMCP {
		ctx.Compiled.Args = append(ctx.Compiled.Args, codexGateApprovalArgs()...)
	}
	ctx.Compiled.Args = append(ctx.Compiled.Args, codexHookConfigArgs(ctx.Compiled.Hooks)...)
	ctx.Compiled.codexMCPHeaderEnv = headerEnv
	ctx.Compiled.codexMCPEnv = mcpEnv
	return nil
}

func (codexProvider) Prepare(in providerInvocation) (CommandSpec, error) {
	argv := buildProviderArgs(in)
	argv = dropCodexResumeArgs(argv)
	// exec options must precede the `resume` subcommand, so the effort config
	// override is appended here rather than after the resume session ID.
	if effort := strings.TrimSpace(in.Executor.Effort); effort != "" && !codexHasReasoningEffort(argv) {
		argv = append(argv, "-c", "model_reasoning_effort="+strconv.Quote(effort))
	}
	argv = WithCodexContextWindow(argv, in.Options.CodexContextWindow)
	if len(in.Compiled.Hooks) > 0 && !hasArg(argv, "--dangerously-bypass-hook-trust") {
		argv = append(argv, "--dangerously-bypass-hook-trust")
	}
	// A private CODEX_HOME keeps the host login and config out of the run.
	// Current Codex rejects --ignore-user-config and --ignore-rules.
	if in.Driver == "docker" || in.Driver == "bwrap" || in.Driver == "seatbelt" {
		// Docker, bwrap and seatbelt are the isolation boundary. Codex's own
		// sandbox cannot nest inside them: bubblewrap cannot create another user
		// namespace, and macOS rejects a second seatbelt profile with
		// "sandbox_apply: Operation not permitted".
		argv = withCodexSandboxMode(argv, "danger-full-access")
	}
	if sessionID := strings.TrimSpace(in.Options.ResumeSessionID); sessionID != "" {
		// `resume` is a subcommand of `codex exec`; all exec options must precede it.
		argv = append(argv, "resume", sessionID)
	}
	command := CommandSpec{
		Argv:                 append(argv, positionalPrompt(in)),
		Provider:             "codex",
		CredentialBindings:   []CredentialBinding{BindCodex, BindGit, BindMCP},
		PrivateHome:          true,
		environment:          in.Compiled.codexMCPHeaderEnv,
		credentialEnvKeys:    slices.Sorted(maps.Keys(in.Compiled.codexMCPHeaderEnv)),
		projectCredentialEnv: in.Compiled.codexMCPEnv,
	}
	if in.Driver == "seatbelt" && in.SOP {
		return prepareCodexSOP(command, in.Options.ResumeSessionID)
	}
	return command, nil
}

func CodexModelContextWindow(models []domain.CLIModel, model string) int64 {
	for _, configured := range models {
		if configured.ID == model {
			return configured.ContextWindow
		}
	}
	return 0
}

// WithCodexContextWindow adds a per-model override before any positional args.
func WithCodexContextWindow(argv []string, tokens int64) []string {
	if tokens <= 0 || tokens > domain.MaxConfiguredContextWindow {
		return argv
	}
	return append(argv, "-c", "model_context_window="+strconv.FormatInt(tokens, 10))
}

func dropCodexResumeArgs(argv []string) []string {
	for i := 0; i < len(argv); i++ {
		if argv[i] != "resume" {
			continue
		}
		end := i + 1
		if end < len(argv) {
			end++
		}
		return append(append([]string{}, argv[:i]...), argv[end:]...)
	}
	return argv
}

func withCodexSandboxMode(argv []string, mode string) []string {
	out := make([]string, 0, len(argv)+2)
	for i := 0; i < len(argv); i++ {
		switch arg := argv[i]; {
		case arg == "--sandbox" || arg == "-s":
			i++
		case strings.HasPrefix(arg, "--sandbox="), strings.HasPrefix(arg, "-s="),
			arg == "-sread-only", arg == "-sworkspace-write", arg == "-sdanger-full-access":
		default:
			out = append(out, arg)
		}
	}
	return append(out, "--sandbox", mode)
}

func codexHasReasoningEffort(argv []string) bool {
	for _, arg := range argv {
		if strings.Contains(arg, "model_reasoning_effort") {
			return true
		}
	}
	return false
}

// withCodexIsolationEnv copies sandbox settings such as ZDOTDIR into Codex
// tool subprocesses through explicit set overrides.
func withCodexIsolationEnv(argv []string, overlay map[string]string) []string {
	if len(argv) == 0 || len(overlay) == 0 {
		return argv
	}
	keys := make([]string, 0, len(overlay))
	for key, value := range overlay {
		if !codexIsolationEnvKey(key) || strings.TrimSpace(value) == "" {
			continue
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return argv
	}
	sort.Strings(keys)
	extra := make([]string, 0, len(keys)*2)
	for _, key := range keys {
		extra = append(extra, "-c", "shell_environment_policy.set."+key+"="+strconv.Quote(overlay[key]))
	}
	out := make([]string, 0, len(argv)+len(extra))
	out = append(out, argv[:len(argv)-1]...)
	out = append(out, extra...)
	return append(out, argv[len(argv)-1])
}

// WithCodexShellCredentials lets the default Codex shell inherit the credentials
// already bound to this command. Call it after the Git and project bindings.
func WithCodexShellCredentials(command CommandSpec) CommandSpec {
	if command.Provider != "codex" || command.NetworkIsolated {
		return command
	}
	names := slices.Collect(maps.Keys(command.projectCredentialEnv))
	if slices.Contains(command.CredentialBindings, BindGit) {
		names = append(names, codexGitShellNames(command.environment)...)
	}
	if len(names) > 0 {
		command.Argv = withCodexShellEnv(command.Argv, names)
	}
	return command
}

func codexGitShellNames(env map[string]string) []string {
	httpBound := env[GitHostsEnv] != "" && env[SessionGatewayEnv] != ""
	if !httpBound && env["GIT_SSH_COMMAND"] == "" {
		return nil
	}
	var names []string
	for _, name := range []string{
		GitHostsEnv, SessionGatewayEnv,
		"GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0", "GIT_CONFIG_KEY_1", "GIT_CONFIG_VALUE_1",
		"GIT_CONFIG_NOSYSTEM", "GIT_CONFIG_SYSTEM", "GIT_EXEC_PATH", "GIT_TERMINAL_PROMPT",
		"GIT_ALLOW_PROTOCOL", "GIT_SSH_COMMAND", "GIT_SSH_VARIANT", "GH_CONFIG_DIR", "GLAB_CONFIG_DIR",
		workspaceGitBinsEnv, workspaceGitHTTPSystemGitEnv,
	} {
		if _, bound := env[name]; bound {
			names = append(names, name)
		}
	}
	if strings.HasPrefix(env[workspaceGitBinsEnv], dockerGitToolsMount+"/"+workspaceGitHTTPBin+":") {
		// The Docker launcher sets this after the command environment is prepared.
		names = append(names, "GIT_EXEC_PATH")
	}
	return names
}

// Codex applies include_only after inheritance and set. Match the Unix core
// environment and retain settings already forwarded explicitly. Values stay
// in the process environment.
func withCodexShellEnv(argv, names []string) []string {
	// Match UNIX_CORE_ENV_VARS in the Codex protocol crate.
	keys := []string{"HOME", "LANG", "LC_ALL", "LC_CTYPE", "LOGNAME", "PATH", "SHELL", "TEMP", "TMP", "TMPDIR", "USER"}
	const setOverride = "shell_environment_policy.set"
	var setKeys []string
	core := -1
	for i := 2; i < len(argv)-1; i++ {
		override := argv[i]
		switch argv[i-1] {
		case "-c", "--config":
		default:
			if value, ok := strings.CutPrefix(override, "--config="); ok {
				override = value
			} else if value, ok := strings.CutPrefix(override, "-c"); ok {
				override = strings.TrimPrefix(value, "=")
			} else {
				continue
			}
		}
		key, value, ok := strings.Cut(override, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		// An executor can supply its own allow rules. Keep that policy,
		// including the representation Codex uses for its filters.
		if key == "shell_environment_policy" || key == "shell_environment_policy.include_only" ||
			key == "shell_environment_policy.filters" || strings.HasPrefix(key, "shell_environment_policy.filters.") {
			return argv
		}
		if argv[i-1] == "-c" && override == codexCoreShellEnvironment {
			core = i
		} else if key == setOverride {
			// Codex replaces the value at this path, then validates the final
			// config after later overrides have had a chance to repair it.
			setKeys = nil
			var config struct {
				Set map[string]any `toml:"set"`
			}
			if err := toml.Unmarshal([]byte("set = "+value), &config); err != nil {
				continue // Codex treats an unparsable CLI value as a string.
			}
			for name, value := range config.Set {
				if _, ok := value.(string); ok {
					setKeys = append(setKeys, name)
				}
			}
		} else if name, ok := strings.CutPrefix(key, setOverride+"."); ok {
			setKeys = append(setKeys, name)
		}
	}
	if core < 0 {
		return argv
	}
	for _, name := range setKeys {
		if name != "" && !strings.ContainsAny(name, "*?") {
			keys = append(keys, name)
		}
	}
	keys = append(keys, names...)
	slices.Sort(keys)
	allowlist, _ := json.Marshal(slices.Compact(keys))
	out := append([]string(nil), argv[:core]...)
	out = append(out, `shell_environment_policy.inherit="all"`, "-c", "shell_environment_policy.include_only="+string(allowlist))
	return append(out, argv[core+1:]...)
}

func codexIsolationEnvKey(key string) bool {
	key = strings.TrimSpace(key)
	if key == "" {
		return false
	}
	upper := strings.ToUpper(key)
	if upper == "GIT_CEILING_DIRECTORIES" {
		return true // a non-secret workspace boundary, needed by tool shells
	}
	for _, needle := range []string{"KEY", "TOKEN", "SECRET", "PASSWORD", "AUTHORIZATION"} {
		if strings.Contains(upper, needle) {
			return false
		}
	}
	switch {
	case strings.HasPrefix(upper, "CODEBUDDY_"), strings.HasPrefix(upper, "GIT_"), strings.HasPrefix(upper, "SSH_"):
		return false
	default:
		return true
	}
}

func (codexProvider) Protocol(ex domain.ExecutorDefinition, sink EventSink) *protocolAdapter {
	return makeProtocolAdapter(ex, sink, protocolCodex, "codex-jsonl-v1")
}

func (codexProvider) SandboxRequirements() SandboxRequirements {
	return SandboxRequirements{PrivateHome: true}
}

func codexConfigArgs(instructions string, skillPaths []string, servers []domain.MCPServerDefinition, projectCredentialEnv map[string]string) ([]string, map[string]string, map[string]string, error) {
	args := []string{
		"-c", "developer_instructions=" + strconv.Quote(instructions),
		// Isolation vars and scoped credentials are handled at Exec.
		"-c", codexCoreShellEnvironment,
	}
	if len(skillPaths) > 0 {
		entries := make([]string, 0, len(skillPaths))
		for _, skillPath := range skillPaths {
			entries = append(entries, fmt.Sprintf("{ path = %s, enabled = true }", strconv.Quote(skillPath)))
		}
		args = append(args, "-c", "skills.config=["+strings.Join(entries, ", ")+"]")
	}
	// Keep the URL and header bindings together when IDs map to the same Codex name.
	lastServer := make(map[string]int, len(servers))
	for i, m := range servers {
		lastServer[safeID(m.ID)] = i
	}
	headerEnv := map[string]string{}
	mcpEnv := map[string]string{}
	for i, m := range servers {
		if lastServer[safeID(m.ID)] != i {
			continue
		}
		serverArgs, err := codexMCPServerArgs(m, headerEnv, mcpEnv, projectCredentialEnv)
		if err != nil {
			return nil, nil, nil, err
		}
		args = append(args, serverArgs...)
	}
	return args, headerEnv, mcpEnv, nil
}

// codexGateApprovalArgs authorizes the platform-injected gate tool.
// Unattended nodes cannot answer approval prompts. Other tools keep their
// own approval modes.
func codexGateApprovalArgs() []string {
	return []string{"-c", "mcp_servers." + safeID(gateMCPServerID) + `.tools.submit_gate_result.approval_mode="approve"`}
}

// codexMCPServerArgs renders one MCP server as Codex `-c mcp_servers.<id>.*`
// overrides. HTTP header values live in the invocation's environment. A stdio
// environment value with a ${secret:NAME} placeholder resolves NAME from the
// run's project credentials (then the platform environment) and is forwarded
// by name through env_vars, so the value stays in the process environment.
func codexMCPServerArgs(m domain.MCPServerDefinition, headerEnv, mcpEnv, projectCredentialEnv map[string]string) ([]string, error) {
	var args []string
	prefix := "mcp_servers." + safeID(m.ID) + "."
	if m.Transport == "http" {
		args = append(args, "-c", prefix+"url="+strconv.Quote(m.URL))
		headers, err := httpMCPHeaders(m)
		if err != nil {
			return nil, err
		}
		var pairs, blank []string
		for _, name := range slices.Sorted(maps.Keys(headers)) {
			value := headers[name]
			if strings.Trim(value, " \t") == "" {
				// Codex skips an env_http_headers variable whose value is
				// blank, so an explicit empty header is sent as is.
				blank = append(blank, fmt.Sprintf("%s = %s", strconv.Quote(name), strconv.Quote(value)))
				continue
			}
			variable := fmt.Sprintf("AGENTFLOW_CODEX_MCP_HEADER_%d", len(headerEnv)+1)
			headerEnv[variable] = value
			pairs = append(pairs, fmt.Sprintf("%s = %s", strconv.Quote(name), strconv.Quote(variable)))
		}
		if len(blank) > 0 {
			args = append(args, "-c", prefix+"http_headers={ "+strings.Join(blank, ", ")+" }")
		}
		if len(pairs) > 0 {
			args = append(args, "-c", prefix+"env_http_headers={ "+strings.Join(pairs, ", ")+" }")
		}
	} else {
		args = append(args, "-c", prefix+"command="+strconv.Quote(m.Command))
		if cwd := MCPRuntimeWorkingDirectory(m); cwd != "" {
			args = append(args, "-c", prefix+"cwd="+strconv.Quote(cwd))
		}
		if len(m.Args) > 0 {
			parts := make([]string, len(m.Args))
			for i, value := range m.Args {
				parts[i] = strconv.Quote(value)
			}
			args = append(args, "-c", prefix+"args=["+strings.Join(parts, ",")+"]")
		}
		staticEnv := map[string]string{}
		var envVars []string
		for _, key := range slices.Sorted(maps.Keys(m.Environment)) {
			value := m.Environment[key]
			if !strings.Contains(value, "${secret:") {
				staticEnv[key] = value
				continue
			}
			// ${secret:NAME} resolves from the run's project credentials
			// before the platform environment; the value is forwarded by name
			// through env_vars instead of being written into env (argv).
			resolved, ok := resolveSecretStringWithEnv(value, projectCredentialEnv)
			if !ok {
				return nil, fmt.Errorf("MCP %s environment %s: unresolved secret %s", m.ID, key, value)
			}
			if err := domain.ValidateProjectCredentialVariable(key); err != nil {
				return nil, fmt.Errorf("MCP %s environment %s: %w", m.ID, key, err)
			}
			if existing, ok := projectCredentialEnv[key]; ok && existing != resolved {
				return nil, fmt.Errorf("MCP %s environment %s conflicts with the project credential of the same name", m.ID, key)
			}
			if mcpEnv != nil {
				if _, ok := mcpEnv[key]; !ok {
					mcpEnv[key] = resolved
				}
			}
			envVars = append(envVars, key)
		}
		if len(staticEnv) > 0 {
			keys := make([]string, 0, len(staticEnv))
			for key := range staticEnv {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			pairs := make([]string, 0, len(keys))
			for _, key := range keys {
				pairs = append(pairs, fmt.Sprintf("%s = %s", key, strconv.Quote(staticEnv[key])))
			}
			args = append(args, "-c", prefix+"env={ "+strings.Join(pairs, ", ")+" }")
		}
		if len(envVars) > 0 {
			sort.Strings(envVars)
			quoted := make([]string, len(envVars))
			for i, key := range envVars {
				quoted[i] = strconv.Quote(key)
			}
			args = append(args, "-c", prefix+"env_vars=["+strings.Join(quoted, ",")+"]")
		}
	}
	if m.TimeoutSec > 0 {
		args = append(args, "-c", fmt.Sprintf("%stool_timeout_sec=%d.0", prefix, m.TimeoutSec))
	}
	return args, nil
}
