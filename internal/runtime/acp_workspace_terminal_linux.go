//go:build linux

package runtime

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	acpTerminalMaxSnapshot = 128 << 20
	acpTerminalMaxFile     = 16 << 20
	acpTerminalMaxEntries  = 8192
)

func acpTerminalMountID(file *os.File) (uint64, error) {
	var stat unix.Statx_t
	if err := unix.Statx(int(file.Fd()), "", unix.AT_EMPTY_PATH|unix.AT_STATX_SYNC_AS_STAT, unix.STATX_MNT_ID, &stat); err != nil || stat.Mask&unix.STATX_MNT_ID == 0 {
		return 0, ErrACPTerminalDenied
	}
	return stat.Mnt_id, nil
}

func acpWorkspaceSameMount(a, b *os.File) bool {
	first, err := acpTerminalMountID(a)
	second, otherErr := acpTerminalMountID(b)
	return err == nil && otherErr == nil && first == second
}

func acpTerminalSnapshot(ctx context.Context, root *os.Root, target string) error {
	if root == nil {
		return ErrACPTerminalDenied
	}
	base, err := root.Open(".")
	if err != nil {
		return err
	}
	defer base.Close()
	mount, err := acpTerminalMountID(base)
	if err != nil {
		return err
	}
	count, total := 0, int64(0)
	var walk func(*os.File, string, int) error
	visit := func(parent *os.File, name, dest string, depth int) error {
		if acpWorkspaceSensitiveName(name) {
			return nil
		}
		// O_PATH pins the inode without opening a FIFO/device or following
		// a symlink. Reopen only verified regular files and directories.
		fd, err := unix.Openat(int(parent.Fd()), name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		pinned := os.NewFile(uintptr(fd), name)
		defer pinned.Close()
		info, err := pinned.Stat()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil
		}
		mnt, err := acpTerminalMountID(pinned)
		if err != nil || mnt != mount {
			return ErrACPTerminalDenied
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return ErrACPTerminalDenied
		}
		if info.Mode().IsRegular() && stat.Nlink != 1 {
			return nil
		}
		file, err := os.Open("/proc/self/fd/" + strconv.Itoa(fd))
		if err != nil {
			return err
		}
		defer file.Close()
		actual, err := file.Stat()
		if err != nil || !os.SameFile(info, actual) {
			return ErrACPTerminalDenied
		}
		if actual.IsDir() {
			if depth > 64 {
				return ErrACPTerminalDenied
			}
			if err = os.Mkdir(dest, 0700); err != nil {
				return err
			}
			return walk(file, dest, depth+1)
		}
		if actual.Size() > acpTerminalMaxFile || actual.Size() < 0 || total+actual.Size() > acpTerminalMaxSnapshot {
			return ErrACPTerminalDenied
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600|actual.Mode().Perm()&0111)
		if err != nil {
			return err
		}
		n, copyErr := io.Copy(out, io.LimitReader(file, actual.Size()+1))
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil || n != actual.Size() {
			return ErrACPTerminalDenied
		}
		total += n
		return nil
	}
	walk = func(parent *os.File, dest string, depth int) error {
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			entries, err := parent.ReadDir(64)
			if err != nil && err != io.EOF {
				return err
			}
			for _, entry := range entries {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				count++
				if count > acpTerminalMaxEntries {
					return ErrACPTerminalDenied
				}
				if e := visit(parent, entry.Name(), filepath.Join(dest, entry.Name()), depth); e != nil {
					return e
				}
			}
			if err == io.EOF {
				return nil
			}
		}
	}
	return walk(base, target, 0)
}

