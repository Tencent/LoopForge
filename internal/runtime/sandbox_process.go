package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"agentflow/internal/domain"
)

func appendEnvironment(base []string, overlays ...map[string]string) []string {
	values := map[string]string{}
	order := make([]string, 0, len(base))
	for _, item := range base {
		key, _, ok := strings.Cut(item, "=")
		if !ok || key == "" {
			continue
		}
		if _, exists := values[key]; !exists {
			order = append(order, key)
		}
		values[key] = item
	}
	for _, overlay := range overlays {
		keys := make([]string, 0, len(overlay))
		for key := range overlay {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if _, exists := values[key]; !exists {
				order = append(order, key)
			}
			values[key] = key + "=" + overlay[key]
		}
	}
	out := make([]string, 0, len(order))
	for _, key := range order {
		out = append(out, values[key])
	}
	return out
}

func controlledBaseEnvironment(base []string) []string {
	blocked := []string{
		"CODEBUDDY_API_KEY=", "CODEBUDDY_AUTH_TOKEN=", "CODEBUDDY_BASE_URL=", "CODEBUDDY_CONFIG_DIR=",
		"OPENAI_API_KEY=", "CODEX_API_KEY=", "OPENAI_BASE_URL=",
		"ANTHROPIC_API_KEY=", "ANTHROPIC_AUTH_TOKEN=", "ANTHROPIC_BASE_URL=",
		"CLAUDE_CODE_OAUTH_TOKEN=", "CODEX_HOME=", "CLAUDE_CONFIG_DIR=",
		"CLAUDE_CODE_USE_BEDROCK=", "CLAUDE_CODE_USE_VERTEX=", "CLAUDE_CODE_USE_FOUNDRY=",
		"CODEBUDDY_INTERNET_ENVIRONMENT=",
		"AGENTFLOW_GIT_TOKEN=",
		"AGENTFLOW_PROJECT_CREDENTIAL_KEY=",
		"GH_TOKEN=",
		"GITHUB_TOKEN=",
		"AGENTFLOW_MCP_CONFIG=",
		"AGENTFLOW_BIN=",
		"GIT_CONFIG_COUNT=",
		"GIT_CONFIG_KEY_",
		"GIT_CONFIG_VALUE_",
		"GIT_ASKPASS=",
		"SSH_ASKPASS=",
		"SSH_AUTH_SOCK=",
		"GIT_SSH=",
		"GIT_SSH_COMMAND=",
		"GIT_SSH_VARIANT=",
		// A commit identity exported for the control plane process (common in
		// containers and CI) would override the requester's identity that
		// bindWorkspaceGitEnvironment installs as the Git system default.
		"GIT_AUTHOR_NAME=",
		"GIT_AUTHOR_EMAIL=",
		"GIT_COMMITTER_NAME=",
		"GIT_COMMITTER_EMAIL=",
	}
	// Apply this even to non-agent subprocesses. Otherwise a different
	// provider or an unbound shell can inherit the host's gateway credentials.
	for _, name := range agentCLIHostEnv {
		blocked = append(blocked, name+"=")
	}
	filtered := make([]string, 0, len(base))
	for _, entry := range base {
		drop := false
		for _, prefix := range blocked {
			if strings.HasPrefix(entry, prefix) {
				drop = true
				break
			}
		}
		if !drop {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

type processSandbox struct {
	id, workspace string
	driver        string
	profile       domain.SandboxProfile
	requirements  SandboxRequirements
	binary        string
}

func (s *processSandbox) ID() string        { return s.id }
func (s *processSandbox) Workspace() string { return s.workspace }
func (s *processSandbox) Driver() string    { return s.driver }
func (s *processSandbox) Close(context.Context) error {
	stopHostBrowsers(s.workspace)
	return nil
}

func createSeatbelt(id, workspace string, profile domain.SandboxProfile, requirements SandboxRequirements) (Sandbox, error) {
	return createProcessSandbox("seatbelt", "darwin", "macOS", "sandbox-exec", id, workspace, profile, requirements)
}

func createBwrap(id, workspace string, profile domain.SandboxProfile, requirements SandboxRequirements) (Sandbox, error) {
	return createProcessSandbox("bwrap", "linux", "Linux", "bwrap", id, workspace, profile, requirements)
}

var nativeSandboxProbe struct {
	sync.Mutex
	binary    string
	procMode  string
	expires   time.Time
	available bool
}

// NativeSandboxAvailable checks that the host can launch the requested
// process sandbox. A binary alone is insufficient when user namespaces are
// disabled. Cache the probe briefly for workspace choices and heartbeats.
func NativeSandboxAvailable(driver string) bool {
	driver, err := domain.ResolveSandboxDriver(driver, goruntime.GOOS)
	if err != nil {
		return false
	}
	var binary string
	switch driver {
	case domain.SandboxDriverSeatbelt:
		binary, err = processSandboxBinary("seatbelt", "darwin", "macOS", "sandbox-exec")
	case domain.SandboxDriverBwrap:
		binary, err = processSandboxBinary("bwrap", "linux", "Linux", "bwrap")
	default:
		return false
	}
	if err != nil {
		return false
	}
	nativeSandboxProbe.Lock()
	defer nativeSandboxProbe.Unlock()
	mode := os.Getenv("AGENTFLOW_BWRAP_PROC")
	if nativeSandboxProbe.binary != binary || nativeSandboxProbe.procMode != mode || time.Now().After(nativeSandboxProbe.expires) {
		nativeSandboxProbe.procMode = mode
		nativeSandboxProbe.binary = binary
		nativeSandboxProbe.available = probeNativeSandbox(driver, binary)
		nativeSandboxProbe.expires = time.Now().Add(30 * time.Second)
	}
	return nativeSandboxProbe.available
}

func probeNativeSandbox(driver, binary string) bool {
	workspace, err := os.MkdirTemp("", "loopforge-native-probe-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(workspace)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	sandbox := processSandbox{workspace: workspace, driver: driver, binary: binary}
	cmd, err := sandbox.command(ctx, CommandSpec{Argv: []string{"/usr/bin/true"}, OwnProcessGroup: true}, nil)
	return err == nil && cmd.Run() == nil
}

// createProcessSandbox builds a processSandbox for driver once the host runs
// requiredOS (named osName in errors) and binaryName is on PATH.
func createProcessSandbox(driver, requiredOS, osName, binaryName, id, workspace string, profile domain.SandboxProfile, requirements SandboxRequirements) (Sandbox, error) {
	binary, err := processSandboxBinary(driver, requiredOS, osName, binaryName)
	if err != nil {
		return nil, err
	}
	return &processSandbox{id: id, workspace: workspace, driver: driver, profile: profile, requirements: requirements, binary: binary}, nil
}

func processSandboxBinary(driver, requiredOS, osName, binaryName string) (string, error) {
	if goruntime.GOOS != requiredOS {
		return "", fmt.Errorf("%s sandbox requires %s", driver, osName)
	}
	binary, err := exec.LookPath(binaryName)
	if err != nil {
		return "", fmt.Errorf("%s sandbox unavailable: %w", driver, err)
	}
	return binary, nil
}

func (s *processSandbox) Exec(ctx context.Context, command CommandSpec, sink EventSink) (string, error) {
	if command.NetworkIsolated {
		return "", fmt.Errorf("%w: 网络隔离命令执行需要非特权 Docker 沙箱", errProcessNotStarted)
	}
	command, err := sandboxCommandEnvironment(ctx, command, s.profile.Environment)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errProcessNotStarted, err)
	}
	command = prepareNativeOpenCodeCommand(ctx, s, s.workspace, command, s.profile.Environment)
	cmd, err := s.command(ctx, command, controlledBaseEnvironment(os.Environ()))
	if err != nil {
		return "", err
	}
	return runCommand(cmd, sink, command)
}

func (s *processSandbox) command(ctx context.Context, command CommandSpec, base []string) (*exec.Cmd, error) {
	if len(command.Argv) == 0 {
		return nil, fmt.Errorf("empty command")
	}
	var cmd *exec.Cmd
	switch s.driver {
	case "seatbelt":
		profile, err := seatbeltProfileCommand(s.workspace, s.requirements)
		if err != nil {
			return nil, err
		}
		if command.runnerLogin != nil {
			for _, path := range command.runnerLogin.protected {
				for _, variant := range seatbeltPathVariants(path) {
					profile += fmt.Sprintf("\n(deny file-read* file-write* (subpath %s))\n", strconv.Quote(variant))
				}
			}
		}
		args := append([]string{"-p", profile}, command.Argv...)
		cmd = exec.CommandContext(ctx, s.binary, args...)
	case "bwrap":
		args, err := bwrapArgsCommand(s.workspace, s.requirements)
		if err != nil {
			return nil, err
		}
		args = bwrapPrivateBinds(args, command.privateBinds, command.managedCLIInstall)
		args, err = bwrapGitTools(args, command.environment)
		if err != nil {
			return nil, err
		}
		if command.runnerLogin != nil {
			// Hide host sources and the private journal after all other binds.
			// The managed CLI uses only its own private HOME and host callback.
			masks := append([]string(nil), args[:len(args)-1]...)
			for _, path := range command.runnerLogin.protected {
				if info, err := os.Stat(path); err == nil {
					if info.IsDir() {
						masks = append(masks, "--tmpfs", path, "--remount-ro", path)
					} else {
						masks = append(masks, "--ro-bind", "/dev/null", path)
					}
				}
			}
			args = append(masks, "--")
		}
		if command.WorkingDir != "" {
			args = bwrapChdir(args, command.WorkingDir)
		}
		args = append(args, command.Argv...)
		cmd = exec.CommandContext(ctx, s.binary, args...)
	default:
		return nil, fmt.Errorf("unsupported process sandbox %q", s.driver)
	}
	cmd.Dir = s.workspace
	cmd.Env = command.codexParentEnvironment(appendEnvironment(base, s.profile.Environment, command.environment, command.projectCredentialEnv))
	// The process sandbox keeps the run workspace on the host filesystem, so
	// git started at the workspace root needs the same discovery ceiling the
	// local driver enforces: without it git walks up to a checkout enclosing
	// the workspaces root (dev.sh keeps workspaces inside the platform's own
	// clone) and can operate on it with the injected credential.
	cmd.Env = upsertEnv(cmd.Env, "GIT_CEILING_DIRECTORIES", s.gitDiscoveryCeiling())
	cmd.Stdin = command.Stdin
	if command.WorkingDir != "" {
		cmd.Env = upsertEnv(cmd.Env, "PWD", command.WorkingDir)
		if s.driver != "bwrap" {
			cmd.Dir = command.WorkingDir
		}
	}
	if command.OwnProcessGroup {
		// A conversation CLI is stopped with its whole process group; bwrap's
		// own PID namespace then takes every descendant down with it.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error {
			if cmd.Process == nil {
				return nil
			}
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}
	switch s.driver {
	case "seatbelt":
		cmd.Env = upsertEnv(cmd.Env, "TMPDIR", preferredSeatbeltTemp())
	case "bwrap":
		// The private /tmp tmpfs may be mounted noexec, and bwrap only makes the
		// workspace writable. A command that already points TMPDIR inside the
		// workspace (agent CLIs get a private temp there) keeps it so native
		// addons can be materialized and loaded; everything else uses /tmp.
		temp := sandboxTempDir(cmd.Env, s.workspace)
		for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
			cmd.Env = upsertEnv(cmd.Env, key, temp)
		}
	}
	if host := processDockerHost(cmd.Env); host != "" {
		cmd.Env = upsertEnv(cmd.Env, "DOCKER_HOST", host)
	}
	return cmd, nil
}

// sandboxTempDir returns the temp directory a bwrap command should use. Only
// the workspace and the private /tmp tmpfs are writable inside the sandbox, so
// a TMPDIR inside the workspace is kept (agent CLIs materialize native addons
// there, while the private /tmp can be noexec); anything else falls back to it.
func sandboxTempDir(env []string, workspace string) string {
	temp := strings.TrimSpace(lookupEnvSlice(env, "TMPDIR"))
	if temp == "" || !filepath.IsAbs(temp) {
		return "/tmp"
	}
	rel, err := filepath.Rel(workspace, filepath.Clean(temp))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "/tmp"
	}
	return temp
}

