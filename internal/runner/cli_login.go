package runner

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"agentflow/internal/domain"
)

var cliLoginDefaultBinaries = map[string]string{
	"agy":         "agy",
	"claude-code": "claude",
	"codex":       "codex",
	"codebuddy":   "codebuddy",
	"cursor":      "cursor-agent",
	"grok":        "grok",
	"opencode":    "opencode",
}

func (d *Daemon) resolveCLILoginBinary(provider string) string {
	for _, rt := range d.currentRuntimes() {
		if rt.Provider == provider && strings.TrimSpace(rt.BinaryPath) != "" {
			return strings.TrimSpace(rt.BinaryPath)
		}
	}
	if explicit := strings.TrimSpace(d.cfg.ExtraBinaries[provider]); explicit != "" {
		if path, ok := lookupCLI(explicit); ok {
			return path
		}
	}
	if binName, ok := cliLoginDefaultBinaries[provider]; ok {
		if path, found := lookupCLI(binName); found {
			return path
		}
	}
	return ""
}

func ensurePrivateDir(path string) error {
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%s must be a directory", filepath.Base(path))
		}
		if info.Mode().Perm()&0o077 != 0 {
			if err := os.Chmod(path, 0o700); err != nil {
				return err
			}
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	return os.MkdirAll(path, 0o700)
}

func buildCLILoginEnv(overrides map[string]string) []string {
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, item := range os.Environ() {
		k, _, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		switch k {
		case "HOME", "TERM", "LANG", "LC_ALL", "DBUS_SESSION_BUS_ADDRESS",
			"SSH_CONNECTION", "SSH_CLIENT", "SSH_TTY", "BROWSER",
			"GROK_HOME", "GROK_DISABLE_AUTOUPDATER":
			continue
		}
		env = append(env, item)
	}
	for k, v := range overrides {
		env = append(env, k+"="+v)
	}
	return env
}

func buildCLILoginCommand(provider, binary, home string) (*exec.Cmd, error) {
	if !filepath.IsAbs(binary) {
		return nil, fmt.Errorf("CLI executable path is invalid")
	}
	if !filepath.IsAbs(home) {
		return nil, fmt.Errorf("Runner home directory is unavailable")
	}
	switch provider {
	case "agy":
		if err := ensurePrivateDir(filepath.Join(home, ".gemini")); err != nil {
			return nil, err
		}
		if err := ensurePrivateDir(filepath.Join(home, ".gemini", "antigravity-cli")); err != nil {
			return nil, err
		}
		cmd := exec.Command(binary)
		cmd.Dir = home
		cmd.Env = buildCLILoginEnv(map[string]string{
			"HOME":                     home,
			"TERM":                     "xterm-256color",
			"LANG":                     "C.UTF-8",
			"LC_ALL":                   "C.UTF-8",
			"DBUS_SESSION_BUS_ADDRESS": "",
			"SSH_CONNECTION":           "local",
			"BROWSER":                  "true",
		})
		return cmd, nil
	case "claude-code":
		cmd := exec.Command(binary, "auth", "login")
		cmd.Dir = home
		cmd.Env = buildCLILoginEnv(map[string]string{
			"HOME":    home,
			"TERM":    "xterm-256color",
			"LANG":    "C.UTF-8",
			"BROWSER": "true",
		})
		return cmd, nil
	case "codex":
		cmd := exec.Command(binary, "login", "--device-auth")
		cmd.Dir = home
		cmd.Env = buildCLILoginEnv(map[string]string{
			"HOME":    home,
			"TERM":    "xterm-256color",
			"LANG":    "C.UTF-8",
			"BROWSER": "true",
		})
		return cmd, nil
	case "codebuddy":
		cmd := exec.Command(binary, "login")
		cmd.Dir = home
		cmd.Env = buildCLILoginEnv(map[string]string{
			"HOME":    home,
			"TERM":    "xterm-256color",
			"LANG":    "C.UTF-8",
			"BROWSER": "true",
		})
		return cmd, nil
	case "cursor":
		cmd := exec.Command(binary, "login")
		cmd.Dir = home
		cmd.Env = buildCLILoginEnv(map[string]string{
			"HOME":    home,
			"TERM":    "xterm-256color",
			"LANG":    "C.UTF-8",
			"BROWSER": "true",
		})
		return cmd, nil
	case "grok":
		profile := filepath.Join(home, ".loopforge-grok-account")
		grokDir := filepath.Join(profile, ".grok")
		if err := ensurePrivateDir(profile); err != nil {
			return nil, err
		}
		if err := ensurePrivateDir(grokDir); err != nil {
			return nil, err
		}
		cmd := exec.Command(binary, "login", "--device-auth")
		cmd.Dir = profile
		cmd.Env = buildCLILoginEnv(map[string]string{
			"HOME":                   profile,
			"GROK_HOME":              grokDir,
			"GROK_DISABLE_AUTOUPDATER": "1",
			"TERM":                   "xterm-256color",
			"LANG":                   "C.UTF-8",
			"BROWSER":                "true",
		})
		return cmd, nil
	case "opencode":
		cmd := exec.Command(binary, "auth", "login")
		cmd.Dir = home
		cmd.Env = buildCLILoginEnv(map[string]string{
			"HOME":    home,
			"TERM":    "xterm-256color",
			"LANG":    "C.UTF-8",
			"BROWSER": "true",
		})
		return cmd, nil
	default:
		return nil, fmt.Errorf("不支持通过网页登录该 CLI")
	}
}

