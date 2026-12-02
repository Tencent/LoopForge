//go:build linux

package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"syscall"
	"time"

	"agentflow/internal/domain"
)

const grokACPBinarySHA256 = "60e9ae9afbe0f06ed154877593a31a26460b6bc61374ebab1ec1009261c5b0aa"
const grokACPBinarySize = 210447232

// Pinned public Grok Build 1.0.98, Linux x86-64. Never select by
// version string alone; this is a specifically tested release.
func openGrokACPBinary(binary string) (*os.File, error) {
	if !filepath.IsAbs(binary) || grokPrivateDirectory(filepath.Dir(binary)) != nil {
		return nil, errors.New("Grok ACP binary must be in a private Runner-owned directory")
	}
	before, err := os.Lstat(binary)
	if err != nil || !before.Mode().IsRegular() || before.Size() != grokACPBinarySize || before.Mode().Perm()&0222 != 0 || before.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 || before.Mode().Perm()&0100 == 0 {
		return nil, errors.New("Grok ACP binary is not the verified build")
	}
	stat, ok := before.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 {
		return nil, errors.New("Grok ACP binary ownership is invalid")
	}
	f, err := os.Open(binary)
	if err != nil {
		return nil, errors.New("Grok ACP binary unavailable")
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(before, info) || info.Size() != grokACPBinarySize {
		f.Close()
		return nil, errors.New("Grok ACP binary changed")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, grokACPBinarySize+1))
	if err != nil || n != grokACPBinarySize || hex.EncodeToString(hash.Sum(nil)) != grokACPBinarySHA256 {
		f.Close()
		return nil, errors.New("Grok ACP binary digest is not verified")
	}
	return f, nil
}

// Bind continuation state to the exact canonical workspace inode and model.
// The API must also namespace the caller's ID to its authorized chat owner.
func grokACPWorkspaceBinding(workspace string, turn GrokWorkspaceTurn) (string, error) {
	resolved, err := filepath.EvalSymlinks(workspace)
	if err != nil || resolved != workspace || !filepath.IsAbs(workspace) {
		return "", errors.New("ACP workspace must be canonical")
	}
	info, err := os.Stat(workspace)
	if err != nil || !info.IsDir() {
		return "", errors.New("ACP workspace unavailable")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", errors.New("ACP workspace identity unavailable")
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("loopforge/grok-workspace/v1\x00%s\x00%d\x00%d\x00%s\x00%s", workspace, stat.Dev, stat.Ino, turn.Model, turn.SessionID)))
	return hex.EncodeToString(sum[:]), nil
}

type grokACPMapping struct {
	Native  string `json:"native"`
	Binding string `json:"binding"`
}

// Require an owner-private canonical profile that is not the conventional
// unified/text OAuth home or part of the actual project workspace.
func grokACPValidateProfile(profile, workspace string) error {
	if !filepath.IsAbs(profile) {
		return errors.New("Grok ACP needs a dedicated private profile")
	}
	for _, dir := range []string{profile, filepath.Join(profile, ".grok")} {
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil || resolved != dir || grokPrivateDirectory(dir) != nil {
			return errors.New("Grok ACP profile is not canonical and owner-private")
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return errors.New("Runner home unavailable")
	}
	for _, forbidden := range []string{home, filepath.Join(home, ".loopforge-grok-account"), filepath.Join(home, ".grok"), os.Getenv("GROK_HOME")} {
		if !filepath.IsAbs(forbidden) {
			continue
		}
		real, e := filepath.EvalSymlinks(forbidden)
		if e != nil {
			continue
		}
		realInfo, e := os.Stat(real)
		profileInfo, profileErr := os.Stat(profile)
		grokInfo, grokErr := os.Stat(filepath.Join(profile, ".grok"))
		sameIdentity := e == nil && ((profileErr == nil && os.SameFile(realInfo, profileInfo)) || (grokErr == nil && os.SameFile(realInfo, grokInfo)))
		if real == profile || real == filepath.Join(profile, ".grok") || sameIdentity {
			return errors.New("Grok ACP cannot reuse the unified or text OAuth profile")
		}
		if forbidden != home && acpPathWithin(real, profile) {
			return errors.New("Grok ACP profile overlaps an existing OAuth home")
		}
	}
	if workspace != "" && (acpPathWithin(workspace, profile) || acpPathWithin(profile, workspace) || acpPathWithin(profile+"-sessions", workspace) || acpPathWithin(workspace, profile+"-sessions")) {
		return errors.New("Grok ACP profile overlaps workspace")
	}
	return nil
}

// GrokACPWorkspaceAvailable is a local prerequisite check, not an OAuth
// assertion. A start rehashes the pinned binary and verifies actual scope
// membership before running it; session/new independently verifies login.
func GrokACPWorkspaceAvailable(ctx context.Context, binary, profile string) bool {
	if goruntime.GOARCH != "amd64" || os.Geteuid() == 0 || !filepath.IsAbs(profile) {
		return false
	}
	if grokACPValidateProfile(profile, "") != nil {
		return false
	}
	for _, name := range []string{"/usr/bin/bwrap", "/usr/bin/systemd-run", "/usr/bin/systemctl", "/usr/bin/prlimit"} {
		info, err := os.Stat(name)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			return false
		}
	}
	userRuntime := "/run/user/" + strconv.Itoa(os.Getuid())
	env := []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "XDG_RUNTIME_DIR=" + userRuntime, "DBUS_SESSION_BUS_ADDRESS=unix:path=" + userRuntime + "/bus"}
	if _, err := acpTerminalScopePath(ctx, env, "lf-grok-acp-probe.scope"); err != nil {
		return false
	}
	bin, err := openGrokACPBinary(binary)
	if err != nil {
		return false
	}
	bin.Close()
	return true
}