// RLIMIT_NPROC counts all threads of the real host UID, not just this
// sandbox. Compute a conservative baseline from procfs plus a small budget.
func acpTerminalProcessLimit() (string, error) {
	uid := os.Getuid()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return "", err
	}
	total := 0
	for _, entry := range entries {
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		status, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "status"))
		if err != nil {
			continue
		} // exited or inaccessible, not an owned live process
		owned, threads := false, 0
		for _, line := range strings.Split(string(status), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			switch fields[0] {
			case "Uid:":
				n, err := strconv.Atoi(fields[1])
				owned = err == nil && n == uid
			case "Threads:":
				threads, _ = strconv.Atoi(fields[1])
			}
		}
		if owned {
			total += threads
		}
	}
	if total < 1 || total > 16384 {
		return "", ErrACPTerminalDenied
	}
	limit := strconv.Itoa(total + 64)
	return limit + ":" + limit, nil
}

// A cgroup may disappear after collection; otherwise its kernel-populated
// flag must be present exactly once and equal zero. Missing/inaccessible
// metadata for an existing group is not evidence of teardown.
func acpTerminalScopeEmpty(scope string) bool {
	data, err := os.ReadFile(filepath.Join(scope, "cgroup.events"))
	if errors.Is(err, os.ErrNotExist) {
		_, scopeErr := os.Stat(scope)
		parent, parentErr := os.Stat(filepath.Dir(scope))
		return errors.Is(scopeErr, os.ErrNotExist) && parentErr == nil && parent.IsDir()
	}
	if err != nil {
		return false
	}
	found := false
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "populated" {
			continue
		}
		if found || len(fields) != 2 || fields[1] != "0" {
			return false
		}
		found = true
	}
	return found
}

func acpTerminalScopePath(ctx context.Context, env []string, unit string) (string, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/systemctl", "--user", "show", "app.slice", "--property=ControlGroup", "--value")
	cmd.Env = env
	out, err := cmd.Output()
	expected := "/user.slice/user-" + strconv.Itoa(os.Getuid()) + ".slice/user@" + strconv.Itoa(os.Getuid()) + ".service/app.slice"
	if err != nil || strings.TrimSpace(string(out)) != expected {
		return "", ErrACPTerminalDenied
	}
	path := filepath.Join(expected, unit)
	info, err := os.Stat(filepath.Join("/sys/fs/cgroup", strings.TrimPrefix(expected, "/")))
	if err != nil || !info.IsDir() {
		return "", ErrACPTerminalDenied
	}
	return path, nil
}