func lookupEnvSlice(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return entry[len(prefix):]
		}
	}
	return ""
}

// gitDiscoveryCeiling lists the directories git must stop repository
// discovery at. The first entry is the parent of the run workspace, which
// covers commands that run at the workspace root. A conversation CLI instead
// runs at <ConversationRoot>/ws — a bind of the run workspace — and that
// directory is not below the run workspace's parent, so the conversation
// root's parent joins the ceiling list.
func (s *processSandbox) gitDiscoveryCeiling() string {
	ceiling := filepath.Dir(s.workspace)
	if conversation := strings.TrimSpace(s.requirements.ConversationRoot); conversation != "" {
		ceiling += string(os.PathListSeparator) + filepath.Dir(conversation)
	}
	return ceiling
}

// GitDiscoveryCeiling exposes the git discovery ceiling so providers that
// scrub their tool shells' environment (Codex) can forward it explicitly.
func (s *processSandbox) GitDiscoveryCeiling() string { return s.gitDiscoveryCeiling() }

// processDockerHost resolves the host Docker context's socket endpoint when the
// sandbox redirects HOME away from ~/.docker and neither DOCKER_HOST nor
// DOCKER_CONFIG was explicitly supplied. Only the endpoint URL is forwarded so
// registry credentials in config.json remain untouched.
func processDockerHost(env []string) string {
	if strings.TrimSpace(lookupEnvSlice(env, "DOCKER_HOST")) != "" || strings.TrimSpace(lookupEnvSlice(env, "DOCKER_CONFIG")) != "" {
		return ""
	}
	hostHome, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(hostHome) == "" {
		return ""
	}
	if childHome := strings.TrimSpace(lookupEnvSlice(env, "HOME")); childHome == "" || childHome == hostHome {
		return ""
	}
	dockerDir := filepath.Join(hostHome, ".docker")
	contextName := strings.TrimSpace(lookupEnvSlice(env, "DOCKER_CONTEXT"))
	if contextName == "" {
		raw, err := os.ReadFile(filepath.Join(dockerDir, "config.json"))
		if err != nil {
			return ""
		}
		var cfg struct {
			CurrentContext string `json:"currentContext"`
		}
		if json.Unmarshal(raw, &cfg) != nil {
			return ""
		}
		contextName = strings.TrimSpace(cfg.CurrentContext)
	}
	if contextName == "" || contextName == "default" {
		return ""
	}
	sum := sha256.Sum256([]byte(contextName))
	metaPath := filepath.Join(dockerDir, "contexts", "meta", hex.EncodeToString(sum[:]), "meta.json")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return ""
	}
	var meta struct {
		Endpoints struct {
			Docker struct {
				Host string `json:"Host"`
			} `json:"docker"`
		} `json:"Endpoints"`
	}
	if json.Unmarshal(raw, &meta) != nil {
		return ""
	}
	return strings.TrimSpace(meta.Endpoints.Docker.Host)
}

