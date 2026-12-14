package runtime

import (
	"agentflow/internal/domain"
	"agentflow/internal/procwatch"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type dockerSandbox struct {
	id, name, workspace  string
	profile              domain.SandboxProfile
	requirements         SandboxRequirements
	dockerfile           domain.DockerfileDefinition
	imageCache           dockerImageCache
	privilegedSetting    privilegedSandboxSettingLookup
	limits               dockerSandboxLimits
	builtImage           string
	mu                   sync.Mutex
	browserMu            sync.Mutex
	started              bool
	gitToolsRoot         string
	gitDistributionReady bool
	mappedUserReady      bool
	dependencyCacheReady bool
	activeTerminals      int
	cliSetupOnce         sync.Once
	cliSetupGate         chan struct{}
	// execGate lets parallel branches exec concurrently (read side) while a
	// cwd-recovery Recreate (write side) waits for them instead of docker
	// rm-ing the container under a sibling's running command.
	execGate sync.RWMutex
}

func (s *dockerSandbox) ID() string        { return s.id }
func (s *dockerSandbox) Workspace() string { return s.workspace }
func (s *dockerSandbox) Driver() string    { return "docker" }

// Close tears the sandbox down by name rather than by the in-memory started
// flag. A worker that restarted inherits a live container but a fresh struct
// with started=false and no builtImage, so trusting those fields leaks the
// container and its image for good: nothing else ever removes them, and Docker
// cannot prune a container that is still "running".
func (s *dockerSandbox) Close(ctx context.Context) error {
	s.mu.Lock()
	s.started = false
	s.dependencyCacheReady = false
	image := s.builtImage
	gitTools := s.gitToolsRoot
	s.builtImage = ""
	s.mu.Unlock()
	if image == "" {
		image = tempDockerImageName(s.id)
	}
	err := removeDockerSandbox(ctx, s.name, image)
	if gitTools != "" {
		return errors.Join(err, os.RemoveAll(gitTools))
	}
	return err
}

// removeDockerSandbox drops a sandbox container. Per-run throwaway images
// (agentflow-tmp-*) are removed with it; content-hashed cache images stay so
// the next LOOP with the same Dockerfile does not rebuild from node:22.
func removeDockerSandbox(ctx context.Context, container, image string) error {
	if !dockerAvailable() {
		return nil
	}
	// Retry holds the engine state mutex across this call, so an unresponsive
	// daemon must not be able to block it indefinitely. rm -f is a SIGKILL and
	// the sweep retries every 20s, so giving up early costs nothing.
	ctx, cancel := context.WithTimeout(ctx, dockerTeardownTimeout)
	defer cancel()
	var err error
	if strings.TrimSpace(container) != "" {
		err = removeDockerWorkspaceContainers(ctx, container)
	}
	// A tag may already point to the replacement sandbox's image.
	if _, selected := ctx.Value(selectedContainersKey{}).(map[string]string); !selected && ephemeralDockerImage(image) {
		_ = exec.CommandContext(ctx, "docker", "rmi", "-f", image).Run()
	}
	return err
}

const (
	dockerTeardownTimeout    = 8 * time.Second
	legacyDockerScriptSuffix = "-scripts"
)

var errDockerWorkspaceNotReady = errors.New("docker workspace not ready")

func removeDockerWorkspaceContainers(ctx context.Context, container string) error {
	// Older runs can still own a script companion. Reclaim it with the workspace.
	return errors.Join(
		removeDockerContainer(ctx, container+legacyDockerScriptSuffix),
		removeDockerContainer(ctx, dockerBrowserContainerName(container)),
		removeDockerContainer(ctx, container),
	)
}

func removeDockerContainer(ctx context.Context, name string) error {
	if selected, ok := ctx.Value(selectedContainersKey{}).(map[string]string); ok {
		name = selected[name]
		if name == "" {
			return nil
		}
	}
	cmd := exec.CommandContext(ctx, "docker", "rm", "-f", name)
	// A CLI helper may inherit the output stream and outlive the killed CLI.
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if err != nil && !dockerObjectGone(string(out), err) {
		return fmt.Errorf("remove Docker container %s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// dockerAvailable keeps run teardown from spawning processes on control planes
// that only ever use the local driver. Cleanup runs per finished run and on a
// 20s sweep, so this is on a hot path.
var dockerAvailable = sync.OnceValue(func() bool {
	_, err := exec.LookPath("docker")
	return err == nil
})

var dockerReady struct {
	sync.Mutex
	checked time.Time
	ok      bool
}

// DockerReady reports whether the Docker daemon answers, cached for a minute
// because the UI asks on every page load.
func DockerReady() bool {
	dockerReady.Lock()
	defer dockerReady.Unlock()
	if time.Since(dockerReady.checked) < time.Minute {
		return dockerReady.ok
	}
	ok := false
	if dockerAvailable() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		ok = exec.CommandContext(ctx, "docker", "version", "--format", "{{.Server.Version}}").Run() == nil
		cancel()
	}
	dockerReady.checked, dockerReady.ok = time.Now(), ok
	return ok
}

func (s *dockerSandbox) Exec(ctx context.Context, command CommandSpec, sink EventSink) (string, error) {
	if command.NetworkIsolated {
		return s.execNetworkIsolated(ctx, command, sink)
	}
	if command.gitSSHRelay != nil {
		if err := RefreshWorkspaceGitTools(ctx, s); err != nil {
			return "", fmt.Errorf("%w: %w", errProcessNotStarted, &ConversationWorkspaceSetupError{Cause: err})
		}
	}
	if err := s.ensureStarted(ctx); err != nil {
		return "", fmt.Errorf("%w: %w", errProcessNotStarted, &ConversationWorkspaceSetupError{Cause: err})
	}
	s.execGate.RLock()
	out, err := s.execOnce(ctx, command, sink)
	s.execGate.RUnlock()
	if err != nil && isDockerCwdUnsafe(out, err) {
		s.execGate.Lock()
		recErr := s.Recreate(ctx)
		s.execGate.Unlock()
		if recErr != nil {
			return out, fmt.Errorf("current working directory is outside of container mount namespace: %w", err)
		}
		s.execGate.RLock()
		out, err = s.execOnce(ctx, command, sink)
		s.execGate.RUnlock()
		if err != nil && isDockerCwdUnsafe(out, err) {
			return out, fmt.Errorf("current working directory is outside of container mount namespace: %w", err)
		}
	}
	// docker CLI reports "No such exec instance" on stderr and exits 1.
	// The engine only sees `exit status 1` unless that daemon line is kept
	// on the error; Recreate here would docker rm a still-bound workspace.
	if err != nil {
		err = annotateDockerExecError(out, err)
		if isMissingDockerExec(err) {
			s.invalidate()
		}
	}
	return out, err
}

func (s *dockerSandbox) execOnce(ctx context.Context, command CommandSpec, sink EventSink) (out string, err error) {
	command, err = sandboxCommandEnvironment(ctx, command, s.profile.Environment)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errProcessNotStarted, err)
	}
	if err := s.prepareCommandGitTools(ctx, command.environment); err != nil {
		return "", fmt.Errorf("%w: %w", errProcessNotStarted, err)
	}
	command, cliPath, err := s.prepareSOPCLI(ctx, command)
	if err != nil {
		return "", err
	}
	command = prepareOpenCodeCommand(command, func() string { return s.openCodeVersion(ctx, command, cliPath) })
	if len(command.codexShellNames) > 0 {
		command.Argv, err = s.codexShellArgv(ctx, command)
		if err != nil {
			return "", fmt.Errorf("%w: %w", errProcessNotStarted, err)
		}
	}
	if relay := command.gitSSHRelay; relay != nil {
		stop, err := s.startGitSSHRelay(ctx, relay)
		if err != nil {
			if !relay.optional || ctx.Err() != nil {
				return "", fmt.Errorf("%w: %w", errProcessNotStarted, err)
			}
			command.environment = mergeEnvironmentMaps(command.environment)
			workspaceGitSSHUnavailable(command.environment, err)
		} else {
			defer stop()
		}
	}
	args := []string{"exec"}
	if command.Stdin != nil || isManagedClaude(command) {
		args = append(args, "-i")
	}
	secretEnv := mergeEnvironmentMaps(command.projectCredentialEnv, dockerBoundSecrets(command))
	for _, environment := range appendEnvironment(nil, s.dependencyCacheEnvironment(), s.profile.Environment, command.environment, secretEnv) {
		name, _, _ := strings.Cut(environment, "=")
		if _, secret := secretEnv[name]; secret {
			// Docker CLI reads sensitive values from its own environment.
			environment = name
		}
		args = append(args, "-e", environment)
	}
	if cliPath != "" {
		args = append(args, "-e", "AGENTFLOW_RUNTIME_CLI_PATH="+cliPath)
	}
	toolchain := s.toolchainExecEnv()
	args = append(args, toolchain...)
	args = append(args, s.name)
	argv := dockerProcessArgv(command)
	processFile := ""
	if command.OwnProcessGroup && (s.requirements.ConversationRoot != "" || len(toolchain) > 0) {
		if s.requirements.ConversationRoot != "" {
			processFile = filepath.Join(s.requirements.ConversationRoot, "home", "tmp", fmt.Sprintf("process-%d.pid", time.Now().UnixNano()))
		} else {
			processFile = fmt.Sprintf("/tmp/agentflow-process-%d.pid", time.Now().UnixNano())
		}
		argv = dockerConversationProcessArgv(processFile, argv)
		defer func() {
			stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			stopArgs := append(append(append([]string{"exec"}, toolchain...), s.name), dockerConversationStopArgv(processFile)...)
			if stopErr := exec.CommandContext(stopCtx, "docker", stopArgs...).Run(); stopErr != nil {
				err = errors.Join(err, fmt.Errorf("停止 CLI 子进程失败: %w", stopErr))
			}
		}()
	}
	args = append(args, argv...)
	cmd := exec.CommandContext(ctx, "docker", args...)
	if len(secretEnv) > 0 {
		cmd.Env = appendEnvironment(os.Environ(), secretEnv)
	}
	cmd.Stdin = command.Stdin
	return runCommand(cmd, sink, command)
}

// dockerBoundSecrets keeps provider keys and explicitly marked credentials
// off the Docker CLI command line. Runner bindings also enter through
// command.environment, without the control plane's credentialEnvKeys.
func dockerBoundSecrets(command CommandSpec) map[string]string {
	secrets := make(map[string]string)
	if gateway := command.environment[SessionGatewayEnv]; gateway != "" {
		secrets[SessionGatewayEnv] = gateway // the relay URL carries a command-scoped bearer
	}
	for _, name := range command.credentialEnvKeys {
		if value, ok := command.environment[name]; ok {
			secrets[name] = value
		}
	}
	for name, value := range command.environment {
		if value != "" && sensitiveProcessEnvironmentKey(name) {
			secrets[name] = value
		}
	}
	return secrets
}

// docker exec inherits image variables as well as the explicit -e settings.
// Inspect only names, then unset any aliases before starting the Codex process.
func (s *dockerSandbox) codexShellArgv(ctx context.Context, command CommandSpec) ([]string, error) {
	const names = `{{range .Config.Env}}{{println (index (split . "=") 0)}}{{end}}`
	out, err := exec.CommandContext(ctx, "docker", "inspect", "--format", names, s.name).Output()
	if err != nil {
		return nil, fmt.Errorf("inspect Codex sandbox environment: %w", err)
	}
	candidates := strings.Split(string(out), "\n")
	candidates = slices.AppendSeq(candidates, maps.Keys(s.profile.Environment))
	candidates = slices.AppendSeq(candidates, maps.Keys(command.environment))
	var unset []string
	for _, name := range candidates {
		if command.codexShellAlias(name) {
			unset = append(unset, "-u", name)
		}
	}
	if len(unset) == 0 {
		return command.Argv, nil
	}
	return slices.Concat([]string{"env"}, unset, command.Argv), nil
}

// execNetworkIsolated runs a single command (such as an evolution-replay
// verification gate) inside an ephemeral `--network none` Docker container
// sharing only the run workspace, without cutting off the main Agent container's
// model API network connectivity.
func (s *dockerSandbox) execNetworkIsolated(ctx context.Context, command CommandSpec, sink EventSink) (string, error) {
	if s.profile.Privileged {
		return "", fmt.Errorf("%w: 特权 Docker 沙箱不允许执行网络隔离门禁命令", errProcessNotStarted)
	}
	command, err := sandboxCommandEnvironment(ctx, command, s.profile.Environment)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errProcessNotStarted, err)
	}
	workspace, err := filepath.Abs(s.workspace)
	if err != nil {
		return "", fmt.Errorf("%w: sandbox workspace: %w", errProcessNotStarted, err)
	}
	image := strings.TrimSpace(s.builtImage)
	var release func()
	if image == "" {
		image, release, err = s.imageCache.acquire(ctx, workspace, s.dockerfile)
	} else {
		release, err = s.imageCache.retain(ctx, image)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", errProcessNotStarted, err)
	}
	defer release()
	userSpec := ""
	if os.Geteuid() != 0 {
		configured, err := exec.CommandContext(ctx, "docker", "image", "inspect", "--format", "{{.Config.User}}", image).CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("%w: inspect sandbox image user: %w: %s", errProcessNotStarted, err, strings.TrimSpace(string(configured)))
		}
		user, _, _ := strings.Cut(strings.TrimSpace(string(configured)), ":")
		if user == "" || user == "root" || user == "0" {
			userSpec = fmt.Sprintf("%d:%d", os.Geteuid(), os.Getegid())
		}
	}
	skipStorage := false
	if s.limits.storageBytes != 0 {
		// Reuse the parent workspace's actual policy, including a storage-driver
		// fallback already recorded when its container was created.
		metadata, inspectErr := inspectDockerWorkspace(ctx, s.name)
		if inspectErr != nil {
			return "", fmt.Errorf("%w: %w", errProcessNotStarted, inspectErr)
		}
		if metadata != nil {
			skipStorage = metadata.limitsLabel == s.limits.labelValue(true)
		} else if skipStorage, err = s.limits.skipStorageQuota(ctx); err != nil {
			return "", fmt.Errorf("%w: %w", errProcessNotStarted, err)
		}
	}
	gateName := dockerGateContainerName(s.id)
	args := dockerNetworkIsolatedRunArgs(gateName, workspace, image, s.profile, s.limits, skipStorage, userSpec, command)
	cmd := exec.CommandContext(ctx, "docker", args...)
	if secrets := dockerBoundSecrets(command); len(secrets) > 0 {
		cmd.Env = appendEnvironment(os.Environ(), secrets)
	}
	cmd.Stdin = command.Stdin
	out, runErr := runCommand(cmd, sink, command)
	if ctx.Err() != nil && gateName != "" {
		_ = exec.Command("docker", "rm", "-f", gateName).Run()
	}
	return out, runErr
}

