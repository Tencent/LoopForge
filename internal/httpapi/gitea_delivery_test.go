package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/gitegress"
	"agentflow/internal/runtime"
)

// Gitea PRs the speaker opened from a conversation workspace become the
// requirement's delivery. Gitea lists by update time, so an older PR ahead of
// a new one does not end the scan, and links use the queried host.
func TestTurnEndRegistersGiteaPullRequests(t *testing.T) {
	gateway, s, st := conversationIssueFixture(t)
	en := engine.New(st, runtime.NewManager(t.TempDir()))
	gateway.deps.engine = en
	if err := st.DB.Table("runs").Where("id = ?", "ws-1").Update("created_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(en.RunWorkspace("ws-1"), "app")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"commit", "-q", "--allow-empty", "-m", "app"}, {"remote", "add", "origin", "https://gitea.example.com/team/app.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(string(out))
	soon := time.Now().Add(time.Minute).UTC().Format(time.RFC3339)
	old := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") == "token gitea-token" && r.URL.Path == "/user":
			fmt.Fprint(w, `{"id":3,"login":"alice"}`)
		case r.Header.Get("Authorization") == "token gitea-token" && r.URL.Path == "/repos/team/app/pulls" && r.URL.Query().Get("sort") == "recentupdate" && r.URL.Query().Get("limit") == "30":
			fmt.Fprintf(w, `[
				{"number":8,"html_url":"https://gitea.internal.example/team/app/pulls/8","title":"旧 PR","state":"open","created_at":%[1]q,"user":{"login":"alice"},"head":{"sha":%[3]q},"base":{"ref":"master"}},
				{"number":10,"html_url":"https://gitea.internal.example/team/app/pulls/10","title":"别人的 PR","state":"open","created_at":%[2]q,"user":{"login":"bob"},"head":{"sha":%[3]q},"base":{"ref":"master"}},
				{"number":9,"html_url":"https://gitea.internal.example/team/app/pulls/9","title":"Gitea 修复","state":"open","created_at":%[2]q,"user":{"login":"alice"},"head":{"sha":%[3]q},"base":{"ref":"master"}}
			]`, old, soon, head)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	base, client := gitHostAPIBase, gitHostClient
	gitHostAPIBase = func(domain.GitHTTPCredential) string { return srv.URL }
	gitHostClient = func(gitegress.HTTPSHostLookup) *http.Client { return srv.Client() }
	t.Cleanup(func() { gitHostAPIBase, gitHostClient = base, client })
	if err := st.SaveGitHTTPCredential(s.UserID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "Gitea", Platform: domain.GitPlatformGitea, Host: "gitea.example.com"},
		Token:             "gitea-token",
	}); err != nil {
		t.Fatal(err)
	}
	s.workspaceRunID = "ws-1"
	s.rememberGitCredential("gitea.example.com", domain.GitPlatformGitea, domain.GitTokenHTTPUser, "gitea-token")

	h := &assistantHandlers{deps: gateway.deps}
	const prURL = "https://gitea.example.com/team/app/pulls/9"
	note := h.registerTurnDeliveries(context.Background(), s)
	if !strings.Contains(note, "[PR #9]("+prURL+")") || strings.Contains(note, "#8") || strings.Contains(note, "#10") {
		t.Fatalf("note = %q", note)
	}
	stored, _ := st.RunState("ws-1")
	issue, _ := st.Issue(stored.ExecutionContext.IssueID)
	if list := issue.DeliveryMRList(); len(list) != 1 || list[0].Project != "gitea:gitea.example.com/team/app" || list[0].IID != 9 || list[0].URL != prURL {
		t.Fatalf("delivery = %+v", list)
	}
	key := domain.MRDeliveryKey{Project: "gitea:gitea.example.com/team/app", IID: 9}
	if state := st.MRDeliveryStatesMap([]domain.MRDeliveryKey{key})[key]; state.RegisteredBy != s.UserID || state.IssueID != issue.ID {
		t.Fatalf("delivery state = %+v", state)
	}
}

func TestGiteaCommitIdentity(t *testing.T) {
	cred := domain.GitHTTPCredential{Platform: domain.GitPlatformGitea, Host: "gitea.example.com"}
	for _, c := range []struct{ body, name, email string }{
		{`{"id":3,"login":"alice","full_name":"Alice Liu","email":"alice@example.com"}`, "Alice Liu", "alice@example.com"},
		{`{"id":3,"login":"alice","full_name":"","email":""}`, "alice", ""},
	} {
		login, name, email, err := decodeGitHTTPUserIdentity(cred, strings.NewReader(c.body))
		if err != nil || login != "alice" || name != c.name || email != c.email {
			t.Fatalf("identity = %q %q %q %v", login, name, email, err)
		}
	}
	if _, _, _, err := decodeGitHTTPUserIdentity(cred, strings.NewReader(`{"id":3}`)); err == nil {
		t.Fatal("a response without a login is rejected")
	}
}