func seatbeltWritableTemps() []string {
	seen := map[string]bool{}
	var paths []string
	candidates := []string{"/private/tmp"}
	if goruntime.GOOS == "darwin" {
		// macOS frameworks and native clients also use per-user cache and
		// temporary siblings below /private/var/folders. Restricting the
		// allowance to os.TempDir() (.../T) breaks Codex TLS trust evaluation
		// with UnknownIssuer even though ordinary curl requests still work.
		candidates = append(candidates, "/private/var/folders")
	}
	// Keep the concrete TMPDIR last so preferredSeatbeltTemp returns it rather
	// than the broader per-user container root.
	candidates = append(candidates, os.TempDir())
	for _, candidate := range candidates {
		if resolved, err := filepath.EvalSymlinks(candidate); err == nil {
			candidate = resolved
		}
		candidate, _ = filepath.Abs(candidate)
		candidate = filepath.Clean(candidate)
		if candidate != "." && candidate != string(filepath.Separator) && !seen[candidate] {
			seen[candidate] = true
			paths = append(paths, candidate)
		}
	}
	return paths
}

func preferredSeatbeltTemp() string {
	paths := seatbeltWritableTemps()
	if len(paths) > 1 {
		return paths[len(paths)-1]
	}
	if len(paths) == 1 {
		return paths[0]
	}
	return "/private/tmp"
}

