//go:build !linux

package runtime

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// The non-Linux broker is not an activation path for Grok coding. It requires
// the exclusive workspace lease to prevent external special-file races.
func openACPRegularFileAt(parent *os.File, name string) (*os.File, os.FileInfo, error) {
	fd := int(parent.Fd())
	var before unix.Stat_t
	err := unix.Fstatat(fd, name, &before, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) {
		return nil, nil, ErrACPWorkspaceFileNotFound
	}
	if err != nil || before.Mode&unix.S_IFMT != unix.S_IFREG || before.Size > acpWorkspaceMaxText || before.Nlink != 1 {
		return nil, nil, ErrACPWorkspaceDenied
	}
	// No-follow final component, nonblocking open to avoid a raced FIFO,
	// and compare the opened inode before reading a single byte.
	readFD, err := unix.Openat(fd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, ErrACPWorkspaceDenied
	}
	f := os.NewFile(uintptr(readFD), name)
	opened, err := f.Stat()
	if err != nil || !acpPlainFile(opened) || !acpWorkspaceSameMount(parent, f) {
		f.Close()
		return nil, nil, ErrACPWorkspaceDenied
	}
	stat := opened.Sys().(*syscall.Stat_t)
	if uint64(stat.Dev) != uint64(before.Dev) || uint64(stat.Ino) != uint64(before.Ino) {
		f.Close()
		return nil, nil, ErrACPWorkspaceDenied
	}
	return f, opened, nil
}
