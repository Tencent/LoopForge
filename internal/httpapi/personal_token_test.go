package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestPersonalTokenAuthenticatesRESTAndMCPAndCanBeRevoked(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "personal-token-test-secret")

	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutUser(domain.User{LoginName: "alice", ChineseName: "Alice"}); err != nil {
		t.Fatal(err)
	}
	stored, ok := s.UserByLoginName("alice")
	if !ok || stored.ID <= 0 {
		t.Fatalf("stored user = %+v, ok=%v", stored, ok)
	}

	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	signed, err := auth.NewClientFromEnv().SignUser(&auth.User{
		ID: stored.ID, LoginName: stored.LoginName, ChineseName: stored.ChineseName,
		IsGuest: false, AuthTime: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	session := &http.Cookie{Name: authCookieName, Value: signed}

	unauthenticated := httptest.NewRequest(http.MethodGet, "/api/capabilities", nil)
	unauthenticatedRec := httptest.NewRecorder()
	h.ServeHTTP(unauthenticatedRec, unauthenticated)
	if unauthenticatedRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated capabilities status=%d body=%s", unauthenticatedRec.Code, unauthenticatedRec.Body.String())
	}

	create := httptest.NewRequest(http.MethodPost, "/api/auth/tokens",
		strings.NewReader(`{"name":"Alice Cursor","expiresInDays":30}`))
	create.Header.Set("Content-Type", "application/json")
	create.AddCookie(session)
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, create)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Token    string          `json:"token"`
		Metadata domain.APIToken `json:"metadata"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.Token, "afp_") || created.Metadata.ID == "" || created.Metadata.UserID != stored.ID {
		t.Fatalf("created token = %+v", created)
	}
	current := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/auth/current", nil)
		req.Header.Set("Authorization", "Bearer "+created.Token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	me := current()
	var identity struct{ User auth.User }
	if me.Code != http.StatusOK || json.Unmarshal(me.Body.Bytes(), &identity) != nil ||
		identity.User.IsGuest || identity.User.ID != stored.ID || identity.User.LoginName != stored.LoginName || me.Header().Get("Set-Cookie") != "" {
		t.Fatalf("unexpected bearer identity: status=%d user=%+v", me.Code, identity.User)
	}
	if strings.Contains(createRec.Body.String(), "tokenHash") {
		t.Fatal("token hash must never be serialized")
	}

	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/capabilities", ""},
		{http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+created.Token)
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s with bearer status=%d body=%s", tc.path, rec.Code, rec.Body.String())
		}
	}

	list := httptest.NewRequest(http.MethodGet, "/api/auth/tokens", nil)
	list.AddCookie(session)
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, list)
	if listRec.Code != http.StatusOK || strings.Contains(listRec.Body.String(), created.Token) || !strings.Contains(listRec.Body.String(), created.Metadata.Prefix) {
		t.Fatalf("list status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var listed []domain.APIToken
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil || len(listed) != 1 || !listed[0].Retrievable {
		t.Fatalf("listed tokens = %+v, err=%v", listed, err)
	}

	// Owner interactive session can explicitly reveal the active token, while
	// Bearer tokens and other users cannot.
	reveal := httptest.NewRequest(http.MethodPost, "/api/auth/tokens/"+created.Metadata.ID+"/reveal", nil)
	reveal.AddCookie(session)
	revealRec := httptest.NewRecorder()
	h.ServeHTTP(revealRec, reveal)
	if revealRec.Code != http.StatusOK {
		t.Fatalf("reveal status=%d body=%s", revealRec.Code, revealRec.Body.String())
	}
	var revealed struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(revealRec.Body.Bytes(), &revealed); err != nil || revealed.Token != created.Token {
		t.Fatalf("revealed = %+v, want %q, err=%v", revealed, created.Token, err)
	}

	if err := s.PutUser(domain.User{LoginName: "bob", ChineseName: "Bob"}); err != nil {
		t.Fatal(err)
	}
	bob, _ := s.UserByLoginName("bob")
	bobSigned, err := auth.NewClientFromEnv().SignUser(&auth.User{
		ID: bob.ID, LoginName: bob.LoginName, ChineseName: bob.ChineseName,
		IsGuest: false, AuthTime: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	bobReveal := httptest.NewRequest(http.MethodPost, "/api/auth/tokens/"+created.Metadata.ID+"/reveal", nil)
	bobReveal.AddCookie(&http.Cookie{Name: authCookieName, Value: bobSigned})
	bobRevealRec := httptest.NewRecorder()
	h.ServeHTTP(bobRevealRec, bobReveal)
	if bobRevealRec.Code != http.StatusNotFound {
		t.Fatalf("foreign user reveal status=%d body=%s", bobRevealRec.Code, bobRevealRec.Body.String())
	}

	// Legacy hash-only tokens report retrievable=false and return 409 on reveal.
	if err := s.PutAPIToken(domain.APIToken{
		ID: "tok-legacy", UserID: stored.ID, Name: "Legacy", Prefix: "afp_legacy",
		TokenHash: "legacy-hash-only", CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	legacyReveal := httptest.NewRequest(http.MethodPost, "/api/auth/tokens/tok-legacy/reveal", nil)
	legacyReveal.AddCookie(session)
	legacyRevealRec := httptest.NewRecorder()
	h.ServeHTTP(legacyRevealRec, legacyReveal)
	if legacyRevealRec.Code != http.StatusConflict {
		t.Fatalf("legacy reveal status=%d body=%s", legacyRevealRec.Code, legacyRevealRec.Body.String())
	}

	// A valid API token is a full API credential but must not manage tokens:
	// otherwise a leaked token can mint a replacement that survives revocation.
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/auth/tokens", ""},
		{http.MethodPost, "/api/auth/tokens", `{"name":"minted by token"}`},
		{http.MethodPost, "/api/auth/tokens/" + created.Metadata.ID + "/reveal", ""},
		{http.MethodDelete, "/api/auth/tokens/" + created.Metadata.ID, ""},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+created.Token)
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s with bearer status=%d body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	if got := len(s.APITokens(stored.ID)); got != 2 {
		t.Fatalf("bearer caller changed tokens: have %d, want 2", got)
	}

	revoke := httptest.NewRequest(http.MethodDelete, "/api/auth/tokens/"+created.Metadata.ID, nil)
	revoke.AddCookie(session)
	revokeRec := httptest.NewRecorder()
	h.ServeHTTP(revokeRec, revoke)
	if revokeRec.Code != http.StatusOK {
		t.Fatalf("revoke status=%d body=%s", revokeRec.Code, revokeRec.Body.String())
	}
	if denied := current(); denied.Code != http.StatusUnauthorized || denied.Header().Get("Set-Cookie") != "" {
		t.Fatalf("identity after revocation: status=%d", denied.Code)
	}
	revokedReveal := httptest.NewRequest(http.MethodPost, "/api/auth/tokens/"+created.Metadata.ID+"/reveal", nil)
	revokedReveal.AddCookie(session)
	revokedRevealRec := httptest.NewRecorder()
	h.ServeHTTP(revokedRevealRec, revokedReveal)
	if revokedRevealRec.Code != http.StatusNotFound {
		t.Fatalf("revoked token reveal status=%d body=%s", revokedRevealRec.Code, revokedRevealRec.Body.String())
	}

	revokedReq := httptest.NewRequest(http.MethodGet, "/api/capabilities", nil)
	revokedReq.Header.Set("Authorization", "Bearer "+created.Token)
	revokedRec := httptest.NewRecorder()
	h.ServeHTTP(revokedRec, revokedReq)
	if revokedRec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token status=%d body=%s", revokedRec.Code, revokedRec.Body.String())
	}
}

// An owner with no tokens must get [] rather than null: the Studio token tab
// treats a non-array payload as "still loading".
func TestPersonalTokenListIsEmptyArrayWhenOwnerHasNoTokens(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "empty-token-list-secret")

	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutUser(domain.User{LoginName: "bob", ChineseName: "Bob"}); err != nil {
		t.Fatal(err)
	}
	stored, ok := s.UserByLoginName("bob")
	if !ok {
		t.Fatal("user not stored")
	}
	if s.APITokens(stored.ID) == nil {
		t.Fatal("store returned nil token slice")
	}

	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	signed, err := auth.NewClientFromEnv().SignUser(&auth.User{
		ID: stored.ID, LoginName: stored.LoginName, ChineseName: stored.ChineseName,
		IsGuest: false, AuthTime: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/auth/tokens", nil)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: signed})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Fatalf("body = %s, want []", got)
	}
}

func TestPersonalTokenManagementRequiresInteractiveLogin(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	req := httptest.NewRequest(http.MethodPost, "/api/auth/tokens", strings.NewReader(`{"name":"bad"}`))
	req.Header.Set("Authorization", "Bearer afp_not-a-session")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