func agentStateDirectoryRequirements(requirements SandboxRequirements) (string, error) {
	directories, err := agentStateDirectories(requirements)
	if err != nil || len(directories) == 0 {
		return "", err
	}
	return directories[0].path, nil
}

type resolvedCLIState struct {
	path  string
	files []string
}

func agentStateDirectories(requirements SandboxRequirements) ([]resolvedCLIState, error) {
	states := append([]CLIStateRequirement(nil), requirements.CLIStates...)
	if len(states) == 0 {
		return nil, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	result := make([]resolvedCLIState, 0, len(states))
	seen := map[string]bool{}
	for _, state := range states {
		name := strings.TrimSpace(state.Directory)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		result = append(result, resolvedCLIState{path: filepath.Join(home, name), files: append([]string(nil), state.Files...)})
	}
	return result, nil
}

func seatbeltProfileCommand(workspace string, requirements SandboxRequirements) (string, error) {
	root, err := filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("(version 1)\n")
	b.WriteString("(allow default)\n")
	// A broad write denial plus a narrower workspace allowance keeps the host
	// immutable while retaining the normal coding-agent workflow.
	b.WriteString("(deny file-write*)\n")
	for _, variant := range seatbeltPathVariants(root) {
		fmt.Fprintf(&b, "(allow file-write* (subpath %s))\n", strconv.Quote(variant))
	}
	for _, temp := range seatbeltWritableTemps() {
		fmt.Fprintf(&b, "(allow file-write* (subpath %s))\n", strconv.Quote(temp))
	}
	stateDirs, err := agentStateDirectories(requirements)
	if err != nil {
		return "", err
	}
	for _, state := range stateDirs {
		for _, variant := range seatbeltPathVariants(state.path) {
			fmt.Fprintf(&b, "(allow file-write* (subpath %s))\n", strconv.Quote(variant))
		}
	}
	conversation := strings.TrimSpace(requirements.ConversationRoot)
	if conversation != "" {
		conversation, err = filepath.Abs(conversation)
		if err != nil {
			return "", err
		}
		for _, variant := range seatbeltPathVariants(filepath.Join(conversation, "home")) {
			fmt.Fprintf(&b, "(allow file-write* (subpath %s))\n", strconv.Quote(variant))
		}
	}
	b.WriteString("(allow file-write* (literal \"/dev/null\"))\n")
	if conversation != "" {
		// Seatbelt evaluates rules last-match-wins: place guard file and parent
		// denials after all subpath allowances (including conversation home and
		// temp directories) so approval hooks cannot be overwritten or renamed.
		parents, files, err := conversationGuardPaths(conversation)
		if err != nil {
			return "", err
		}
		for _, guarded := range append(parents, files...) {
			for _, variant := range seatbeltPathVariants(guarded) {
				fmt.Fprintf(&b, "(deny file-write* (literal %s))\n", strconv.Quote(variant))
			}
		}
	}
	// The cache is private to the host side even when a sandbox has access
	// to the host's temporary directory.
	b.WriteString(`(deny file-read* file-write* (regex #"^(/private)?/tmp/[.]loopforge-repository-cache-[0-9]+(/|$)"))` + "\n")
	if gitTools, err := nativeGitToolsRoot(); err == nil {
		for _, path := range seatbeltPathVariants(gitTools) {
			fmt.Fprintf(&b, "(deny file-write* (subpath %s))\n", strconv.Quote(path))
		}
	}
	return b.String(), nil
}

func seatbeltPathVariants(path string) []string {
	abs, err := filepath.Abs(path)
	if err != nil || strings.TrimSpace(abs) == "" {
		return nil
	}
	variants := []string{abs}
	if resolved := seatbeltResolvePath(abs); resolved != "" && resolved != abs {
		variants = append(variants, resolved)
	}
	return variants
}

func seatbeltResolvePath(abs string) string {
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	// Resolve symlinked ancestors (e.g. /var -> /private/var or /tmp -> /private/tmp)
	// even when the target file does not yet exist.
	cur := abs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return resolved
		}
	}
}

