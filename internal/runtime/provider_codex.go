package runtime

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	goruntime "runtime"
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
	args, headerEnv, err := codexConfigArgs(string(ctx.Content), ctx.SkillPaths, ctx.MCPServers)
	if err != nil {
		return err
	}
	ctx.Compiled.Args = append(ctx.Compiled.Args, args...)
	if ctx.GateMCP {
		ctx.Compiled.Args = append(ctx.Compiled.Args, codexGateApprovalArgs()...)
	}
	ctx.Compiled.Args = append(ctx.Compiled.Args, codexHookConfigArgs(ctx.Compiled.Hooks)...)
	ctx.Compiled.codexMCPHeaderEnv = headerEnv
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
		Argv:               append(argv, positionalPrompt(in)),
		Provider:           "codex",
		CredentialBindings: []CredentialBinding{BindCodex, BindGit, BindMCP},
		PrivateHome:        true,
		environment:        in.Compiled.codexMCPHeaderEnv,
		credentialEnvKeys:  slices.Sorted(maps.Keys(in.Compiled.codexMCPHeaderEnv)),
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

// Codex applies include_only after inheritance and set. Match the Unix core
// environment and retain the settings already forwarded explicitly. The extra
// config contains variable names only; values stay in the process environment.
func withCodexProjectCredentialEnv(argv []string, env map[string]string) []string {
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
		// including the representation Codex uses for its filters. A live
		// Git binding already listed the credentials (CodexRunGitArgv).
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
	keys = append(keys, slices.Collect(maps.Keys(env))...)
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
	if upper == SessionGatewayEnv || upper == GitHostsEnv {
		return false // supplied by the live Git binding, never by profile set.*
	}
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

// CodexRunGitArgv lets a SOP tool shell inherit its live Git binding by name.
// The per-command relay URL must stay out of argv and persisted Codex config.
// Codex keeps only the last include_only, so the bound project credential
// names (CodexProjectCredentialNames) belong to this same allowlist; the
// later project credential pass keeps an existing include_only unchanged.
func CodexRunGitArgv(argv []string, gitEnv map[string]string, nativeWorkspace string, projectCredentialNames []string) []string {
	if len(argv) < 2 || gitEnv[SessionGatewayEnv] == "" || gitEnv[GitHostsEnv] == "" {
		return argv
	}

	// Codex applies include_only after set. Keep its core environment and
	// the explicit isolation overrides already prepared for this invocation.
	allowed := strings.Fields("PATH SHELL TMPDIR TEMP TMP HOME LANG LC_ALL LC_CTYPE LOGNAME USER")
	if goruntime.GOOS == "windows" {
		allowed = append(allowed, strings.Fields("PATHEXT COMSPEC SYSTEMROOT WINDIR SYSTEMDRIVE USERNAME USERDOMAIN USERPROFILE HOMEDRIVE HOMEPATH PROGRAMFILES PROGRAMFILES(X86) PROGRAMW6432 PROGRAMDATA LOCALAPPDATA APPDATA POWERSHELL PWSH")...)
	}
	for i := 1; i < len(argv)-1; i++ {
		if argv[i-1] == "-c" && strings.HasPrefix(argv[i], "shell_environment_policy.set.") {
			key, _, ok := strings.Cut(strings.TrimPrefix(argv[i], "shell_environment_policy.set."), "=")
			if ok && codexIsolationEnvKey(key) && !strings.ContainsAny(key, "*?[]") {
				allowed = append(allowed, key)
			}
		}
	}
	if nativeWorkspace != "" && !hasArg(argv[:len(argv)-1], "--ignore-user-config") {
		allowed = append(allowed, nativeCodexShellSetKeys(nativeWorkspace)...)
	}
	// SSH appends one URL rewrite per remote after the HTTPS helper entries.
	count, _ := strconv.Atoi(gitEnv["GIT_CONFIG_COUNT"])
	for i := range count {
		suffix := strconv.Itoa(i)
		allowed = append(allowed, "GIT_CONFIG_KEY_"+suffix, "GIT_CONFIG_VALUE_"+suffix)
	}
	for _, key := range []string{SessionGatewayEnv, GitHostsEnv, "GIT_TERMINAL_PROMPT",
		"GIT_CONFIG_COUNT", "GIT_SSH_COMMAND", "GIT_SSH_VARIANT", "GIT_ALLOW_PROTOCOL",
		"GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM", "GH_CONFIG_DIR", "GLAB_CONFIG_DIR"} {
		if _, bound := gitEnv[key]; bound {
			allowed = append(allowed, key)
		}
	}
	for _, name := range projectCredentialNames {
		if name != "" && !strings.ContainsAny(name, "*?[]") && !slices.Contains(allowed, name) {
			allowed = append(allowed, name)
		}
	}
	names, _ := json.Marshal(allowed)
	out := append([]string{}, argv[:len(argv)-1]...)
	out = append(out, "-c", `shell_environment_policy.inherit="all"`,
		"-c", "shell_environment_policy.ignore_default_excludes=true",
		"-c", "shell_environment_policy.include_only="+string(names))
	return append(out, argv[len(argv)-1])
}

// Native runner invocations use the user's Codex home. Codex applies
// include_only after set, including overrides it loaded from config.toml.
func nativeCodexShellSetKeys(workspace string) []string {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		home = filepath.Join(userHome, ".codex")
	}
	if !filepath.IsAbs(home) {
		home = filepath.Join(workspace, home)
	}
	data, err := os.ReadFile(filepath.Join(home, "config.toml"))
	if err != nil {
		return nil
	}
	var config map[string]any
	if toml.Unmarshal(data, &config) != nil {
		return nil // Codex reports invalid configuration at startup.
	}
	policy, _ := config["shell_environment_policy"].(map[string]any)
	set, _ := policy["set"].(map[string]any)
	var names []string
	for key, value := range set {
		if _, ok := value.(string); ok && codexIsolationEnvKey(key) && !strings.ContainsAny(key, "*?[]") {
			names = append(names, key)
		}
	}
	sort.Strings(names)
	return names
}