func grokACPAgentArgs(turn GrokWorkspaceTurn, scratch string) []string {
	// Exact tool surface that passed real delegated and negative probes.
	// Search-replace is not exposed: full text edits use the checked Write.
	deny := "list_dir,grep,todo_write,search_tool,use_tool,send_feedback,exit_plan_mode,ask_user_question,image_gen,image_edit,image_to_video,reference_to_video,Delete,glob,search_replace"
	args := []string{"--permission-mode", "dontAsk", "--sandbox", "strict", "--tools", "read_file,write,run_terminal_command", "--disallowed-tools", deny, "--deny", "MCPTool(*)", "--disable-web-search", "--no-subagents", "--no-memory", "--no-plan"}
	return append(args, "agent", "--no-leader", "-m", turn.Model, "stdio", "--leader-socket", filepath.Join(scratch, "leader.sock"))
}

// RunGrokWorkspaceTurn is the typed, locally resolved ACP launcher. The
// caller MUST hold the exclusive workspace lease for its entire lifetime;
// on ErrACPTerminalCleanup it must quarantine that lease. The real workspace
// is never passed to the Grok process. Only the filesystem and terminal
// brokers receive it. This is not a production dispatch capability yet.
func RunGrokWorkspaceTurn(ctx context.Context, binary, profile, workspace string, turn GrokWorkspaceTurn, sink EventSink) error {
	return runGrokWorkspaceTurn(ctx, binary, profile, workspace, turn, RunACPWorkspaceTerminal, sink)
}

// Session allocation is separate from launching the verified binary so the
// owner-only journal lifecycle and failure paths can be regression-tested.
type grokACPSessionFiles struct {
	agent, nativePath, native string
	lock                      *os.File
}

