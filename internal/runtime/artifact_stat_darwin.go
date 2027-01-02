package runtime

import (
	"os"
	"syscall"
)

func artifactChangeTime(info os.FileInfo) syscall.Timespec {
	return info.Sys().(*syscall.Stat_t).Ctimespec
}
