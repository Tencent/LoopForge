package runtime

import (
	"testing"

	"agentflow/internal/domain"
)

// Regression: old fork persisted raw credentials for custom Anthropic-compatible
// gateways. Upstream's API-key default must not silently override bearer auth.
func TestBindClaudeCodeNormalizesV1BeforeCLIAppendsMessages(t *testing.T) {
	for _, tc := range []struct {
		name, raw, want string
	}{
		{"official v1", "https://api.anthropic.com/v1/", "https://api.anthropic.com"},
		{"custom gateway v1", "https://gateway.example/anthropic/v1/", "https://gateway.example/anthropic"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{}
			if !BindClaudeCodeCredential(env, "fixture-token", tc.raw) {
				t.Fatal("credential unexpectedly rejected")
			}
			if env["ANTHROPIC_BASE_URL"] != tc.want {
				t.Fatalf("Claude Code appends /v1/messages, so base URL must be root: got %q want %q", env["ANTHROPIC_BASE_URL"], tc.want)
			}
		})
	}
}

func TestBindClaudeCodeCredentialLegacyAndExplicitModes(t *testing.T) {
	testCases := []struct {
		name, stored, endpoint, apiKey, authToken string
	}{
		{"legacy OmniRoute raw custom", "legacy-gateway-fixture", "http://127.0.0.1:20128", "", "legacy-gateway-fixture"},
		{"official Anthropic raw", "official-fixture-key", "https://api.anthropic.com", "official-fixture-key", ""},
		{"official Anthropic empty base URL", "official-fixture-key", "", "official-fixture-key", ""},
		{"official Anthropic v1 base", "official-fixture-key", "https://api.anthropic.com/v1", "official-fixture-key", ""},
		{"official Anthropic https default port", "official-fixture-key", "https://api.anthropic.com:443/v1", "official-fixture-key", ""},
		{"spoofed Anthropic host", "spoof-fixture-key", "https://api.anthropic.com.evil.example/v1", "", "spoof-fixture-key"},
		{"explicit gateway Bearer", "Bearer explicit-fixture-token", "https://gateway.example/anthropic", "", "explicit-fixture-token"},
		{"explicit gateway API key", "ApiKey explicit-fixture-key", "https://gateway.example/anthropic", "explicit-fixture-key", ""},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			env := map[string]string{
				"ANTHROPIC_API_KEY":       "stale-host-key",
				"ANTHROPIC_AUTH_TOKEN":    "stale-host-bearer",
				"CLAUDE_CODE_OAUTH_TOKEN": "stale-host-login",
			}
			if !BindClaudeCodeCredential(env, testCase.stored, testCase.endpoint) {
				t.Fatal("configured credential was rejected")
			}
			if env["ANTHROPIC_API_KEY"] != testCase.apiKey ||
				env["ANTHROPIC_AUTH_TOKEN"] != testCase.authToken ||
				env["CLAUDE_CODE_OAUTH_TOKEN"] != "" {
				t.Fatalf("wrong mutually exclusive Claude authentication environment (api-key present=%t, bearer present=%t, oauth present=%t)",
					env["ANTHROPIC_API_KEY"] != "", env["ANTHROPIC_AUTH_TOKEN"] != "", env["CLAUDE_CODE_OAUTH_TOKEN"] != "")
			}
		})
	}
	_, mode := domain.SplitClaudeCodeCredential("Bearer explicit-fixture-token")
	if mode != domain.ClaudeCodeAuthBearer {
		t.Fatal("existing Bearer marker unexpectedly changed")
	}
}