func dockerGateContainerName(sandboxID string) string {
	base := safeID(sandboxID)
	if base == "" {
		base = "run"
	}
	return fmt.Sprintf("%sgate-%s-%d", dockerSandboxPrefix, base, time.Now().UTC().UnixNano()%1_000_000)
}

func dockerNetworkIsolatedRunArgs(
	containerName, workspace, image string,
	profile domain.SandboxProfile,
	limits dockerSandboxLimits,
	skipStorage bool,
	userSpec string,
	command CommandSpec,
) []string {
	args := []string{
		"run", "--rm", "--init",
	}
	if strings.TrimSpace(containerName) != "" {
		args = append(args, "--name", strings.TrimSpace(containerName))
	}
	args = append(args,
		"--label", "agentflow.managed=true",
		"--network", "none",
		"--cap-drop=ALL",
		"--security-opt", "no-new-privileges",
		"-v", workspace+":/workspace",
	)
	args = append(args, limits.createArgs(skipStorage)...)
	if strings.TrimSpace(userSpec) != "" {
		args = append(args, "--user", userSpec)
	}
	if profile.ReadOnlyRootFS {
		args = append(args, "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=256m")
	}
	if command.Stdin != nil {
		args = append(args, "-i")
	}
	secrets := dockerBoundSecrets(command)
	for _, envLine := range appendEnvironment(nil, profile.Environment, command.environment) {
		name, _, _ := strings.Cut(envLine, "=")
		if _, secret := command.projectCredentialEnv[name]; secret {
			continue
		}
		if _, secret := secrets[name]; secret {
			envLine = name
		}
		args = append(args, "-e", envLine)
	}
	argv := dockerWorkspaceExecArgv(command.Argv)
	args = append(args, "--entrypoint", argv[0], image)
	args = append(args, argv[1:]...)
	return args
}

