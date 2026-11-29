package httpapi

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

// A requirement may only bind or run a LOOP its project can see: its own,
// a shared one, a generic template or a legacy LOOP without a project. Another
// project's private LOOP carries that project's roles, sandbox environment and
// credentials, which POST /api/runs already refuses to non-members; the issue
// paths must not be a way around that.
func TestIssueWorkflowMustBeVisibleInIssueProject(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	approval := []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval", MaxAttempts: 1}}
	for _, wf := range []domain.WorkflowDefinition{
		{ID: "scope-a-private", Name: "A 私有部署", ProjectID: "scope-a"},
		{ID: "scope-a-shared", Name: "A 共享", ProjectID: "scope-a", Shared: true},
		{ID: "scope-b-own", Name: "B 自有", ProjectID: "scope-b"},
		{ID: "scope-legacy", Name: "旧全局"},
		{ID: "scope-generic", Name: "通用模板", Generic: true},
	} {
		wf.Version, wf.SandboxProfileID, wf.Nodes = 1, "test-native", approval
		if err := st.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []domain.Project{
		{ID: "scope-a", Name: "A", OwnerID: 1, WorkflowID: "scope-a-private"},
		{ID: "scope-b", Name: "B", OwnerID: 1, WorkflowID: "scope-b-own"},
	} {
		if err := st.PutProject(p); err != nil {
			t.Fatal(err)
		}
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := New(st, e, tracker.NewService(), "", "")
	d := &deps{repo: st, engine: e}
	foreign := "LOOP「A 私有部署」不属于当前项目且未共享"

	// Create: another project's private LOOP is refused, visible ones are kept.
	body := requestJSON[map[string]string](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "scope-b", "title": "借用 A 的私有 LOOP", "kind": "requirement", "workflowId": "scope-a-private",
	}, http.StatusBadRequest)
	if body["error"] != foreign {
		t.Fatalf("create error = %q", body["error"])
	}
	for _, id := range []string{"scope-a-shared", "scope-b-own", "scope-legacy", "scope-generic"} {
		got := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
			"projectId": "scope-b", "title": "可见 LOOP " + id, "kind": "requirement", "workflowId": id,
		}, http.StatusOK)
		if got.WorkflowID != id {
			t.Fatalf("visible LOOP %s not kept: %+v", id, got)
		}
	}

	// Edit: rebinding to a foreign LOOP, or moving the requirement to a project
	// that cannot see its LOOP, is refused and leaves the stored issue alone.
	own := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "scope-b", "title": "B 的需求", "kind": "requirement",
	}, http.StatusOK)
	requestJSON[map[string]string](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": own.ID, "projectId": "scope-b", "title": own.Title, "workflowId": "scope-a-private",
	}, http.StatusBadRequest)
	inA := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "scope-a", "title": "A 的需求", "kind": "requirement", "workflowId": "scope-a-private",
	}, http.StatusOK)
	requestJSON[map[string]string](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": inA.ID, "projectId": "scope-b", "title": inA.Title, "workflowId": "scope-a-private",
	}, http.StatusBadRequest)
	if stored, _ := st.Issue(inA.ID); stored.ProjectID != "scope-a" || stored.WorkflowID != "scope-a-private" {
		t.Fatalf("refused move changed the issue: %+v", stored)
	}
	moved := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": inA.ID, "projectId": "scope-b", "title": inA.Title, "workflowId": "scope-b-own",
	}, http.StatusOK)
	if moved.ProjectID != "scope-b" || moved.WorkflowID != "scope-b-own" {
		t.Fatalf("move with a visible LOOP: %+v", moved)
	}
	shared := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "scope-a", "title": "A 的共享 LOOP 需求", "kind": "requirement", "workflowId": "scope-a-shared",
	}, http.StatusOK)
	requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{
		"id": shared.ID, "projectId": "scope-b", "title": shared.Title, "workflowId": "scope-a-shared",
	}, http.StatusOK)

	// Step bindings use the same rule.
	requestJSON[map[string]string](t, h, http.MethodPut, "/api/issues/"+own.ID+"/sops", map[string]any{
		"bindings": []map[string]any{{"workflowId": "scope-a-private", "order": 1}},
	}, http.StatusBadRequest)

	// Dispatch: a foreign override or a binding stored before this check is
	// refused before any task or run exists.
	requestJSON[map[string]string](t, h, http.MethodPost, "/api/issues/"+own.ID+"/dispatch", map[string]any{"workflowId": "scope-a-private"}, http.StatusBadRequest)
	legacy := domain.Issue{ID: "scope-legacy-binding", ProjectID: "scope-b", Title: "旧数据里的跨项目绑定", Kind: "requirement", Status: "backlog", Priority: "medium", WorkflowID: "scope-a-private", AssigneeUserID: 1}
	if err := st.PutIssue(legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := dispatchIssue(d, dispatchRequest{IssueID: legacy.ID}); cvBHTTPStatusRound2(err) != http.StatusBadRequest || !strings.Contains(err.Error(), "不属于当前项目") {
		t.Fatalf("legacy foreign binding dispatched: %v", err)
	}
	if _, err := dispatchIssue(d, dispatchRequest{IssueID: legacy.ID, ScheduleJobID: "scope-job"}); cvBHTTPStatusRound2(err) != http.StatusBadRequest {
		t.Fatalf("scheduled dispatch of a legacy foreign binding: %v", err)
	}
	for _, id := range []string{own.ID, legacy.ID} {
		if st.IssueHasTask(id) {
			t.Fatalf("refused dispatch left a task on %s", id)
		}
	}
	if stored, _ := st.Issue(legacy.ID); stored.Status != "backlog" {
		t.Fatalf("refused dispatch changed the issue: %+v", stored)
	}

	// The project's own LOOP still runs.
	task := requestJSON[domain.Task](t, h, http.MethodPost, "/api/issues/"+own.ID+"/dispatch", map[string]any{}, http.StatusCreated)
	t.Cleanup(func() { _ = e.Cancel(task.RunID) })
	if task.WorkflowID != "scope-b-own" || task.RunID == "" {
		t.Fatalf("own LOOP dispatch: %+v", task)
	}
}

