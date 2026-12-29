package httpapi

import (
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/schedule"
	"agentflow/internal/tracker"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func TestScheduleJobCRUD(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutWorkflow(domain.WorkflowDefinition{ID: "scheduled-wf", Name: "Scheduled", SandboxProfileID: "test-native"}); err != nil {
		t.Fatal(err)
	}
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	created := requestJSON[domain.ScheduleJob](t, h, http.MethodPost, "/api/schedule-jobs", map[string]any{
		"projectId": "platform", "workflowId": "scheduled-wf",
		"useIssueWorkflow": true, "intervalSec": 3600, "enabled": true,
	}, http.StatusOK)
	if created.ID == "" || created.Name != "触发配置" || created.IntervalSec != 3600 || created.Cron != "" || !created.Enabled || created.SkipDispatch || !created.UseIssueWorkflow || created.AssistantPrompt != "" {
		t.Fatalf("unexpected dispatch job: %+v", created)
	}
	if got := strings.Join(created.IssueStatuses, ","); got != "backlog,todo" {
		t.Fatalf("default issue statuses = %q", got)
	}
	if created.Source != "" {
		t.Fatalf("default source = %q", created.Source)
	}
	if created.MaxDispatch != 0 || created.DispatchLimit() != 10 {
		t.Fatalf("unconfigured dispatch limit = %+v", created)
	}
	requestJSON[map[string]string](t, h, http.MethodPost, "/api/schedule-jobs", map[string]any{
		"name": "重复配置", "projectId": "platform", "workflowId": "scheduled-wf",
	}, http.StatusConflict)
	gongfengOnly := requestJSON[domain.ScheduleJob](t, h, http.MethodPost, "/api/schedule-jobs", map[string]any{
		"id": created.ID, "name": "只跑工蜂", "projectId": "platform", "workflowId": "scheduled-wf",
		"source": "gongfeng", "intervalSec": 3600, "enabled": true,
	}, http.StatusOK)
	if gongfengOnly.Source != "gongfeng" {
		t.Fatalf("gongfeng source = %q", gongfengOnly.Source)
	}
	requestJSON[map[string]string](t, h, http.MethodPost, "/api/schedule-jobs", map[string]any{
		"name": "坏来源", "projectId": "platform", "workflowId": "scheduled-wf", "source": "local",
	}, http.StatusBadRequest)
	custom := requestJSON[domain.ScheduleJob](t, h, http.MethodPost, "/api/schedule-jobs", map[string]any{
		"id": created.ID, "name": "只扫进行中", "projectId": "platform", "workflowId": "scheduled-wf",
		"issueStatuses": []string{"in_progress", "done", "todo"}, "maxDispatch": 3, "intervalSec": 300, "enabled": true,
	}, http.StatusOK)
	if custom.MaxDispatch != 3 {
		t.Fatalf("custom dispatch limit = %d", custom.MaxDispatch)
	}
	dispatchRefs := requestJSON[domain.ScheduleJob](t, h, http.MethodPut, "/api/schedule-jobs", map[string]any{
		"id": custom.ID, "name": custom.Name, "workflowId": custom.WorkflowID,
		"references": []map[string]any{{"type": "issue", "id": "missing"}},
	}, http.StatusOK)
	if len(dispatchRefs.References) != 0 {
		t.Fatalf("dispatch job retained AI references: %+v", dispatchRefs.References)
	}
	if got := strings.Join(custom.IssueStatuses, ","); got != "todo,in_progress" {
		t.Fatalf("normalized issue statuses = %q", got)
	}
	promptOnly := requestJSON[domain.ScheduleJob](t, h, http.MethodPost, "/api/schedule-jobs", map[string]any{
		"name": "工作日巡检", "projectId": "platform", "skipDispatch": true,
		"cron": "0 9 * * 1-5", "assistantPrompt": "列出未完成事项", "enabled": true,
		"issueStatuses": []string{"todo"}, "maxDispatch": 3,
	}, http.StatusOK)
	if promptOnly.ID == "" || promptOnly.Cron != "0 9 * * 1-5" || promptOnly.IntervalSec != 0 || !promptOnly.SkipDispatch {
		t.Fatalf("unexpected prompt-only job: %+v", promptOnly)
	}
	if len(promptOnly.IssueStatuses) != 0 {
		t.Fatalf("AI job must not keep issue statuses: %+v", promptOnly.IssueStatuses)
	}
	if promptOnly.MaxDispatch != 0 || promptOnly.TimeoutMinutes != domain.DefaultScheduleTimeoutMinutes {
		t.Fatalf("unexpected AI job limits: %+v", promptOnly)
	}
	for _, invalid := range []any{-1, 241, 1.5, "30"} {
		requestJSON[map[string]string](t, h, http.MethodPut, "/api/schedule-jobs", map[string]any{
			"id": promptOnly.ID, "name": promptOnly.Name, "assistantPrompt": promptOnly.AssistantPrompt,
			"skipDispatch": true, "timeoutMinutes": invalid,
		}, http.StatusBadRequest)
	}
	requestJSON[domain.ScheduleJob](t, h, http.MethodPut, "/api/schedule-jobs", map[string]any{
		"id": promptOnly.ID, "name": promptOnly.Name, "assistantPrompt": promptOnly.AssistantPrompt,
		"skipDispatch": true, "timeoutMinutes": 75,
	}, http.StatusOK)
	if stored, ok := st.ScheduleJob(promptOnly.ID); !ok || stored.TimeoutMinutes != 75 {
		t.Fatalf("saved timeout was lost: %+v", stored)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		for _, invalid := range []any{-1, 11, 1.5, "3"} {
			requestJSON[map[string]string](t, h, method, "/api/schedule-jobs", map[string]any{
				"id": custom.ID, "name": custom.Name, "workflowId": custom.WorkflowID, "maxDispatch": invalid,
			}, http.StatusBadRequest)
		}
	}
	for _, limit := range []int{1, 10, 0} {
		body := map[string]any{"id": custom.ID, "name": custom.Name, "workflowId": custom.WorkflowID}
		if limit != 0 {
			body["maxDispatch"] = limit
		}
		updated := requestJSON[domain.ScheduleJob](t, h, http.MethodPut, "/api/schedule-jobs", body, http.StatusOK)
		stored, _ := st.ScheduleJob(custom.ID)
		if updated.MaxDispatch != limit || stored.MaxDispatch != limit {
			t.Fatalf("maxDispatch update: response=%d stored=%d want=%d", updated.MaxDispatch, stored.MaxDispatch, limit)
		}
	}
	jobs := requestJSON[[]domain.ScheduleJob](t, h, http.MethodGet, "/api/schedule-jobs", nil, http.StatusOK)
	if len(jobs) != 2 {
		t.Fatalf("unexpected schedule jobs: %+v", jobs)
	}
	requestJSON[map[string]bool](t, h, http.MethodDelete, "/api/schedule-jobs/"+created.ID, nil, http.StatusOK)
	if _, ok := st.ScheduleJob(created.ID); ok {
		t.Fatal("schedule job was not deleted")
	}
}

func TestAIScheduleReferencesPersistIdentityAndRefreshDisplayData(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	issue := domain.Issue{ID: "scheduled-ref-issue", ProjectID: "platform", Title: "初始标题", Description: "详情", Status: "todo"}
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	if err := st.PutProject(domain.Project{ID: "scheduled-ref-foreign", Name: "Foreign", OwnerID: 99}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutIssue(domain.Issue{ID: "scheduled-ref-foreign-issue", ProjectID: "scheduled-ref-foreign", Title: "跨项目"}); err != nil {
		t.Fatal(err)
	}
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	saved := requestJSON[domain.ScheduleJob](t, h, http.MethodPost, "/api/schedule-jobs", map[string]any{
		"name": "引用需求", "projectId": "platform", "skipDispatch": true,
		"intervalSec": 3600, "assistantPrompt": "读取需求", "enabled": true,
		"references": []map[string]any{{"type": "issue", "id": issue.ID, "name": "伪造名称", "projectId": "别的项目"}},
	}, http.StatusOK)
	if len(saved.References) != 1 || saved.References[0].Type != "issue" || saved.References[0].ID != issue.ID {
		t.Fatalf("saved references = %+v", saved.References)
	}
	if saved.References[0].Name != issue.Title || saved.References[0].ProjectID != issue.ProjectID {
		t.Fatalf("response should resolve current display data: %+v", saved.References[0])
	}
	stored, ok := st.ScheduleJob(saved.ID)
	if !ok || len(stored.References) != 1 || stored.References[0].Name != "" || stored.References[0].ProjectID != "" {
		t.Fatalf("stored references must keep only identity: %+v", stored.References)
	}
	issue.Title = "更新后的标题"
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	assistant := &assistantHandlers{deps: &deps{repo: st}}
	canonical, data, err := assistant.workbenchReference(domain.AssistantReference{Type: "issue", ID: issue.ID}, "platform")
	if err != nil {
		t.Fatal(err)
	}
	if canonical.Name != issue.Title || !strings.Contains(data, "更新后的标题") {
		t.Fatalf("runtime reference did not refresh: canonical=%+v data=%s", canonical, data)
	}
	if _, err := assistant.normalizeScheduledReferences("platform", []domain.AssistantReference{{Type: "issue", ID: "missing"}}); err == nil {
		t.Fatal("missing scheduled reference should be rejected")
	}
	if _, err := assistant.normalizeScheduledReferences("platform", []domain.AssistantReference{{Type: "element", ID: "x"}}); err == nil {
		t.Fatal("unsupported scheduled reference type should be rejected")
	}
	for _, typ := range []string{"element", "unknown"} {
		response := requestJSON[map[string]string](t, h, http.MethodPost, "/api/schedule-jobs", map[string]any{
			"name": "不可复用的引用", "projectId": "platform", "skipDispatch": true,
			"intervalSec": 3600, "assistantPrompt": "读取资产",
			"references": []map[string]any{{"type": typ, "id": "legacy-reference"}},
		}, http.StatusBadRequest)
		if !strings.Contains(response["error"], "无效") {
			t.Fatalf("unsupported type %s: %+v", typ, response)
		}
	}
	requestJSON[map[string]string](t, h, http.MethodPost, "/api/schedule-jobs", map[string]any{
		"name": "跨项目引用", "projectId": "platform", "skipDispatch": true,
		"intervalSec": 3600, "assistantPrompt": "读取需求", "enabled": true,
		"references": []map[string]any{{"type": "issue", "id": "scheduled-ref-foreign-issue"}},
	}, http.StatusBadRequest)
}

func TestScheduledDispatchUsesIntegrationBranchAndManualDispatchDoesNot(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	project := domain.Project{ID: "platform", Name: "Platform", DefaultRepositoryID: "repo"}
	if err := st.PutProject(project); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRepository(domain.Repository{ID: "repo", ProjectID: project.ID, Name: "Repo", Provider: "gongfeng", DefaultBranch: "master", IntegrateBranch: "agentflow/integration"}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "scheduled-wf", Name: "Scheduled", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval"}}}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	s := &Server{deps: &deps{repo: st, engine: e, sync: tracker.NewService()}}

	putIssue := func(id string) {
		if err := st.PutIssue(domain.Issue{ID: id, ProjectID: project.ID, Title: id, Source: "gongfeng", Kind: "issue", WorkflowID: wf.ID}); err != nil {
			t.Fatal(err)
		}
	}
	putIssue("scheduled")
	scheduled, err := dispatchIssue(s.deps, dispatchRequest{IssueID: "scheduled", WorkflowID: wf.ID, ScheduleJobID: "job-1"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Cancel(scheduled.RunID) })
	run, _ := st.Run(scheduled.RunID)
	if scheduled.DispatchMode != "scheduled" || scheduled.TriggerOrigin != "timer" {
		t.Fatalf("scheduled trigger: %+v", scheduled)
	}
	if run.ExecutionContext.ScheduleJobID != "job-1" || run.Repository.BaseBranch != "agentflow/integration" || run.Repository.IntegrateBranch != "agentflow/integration" {
		t.Fatalf("scheduled repository context: %+v", run.Repository)
	}
	if !strings.Contains(run.Input, "configured main branch: master") || !strings.Contains(run.Input, "merges the configured main branch into the integration baseline") || strings.Contains(run.Input, "promotes the integration branch") {
		t.Fatalf("scheduled input does not describe baseline-only integration: %q", run.Input)
	}

	putIssue("manual")
	manual, err := dispatchIssue(s.deps, dispatchRequest{IssueID: "manual", WorkflowID: wf.ID})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Cancel(manual.RunID) })
	run, _ = st.Run(manual.RunID)
	if manual.DispatchMode != "primary" || manual.TriggerOrigin != "manual" {
		t.Fatalf("manual trigger: %+v", manual)
	}
	if run.Repository.BaseBranch != "master" || run.Repository.IntegrateBranch != "" {
		t.Fatalf("manual dispatch was changed: %+v", run.Repository)
	}

	putIssue("schedule-run-now")
	runNow, err := dispatchIssue(s.deps, dispatchRequest{IssueID: "schedule-run-now", WorkflowID: wf.ID, ScheduleJobID: "job-1", TriggerOrigin: "manual_run"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Cancel(runNow.RunID) })
	if runNow.DispatchMode != "scheduled" || runNow.TriggerOrigin != "manual_run" {
		t.Fatalf("run-now trigger: %+v", runNow)
	}
}

func TestSingleSOPDispatchReplacesStaleBinding(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	project := domain.Project{ID: "platform", Name: "Platform"}
	if err := st.PutProject(project); err != nil {
		t.Fatal(err)
	}
	setTestDispatchRepository(t, st, project.ID)
	bound := domain.WorkflowDefinition{ID: "issue-fix-production", Name: "生产闭环", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "approval", Type: "approval"}}}
	started := domain.WorkflowDefinition{ID: "sop-sandbox", Name: "沙箱", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "approval", Type: "approval"}}}
	for _, wf := range []domain.WorkflowDefinition{bound, started} {
		if err := st.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	s := &Server{deps: &deps{repo: st, engine: e, sync: tracker.NewService()}}
	if err := st.PutIssue(domain.Issue{ID: "one", ProjectID: project.ID, Title: "one", Source: "gongfeng", Kind: "issue", WorkflowID: bound.ID}); err != nil {
		t.Fatal(err)
	}
	task, err := dispatchIssue(s.deps, dispatchRequest{IssueID: "one", WorkflowID: started.ID})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Cancel(task.RunID) })
	got, ok := st.Issue("one")
	if !ok || got.WorkflowID != started.ID {
		t.Fatalf("single LOOP binding = %q, want %s", got.WorkflowID, started.ID)
	}
	multi := domain.Issue{ID: "multi", ProjectID: project.ID, Title: "multi", Source: "local", Kind: "requirement", WorkflowID: bound.ID, SOPBindings: []domain.IssueSOPBinding{
		{WorkflowID: bound.ID, Order: 1},
		{WorkflowID: started.ID, Order: 2},
	}}
	if err := st.PutIssue(multi); err != nil {
		t.Fatal(err)
	}
	second, err := dispatchIssue(s.deps, dispatchRequest{IssueID: "multi", WorkflowID: started.ID})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Cancel(second.RunID) })
	got, ok = st.Issue("multi")
	if !ok || got.WorkflowID != bound.ID || got.SOPBindings[0].WorkflowID != bound.ID {
		t.Fatalf("multi LOOP bindings were rewritten: %+v", got)
	}
	if err := st.PutIssue(domain.Issue{ID: "kept", ProjectID: project.ID, Title: "kept", Source: "gongfeng", Kind: "issue", WorkflowID: bound.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := dispatchIssue(s.deps, dispatchRequest{IssueID: "kept", WorkflowID: "deleted-sop"}); err == nil {
		t.Fatal("starting a missing LOOP should fail")
	}
	got, ok = st.Issue("kept")
	if !ok || got.WorkflowID != bound.ID {
		t.Fatalf("failed start rewrote the binding: %+v", got)
	}
}

func TestScheduledJobRoutesIntegrationConflictsByIssueBaseline(t *testing.T) {
	root := t.TempDir()
	source, remote := filepath.Join(root, "source"), filepath.Join(root, "remote.git")
	if err := os.MkdirAll(source, 0o700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", source}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-b", "master")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(source, "same.txt"), []byte("shared\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-m", "shared")
	git("branch", "agentflow/integration")
	git("branch", "release/1.0")
	if err := os.WriteFile(filepath.Join(source, "same.txt"), []byte("master\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-m", "master side")
	git("checkout", "agentflow/integration")
	if err := os.WriteFile(filepath.Join(source, "same.txt"), []byte("integrate\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-m", "integrate side")
	if out, err := exec.Command("git", "clone", "--bare", source, remote).CombinedOutput(); err != nil {
		t.Fatalf("create bare remote: %v: %s", err, out)
	}

	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	project := domain.Project{ID: "platform", Name: "Platform", DefaultRepositoryID: "repo"}
	if err := st.PutProject(project); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRepository(domain.Repository{ID: "repo", ProjectID: project.ID, Name: "Repo", Provider: "gongfeng", DefaultBranch: "master", IntegrateBranch: "agentflow/integration", CloneURL: remote}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "scheduled-wf", Name: "Scheduled", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval"}}}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	issue := domain.Issue{ID: "conflicted", ProjectID: project.ID, Title: "conflicted", Source: "gongfeng", Kind: "issue", WorkflowID: wf.ID, Status: "todo"}
	putIssue := func(i domain.Issue) {
		t.Helper()
		if err := st.PutIssue(i); err != nil {
			t.Fatal(err)
		}
	}
	release := issue
	release.ID, release.Title = "release-only", "Release only"
	release.RepositoryBaseBranches = map[string]string{"repo": "release/1.0"}
	putIssue(release)
	e := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	e.ConfigureExecution("test", "test", time.Second, false)
	s := &Server{deps: &deps{repo: st, engine: e, sync: tracker.NewService()}}
	s.schedule = &scheduleHandlers{deps: s.deps}
	s.deps.schedule = schedule.New(st, s.deps.sync, s.schedule.dispatchScheduled)
	s.deps.schedule.SetBaselineGuard(s.schedule.guardScheduledBaseline)
	if err := st.PutScheduleJob(domain.ScheduleJob{ID: "job-1", Name: "Gongfeng", ProjectID: project.ID, Source: "gongfeng", WorkflowID: wf.ID, Enabled: true, IntervalSec: 60}); err != nil {
		t.Fatal(err)
	}
	first, err := s.deps.schedule.RunNow("job-1")
	if err != nil || first.LastStatus != "success" || first.LastDispatched != 1 || len(first.Blockers) != 0 {
		t.Fatalf("release-only queue must avoid integration alignment: %+v, %v", first, err)
	}
	for _, run := range st.Runs() {
		if run.WorkflowID == engine.BaselineAlignWorkflowID {
			t.Fatal("release-only queue started an alignment run")
		}
	}
	putIssue(issue)
	release.ID, release.Title = "release-in-mixed", "Release in mixed queue"
	putIssue(release)
	job, err := s.deps.schedule.RunNow("job-1")
	if err != nil {
		t.Fatalf("conflict must wait, not fail the job: %v", err)
	}
	if job.LastStatus != "waiting" || !strings.Contains(job.LastError, "存在冲突") || job.LastDispatched != 1 {
		t.Fatalf("expected waiting baseline gate, got %+v", job)
	}
	if st.IssueHasTask(issue.ID) {
		t.Fatal("conflict must not dispatch the issue LOOP")
	}
	if !st.IssueHasTask(release.ID) {
		t.Fatal("integration conflict blocked a release issue on the same repository")
	}
	var alignRun domain.Run
	for _, run := range st.Runs() {
		if run.WorkflowID == engine.BaselineAlignWorkflowID {
			alignRun = run
			break
		}
	}
	if alignRun.ID == "" {
		t.Fatal("conflict did not start a baseline alignment run")
	}
	t.Cleanup(func() { _ = e.Cancel(alignRun.ID) })
	if alignRun.ExecutionContext.ResponsibleUserID != 1 {
		t.Fatalf("baseline alignment responsible user = %d, want issue owner 1", alignRun.ExecutionContext.ResponsibleUserID)
	}
	stored, ok := st.ScheduleJob("job-1")
	if !ok {
		t.Fatal("schedule job missing after run")
	}
	if len(stored.Blockers) != 1 {
		t.Fatalf("expected 1 structured blocker, got %+v", stored.Blockers)
	}
	b := stored.Blockers[0]
	if b.RepositoryID != "repo" || b.RepositoryName != "Repo" || b.AlignRunID != alignRun.ID {
		t.Fatalf("unexpected blocker: %+v (alignRun=%s)", b, alignRun.ID)
	}
	if b.IntegrateBranch != "agentflow/integration" || b.DefaultBranch != "master" {
		t.Fatalf("unexpected blocker branches: %+v", b)
	}
	if len(b.ConflictFiles) == 0 {
		t.Fatalf("blocker missing conflict files: %+v", b)
	}
	if len(b.ConflictBlocks) == 0 {
		t.Fatalf("blocker missing conflict blocks: %+v", b)
	}
	if b.ConflictBlocks[0].File == "" || b.ConflictBlocks[0].Ours == "" || b.ConflictBlocks[0].Theirs == "" {
		t.Fatalf("conflict block missing sides: %+v", b.ConflictBlocks[0])
	}
	if b.Since.IsZero() {
		t.Fatalf("blocker since not set: %+v", b)
	}
}

func TestScheduledJobPreflightListsBranchesWithoutDispatch(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	for _, repository := range []domain.Repository{
		{ID: "api", Name: "API", ProjectID: "platform", DefaultBranch: "master", IntegrateBranch: "integration"},
		{ID: "web", Name: "Web", ProjectID: "platform", DefaultBranch: "master", IntegrateBranch: "integration"},
	} {
		if err := st.PutRepository(repository); err != nil {
			t.Fatal(err)
		}
	}
	issue := domain.Issue{ID: "mixed", Title: "Mixed", ProjectID: "platform", Source: "gongfeng", Status: "todo",
		RepositoryIDs: []string{"api", "web"}, RepositoryBaseBranches: map[string]string{"api": "release/1.0"}}
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	job := domain.ScheduleJob{ID: "preview", ProjectID: "platform", Source: "gongfeng", WorkflowID: "scheduled-wf", MaxDispatch: 2}
	if err := st.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	h := &scheduleHandlers{deps: &deps{repo: st, engine: engine.New(st, nil), schedule: schedule.New(st, nil, nil)}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/schedule-jobs/:id/preflight", h.scheduleJobPreflight)
	for _, id := range []string{"historical", "legacy"} {
		if err := st.PutIssue(domain.Issue{ID: id, ProjectID: "platform", Source: "gongfeng", Status: "todo",
			LatestTaskID: map[string]string{"legacy": "old-entry"}[id]}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.PutTask(domain.Task{ID: "task-history", IssueID: "historical", Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	var taskQueries []string
	q := st.DB.Callback().Query()
	if err := q.After("gorm:query").Register("schedule_preview_task_queries", func(tx *gorm.DB) {
		if tx.Statement.Table == "tasks" {
			taskQueries = append(taskQueries, tx.Statement.SQL.String())
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.Remove("schedule_preview_task_queries") })
	got := requestJSON[struct {
		Issues        []scheduleIssuePreview `json:"issues"`
		DispatchLimit int                    `json:"dispatchLimit"`
	}](t, r, http.MethodGet, "/api/schedule-jobs/preview/preflight", nil, http.StatusOK)
	if got.DispatchLimit != 2 || len(got.Issues) != 1 || got.Issues[0].IssueID != issue.ID || got.Issues[0].Blocker != "" {
		t.Fatalf("preview = %+v", got)
	}
	if len(taskQueries) != 1 || !strings.Contains(taskQueries[0], "DISTINCT") || !strings.Contains(taskQueries[0], " IN ") {
		t.Fatalf("preview should only batch-read task issue IDs: %v", taskQueries)
	}
	if len(got.Issues[0].Warnings) != 1 || !strings.Contains(got.Issues[0].Warnings[0], "release/1.0") {
		t.Fatalf("unreachable baseline should give a warning: %+v", got.Issues[0])
	}
	branches := got.Issues[0].Repositories
	if len(branches) != 2 || branches[0].StartBranch != "release/1.0" || branches[0].TargetBranch != "release/1.0" ||
		branches[1].StartBranch != "integration" || branches[1].TargetBranch != "integration" {
		t.Fatalf("preview branches = %+v", branches)
	}
	if st.IssueHasTask(issue.ID) || len(st.Runs()) != 0 {
		t.Fatal("preflight started a task or a run")
	}
}

func TestScheduledJobSkipsMissingBaseBeforeTaskReservation(t *testing.T) {
	remote := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", remote, "-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-b", "master")
	git("commit", "--allow-empty", "-m", "seed")
	git("tag", "tag-only")
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	repository := domain.Repository{ID: "release-repo", ProjectID: "platform", Name: "Release repo", DefaultBranch: "master", CloneURL: remote}
	if err := st.PutRepository(repository); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "release-flow", Name: "Release", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval"}}}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	for idx, branch := range []string{"release/missing", "tag-only", "master"} {
		if err := st.PutIssue(domain.Issue{ID: branch, Title: branch, Number: 3 - idx, ProjectID: "platform", Source: "gongfeng", Status: "todo",
			RepositoryID: repository.ID, RepositoryBaseBranches: map[string]string{repository.ID: branch}}); err != nil {
			t.Fatal(err)
		}
	}
	e := engine.New(st, runtime.NewManager(t.TempDir()))
	h := &scheduleHandlers{deps: &deps{repo: st, engine: e}}
	h.deps.schedule = schedule.New(st, nil, h.dispatchScheduled)
	job := domain.ScheduleJob{ID: "release-job", ProjectID: "platform", Source: "gongfeng", WorkflowID: wf.ID, MaxDispatch: 1}
	if err := st.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/schedule-jobs/:id/preflight", h.scheduleJobPreflight)
	preview := requestJSON[struct{ Issues []scheduleIssuePreview }](t, r, http.MethodGet, "/api/schedule-jobs/release-job/preflight", nil, http.StatusOK)
	found := make(map[string]string)
	for _, item := range preview.Issues {
		found[item.IssueID] = item.Blocker
	}
	for _, branch := range []string{"release/missing", "tag-only"} {
		if msg := found[branch]; !strings.Contains(msg, repository.Name) || !strings.Contains(msg, branch) {
			t.Fatalf("missing branch blocker: %v", found)
		}
	}
	if msg, ok := found["master"]; !ok || msg != "" {
		t.Fatalf("valid base did not pass: %v", found)
	}
	first, err := h.schedule.RunNow(job.ID)
	if err == nil || first.LastDispatched != 1 || !st.IssueHasTask("master") {
		t.Fatalf("valid issue should still run: %+v, %v", first, err)
	}
	if st.IssueHasTask("release/missing") || st.IssueHasTask("tag-only") {
		t.Fatal("missing branches consumed first dispatch")
	}
	git("branch", "release/missing")
	second, _ := h.schedule.RunNow(job.ID)
	if second.LastDispatched != 1 || !st.IssueHasTask("release/missing") || st.IssueHasTask("tag-only") {
		t.Fatalf("newly created base should be picked up on the next run: %+v", second)
	}
	for _, run := range st.Runs() {
		t.Cleanup(func() { _ = e.Cancel(run.ID) })
	}
}

func TestEnsureBaselineAlignWorkflowUsesPlatformAgentNotProjectFixer(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutAgent(domain.AgentDefinition{ID: "issue-fix-engineer", Name: "修复并提交", ProjectID: "skillhub", ExecutorID: "codebuddy"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutWorkflow(domain.WorkflowDefinition{
		ID: "issue-fix-production", Name: "Issue 修复", ProjectID: "skillhub", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "fix", Type: "agent", AgentID: "issue-fix-engineer", Name: "修复并提交"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutWorkflow(domain.WorkflowDefinition{
		ID: engine.BaselineAlignWorkflowID, Name: "对齐默认分支到基线", ProjectID: "skillhub",
		Version: 3, Status: "published", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "resolve", Type: "agent", AgentID: "issue-fix-engineer"}},
	}); err != nil {
		t.Fatal(err)
	}
	h := &scheduleHandlers{deps: &deps{repo: st}}
	if !h.ensureBaselineAlignWorkflow(domain.ScheduleJob{ProjectID: "skillhub", WorkflowID: "issue-fix-production"}) {
		t.Fatal("ensure should rewrite project fixer onto the platform align role")
	}
	wf, ok := st.Workflow(engine.BaselineAlignWorkflowID)
	if !ok || wf.Version < baselineAlignWorkflowVersion || wf.SandboxProfileID != repo.DefaultSandboxProfileID {
		t.Fatalf("upgraded workflow = %+v", wf)
	}
	if !alignWorkflowUsesPlatformAgent(wf) {
		t.Fatalf("resolve agent = %+v, want %s", wf.Nodes, engine.BaselineAlignAgentID)
	}
	agent, ok := st.Agent(engine.BaselineAlignAgentID)
	if !ok || !agent.Shared || len(agent.Verification) != 0 || len(agent.Hooks) != 0 {
		t.Fatalf("platform align agent = %+v", agent)
	}
	wf.SandboxProfileID = repo.TestNativeSandboxID
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	if !h.ensureBaselineAlignWorkflow(domain.ScheduleJob{}) {
		t.Fatal("existing align workflow was rejected")
	}
	if saved, _ := st.Workflow(wf.ID); saved.SandboxProfileID != repo.TestNativeSandboxID {
		t.Fatalf("explicit align sandbox was overwritten: %q", saved.SandboxProfileID)
	}
}

func TestEnsureBaselineAlignWorkflowUpgradesExistingRevision(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutWorkflow(domain.WorkflowDefinition{
		ID: engine.BaselineAlignWorkflowID, Name: "对齐默认分支到基线", ProjectID: "platform",
		Version: 1, Status: "published", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{
			{ID: "resolve", Name: "解决冲突", Type: "agent", AgentID: "developer"},
			{ID: "confirm", Name: "确认对齐", Type: "approval"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	old, ok := st.Workflow(engine.BaselineAlignWorkflowID)
	if !ok || old.Revision < 1 {
		t.Fatalf("seed revision = %+v", old)
	}
	h := &scheduleHandlers{deps: &deps{repo: st}}
	if !h.ensureBaselineAlignWorkflow(domain.ScheduleJob{ProjectID: "platform"}) {
		t.Fatal("ensure should upgrade an existing v1 align LOOP")
	}
	wf, ok := st.Workflow(engine.BaselineAlignWorkflowID)
	if !ok || wf.Version < baselineAlignWorkflowVersion {
		t.Fatalf("upgraded version = %d", wf.Version)
	}
	if len(wf.Nodes) != 2 || wf.Nodes[0].ID != "resolve" || wf.Nodes[1].ID != "verify" {
		t.Fatalf("upgraded nodes = %+v", wf.Nodes)
	}
	verify := wf.Nodes[1].Script
	if !strings.Contains(verify, "leftover conflict marker") {
		t.Fatalf("verify script must fail only on leftover conflict markers: %s", verify)
	}
	if strings.Contains(verify, "git diff --check HEAD^ HEAD | grep -q .") {
		t.Fatal("verify script must not treat every diff --check line as a conflict marker")
	}
	if !alignWorkflowUsesPlatformAgent(wf) {
		t.Fatalf("resolve agent = %+v, want %s", wf.Nodes, engine.BaselineAlignAgentID)
	}
	for _, n := range wf.Nodes {
		if n.ID == "confirm" {
			t.Fatal("confirm node must be removed")
		}
	}
	if wf.Nodes[1].ExecutionScope != domain.ExecutionScopeRepositories {
		t.Fatal("the merge verifier must run inside the repository checkout")
	}

	wf.Version = 7
	wf.Nodes[1].ExecutionScope = ""
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	if !h.ensureBaselineAlignWorkflow(domain.ScheduleJob{ProjectID: "platform"}) {
		t.Fatal("ensure should upgrade the previously installed v7 align LOOP")
	}
	if upgraded, ok := st.Workflow(engine.BaselineAlignWorkflowID); !ok || upgraded.Version != baselineAlignWorkflowVersion ||
		len(upgraded.Nodes) != 2 || upgraded.Nodes[1].ExecutionScope != domain.ExecutionScopeRepositories {
		t.Fatalf("installed align LOOP still lacks repository-scoped verification: %+v", upgraded)
	}
}

func TestScheduleJobRunAcceptedBeforeFinish(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutScheduleJob(domain.ScheduleJob{
		ID: "job-slow", Name: "slow", ProjectID: "platform", SkipDispatch: true,
		AssistantPrompt: "巡检", Enabled: true, IntervalSec: 3600,
	}); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	svc := schedule.New(st, tracker.NewService(), nil)
	svc.SetAssistantPrep(func(domain.ScheduleJob) (string, error) {
		close(started)
		<-release
		return "ok", nil
	})
	h := &scheduleHandlers{deps: &deps{repo: st, schedule: svc}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/schedule-jobs", h.scheduleJobs)
	r.POST("/api/schedule-jobs/:id/run", h.scheduleJobRun)

	got := requestJSON[domain.ScheduleJob](t, r, http.MethodPost, "/api/schedule-jobs/job-slow/run", map[string]any{}, http.StatusAccepted)
	if got.LastStatus != "running" {
		t.Fatalf("accepted job: %+v", got)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("assistant did not start")
	}
	listed := requestJSON[[]domain.ScheduleJob](t, r, http.MethodGet, "/api/schedule-jobs", nil, http.StatusOK)
	if len(listed) != 1 || listed[0].LastStatus != "running" {
		t.Fatalf("poll while running: %+v", listed)
	}
	requestJSON[map[string]string](t, r, http.MethodPost, "/api/schedule-jobs/job-slow/run", map[string]any{}, http.StatusConflict)
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for {
		listed = requestJSON[[]domain.ScheduleJob](t, r, http.MethodGet, "/api/schedule-jobs", nil, http.StatusOK)
		if len(listed) == 1 && listed[0].LastStatus == "success" && listed[0].LastAssistantMessage == "ok" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("background run did not finish: %+v", listed)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestScheduleUIDemoServer(t *testing.T) {
	if os.Getenv("AGENTFLOW_SCHEDULE_UI_DEMO") != "1" {
		t.Skip("set AGENTFLOW_SCHEDULE_UI_DEMO=1 to serve local Studio with fake DP backlog issues")
	}
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "true")
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	now := time.Now().UTC()
	if err := st.PutProject(domain.Project{
		ID: "dp", Key: "DP", Name: "DemoDNS", Description: "本地预分诊验收", Color: "#3867f4",
		WorkflowID: "demodns-feature-dev", OwnerID: 1,
		Members:   []domain.ProjectMember{{UserID: 1, Role: "maintainer"}},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	for _, wf := range []domain.WorkflowDefinition{
		{ID: "demodns-issue-fix", Name: "Issue 修复", ProjectID: "dp", Status: "published", SandboxProfileID: "test-native", Version: 1, Nodes: []domain.WorkflowNode{{ID: "work", Name: "处理", Type: "approval"}}},
		{ID: "demodns-feature-dev", Name: "功能开发", ProjectID: "dp", Status: "published", SandboxProfileID: "test-native", Version: 1, Nodes: []domain.WorkflowNode{{ID: "work", Name: "处理", Type: "approval"}}},
	} {
		if err := st.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.PutRepository(domain.Repository{
		ID: "repo-demodns", ProjectID: "dp", Name: "demodns", Provider: "gongfeng",
		GongfengProjectID: "demodns/demodns", DefaultBranch: "master",
	}); err != nil {
		t.Fatal(err)
	}
	issues := []domain.Issue{
		{ID: "iss-fix-unbound", ProjectID: "dp", Title: "demodns 解析失败：NXDOMAIN 误报", Status: "backlog", Kind: "issue", Source: "gongfeng", WorkflowID: "demodns-issue-fix", ExternalRef: &domain.ExternalRef{Source: "gongfeng", ExternalID: "1001", ExternalIID: 1}},
		{ID: "iss-fix-bound", ProjectID: "dp", Title: "demodns 缓存刷新超时", Status: "backlog", Kind: "issue", Source: "gongfeng", WorkflowID: "demodns-issue-fix", RepositoryID: "repo-demodns", RepositoryIDs: []string{"repo-demodns"}, ExternalRef: &domain.ExternalRef{Source: "gongfeng", ExternalID: "1002", ExternalIID: 2}},
		{ID: "tapd-feature", ProjectID: "dp", Title: "支持批量添加解析记录", Status: "backlog", Kind: "requirement", Source: "tapd", ExternalRef: &domain.ExternalRef{Source: "tapd", ExternalID: "1024", ExternalType: "story"}},
		{ID: "tapd-low", ProjectID: "dp", Title: "下周同步一下文档", Status: "backlog", Kind: "requirement", Source: "tapd", ExternalRef: &domain.ExternalRef{Source: "tapd", ExternalID: "2048", ExternalType: "story"}},
		{ID: "iss-todo", ProjectID: "dp", Title: "已在 todo 不应被 backlog 扫描", Status: "todo", Kind: "issue", Source: "gongfeng", WorkflowID: "demodns-issue-fix", ExternalRef: &domain.ExternalRef{Source: "gongfeng", ExternalID: "1003", ExternalIID: 3}},
	}
	for _, issue := range issues {
		if err := st.PutIssue(issue); err != nil {
			t.Fatal(err)
		}
	}
	prompt := `你是项目 DP（projectId: dp）的需求预分诊助手。调用 issues_list，query={"status":"backlog","limit":50}，按 offset 翻页直到 hasMore=false。没有 backlog 则输出“无待处理需求”。对 source=gongfeng / kind=issue：确认 workflowId=demodns-issue-fix，仓库缺失时结合标题与 repositories_list 判断，仅高把握用 issues_save。不要 issues_dispatch。对 source=tapd：无 TAPD MCP 时跳过处理人同步，仓库与 LOOP 置信度不足则跳过。写操作只允许 issues_save，每轮最多 12 个。输出 Markdown 表格：需求编号 | 标题 | 来源 | 处理动作 | 置信度 | 说明。`
	if err := st.PutScheduleJob(domain.ScheduleJob{
		ID: "job-triage", Name: "DP backlog 需求预分诊", ProjectID: "dp", SkipDispatch: true,
		AssistantPrompt: prompt, AssistantModel: "default", Enabled: true, IntervalSec: 3600,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	if err := st.PutScheduleJob(domain.ScheduleJob{
		ID: "job-running-demo", Name: "模拟运行中（关页也不会停）", ProjectID: "dp", SkipDispatch: true,
		AssistantPrompt: "占位", AssistantModel: "default", Enabled: true, IntervalSec: 3600,
		LastRunAt: now, LastStatus: "running", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:18092")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	log.Printf("local Studio http://127.0.0.1:18092  project=dp  定时任务里可点「立即运行」")
	if err := http.Serve(ln, h); err != nil && !strings.Contains(err.Error(), "closed") {
		t.Fatal(err)
	}
}
