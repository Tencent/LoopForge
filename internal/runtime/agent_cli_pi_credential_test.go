package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Pi reads a configured apiKey through its config-value resolver, and the two
// Pi builds in the wild disagree: @earendil-works/pi-coding-agent (what this
// platform installs, 1.7.0) expands only "$NAME"/"${NAME}", while
// @mariozechner/pi-coding-agent (0.73.x) expands only a bare environment
// variable name. Both run a "!command" through the shell, so models.json
// references the key with "!printenv <env>"; a literal key, a bare name or a
// "$NAME" string is sent to the endpoint unchanged on one of the two builds
// and the turn fails with 401.
func TestAgentCLIPiCredentialNamesEnvVariable(t *testing.T) {
	home := t.TempDir()
	command := AgentCLICommand(AgentCLIPi, AgentCLICommandOptions{Model: "deepseek-flash", Prompt: "hi"})
	_, env, err := ApplyAgentCLICredential(AgentCLIPi, ProviderCredential{APIKey: "fixture-key", BaseURL: "https://api.example.com/v1", Protocol: AgentCLIProtocolChat},
		command.AgentCLI, HostAgentCLIHome(home), home, command.Argv)
	if err != nil {
		t.Fatal(err)
	}
	if got := env[agentCLIKeyEnv]; got != "fixture-key" {
		t.Fatalf("Pi key env %s = %q, want the key", agentCLIKeyEnv, got)
	}
	if got := env["PI_CODING_AGENT_DIR"]; got == "" {
		t.Fatalf("Pi agent dir env is empty")
	}
	raw, err := os.ReadFile(filepath.Join(home, ".pi", "agent", "models.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Providers map[string]struct {
			APIKey string `json:"apiKey"`
			Base   string `json:"baseUrl"`
			API    string `json:"api"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	provider := config.Providers["agentflow"]
	if provider.APIKey != "!printenv "+agentCLIKeyEnv {
		t.Fatalf("Pi models.json apiKey = %q, want the !printenv command for %q", provider.APIKey, agentCLIKeyEnv)
	}
	if provider.Base != "https://api.example.com/v1" || provider.API != "openai-completions" {
		t.Fatalf("Pi provider = %+v", provider)
	}
	if strings.Contains(string(raw), "fixture-key") {
		t.Fatalf("Pi models.json must not carry the key itself")
	}
}

// Read-only chat keeps Pi inside an allowlist. Pi has no exclude list; an
// unknown flag makes the CLI exit before the first turn, so it must not appear.
func TestAgentCLIPiReadOnlyUsesOnlyAllowlist(t *testing.T) {
	for _, argv := range [][]string{
		AgentCLICommand(AgentCLIPi, AgentCLICommandOptions{Model: "deepseek-flash", Prompt: "hi", Chat: true}).Argv,
		AgentCLICommand(AgentCLIPi, AgentCLICommandOptions{Model: "deepseek-flash", Prompt: "hi"}).Argv,
	} {
		if slices.Contains(argv, "--exclude-tools") {
			t.Fatalf("Pi argv carries the unsupported --exclude-tools: %q", argv)
		}
	}
	chat := AgentCLICommand(AgentCLIPi, AgentCLICommandOptions{Model: "deepseek-flash", Prompt: "hi", Chat: true}).Argv
	if i := slices.Index(chat, "--tools"); i < 0 || i+1 >= len(chat) || chat[i+1] != "read,codemode" {
		t.Fatalf("read-only chat allowlist = %q", chat)
	}
}

// Pi names new sessions itself and saves them under its HOME; --session only
// resolves existing sessions. A new turn must not pass a session at all, and a
// continued turn must use the flag Pi actually has.
func TestAgentCLIPiSessionFlags(t *testing.T) {
	fresh := AgentCLICommand(AgentCLIPi, AgentCLICommandOptions{Model: "deepseek-flash", Prompt: "hi"}).Argv
	for _, bad := range []string{"--session-id", "--session"} {
		if slices.Contains(fresh, bad) {
			t.Fatalf("fresh Pi turn passes %s: %q", bad, fresh)
		}
	}
	resumed := AgentCLICommand(AgentCLIPi, AgentCLICommandOptions{Model: "deepseek-flash", Prompt: "again", Resume: "session-1"}).Argv
	if slices.Contains(resumed, "--session-id") {
		t.Fatalf("resumed Pi turn uses the removed --session-id: %q", resumed)
	}
	i := slices.Index(resumed, "--session")
	if i < 0 || i+1 >= len(resumed) || resumed[i+1] != "session-1" {
		t.Fatalf("resumed Pi turn does not name its session: %q", resumed)
	}
}
