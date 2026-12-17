package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestMemberSyncWithAPIToken(t *testing.T) {
	s, client, admin, member := platformSettingsFixture(t)
	token := client.call(admin, "POST", "/api/auth/tokens", "http://localhost", `{"name":"directory"}`)
	var issued struct{ Token string }
	if token.Code != 201 || json.Unmarshal(token.Body.Bytes(), &issued) != nil || issued.Token == "" {
		t.Fatalf("could not issue token: %d", token.Code)
	}
	call := func(method, path, body string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+issued.Token)
		w := httptest.NewRecorder()
		client.h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: want %d, got %d %s", method, path, want, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	const accounts = "/api/platform/accounts"
	const login = accounts + "?loginName=Alice"
	if w := client.call(member, "GET", login, "", ""); w.Code != 403 {
		t.Fatalf("account lookup by non-admin: %d", w.Code)
	}
	call("GET", accounts+"?loginName=", "", 400)
	call("GET", login+"&loginName=bob", "", 400)
	const account = `{"loginName":"alice","password":"example-password"}`
	var created repo.PlatformAccount
	if err := json.Unmarshal(call("POST", accounts, account, 201), &created); err != nil || created.UserID <= 0 || created.Admin {
		t.Fatalf("create: %+v %v", created, err)
	}
	call("POST", accounts, account, 409)
	var result struct{ Accounts []repo.PlatformAccount }
	if err := json.Unmarshal(call("GET", login, "", 200), &result); err != nil || len(result.Accounts) != 1 || result.Accounts[0].UserID != created.UserID {
		t.Fatalf("lookup: %+v %v", result, err)
	}
	if err := json.Unmarshal(call("GET", accounts+"?loginName=ali", "", 200), &result); err != nil || result.Accounts == nil || len(result.Accounts) != 0 {
		t.Fatalf("partial lookup: %+v %v", result, err)
	}
	owner, _ := s.UserByLoginName("member")
	if err := s.PutProject(domain.Project{ID: "sync", Name: "Sync", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	const path = "/api/projects/sync/members"
	call("PATCH", path, fmt.Sprintf(`{"upsert":[{"userId":%d,"role":"viewer"}]}`, created.UserID), 200)
	for _, disabled := range []bool{true, true, false} {
		call("PUT", accounts+"/"+itoa(created.UserID)+"/disabled", fmt.Sprintf(`{"disabled":%t}`, disabled), 200)
		if err := json.Unmarshal(call("GET", login, "", 200), &result); err != nil || len(result.Accounts) != 1 || result.Accounts[0].Disabled != disabled {
			t.Fatalf("lookup disabled=%t: %+v %v", disabled, result, err)
		}
		if p, _ := s.Project("sync"); domain.ProjectMemberRole(p, created.UserID) != "viewer" {
			t.Fatal("account status changed membership")
		}
	}
	body := call("PATCH", path, fmt.Sprintf(`{"remove":[%d]}`, created.UserID), 200)
	if !strings.Contains(string(body), `"members":[]`) {
		t.Fatalf("expected empty roster: %s", body)
	}
}

func TestPatchProjectMembers(t *testing.T) {
	s, client, admin, owner := platformSettingsFixture(t)
	ownerUser, _ := s.UserByLoginName("member")
	var ids []int64
	for _, login := range []string{"first", "second", "third", "fourth"} {
		if err := s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
		u, _ := s.UserByLoginName(login)
		ids = append(ids, u.ID)
	}
	a, b, c, d := ids[0], ids[1], ids[2], ids[3]
	p := domain.Project{ID: "roster", Name: "Roster", OwnerID: ownerUser.ID, Description: "unchanged", WorkflowID: "custom", TAPDWorkspaceID: "123", Members: []domain.ProjectMember{
		{UserID: a, Role: "member"}, {UserID: b, Role: "viewer"}, {UserID: c, Role: "maintainer"},
	}}
	if err := s.PutProject(p); err != nil {
		t.Fatal(err)
	}
	before, _ := s.Project(p.ID)
	const origin = "http://localhost"
	const path = "/api/projects/roster/members"
	patch := func(cookie *http.Cookie, path, body string, want int) []byte {
		t.Helper()
		w := client.call(cookie, "PATCH", path, origin, body)
		if w.Code != want {
			t.Fatalf("%s %s: want %d got %d %s", path, body, want, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	change := fmt.Sprintf(`{"upsert":[{"userId":%d,"role":" Viewer "},{"userId":%d,"role":"member"}],"remove":[%d]}`, a, d, b)
	patch(nil, path, change, 401)
	if w := client.call(owner, "PATCH", path, "", change); w.Code != 403 {
		t.Fatalf("cookie without origin: %d", w.Code)
	}
	patch(owner, "/api/projects/missing/members", change, 404)
	for _, body := range []string{
		`{`, `{}`, `{"remove":[0]}`, `{"remove":[1]}{}`, `{"ownerId":1,"remove":[2]}`,
		fmt.Sprintf(`{"remove":[%d]}`, ownerUser.ID),
		fmt.Sprintf(`{"remove":[%d,%d]}`, a, a),
		fmt.Sprintf(`{"upsert":[{"userId":%d,"role":"viewer"}],"remove":[%d]}`, a, a),
		fmt.Sprintf(`{"upsert":[{"userId":%d,"role":"admin"}]}`, a),
		fmt.Sprintf(`{"upsert":[{"userId":%d}]}`, b),
		fmt.Sprintf(`{"remove":[%d],"upsert":[{"userId":999999,"role":"viewer"}]}`, a),
	} {
		patch(owner, path, body, 400)
	}
	if got, _ := s.Project(p.ID); got.MembersVersion != before.MembersVersion {
		t.Fatal("invalid requests changed the roster")
	}
	body := patch(owner, path, change, 200)
	var response struct {
		ProjectID      string
		Members        []domain.ProjectMember
		MembersVersion string
	}
	saved, _ := s.Project(p.ID)
	want := []domain.ProjectMember{{UserID: a, Role: "viewer"}, {UserID: c, Role: "maintainer"}, {UserID: d, Role: "member"}}
	if json.Unmarshal(body, &response) != nil || response.ProjectID != p.ID || response.MembersVersion != saved.MembersVersion || response.MembersVersion == before.MembersVersion || !slices.Equal(response.Members, want) || !slices.Equal(saved.Members, want) {
		t.Fatalf("patch: %s stored: %+v", body, saved.Members)
	}
	if saved.Name != p.Name || saved.Description != p.Description || saved.WorkflowID != p.WorkflowID || saved.OwnerID != p.OwnerID || saved.TAPDWorkspaceID != p.TAPDWorkspaceID {
		t.Fatal("project settings changed")
	}
	patch(admin, path, change, 200)
	patch(owner, path, fmt.Sprintf(`{"membersVersion":%q,"remove":[%d]}`, before.MembersVersion, c), 409)
	if err := s.PutProject(before); err == nil {
		t.Fatal("stale full save accepted")
	}
	if got, _ := s.Project(p.ID); got.MembersVersion != saved.MembersVersion || !got.UpdatedAt.Equal(saved.UpdatedAt) {
		t.Fatal("retry or stale request wrote the project")
	}
	patch(owner, path, fmt.Sprintf(`{"membersVersion":%q,"remove":[%d]}`, saved.MembersVersion, c), 200)
	now := time.Now()
	if err := s.SetProjectArchived(p.ID, &now, ownerUser.ID); err != nil {
		t.Fatal(err)
	}
	patch(admin, path, change, 404)
	if err := s.PutProject(domain.Project{ID: "legacy", Name: "Legacy", Members: []domain.ProjectMember{{UserID: ownerUser.ID, Role: "maintainer"}}}); err != nil {
		t.Fatal(err)
	}
	remove := fmt.Sprintf(`{"remove":[%d]}`, ownerUser.ID)
	patch(owner, "/api/projects/legacy/members", remove, 403)
	patch(admin, "/api/projects/legacy/members", remove, 409)
}
