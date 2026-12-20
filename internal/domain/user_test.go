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

func TestNormalizeClaudeCodeBaseURL(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		want    string
		wantErr bool
	}{
		// Empty keeps the official Anthropic endpoint.
		{raw: "", want: ""},
		{raw: "  ", want: ""},
		// DeepSeek's OpenAI-compatible paths move to its Anthropic endpoint.
		{raw: "https://api.deepseek.com", want: "https://api.deepseek.com/anthropic"},
		{raw: "https://api.deepseek.com/", want: "https://api.deepseek.com/anthropic"},
		{raw: "https://api.deepseek.com/v1", want: "https://api.deepseek.com/anthropic"},
		{raw: "https://api.deepseek.com/v1/", want: "https://api.deepseek.com/anthropic"},
		{raw: "https://api.deepseek.com/v1/chat/completions", want: "https://api.deepseek.com/anthropic"},
		// An already-Anthropic DeepSeek URL is left untouched.
		{raw: "https://api.deepseek.com/anthropic", want: "https://api.deepseek.com/anthropic"},
		{raw: "https://api.deepseek.com/anthropic/v1", want: "https://api.deepseek.com/anthropic/v1"},
		// Host matching is case-insensitive and keeps custom paths.
		{raw: "https://API.DEEPSEEK.COM/v1", want: "https://API.DEEPSEEK.COM/anthropic"},
		// Other hosts are assumed to be Anthropic-compatible passthroughs.
		{raw: "https://api.anthropic.com", want: "https://api.anthropic.com"},
		{raw: "https://gateway.example.com/v1", want: "https://gateway.example.com/v1"},
		{raw: "http://localhost:8787", want: "http://localhost:8787"},
		// Malformed values are rejected.
		{raw: "ftp://api.deepseek.com/v1", wantErr: true},
		{raw: "https://user:pass@api.deepseek.com/v1", wantErr: true},
		{raw: "https://api.deepseek.com/v1?x=1", wantErr: true},
		{raw: "not a url", wantErr: true},
	} {
		got, err := NormalizeClaudeCodeBaseURL(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("NormalizeClaudeCodeBaseURL(%q) = %q, nil; want error", tc.raw, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("NormalizeClaudeCodeBaseURL(%q) = %q, %v; want %q", tc.raw, got, err, tc.want)
		}
	}
}
