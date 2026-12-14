package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CLIs the published platform image does not guarantee. Codex, CodeBuddy and
// DeepSeek Harness are baked into that image; the rest are installed only after
// a person asks from a failed conversation. Package names and installer URLs are fixed:
// the request may choose an engine, never a URL or a package.
const (
	cursorInstallerURL = "https://cursor.com/install"
	agyInstallerURL    = "https://antigravity.google/cli/install.sh"
)

// DeepSeekHarnessVersion is the dsh release the Dockerfile bundles and an
// installation without it downloads. It must be named explicitly: every dsh
// release is a prerelease requiring a newer Node than the image ships, so a
// bare package name resolves to no version at all.
const DeepSeekHarnessVersion = "0.2.2-rc.1"

type onDemandCLI struct {
	Engine       string
	Binary       string
	Package      string
	InstallerURL string
	RelaxEngines bool
	// Bundled CLIs ship in the published image, so its sandboxes never
	// install them.
	Bundled bool
}

var onDemandInstallSlot = make(chan struct{}, 1)

func onDemandCLICatalog() map[string]onDemandCLI {
	return map[string]onDemandCLI{
		"codex":       {Engine: "codex", Binary: "codex", Package: "@openai/codex", Bundled: true},
		"codebuddy":   {Engine: "codebuddy", Binary: "codebuddy", Package: "@tencent-ai/codebuddy-code", Bundled: true},
		"claude-code": {Engine: "claude-code", Binary: "claude", Package: "@anthropic-ai/claude-code"},
		"opencode":    {Engine: "opencode", Binary: "opencode", Package: "opencode-ai"},
		"cursor":      {Engine: "cursor", Binary: cursorCLIBinary, InstallerURL: cursorInstallerURL},
		"agy":         {Engine: "agy", Binary: "agy", InstallerURL: agyInstallerURL},
		"kimi":        {Engine: "kimi", Binary: "kimi", Package: "@moonshot-ai/kimi-code"},
		"pi":          {Engine: "pi", Binary: "pi", Package: "@earendil-works/pi-coding-agent"},
		"dsh":         {Engine: "dsh", Binary: "dsh", Package: "@deepseek-ai/dsh@" + DeepSeekHarnessVersion, RelaxEngines: true, Bundled: true},
	}
}

// OnDemandInstallable reports whether a failed conversation may offer to
// install this CLI. The set is the chat executors, not a caller-supplied name.
func OnDemandInstallable(engine string) bool {
	_, ok := onDemandCLICatalog()[engine]
	return ok
}

// OnDemandCLIPath returns the executable installed for engine, when one is
// already on disk. It does not download anything.
func OnDemandCLIPath(engine string) (string, bool) {
	spec, ok := onDemandCLICatalog()[engine]
	if !ok {
		return "", false
	}
	if engine == AgentCLICursor {
		if path := sharedCursorCLIPath(); fileIsExecutable(path) {
			return path, true
		}
	}
	path := onDemandBinary(spec)
	if path == "" || !fileIsExecutable(path) {
		return "", false
	}
	return path, true
}

func onDemandBinary(spec onDemandCLI) string {
	if spec.InstallerURL != "" {
		home, err := os.UserHomeDir()
		if err != nil || strings.TrimSpace(home) == "" {
			return ""
		}
		return filepath.Join(home, ".local", "bin", spec.Binary)
	}
	root := RuntimeCLIDir()
	if root == "" {
		return ""
	}
	if spec.Engine == "claude-code" {
		return claudeCodeBinary(root)
	}
	return filepath.Join(root, spec.Engine, "current", "node_modules", ".bin", spec.Binary)
}

// InstallOnDemandCLI installs one allowlisted CLI and returns its executable
// path. A second call reuses the first installation.
func InstallOnDemandCLI(ctx context.Context, engine string) (string, error) {
	return InstallOnDemandCLIWithProgress(ctx, engine, nil)
}

// InstallOnDemandCLIWithProgress reports stages as the installer reaches them.
func InstallOnDemandCLIWithProgress(ctx context.Context, engine string, report CLIInstallReporter) (string, error) {
	spec, ok := onDemandCLICatalog()[engine]
	if !ok {
		return "", fmt.Errorf("不能从对话安装 %s", engine)
	}
	select {
	case onDemandInstallSlot <- struct{}{}:
		defer func() { <-onDemandInstallSlot }()
	case <-ctx.Done():
		return "", fmt.Errorf("等待安装超时或已取消：%w", ctx.Err())
	}
	report.phase(CLIInstallPreparing)
	if path, ok := OnDemandCLIPath(engine); ok {
		return path, nil
	}
	var path string
	var err error
	switch {
	case spec.Engine == "claude-code":
		path, err = ensureClaudeCode(ctx, report)
	case spec.Engine == AgentCLICursor && sharedCursorCLIPath() != "":
		path, err = prepareSharedCursorCLI(ctx, true, report)
	case spec.InstallerURL != "":
		home, homeErr := os.UserHomeDir()
		if homeErr != nil || strings.TrimSpace(home) == "" {
			return "", errors.New("无法确定安装用户的主目录")
		}
		path, err = installScriptCLI(ctx, spec, home, report)
	default:
		path, err = installNPMCLI(ctx, spec, report)
	}
	if err != nil {
		return "", fmt.Errorf("安装 %s 失败：%w", onDemandCLILabel(spec.Engine), err)
	}
	return path, nil
}