// bunFSMountPoint is the virtual root Bun-compiled CLIs (Claude Code,
// CodeBuddy) resolve their embedded files under. A variable for tests.
var bunFSMountPoint = "/$bunfs"

// ensureBunFSMountPoint makes sure bwrap can mount a private tmpfs at
// bunFSMountPoint. bwrap binds the host root read-only, so it cannot create a
// missing mount point and the whole sandbox would fail ("Can't create file
// /$bunfs: Read-only file system"). The host directory is created once when
// the runner may (root, as the builtin runner); otherwise the mount is
// skipped and Bun falls back to its in-process virtual filesystem.
func ensureBunFSMountPoint() bool {
	if info, err := os.Stat(bunFSMountPoint); err == nil {
		return info.IsDir()
	}
	if err := os.Mkdir(bunFSMountPoint, 0o755); err != nil && !os.IsExist(err) {
		return false
	}
	return true
}

// bwrapPrivateBinds adds per-process binds before the "--" that ends the
// bwrap options. They come after --tmpfs /tmp, so a directory under the host
// /tmp is visible to this process only.
func bwrapPrivateBinds(args, binds []string, managedInstall string) []string {
	if (len(binds) == 0 && managedInstall == "") || len(args) == 0 || args[len(args)-1] != "--" {
		return args
	}
	out := append([]string{}, args[:len(args)-1]...)
	for _, dir := range binds {
		out = append(out, "--bind", dir, dir)
	}
	if managedInstall != "" {
		out = append(out, "--ro-bind", managedInstall, managedInstall)
	}
	return append(out, "--")
}

