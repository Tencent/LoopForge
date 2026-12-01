package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// Opt-in: runs the installed Codex CLI as a LOOP node inside the macOS
// seatbelt sandbox with a real model and an HTTPS credential for a generic
// (non-GitHub, non-Gongfeng) Git host. The agent's tool shell must be able to
// obtain that credential through the run's Git helper, as `git push` does.
//
//	AGENTFLOW_TEST_CODEX_SEATBELT=1 AGENTFLOW_TEST_CODEX_KEY=... \
//	AGENTFLOW_TEST_CODEX_BASE_URL=... AGENTFLOW_TEST_CODEX_MODEL=... \
//	go test ./internal/runtime -run TestCodexSeatbeltNodeToolShellUsesGitCredentialHelper -v
func TestCodexSeatbeltNodeToolShellUsesGitCredentialHelper(t *testing.T) {
	if os.Getenv("AGENTFLOW_TEST_CODEX_SEATBELT") != "1" {
		t.Skip("set AGENTFLOW_TEST_CODEX_SEATBELT=1 with AGENTFLOW_TEST_CODEX_KEY to run Codex inside seatbelt")
	}
	if goruntime.GOOS != "darwin" {
		t.Skip("seatbelt is only available on macOS")
	}
	key := os.Getenv("AGENTFLOW_TEST_CODEX_KEY")
	if key == "" {
		t.Skip("no AGENTFLOW_TEST_CODEX_KEY")
	}
	const host, token = "gitea.example.com", "fixture-sop-git-token"
	workspace := t.TempDir()
	probe := "#!/bin/sh\n" +
		"printf 'protocol=https\\nhost=" + host + "\\n\\n' | git credential fill > git-credential.txt 2>&1\n" +
		"echo \"exit=$?\" >> git-credential.txt\n" +
		"env | grep -c '^GIT_CONFIG_' > git-env.txt\n" +
		"exit 0\n"
	if err := os.WriteFile(filepath.Join(workspace, "probe.sh"), []byte(probe), 0o755); err != nil {
		t.Fatal(err)
	}
	provider := providerForKind("codex")
	sb, err := createSeatbelt("codex-seatbelt-git-it", workspace, domain.SandboxProfile{Driver: domain.SandboxDriverSeatbelt}, provider.SandboxRequirements())
	if err != nil {
		t.Skipf("seatbelt unavailable: %v", err)
	}
	sb = WithSandboxCredentials(sb, RunCredentials{
		Codex: ProviderCredential{APIKey: key, BaseURL: os.Getenv("AGENTFLOW_TEST_CODEX_BASE_URL")},
		GitHTTPCredentials: map[string]domain.GitHTTPExecutionCredential{
			host: {GitHTTPCredential: domain.GitHTTPCredential{Host: host, Username: "sop-user", Platform: "other"}, Token: token},
		},
	})

	ex := domain.ExecutorDefinition{
		ID: "codex", Kind: "codex", Binary: "codex", Protocol: "jsonl",
		Args:  []string{"exec", "--json", "--sandbox", "workspace-write", "--skip-git-repo-check"},
		Model: os.Getenv("AGENTFLOW_TEST_CODEX_MODEL"),
	}
	agent := domain.AgentDefinition{ID: "seatbelt-git-probe", Name: "Seatbelt Git Probe", Prompt: "You are a terse test agent. Follow the task exactly."}
	gatePath := ".agentflow/gate-results/seatbelt-git-probe/attempt-1.json"
	prompt := "Run the shell command `sh ./probe.sh` in the current directory exactly once and run nothing else. " +
		"Then call submit_gate_result with decision \"pass\" and reason \"probe done\"."

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	output, err := NewExecutorRunner().Run(ctx, sb, fmt.Sprintf("inv-%d", time.Now().UnixNano()), ex, agent, domain.AgentAssetBundle{}, prompt, InvocationOptions{GateResultPath: gatePath}, func(domain.TelemetryEvent) {})
	if err != nil {
		t.Fatalf("codex node failed: %v\n%s", err, output)
	}
	got, err := os.ReadFile(filepath.Join(workspace, "git-credential.txt"))
	if err != nil {
		t.Fatalf("probe did not run: %v\noutput=%s", err, output)
	}
	count, _ := os.ReadFile(filepath.Join(workspace, "git-env.txt"))
	if !strings.Contains(string(got), "password="+token) {
		t.Fatalf("tool shell could not use the run's Git credential helper (GIT_CONFIG_* variables: %s):\n%s", strings.TrimSpace(string(count)), got)
	}
}
