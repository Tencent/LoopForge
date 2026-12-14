package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/integrations"
)

func TestIntegrationCatalogProjectBoundary(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	t.Setenv("AGENTFLOW_PREVIEW_LOCAL_LOGIN", "")
	f := cvBNewHTTPFixture(t)
	newUser := func(login string) domain.User {
		if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
		u, ok := f.s.UserByLoginName(login)
		if !ok {
			t.Fatal(login)
		}
		return u
	}
	owner := newUser("conn-owner")
	viewer := newUser("conn-viewer")
	other := newUser("conn-other")
	for _, p := range []domain.Project{{ID: "ci-one", Key: "CONE", Name: "one", OwnerID: owner.ID, Members: []domain.ProjectMember{{UserID: viewer.ID, Role: domain.ProjectRoleViewer}}}, {ID: "ci-two", Key: "CTWO", Name: "two", OwnerID: other.ID}} {
		if err := f.s.CreateProject(p); err != nil {
			t.Fatal(err)
		}
		if err := f.s.PutRepository(domain.Repository{ID: p.ID + "-github", ProjectID: p.ID, Provider: "github", Name: "sensitive-repo"}); err != nil {
			t.Fatal(err)
		}
	}
	cfg := filepath.Join(t.TempDir(), "jira.json")
	if err := os.WriteFile(cfg, []byte(`{"ci-one":{"baseURL":"https://private.invalid","projectKey":"PX","mode":"cloud","email":"private@example.invalid","token":"fake-sensitive-value","writeBack":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_JIRA_CONNECTIONS_FILE", cfg)
	gl := filepath.Join(t.TempDir(), "gitlab.json")
	if err := os.WriteFile(gl, []byte(`{"ci-one":{"baseURL":"https://private.invalid","token":"sensitive","projectID":735}}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_GITLAB_CONNECTIONS_FILE", gl)
	query := func(who domain.User, project string, want int) integrations.Catalog {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/integrations?projectId="+project, nil)
		if who.ID > 0 {
			req = authedRequest(t, req, who)
		}
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s got %d want %d", who.LoginName, w.Code, want)
		}
		for _, term := range []string{"sensitive", "private.invalid", "private@", "ci-two"} {
			if strings.Contains(w.Body.String(), term) {
				t.Fatalf("disclosed %q", term)
			}
		}
		var catalog integrations.Catalog
		if want == 200 {
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("cacheable response")
			}
			if err := json.Unmarshal(w.Body.Bytes(), &catalog); err != nil {
				t.Fatal(err)
			}
		}
		return catalog
	}
	query(domain.User{}, "ci-one", 401)
	query(other, "ci-one", 403)
	query(viewer, "", 400)
	query(viewer, "ci-two", 403)
	for _, u := range []domain.User{owner, viewer} {
		ob := query(u, "ci-one", 200)
		found := map[string]integrations.Service{}
		for _, s := range ob.Services {
			if _, ok := found[s.ID]; ok {
				t.Fatal("duplicate service")
			}
			found[s.ID] = s
		}
		if len(found) != 6 || found["gitlab"].Name != "GitLab" || !found["gitlab"].Configured || found["gitlab"].WriteEnabled || ob.CanWrite != (u.ID == owner.ID) || found["github"].Repositories != 1 || !found["jira"].Configured || found["jira"].WriteEnabled != ob.CanWrite {
			t.Fatalf("incorrect service projection %+v", ob)
		}
	}
}