func bwrapGitTools(args []string, environment map[string]string) ([]string, error) {
	bins := filepath.SplitList(environment[workspaceGitBinsEnv])
	bound := len(bins) > 0 && environment[SessionGatewayEnv] != ""
	cache, err := nativeGitToolsRoot()
	if err != nil {
		if bound {
			return nil, err
		}
		return args, nil
	}
	info, err := os.Stat(cache)
	if os.IsNotExist(err) {
		// Reserve the empty mount point before Sandbox startup so a later
		// Git-bound command cannot make a new cache visible via the host root.
		_ = ensureNativeGitToolsRoot(cache)
		info, err = os.Stat(cache)
	}
	if err != nil || !info.IsDir() {
		// An inaccessible path or a file contains no helper directory to
		// mount. Only a command that needs the Git binding depends on it.
		if !bound {
			return args, nil
		}
		if err != nil {
			return nil, fmt.Errorf("locate Git helper directory: %w", err)
		}
		return nil, fmt.Errorf("Git helper path is not a directory: %s", cache)
	}
	// The host root is already visible read-only. Mask the Git cache even
	// for commands without Git bindings, then expose only the selected tools.
	out := append(args[:len(args)-1], "--tmpfs", cache)
	if bound {
		tools := filepath.Dir(bins[len(bins)-1])
		rel, err := filepath.Rel(cache, tools)
		runner, installation, inside := strings.Cut(rel, string(filepath.Separator))
		if err != nil || !inside || !strings.HasPrefix(runner, "runner-") ||
			(installation != "credential" && !strings.HasPrefix(installation, "git-")) ||
			strings.ContainsRune(installation, filepath.Separator) {
			return nil, fmt.Errorf("invalid Git tools directory: %s", tools)
		}
		out = append(out, "--ro-bind", tools, tools)
	}
	return append(out, "--remount-ro", cache, "--"), nil
}

// bwrapChdir points the sandboxed process at dir instead of the workspace.
func bwrapChdir(args []string, dir string) []string {
	out := append([]string{}, args...)
	for i := 0; i+1 < len(out); i++ {
		if out[i] == "--chdir" {
			out[i+1] = dir
			return out
		}
	}
	return out
}

