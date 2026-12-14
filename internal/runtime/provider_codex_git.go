package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"slices"
	"strconv"
	"strings"

	"agentflow/internal/domain"

	"github.com/pelletier/go-toml/v2"
)

// bindCodexRunGit lets a SOP tool shell inherit its live Git binding by name.
// The per-command relay URL must stay out of argv and persisted Codex config.
func bindCodexRunGit(ctx context.Context, sandbox Sandbox, workspace string, cmd *CommandSpec) error {
	argv, gitEnv := cmd.Argv, cmd.environment
	if len(argv) < 2 || gitEnv[SessionGatewayEnv] == "" || gitEnv[GitHostsEnv] == "" {
		return nil
	}

	// Codex applies include_only after set. Keep its core environment and
	// the explicit isolation overrides already prepared for this invocation.
	allowed := strings.Fields("PATH SHELL TMPDIR TEMP TMP HOME LANG LC_ALL LC_CTYPE LOGNAME USER")
	if goruntime.GOOS == "windows" {
		allowed = append(allowed, strings.Fields("PATHEXT COMSPEC SYSTEMROOT WINDIR SYSTEMDRIVE USERNAME USERDOMAIN USERPROFILE HOMEDRIVE HOMEPATH PROGRAMFILES PROGRAMFILES(X86) PROGRAMW6432 PROGRAMDATA LOCALAPPDATA APPDATA POWERSHELL PWSH")...)
	}
	policy := codexRunShellPolicy(sandbox, workspace, *cmd)
	set, _ := policy["set"].(map[string]any)
	includes, excludes := codexShellPatterns(policy)
	inherit, _ := policy["inherit"].(string)
	if inherit == "none" {
		allowed = nil
	}
	allowed = slices.DeleteFunc(allowed, func(name string) bool {
		return (len(includes) > 0 && !codexShellMatch(includes, name)) || codexShellMatch(excludes, name)
	})
	for name, value := range set {
		if _, ok := value.(string); ok && codexIsolationEnvKey(name) && (len(includes) == 0 || codexShellMatch(includes, name)) {
			allowed = append(allowed, name)
		}
	}
	// An include filter only narrows the earlier inheritance mode. Preserve a
	// non-core ambient name only if the previous layer explicitly inherited it.
	if inherit == "all" {
		ignoreDefaults, _ := policy["ignore_default_excludes"].(bool)
		for _, name := range includes {
			if !codexShellVariableName.MatchString(name) || codexShellMatch(excludes, name) {
				continue
			}
			if ignoreDefaults || codexIsolationEnvKey(name) {
				allowed = append(allowed, name)
			}
		}
	}
	// The binding installs git and its helpers on PATH, including when a
	// named profile previously used only shell builtins.
	allowed = append(allowed, "PATH")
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
	// This include_only is the platform's own list, not an executor policy, and
	// the later project credential step keeps an existing include_only as-is.
	// Name the credentials bound to this execution here, the same names Exec
	// would add without a binding, so the union survives in tool shells.
	if env, ok := ctx.Value(projectCredentialEnvKey{}).(map[string]string); ok && !cmd.NetworkIsolated {
		for name := range env {
			if domain.ValidateProjectCredentialVariable(name) == nil {
				allowed = append(allowed, name)
			}
		}
	}
	slices.Sort(allowed)
	allowed = slices.Compact(allowed)
	if err := clearCodexShellAliases(ctx, sandbox, cmd, allowed); err != nil {
		return err
	}
	names, _ := json.Marshal(allowed)
	out := append([]string{}, argv[:len(argv)-1]...)
	out = append(out, "-c", `shell_environment_policy.inherit="all"`,
		"-c", "shell_environment_policy.ignore_default_excludes=true",
		"-c", "shell_environment_policy.include_only="+string(names))
	cmd.Argv = append(out, argv[len(argv)-1])
	return nil
}

// Codex matches include_only without regard to case. On Unix an ambient
// spelling of a bound name is a distinct variable and may hold another value.
func clearCodexShellAliases(ctx context.Context, sandbox Sandbox, cmd *CommandSpec, allowed []string) error {
	if goruntime.GOOS == "windows" {
		return nil
	}
	parents := os.Environ()
	if docker, ok := unwrapSandbox(sandbox).(*dockerSandbox); ok {
		// A Runner binds before its first Exec, which creates the container.
		if err := docker.ensureStarted(ctx); err != nil {
			return fmt.Errorf("start Codex sandbox: %w", err)
		}
		const namesOnly = `{{range .Config.Env}}{{println (index (split . "=") 0)}}{{end}}`
		out, err := exec.CommandContext(ctx, "docker", "inspect", "--format", namesOnly, docker.name).Output()
		if err != nil {
			return fmt.Errorf("inspect Codex sandbox environment: %w", err)
		}
		parents = strings.Split(string(out), "\n")
	}
	parents = slices.AppendSeq(parents, maps.Keys(sandboxIsolationEnv(sandbox)))
	parents = slices.AppendSeq(parents, maps.Keys(cmd.environment))
	aliases := map[string]string{}
	for _, entry := range parents {
		name, _, _ := strings.Cut(entry, "=")
		if !slices.Contains(allowed, name) && slices.ContainsFunc(allowed, func(key string) bool { return strings.EqualFold(key, name) }) {
			aliases[name] = ""
		}
	}
	*cmd = WithCommandEnvironment(*cmd, aliases)
	return nil
}

