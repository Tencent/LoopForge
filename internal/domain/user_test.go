package domain

import "testing"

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
	} {
		if got, ok := NormalizeCodeBuddyInternetEnvironment(raw); !ok || got != want {
			t.Fatalf("NormalizeCodeBuddyInternetEnvironment(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	// The CLI would silently use the international edition for these.
	for _, raw := range []string{"intranet", "selfhosted", "cloudhosted", "国内", "io a"} {
		if got, ok := NormalizeCodeBuddyInternetEnvironment(raw); ok || got != "" {
			t.Fatalf("NormalizeCodeBuddyInternetEnvironment(%q) = %q, %v; want rejection", raw, got, ok)
		}
	}
}

func TestClaudeCodeCredentialLegacyAndExplicitModes(t *testing.T) {
	for _, tc := range []struct {
		name, stored, url, secret, mode string
	}{
		{"legacy official", "fixture-secret", "", "fixture-secret", ClaudeCodeAuthAPIKey},
		{"literal ApiKey without marker separator", "ApiKey", "", "ApiKey", ClaudeCodeAuthAPIKey},
		{"legacy custom", "fixture-secret", "https://gateway.example/v1", "fixture-secret", ClaudeCodeAuthBearer},
		{"explicit bearer official", "Bearer fixture-secret", "", "fixture-secret", ClaudeCodeAuthBearer},
		{"explicit api key custom", "ApiKey fixture-secret", "https://gateway.example/v1", "fixture-secret", ClaudeCodeAuthAPIKey},
		{"mixed-case bearer", " bEaReR  fixture-secret ", "https://gateway.example", "fixture-secret", ClaudeCodeAuthBearer},
		{"invalid bearer", "Bearer two values", "https://gateway.example", "", ClaudeCodeAuthBearer},
		{"invalid api marker", "ApiKey two values", "https://gateway.example", "", ClaudeCodeAuthAPIKey},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secret, mode := ResolveClaudeCodeCredential(tc.stored, tc.url)
			if secret != tc.secret || mode != tc.mode {
				t.Fatalf("resolved secret/mode = %q/%q; want %q/%q", secret, mode, tc.secret, tc.mode)
			}
			public := PublicUser(User{ClaudeCodeAPIKey: tc.stored, ClaudeCodeBaseURL: tc.url})
			if public.ClaudeCodeAPIKey != "" || public.ClaudeCodeAuthMode != tc.mode {
				t.Fatalf("public response leaked or changed credential mode: %+v", public)
			}
		})
	}
}

func TestNormalizeClaudeCodeCredentialPreservesLegacyAndMarksExplicitCustomAPIKey(t *testing.T) {
	for _, tc := range []struct {
		name, raw, mode, url, want string
	}{
		{"legacy remains raw", "fixture-secret", "", "https://gateway.example", "fixture-secret"},
		{"explicit custom api", "Bearer fixture-secret", ClaudeCodeAuthAPIKey, "https://gateway.example/v1", "ApiKey fixture-secret"},
		{"official api", "Bearer fixture-secret", ClaudeCodeAuthAPIKey, "https://api.anthropic.com", "fixture-secret"},
		{"explicit bearer", "ApiKey fixture-secret", ClaudeCodeAuthBearer, "https://gateway.example", "Bearer fixture-secret"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeClaudeCodeCredential(tc.raw, tc.mode, tc.url)
			if err != nil || got != tc.want {
				t.Fatalf("normalized = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
	for _, tc := range []struct{ raw, mode, url string }{
		{"ApiKey ", "", "https://gateway.example"},
		{"ApiKey two values", "", "https://gateway.example"},
		{"two values", ClaudeCodeAuthAPIKey, "https://gateway.example"},
		{"Bearer two values", ClaudeCodeAuthBearer, "https://gateway.example"},
		{"fixture-secret", "basic", "https://gateway.example"},
	} {
		if result, err := NormalizeClaudeCodeCredential(tc.raw, tc.mode, tc.url); err == nil || result != "" {
			t.Fatalf("unsafe credential accepted: %q, mode %q", tc.raw, tc.mode)
		}
	}
}
