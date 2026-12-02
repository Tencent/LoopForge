//go:build !linux

package runtime

import (
	"context"
	"io"
	"os"
	"syscall"
)

func RunACPWorkspaceTerminal(ctx context.Context, workspace *os.Root, cwd, command string, output io.Writer) (int, error) {
	return -1, ErrACPTerminalDenied
}

// On non-Linux systems check device boundaries; deployment must still
// provide an exclusive workspace lease and reject untrusted nested mounts.
func acpWorkspaceSameMount(a, b *os.File) bool {
	first, e := a.Stat()
	second, f := b.Stat()
	if e != nil || f != nil {
		return false
	}
	x, ok := first.Sys().(*syscall.Stat_t)
	y, ok2 := second.Sys().(*syscall.Stat_t)
	return ok && ok2 && x.Dev == y.Dev
}
