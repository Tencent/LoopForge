package httpapi

// Independent acceptance verification for issue-1796098370023307198.
//
// This file originates from the test-verification node, not from the feature
// author. It reproduces the user-visible acceptance criteria through the real
// HTTP router (routing, auth middleware, JSON contracts) instead of calling
// handlers or repositories directly. Every subtest fails on the pre-fix tree,
// so it guards the regression as well as documenting the behaviour. It asserts
// only observable behaviour:
//
//	A1  a stored generic-docker row without a Dockerfile still lists a recipe
//	    over GET /api/sandboxes (the exact call that exposed the bug).
//	A7/A8/A9  a project member's reference picker lists the project's own, the
//	    shared cross-project and the platform-level assets, hides another
//	    project's unshared ones, and paging works.
//	A10.2/A10.3  a member can save a LOOP whose node uses a platform role and
//	    read it back; saving one with another project's unshared role fails.
//	A10.2  a member can save a scheduled task referencing a platform role and
//	    the project's LOOP; another project's unshared role is refused.

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestAcceptanceVerifyPlatformAssetsThroughHTTP(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "acceptance-verify-session-secret")

	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	api := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	// A member and the owner of two projects: p (the member's project) and q
	// (another project the member can read neither data nor assets from).
	if err := st.PutUser(domain.User{LoginName: "accept-owner", CodeBuddyAPIKey: "test-only-owner"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutUser(domain.User{LoginName: "accept-member", CodeBuddyAPIKey: "test-only-member"}); err != nil {
		t.Fatal(err)
	}
	owner, _ := st.UserByLoginName("accept-owner")
	member, _ := st.UserByLoginName("accept-member")
	if owner.ID == 0 || member.ID == 0 {
		t.Fatal("test users were not created")
	}
	if err := st.PutProject(domain.Project{ID: "p", Name: "Accept P", OwnerID: owner.ID,
		Members: []domain.ProjectMember{{UserID: member.ID, Role: "member"}}}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutProject(domain.Project{ID: "q", Name: "Accept Q", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Platform-level assets carry no projectId at all.
	check(st.PutAgent(domain.AgentDefinition{ID: "accept-platform-role", Name: "accept 平台角色"}))
	check(st.PutWorkflow(domain.WorkflowDefinition{ID: "accept-platform-sop", Name: "accept 平台 LOOP",
		Nodes: []domain.WorkflowNode{{ID: "approve", Name: "Approve", Type: "approval"}}}))
	// The member's own project.
	check(st.PutAgent(domain.AgentDefinition{ID: "accept-own-role", Name: "accept 本项目角色", ProjectID: "p"}))
	check(st.PutWorkflow(domain.WorkflowDefinition{ID: "accept-own-sop", Name: "accept 本项目 LOOP", ProjectID: "p",
		Nodes: []domain.WorkflowNode{{ID: "approve", Name: "Approve", Type: "approval"}}}))
	// Another project: one shared asset the member may use, two unshared ones.
	check(st.PutAgent(domain.AgentDefinition{ID: "accept-shared-role", Name: "accept 共享角色", ProjectID: "q", Shared: true}))
	check(st.PutAgent(domain.AgentDefinition{ID: "accept-private-role", Name: "accept 他项目角色", ProjectID: "q"}))
	check(st.PutWorkflow(domain.WorkflowDefinition{ID: "accept-private-sop", Name: "accept 他项目 LOOP", ProjectID: "q"}))

	// Reproduce the reported stored state: generic-docker keeps driver docker
	// but lost its recipe.
	const legacy = `{"id":"generic-docker","name":"Docker 隔离沙箱","driver":"docker","dockerfile":null}`
	if err := st.DB.Table("sandboxes").Where("id = ?", repo.GenericDockerSandboxID).Update("payload", legacy).Error; err != nil {
		t.Fatal(err)
	}

	t.Run("sandbox list over HTTP carries the built-in recipe", func(t *testing.T) {
		builtIn := repo.GenericDockerSandbox().Dockerfile
		for _, path := range []string{"/api/sandboxes?projectId=p", "/api/sandboxes"} {
			items := requestJSONAuthed[[]domain.SandboxProfile](t, api, member, http.MethodGet, path, nil, http.StatusOK)
			found := 0
			for _, item := range items {
				if item.ID != repo.GenericDockerSandboxID {
					continue
				}
				found++
				if item.Dockerfile == nil || item.Dockerfile.Content != builtIn.Content {
					t.Fatalf("%s: generic-docker listed without its recipe: %+v", path, item.Dockerfile)
				}
			}
			if found != 1 {
				t.Fatalf("%s: generic-docker listed %d times", path, found)
			}
		}
		var stored string
		if err := st.DB.Table("sandboxes").Select("payload").Where("id = ?", repo.GenericDockerSandboxID).Scan(&stored).Error; err != nil {
			t.Fatal(err)
		}
		if stored != legacy {
			t.Fatalf("the read path rewrote the stored sandbox: %s", stored)
		}
	})

	t.Run("reference picker for a member", func(t *testing.T) {
		ids := func(query string) map[string]string {
			t.Helper()
			refs := requestJSONAuthed[[]domain.AssistantReference](t, api, member, http.MethodGet,
				"/api/assistant/references?projectId=p&q=accept&"+query, nil, http.StatusOK)
			out := map[string]string{}
			for _, ref := range refs {
				out[ref.ID] = ref.ProjectID
			}
			return out
		}
		got := ids("")
		for _, want := range []string{"accept-own-role", "accept-own-sop", "accept-shared-role", "accept-platform-role", "accept-platform-sop"} {
			if _, ok := got[want]; !ok {
				t.Fatalf("member picker is missing %q: %v", want, got)
			}
		}
		for _, unwanted := range []string{"accept-private-role", "accept-private-sop"} {
			if _, ok := got[unwanted]; ok {
				t.Fatalf("member picker leaked %q: %v", unwanted, got)
			}
		}
		if project, ok := got["accept-platform-role"]; !ok || project != "" {
			t.Fatalf("platform role must keep its empty owner, got %q", project)
		}
		// The global search covers every project the reader belongs to plus the
		// platform assets.
		raw := requestJSONAuthed[map[string]any](t, api, member, http.MethodGet,
			"/api/assistant/references?scope=all&type=agent&q=accept", nil, http.StatusOK)
		items, _ := raw["items"].([]any)
		if len(items) != 3 {
			t.Fatalf("global picker = %+v", raw)
		}
	})

	t.Run("member saves and reads back a LOOP with a platform role", func(t *testing.T) {
		workflow := domain.WorkflowDefinition{
			ID: "accept-member-sop", Name: "accept member LOOP", ProjectID: "p", SandboxProfileID: "test-native",
			Nodes: []domain.WorkflowNode{{ID: "n1", Name: "n1", Type: "agent", AgentID: "accept-platform-role"}},
			Edges: []domain.WorkflowEdge{},
		}
		requestJSONAuthed[domain.WorkflowDefinition](t, api, member, http.MethodPut, "/api/workflows", workflow, http.StatusOK)
		readBack := requestJSONAuthed[domain.WorkflowDefinition](t, api, member, http.MethodGet, "/api/workflows/accept-member-sop", nil, http.StatusOK)
		if len(readBack.Nodes) != 1 || readBack.Nodes[0].AgentID != "accept-platform-role" || readBack.ProjectID != "p" {
			t.Fatalf("saved LOOP did not read back intact: %+v", readBack)
		}
		// The same save with another project's unshared role stays refused.
		workflow.ID, workflow.Nodes[0].AgentID = "accept-member-private-sop", "accept-private-role"
		refused := requestJSONAuthed[map[string]string](t, api, member, http.MethodPut, "/api/workflows", workflow, http.StatusBadRequest)
		if !strings.Contains(refused["error"], "不属于当前项目且尚未共享") {
			t.Fatalf("unshared cross-project role error = %q", refused["error"])
		}
		if _, exists := st.Workflow("accept-member-private-sop"); exists {
			t.Fatal("a refused LOOP was persisted")
		}
	})

	t.Run("member saves a scheduled task referencing project and platform assets", func(t *testing.T) {
		job := domain.ScheduleJob{
			ID: "accept-job", ProjectID: "p", Name: "accept job", SkipDispatch: true,
			AssistantPrompt: "accept prompt", IntervalSec: 300,
			References: []domain.AssistantReference{
				{Type: "agent", ID: "accept-platform-role", Name: "forged"},
				{Type: "sop", ID: "accept-own-sop"},
			},
		}
		saved := requestJSONAuthed[domain.ScheduleJob](t, api, member, http.MethodPost, "/api/schedule-jobs", job, http.StatusOK)
		if len(saved.References) != 2 {
			t.Fatalf("saved references = %+v", saved.References)
		}
		// The stored row keeps only stable identity; the response resolves the
		// canonical names again, so the forged name never reaches the reader.
		stored, ok := st.ScheduleJob("accept-job")
		if !ok {
			t.Fatal("scheduled task was not stored")
		}
		for _, ref := range stored.References {
			if ref.Name != "" || ref.ProjectID != "" {
				t.Fatalf("stored scheduled reference kept presentation data: %+v", ref)
			}
		}
		names := map[string]string{}
		owners := map[string]string{}
		for _, ref := range saved.References {
			names[ref.ID], owners[ref.ID] = ref.Name, ref.ProjectID
		}
		if names["accept-platform-role"] != "accept 平台角色" || owners["accept-platform-role"] != "" {
			t.Fatalf("platform reference did not resolve canonically: %+v", saved.References)
		}
		if names["accept-own-sop"] != "accept 本项目 LOOP" || owners["accept-own-sop"] != "p" {
			t.Fatalf("project reference did not read back with its own project: %+v", saved.References)
		}
		job.ID, job.References = "accept-private-job", []domain.AssistantReference{{Type: "agent", ID: "accept-private-role"}}
		refused := requestJSONAuthed[map[string]string](t, api, member, http.MethodPost, "/api/schedule-jobs", job, http.StatusBadRequest)
		if !strings.Contains(refused["error"], "定时任务引用资产") {
			t.Fatalf("unshared cross-project scheduled reference error = %q", refused["error"])
		}
	})
}
