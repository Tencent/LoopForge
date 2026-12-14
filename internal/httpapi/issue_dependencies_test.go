package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestAutoDispatchWaitsForAChildThatWasNotCancelled(t *testing.T) {
	parent := domain.Issue{ID: "parent", ProjectID: "p", Status: "todo", AutoDispatch: true}
	cancelled := domain.Issue{ID: "dropped", ProjectID: "p", ParentID: parent.ID, Status: "cancelled"}
	if autoDispatchReady(parent, []domain.Issue{parent, cancelled}) {
		t.Fatal("a parent whose only child was cancelled started automatically")
	}
	done := domain.Issue{ID: "built", ProjectID: "p", ParentID: parent.ID, Status: "done"}
	if !autoDispatchReady(parent, []domain.Issue{parent, cancelled, done}) {
		t.Fatal("a parent whose remaining child completed must start")
	}
}

func TestRequirementBreakdownBlocksAndStartsDependents(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutWorkflow(domain.WorkflowDefinition{ID: "breakdown-flow", Name: "Breakdown", Version: 1, SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval", MaxAttempts: 1}}}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutProject(domain.Project{ID: "breakdown", Name: "Breakdown", OwnerID: 1, WorkflowID: "breakdown-flow"}); err != nil {
		t.Fatal(err)
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := New(st, e, tracker.NewService(), "", "")
	create := func(body map[string]any) domain.Issue {
		body["projectId"], body["kind"] = "breakdown", "requirement"
		return requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", body, http.StatusOK)
	}
	system := create(map[string]any{"title": "订单系统"})
	login := create(map[string]any{"title": "登录", "parentId": system.ID})
	orders := create(map[string]any{"title": "订单模块", "parentId": system.ID, "dependsOn": []string{login.ID, " ", login.ID}, "autoDispatch": true})
	if orders.ParentID != system.ID || !slices.Equal(orders.DependsOn, []string{login.ID}) || !orders.AutoDispatch {
		t.Fatalf("relations not stored: %+v", orders)
	}

	cycle := requestJSON[map[string]string](t, h, http.MethodPut, "/api/issues", map[string]any{"id": login.ID, "dependsOn": []string{orders.ID}}, http.StatusBadRequest)
	if want := fmt.Sprintf("依赖会形成循环等待：#%d → #%d → #%d", login.Number, orders.Number, login.Number); cycle["error"] != want {
		t.Fatalf("cycle error = %q, want %q", cycle["error"], want)
	}
	under := requestJSON[map[string]string](t, h, http.MethodPut, "/api/issues", map[string]any{"id": system.ID, "parentId": orders.ID}, http.StatusBadRequest)
	if !strings.Contains(under["error"], "子需求下面") {
		t.Fatalf("placing a parent under its child: %v", under)
	}

	edited := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{"id": orders.ID, "title": "订单模块 v2"}, http.StatusOK)
	if edited.ParentID != system.ID || !slices.Equal(edited.DependsOn, []string{login.ID}) || !edited.AutoDispatch {
		t.Fatalf("an edit that omits relations must keep them: %+v", edited)
	}
	if !strings.Contains(edited.Operations[len(edited.Operations)-1].Detail, "标题") {
		t.Fatalf("edit audit = %+v", edited.Operations)
	}

	blocked := requestJSON[map[string]string](t, h, http.MethodPost, "/api/issues/"+orders.ID+"/dispatch", map[string]any{}, http.StatusConflict)
	if want := fmt.Sprintf("前置需求未完成：#%d 登录（待规划）", login.Number); blocked["error"] != want {
		t.Fatalf("dependency block = %q, want %q", blocked["error"], want)
	}
	parent := requestJSON[map[string]string](t, h, http.MethodPost, "/api/issues/"+system.ID+"/dispatch", map[string]any{}, http.StatusConflict)
	if !strings.HasPrefix(parent["error"], "子需求未完成：") {
		t.Fatalf("parent block = %q", parent["error"])
	}

	payment := create(map[string]any{"title": "支付", "workflowId": "missing-flow", "dependsOn": []string{login.ID}, "autoDispatch": true})

	issues := issuesHandlers{deps: &deps{repo: st, engine: e}}
	reported := map[string]string{}
	if started := issues.dispatchReadyDependents(reported); len(started) != 0 {
		t.Fatalf("started %+v while the prerequisite is unfinished", started)
	}
	requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{"id": login.ID, "status": "done"}, http.StatusOK)
	started := issues.dispatchReadyDependents(reported)
	if len(started) != 1 || started[0].IssueID != orders.ID || started[0].TriggerOrigin != issueDependencyTriggerOrigin {
		t.Fatalf("started = %+v, want the orders requirement", started)
	}
	t.Cleanup(func() { _ = e.Cancel(started[0].RunID) })
	stored, _ := st.Issue(orders.ID)
	if stored.Status != "in_progress" || stored.Operations[len(stored.Operations)-1].Detail != "前置需求全部完成，自动触发 LOOP" {
		t.Fatalf("automatic start not recorded: status=%s ops=%+v", stored.Status, stored.Operations)
	}
	if again := issues.dispatchReadyDependents(reported); len(again) != 0 {
		t.Fatalf("a started requirement started again: %+v", again)
	}
	failed, _ := st.Issue(payment.ID)
	if ops := failed.Operations; !strings.HasPrefix(ops[len(ops)-1].Detail, "自动触发 LOOP 失败：") || strings.Contains(ops[len(ops)-2].Detail, "自动触发") {
		t.Fatalf("a failed automatic start must be recorded once: %+v", ops)
	}

	cleared := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{"id": orders.ID, "parentId": "", "dependsOn": []string{}, "autoDispatch": false}, http.StatusOK)
	if cleared.ParentID != "" || len(cleared.DependsOn) != 0 || cleared.AutoDispatch {
		t.Fatalf("explicit empty relations must clear them: %+v", cleared)
	}
}

