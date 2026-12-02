package runtime

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"agentflow/internal/domain"
)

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
	shellArgs, shellNames, err := codexShellEnvironmentArgs(in.Options.codexIsolationEnv, in.Options.ProjectCredentialNames)
	if err != nil {
		return CommandSpec{}, err
	}
	argv = append(argv, shellArgs...)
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
		codexShellNames:    shellNames,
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

// Codex applies include_only after its initial inheritance policy and set
// overrides. With a binding, allow its variable names alongside Codex's Unix
// core environment and the isolation overrides. Never put secret values in CLI args.
func codexShellEnvironmentArgs(overlay map[string]string, credentialNames []string) (args, extraNames []string, err error) {
	for _, key := range slices.Sorted(maps.Keys(overlay)) {
		if codexIsolationEnvKey(key) && strings.TrimSpace(overlay[key]) != "" {
			args = append(args, "-c", "shell_environment_policy.set."+key+"="+strconv.Quote(overlay[key]))
			extraNames = append(extraNames, key)
		}
	}
	if len(credentialNames) == 0 {
		return args, nil, nil
	}
	for _, name := range credentialNames {
		if err := domain.ValidateProjectCredentialVariable(name); err != nil {
			return nil, nil, err
		}
		extraNames = append(extraNames, name)
	}
	// Keep the default Unix core used by codex-rs/protocol/src/shell_environment.rs.
	allowed := append(slices.Clone(extraNames), "HOME", "LANG", "LC_ALL", "LC_CTYPE", "LOGNAME", "PATH", "SHELL", "TEMP", "TMP", "TMPDIR", "USER")
	slices.Sort(allowed)
	allowed = slices.Compact(allowed)
	names, _ := json.Marshal(allowed)
	return append(args,
		"-c", `shell_environment_policy.inherit="all"`,
		"-c", "shell_environment_policy.ignore_default_excludes=true",
		"-c", "shell_environment_policy.include_only="+string(names),
	), extraNames, nil
}

// Codex's allowlist is case-insensitive. Remove ambient case variants on
// Unix before Codex starts so a selected name cannot import another value.
func (c CommandSpec) codexShellAlias(name string) bool {
	return !slices.Contains(c.codexShellNames, name) && slices.ContainsFunc(c.codexShellNames, func(allowed string) bool {
		return strings.EqualFold(allowed, name)
	})
}

func (c CommandSpec) codexParentEnvironment(env []string) []string {
	if len(c.codexShellNames) == 0 {
		return env
	}
	return slices.DeleteFunc(env, func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return c.codexShellAlias(name)
	})
}

// A shell variable is also a literal Codex filter, never a wildcard pattern.
var codexShellVariableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func codexIsolationEnvKey(key string) bool {
	if !codexShellVariableName.MatchString(key) {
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

func codexConfigArgs(instructions string, skillPaths []string, servers []domain.MCPServerDefinition) ([]string, map[string]string, error) {
	args := []string{
		"-c", "developer_instructions=" + strconv.Quote(instructions),
		// Workflow invocations extend core only for explicitly bound credentials.
		"-c", `shell_environment_policy.inherit="core"`,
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
