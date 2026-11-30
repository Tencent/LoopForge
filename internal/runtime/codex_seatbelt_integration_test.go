package runtime

import (
	"context"
	"encoding/json"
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
// seatbelt sandbox with a real model. Codex's own sandbox cannot nest inside
// seatbelt, so the node runs with danger-full-access; the platform sandbox
// still confines writes to the workspace. The node must write to its
// workspace and submit its gate result through the injected gate MCP.
//
// Known limitation (not asserted): codex exec forces approval_policy=never in
// headless mode, and under never with danger-full-access Codex auto-approves
// every MCP tool, including tools configured with approval_mode="prompt".
// Docker and bwrap nodes already run Codex this way.
//
//	AGENTFLOW_TEST_CODEX_SEATBELT=1 AGENTFLOW_TEST_CODEX_KEY=... \
//	AGENTFLOW_TEST_CODEX_BASE_URL=... AGENTFLOW_TEST_CODEX_MODEL=... \
//	go test ./internal/runtime -run TestCodexSeatbeltNodeWritesWorkspaceAndSubmitsGate -v
func TestCodexSeatbeltNodeWritesWorkspaceAndSubmitsGate(t *testing.T) {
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
	workspace := t.TempDir()
	provider := providerForKind("codex")
	sb, err := createSeatbelt("codex-seatbelt-it", workspace, domain.SandboxProfile{Driver: domain.SandboxDriverSeatbelt}, provider.SandboxRequirements())
	if err != nil {
		t.Skipf("seatbelt unavailable: %v", err)
	}
	sb = WithSandboxCredentials(sb, RunCredentials{Codex: ProviderCredential{APIKey: key, BaseURL: os.Getenv("AGENTFLOW_TEST_CODEX_BASE_URL")}})

	ex := domain.ExecutorDefinition{
		ID: "codex", Kind: "codex", Binary: "codex", Protocol: "jsonl",
		Args:  []string{"exec", "--json", "--sandbox", "workspace-write", "--skip-git-repo-check"},
		Model: os.Getenv("AGENTFLOW_TEST_CODEX_MODEL"),
	}
	agent := domain.AgentDefinition{ID: "seatbelt-probe", Name: "Seatbelt Probe", Prompt: "You are a terse test agent. Follow the task exactly."}
	gatePath := ".agentflow/gate-results/seatbelt-probe/attempt-1.json"
	prompt := "Run the shell command `echo seatbelt-ok > seatbelt.txt` in the current directory. " +
		"Then call submit_gate_result with decision \"pass\" and reason \"seatbelt write ok\"."

	var events []domain.TelemetryEvent
	sink := func(event domain.TelemetryEvent) { events = append(events, event) }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	output, err := NewExecutorRunner().Run(ctx, sb, fmt.Sprintf("inv-%d", time.Now().UnixNano()), ex, agent, domain.AgentAssetBundle{}, prompt, InvocationOptions{GateResultPath: gatePath}, sink)
	if err != nil {
		t.Fatalf("codex node failed: %v\n%s", err, output)
	}
	for _, event := range events {
		if strings.Contains(event.Message, "sandbox_apply") {
			t.Fatalf("Codex tried to nest its own sandbox: %s", event.Message)
		}
	}

	written, err := os.ReadFile(filepath.Join(workspace, "seatbelt.txt"))
	if err != nil || strings.TrimSpace(string(written)) != "seatbelt-ok" {
		t.Fatalf("workspace write missing: %q, %v\noutput=%s", written, err, output)
	}
	raw, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(gatePath)))
	if err != nil {
		t.Fatalf("gate result missing: %v\noutput=%s", err, output)
	}
	var result domain.GateResult
	if err := json.Unmarshal(raw, &result); err != nil || result.Decision != "pass" {
		t.Fatalf("gate result=%s err=%v", raw, err)
	}
}
