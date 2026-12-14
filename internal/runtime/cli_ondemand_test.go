package runtime

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallCommandErrorKeepsFinalCause(t *testing.T) {
	const cause = "下载失败：连接已关闭"
	output := strings.Repeat("### 19.6%\r", 90) + cause
	got := installCommandError(context.Background(), errors.New("exit status 1"), []byte(output))
	if len([]rune(got)) != installErrorLimit || !strings.HasSuffix(got, cause) {
		t.Fatalf("long installer output lost its final error: %q", got)
	}
}

// npm puts the failure reason first ("npm error code", the fetch error) and
// ends with proxy hints plus a debug log path, so a tail-only excerpt hides
// the cause from the user.
func TestInstallCommandErrorShowsNPMCauseNotJustLogPath(t *testing.T) {
	var output strings.Builder
	output.WriteString("npm error code ECONNREFUSED\nnpm error syscall connect\n")
	output.WriteString("npm error FetchError: request to http://127.0.0.1:18691/@openai%2fcodex failed, reason: connect ECONNREFUSED 127.0.0.1:18691\n")
	output.WriteString("npm error\n")
	output.WriteString("npm error For a full report see:\nnpm error /root/.npm/_logs/2026-12-01T19_22_05_971Z-debug-0.log\n")
	output.WriteString("npm notice If you need help configuring a proxy, see: 'npm help config'\n")
	output.WriteString("npm error A complete log of this run can be found in: /root/.npm/_logs/2026-12-01T19_22_05_971Z-debug-0.log\n")
	got := installCommandError(context.Background(), errors.New("exit status 1"), []byte(output.String()))
	if len([]rune(got)) != installErrorLimit {
		t.Fatalf("length %d: %q", len([]rune(got)), got)
	}
	for _, want := range []string{"npm error code ECONNREFUSED", "reason: connect ECONNREFUSED"} {
		if !strings.Contains(got, want) {
			t.Fatalf("npm failure cause %q missing from %q", want, got)
		}
	}
}

const genericFakeNPM = `#!/bin/sh
printf '%s\n' "$*" >> "$NPM_TEST_LOG"
[ "$NPM_TEST_FAIL" = 1 ] && { echo 'npm ERR! registry unreachable'; exit 1; }
prefix=""
prev=""
for arg in "$@"; do
  if [ "$prev" = "--prefix" ]; then prefix=$arg; fi
  prev=$arg
done
[ -n "$prefix" ] || { echo 'npm ERR! missing prefix'; exit 1; }
mkdir -p "$prefix/node_modules/.bin"
printf '#!/bin/sh\necho ok\n' > "$prefix/node_modules/.bin/$NPM_TEST_BIN"
chmod 755 "$prefix/node_modules/.bin/$NPM_TEST_BIN"
`

func TestInstallOnDemandCLIInstallsNPMPackageOnce(t *testing.T) {
	root := t.TempDir()
	log := filepath.Join(t.TempDir(), "npm.log")
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", root)
	t.Setenv("NPM_TEST_LOG", log)
	t.Setenv("NPM_TEST_BIN", "opencode")
	useFakeCommands(t, map[string]string{"npm": genericFakeNPM})

	first, err := InstallOnDemandCLI(context.Background(), "opencode")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "opencode", "current", "node_modules", ".bin", "opencode")
	if first != want {
		t.Fatalf("binary %q", first)
	}
	if got, ok := OnDemandCLIPath("opencode"); !ok || got != want {
		t.Fatalf("installed path %q %v", got, ok)
	}
	second, err := InstallOnDemandCLI(context.Background(), "opencode")
	if err != nil || second != want {
		t.Fatalf("reuse %q %v", second, err)
	}
	calls, _ := os.ReadFile(log)
	if strings.Count(string(calls), "\n") != 1 || !strings.Contains(string(calls), "opencode-ai") || !strings.Contains(string(calls), "--engine-strict") || strings.Contains(string(calls), "--engine-strict=false") {
		t.Fatalf("npm calls: %s", calls)
	}
	if staged, _ := filepath.Glob(filepath.Join(root, "opencode", ".install-*")); len(staged) != 0 {
		t.Fatalf("staging directories left behind: %v", staged)
	}
}

func TestInstallOnDemandCLIKeepsDeepSeekEngineRelaxation(t *testing.T) {
	root := t.TempDir()
	log := filepath.Join(t.TempDir(), "npm.log")
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", root)
	t.Setenv("NPM_TEST_LOG", log)
	t.Setenv("NPM_TEST_BIN", "dsh")
	useFakeCommands(t, map[string]string{"npm": genericFakeNPM})
	if _, err := InstallOnDemandCLI(context.Background(), "dsh"); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "@deepseek-ai/dsh@"+DeepSeekHarnessVersion) || !strings.Contains(string(calls), "--engine-strict=false") {
		t.Fatalf("npm calls: %s", calls)
	}
}

