package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/runtime"
)

func TestAnalyticsPersonalScopeIncludesOwnProjectlessChatsWithoutLeakingOthers(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	// Fork: OpenTest seeds a user, so the first registered account becomes
	// the administrator only on an empty user table.
	s := openEmptyUserStore(t)
	h := New(s, engine.New(s, runtime.NewManager(t.TempDir())), nil, "", "")
	register := func(login string) (*http.Cookie, domain.User) {
		r := httptest.NewRequest(http.MethodPost, "http://localhost/api/auth/register", bytes.NewBufferString(`{"login":"`+login+`","password":"secret1"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost")
		r.RemoteAddr = "192.0.2.10:1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK || len(w.Result().Cookies()) != 1 {
			t.Fatalf("register %s: %d %s", login, w.Code, w.Body.String())
		}
		u, ok := s.UserByLoginName(login)
		if !ok {
			t.Fatalf("registered user %s not found", login)
		}
		return w.Result().Cookies()[0], u
	}
	getAnalytics := func(cookie *http.Cookie, query string) domain.AnalyticsSnapshot {
		r := httptest.NewRequest(http.MethodGet, "http://localhost/api/analytics"+query, nil)
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("GET /api/analytics%s = %d %s", query, w.Code, w.Body.String())
		}
		var snap domain.AnalyticsSnapshot
		if err := json.Unmarshal(w.Body.Bytes(), &snap); err != nil {
			t.Fatal(err)
		}
		return snap
	}

	adminCookie, _ := register("admin")
	aliceCookie, alice := register("alice")
	bobCookie, bob := register("bob")

	at := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	if err := s.PutProject(domain.Project{
		ID: "p-shared", Name: "Shared Project", OwnerID: alice.ID,
		Members: []domain.ProjectMember{{UserID: bob.ID, Role: "member"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutProject(domain.Project{ID: "p-bob-only", Name: "Bob Only", OwnerID: bob.ID}); err != nil {
		t.Fatal(err)
	}

	sessions := []domain.AssistantSession{
		{
			ID: "chat-alice-shared", UserID: alice.ID, ProjectID: "p-shared", CreatedAt: at,
			Messages: []domain.AssistantMessage{
				{Role: "user", AuthorID: alice.ID, CreatedAt: at},
				{Role: "assistant", CreatedAt: at.Add(time.Minute), Usage: &domain.TokenUsage{TotalTokens: 120}},
			},
		},
		{
			ID: "chat-alice-personal", UserID: alice.ID, ProjectID: "", CreatedAt: at.Add(time.Hour),
			Messages: []domain.AssistantMessage{
				{Role: "user", AuthorID: alice.ID, CreatedAt: at.Add(time.Hour)},
				{Role: "assistant", CreatedAt: at.Add(time.Hour + time.Minute), Usage: &domain.TokenUsage{TotalTokens: 330}},
			},
		},
		{
			ID: "chat-bob-shared", UserID: bob.ID, ProjectID: "p-shared", CreatedAt: at.Add(2 * time.Hour),
			Messages: []domain.AssistantMessage{
				{Role: "user", AuthorID: bob.ID, CreatedAt: at.Add(2 * time.Hour)},
				{Role: "assistant", CreatedAt: at.Add(2*time.Hour + time.Minute), Usage: &domain.TokenUsage{TotalTokens: 500}},
			},
		},
		{
			ID: "chat-bob-personal", UserID: bob.ID, ProjectID: "", CreatedAt: at.Add(3 * time.Hour),
			Messages: []domain.AssistantMessage{
				{Role: "user", AuthorID: bob.ID, CreatedAt: at.Add(3 * time.Hour)},
				{Role: "assistant", CreatedAt: at.Add(3*time.Hour + time.Minute), Usage: &domain.TokenUsage{TotalTokens: 777}},
			},
		},
	}
	for _, sess := range sessions {
		if err := s.PutAssistantSession(sess.UserID, sess); err != nil {
			t.Fatal(err)
		}
	}
	runs := []domain.Run{
		{
			ID: "ws-alice-personal", Kind: domain.RunKindWorkspace, Status: "succeeded", CreatedAt: at.Add(time.Hour), UpdatedAt: at.Add(time.Hour + time.Minute),
			ExecutionContext: domain.TelemetryContext{ProjectID: "", ResponsibleUserID: alice.ID},
			Usage:            domain.TokenUsage{TotalTokens: 450, CostUSD: 1, CostStatus: "reported"},
		},
		{
			ID: "ws-bob-personal", Kind: domain.RunKindWorkspace, Status: "succeeded", CreatedAt: at.Add(3 * time.Hour), UpdatedAt: at.Add(3*time.Hour + time.Minute),
			ExecutionContext: domain.TelemetryContext{ProjectID: "", ResponsibleUserID: bob.ID},
			Usage:            domain.TokenUsage{TotalTokens: 999, CostUSD: 2, CostStatus: "reported"},
		},
	}
	for _, run := range runs {
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Alice personal scope (no projectId, userId=alice): sees p-shared + her own project-less personal chat & workspace.
	aliceOwn := getAnalytics(aliceCookie, fmt.Sprintf("?scope=overview&dashboard=1&userId=%d", alice.ID))
	if aliceOwn.Activity.Sessions != 2 || aliceOwn.Activity.SessionUsage.Tokens != 450 {
		t.Fatalf("alice own personal activity = %+v, want 2 sessions / 450 tokens", aliceOwn.Activity)
	}
	if aliceOwn.Summary.ConversationWorkspaces != 1 || aliceOwn.Summary.TotalTokens != 450 {
		t.Fatalf("alice own personal summary = %+v, want 1 workspace / 450 tokens", aliceOwn.Summary)
	}

	// 2. Project scope for p-shared: sees both alice and bob in p-shared, excludes all project-less personal chats.
	projSnap := getAnalytics(aliceCookie, "?projectId=p-shared&scope=overview&dashboard=1")
	if projSnap.Activity.Sessions != 2 || projSnap.Activity.SessionUsage.Tokens != 620 || projSnap.Summary.ConversationWorkspaces != 0 {
		t.Fatalf("p-shared project analytics = activity:%+v summary:%+v", projSnap.Activity, projSnap.Summary)
	}

	// 3. Alice or Admin querying Bob's personal analytics must NOT see Bob's private project-less chat/workspace.
	for name, cookie := range map[string]*http.Cookie{"alice": aliceCookie, "admin": adminCookie} {
		bobByOther := getAnalytics(cookie, fmt.Sprintf("?scope=overview&dashboard=1&userId=%d", bob.ID))
		if bobByOther.Activity.Sessions != 1 || bobByOther.Activity.SessionUsage.Tokens != 500 || bobByOther.Summary.ConversationWorkspaces != 0 {
			t.Fatalf("%s viewing bob leaked private personal chat/workspace: activity=%+v summary=%+v", name, bobByOther.Activity, bobByOther.Summary)
		}
	}

	// 4. Bob querying his own personal analytics DOES see his own project-less chat/workspace.
	bobOwn := getAnalytics(bobCookie, fmt.Sprintf("?scope=overview&dashboard=1&userId=%d", bob.ID))
	if bobOwn.Activity.Sessions != 2 || bobOwn.Activity.SessionUsage.Tokens != 1277 || bobOwn.Summary.ConversationWorkspaces != 1 || bobOwn.Summary.TotalTokens != 999 {
		t.Fatalf("bob own personal analytics = activity:%+v summary:%+v", bobOwn.Activity, bobOwn.Summary)
	}
}