// A requirement deleted after others started waiting for it or hanging under
// it must not leave those requirements unsaveable.
func TestDeletedRequirementDropsDanglingRelations(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutWorkflow(domain.WorkflowDefinition{ID: "rel-flow", Name: "Rel", Version: 1, SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval", MaxAttempts: 1}}}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutProject(domain.Project{ID: "relations", Name: "Relations", OwnerID: 1, WorkflowID: "rel-flow"}); err != nil {
		t.Fatal(err)
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := New(st, e, tracker.NewService(), "", "")
	create := func(body map[string]any) domain.Issue {
		body["projectId"], body["kind"] = "relations", "requirement"
		return requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues", body, http.StatusOK)
	}
	prereq := create(map[string]any{"title": "前置"})
	parent := create(map[string]any{"title": "父需求"})
	dependent := create(map[string]any{"title": "依赖方", "parentId": parent.ID, "dependsOn": []string{prereq.ID}})

	for _, id := range []string{prereq.ID, parent.ID} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/issues/"+id, nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("delete %s: status %d, body %s", id, rec.Code, rec.Body.String())
		}
	}

	edited := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{"id": dependent.ID, "title": "依赖方 v2"}, http.StatusOK)
	if edited.ParentID != "" || len(edited.DependsOn) != 0 {
		t.Fatalf("links to deleted requirements survived: %+v", edited)
	}
	if dispatched := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{"id": dependent.ID, "status": "done"}, http.StatusOK); dispatched.Status != "done" {
		t.Fatalf("status edit failed: %+v", dispatched)
	}

	// Naming an unknown requirement in the request is still an error.
	unknown := requestJSON[map[string]string](t, h, http.MethodPut, "/api/issues", map[string]any{"id": dependent.ID, "parentId": "issue-missing"}, http.StatusBadRequest)
	if !strings.Contains(unknown["error"], "父需求不存在") {
		t.Fatalf("explicit unknown parent = %v", unknown)
	}
}

