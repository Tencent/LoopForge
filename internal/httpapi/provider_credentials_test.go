package httpapi

import (
	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestProviderCredentialAPIAuthorizationAndURLs(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.PutUser(domain.User{LoginName: "provider-alice"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutUser(domain.User{LoginName: "provider-bob"}); err != nil {
		t.Fatal(err)
	}
	alice, _ := st.UserByLoginName("provider-alice")
	authClient := auth.NewClient(auth.Config{SessionSecret: "provider-test-secret"})
	s := &Server{deps: &deps{repo: st, authClient: authClient}}
	s.users = &usersHandlers{deps: s.deps}
	g := gin.New()
	g.PUT("/api/users/:id/credentials", s.users.user)
	for _, tc := range []struct {
		name, login, body string
		code              int
		wantClaude        string
	}{
		{"guest", "", "{\"codexApiKey\":\"secret\"}", 403, ""},
		{"other", "provider-bob", "{\"claudeCodeApiKey\":\"secret\"}", 403, ""},
		{"invalid", "provider-alice", "{\"codexApiKey\":\"secret\",\"codexBaseUrl\":\"file:///tmp/x\"}", 400, ""},
		{"url-secret", "provider-alice", "{\"claudeCodeBaseUrl\":\"https://user:secret@example.com\"}", 400, ""},
		{"query", "provider-alice", "{\"codexBaseUrl\":\"https://example.com?key=secret\"}", 400, ""},
		{"auth-mode-without-credential", "provider-alice", `{"claudeCodeAuthMode":"bearer"}`, 400, ""},
		{"valid", "provider-alice", "{\"codexApiKey\":\"codex-test-secret\",\"codexBaseUrl\":\"http://localhost:9999/v1\",\"claudeCodeApiKey\":\"claude-test-secret\",\"claudeCodeBaseUrl\":\"https://example.com/anthropic\"}", 200, "claude-test-secret"},
		{"bearer-incomplete", "provider-alice", `{"claudeCodeApiKey":"Bearer "}`, 400, ""},
		{"api-key-marker-incomplete", "provider-alice", `{"claudeCodeApiKey":"ApiKey "}`, 400, ""},
		{"api-key-marker-space", "provider-alice", `{"claudeCodeApiKey":"ApiKey two values"}`, 400, ""},
		{"bearer-internal-space", "provider-alice", `{"claudeCodeApiKey":"Bearer two values"}`, 400, ""},
		{"bearer", "provider-alice", `{"claudeCodeApiKey":"Bearer fixture-test-secret"}`, 200, "Bearer fixture-test-secret"},
		{"select-bearer", "provider-alice", `{"claudeCodeAuthMode":"bearer","claudeCodeApiKey":"explicit-test-secret"}`, 200, "Bearer explicit-test-secret"},
		{"invalid-mode", "provider-alice", `{"claudeCodeAuthMode":"basic","claudeCodeApiKey":"invalid-test-secret"}`, 400, ""},
		{"invalid-token", "provider-alice", `{"claudeCodeAuthMode":"bearer","claudeCodeApiKey":"two values"}`, 400, ""},
		{"invalid-custom-api-key", "provider-alice", `{"claudeCodeAuthMode":"api-key","claudeCodeApiKey":"two values"}`, 400, ""},
		{"switch-to-api-key", "provider-alice", `{"claudeCodeAuthMode":"api-key"}`, 200, "ApiKey explicit-test-secret"},
		{"switch-to-bearer", "provider-alice", `{"claudeCodeAuthMode":"bearer","claudeCodeApiKey":""}`, 200, "Bearer explicit-test-secret"},
		{"keep-on-url-change", "provider-alice", `{"claudeCodeBaseUrl":"https://gateway.example"}`, 200, "Bearer explicit-test-secret"},
		{"clear", "provider-alice", `{"claudeCodeApiKeyClear":true}`, 200, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/users/%d/credentials", alice.ID), strings.NewReader(tc.body))
			if tc.login != "" {
				identity, ok := st.UserByLoginName(tc.login)
				if !ok {
					t.Fatalf("missing test identity %s", tc.login)
				}
				token, err := authClient.SignUser(&auth.User{ID: identity.ID, LoginName: identity.LoginName, AuthTime: time.Now().UTC()})
				if err != nil {
					t.Fatal(err)
				}
				req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
			}
			rec := httptest.NewRecorder()
			g.ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "test-secret") {
				t.Fatal("API leaked key")
			}
			if tc.code == 200 {
				var public domain.User
				if err := json.Unmarshal(rec.Body.Bytes(), &public); err != nil {
					t.Fatal(err)
				}
				if !public.CodexAPIKeyConfigured || public.ClaudeCodeAPIKeyConfigured != (tc.wantClaude != "") {
					t.Fatal("configured state missing")
				}
				wantMode := ""
				if tc.wantClaude != "" {
					// Every saved URL in this fixture is a custom gateway:
					// legacy raw credentials still mean Bearer, whereas an
					// explicit ApiKey marker must override that default.
					wantMode = domain.ClaudeCodeAuthBearer
					if strings.HasPrefix(tc.wantClaude, "ApiKey ") {
						wantMode = domain.ClaudeCodeAuthAPIKey
					}
				}
				if public.ClaudeCodeAuthMode != wantMode {
					t.Fatalf("public auth mode = %q, want %q", public.ClaudeCodeAuthMode, wantMode)
				}
				stored, _ := st.User(alice.ID)
				if stored.CodexAPIKey != "codex-test-secret" || stored.ClaudeCodeAPIKey != tc.wantClaude {
					t.Fatal("provider credentials were not saved")
				}
			}
		})
	}
}