// A project's default playbook may point at another project's LOOP that was
// shared and later unshared. Creating a requirement without a LOOP is still
// refused, but the error says the LOOP came from the playbook instead of
// naming a LOOP the caller never picked; a visible playbook LOOP keeps being
// filled in, and opting out of LOOPs or picking one explicitly still works.
func TestIssuePlaybookLoopNoLongerVisibleNamesThePlaybook(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	approval := []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval", MaxAttempts: 1}}
	for _, wf := range []domain.WorkflowDefinition{
		{ID: "pb-a-unshared", Name: "A 取消共享", ProjectID: "pb-a"},
		{ID: "pb-a-shared", Name: "A 共享", ProjectID: "pb-a", Shared: true},
		{ID: "pb-b-own", Name: "B 自有", ProjectID: "pb-b"},
	} {
		wf.Version, wf.SandboxProfileID, wf.Nodes = 1, "test-native", approval
		if err := st.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []domain.Project{
		{ID: "pb-a", Name: "A", OwnerID: 1},
		{ID: "pb-b", Name: "B", OwnerID: 1, WorkflowID: "pb-a-unshared", SOPPlaybooks: []domain.SOPPlaybook{{ID: "full", Name: "完整交付", Default: true, Bindings: []domain.IssueSOPBinding{{WorkflowID: "pb-a-unshared", Order: 1}}}}},
		{ID: "pb-c", Name: "C", OwnerID: 1, WorkflowID: "pb-a-shared", SOPPlaybooks: []domain.SOPPlaybook{{ID: "full", Name: "完整交付", Default: true, Bindings: []domain.IssueSOPBinding{{WorkflowID: "pb-a-shared", Order: 1}}}}},
		// Only a default LOOP: it is offered as the 默认流程 playbook.
		{ID: "pb-d", Name: "D", OwnerID: 1, WorkflowID: "pb-a-unshared"},
	} {
		if err := st.PutProject(p); err != nil {
			t.Fatal(err)
		}
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := New(st, e, tracker.NewService(), "", "")

	for project, want := range map[string]string{
		"pb-b": "流程「完整交付」里的 LOOP「A 取消共享」不属于当前项目且未共享，请在项目设置里调整该流程，或为需求直接选择 LOOP",
		"pb-d": "流程「默认流程」里的 LOOP「A 取消共享」不属于当前项目且未共享，请在项目设置里调整该流程，或为需求直接选择 LOOP",
	} {
		body := requestJSON[map[string]string](t, h, http.MethodPost, "/api/issues", map[string]any{
			"projectId": project, "title": "没选 LOOP", "kind": "requirement",
		}, http.StatusBadRequest)
		if body["error"] != want {
			t.Fatalf("%s error = %q", project, body["error"])
		}
	}
	// Picking the unshared LOOP explicitly keeps the plain message.
	body := requestJSON[map[string]string](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "pb-b", "title": "显式选取消共享的 LOOP", "kind": "requirement", "workflowId": "pb-a-unshared",
	}, http.StatusBadRequest)
	if body["error"] != "LOOP「A 取消共享」不属于当前项目且未共享" {
		t.Fatalf("explicit error = %q", body["error"])
	}
	own := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "pb-b", "title": "显式选自有 LOOP", "kind": "requirement", "workflowId": "pb-b-own",
	}, http.StatusOK)
	if own.WorkflowID != "pb-b-own" {
		t.Fatalf("explicit own LOOP: %+v", own)
	}
	none := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "pb-b", "title": "不使用 LOOP", "kind": "requirement", "sopMode": "none",
	}, http.StatusOK)
	if none.WorkflowID != "" {
		t.Fatalf("sopMode none got a LOOP: %+v", none)
	}
	visible := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "pb-c", "title": "默认组合里是共享 LOOP", "kind": "requirement",
	}, http.StatusOK)
	if visible.WorkflowID != "pb-a-shared" {
		t.Fatalf("visible playbook LOOP not filled in: %+v", visible)
	}
}
