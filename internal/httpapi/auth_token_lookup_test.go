package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// A failed API token lookup is an outage, not a bad credential: protected
// routes answer 503 without a Bearer challenge, while valid, unknown and
// revoked tokens keep their 2xx / 401 behaviour.
func TestUserAccessAuthAnswers503WhenTokenLookupFails(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutUser(domain.User{LoginName: "alice", ChineseName: "Alice"}); err != nil {
		t.Fatal(err)
	}
	alice, ok := s.UserByLoginName("alice")
	if !ok {
		t.Fatal("user not stored")
	}
	hash := func(raw string) string {
		sum := sha256.Sum256([]byte(raw))
		return hex.EncodeToString(sum[:])
	}
	now := time.Now().UTC()
	for _, token := range []domain.APIToken{
		{ID: "active", UserID: alice.ID, TokenHash: hash("active-token")},
		{ID: "revoked", UserID: alice.ID, TokenHash: hash("revoked-token"), RevokedAt: &now},
	} {
		if err := s.PutAPIToken(token); err != nil {
			t.Fatal(err)
		}
	}

	lookupErr := errors.New("connection refused")
	failLookup := false
	if err := s.DB.Callback().Query().Before("gorm:query").Register("test:fail_api_token_lookup", func(tx *gorm.DB) {
		if failLookup && tx.Statement.Table == "api_tokens" {
			tx.AddError(lookupErr)
		}
	}); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })

	router := gin.New()
	router.Use((&tokenHandlers{deps: &deps{repo: s}}).userAccessAuth())
	router.GET("/api/runs/:id", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	for _, tc := range []struct {
		name   string
		token  string
		fail   bool
		status int
	}{
		{"valid token", "active-token", false, http.StatusNoContent},
		{"unknown token", "unknown-token", false, http.StatusUnauthorized},
		{"revoked token", "revoked-token", false, http.StatusUnauthorized},
		{"lookup failure", "active-token", true, http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			failLookup = tc.fail
			logs.Reset()
			req := httptest.NewRequest(http.MethodGet, "/api/runs/run-1", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status=%d body=%s, want %d", rec.Code, rec.Body.String(), tc.status)
			}
			if !tc.fail {
				return
			}
			if rec.Header().Get("WWW-Authenticate") != "" {
				t.Error("503 must not carry a Bearer challenge")
			}
			if line := logs.String(); !strings.Contains(line, lookupErr.Error()) || strings.Contains(line, tc.token) || strings.Contains(line, hash(tc.token)) {
				t.Errorf("log should name the lookup error without the token: %q", line)
			}
		})
	}
}
