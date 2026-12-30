package runtime

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var openCodeRunArgs = []string{"run", "--format", "json", "--thinking"}

const openCodeApprovalVersionEnv = "AGENTFLOW_OPENCODE_APPROVAL_VERSION"

// Keep building the V1 variant flag so older runners can launch the command.
// The executing machine adapts it after selecting the actual OpenCode binary.
func prepareOpenCodeCommand(command CommandSpec, version func() string) CommandSpec {
	_, approval := command.environment[openCodeApprovalVersionEnv]
	if command.Provider != AgentCLIOpenCode || len(command.Argv) < 2 || command.Argv[1] != "run" || (command.AgentCLI.Effort == "" && !approval) {
		return command
	}
	major, _, _ := strings.Cut(version(), ".")
	if number, err := strconv.Atoi(major); err != nil || number < 2 {
		return command
	}
	command.Argv = openCodeV2VariantArgv(command)
	if approval {
		// Keep the current turn's approval hook and gateway environment in
		// the same server, instead of attaching to an earlier turn's daemon.
		command.Argv = slices.Insert(slices.Clone(command.Argv), 2, "--standalone")
		command.environment = mergeEnvironmentMaps(command.environment, map[string]string{openCodeApprovalVersionEnv: "2"})
	}
	return command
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
func PrepareHostOpenCodeCommand(ctx context.Context, workspace string, command CommandSpec) CommandSpec {
	return prepareNativeOpenCodeCommand(ctx, nil, workspace, command, nil)
}

func prepareNativeOpenCodeCommand(ctx context.Context, sandbox *processSandbox, workspace string, command CommandSpec, profile map[string]string) CommandSpec {
	return prepareOpenCodeCommand(command, func() string {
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

// On a fresh private HOME, OpenCode waits for an npm install of
// @opencode-ai/plugin even when no plugin imports it. Roles use no such
// imports and the chat approval hook is self-contained. Seed the two
// manifests and create node_modules last, as OpenCode checks all three.
// Leave any existing dependency setup or local role plugins to OpenCode.
const openCodePluginNodeModules = ".config/opencode/node_modules"

var openCodePluginDependencyFiles = []struct{ rel, data string }{
	{".config/opencode/package.json", `{"dependencies":{"@opencode-ai/plugin":"*"}}`},
	{".config/opencode/package-lock.json", `{"lockfileVersion":3,"requires":true,"packages":{"":{"dependencies":{"@opencode-ai/plugin":"*"}}}}`},
}

func seedOpenCodePluginDependencies(home AgentCLIHome) error {
	root, err := openAgentCLIHome(home)
	if err != nil {
		return err
	}
	defer root.Close()
	existing := []string{openCodePluginNodeModules, openCodePluginDependencyFiles[0].rel, openCodePluginDependencyFiles[1].rel}
	if home.workspace {
		for _, dir := range []string{".config", ".config/opencode"} {
			if err := ensureRootDirectory(root, dir); err != nil {
				return err
			}
		}
		existing = append(existing, ".config/opencode/plugin", ".config/opencode/plugins", ".config/opencode/opencode.jsonc", ".config/opencode/config.json")
	}
	for _, rel := range existing {
		if _, err := root.Lstat(rel); err == nil {
			return nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, file := range openCodePluginDependencyFiles {
		f, err := root.OpenFile(file.rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = f.WriteString(file.data)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	return root.Mkdir(openCodePluginNodeModules, 0o700)
}
