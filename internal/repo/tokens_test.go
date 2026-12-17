package repo

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestAPITokenSealAndRevealLifecycle(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	now := time.Now().UTC()
	plain := "afp_secret_value_for_mcp"
	sealed, err := s.SealAPIToken(7, "tok-1", plain)
	if err != nil {
		t.Fatal(err)
	}
	if sealed == "" || sealed == plain {
		t.Fatalf("expected sealed token, got %q", sealed)
	}
	if err := s.PutAPIToken(domain.APIToken{
		ID: "tok-1", UserID: 7, Name: "CLI", Prefix: "afp_secret_", TokenHash: "hash-1",
		SealedToken: sealed, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	got, err := s.RevealAPIToken("tok-1", 7, now)
	if err != nil || got != plain {
		t.Fatalf("RevealAPIToken = %q, err=%v; want %q", got, err, plain)
	}
	if _, err := s.RevealAPIToken("tok-1", 8, now); !errors.Is(err, ErrAPITokenNotFound) {
		t.Fatalf("foreign user RevealAPIToken err=%v want ErrAPITokenNotFound", err)
	}
	if list := s.APITokens(7); len(list) != 1 || !list[0].Retrievable || list[0].SealedToken == plain {
		t.Fatalf("APITokens = %+v", list)
	}

	// Revoking wipes sealed_token and refuses further reveals.
	if !s.RevokeAPIToken("tok-1", 7, now) {
		t.Fatal("RevokeAPIToken returned false")
	}
	if _, err := s.RevealAPIToken("tok-1", 7, now); !errors.Is(err, ErrAPITokenNotFound) {
		t.Fatalf("revoked RevealAPIToken err=%v want ErrAPITokenNotFound", err)
	}
	var row apiTokenRow
	if err := s.DB.Where("id = ?", "tok-1").Take(&row).Error; err != nil || row.SealedToken != "" {
		t.Fatalf("revoked row = %+v, err=%v", row, err)
	}
}

func TestAPITokenFallbackSecretWhenKeyringNil(t *testing.T) {
	t.Setenv("AGENTFLOW_SESSION_SECRET", "session-fallback-test-secret")
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	s.SetCredentialKeyring(nil)

	now := time.Now().UTC()
	plain := "afp_session_fallback_token"
	sealed, err := s.SealAPIToken(11, "tok-s1", plain)
	if err != nil {
		t.Fatal(err)
	}
	if sealed == "" || sealed == plain {
		t.Fatalf("expected fallback sealed token, got %q", sealed)
	}
	if err := s.PutAPIToken(domain.APIToken{
		ID: "tok-s1", UserID: 11, Name: "Fallback", Prefix: "afp_session", TokenHash: "hash-s1",
		SealedToken: sealed, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.RevealAPIToken("tok-s1", 11, now)
	if err != nil || got != plain {
		t.Fatalf("RevealAPIToken fallback = %q, err=%v; want %q", got, err, plain)
	}
}