func dockerProcessArgv(command CommandSpec) []string {
	if command.WorkingDir == "" {
		return dockerWorkspaceExecArgv(command.Argv)
	}
	return append([]string{"sh", "-lc", dockerMCPCallLaunch + dockerCLISharedPathSetup +
		`cd "$1" && shift && exec "$@"`, "conversation", command.WorkingDir}, dropShellLoginFlag(command.Argv)...)
}

// dockerWorkspaceExecArgv runs argv inside /workspace without docker exec -w.
// runc treats a failed getcwd after -w as exit 126 ("cwd outside mount namespace").
// The outer shell is a login shell so the image profile can set php/composer
// PATH; helper bin is prepended after that, and an inner `sh -lc` is demoted
// to `sh -c` so a second login does not wipe the workspace bin.
func dockerWorkspaceExecArgv(argv []string) []string {
	launch := dockerMCPCallLaunch + "PATH=$PATH:" + dockerCLISharedPath + "\nexport PATH\n"
	if len(argv) == 0 {
		return []string{"sh", "-lc", launch + "pwd"}
	}
	return append([]string{"sh", "-lc", launch + `exec "$0" "$@"`}, dropShellLoginFlag(argv)...)
}

const dockerMCPCallLaunch = `cd /workspace || exit
if [ -x /workspace/.agentflow/runtime/bin/agentflow-helper ]; then
  PATH=/workspace/.agentflow/runtime/bin:$PATH
  export PATH
fi
if [ -n "${` + workspaceGitBinsEnv + `:-}" ]; then
  git_bins="$` + workspaceGitBinsEnv + `"
  case "$git_bins" in
    ` + dockerGitToolsMount + "/" + workspaceGitHTTPBin + `:*)
      if [ -x "` + dockerGitToolsMount + "/" + workspaceGitDistribution + `/git" ]; then
        # Git still uses the managed transport if a nested login shell resets PATH.
        export GIT_EXEC_PATH="` + dockerGitToolsMount + "/" + workspaceGitDistribution + `/exec"
      else
        # An image without Git can install it and use the host-scoped helper directly.
        git_bins="${git_bins#` + dockerGitToolsMount + "/" + workspaceGitHTTPBin + `:}"
        export ` + workspaceGitHTTPSystemGitEnv + `=1
      fi
      ;;
  esac
  PATH="$git_bins:$PATH"
  export PATH
fi
if [ -n "${AGENTFLOW_RUNTIME_CLI_PATH:-}" ] && [ -d "$AGENTFLOW_RUNTIME_CLI_PATH" ]; then
  PATH=$PATH:$AGENTFLOW_RUNTIME_CLI_PATH
  export PATH
fi
` + toolchainPathSetup

// prepareSOPCLI is limited to the default binaries of registered providers.
// Explicit executable paths, shell tasks and already prepared chat commands
// retain their original argv.
func (s *dockerSandbox) prepareSOPCLI(ctx context.Context, command CommandSpec) (CommandSpec, string, error) {
	spec, ok := onDemandCLICatalog()[command.Provider]
	if !ok || len(command.Argv) == 0 || command.Argv[0] != spec.Binary {
		return command, "", nil
	}
	// Probe with the normal command user's PATH. This also finds installs
	// from earlier nodes without running the privileged preparation again.
	args := []string{"exec"}
	path, hasPath := command.environment["PATH"]
	if !hasPath {
		path, hasPath = s.profile.Environment["PATH"]
	}
	if hasPath {
		args = append(args, "-e", "PATH="+path)
	}
	args = append(append(args, s.toolchainExecEnv()...), s.name)
	args = append(args, dockerWorkspaceExecArgv([]string{"sh", "-c", dockerCLIProbe, "loopforge-cli-probe", spec.Binary})...)
	output, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err == nil {
		return command, "", nil
	}
	if !isDockerCLIMissing(err) {
		return command, "", fmt.Errorf("探测沙箱 CLI %s 失败：%w: %s", spec.Binary, err, conversationSetupOutput(output))
	}
	// The published image can use the existing, shared host installations.
	// Other sandboxes prepare the official CLI in the current container.
	cliPath, err := s.onDemandCLIPath(ctx, command)
	if err != nil || cliPath != "" {
		return command, cliPath, err
	}
	binary, err := s.ensureDockerCLI(ctx, command.Provider, "/workspace")
	if err != nil {
		return command, "", err
	}
	command.Argv = append([]string{binary}, command.Argv[1:]...)
	return command, "", nil
}

func isDockerCLIMissing(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 127
}

// onDemandCLIPath installs a CLI the published runtime image does not bundle
// (Claude Code and the npm agent CLIs) for sandboxes of that image, and returns
// the mounted bin directory. It is appended to PATH so a CLI shipped by an
// older image still takes precedence.
func (s *dockerSandbox) onDemandCLIPath(ctx context.Context, command CommandSpec) (string, error) {
	if len(command.Argv) == 0 || RuntimeCLIDir() == "" || isolatedRuntimeImage(s.dockerfile) == "" {
		return "", nil
	}
	spec, ok := onDemandCLICatalog()[command.Provider]
	if !ok || spec.Bundled || spec.InstallerURL != "" || command.Argv[0] != spec.Binary {
		return "", nil
	}
	if spec.Engine == "claude-code" {
		if _, err := EnsureClaudeCode(ctx); err != nil {
			return "", err
		}
		return ClaudeCodeBinDir(), nil
	}
	path, err := InstallOnDemandCLI(ctx, spec.Engine)
	if err != nil {
		return "", err
	}
	return filepath.Dir(path), nil
}