func (d *Daemon) handleCLILogin(_ context.Context, req *domain.RunnerCLILoginRequest) domain.RunnerWorkspaceResponse {
	if req == nil {
		return domain.RunnerWorkspaceResponse{Status: http.StatusBadRequest, Error: "缺少 CLI 登录请求"}
	}
	provider := strings.TrimSpace(req.Provider)
	if !domain.SupportsRunnerWebCLILogin(provider) {
		return domain.RunnerWorkspaceResponse{Status: http.StatusBadRequest, Error: "不支持通过网页登录该 CLI"}
	}
	op := strings.TrimSpace(req.Operation)
	switch op {
	case "open", "read", "input", "resize", "close":
	default:
		return domain.RunnerWorkspaceResponse{Status: http.StatusBadRequest, Error: "未知终端操作"}
	}

	scope := "cli-login:" + provider
	var release func()
	var openCmd func() (*exec.Cmd, error)

	if op == "open" {
		binary := d.resolveCLILoginBinary(provider)
		if binary == "" {
			return domain.RunnerWorkspaceResponse{Status: http.StatusNotFound, Error: "该执行机器尚未安装对应 CLI"}
		}
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return domain.RunnerWorkspaceResponse{Status: http.StatusConflict, Error: "Runner 主目录不可用"}
		}
		// Replace any active session for this provider so reopening never hits limits.
		d.cliLoginTerminals.CloseScope(scope)
		release = func() {
			go func() {
				refreshCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				d.refreshRuntimes(refreshCtx)
				select {
				case d.heartbeatWake <- struct{}{}:
				default:
				}
			}()
		}
		openCmd = func() (*exec.Cmd, error) {
			return buildCLILoginCommand(provider, binary, home)
		}
	}

	result, err := d.cliLoginTerminals.HandleCommand(scope, domain.WorkspaceTerminalRequest{
		Operation: op,
		ID:        strings.TrimSpace(req.ID),
		Data:      req.Data,
		Cols:      req.Cols,
		Rows:      req.Rows,
	}, release, openCmd)
	if err != nil {
		return domain.RunnerWorkspaceResponse{Status: http.StatusConflict, Error: err.Error()}
	}
	return runnerWorkspacePayload(result)
}