func bwrapArgsCommand(workspace string, requirements SandboxRequirements) ([]string, error) {
	root, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	args := []string{
		"--die-with-parent", "--new-session",
		"--unshare-user", "--unshare-pid", "--unshare-ipc", "--unshare-uts",
		"--ro-bind", "/", "/",
		// The private /tmp comes before the workspace bind, or it would hide a
		// workspace under the host /tmp.
		"--tmpfs", "/tmp",
		"--bind", root, root,
		"--chdir", root,
	}
	// A masked procfs in Kubernetes can prohibit a nested proc mount.
	// Never expose the parent PID namespace or drop isolation on failure.
	switch os.Getenv("AGENTFLOW_BWRAP_PROC") {
	case "", "private":
		args = append(args, "--proc", "/proc")
	case "empty":
		args = append(args, "--tmpfs", "/proc", "--remount-ro", "/proc")
	default:
		return nil, fmt.Errorf("AGENTFLOW_BWRAP_PROC must be private or empty")
	}
	args = append(args, "--dev-bind", "/dev", "/dev")
	if conversation := requirements.ConversationRoot; conversation != "" {
		// Same layout as the Docker workspace: the native CLI keeps its HOME
		// and cwd (<root>/ws, here the run workspace) across both modes.
		args = append(args, "--bind", filepath.Join(conversation, "home"), filepath.Join(conversation, "home"), "--bind", root, filepath.Join(conversation, "ws"))
		// The private /tmp can hide generated attachments under a conversation root.
		attachments := filepath.Join(conversation, "attachments")
		args = append(args, "--ro-bind-try", attachments, attachments)
		// The approval hooks stay read-only, as in the Docker workspace.
		parents, files, err := conversationGuardPaths(conversation)
		if err != nil {
			return nil, err
		}
		for _, dir := range parents {
			args = append(args, "--bind", dir, dir)
		}
		for _, file := range files {
			args = append(args, "--ro-bind", file, file)
		}
	}
	if requirements.BunFS && ensureBunFSMountPoint() {
		args = append(args, "--tmpfs", bunFSMountPoint)
	}
	stateDirs, err := agentStateDirectories(requirements)
	if err != nil {
		return nil, err
	}
	for _, state := range stateDirs {
		if info, statErr := os.Stat(state.path); statErr == nil && info.IsDir() {
			args = append(args, "--bind", state.path, state.path)
		} else if statErr != nil && !os.IsNotExist(statErr) {
			return nil, statErr
		}
	}
	return append(args, "--"), nil
}

// dockerAgentStateMount exposes only the state directory belonging to the CLI
// selected for this invocation. Authentication and session state stay in the
// operator's normal CLI home; they are never copied into the workspace, stored
// in AgentFlow definitions, or passed through docker exec environment flags.
// Command nodes and unknown executables receive no Agent CLI state mount.
func dockerAgentStateMountRequirements(requirements SandboxRequirements) ([]string, error) {
	stateDirs, err := agentStateDirectories(requirements)
	if err != nil || len(stateDirs) == 0 {
		return nil, err
	}
	var args []string
	for _, state := range stateDirs {
		info, statErr := os.Stat(state.path)
		if os.IsNotExist(statErr) {
			continue
		}
		if statErr != nil {
			return nil, statErr
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("Agent CLI state path is not a directory: %s", state.path)
		}
		target := filepath.ToSlash(filepath.Join("/root", filepath.Base(state.path)))
		args = append(args, "--mount", "type=bind,src="+state.path+",dst="+target)
		for _, name := range state.files {
			stateFile := filepath.Join(filepath.Dir(state.path), name)
			fileInfo, fileErr := os.Stat(stateFile)
			if fileErr == nil {
				if !fileInfo.Mode().IsRegular() {
					return nil, fmt.Errorf("Agent CLI state path is not a regular file: %s", stateFile)
				}
				args = append(args, "--mount", "type=bind,src="+stateFile+",dst=/root/"+name)
			} else if !os.IsNotExist(fileErr) {
				return nil, fileErr
			}
		}
	}
	return args, nil
}
