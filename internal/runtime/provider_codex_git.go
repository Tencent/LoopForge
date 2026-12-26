package runtime

import (
	"encoding/json"
	goruntime "runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// A Codex tool shell only sees the variables its shell_environment_policy
// allows. LoopForge binds a turn's Git access as environment variables, so the
// shell has to inherit those names: Codex applies include_only after inherit,
// which means inherit="core" drops GIT_CONFIG_* and the session gateway no
// matter what set entries carry.

// codexCoreShellEnv is what Codex keeps under inherit="core". A live Git
// binding switches to inherit="all" so include_only can reach the binding, and
// asks for the same core names explicitly instead of relying on the default.
var codexCoreShellEnv = []string{
	"HOME", "LANG", "LC_ALL", "LC_CTYPE", "LOGNAME", "PATH",
	"SHELL", "TEMP", "TERM", "TMP", "TMPDIR", "USER",
}

// codexWindowsShellEnv keeps the core set complete when a Windows runner hosts
// the sandbox, matching Codex's own platform list.
var codexWindowsShellEnv = []string{
	"ALLUSERSPROFILE", "APPDATA", "COMSPEC", "HOMEDRIVE", "HOMEPATH", "LOCALAPPDATA",
	"NUMBER_OF_PROCESSORS", "OS", "PATHEXT", "PROCESSOR_ARCHITECTURE", "PROGRAMDATA",
	"PROGRAMFILES", "PROGRAMFILES(X86)", "PROGRAMW6432", "PUBLIC", "SYSTEMDRIVE",
	"SYSTEMROOT", "USERDOMAIN", "USERNAME", "USERPROFILE", "WINDIR",
}

// codexGitShellEnv is the closed list of binding names a Codex tool shell may
// inherit. Values never travel in argv: the gateway URL carries the turn's
// session token, and a copied value also stays readable in process listings.
var codexGitShellEnv = []string{
	GitHostsEnv,
	SessionGatewayEnv,
	"GIT_ALLOW_PROTOCOL",
	"GIT_CONFIG_COUNT",
	"GIT_CONFIG_NOSYSTEM",
	"GIT_CONFIG_GLOBAL",
	"GIT_CONFIG_SYSTEM",
	"GIT_EXEC_PATH",
	"GIT_SSH_COMMAND",
	"GIT_SSH_VARIANT",
	"GIT_TERMINAL_PROMPT",
	"GH_CONFIG_DIR",
	"GLAB_CONFIG_DIR",
	workspaceGitHTTPOriginEnv,
	workspaceGitHTTPSystemGitEnv,
	workspaceGitBinsEnv,
}

// codexGitConfigLimit bounds the per-entry variables a binding may add.
const codexGitConfigLimit = 32

// withCodexGitShellEnv lets a Codex tool shell inherit the live Git binding by
// name. It leaves argv alone when no binding is installed, so ordinary Codex
// invocations keep Codex's core default.
// ApplyCodexGitShellPolicy rewrites a Codex invocation so its tool shells can
// see only the environment names needed by the live Git binding. It must run
// after both HTTP and SSH bindings have populated the environment.
func ApplyCodexGitShellPolicy(argv []string, environment map[string]string) []string {
	return withCodexGitShellEnv(argv, environment)
}

func withCodexGitShellEnv(argv []string, environment map[string]string) []string {
	if len(argv) < 2 {
		return argv
	}
	// HTTP bindings carry the session relay and host map. SSH-only bindings
	// have no HTTP host or relay, but do carry the protocol/SSH binding.
	// GIT_CONFIG_COUNT >= 2 identifies the helper-backed HTTP binding when
	// the relay is unavailable during setup.
	count, _ := strconv.Atoi(strings.TrimSpace(environment["GIT_CONFIG_COUNT"]))
	hasHTTPBinding := strings.TrimSpace(environment[SessionGatewayEnv]) != "" && strings.TrimSpace(environment[GitHostsEnv]) != ""
	hasSSHBinding := strings.TrimSpace(environment["GIT_ALLOW_PROTOCOL"]) != "" ||
		strings.TrimSpace(environment["GIT_SSH_COMMAND"]) != "" || strings.TrimSpace(environment["GIT_SSH_VARIANT"]) != ""
	if !hasHTTPBinding && !hasSSHBinding && count < 2 {
		return argv
	}
	names := make([]string, 0, len(codexCoreShellEnv)+len(codexGitShellEnv)+8)
	names = append(names, codexCoreShellEnv...)
	if goruntime.GOOS == "windows" {
		names = append(names, codexWindowsShellEnv...)
	}
	for _, name := range codexGitShellEnv {
		if _, bound := environment[name]; bound {
			names = append(names, name)
		}
	}
	// An empty helper entry is meaningful: it clears every helper registered
	// before it. Bind each entry the binding defines by name, empty or not.
	var err error
	count, err = strconv.Atoi(strings.TrimSpace(environment["GIT_CONFIG_COUNT"]))
	if err != nil || count < 0 || count > codexGitConfigLimit {
		count = 0
	}
	for i := 0; i < count; i++ {
		suffix := strconv.Itoa(i)
		for _, prefix := range []string{"GIT_CONFIG_KEY_", "GIT_CONFIG_VALUE_"} {
			if _, bound := environment[prefix+suffix]; bound {
				names = append(names, prefix+suffix)
			}
		}
	}
	sort.Strings(names)
	names = slices.Compact(names)
	encoded, err := json.Marshal(names)
	if err != nil {
		return argv
	}
	const inheritPrefix = "shell_environment_policy.inherit="
	out := make([]string, 0, len(argv)+2)
	for _, arg := range argv {
		if strings.HasPrefix(arg, inheritPrefix) {
			arg = inheritPrefix + strconv.Quote("all")
		}
		out = append(out, arg)
	}
	// Config flags must stay ahead of the positional prompt, so insert them
	// after the last pair rather than trailing argv unconditionally.
	insert := len(out)
	for i := 0; i+1 < len(out); i++ {
		if out[i] == "-c" || out[i] == "--config" {
			insert = i + 2
		}
	}
	extra := []string{
		// Our allowlist is the boundary; without this Codex drops
		// GIT_CONFIG_KEY_* again through its built-in *KEY* pattern.
		"-c", "shell_environment_policy.ignore_default_excludes=true",
		"-c", "shell_environment_policy.include_only=" + string(encoded),
	}
	result := make([]string, 0, len(out)+len(extra))
	result = append(result, out[:insert]...)
	result = append(result, extra...)
	result = append(result, out[insert:]...)
	return result
}
