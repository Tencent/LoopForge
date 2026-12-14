//go:build clilive

package runtime

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/managedcli"
)

// Opt-in check for installed CLIs. CLI_LIVE_FILE=1 additionally exercises
// workspace tools and verifies the created file before closing the sandbox.
func TestLiveSOPSandboxes(t *testing.T) {
	if os.Getenv("CLI_LIVE") != "1" {
		t.Skip("set CLI_LIVE=1 to run CLI sandbox conversations")
	}
	cfg := loadLiveConfig(t)
	root := os.Getenv("CLI_LIVE_WORKSPACE")
	if root == "" {
		t.Fatal("CLI_LIVE_WORKSPACE is required so a docker sandbox can mount a host path")
	}
	for _, kind := range liveCLIOrder {
		item, ok := cfg[kind]
		if !ok || strings.TrimSpace(item.Key) == "" {
			t.Run(kind, func(t *testing.T) { t.Skip("no key") })
			continue
		}
		for _, driver := range []string{"local", "native", "docker"} {
			t.Run(kind+"/"+driver, func(t *testing.T) {
				runLiveSOP(t, root, kind, driver, item)
			})
		}
	}
}

func runLiveSOP(t *testing.T, root, kind, driver string, item liveCLIConfig) {
	t.Helper()
	bin, err := exec.LookPath(conversationBinary(kind))
	if err != nil {
		t.Fatalf("CLI 不在镜像 PATH 中: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout())
	defer cancel()
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	// Each invocation owns its workspace and locks, including concurrent probes.
	dir, err := os.MkdirTemp(root, "live-"+kind+"-"+driver+"-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := RemoveWorkspaceTree(dir); err != nil {
			t.Errorf("清理测试目录: %v", err)
		}
	}()
	id := filepath.Base(dir)
	mgr := NewManager(dir)
	profile := domain.SandboxProfile{Driver: driver}
	var resources SandboxResources
	if driver == "docker" {
		resources.Dockerfile = domain.DockerfileDefinition{ID: "isolated", Content: IsolatedDockerfile}
	}
	creds := liveRunCredentials(kind, item)
	sb, err := mgr.AcquireRun(ctx, id, profile, SandboxRequirements{}, creds, resources)
	if err != nil {
		t.Fatalf("打开沙箱: %v", err)
	}
	defer func() {
		if err := sb.Close(context.Background()); err != nil {
			t.Errorf("关闭沙箱: %v", err)
		}
		if driver == "docker" {
			if err := mgr.DestroyRun(id); err != nil {
				t.Errorf("清理 Docker 沙箱: %v", err)
			}
		}
	}()
	workspace := sb.Workspace()
	agentRoot := ".agentflow/test"
	if err := os.MkdirAll(filepath.Join(workspace, agentRoot), 0o700); err != nil {
		t.Fatal(err)
	}
	prompt := "Reply with exactly the single word pong."
	system := prompt + " Do not use tools."
	proof := ""
	if os.Getenv("CLI_LIVE_FILE") == "1" {
		proof = newAgentCLISessionID()
		system = "Use your file or shell tool to create the requested file. Do not change any other files."
		prompt = "Write exactly one line to ./" + liveProofFilename + " in the current directory. Then reply with exactly the single word pong. The line is\n" + proof
	}
	if err := os.WriteFile(filepath.Join(workspace, agentRoot, "agent-system.md"), []byte(system), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved := sandboxDriver(sb)
	ex := domain.ExecutorDefinition{Kind: kind, Binary: bin, Model: item.Model, Args: liveExecutorArgs(kind), Protocol: "stream-json"}
	if kind == "codex" {
		ex.Protocol = "jsonl"
	}
	command, err := providerForKind(kind).Prepare(providerInvocation{
		Executor: ex,
		Compiled: compiledConfig{AgentRoot: agentRoot, AgentID: "live", SystemPrompt: system},
		Prompt:   prompt,
		Driver:   resolved,
	})
	if err != nil {
		t.Fatalf("准备命令: %v", err)
	}
	// Keep the multi-provider config path out of the CLI's environment.
	// The probe needs neither update checks nor a telemetry collector.
	command.Telemetry = nil
	command.environment = mergeEnvironmentMaps(command.environment, managedcli.AutoUpdateEnvironment(kind), map[string]string{"CLI_LIVE_CONFIG": ""})
	if kind == "claude-code" {
		command.environment["CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC"] = "1"
	}
	// Parse only process.stdout. A prompt echo, diagnostic or failed result
	// containing "pong" does not demonstrate a successful model reply.
	observer := NewProtocolObserver(ex, nil)
	out, err := sb.Exec(ctx, command, observer.Handle)
	observer.Finalize(err == nil)
	if err == nil {
		err = observer.SOPResultError()
	}
	if err != nil {
		t.Fatalf("执行失败: %s\n%s", item.diagnostic(err.Error()), item.diagnostic(out))
	}
	if !strings.EqualFold(strings.TrimSpace(observer.VisibleOutput()), "pong") {
		t.Fatalf("未收到 pong 回复\n%s", item.diagnostic(out))
	}
	if proof != "" {
		if err := verifyLiveProof(workspace, proof); err != nil {
			t.Fatalf("验证工作区文件失败: %v", err)
		}
		t.Log("verified workspace file contents")
	}
	t.Log("received pong")
}

const liveProofFilename = "loopforge-live-proof.txt"

func verifyLiveProof(workspace, proof string) error {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(liveProofFilename)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("expected a regular file")
	}
	file, err := root.Open(liveProofFilename)
	if err != nil {
		return err
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, int64(len(proof)+3)))
	if err != nil {
		return err
	}
	if text := string(contents); text != proof && text != proof+"\n" && text != proof+"\r\n" {
		return errors.New("file does not match this invocation")
	}
	return nil
}

func liveRunCredentials(kind string, item liveCLIConfig) RunCredentials {
	cred := ProviderCredential{APIKey: item.Key, BaseURL: item.BaseURL, Protocol: item.Protocol}
	creds := RunCredentials{AgentCLI: map[string]ProviderCredential{}}
	switch kind {
	case "codebuddy":
		creds.CodeBuddy = CodeBuddyCredential{APIKey: item.Key, BaseURL: item.BaseURL, InternetEnvironment: item.Environment}
	case "codex":
		creds.Codex = cred
	case "claude-code":
		creds.ClaudeCode = cred
	default:
		creds.AgentCLI[kind] = cred
	}
	return creds
}