func TestInstallOnDemandCLIReportsNPMFailureWithoutActivating(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", root)
	t.Setenv("NPM_TEST_LOG", filepath.Join(t.TempDir(), "npm.log"))
	t.Setenv("NPM_TEST_FAIL", "1")
	t.Setenv("NPM_TEST_BIN", "kimi")
	useFakeCommands(t, map[string]string{"npm": genericFakeNPM})
	if _, err := InstallOnDemandCLI(context.Background(), "kimi"); err == nil || !strings.Contains(err.Error(), "registry unreachable") {
		t.Fatalf("error %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "kimi", "current")); !os.IsNotExist(err) {
		t.Fatalf("failed install was activated: %v", err)
	}
}

func TestInstallOnDemandCLIInstallsCursorWithOfficialInstaller(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", t.TempDir())
	const installer = `set -eu
package="$HOME/.local/share/cursor-agent/versions/2026.11.22-e9042b2"
mkdir -p "$package"
mkdir -p "$HOME/.local/bin"
printf '#!/bin/sh\necho cursor\n' > "$package/cursor-agent"
chmod 755 "$package/cursor-agent"
printf 'runtime\n' > "$package/index.js"
ln -s "$package/cursor-agent" "$HOME/.local/bin/cursor-agent"
`
	var calls []string
	saved := cliInstallerHTTP
	cliInstallerHTTP = &http.Client{Transport: cliInstallerTestTransport(func(req *http.Request) (*http.Response, error) {
		calls = append(calls, req.URL.String())
		return &http.Response{
			StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(installer)),
			ContentLength: int64(len(installer)),
		}, nil
	})}
	t.Cleanup(func() { cliInstallerHTTP = saved })

	path, err := InstallOnDemandCLI(context.Background(), "cursor")
	if err != nil {
		t.Fatal(err)
	}
	if path != sharedCursorCLIPath() || !fileIsExecutable(path) {
		t.Fatalf("binary %q", path)
	}
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "index.js")); err != nil || string(data) != "runtime\n" {
		t.Fatalf("Cursor runtime files missing: %q %v", data, err)
	}
	if _, err := InstallOnDemandCLI(context.Background(), "cursor"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0] != "https://cursor.com/install" {
		t.Fatalf("installer requests: %v", calls)
	}
}

type cliInstallerTestTransport func(*http.Request) (*http.Response, error)

func (f cliInstallerTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestCursorSharesOnlyTheExistingPackage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", t.TempDir())
	legacy := filepath.Join(home, ".local", "bin", cursorCLIBinary)
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(writeScript(t, "#!/bin/sh\n"), legacy); err != nil {
		t.Fatal(err)
	}
	if got, err := prepareSharedCursorCLI(t.Context(), false, nil); err != nil || got != "" {
		t.Fatalf("shared a launcher outside the official package directory: %q %v", got, err)
	}
	if err := os.Remove(legacy); err != nil {
		t.Fatal(err)
	}
	packageDir := filepath.Join(home, ".local", "share", cursorCLIBinary, "versions", "2026.11.22-e9042b2")
	if err := os.MkdirAll(packageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	official := filepath.Join(packageDir, cursorCLIBinary)
	if err := os.WriteFile(official, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(official, legacy); err != nil {
		t.Fatal(err)
	}
	path, err := prepareSharedCursorCLI(t.Context(), false, nil)
	if err != nil || path != sharedCursorCLIPath() || !fileIsExecutable(path) || !fileIsExecutable(legacy) {
		t.Fatalf("reuse: %q %v", path, err)
	}
}

func TestInstallOnDemandCLIRejectsUnknownEngineAndEmptyDirectory(t *testing.T) {
	if OnDemandInstallable("not-a-cli") {
		t.Fatal("unknown engine must not be installable")
	}
	if _, err := InstallOnDemandCLI(context.Background(), "not-a-cli"); err == nil || !strings.Contains(err.Error(), "不能从对话安装") {
		t.Fatalf("error %v", err)
	}
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", "")
	useFakeCommands(t, map[string]string{"npm": genericFakeNPM})
	if _, err := InstallOnDemandCLI(context.Background(), "pi"); err == nil || !strings.Contains(err.Error(), "没有配置 CLI 安装目录") {
		t.Fatalf("error %v", err)
	}
}

func TestInstallOnDemandClaudeCodeUsesPinnedRelease(t *testing.T) {
	root := t.TempDir()
	log := filepath.Join(t.TempDir(), "npm.log")
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", root)
	t.Setenv("NPM_TEST_LOG", log)
	useFakeCommands(t, map[string]string{"npm": fakeNPM})
	path, err := InstallOnDemandCLI(context.Background(), "claude-code")
	if err != nil {
		t.Fatal(err)
	}
	if path != claudeCodeBinary(root) {
		t.Fatalf("binary %q", path)
	}
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "@anthropic-ai/claude-code@"+ClaudeCodeVersion) {
		t.Fatalf("npm calls: %s", calls)
	}
}

func TestOnDemandNPMChildEnvironment(t *testing.T) {
	t.Setenv("AGENTFLOW_MYSQL_DSN", "only-for-service")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "only-for-service")
	t.Setenv("CODEBUDDY_API_KEY", "only-for-service")
	t.Setenv("NODE_OPTIONS", "only-for-service")
	t.Setenv("npm_config_registry", "https://registry.example.invalid/")
	t.Setenv("https_proxy", "http://proxy.example.invalid/")
	got := strings.Join(npmInstallEnv(), "\n")
	if strings.Contains(got, "only-for-service") || !strings.Contains(got, "npm_config_registry=https://registry.example.invalid/") || !strings.Contains(got, "https_proxy=http://proxy.example.invalid/") {
		t.Fatal("npm install must isolate platform credentials and keep registry and network settings")
	}
}
