package httpapi

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// bundledHelperBinary recognizes only the two build-produced sibling
// artifacts. It never searches an upload, workspace, PATH or user directory.
// Explicit binary/source configuration continues to take precedence.
func bundledHelperBinary(name, targetOS, targetArch string) string {
	if strings.TrimSpace(os.Getenv("AGENTFLOW_SOURCE_ROOT")) != "" {
		return ""
	}
	if name != "agentflow-runner" && name != "agentflow-gate-mcp" {
		return ""
	}
	if (targetOS != "linux" && targetOS != "darwin") || (targetArch != "amd64" && targetArch != "arm64") {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	names := []string{name + "-" + targetOS + "-" + targetArch}
	if targetOS == runtime.GOOS && targetArch == runtime.GOARCH {
		names = append(names, name)
	}
	for _, candidate := range names {
		path := filepath.Join(filepath.Dir(exe), candidate)
		info, err := os.Lstat(path)
		if err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Mode().Perm()&0111 != 0 {
			return path
		}
	}
	return ""
}