func dropShellLoginFlag(argv []string) []string {
	if len(argv) == 0 {
		return argv
	}
	switch filepath.Base(argv[0]) {
	case "sh", "bash", "dash", "zsh":
	default:
		return argv
	}
	out := []string{argv[0]}
	for _, arg := range argv[1:] {
		switch arg {
		case "-lc", "-cl":
			out = append(out, "-c")
		case "-l", "--login":
			continue
		default:
			out = append(out, arg)
		}
	}
	return out
}

func (s *dockerSandbox) Recreate(ctx context.Context) error {
	return s.start(ctx, dockerStartRecreate)
}

// invalidate drops the cached started flag without docker rm. The next
// ensureStarted revalidates: a live container on the same workspace bind is
// restarted and reused, and only a genuinely broken one gets recreated.
func (s *dockerSandbox) invalidate() {
	s.mu.Lock()
	s.started = false
	s.mu.Unlock()
}

// BindWorkspace starts the container against the current workspace inode.
// Unlike Recreate, a healthy container started after checkout is reused so
// later nodes and retries do not docker rm a live bind.
func (s *dockerSandbox) BindWorkspace(ctx context.Context) error {
	return s.ensureStarted(ctx)
}

func IsCwdMountFailure(err error) bool {
	return isDockerCwdUnsafe("", err)
}

// IsSandboxInterrupt reports deploy/restart teardown: context cancel, a
// SIGTERM'd helper, or Docker destroying the exec/container underneath us.
// These must park the node for resume instead of consuming MaxAttempts.
func IsSandboxInterrupt(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return true
	}
	// An image that never starts may report the same daemon message as a
	// running sandbox that disappeared. Only the latter can be resumed.
	if errors.Is(err, errDockerWorkspaceNotReady) {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "context canceled") ||
		strings.Contains(msg, "signal: killed") ||
		strings.Contains(msg, "signal: terminated") ||
		isMissingDockerExec(err)
}

func isMissingDockerExec(err error) bool {
	if err == nil {
		return false
	}
	return looksLikeDockerExecGone(err.Error())
}

func looksLikeDockerExecGone(text string) bool {
	msg := strings.ToLower(text)
	return strings.Contains(msg, "no such exec instance") ||
		strings.Contains(msg, "no such container") ||
		strings.Contains(msg, "container not found") ||
		(strings.Contains(msg, "error response from daemon") && strings.Contains(msg, "is not running"))
}

func annotateDockerExecError(out string, err error) error {
	if err == nil || looksLikeDockerExecGone(err.Error()) {
		return err
	}
	excerpt := dockerInterruptExcerpt(out)
	if excerpt == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, excerpt)
}

// dockerInterruptExcerpt returns the docker CLI's own failure line from the
// tail of out. Everything else in out is agent-controlled text, and an
// interrupt parks the node without consuming an attempt, so a build log that
// merely mentions "no such container" must not be able to requeue forever.
func dockerInterruptExcerpt(out string) string {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) > dockerInterruptTailLines {
		lines = lines[len(lines)-dockerInterruptTailLines:]
	}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		lower := strings.ToLower(line)
		if !strings.HasPrefix(lower, "error response from daemon:") && !strings.HasPrefix(lower, "error: no such") {
			continue
		}
		if !looksLikeDockerExecGone(lower) {
			continue
		}
		if len(line) > 300 {
			return domain.ClipUTF8(line, 300)
		}
		return line
	}
	return ""
}

const dockerInterruptTailLines = 5

func isDockerCwdUnsafe(out string, err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(out + "\n" + err.Error())
	// PID exhaustion can also produce "OCI runtime exec failed". Recreating
	// in that case would kill other commands and reset the sandbox's budget.
	return strings.Contains(msg, "outside of container mount") || strings.Contains(msg, "container breakout") ||
		strings.Contains(msg, "exit status 126") && !strings.Contains(msg, "oci runtime exec failed")
}

type dockerWorkspaceInspection struct {
	source          string
	legacyMasks     bool
	gitTools        string
	user            string
	passwd          string
	dependencyCache string
	imageID         string
	privileged      bool
	cgroupnsMode    string
	limitsLabel     string
	limits          dockerHostLimits
}

func inspectDockerWorkspace(ctx context.Context, name string) (*dockerWorkspaceInspection, error) {
	const format = `{"mounts":{{json .Mounts}},"imageID":{{json .Image}},"user":{{json .Config.User}},"privileged":{{.HostConfig.Privileged}},"cgroupnsMode":{{json .HostConfig.CgroupnsMode}},"limitsLabel":{{json (index .Config.Labels "` + dockerSandboxLimitsLabel + `")}},"limits":{"NanoCpus":{{.HostConfig.NanoCpus}},"Memory":{{.HostConfig.Memory}},"PidsLimit":{{json .HostConfig.PidsLimit}},"StorageOpt":{{json (index .HostConfig "StorageOpt")}}}}`
	out, err := exec.CommandContext(ctx, "docker", "inspect", "--type", "container", "--format", format, name).CombinedOutput()
	if dockerObjectGone(string(out), err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("docker inspect workspace: %w: %s", err, strings.TrimSpace(string(out)))
	}
	var config struct {
		Mounts []struct {
			Destination, Source string
			RW                  bool
		}
		User         string
		ImageID      string
		Privileged   bool
		CgroupnsMode string
		LimitsLabel  string
		Limits       dockerHostLimits
	}
	if err := json.Unmarshal(out, &config); err != nil {
		return nil, fmt.Errorf("decode Docker workspace for %s: %w", name, err)
	}
	workspace := &dockerWorkspaceInspection{user: config.User, imageID: config.ImageID, privileged: config.Privileged, cgroupnsMode: config.CgroupnsMode, limitsLabel: config.LimitsLabel, limits: config.Limits}
	for _, mount := range config.Mounts {
		switch mount.Destination {
		case "/workspace":
			workspace.source = mount.Source
		case dockerGitToolsMount:
			if !mount.RW {
				workspace.gitTools = mount.Source
			}
		case "/etc/passwd":
			if !mount.RW {
				workspace.passwd = mount.Source
			}
		case dependencyCacheMount:
			if mount.RW {
				workspace.dependencyCache = mount.Source
			}
		case "/workspace/.agentflow/isolation/empty-dir", "/workspace/.agentflow/isolation/empty-file":
			// Older containers keep these binds even when restarted.
			workspace.legacyMasks = true
		}
	}
	return workspace, nil
}

func dockerBindMatchesWorkspace(source, workspace string) bool {
	if strings.TrimSpace(source) == "" || strings.TrimSpace(workspace) == "" {
		return false
	}
	want, err := filepath.Abs(workspace)
	if err != nil {
		return false
	}
	got, err := filepath.Abs(source)
	if err != nil {
		return false
	}
	return filepath.Clean(got) == filepath.Clean(want)
}

