package runtime

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// agentCLIFlagProbeTimeout bounds one help probe. The probed flag is optional,
// so an unresponsive CLI must not delay the turn: the flag is kept when the
// probe cannot finish in time.
const agentCLIFlagProbeTimeout = 5 * time.Second

type agentCLIFlagProbeKey struct {
	binary string
	size   int64
	mtime  int64
	flag   string
}

var (
	agentCLIFlagProbesMu sync.Mutex
	agentCLIFlagProbes   = map[agentCLIFlagProbeKey]bool{}
)

// dropUnsupportedAgentCLIFlags removes optional argv entries the resolved CLI
// rejects. OpenCode's --variant selects a model variant and is newer than the
// flags the platform treats as required (see managedcli.providerSpecs); an
// older build answers "Unrecognized flag: --variant" and exits before doing
// any work. Dropping it falls back to the model's default variant instead of
// failing the whole turn.
func dropUnsupportedAgentCLIFlags(kind string, argv []string) []string {
	if kind != AgentCLIOpenCode || len(argv) < 2 || !slices.Contains(argv, "--variant") {
		return argv
	}
	if agentCLIAdvertisesFlag(argv[0], "run", "--variant") {
		return argv
	}
	return dropArgWithValue(argv, "--variant")
}

// agentCLIAdvertisesFlag reports whether the resolved CLI lists flag in the
// help of subcommand. A CLI that cannot be probed counts as supporting the
// flag: callers only drop optional arguments, and an unknown binary must keep
// the previous behaviour. Results are cached by executable identity (path,
// size, mtime) so a CLI update is picked up without one probe per turn.
func agentCLIAdvertisesFlag(binary, subcommand, flag string) bool {
	binary = strings.TrimSpace(binary)
	if binary == "" || flag == "" {
		return true
	}
	path := binary
	if !strings.ContainsAny(binary, `/\`) {
		resolved, err := exec.LookPath(binary)
		if err != nil {
			return true
		}
		path = resolved
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return true
	}
	key := agentCLIFlagProbeKey{binary: path, size: info.Size(), mtime: info.ModTime().UnixNano(), flag: flag}
	agentCLIFlagProbesMu.Lock()
	cached, ok := agentCLIFlagProbes[key]
	agentCLIFlagProbesMu.Unlock()
	if ok {
		return cached
	}
	supported := probeAgentCLIFlag(path, subcommand, flag)
	agentCLIFlagProbesMu.Lock()
	agentCLIFlagProbes[key] = supported
	agentCLIFlagProbesMu.Unlock()
	return supported
}

func probeAgentCLIFlag(binary, subcommand, flag string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), agentCLIFlagProbeTimeout)
	defer cancel()
	args := make([]string, 0, 2)
	if subcommand != "" {
		args = append(args, subcommand)
	}
	args = append(args, "--help")
	out, _ := exec.CommandContext(ctx, binary, args...).CombinedOutput()
	if len(bytes.TrimSpace(out)) == 0 {
		// Nothing to classify: keep the flag rather than guess.
		return true
	}
	pattern := regexp.MustCompile(regexp.QuoteMeta(flag) + `(?:[\s,=<\[\]]|$)`)
	return pattern.Match(out)
}
