package workspacessh

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type desktopWorkspace struct {
	server string
	runID  string
}

type desktopConnector struct {
	root       string
	executable string
	sshConfig  string
	openURL    func(context.Context, string) error
}

type desktopDevice struct {
	Credential string `json:"credential"`
	Identity   string `json:"identity"`
}

type desktopGrant struct {
	Grant   string `json:"grant"`
	HostKey string `json:"hostKey"`
}

func openDesktopWorkspace(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("desktop-ssh open", flag.ContinueOnError)
	config := flags.String("ssh-config", "", "SSH configuration used by VS Code")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 || runtime.GOOS != "darwin" {
		return fmt.Errorf("LoopForge 的图形连接器试用版支持 macOS。请使用网页上的 IDE 入口")
	}
	workspace, err := parseDesktopWorkspace(flags.Arg(0))
	if err != nil {
		return err
	}
	if *config == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		*config = filepath.Join(home, ".ssh", "config")
	}
	if !filepath.IsAbs(*config) {
		return fmt.Errorf("VS Code 的 SSH 配置需要使用绝对路径")
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	connector := desktopConnector{
		root: filepath.Join(root, "LoopForge", "desktop-ssh", "connector"), executable: executable, sshConfig: *config,
		openURL: func(ctx context.Context, target string) error {
			if out, err := exec.CommandContext(ctx, "/usr/bin/open", target).CombinedOutput(); err != nil {
				return fmt.Errorf("无法打开桌面连接：%s", strings.TrimSpace(string(out)))
			}
			return nil
		},
	}
	return connector.connect(ctx, workspace)
}

func parseDesktopWorkspace(raw string) (desktopWorkspace, error) {
	link, err := url.Parse(raw)
	if err != nil || len(raw) > 4096 || link.Scheme != "loopforge" || link.Host != "workspace" || link.User != nil || link.Path != "" || link.Fragment != "" {
		return desktopWorkspace{}, fmt.Errorf("LoopForge 工作区链接无效")
	}
	query, err := url.ParseQuery(link.RawQuery)
	if err != nil || len(query) != 2 || len(query["server"]) != 1 || len(query["run"]) != 1 || !validRunID(query.Get("run")) {
		return desktopWorkspace{}, fmt.Errorf("LoopForge 工作区链接缺少有效的服务器或工作区")
	}
	server, err := platformOrigin(query.Get("server"))
	if err != nil {
		return desktopWorkspace{}, err
	}
	return desktopWorkspace{server: server, runID: query.Get("run")}, nil
}

func (c desktopConnector) connect(ctx context.Context, workspace desktopWorkspace) error {
	platform := sha256.Sum256([]byte(workspace.server))
	deviceFile := filepath.Join(c.root, "devices", fmt.Sprintf("%x.json", platform[:]))
	var device desktopDevice
	raw, err := os.ReadFile(deviceFile)
	if err == nil {
		if err := json.Unmarshal(raw, &device); err != nil {
			return fmt.Errorf("读取 LoopForge 本机授权：%w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	var grant desktopGrant
	route := "/api/workspace-ssh/" + url.PathEscape(workspace.runID) + "/session"
	if device.Credential != "" {
		if _, err := os.Stat(device.Identity); err == nil {
			err := postDesktopJSON(ctx, workspace.server+route, device.Credential, nil, &grant)
			var denied *workspaceSSHAPIError
			if err != nil && (!errors.As(err, &denied) || denied.status != http.StatusUnauthorized) {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if grant.Grant == "" {
		device, err = c.pair(ctx, workspace)
		if err != nil {
			return err
		}
		if err := saveSettings(deviceFile, device); err != nil {
			return err
		}
		if err := postDesktopJSON(ctx, workspace.server+route, device.Credential, nil, &grant); err != nil {
			return err
		}
	}
	if grant.Grant == "" || grant.HostKey == "" {
		return fmt.Errorf("LoopForge 未返回工作区连接凭据")
	}
	aliasHash := sha256.Sum256([]byte(workspace.server + "\x00" + workspace.runID))
	alias := fmt.Sprintf("loopforge-%x", aliasHash[:10])
	if err := c.configureSSH(ctx, workspace, device, grant, alias); err != nil {
		return err
	}
	return c.openURL(ctx, "vscode://vscode-remote/ssh-remote+"+alias+"/workspace")
}

func (c desktopConnector) pair(ctx context.Context, workspace desktopWorkspace) (desktopDevice, error) {
	devices := filepath.Join(c.root, "devices")
	if err := os.MkdirAll(devices, 0o700); err != nil {
		return desktopDevice{}, err
	}
	dir, err := os.MkdirTemp(devices, "device-")
	if err != nil {
		return desktopDevice{}, err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(dir)
		}
	}()
	pub, secret, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return desktopDevice{}, err
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		return desktopDevice{}, err
	}
	privateKey, err := ssh.MarshalPrivateKey(secret, "LoopForge")
	if err != nil {
		return desktopDevice{}, err
	}
	identity := filepath.Join(dir, "id_ed25519")
	if err := os.WriteFile(identity, pem.EncodeToMemory(privateKey), 0o600); err != nil {
		return desktopDevice{}, err
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return desktopDevice{}, err
	}
	verifier := base64.RawURLEncoding.EncodeToString(random[:])
	sum := sha256.Sum256([]byte(verifier))
	params := url.Values{
		"run": {workspace.runID}, "challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
		"publicKey": {strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))},
	}
	if err := c.openURL(ctx, workspace.server+"/desktop-ssh.html#"+params.Encode()); err != nil {
		return desktopDevice{}, err
	}

	pairing, stop := context.WithTimeout(ctx, 5*time.Minute)
	defer stop()
	tick := time.NewTicker(1500 * time.Millisecond)
	defer tick.Stop()
	for {
		var payload struct {
			Device string `json:"device"`
		}
		err := postDesktopJSON(pairing, workspace.server+"/api/workspace-ssh/exchange", "", map[string]string{"verifier": verifier}, &payload)
		if err != nil && pairing.Err() == nil {
			return desktopDevice{}, err
		}
		if payload.Device != "" {
			keep = true
			return desktopDevice{Credential: payload.Device, Identity: identity}, nil
		}
		select {
		case <-pairing.Done():
			if ctx.Err() != nil {
				return desktopDevice{}, ctx.Err()
			}
			return desktopDevice{}, fmt.Errorf("设备授权已超时，请在 LoopForge 中重新打开工作区")
		case <-tick.C:
		}
	}
}

func postDesktopJSON(ctx context.Context, address, credential string, data, result any) error {
	var body io.Reader
	if data != nil {
		raw, err := json.Marshal(data)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, body)
	if err != nil {
		return err
	}
	if data != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if credential != "" {
		req.Header.Set("Authorization", "LoopForgeSSH "+credential)
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusAccepted {
		return clientResponseError(response)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusAccepted {
		return nil
	}
	return json.NewDecoder(io.LimitReader(response.Body, 8192)).Decode(result)
}
