package domain

import (
	"errors"
	"testing"
)

func TestNormalizeAntigravityGeminiBaseURL(t *testing.T) {
	for raw, want := range map[string]string{
		"":                                  "",
		" https://example.test/v1beta/ ":    "https://example.test",
		"https://example.test/proxy/v1beta": "https://example.test/proxy",
		"https://example.test/proxy/":       "https://example.test/proxy",
		"https://example.test/team%2Fproject/v1beta/": "https://example.test/team%2Fproject",
		"http://localhost:8080":                       "http://localhost:8080",
	} {
		got, err := NormalizeAntigravityGeminiBaseURL(raw)
		if err != nil || got != want {
			t.Errorf("NormalizeAntigravityGeminiBaseURL(%q) = %q, %v; want %q", raw, got, err, want)
		}
		// Saved credentials are normalized again by both discovery and the CLI.
		if again, err := NormalizeAntigravityGeminiBaseURL(got); err != nil || again != want {
			t.Errorf("normalizing %q again = %q, %v; want %q", got, again, err, want)
		}
	}
	for _, raw := range []string{
		"https://example.test/v1beta/interactions",
		"https://example.test/v1beta/models/model",
		"https://example.test/proxy/v1beta/v1beta",
		"https://example.test?key=fixture",
		"https://example.test?",
		"https://example.test#",
		"https://user:fixture@example.test",
		"file:///tmp/models",
	} {
		if got, err := NormalizeAntigravityGeminiBaseURL(raw); !errors.Is(err, ErrInvalidAntigravityGeminiBaseURL) || got != "" {
			t.Errorf("NormalizeAntigravityGeminiBaseURL(%q) = %q, %v; want empty result and invalid base URL error", raw, got, err)
		}
	}
}