// dockerSandboxesUnder maps sandbox container name -> workspace directory name
// for every container whose /workspace bind lives directly under root.
//
// Ownership is decided by the bind mount, not by the name, because a runner
// daemon sharing the host creates agentflow-rt-* containers against its own
// workspace root and cleans them up itself.
func dockerSandboxesUnder(ctx context.Context, root string) (map[string]string, error) {
	if !dockerAvailable() {
		return nil, nil
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	ids, err := exec.CommandContext(ctx, "docker", "ps", "-aq", "--filter", "name=^/"+dockerSandboxPrefix).Output()
	if err != nil {
		return nil, fmt.Errorf("docker ps: %w", err)
	}
	out, err := collectDockerSandboxMounts(ctx, strings.Fields(string(ids)))
	if err != nil {
		return nil, err
	}
	return parseDockerSandboxMounts(out, absRoot), nil
}

// dockerSandboxMountFormat is one inspect line: container name, tab, the host
// path bound at /workspace.
const dockerSandboxMountFormat = `{{.Name}}` + "\t" + `{{range .Mounts}}{{if eq .Destination "/workspace"}}{{.Source}}{{end}}{{end}}`

// collectDockerSandboxMounts inspects each container on its own. A container
// that disappears between ps and inspect is skipped; one failure used to abort
// the whole reclaim pass.
func collectDockerSandboxMounts(ctx context.Context, ids []string) (string, error) {
	var b strings.Builder
	for _, id := range ids {
		out, err := exec.CommandContext(ctx, "docker", "inspect", "-f", dockerSandboxMountFormat, id).CombinedOutput()
		if err != nil {
			if dockerObjectGone(string(out), err) {
				continue
			}
			return "", fmt.Errorf("docker inspect %s: %w: %s", id, err, strings.TrimSpace(string(out)))
		}
		line := strings.TrimSpace(string(out))
		if line == "" {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String(), nil
}

func dockerObjectGone(output string, err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(output + "\n" + err.Error())
	return strings.Contains(msg, "no such object") ||
		strings.Contains(msg, "no such container") ||
		strings.Contains(msg, "container not found")
}

// parseDockerSandboxMounts reads `docker inspect` lines of "name\tbindSource"
// and keeps only the containers bound one level under root.
func parseDockerSandboxMounts(out, absRoot string) map[string]string {
	found := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		name, source, ok := strings.Cut(strings.TrimSpace(line), "\t")
		name = strings.TrimPrefix(strings.TrimSpace(name), "/")
		source = strings.TrimSpace(source)
		if !ok || name == "" || source == "" {
			continue
		}
		abs, err := filepath.Abs(source)
		if err != nil || filepath.Dir(abs) != absRoot {
			continue
		}
		found[name] = filepath.Base(abs)
	}
	return found
}

func createDocker(ctx context.Context, id, workspace string, p domain.SandboxProfile, requirements SandboxRequirements, dockerfile domain.DockerfileDefinition) (Sandbox, error) {
	if strings.TrimSpace(dockerfile.Content) == "" {
		return nil, fmt.Errorf("docker sandbox requires a dockerfile")
	}
	setting, _ := ctx.Value(privilegedSandboxSettingKey{}).(privilegedSandboxSettingLookup)
	if p.Privileged {
		if err := checkPrivilegedSandbox(ctx, setting); err != nil {
			return nil, err
		}
	}
	limits, err := readDockerSandboxLimits(p)
	if err != nil {
		return nil, err
	}
	// Delay docker create until the first Exec so the bind-mount is taken
	// after prepareRepository has cloned into this directory. Creating the
	// container first, then letting git replace the workspace inode, is the
	// runc 126 "cwd outside mount namespace" failure.
	return &dockerSandbox{id: id, name: dockerContainerName(id), workspace: workspace, profile: p, requirements: requirements, dockerfile: dockerfile, limits: limits, privilegedSetting: setting}, nil
}

const dockerSandboxPrefix = "agentflow-"
const dockerTempImagePrefix = "agentflow-tmp-"

func dockerContainerName(id string) string { return dockerSandboxPrefix + id }

func tempDockerImageName(id string) string { return dockerTempImagePrefix + safeID(id) }

func ephemeralDockerImage(image string) bool {
	return strings.HasPrefix(strings.TrimSpace(image), dockerTempImagePrefix)
}

func dropEphemeralDockerImage(image string) {
	if !ephemeralDockerImage(image) {
		return
	}
	_ = exec.Command("docker", "rmi", "-f", image).Run()
}

func dockerImageExists(ctx context.Context, image string) bool {
	if strings.TrimSpace(image) == "" || !dockerAvailable() {
		return false
	}
	return exec.CommandContext(ctx, "docker", "image", "inspect", image).Run() == nil
}

var dockerImageLocks = struct {
	sync.Mutex
	active map[string]chan struct{}
}{active: make(map[string]chan struct{})}

// Serialize cold pulls and builds of the same image. Waiters retain their
// own cancellation and can retry if the first build fails.
func lockDockerImage(ctx context.Context, image string) (func(), error) {
	return lockDockerImageWithWait(ctx, image, nil)
}

func lockDockerImageWithWait(ctx context.Context, image string, onWait func()) (func(), error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		dockerImageLocks.Lock()
		active := dockerImageLocks.active[image]
		if active == nil {
			active = make(chan struct{})
			dockerImageLocks.active[image] = active
			dockerImageLocks.Unlock()
			return func() {
				dockerImageLocks.Lock()
				delete(dockerImageLocks.active, image)
				close(active)
				dockerImageLocks.Unlock()
			}, nil
		}
		dockerImageLocks.Unlock()
		if onWait != nil {
			onWait()
			onWait = nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-active:
		}
	}
}

func (s *dockerSandbox) ensureStarted(ctx context.Context) error {
	return s.start(ctx, dockerStartReuse)
}

// RefreshWorkspaceGitTools prepares Git mounts and the mapped Mac user at
// a workspace boundary. An in-use legacy container stays available.
func RefreshWorkspaceGitTools(ctx context.Context, sandbox Sandbox) error {
	s, ok := unwrapSandbox(sandbox).(*dockerSandbox)
	if !ok || !s.execGate.TryLock() {
		return nil
	}
	defer s.execGate.Unlock()
	return s.start(ctx, dockerStartRefreshGitTools)
}

func (s *dockerSandbox) reserveTerminal() func() {
	s.mu.Lock()
	s.activeTerminals++
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.activeTerminals--
		s.mu.Unlock()
	}
}

func (s *dockerSandbox) prepareCommandGitTools(ctx context.Context, env map[string]string) error {
	if env[workspaceGitBinsEnv] == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gitToolsRoot == "" {
		return errDockerGitToolsMountMissing
	}
	if s.gitDistributionReady || !strings.Contains(","+env[GitHostsEnv], ",http://") {
		return nil
	}
	if err := prepareDockerGitTools(ctx, s.gitToolsRoot, s.name); err != nil {
		return err
	}
	s.gitDistributionReady = true
	return nil
}

type dockerStartMode uint8

const (
	dockerStartReuse dockerStartMode = iota
	dockerStartRecreate
	dockerStartRefreshGitTools
)

