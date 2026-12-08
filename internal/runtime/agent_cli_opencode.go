package runtime

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var openCodeRunArgs = []string{"run", "--format", "json", "--thinking"}

const openCodeApprovalVersionEnv = "AGENTFLOW_OPENCODE_APPROVAL_VERSION"

// openCodeVersionOverrideEnv pins the generation a deployment drives. The probe
// reads the real binary and is right most of the time, but it can fail (a
// security sandbox that swallows --version) or lag behind a fork. An operator
// who knows the installed generation sets this and the probe is skipped.
// Accepted values: empty or "auto" (probe), "1", "2" (a leading major version
// such as "2.4.4" also works).
const openCodeVersionOverrideEnv = "AGENTFLOW_OPENCODE_CLI_VERSION"

func openCodeVersionOverride() (int, error) {
	raw := strings.TrimSpace(os.Getenv(openCodeVersionOverrideEnv))
	if raw == "" || raw == "auto" {
		return 0, nil
	}
	major, _, _ := strings.Cut(raw, ".")
	if major == "1" || major == "2" {
		return strconv.Atoi(major)
	}
	return 0, fmt.Errorf("%s 只能填 1、2、auto 或留空，当前是 %q", openCodeVersionOverrideEnv, raw)
}

// The command keeps the V1 variant flag so older runners can still launch it.
// The executing machine rewrites argv and the generated configuration once it
// knows which binary will run, and that lookup now happens on every run.
// configHome is the host-side HOME, which only differs from environment["HOME"]
// when the command runs in Docker; empty means HOME already is a host path.
func prepareOpenCodeCommand(command CommandSpec, configHome string, version func() string) (CommandSpec, error) {
	if command.Provider != AgentCLIOpenCode || len(command.Argv) < 2 || command.Argv[1] != "run" {
		return command, nil
	}
	_, approval := command.environment[openCodeApprovalVersionEnv]
	number, err := openCodeVersionOverride()
	if err != nil {
		return command, err
	}
	if number == 0 {
		major, _, _ := strings.Cut(version(), ".")
		number, err = strconv.Atoi(major)
	}
	if err != nil {
		if approval {
			// 2.x drops the V1 plugin export without a word, and a run with no
			// hook executes tools unapproved. An unknown version stops the turn.
			return command, fmt.Errorf("无法确认 OpenCode 版本，审批钩子形状未知，已拒绝启动")
		}
		return command, nil
	}
	if number < 2 {
		return command, nil
	}
	if command.AgentCLI.Effort != "" {
		command.Argv = openCodeV2VariantArgv(command)
	}
	if approval {
		// Keep the current turn's approval hook and gateway environment in
		// the same server, instead of attaching to an earlier turn's daemon.
		command.Argv = slices.Insert(slices.Clone(command.Argv), 2, "--standalone")
		command.environment = mergeEnvironmentMaps(command.environment, map[string]string{openCodeApprovalVersionEnv: "2"})
	}
	return openCodeV2Config(command, configHome)
}

func openCodeV2VariantArgv(command CommandSpec) []string {
	argv := command.Argv
	modelFlag := len(openCodeRunArgs) + 1
	if command.AgentCLI.Effort == "" || command.AgentCLI.Model == "" ||
		len(argv) < modelFlag+4 || !slices.Equal(argv[1:modelFlag], openCodeRunArgs) ||
		argv[modelFlag] != "-m" || argv[modelFlag+1] != "agentflow/"+command.AgentCLI.Model {
		return argv
	}

	variant := modelFlag + 2
	if argv[variant] == "-s" {
		variant += 2
	}
	if len(argv) <= variant+1 || argv[variant] != "--variant" || argv[variant+1] != command.AgentCLI.Effort {
		return argv
	}

	argv = slices.Clone(argv)
	argv[modelFlag+1] += "#" + command.AgentCLI.Effort
	return slices.Delete(argv, variant, variant+2)
}

// PrepareHostOpenCodeCommand handles the runner's direct host execution path.
func PrepareHostOpenCodeCommand(ctx context.Context, workspace string, command CommandSpec) (CommandSpec, error) {
	return prepareNativeOpenCodeCommand(ctx, nil, workspace, command, nil)
}

func prepareNativeOpenCodeCommand(ctx context.Context, sandbox *processSandbox, workspace string, command CommandSpec, profile map[string]string) (CommandSpec, error) {
	return prepareOpenCodeCommand(command, "", func() string {
		binary := command.Argv[0]
		if !filepath.IsAbs(binary) {
			switch {
			case strings.ContainsRune(binary, filepath.Separator):
				dir := command.WorkingDir
				if dir == "" {
					dir = workspace
				}
				binary = filepath.Join(dir, binary)
			case sandbox == nil:
				path, err := exec.LookPath(binary)
				if err != nil {
					return ""
				}
				binary = path
			}
		}
		if filepath.IsAbs(binary) {
			if version, _ := cliInstallationVersion(AgentCLIOpenCode, binary); version != "" {
				return version
			}
		}
		probe := CommandSpec{Provider: AgentCLIOpenCode, Argv: []string{binary}, managedCLIInstall: command.managedCLIInstall}
		if path, ok := command.environment["PATH"]; ok {
			probe.environment = map[string]string{"PATH": path}
		} else if path, ok := profile["PATH"]; ok {
			probe.environment = map[string]string{"PATH": path}
		}
		return probeHostCLIVersion(ctx, sandbox, probe)
	})
}

// Resolve the executable in the same container, working directory and PATH as
// the actual run. The version subprocess needs none of the bound credentials.
func (s *dockerSandbox) openCodeVersion(ctx context.Context, command CommandSpec, cliPath string) string {
	ctx, cancel := context.WithTimeout(ctx, cliVersionTimeout)
	defer cancel()
	args := []string{"exec"}
	for _, key := range []string{"PATH", "HOME", workspaceGitBinsEnv} {
		value, ok := command.environment[key]
		if !ok {
			value, ok = s.profile.Environment[key]
		}
		if ok {
			args = append(args, "-e", key+"="+value)
		}
	}
	if cliPath != "" {
		args = append(args, "-e", "AGENTFLOW_RUNTIME_CLI_PATH="+cliPath)
	}
	args = append(args, s.toolchainExecEnv()...)
	args = append(args, s.name)
	probe := CommandSpec{
		Argv:       []string{"sh", "-c", dockerOpenCodeVersion, "loopforge-opencode-version", command.Argv[0]},
		WorkingDir: command.WorkingDir,
	}
	args = append(args, dockerProcessArgv(probe)...)
	return cliVersionFromOutput(AgentCLIOpenCode, runCLIVersionProbe(exec.CommandContext(ctx, "docker", args...)))
}

const dockerOpenCodeVersion = `set -eu
binary=$(command -v "$1")
case "$binary" in
  /*) ;;
  *) binary="$PWD/$binary" ;;
esac
probe_home=$(mktemp -d /tmp/loopforge-opencode-version.XXXXXXXX)
trap 'rm -rf -- "$probe_home"' EXIT
cd "$probe_home"
ulimit -f 16
if command -v timeout >/dev/null 2>&1; then
  set -- timeout -k 1 4 "$binary" --version
else
  set -- "$binary" --version
fi
env -i "PATH=$PATH" "HOME=$probe_home" "TMPDIR=$probe_home" "$@" </dev/null >"$probe_home/output" 2>&1
cat "$probe_home/output"
`