func onDemandCLILabel(engine string) string {
	switch engine {
	case "codex":
		return "Codex"
	case "codebuddy":
		return "CodeBuddy"
	case "claude-code":
		return "Claude Code"
	default:
		return AgentCLILabel(engine)
	}
}

func installNPMCLI(ctx context.Context, spec onDemandCLI, report CLIInstallReporter) (string, error) {
	root := RuntimeCLIDir()
	if root == "" {
		return "", errors.New("没有配置 CLI 安装目录")
	}
	if _, err := exec.LookPath("npm"); err != nil {
		return "", errors.New("服务器上没有 npm，无法安装")
	}
	parent := filepath.Join(root, spec.Engine)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", fmt.Errorf("准备安装目录失败：%w", err)
	}
	stage, err := os.MkdirTemp(parent, ".install-")
	if err != nil {
		return "", fmt.Errorf("准备安装目录失败：%w", err)
	}
	defer os.RemoveAll(stage)
	if err := os.Chmod(stage, 0o755); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "npm", npmCLIInstallArgs(stage, spec)...)
	cmd.Dir = stage
	cmd.Env = npmInstallEnv()
	report.phase(CLIInstallInstalling)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", errors.New(installCommandError(ctx, err, out))
	}
	report.phase(CLIInstallVerifying)
	return activateNPMStage(parent, stage, spec.Binary)
}

// npm lifecycle scripts need the package registry, network settings and
// toolchain, not the platform's database, signing keys or model credentials.
func npmInstallEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		key = strings.ToUpper(key)
		switch key {
		case "HOME", "PATH", "LANG", "LC_ALL", "TMPDIR", "TEMP", "TMP", "USER", "SHELL",
			"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "SSL_CERT_FILE", "SSL_CERT_DIR",
			"NODE_EXTRA_CA_CERTS", "XDG_CACHE_HOME", "CI":
			env = append(env, entry)
		default:
			if strings.HasPrefix(key, "NPM_") {
				env = append(env, entry)
			}
		}
	}
	return env
}

// npmCLIInstallArgs builds the npm install argv for installing spec into stage.
func npmCLIInstallArgs(stage string, spec onDemandCLI) []string {
	args := []string{"install", "--prefix", stage, "--no-audit", "--no-fund", "--omit=dev", "--save-exact"}
	if spec.RelaxEngines {
		args = append(args, "--engine-strict=false")
	} else {
		args = append(args, "--engine-strict")
	}
	return append(args, spec.Package)
}

// activateNPMStage verifies the staged binary, replaces parent/current with
// stage and returns the binary path inside the activated directory.
func activateNPMStage(parent, stage, binary string) (string, error) {
	staged := filepath.Join(stage, "node_modules", ".bin", binary)
	if !fileIsExecutable(staged) {
		return "", fmt.Errorf("安装后没有找到可执行文件 %s", binary)
	}
	target := filepath.Join(parent, "current")
	if err := os.RemoveAll(target); err != nil {
		return "", err
	}
	if err := os.Rename(stage, target); err != nil {
		return "", fmt.Errorf("启用安装结果失败：%w", err)
	}
	return filepath.Join(target, "node_modules", ".bin", binary), nil
}

// The sandbox downloads the complete HTTPS installer inside the container
// before executing it, with one retry on transfer failure.
func scriptCLIInstaller(url string) string {
	return "installer_url=" + shellSingleQuote(url) + "\n" + `installer_file=$(mktemp)
trap 'rm -f "$installer_file"' EXIT
download_installer() {
  curl -fsSL --proto '=https' --tlsv1.2 --connect-timeout 10 --max-time 45 -o "$installer_file" "$installer_url"
}
if ! download_installer; then
  sleep 1
  download_installer
fi
bash -o pipefail "$installer_file" >&2`
}

// installErrorLimit bounds the message shown for a failed CLI install.
const installErrorLimit = 180

func installCommandError(ctx context.Context, err error, out []byte) string {
	if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "安装超时或已取消"
	}
	text := strings.Join(strings.Fields(tailOutput(out)), " ")
	if text == "" {
		text = err.Error()
	}
	// Downloaders print a long progress bar before their final error. Keep the
	// final cause, but npm ends with proxy hints and a debug log path, so show
	// the beginning too where npm puts "npm error code" and the fetch reason.
	if runes := []rune(text); len(runes) > installErrorLimit {
		head, tail := installErrorLimit*2/5, installErrorLimit*3/5-1
		if cause := strings.Index(text, " reason: "); cause >= 0 {
			// npm reports "FetchError: … reason: <detail>" once; root the end
			// excerpt at it so the reason survives even when the debug log
			// path follows.
			if end := len([]rune(text[:cause])) + tail; end < len(runes) {
				return string(runes[:head]) + "…" + string(runes[end-tail:end])
			}
		}
		text = string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
	}
	return text
}
