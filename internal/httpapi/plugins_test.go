package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestPluginAdminAndProjectAccess(t *testing.T) {
	s, client, admin, member := platformSettingsFixture(t)
	user, ok := s.UserByLoginName("member")
	if !ok {
		t.Fatal("missing member")
	}
	owner, ok := s.UserByLoginName("owner")
	if !ok {
		t.Fatal("missing owner")
	}
	if err := s.PutProject(domain.Project{ID: "granted", Name: "Granted", OwnerID: owner.ID, Members: []domain.ProjectMember{{UserID: user.ID, Role: domain.ProjectRoleViewer}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutProject(domain.Project{ID: "private", Name: "Private", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	const origin = "http://localhost"
	const install = `{"api":"loopforge/v1","id":"release","version":"1.0.0","name":"发布检查","description":"查看项目发布状态","ui":"https://release.example.org/","projectIds":["granted","private"]}`
	const path = "/api/plugins/release/versions/1.0.0"
	const history = "/api/plugins/release/history"
	const disable = `{"enabled":false,"projectIds":[]}`
	const visible = "/api/projects/granted/plugins"
	call := func(cookie *http.Cookie, method, path, origin, body string, want int) string {
		t.Helper()
		w := client.call(cookie, method, path, origin, body)
		if w.Code != want {
			t.Fatalf("%s %s status=%d want=%d body=%s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	call(nil, "GET", "/api/plugins", "", "", 401)
	call(member, "GET", "/api/plugins", "", "", 403)
	call(member, "POST", "/api/plugins", origin, install, 403)
	call(admin, "POST", "/api/plugins", "https://elsewhere.example.org", install, 403)
	for _, body := range []string{
		strings.Replace(install, "https://release.example.org/", "javascript:alert(1)", 1),
		strings.Replace(install, "loopforge/v1", "loopforge/v2", 1),
		install + "{}",
		strings.Replace(install, "{", `{"command":"echo untrusted",`, 1),
		strings.Replace(install, "{", `{"permissions":["project:write"],`, 1),
	} {
		call(admin, "POST", "/api/plugins", origin, body, 400)
	}
	saved := call(admin, "POST", "/api/plugins", origin, install, 201)
	var item domain.PluginVersion
	if err := json.Unmarshal([]byte(saved), &item); err != nil || !item.Enabled || len(item.ProjectIDs) != 2 || item.UpdatedAt.IsZero() {
		t.Fatal(saved)
	}
	call(admin, "POST", "/api/plugins", origin, install, 409)
	call(member, "PUT", path, origin, disable, 403)
	call(member, "GET", history, "", "", 403)
	call(member, "GET", "/api/projects/private/plugins", "", "", 403)
	call(member, "GET", "/api/projects/unknown/plugins", "", "", 403)
	call(admin, "PUT", path, origin, `{"enabled":true}`, 400)
	call(admin, "PUT", path, "", disable, 403)
	call(admin, "PUT", strings.Replace(path, "1.0.0", "2.0.0", 1), origin, disable, 404)
	body := call(member, "GET", visible, "", "", 200)
	if !strings.Contains(body, "发布检查") || strings.Contains(body, "projectIds") || strings.Contains(body, "private") {
		t.Fatal(body)
	}
	call(admin, "PUT", path, origin, disable, 200)
	if body := call(member, "GET", visible, "", "", 200); body != `{"items":[]}` {
		t.Fatal("disabled plugin remained visible", body)
	}
	call(admin, "PUT", path, origin, `{"enabled":true,"projectIds":["granted"]}`, 200)
	if body := call(admin, "GET", history, "", "", 200); !strings.Contains(body, `"action":"disable"`) || !strings.Contains(body, fmt.Sprintf(`"actorId":%d`, owner.ID)) {
		t.Fatal(body)
	}
	if body := call(admin, "GET", "/api/plugins", "", "", 200); !strings.Contains(body, `"projectIds":["granted"]`) {
		t.Fatal(body)
	}
	project, ok := s.Project("granted")
	if !ok {
		t.Fatal("missing project")
	}
	project.Members = []domain.ProjectMember{}
	if err := s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	call(member, "GET", visible, "", "", 403)
}