// A requirement stored before this fix still points at a deleted one, so the
// edit that omits relations has to prune them too.
func TestEditPrunesStoredDanglingRelations(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutProject(domain.Project{ID: "stale", Name: "Stale", OwnerID: 1}); err != nil {
		t.Fatal(err)
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := New(st, e, tracker.NewService(), "", "")
	issue := domain.Issue{ID: "stale-dependent", ProjectID: "stale", Title: "旧数据", Status: "todo", Source: "local", ParentID: "gone-parent", DependsOn: []string{"gone-prereq", "kept-prereq"}}
	kept := domain.Issue{ID: "kept-prereq", ProjectID: "stale", Title: "仍存在", Status: "todo", Source: "local"}
	for _, item := range []domain.Issue{issue, kept} {
		if err := st.PutIssue(item); err != nil {
			t.Fatal(err)
		}
	}
	edited := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{"id": issue.ID, "title": "旧数据 v2"}, http.StatusOK)
	if edited.ParentID != "" {
		t.Fatalf("stale parent kept: %q", edited.ParentID)
	}
	if !slices.Equal(edited.DependsOn, []string{kept.ID}) {
		t.Fatalf("stale prerequisites = %v, want only %q", edited.DependsOn, kept.ID)
	}
}

// The board and the detail drawer resend the whole requirement, so an edit of
// stored dangling data echoes the stale links back. Those must be pruned the
// same way, while a link the request newly names still fails validation.
func TestEditPrunesEchoedStaleRelations(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutProject(domain.Project{ID: "echo", Name: "Echo", OwnerID: 1}); err != nil {
		t.Fatal(err)
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := New(st, e, tracker.NewService(), "", "")
	issue := domain.Issue{ID: "echo-dependent", ProjectID: "echo", Title: "旧数据", Status: "backlog", Source: "local", ParentID: "gone-parent", DependsOn: []string{"gone-prereq", "kept-prereq"}}
	kept := domain.Issue{ID: "kept-prereq", ProjectID: "echo", Title: "仍存在", Status: "todo", Source: "local"}
	for _, item := range []domain.Issue{issue, kept} {
		if err := st.PutIssue(item); err != nil {
			t.Fatal(err)
		}
	}

	// A new unknown link next to the echoed stale ones is still rejected.
	bad := requestJSON[map[string]string](t, h, http.MethodPut, "/api/issues", map[string]any{"id": issue.ID, "title": issue.Title, "parentId": issue.ParentID, "dependsOn": []string{"gone-prereq", "kept-prereq", "issue-missing"}}, http.StatusBadRequest)
	if !strings.Contains(bad["error"], "前置需求不存在") || !strings.Contains(bad["error"], "issue-missing") {
		t.Fatalf("newly named unknown prerequisite = %v", bad)
	}
	badParent := requestJSON[map[string]string](t, h, http.MethodPut, "/api/issues", map[string]any{"id": issue.ID, "title": issue.Title, "parentId": "issue-missing", "dependsOn": issue.DependsOn}, http.StatusBadRequest)
	if !strings.Contains(badParent["error"], "父需求不存在") {
		t.Fatalf("newly named unknown parent = %v", badParent)
	}

	// The board drag: the whole stored record with only the status changed.
	moved := requestJSON[domain.Issue](t, h, http.MethodPut, "/api/issues", map[string]any{"id": issue.ID, "title": issue.Title, "status": "in_progress", "parentId": issue.ParentID, "dependsOn": issue.DependsOn}, http.StatusOK)
	if moved.Status != "in_progress" || moved.ParentID != "" || !slices.Equal(moved.DependsOn, []string{kept.ID}) {
		t.Fatalf("echoed stale links were not pruned: %+v", moved)
	}
	stored, ok := st.Issue(issue.ID)
	if !ok || stored.ParentID != "" || !slices.Equal(stored.DependsOn, []string{kept.ID}) {
		t.Fatalf("stored relations after echo save = %+v", stored)
	}
}
