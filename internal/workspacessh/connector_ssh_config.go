package workspacessh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (c desktopConnector) configureSSH(ctx context.Context, workspace desktopWorkspace, device desktopDevice, grant desktopGrant, alias string) error {
	hostKey := strings.TrimSpace(grant.HostKey)
	if _, err := ClientPublicKey([]byte(hostKey)); err != nil || strings.ContainsAny(hostKey, "\r\n") {
		return fmt.Errorf("LoopForge 返回了无效的工作区主机密钥")
	}
	dir := filepath.Join(c.root, "connections", alias)
	hosts := filepath.Join(c.root, "hosts")
	connection := filepath.Join(dir, "connection.json")
	known := filepath.Join(dir, "known_hosts")
	for _, path := range []string{device.Identity, c.executable, connection, known, hosts} {
		if !filepath.IsAbs(path) || strings.ContainsAny(path, "%\r\n\x00") || strings.Contains(path, "${") {
			return fmt.Errorf("LoopForge SSH 需要可安全引用的绝对路径")
		}
	}
	if strings.ContainsAny(hosts, "*?[]") {
		return fmt.Errorf("LoopForge 的应用目录不能包含 SSH 通配符")
	}
	rule := strings.Join([]string{
		"Host " + alias,
		"    HostName " + alias,
		"    HostKeyAlias " + alias,
		"    User loopforge",
		"    Port 22",
		"    CanonicalizeHostname no",
		"    IdentitiesOnly yes",
		"    IdentityAgent none",
		"    IdentityFile " + quoteSSHPath(device.Identity),
		"    ForwardAgent no",
		"    ControlMaster no",
		"    ControlPath none",
		"    ProxyCommand " + quoteDesktopShell(c.executable) + " desktop-ssh connect " + quoteDesktopShell(connection),
		"    UserKnownHostsFile " + quoteSSHPath(known),
		"    GlobalKnownHostsFile /dev/null",
		"    StrictHostKeyChecking yes",
		"",
	}, "\n")
	if err := saveSettings(connection, map[string]string{"server": workspace.server, "runId": workspace.runID, "grant": grant.Grant}); err != nil {
		return err
	}
	if err := replaceDesktopFile(known, []byte(alias+" "+hostKey+"\n"), 0o600); err != nil {
		return err
	}
	if err := replaceDesktopFile(filepath.Join(hosts, alias+".conf"), []byte(rule), 0o600); err != nil {
		return err
	}
	return includeDesktopSSHConfig(ctx, c.sshConfig, "Include "+quoteSSHPath(filepath.Join(hosts, "*.conf"))+"\n")
}

func quoteSSHPath(path string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(path) + `"`
}

func quoteDesktopShell(path string) string {
	return "'" + strings.ReplaceAll(path, "'", "'\"'\"'") + "'"
}

func includeDesktopSSHConfig(ctx context.Context, config, include string) error {
	resolved, err := filepath.EvalSymlinks(config)
	if err == nil {
		config = resolved
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(config), 0o700); err != nil {
		return err
	}
	lockName := config + ".loopforge-lock"
	lockCtx, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		lock, err := os.OpenFile(lockName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			defer func() {
				_ = lock.Close()
				_ = os.Remove(lockName)
			}()
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		if stat, err := os.Lstat(lockName); err == nil && stat.Mode().IsRegular() && time.Since(stat.ModTime()) > time.Minute {
			_ = os.Remove(lockName)
		}
		select {
		case <-lockCtx.Done():
			return fmt.Errorf("SSH 配置正在更新，请重试")
		case <-tick.C:
		}
	}

	mode := os.FileMode(0o600)
	var original []byte
	stat, err := os.Lstat(config)
	if err == nil {
		if !stat.Mode().IsRegular() {
			return fmt.Errorf("VS Code 的 SSH 配置路径需要指向普通文件")
		}
		mode = stat.Mode().Perm()
		original, err = os.ReadFile(config)
		if err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if bytes.HasPrefix(original, []byte(include)) {
		return nil
	}
	return replaceDesktopFile(config, append([]byte(include), original...), mode)
}