func (f *grokACPSessionFiles) close() {
	_ = syscall.Flock(int(f.lock.Fd()), syscall.LOCK_UN)
	_ = f.lock.Close()
}
func openGrokACPSession(profile, workspace, binding string, turn GrokWorkspaceTurn) (*grokACPSessionFiles, error) {
	var err error
	state := profile + "-sessions"
	if err = os.Mkdir(state, 0700); err != nil && !os.IsExist(err) {
		return nil, errors.New("cannot allocate ACP session state")
	}
	if grokPrivateDirectory(state) != nil {
		return nil, errors.New("ACP session state is not private")
	}
	session := filepath.Join(state, turn.SessionID)
	if !turn.Resume {
		if err = os.Mkdir(session, 0700); err != nil {
			return nil, errors.New("cannot allocate fresh ACP session")
		}
	}
	if turn.Resume {
		if _, e := os.Lstat(session); errors.Is(e, os.ErrNotExist) {
			return nil, ErrGrokACPSessionMissing
		}
	}
	if grokPrivateDirectory(session) != nil {
		return nil, errors.New("ACP session is not private")
	}
	lock, err := os.Open(session)
	if err != nil {
		return nil, errors.New("cannot lock ACP session")
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, errors.New("ACP session already running")
	}
	files := &grokACPSessionFiles{lock: lock}
	ready := false
	defer func() {
		if !ready {
			files.close()
		}
	}()
	agent := filepath.Join(session, "agent")
	nativePath := filepath.Join(session, "native-id")
	native := ""
	if turn.Resume {
		info, e := os.Lstat(nativePath)
		if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 512 {
			return nil, errors.New("ACP session mapping unavailable")
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 {
			return nil, errors.New("ACP session mapping ownership is invalid")
		}
		data, e := os.ReadFile(nativePath)
		var mapping grokACPMapping
		if e != nil || json.Unmarshal(data, &mapping) != nil || !grokACPNativeSession.MatchString(mapping.Native) || mapping.Binding != binding {
			return nil, errors.New("ACP session mapping is invalid")
		}
		native = mapping.Native
	} else if err = os.Mkdir(agent, 0700); err != nil {
		return nil, errors.New("cannot allocate private ACP cwd")
	}
	if grokPrivateDirectory(agent) != nil {
		return nil, errors.New("ACP cwd is not private")
	}
	// Verify workspace/agent separation before starting even a trusted CLI.
	check, err := NewACPWorkspaceFileBroker(workspace, agent, "preflight")
	if err != nil {
		return nil, err
	}
	_ = check.Close()
	files.agent, files.nativePath, files.native = agent, nativePath, native
	ready = true
	return files, nil
}

func persistGrokACPMapping(nativePath, binding, id string) error {
	if !grokACPNativeSession.MatchString(id) {
		return errGrokACPProtocol
	}
	mustMapping, e := json.Marshal(grokACPMapping{Native: id, Binding: binding})
	if e != nil {
		return e
	}
	f, e := os.OpenFile(nativePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return errors.New("cannot save ACP session mapping")
	}
	_, e = f.WriteString(string(mustMapping))
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	return e
}

func runGrokWorkspaceTurn(ctx context.Context, binary, profile, workspace string, turn GrokWorkspaceTurn, execute ACPTerminalExecutor, sink EventSink) error {
	if !turn.valid() || !filepath.IsAbs(profile) || !filepath.IsAbs(workspace) || execute == nil {
		return errors.New("invalid Grok ACP workspace turn")
	}
	binding, err := grokACPWorkspaceBinding(workspace, turn)
	if err != nil {
		return err
	}
	if err := grokACPValidateProfile(profile, workspace); err != nil {
		return err
	}
	bin, err := openGrokACPBinary(binary)
	if err != nil {
		return err
	}
	defer bin.Close()
	sessionFiles, err := openGrokACPSession(profile, workspace, binding, turn)
	if err != nil {
		return err
	}
	defer sessionFiles.close()
	agent, nativePath, native := sessionFiles.agent, sessionFiles.nativePath, sessionFiles.native
	scratch, err := os.MkdirTemp("", "lf-grok-acp-prompt-")
	if err != nil {
		return errors.New("cannot allocate ACP turn scratch")
	}
	defer os.RemoveAll(scratch)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	// Execute the very inode that was hashed, not a mutable pathname.
	unit := "lf-grok-acp-" + filepath.Base(scratch) + ".scope"
	userRuntime := "/run/user/" + strconv.Itoa(os.Getuid())
	scopeEnv := []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "XDG_RUNTIME_DIR=" + userRuntime, "DBUS_SESSION_BUS_ADDRESS=unix:path=" + userRuntime + "/bus"}
	scopePath, err := acpTerminalScopePath(ctx, scopeEnv, unit)
	if err != nil {
		return err
	}
	// Enforce membership before starting the pinned executable. Do not pass the
	// user bus to the CLI. cgroup scope cleanup catches even detached children.
	const verifyScope = `set -eu
test "$(sed -n 's/^0:://p' /proc/self/cgroup)" = "$1"
shift
unset XDG_RUNTIME_DIR DBUS_SESSION_BUS_ADDRESS
exec "$@"`
	args := []string{"--user", "--scope", "--quiet", "--collect", "--unit=" + unit, "--slice=app.slice", "/usr/bin/sh", "-c", verifyScope, "lf-grok-acp-scope", scopePath, "/proc/self/fd/3"}
	args = append(args, grokACPAgentArgs(turn, scratch)...)
	cmd := exec.CommandContext(ctx, "/usr/bin/systemd-run", args...)
	cmd.ExtraFiles = []*os.File{bin}
	cmd.Dir = agent
	cmd.Env = append(scopeEnv, "HOME="+profile, "GROK_HOME="+filepath.Join(profile, ".grok"), "TMPDIR="+scratch, "CI=1", "NO_COLOR=1", "GROK_DISABLE_AUTOUPDATER=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 2 * time.Second
	cmd.Stderr = io.Discard
	persist := func(id string) error { return persistGrokACPMapping(nativePath, binding, id) }
	return runGrokACPCommand(ctx, cmd, workspace, agent, turn, native, persist, execute, func() error { return acpTerminalStopScope(scopeEnv, unit, scopePath) }, sink)
}

// Run only a launcher-prepared command. Buffer the successful result until
// both the child and its verified scope have completed teardown.
func runGrokACPCommand(ctx context.Context, cmd *exec.Cmd, workspace, agent string, turn GrokWorkspaceTurn, native string, persist func(string) error, execute ACPTerminalExecutor, cleanupScope func() error, sink EventSink) error {
	in, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdinPipe()
	if err != nil {
		in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		if cleanupErr := cleanupScope(); cleanupErr != nil {
			return cleanupErr
		}
		return errors.New("cannot start verified Grok ACP")
	}
	// System policy is conveyed using ACP session _meta, not a CLI prompt flag
	// or lower-priority user text.
	var result *domain.TelemetryEvent
	protocolErr := runGrokACPProtocol(ctx, in, out, workspace, agent, turn, native, persist, execute, func(ev domain.TelemetryEvent) {
		if conversationStdoutTerminal(ev.Message) {
			result = &ev
			return
		}
		if sink != nil {
			sink(ev)
		}
	})
	_ = out.Close()
	if protocolErr != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-wait:
	case <-time.After(3 * time.Second):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		waitErr = <-wait
		if waitErr == nil {
			waitErr = errors.New("ACP shutdown timed out")
		}
	}
	if cleanupErr := cleanupScope(); cleanupErr != nil {
		return cleanupErr
	}
	if protocolErr != nil {
		return protocolErr
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if waitErr != nil || result == nil {
		return errors.New("Grok ACP CLI stopped without verified completion")
	}
	if sink != nil {
		sink(*result)
	}
	return nil
}
