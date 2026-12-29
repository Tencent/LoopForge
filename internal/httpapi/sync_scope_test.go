package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestSyncReadsHideOtherProjectErrorsFromRestrictedUsers(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := New(s, engine.New(s, runtime.NewManager(t.TempDir())), tracker.NewService(), "", "")
	session := func(login string) *http.Cookie {
		r := httptest.NewRequest("POST", "http://localhost/api/auth/register", bytes.NewBufferString(`{"login":"`+login+`","password":"secret1"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost")
		r.RemoteAddr = "192.0.2.10:1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || len(w.Result().Cookies()) != 1 {
			t.Fatalf("register %s: %d %s", login, w.Code, w.Body.String())
		}
		return w.Result().Cookies()[0]
	}
	request := func(cookie *http.Cookie, method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost"+path, nil)
		r.Header.Set("Origin", "http://localhost")
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	admin := session("admin")
	member := session("member")
	other := session("other")
	ownerUser, _ := s.UserByLoginName("owner")
	memberUser, _ := s.UserByLoginName("member")
	otherUser, _ := s.UserByLoginName("other")
	if err := s.PutProject(domain.Project{ID: "p1", Name: "P1", OwnerID: ownerUser.ID, Members: []domain.ProjectMember{{UserID: memberUser.ID, Role: "member"}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutProject(domain.Project{ID: "p2", Name: "P2", OwnerID: otherUser.ID}); err != nil {
		t.Fatal(err)
	}
	const secret = "项目 p2：TAPD 认证失败 p2-secret"
	if err := s.PutSyncConfig(domain.SyncConfig{LastSyncStatus: "failed", LastSyncError: secret}); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/api/sync/config", "/api/sync/status", "/api/sync/status?projectId=p1"} {
		w := request(member, http.MethodGet, path)
		if w.Code != http.StatusOK {
			t.Fatalf("member GET %s: %d %s", path, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "p2-secret") {
			t.Fatalf("member GET %s leaked another project's diagnostic: %s", path, w.Body.String())
		}
	}
	w := request(member, http.MethodGet, "/api/bootstrap")
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "p2-secret") {
		t.Fatalf("bootstrap leaked another project's diagnostic: %d %s", w.Code, w.Body.String())
	}
	if w := request(other, http.MethodGet, "/api/sync/status?projectId=p1"); w.Code != http.StatusForbidden {
		t.Fatalf("non-member project status: want 403, got %d", w.Code)
	}

	var adminConfig domain.SyncConfig
	w = request(admin, http.MethodGet, "/api/sync/config")
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &adminConfig) != nil || adminConfig.LastSyncError != secret {
		t.Fatalf("platform admin config = %d %s", w.Code, w.Body.String())
	}
}

func TestSummarizeSyncLogsAggregatesLatestProjectRound(t *testing.T) {
	now := time.Now().UTC()
	logs := []domain.SyncLog{
		{Status: "success", BatchID: "round-2", StartedAt: now, FinishedAt: now.Add(time.Second)},
		{Status: "failed", BatchID: "round-2", Message: "项目 p1：工蜂认证失败", StartedAt: now.Add(-time.Second), FinishedAt: now},
		{Status: "failed", BatchID: "round-1", Message: "旧一轮失败", StartedAt: now.Add(-time.Hour), FinishedAt: now.Add(-time.Hour)},
	}
	at, status, message := summarizeSyncLogs(logs)
	if !at.Equal(now.Add(time.Second)) || status != "failed" || message != "项目 p1：工蜂认证失败" {
		t.Fatalf("summary = %v %q %q", at, status, message)
	}
	nextRound := []domain.SyncLog{
		{Status: "success", BatchID: "round-3", StartedAt: now.Add(time.Minute), FinishedAt: now.Add(time.Minute + time.Second)},
		{Status: "failed", BatchID: "round-2", Message: "项目 p1：工蜂认证失败", StartedAt: now.Add(time.Second), FinishedAt: now.Add(time.Second)},
	}
	if at, status, message := summarizeSyncLogs(nextRound); !at.Equal(now.Add(time.Minute+time.Second)) || status != "success" || message != "" {
		t.Fatalf("stale failure leaked into next round: %v %q %q", at, status, message)
	}
	legacy := []domain.SyncLog{
		{Status: "success", StartedAt: now.Add(time.Minute)},
		{Status: "failed", Message: "旧格式失败", StartedAt: now},
	}
	if _, status, message := summarizeSyncLogs(legacy); status != "success" || message != "" {
		t.Fatalf("legacy summary = %q %q", status, message)
	}
	if at, status, message := summarizeSyncLogs(nil); !at.IsZero() || status != "" || message != "" {
		t.Fatalf("empty summary = %v %q %q", at, status, message)
	}
}