func (codexProvider) Protocol(ex domain.ExecutorDefinition, sink EventSink) *protocolAdapter {
	return makeProtocolAdapter(ex, sink, protocolCodex, "codex-jsonl-v1")
}

func (codexProvider) SandboxRequirements() SandboxRequirements {
	return SandboxRequirements{PrivateHome: true}
}

func codexConfigArgs(instructions string, skillPaths []string, servers []domain.MCPServerDefinition) ([]string, map[string]string, error) {
	args := []string{
		"-c", "developer_instructions=" + strconv.Quote(instructions),
		// Isolation vars and scoped project credentials are handled at Exec.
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
	for i, m := range servers {
		if lastServer[safeID(m.ID)] != i {
			continue
		}
		serverArgs, err := codexMCPServerArgs(m, headerEnv)
		if err != nil {
			return nil, nil, err
		}
		args = append(args, serverArgs...)
	}
	return args, headerEnv, nil
}

// codexGateApprovalArgs authorizes the platform-injected gate tool.
// Unattended nodes cannot answer approval prompts. Other tools keep their
// own approval modes.
func codexGateApprovalArgs() []string {
	return []string{"-c", "mcp_servers." + safeID(gateMCPServerID) + `.tools.submit_gate_result.approval_mode="approve"`}
}

// codexMCPServerArgs renders one MCP server as Codex `-c mcp_servers.<id>.*`
// overrides. Header values are stored in the invocation's environment.
func codexMCPServerArgs(m domain.MCPServerDefinition, headerEnv map[string]string) ([]string, error) {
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
		env := resolveMap(m.Environment)
		if len(env) > 0 {
			keys := make([]string, 0, len(env))
			for key := range env {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			pairs := make([]string, 0, len(keys))
			for _, key := range keys {
				pairs = append(pairs, fmt.Sprintf("%s = %s", key, strconv.Quote(env[key])))
			}
			args = append(args, "-c", prefix+"env={ "+strings.Join(pairs, ", ")+" }")
		}
	}
	if m.TimeoutSec > 0 {
		args = append(args, "-c", fmt.Sprintf("%stool_timeout_sec=%d.0", prefix, m.TimeoutSec))
	}
	return args, nil
}