// Read the same base/profile and command-line overrides Codex uses. The
// binding needs names and filters only. Values stay in their original layer.
func codexRunShellPolicy(sandbox Sandbox, workspace string, cmd CommandSpec) map[string]any {
	cfg := map[string]any{}
	argv := cmd.Argv[1 : len(cmd.Argv)-1]
	if !hasArg(argv, "--ignore-user-config") {
		if home := codexRunConfigHome(sandbox, workspace, cmd.environment["CODEX_HOME"]); home != nil {
			defer home.Close()
			if base, _ := readCodexProfileTOML(home, "config.toml"); base != nil {
				cfg = base
			}
			profile := cliFlagValue(argv, "--profile", "-p")
			if cmd.codexSOP != nil {
				profile = cmd.codexSOP.profile
			}
			if validCodexProfileName(profile) {
				overlay, _ := readCodexProfileTOML(home, profile+".config.toml")
				_ = mergeCodexProfileTOML(cfg, overlay)
			}
		}
	}
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		switch {
		case (arg == "-c" || arg == "--config") && i+1 < len(argv):
			i++
			arg = argv[i]
		case strings.HasPrefix(arg, "--config="):
			arg = strings.TrimPrefix(arg, "--config=")
		case strings.HasPrefix(arg, "-c") && len(arg) > 2:
			arg = strings.TrimPrefix(arg[2:], "=")
		default:
			continue
		}
		if strings.HasPrefix(arg, "shell_environment_policy.") {
			var overlay map[string]any
			if toml.Unmarshal([]byte(arg), &overlay) == nil {
				_ = mergeCodexProfileTOML(cfg, overlay)
			}
		}
	}
	policy, _ := cfg["shell_environment_policy"].(map[string]any)
	return policy
}

func codexRunConfigHome(sandbox Sandbox, workspace, homePath string) *os.Root {
	if sandbox == nil {
		if homePath == "" {
			homePath = os.Getenv("CODEX_HOME")
		}
		if homePath == "" {
			userHome, err := os.UserHomeDir()
			if err != nil {
				return nil
			}
			homePath = filepath.Join(userHome, ".codex")
		}
		if !filepath.IsAbs(homePath) {
			homePath = filepath.Join(workspace, homePath)
		}
		home, _ := os.OpenRoot(homePath)
		return home
	}
	if homePath == "" {
		return nil
	}
	if sandboxDriver(sandbox) == "docker" {
		rel, ok := strings.CutPrefix(homePath, "/workspace/")
		if !ok {
			return nil
		}
		homePath = filepath.Join(workspace, filepath.FromSlash(rel))
	}
	root, rel, err := openWorkspacePath(workspace, homePath)
	if err != nil {
		return nil
	}
	defer root.Close()
	home, _ := root.OpenRoot(rel)
	return home
}

func codexShellPatterns(policy map[string]any) (includes, excludes []string) {
	for _, field := range []string{"include_only", "exclude"} {
		patterns, _ := policy[field].([]any)
		for _, item := range patterns {
			if pattern, ok := item.(string); ok {
				if field == "include_only" {
					includes = append(includes, pattern)
				} else {
					excludes = append(excludes, pattern)
				}
			}
		}
	}
	filters, _ := policy["filters"].(map[string]any)
	for pattern, action := range filters {
		switch action {
		case "include":
			includes = append(includes, pattern)
		case "exclude":
			excludes = append(excludes, pattern)
		}
	}
	return includes, excludes
}

func codexShellMatch(patterns []string, name string) bool {
	// Codex's case-insensitive wildcard matcher supports just '*' and '?'.
	for _, pattern := range patterns {
		glob := strings.NewReplacer(`\*`, ".*", `\?`, ".").Replace(regexp.QuoteMeta(pattern))
		if matched, _ := regexp.MatchString("(?i)^"+glob+"$", name); matched {
			return true
		}
	}
	return false
}
