package domain

import "testing"

// Prevents treating an existing unprefixed OmniRoute token as an Anthropic
// API key when the upgraded server presents the credential editor.
func TestPublicUserLegacyClaudeGatewayUsesBearer(t *testing.T) {
	user := User{
		ClaudeCodeAPIKey:  "legacy-gateway-fixture",
		ClaudeCodeBaseURL: "http://127.0.0.1:20128",
	}
	public := PublicUser(user)
	if public.ClaudeCodeAuthMode != ClaudeCodeAuthBearer {
		t.Fatalf("legacy custom gateway must select bearer mode, got %q", public.ClaudeCodeAuthMode)
	}
	if public.ClaudeCodeAPIKey != "" || !public.ClaudeCodeAPIKeyConfigured {
		t.Fatal("public user response must report configuration without exposing the token")
	}
}

func TestSplitClaudeCodeExplicitAPIKeyMarker(t *testing.T) {
	secret, mode := SplitClaudeCodeCredential("ApiKey explicit-fixture-key")
	if secret != "explicit-fixture-key" || mode != ClaudeCodeAuthAPIKey {
		t.Fatalf("explicit custom API key not decoded: secret=%q mode=%q", secret, mode)
	}
}

func TestNormalizeClaudeCodeRejectsMalformedExplicitMarker(t *testing.T) {
	for _, malformed := range []string{"ApiKey ", "ApiKey two values"} {
		if _, err := NormalizeClaudeCodeCredentialForEndpoint(malformed, "", "https://gateway.example"); err == nil {
			t.Fatal("invalid custom credential marker was persisted as a usable token")
		}
	}
}

func TestNormalizeClaudeCodeCustomExplicitAndLegacyCredentials(t *testing.T) {
	const customURL = "https://gateway.example/anthropic"
	for _, tc := range []struct {
		name, input, selectedMode, baseURL, stored, runtimeMode string
	}{
		{"legacy raw custom", "legacy-fixture", "", customURL, "legacy-fixture", ClaudeCodeAuthBearer},
		{"explicit API key custom", "fixture-api-key", ClaudeCodeAuthAPIKey, customURL, "ApiKey fixture-api-key", ClaudeCodeAuthAPIKey},
		{"explicit API key official", "official-fixture", ClaudeCodeAuthAPIKey, "", "official-fixture", ClaudeCodeAuthAPIKey},
		{"explicit Bearer custom", "fixture-bearer", ClaudeCodeAuthBearer, customURL, "Bearer fixture-bearer", ClaudeCodeAuthBearer},
		{"switch marker to Bearer", "ApiKey old-fixture", ClaudeCodeAuthBearer, customURL, "Bearer old-fixture", ClaudeCodeAuthBearer},
		{"switch Bearer to API key", "Bearer old-fixture", ClaudeCodeAuthAPIKey, customURL, "ApiKey old-fixture", ClaudeCodeAuthAPIKey},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stored, err := NormalizeClaudeCodeCredentialForEndpoint(tc.input, tc.selectedMode, tc.baseURL)
			if err != nil || stored != tc.stored {
				t.Fatalf("credential normalization changed compatibility: stored=%q err=%v", stored, err)
			}
			secret, mode := SplitClaudeCodeCredentialForEndpoint(stored, tc.baseURL)
			if secret == "" || mode != tc.runtimeMode {
				t.Fatalf("round-trip lost credential auth mode: present=%t mode=%q", secret != "", mode)
			}
		})
	}
}