func acpTerminalStopScope(env []string, unit, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stop := exec.CommandContext(ctx, "/usr/bin/systemctl", "--user", "stop", unit)
	stop.Env = env
	_ = stop.Run()
	dir := filepath.Join("/sys/fs/cgroup", strings.TrimPrefix(path, "/"))
	for {
		if acpTerminalScopeEmpty(dir) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ErrACPTerminalCleanup
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// RunACPWorkspaceTerminal runs a fresh, network-isolated Linux command on a
// bounded sanitized snapshot. The agent's OAuth HOME,
// hidden files, host workspace, symlinks and hardlinked inodes are never
// mounted. Commands may create scratch/build outputs, but durable source
// edits must go through the session-bound ACP filesystem broker.
func RunACPWorkspaceTerminal(ctx context.Context, workspace *os.Root, cwd, command string, output io.Writer) (exitCode int, runErr error) {
	if os.Geteuid() == 0 || output == nil || workspace == nil || filepath.IsAbs(cwd) || (cwd != "." && !fs.ValidPath(cwd)) || len(command) > 32<<10 || strings.TrimSpace(command) == "" || strings.ContainsRune(command, 0) {
		return -1, ErrACPTerminalDenied
	}
	for _, p := range strings.Split(cwd, "/") {
		if p != "." && strings.HasPrefix(p, ".") {
			return -1, ErrACPTerminalDenied
		}
	}
	ctx, cancel := context.WithTimeout(ctx, acpTerminalTimeLimit)
	defer cancel()
	snapshot, err := os.MkdirTemp("", "lf-acp-terminal-")
	if err != nil {
		return -1, err
	}
	defer os.RemoveAll(snapshot)
	if err = acpTerminalSnapshot(ctx, workspace, snapshot); err != nil {
		return -1, err
	}
	info, err := os.Stat(filepath.Join(snapshot, filepath.FromSlash(cwd)))
	if err != nil || !info.IsDir() {
		return -1, ErrACPTerminalDenied
	}
	// Fixed executables and environment; do not use caller PATH or mount whole
	// /, /home, /etc, /run, Docker sockets, credentials or the real workspace.
	nproc, err := acpTerminalProcessLimit()
	if err != nil {
		return -1, err
	}
	args := []string{
		"--nproc=" + nproc, "--as=2147483648:2147483648", "--fsize=134217728:134217728", "--cpu=60:60", "--nofile=256:256", "--core=0:0", "--",
		"/usr/bin/bwrap", "--unshare-all", "--unshare-user", "--disable-userns", "--die-with-parent", "--new-session", "--clearenv", "--cap-drop", "ALL",
		"--ro-bind", "/usr/bin", "/usr/bin", "--ro-bind", "/usr/lib", "/usr/lib", "--ro-bind-try", "/usr/lib64", "/usr/lib64", "--ro-bind-try", "/usr/share", "/usr/share",
		"--ro-bind-try", "/lib", "/lib", "--ro-bind-try", "/lib64", "/lib64", "--symlink", "usr/bin", "/bin",
		"--proc", "/proc", "--dev", "/dev", "--size", "67108864", "--tmpfs", "/tmp", "--size", "268435456", "--tmpfs", "/workspace",
		"--ro-bind", snapshot, "/input", "--chdir", "/workspace",
		"--setenv", "PATH", "/usr/bin:/bin", "--setenv", "HOME", "/tmp", "--setenv", "TMPDIR", "/tmp", "--setenv", "LANG", "C.UTF-8", "--setenv", "CI", "1",
		"/usr/bin/sh", "-c", "cp -R /input/. /workspace/ || exit 125; cd -- \"$1\" || exit 125; exec /usr/bin/sh -c \"$2\"", "lf-acp-terminal", filepath.ToSlash(filepath.Join("/workspace", cwd)), command,
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return -1, err
	}
	unit := "lf-acp-terminal-" + hex.EncodeToString(random[:]) + ".scope"
	userRuntime := "/run/user/" + strconv.Itoa(os.Getuid())
	env := []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "XDG_RUNTIME_DIR=" + userRuntime, "DBUS_SESSION_BUS_ADDRESS=unix:path=" + userRuntime + "/bus"}
	scopePath, err := acpTerminalScopePath(ctx, env, unit)
	if err != nil {
		return -1, err
	}
	// Require aggregate cgroup limits, not only per-process rlimits. The
	// fixed host-side bootstrap checks the actual cgroup before bwrap
	// executes anything supplied by the agent.
	const verifyCgroup = `set -eu
expected="$1"
shift
p=$(sed -n 's/^0:://p' /proc/self/cgroup)
test "$p" = "$expected"
cg="/sys/fs/cgroup$p"
test "$(cat "$cg/memory.max")" = 536870912
test "$(cat "$cg/memory.swap.max")" = 0
test "$(cat "$cg/pids.max")" = 64
read quota period < "$cg/cpu.max"
test "$quota" -gt 0 && test "$quota" -le "$period"
exec "$@"`
	scopeArgs := []string{"--user", "--scope", "--quiet", "--collect", "--unit=" + unit, "--slice=app.slice",
		"--property=MemoryMax=512M", "--property=MemorySwapMax=0", "--property=TasksMax=64", "--property=CPUQuota=100%",
		"/usr/bin/sh", "-c", verifyCgroup, "lf-acp-cgroup", scopePath, "/usr/bin/prlimit"}
	scopeArgs = append(scopeArgs, args...)
	cmd := exec.CommandContext(ctx, "/usr/bin/systemd-run", scopeArgs...)
	cmd.Env = env
	defer func() {
		if err := acpTerminalStopScope(env, unit, scopePath); err != nil {
			exitCode, runErr = -1, err
		}
	}()
	cmd.Dir = "/"
	cmd.Stdout = output
	cmd.Stderr = output
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 2 * time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		return -1, ctx.Err()
	}
	if err == nil {
		return 0, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return -1, err
}
