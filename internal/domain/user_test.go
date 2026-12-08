package domain

import "testing"

func TestSplitClaudeCodeBareApiKeyLegacyAndIncompleteMarker(t *testing.T) {
	for _, tc := range []struct {
		name, stored, expectedSecret, expectedMode string
	}{
		{name: "bare literal legacy key", stored: "ApiKey", expectedSecret: "ApiKey", expectedMode: ClaudeCodeAuthAPIKey},
		{name: "bare literal lowercase legacy key", stored: "apikey", expectedSecret: "apikey", expectedMode: ClaudeCodeAuthAPIKey},
		{name: "incomplete marker with trailing space", stored: "ApiKey ", expectedSecret: "", expectedMode: ClaudeCodeAuthAPIKey},
		{name: "incomplete marker with trailing newline", stored: "ApiKey\n", expectedSecret: "", expectedMode: ClaudeCodeAuthAPIKey},
		{name: "invalid marked token with space", stored: "ApiKey two values", expectedSecret: "", expectedMode: ClaudeCodeAuthAPIKey},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secret, mode := SplitClaudeCodeCredential(tc.stored)
			if secret != tc.expectedSecret || mode != tc.expectedMode {
				t.Fatalf("secret=%q mode=%q; want %q %q", secret, mode, tc.expectedSecret, tc.expectedMode)
			}
		})
	}
	if secret, mode := SplitClaudeCodeCredentialForEndpoint("ApiKey", "https://gateway.example/v1"); secret != "ApiKey" || mode != ClaudeCodeAuthBearer {
		t.Fatalf("bare legacy literal must stay bearer on custom endpoint: secret=%q mode=%q", secret, mode)
	}
	if normalized, err := NormalizeClaudeCodeCredentialForEndpoint("ApiKey", "", "https://gateway.example/v1"); err != nil || normalized != "ApiKey" {
		t.Fatalf("bare legacy literal rejected: normalized=%q err=%v", normalized, err)
	}
	if normalized, err := NormalizeClaudeCodeCredentialForEndpoint("ApiKey ", "", "https://gateway.example/v1"); err == nil || normalized != "" {
		t.Fatalf("incomplete custom marker accepted: normalized=%q err=%v", normalized, err)
	}
}

func TestNormalizeCodeBuddyInternetEnvironment(t *testing.T) {
	for raw, want := range map[string]string{
		"":              "",
		"  ":            "",
		"public":        "",
		"INTL":          "",
		"international": "",
		"国际站":           "",
		"internal":      "internal",
		" China ":       "internal",
		"cn":            "internal",
		"国内站":           "internal",
		"ioa":           "ioa",
		"iOA":           "ioa",
		"CloudHosted":   CodeBuddyCloudHosted,
		"selfhosted":    CodeBuddySelfHosted,
	} {
		if got, ok := NormalizeCodeBuddyInternetEnvironment(raw); !ok || got != want {
			t.Fatalf("NormalizeCodeBuddyInternetEnvironment(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	// The CLI would silently use the international edition for these.
	for _, raw := range []string{"intranet", "国内", "io a"} {
		if got, ok := NormalizeCodeBuddyInternetEnvironment(raw); ok || got != "" {
			t.Fatalf("NormalizeCodeBuddyInternetEnvironment(%q) = %q, %v; want rejection", raw, got, ok)
		}
	}
}