func (s *dockerSandbox) start(ctx context.Context, mode dockerStartMode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if mode == dockerStartRefreshGitTools && (s.activeTerminals > 0 || s.started && s.gitToolsRoot != "" && s.mappedUserReady) {
		return nil
	}
	if mode == dockerStartReuse && s.started {
		return nil
	}
	name, workspace, p := s.name, s.workspace, s.profile
	if p.Privileged {
		if err := checkPrivilegedSandbox(ctx, s.privilegedSetting); err != nil {
			return err
		}
	}
	gitTools, err := dockerGitToolsDirectory(workspace, name)
	if err != nil {
		return err
	}
	container, err := inspectDockerWorkspace(ctx, name)
	if err != nil {
		return err
	}
	recreate := mode == dockerStartRecreate
	// mustRecreate covers changes the existing container cannot be kept
	// through: an explicit recreate, a different privilege boundary, resource
	// limits it does not enforce or the legacy mount layout.
	mustRecreate := recreate
	hasGitTools := false
	mappedUser := macDockerMappedUser()
	userReady := true
	if container != nil {
		if !dockerBindMatchesWorkspace(container.source, workspace) {
			return fmt.Errorf("docker sandbox %s is bound to %s, not %s", name, container.source, workspace)
		}
		mustRecreate = mustRecreate || container.privileged != p.Privileged || p.Privileged && container.cgroupnsMode == "host" || container.legacyMasks || !s.limits.matches(container)
		recreate = mustRecreate
		if container.dependencyCache != "" && !s.matchesDependencyCacheMount(container.dependencyCache, container.imageID) {
			recreate = true
		}
		hasGitTools = dockerBindMatchesWorkspace(container.gitTools, gitTools)
		userReady = mappedUser == "" || container.user != mappedUser ||
			dockerBindMatchesWorkspace(container.passwd, filepath.Join(gitTools, dockerMappedPasswd))
		if mode == dockerStartRefreshGitTools && !hasGitTools {
			active, err := dockerWorkspaceHasActiveExecs(ctx, name)
			if err != nil || active {
				return err
			}
			recreate = true
		}
	}
	s.started = false
	s.gitToolsRoot = ""
	s.gitDistributionReady = false
	s.mappedUserReady = false
	s.dependencyCacheReady = false
	reuse := func() {
		if hasGitTools {
			s.gitToolsRoot = gitTools
		}
		s.mappedUserReady = userReady
		s.dependencyCacheReady = s.matchesDependencyCacheMount(container.dependencyCache, container.imageID) && s.probeDependencyCache(ctx)
		if s.dependencyCacheReady {
			_ = touchDependencyCacheRoot(s.requirements.dependencyCacheRoot)
		}
		s.started = true
	}
	if container != nil && !recreate && !container.legacyMasks && startExistingDockerWorkspace(ctx, name, p.Privileged) {
		if mode == dockerStartRefreshGitTools && !userReady {
			userReady, err = dockerMappedUserExists(ctx, name)
			if err != nil {
				return err
			}
			if !userReady {
				active, err := dockerWorkspaceHasActiveExecs(ctx, name)
				if err != nil {
					return err
				}
				recreate = !active
			}
		}
		if !recreate {
			reuse()
			return nil
		}
	}
	// Rebuilding to pick up a new dependency cache mount, git tools or mapped
	// user needs the preloaded image, but starting the existing container does
	// not. Without the image, keep the container as it is rather than failing
	// the run.
	if container != nil && !mustRecreate && preloadedRuntimeImageMissing(ctx, s.dockerfile) && startExistingDockerWorkspace(ctx, name, p.Privileged) {
		reuse()
		return nil
	}
	skipStorage, err := s.limits.skipStorageQuota(ctx)
	if err != nil {
		return err
	}
	built, release, err := s.imageCache.acquire(ctx, workspace, s.dockerfile)
	if err != nil {
		return err
	}
	defer release()
	image := built
	args := []string{"--init"}
	if p.Privileged {
		args = append(args, "--privileged", "--cgroupns=private")
	} else {
		args = append(args, "--cap-drop=ALL", "--security-opt", "no-new-privileges")
	}
	args = append(args, "-v", workspace+":/workspace")
	if err := ensureDockerGitToolsDirectory(gitTools); err != nil {
		dropEphemeralDockerImage(built)
		return err
	}
	args = append(args, "--mount", "type=bind,src="+gitTools+",dst="+dockerGitToolsMount+",readonly")
	// Native installs own private (0700) workspaces as the service user.
	// Run default/root images as that user so both modes can use the same
	// workspace and leave files the service can clean up. Keep explicit
	// non-root image users.
	if os.Geteuid() != 0 {
		configured, err := exec.CommandContext(ctx, "docker", "image", "inspect", "--format", "{{.Config.User}}", image).CombinedOutput()
		if err != nil {
			return fmt.Errorf("inspect sandbox image user: %w: %s", err, strings.TrimSpace(string(configured)))
		}
		configuredUser := strings.TrimSpace(string(configured))
		user, _, _ := strings.Cut(configuredUser, ":")
		if user == "" || user == "root" || user == "0" {
			configuredUser = fmt.Sprintf("%d:%d", os.Geteuid(), os.Getegid())
			args = append(args, "--user", configuredUser)
		}
		if mappedUser != "" && configuredUser == mappedUser {
			passwd, err := prepareDockerMappedPasswd(ctx, image, gitTools)
			if err != nil {
				dropEphemeralDockerImage(built)
				return err
			}
			if passwd != "" {
				args = append(args, "--mount", "type=bind,src="+passwd+",dst=/etc/passwd,readonly")
			}
		}
	}
	network := strings.TrimSpace(os.Getenv("AGENTFLOW_DOCKER_NETWORK"))
	if s.profile.NetworkDisabled {
		network = "none"
	} else if s.requirements.ConversationRoot != "" || s.requirements.RunnerLoginRelay {
		_, relayNetwork, err := conversationDockerAccess(ctx)
		if err != nil {
			return err
		}
		if relayNetwork != "" {
			network = relayNetwork
		}
		args = append(args, "--add-host", "host.docker.internal:host-gateway")
	}
	if network != "" {
		args = append(args, "--network", network)
	}
	if root := s.requirements.ConversationRoot; root != "" {
		args = append(args, "-v", root+":"+root+":ro", "-v", filepath.Join(root, "home")+":"+filepath.Join(root, "home"), "-v", workspace+":"+filepath.Join(root, "ws"))
		guards, err := conversationGuardMounts(root)
		if err != nil {
			return err
		}
		args = append(args, guards...)
	}
	stateArgs, err := dockerAgentStateMountRequirements(s.requirements)
	if err != nil {
		return err
	}
	args = append(args, stateArgs...)
	if cliDir := RuntimeCLIDir(); cliDir != "" {
		if err := os.MkdirAll(cliDir, 0o755); err != nil {
			return fmt.Errorf("prepare runtime CLI directory: %w", err)
		}
		args = append(args, "--mount", "type=bind,src="+cliDir+",dst="+cliDir+",readonly")
	}
	if p.ReadOnlyRootFS {
		args = append(args, "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=256m")
	}
	if image == isolatedRuntimeImage(s.dockerfile) || inheritsPlatformEntrypoint(ctx, image) {
		args = append(args, "--entrypoint", "sh", image, "-lc", "trap : TERM INT; sleep infinity & wait")
	} else {
		args = append(args, image, "sh", "-lc", "trap : TERM INT; sleep infinity & wait")
	}
	// Resolve the replacement image and mounts before retiring the old
	// container. Its new ID invalidates old preparation receipts.
	if container != nil || recreate {
		if err := removeDockerWorkspaceContainers(ctx, name); err != nil {
			return err
		}
	}
	s.builtImage = built
	cachePath := s.dependencyCacheDirectory(ctx, image)
	createArgs := args
	if cachePath != "" {
		createArgs = append([]string{"--mount", "type=bind,src=" + cachePath + ",dst=" + dependencyCacheMount}, args...)
	}
	if err := s.limits.createContainer(ctx, name, createArgs, skipStorage); err != nil {
		// A Docker daemon may not share the local cache path. Preserve normal
		// sandbox behavior when only this optional bind cannot be created.
		if cachePath != "" && ctx.Err() == nil {
			cachePath = ""
			err = s.limits.createContainer(ctx, name, args, skipStorage)
		}
		if err != nil {
			dropEphemeralDockerImage(s.builtImage)
			s.builtImage = ""
			return err
		}
	}
	if s.limits != (dockerSandboxLimits{}) {
		created, err := inspectDockerWorkspace(ctx, name)
		if err == nil && !s.limits.matches(created) {
			err = fmt.Errorf("Docker daemon did not apply the configured sandbox resource limits")
		}
		if err != nil {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dockerTeardownTimeout)
			cleanupErr := removeDockerContainer(cleanupCtx, name)
			cancel()
			dropEphemeralDockerImage(s.builtImage)
			s.builtImage = ""
			return errors.Join(err, cleanupErr)
		}
	}
	if out, err := exec.CommandContext(ctx, "docker", "start", name).CombinedOutput(); err != nil {
		_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
		dropEphemeralDockerImage(s.builtImage)
		s.builtImage = ""
		return fmt.Errorf("docker start: %w: %s", err, out)
	}
	if err := waitDockerWorkspaceReady(ctx, name); err != nil {
		_ = exec.Command("docker", "rm", "-f", name).Run()
		s.started = false
		return err
	}
	if p.Privileged {
		if err := preparePrivilegedDockerCgroup(ctx, name); err != nil {
			_ = exec.Command("docker", "rm", "-f", name).Run()
			dropEphemeralDockerImage(s.builtImage)
			s.builtImage = ""
			s.started = false
			return err
		}
	}
	s.started = true
	s.gitToolsRoot = gitTools
	s.mappedUserReady = true
	s.dependencyCacheReady = cachePath != "" && s.probeDependencyCache(ctx)
	return nil
}

