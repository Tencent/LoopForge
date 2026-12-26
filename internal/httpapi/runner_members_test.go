package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestRunnerMemberGrantOwnerView(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	member := f
	member.user = domain.User{ID: 91, LoginName: "reader"}
	if err := f.s.PutUser(member.user); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutProject(domain.Project{ID: "shop", OwnerID: f.user.ID, Members: []domain.ProjectMember{{UserID: 91, Role: "member"}}}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRunner(domain.Runner{ID: "owned", OwnerUserID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	path := "/api/runners/owned/shared-projects"
	body := map[string]any{"projectIds": []string{}, "projectMembers": map[string][]int64{"shop": {91}}}
	if r := cvBRequest(t, member, http.MethodPut, path, body, true); r.Code != 403 {
		t.Fatal(r.Code)
	}
	if r := cvBRequest(t, f, http.MethodPut, path, body, true); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	for _, actor := range []cvBHTTPFixture{f, member} {
		r := cvBRequest(t, actor, http.MethodGet, "/api/runners?projectId=shop", nil, true)
		var out []repo.RunnerProjectView
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &out) != nil || len(out) != 1 || !out[0].CanUseInProject {
			t.Fatal(r.Body.String())
		}
		if strings.Contains(r.Body.String(), "sharedProjectMembers") != (actor.user.ID == f.user.ID) {
			t.Fatal("incorrect grant disclosure")
		}
	}
}
