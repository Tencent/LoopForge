package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/tracker"
)

func TestJiraPermissionsAuditAndOrdinarySave(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	t.Setenv("AGENTFLOW_PREVIEW_LOCAL_LOGIN", "")
	f := cvBNewHTTPFixture(t)
	user := func(login string) domain.User {
		t.Helper()
		if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
		u, ok := f.s.UserByLoginName(login)
		if !ok {
			t.Fatal("missing user", login)
		}
		return u
	}
	viewer, other, writer := user("jira-viewer"), user("jira-other"), user("jira-writer")
	const project = "jira-test"
	if err := f.s.CreateProject(domain.Project{ID: project, Key: "JJ", Name: "Jira", OwnerID: f.user.ID, Members: []domain.ProjectMember{{UserID: viewer.ID, Role: domain.ProjectRoleViewer}, {UserID: writer.ID, Role: domain.ProjectRoleMember}}}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.CreateProject(domain.Project{ID: "jira-public", Key: "JP", Name: "public"}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	var archiveOnSearch atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if archiveOnSearch.Swap(false) {
			now := time.Now()
			if err := f.s.SetProjectArchived(project, &now, f.user.ID); err != nil {
				t.Error(err)
			}
		}
		fmt.Fprint(w, `{"issues":[{"id":"1","key":"APP-1","fields":{"summary":"Original","description":"Remote","updated":"2026-01-01T00:00:00.000+0000","project":{"key":"APP"}}}],"isLast":true}`)
	}))
	defer srv.Close()
	binding := tracker.JiraConnection{BaseURL: srv.URL, ProjectKey: "APP", Mode: "cloud", Email: "jira-reader", Token: "test-only"}
	b, _ := json.Marshal(map[string]tracker.JiraConnection{project: binding, "jira-public": binding})
	path := filepath.Join(t.TempDir(), "jira.json")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_JIRA_CONNECTIONS_FILE", path)
	send := func(path string, actor domain.User, in any, want int) []byte {
		t.Helper()
		data, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if actor.ID > 0 {
			req = authedRequest(t, req, actor)
		}
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s actor %s status %d want %d, %s", path, actor.LoginName, w.Code, want, w.Body.String())
		}
		return w.Body.Bytes()
	}
	const preview = "/api/issues/jira/preview"
	const create = "/api/issues/jira/import"
	query := map[string]any{"projectId": project}
	for _, actor := range []domain.User{{}, viewer, other} {
		send(preview, actor, query, 403)
		send(create, actor, query, 403)
	}
	send(preview, other, map[string]any{"projectId": "jira-public"}, 403)
	if calls.Load() != 0 {
		t.Fatal("unauthorized requests reached Jira")
	}
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	send(preview, viewer, query, 403)
	send(preview, other, query, 403)
	var page tracker.JiraPage
	if err := json.Unmarshal(send(preview, writer, query, 200), &page); err != nil || len(page.Items) != 1 {
		t.Fatal(err)
	}
	selected := map[string]any{"projectId": project, "selected": []tracker.JiraSelection{page.Items[0].JiraSelection}, "actor": map[string]any{"id": other.ID}}
	archiveOnSearch.Store(true)
	send(create, writer, selected, 404)
	if len(f.s.ProjectIssues(project)) != 0 {
		t.Fatal("archived while importing")
	}
	send(preview, f.user, query, 404)
	if err := f.s.SetProjectArchived(project, nil, f.user.ID); err != nil {
		t.Fatal(err)
	}
	send(create, writer, selected, 200)
	issues := f.s.ProjectIssues(project)
	if len(issues) != 1 || len(issues[0].Operations) != 1 || issues[0].Operations[0].ActorUserID != writer.ID || !strings.Contains(issues[0].Operations[0].Detail, "APP-1") {
		t.Fatal("missing server-authenticated audit")
	}
	original := issues[0]
	const ordinary = "/api/issues"
	send(ordinary, viewer, original, 403)
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	send(ordinary, viewer, original, 403)
	send(ordinary, domain.User{}, original, 403)
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	changed := original
	changed.ProjectID = "jira-public"
	send(ordinary, f.user, changed, 409)
	changed = original
	changed.Title = "Edit"
	changed.Source = "local"
	changed.ExternalRef = &domain.ExternalRef{Source: "github", ExternalID: "OTHER-1"}
	send(ordinary, writer, changed, 200)
	saved, ok := f.s.Issue(original.ID)
	if !ok || saved.ProjectID != project || saved.Title != "Edit" || saved.Source != "jira" || saved.ExternalRef == nil || *saved.ExternalRef != *original.ExternalRef {
		t.Fatal("ordinary save changed the tracker binding")
	}
	var result struct{ Conflicts []string }
	if err := json.Unmarshal(send(create, writer, selected, 200), &result); err != nil || len(result.Conflicts) != 1 || result.Conflicts[0] != "APP-1" {
		t.Fatal("local edit not protected")
	}
	send(ordinary, writer, map[string]any{"projectId": project, "title": "Other", "source": "jira"}, 400)
	send(ordinary, writer, map[string]any{"projectId": project, "title": "Other", "externalRef": map[string]any{"source": "jira"}}, 400)
	archiveOnSearch.Store(true)
	send(preview, f.user, query, 404)
}