func startExistingDockerWorkspace(ctx context.Context, name string, privileged bool) bool {
	if err := exec.CommandContext(ctx, "docker", "start", name).Run(); err != nil {
		return false
	}
	if err := waitDockerWorkspaceReady(ctx, name); err != nil {
		return false
	}
	return !privileged || preparePrivilegedDockerCgroup(ctx, name) == nil
}

// Custom Dockerfiles can extend the installed platform image with tools or
// project files. Its API server is not a workspace supervisor. Keep other
// images' entrypoints, including wrappers that initialize a development image.
func inheritsPlatformEntrypoint(ctx context.Context, image string) bool {
	out, err := exec.CommandContext(ctx, "docker", "image", "inspect", "--format", "{{json .Config.Entrypoint}}", image).Output()
	return err == nil && strings.TrimSpace(string(out)) == `["/app/bin/agentflow"]`
}

// A previous worker can detach its workspace before all Docker execs have
// exited. Check the daemon before refreshing the workspace's Git mounts.
func dockerWorkspaceHasActiveExecs(ctx context.Context, name string) (bool, error) {
	out, err := exec.CommandContext(ctx, "docker", "inspect", "--type", "container", "--format", "{{len .ExecIDs}}", name).CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("inspect active Docker executions: %w: %s", err, out)
	}
	return strings.TrimSpace(string(out)) != "0", nil
}

const privilegedDockerCgroupSetupScript = `set -eu
[ -f /sys/fs/cgroup/cgroup.controllers ] && [ -w /sys/fs/cgroup/cgroup.subtree_control ] || exit 0
IFS= read -r cg < /proc/1/cgroup 2>/dev/null || exit 0
case "$cg" in
  0::/|0::/init) ;;
  *) exit 0 ;;
esac
mkdir -p /sys/fs/cgroup/init
printf '%s\n' "$$" > /sys/fs/cgroup/init/cgroup.procs 2>/dev/null || true
procs=$(cat /sys/fs/cgroup/cgroup.procs 2>/dev/null || true)
for p in $procs; do
  printf '%s\n' "$p" > /sys/fs/cgroup/init/cgroup.procs 2>/dev/null || true
done
for p in $(cat /sys/fs/cgroup/cgroup.procs 2>/dev/null || true); do
  printf '%s\n' "$p" > /sys/fs/cgroup/init/cgroup.procs 2>/dev/null || true
done
ctrls=$(cat /sys/fs/cgroup/cgroup.controllers 2>/dev/null || true)
[ -n "$ctrls" ] || exit 0
out=""
for c in $ctrls; do
  out="${out:+$out }+$c"
done
if ! printf '%s\n' "$out" > /sys/fs/cgroup/cgroup.subtree_control 2>/dev/null; then
  for c in $ctrls; do
    printf '+%s\n' "$c" > /sys/fs/cgroup/cgroup.subtree_control 2>/dev/null || true
  done
  enabled=$(cat /sys/fs/cgroup/cgroup.subtree_control 2>/dev/null || true)
  [ -n "$enabled" ] || exit 1
fi`

