package runtime

import (
	"path/filepath"
	"strings"
)

// LoopForge advertises script nodes as "Shell (bash/sh)", and verification
// gates run user-authored shell commands through the same launcher. Both are
// spawned as "sh -lc", which on Debian-based images means dash: it rejects
// bash-only options such as "set -o pipefail" with
// "set: Illegal option -o pipefail" and exits before the script body runs.
//
// Prefer bash for those payloads while keeping sh as the fallback, so small
// images without bash (BusyBox ash) behave exactly as before. The relay runs
// the payload through a non-login "bash -c": the outer "sh -lc" already loaded
// the login environment, and a second login shell would rewrite PATH inside
// Docker (dockerWorkspaceExecArgv deliberately demotes the inner shell for the
// same reason).
const bashShellRelayPrefix = "if command -v bash >/dev/null 2>&1; then\n  exec bash -c "

// preferBashShell wraps one shell payload. The whole payload moves inside the
// bash invocation, so a preamble injected ahead of it (for example the
// agentflow() helper function for unisolated local sandboxes) is defined in
// the bash process that runs the script rather than in the sh process it
// replaces. A payload that is already relayed is returned unchanged.
func preferBashShell(payload string) string {
	if strings.TrimSpace(payload) == "" || strings.HasPrefix(payload, bashShellRelayPrefix) {
		return payload
	}
	return bashShellRelayPrefix + shellSingleQuote(payload) + "\nfi\n" + payload
}

// PreferBashShellArgv rewrites a shell command argv (sh -lc / sh -c ...) so the
// command string prefers bash. Other argv values, including agent CLI
// invocations that are not shell command strings, are returned unchanged.
func PreferBashShellArgv(argv []string) []string {
	if len(argv) < 3 {
		return argv
	}
	switch filepath.Base(argv[0]) {
	case "sh", "dash", "ash", "ksh", "zsh":
	default:
		return argv
	}
	for i := 1; i < len(argv)-1; i++ {
		switch argv[i] {
		case "-c", "-lc", "-cl":
			out := append([]string{}, argv...)
			out[i+1] = preferBashShell(out[i+1])
			return out
		}
	}
	return argv
}
