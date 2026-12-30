package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestRunnerSettingsOverMCP(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	s := f.s
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	member := f
	member.user = domain.User{ID: 99, LoginName: "runner-member"}
	check(s.PutUser(member.user))
	p := domain.Project{ID: "shop", OwnerID: f.user.ID, Members: []domain.ProjectMember{{UserID: 99, Role: "member"}, {UserID: 98, Role: "viewer"}, {UserID: 97, Role: "member"}}}
	check(s.PutProject(p))
	check(s.PutProject(domain.Project{ID: "keep", OwnerID: f.user.ID}))
	m := domain.Runner{ID: "owned", OwnerUserID: f.user.ID, Status: "online", RunnerVersion: domain.RunnerVersionConversationCLI}
	check(s.PutRunner(m))
	check(s.SetRunnerSharedProjects(m.ID, f.user.ID, []string{"keep"}))
	call := func(actor cvBHTTPFixture, name string, body map[string]any, status int) map[string]any {
		t.Helper()
		rr := cvBRequest(t, actor, http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": map[string]any{"body": body}}}, true)
		var output struct {
			Result struct {
				Content struct {
					Status int
					Data   map[string]any
				} `json:"structuredContent"`
			} `json:"result"`
		}
		check(json.Unmarshal(rr.Body.Bytes(), &output))
		if output.Result.Content.Status != status {
			t.Fatalf("%s want %d: %s", name, status, rr.Body)
		}
		return output.Result.Content.Data
	}
	const sharing = "runner_sharing_save"
	const defaults = "runner_default_save"
	apply := func(actor cvBHTTPFixture, name string, body map[string]any) {
		t.Helper()
		preview := call(actor, name, body, 200)
		if preview["applied"] != false || preview["previewId"] == nil {
			t.Fatal(preview)
		}
		body["apply"], body["previewId"] = true, preview["previewId"]
		if call(actor, name, body, 200)["applied"] != true {
			t.Fatal("not applied")
		}
		call(actor, name, body, 409)
		delete(body, "apply")
		delete(body, "previewId")
		if same := call(actor, name, body, 200); same["changed"] != false || same["previewId"] != nil {
			t.Fatal("no-op preview", same)
		}
	}
	edit := map[string]any{"scope": "members", "projectId": p.ID, "runnerId": m.ID, "memberIds": []int64{99}}
	call(member, sharing, edit, 403)
	edit["memberIds"] = []int64{98}
	call(f, sharing, edit, 403)
	edit["memberIds"] = []int64{}
	call(f, sharing, edit, 400)
	edit["memberIds"] = []int64{99}
	preview := call(f, sharing, edit, 200)
	current, _ := s.Runner(m.ID)
	if s.CanUseRunner(current, p.ID, 99) {
		t.Fatal("preview wrote sharing")
	}
	edit["apply"] = true
	call(f, sharing, edit, 409)
	edit["previewId"] = preview["previewId"]
	edit["memberIds"] = []int64{97}
	call(f, sharing, edit, 409)
	delete(edit, "apply")
	delete(edit, "previewId")
	edit["memberIds"] = []int64{99}
	apply(f, sharing, edit)
	current, _ = s.Runner(m.ID)
	if !current.SharedWithProject("keep") || !s.CanUseRunner(current, p.ID, 99) || s.CanUseRunner(current, p.ID, 97) {
		t.Fatal("wrong sharing scope")
	}
	apply(member, defaults, map[string]any{"scope": "project", "projectId": p.ID, "runnerId": m.ID, "mode": "runner"})
	if s.ProjectDefaultRunner(99, p.ID).ID != m.ID {
		t.Fatal("missing member preference")
	}
	private := map[string]any{"scope": "owner", "projectId": p.ID, "runnerId": m.ID}
	if got := call(f, sharing, private, 200); got["clearedDefaults"] != float64(1) {
		t.Fatal(got)
	}
	apply(f, sharing, private)
	if s.ProjectDefaultRunner(99, p.ID).ID != "" {
		t.Fatal("preference not revoked")
	}
	apply(f, sharing, map[string]any{"scope": "project", "projectId": p.ID, "runnerId": m.ID})
	personal := map[string]any{"scope": "personal", "mode": "runner", "runnerId": m.ID}
	call(member, defaults, personal, 403)
	apply(f, defaults, personal)
	if s.DefaultRunner(f.user.ID) != m.ID {
		t.Fatal("missing personal preference")
	}
	apply(f, defaults, map[string]any{"scope": "personal", "mode": "clear"})
	call(f, defaults, map[string]any{"scope": "personal", "mode": "auto"}, 400)
	call(f, defaults, map[string]any{"scope": "project", "projectId": p.ID, "mode": "auto", "runnerId": m.ID}, 400)
	auto := map[string]any{"scope": "project", "projectId": p.ID, "mode": "auto"}
	first := call(f, defaults, auto, 200)
	auto["previewId"], auto["apply"] = first["previewId"], true
	call(member, defaults, auto, 409)
	apply(f, defaults, map[string]any{"scope": "project", "projectId": p.ID, "mode": "platform"})
	call(f, defaults, auto, 409)
	change := repo.RunnerSettingChange{}
	raw, _ := json.Marshal(call(f, defaults, map[string]any{"scope": "project", "projectId": p.ID, "mode": "auto"}, 200))
	check(json.Unmarshal(raw, &change))
	auto["previewId"] = runnerSettingToken("cvb-coverage-session-secret", f.user.ID, false, change, time.Now().Unix()-1)
	call(f, defaults, auto, 409)
	delete(auto, "previewId")
	delete(auto, "apply")
	apply(f, defaults, auto)
	apply(f, defaults, map[string]any{"scope": "project", "projectId": p.ID, "mode": "clear"})
}