func preparePrivilegedDockerCgroup(ctx context.Context, name string) error {
	out, err := exec.CommandContext(ctx, "docker", "exec", "--user", "0:0", name, "sh", "-c", privilegedDockerCgroupSetupScript).CombinedOutput()
	if err != nil {
		return fmt.Errorf("prepare privileged sandbox cgroup: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func waitDockerWorkspaceReady(ctx context.Context, name string) error {
	deadline := time.Now().Add(20 * time.Second)
	var lastOut []byte
	var lastErr error
	for {
		cmd := exec.CommandContext(ctx, "docker", "exec", name, "sh", "-lc", "cd /workspace && pwd")
		lastOut, lastErr = cmd.CombinedOutput()
		if lastErr == nil && strings.Contains(string(lastOut), "/workspace") {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			if lastErr == nil {
				lastErr = fmt.Errorf("unexpected pwd output %q", strings.TrimSpace(string(lastOut)))
			}
			return fmt.Errorf("%w: %w: %s", errDockerWorkspaceNotReady, lastErr, strings.TrimSpace(string(lastOut)))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func dockerBuildArgs(image, contextDir string) []string {
	return []string{"build", "-t", image, contextDir}
}

func prepareDockerfileBuildContext(workspace string, dockerfile domain.DockerfileDefinition) (string, error) {
	if strings.TrimSpace(dockerfile.Content) == "" {
		return "", fmt.Errorf("dockerfile content is empty")
	}
	contextID, err := catalogDirName(dockerfile.ID)
	if err != nil {
		contextID = "default"
	}
	root, err := resetControlDirectory(workspace, "docker", contextID)
	if err != nil {
		return "", err
	}
	if err := writeManagedFile(workspace, filepath.Join(root, "Dockerfile"), []byte(dockerfile.Content), 0o600); err != nil {
		return "", err
	}
	for name, data := range dockerfile.Files {
		if err := domain.ValidateRelativeFilePath(name); err != nil {
			return "", fmt.Errorf("dockerfile file: %w", err)
		}
		if filepath.Base(name) == "Dockerfile" && filepath.Dir(filepath.FromSlash(name)) == "." {
			continue
		}
		target := filepath.Join(root, filepath.FromSlash(filepath.Clean(name)))
		rel, relErr := filepath.Rel(root, target)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return "", fmt.Errorf("invalid dockerfile file path %q", name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		if err := writeManagedFile(workspace, target, []byte(data), 0o644); err != nil {
			return "", err
		}
	}
	return root, nil
}

func ensureDockerImage(ctx context.Context, workspace string, dockerfile domain.DockerfileDefinition, image, legacyImage string) error {
	if dockerImageExists(ctx, image) {
		return nil
	}
	report := DockerBuildProgressObserver(ctx)
	var buildID string
	unlock, err := lockDockerImageWithWait(ctx, image, func() {
		if report != nil {
			buildID = rand.Text()
			report(domain.WorkspaceImageBuildProgress{ID: buildID, Step: "正在等待共享镜像构建"})
		}
	})
	finish := func(err error) error {
		if buildID != "" {
			report(domain.WorkspaceImageBuildProgress{ID: buildID, Done: true, Failed: err != nil})
		}
		return err
	}
	if err != nil {
		return finish(err)
	}
	defer unlock()
	if dockerImageExists(ctx, image) {
		return finish(nil)
	}
	// Retag an existing cache before using it so older engines sweeping legacy
	// names cannot remove the reference this sandbox is about to create from.
	// Keep the old tag available to engines and runners that still use it.
	if dockerImageExists(ctx, legacyImage) && exec.CommandContext(ctx, "docker", "tag", legacyImage, image).Run() == nil {
		return finish(nil)
	}
	contextDir, err := prepareDockerfileBuildContext(workspace, dockerfile)
	if err != nil {
		return finish(err)
	}
	args := dockerBuildArgs(image, contextDir)
	watch := dockerBuildWatch(dockerfile)

	build := func(ctx context.Context) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "docker", args...)
		if report != nil {
			cmd.Env = append(cmd.Environ(), "BUILDKIT_PROGRESS=plain")
		}
		return cmd
	}
	if report != nil {
		if buildID == "" {
			buildID = rand.Text()
		}
		step := "启动构建"
		report(domain.WorkspaceImageBuildProgress{ID: buildID, Step: step})
		watch.OnLine = func(line string) {
			if next := dockerBuildStep(line); next != "" && next != step {
				step = next
				report(domain.WorkspaceImageBuildProgress{ID: buildID, Step: step})
			}
		}
	}
	tail, err := procwatch.Run(ctx, build, watch)
	finish(err)
	if err != nil {
		// Only the tail: a build killed after minutes of apt output used to
		// carry all of it in the error.
		return fmt.Errorf("docker build: %w: %s", err, tail)
	}
	return nil
}

// A Dockerfile step can work quietly for an arbitrary amount of time.
// Apply an output-based limit only when explicitly configured.
const (
	dockerBuildStallEnv   = "AGENTFLOW_DOCKER_BUILD_STALL_TIMEOUT"
	dockerBuildTimeoutEnv = "AGENTFLOW_DOCKER_BUILD_TIMEOUT"
)

func dockerBuildWatch(dockerfile domain.DockerfileDefinition) procwatch.Options {
	name := strings.TrimSpace(dockerfile.Name)
	if name == "" {
		name = strings.TrimSpace(dockerfile.ID)
	}
	label := "构建沙箱镜像"
	if name != "" {
		label += " " + name
	}
	return procwatch.Options{
		Stage: "image", Label: label,
		Stall: procwatch.DurationEnv(dockerBuildStallEnv, 0), StallEnv: dockerBuildStallEnv,
		Timeout: procwatch.DurationEnv(dockerBuildTimeoutEnv, 0), TimeoutEnv: dockerBuildTimeoutEnv,
	}
}

func isolatedRuntimeImage(dockerfile domain.DockerfileDefinition) string {
	if !isBuiltInIsolatedDockerfile(dockerfile) {
		return ""
	}
	return strings.TrimSpace(os.Getenv("AGENTFLOW_ISOLATED_IMAGE"))
}

// DockerfileReusesRuntimeImage reports whether this recipe runs on the platform
// image (AGENTFLOW_ISOLATED_IMAGE) instead of building its own. Such a recipe
// is never built: when the image is absent from the daemon the sandbox cannot
// start at all, so the engine reports a configuration error instead of
// announcing a first build that will not happen.
func DockerfileReusesRuntimeImage(content string) bool {
	return isBuiltInIsolatedDockerfile(domain.DockerfileDefinition{Content: content})
}

// IsolatedRuntimeImage is the platform image built-in recipes run on. It is
// empty when the deployment did not preload one and the recipe is built.
func IsolatedRuntimeImage() string {
	return strings.TrimSpace(os.Getenv("AGENTFLOW_ISOLATED_IMAGE"))
}

func preloadedRuntimeImageMissing(ctx context.Context, dockerfile domain.DockerfileDefinition) bool {
	image := isolatedRuntimeImage(dockerfile)
	return image != "" && !dockerImageExists(ctx, image)
}

// RuntimeImageMissingError tells the operator which image the deployment
// promised and how to provide it, instead of reporting a failed start.
func RuntimeImageMissingError(image string) error {
	return fmt.Errorf("isolated runtime image %q is not available in the sandbox Docker daemon. "+
		"该镜像由 AGENTFLOW_ISOLATED_IMAGE 指定，需先在沙箱所在主机的 Docker 中 pull 或 load（./start.sh export-images / load-images）后再重试", image)
}

const (
	isolatedDockerfileHeader     = "FROM node:22-bookworm\nRUN apt-get update && apt-get install -y --no-install-recommends "
	isolatedDockerfilePackages   = "git openssh-client python3 ripgrep ca-certificates curl && rm -rf /var/lib/apt/lists/*\n"
	isolatedDockerfileBase       = isolatedDockerfileHeader + "gh " + isolatedDockerfilePackages
	legacyIsolatedDockerfileBase = isolatedDockerfileHeader + isolatedDockerfilePackages
	isolatedDockerfileCLIs       = "RUN npm install -g @openai/codex @anthropic-ai/claude-code\nARG CODEBUDDY_PACKAGE=@tencent-ai/codebuddy-code\nRUN if [ -n \"$CODEBUDDY_PACKAGE\" ]; then npm install -g \"$CODEBUDDY_PACKAGE\"; fi\nWORKDIR /workspace\n"
	seededIsolatedDockerfileCLIs = "RUN npm install -g @openai/codex @anthropic-ai/claude-code @tencent-ai/codebuddy-code\nWORKDIR /workspace\n"
)

// IsolatedDockerfile is the default runtime recipe. The standard built-in and
// seeded recipes, including older versions without gh, reuse AGENTFLOW_ISOLATED_IMAGE.
const IsolatedDockerfile = isolatedDockerfileBase + isolatedDockerfileCLIs

func isBuiltInIsolatedDockerfile(dockerfile domain.DockerfileDefinition) bool {
	if len(dockerfile.Files) != 0 {
		return false
	}
	switch dockerfile.Content {
	case IsolatedDockerfile, isolatedDockerfileBase + seededIsolatedDockerfileCLIs,
		legacyIsolatedDockerfileBase + isolatedDockerfileCLIs, legacyIsolatedDockerfileBase + seededIsolatedDockerfileCLIs:
		return true
	default:
		return false
	}
}

func effectiveIsolatedDockerfile(dockerfile domain.DockerfileDefinition) domain.DockerfileDefinition {
	if !isBuiltInIsolatedDockerfile(dockerfile) {
		return dockerfile
	}
	if os.Getenv("AGENTFLOW_SKIP_CODEBUDDY_INSTALL") == "1" {
		dockerfile.Content = strings.Replace(IsolatedDockerfile, "ARG CODEBUDDY_PACKAGE=@tencent-ai/codebuddy-code", "ARG CODEBUDDY_PACKAGE=", 1)
	} else {
		dockerfile.Content = strings.Replace(dockerfile.Content, legacyIsolatedDockerfileBase, isolatedDockerfileBase, 1)
	}
	return dockerfile
}
