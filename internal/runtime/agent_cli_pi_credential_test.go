package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Pi reads a configured apiKey as an environment variable name; a literal key
// (or a "$NAME" string) is sent to the endpoint unchanged and the turn fails
// with 401.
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
	if provider.APIKey != agentCLIKeyEnv {
		t.Fatalf("Pi models.json apiKey = %q, want the env variable name %q", provider.APIKey, agentCLIKeyEnv)
	}
	if provider.Base != "https://api.example.com/v1" || provider.API != "openai-completions" {
		t.Fatalf("Pi provider = %+v", provider)
	}
	if strings.Contains(string(raw), "fixture-key") {
		t.Fatalf("Pi models.json must not carry the key itself")
	}
}