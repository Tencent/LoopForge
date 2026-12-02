//go:build linux

package runtime

import (
	"errors"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// Pin only regular inodes using O_PATH. This does not invoke a device's
// open handler, block on a FIFO, or follow a symlink.
func pinACPRegularFileAt(parent *os.File, name string) (*os.File, error) {
	fd, err := unix.Openat(int(parent.Fd()), name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) {
		return nil, ErrACPWorkspaceFileNotFound
	}
	if err != nil {
		return nil, ErrACPWorkspaceDenied
	}
	pin := os.NewFile(uintptr(fd), name)
	info, err := pin.Stat()
	if err != nil || !acpPlainFile(info) || !acpWorkspaceSameMount(parent, pin) {
		pin.Close()
		return nil, ErrACPWorkspaceDenied
	}
	return pin, nil
}

func reopenACPRegularFile(parent, pin *os.File) (*os.File, error) {
	before, err := pin.Stat()
	if err != nil || !acpPlainFile(before) || !acpWorkspaceSameMount(parent, pin) {
		return nil, ErrACPWorkspaceDenied
	}
	// Reopen the pinned descriptor, not its mutable directory entry.
	f, err := os.Open("/proc/self/fd/" + strconv.Itoa(int(pin.Fd())))
	if err != nil {
		return nil, ErrACPWorkspaceDenied
	}
	after, err := f.Stat()
	if err != nil || !acpPlainFile(after) || !os.SameFile(before, after) || !acpWorkspaceSameMount(parent, f) {
		f.Close()
		return nil, ErrACPWorkspaceDenied
	}
	return f, nil
}

func openACPRegularFileAt(parent *os.File, name string) (*os.File, os.FileInfo, error) {
	pin, err := pinACPRegularFileAt(parent, name)
	if err != nil {
		return nil, nil, err
	}
	defer pin.Close()
	f, err := reopenACPRegularFile(parent, pin)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil || !acpPlainFile(info) {
		f.Close()
		return nil, nil, ErrACPWorkspaceDenied
	}
	return f, info, nil
}
