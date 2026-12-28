package repo

import (
	"reflect"
	"testing"

	"agentflow/internal/domain"
)

// AC-12 / AC-15 的引用识别：阻塞集合 = LOOP 显式绑定 ∪ 启用定时任务实际依赖（Q19）。
func TestSandboxReferencesScansBlockersAndDisplayOnly(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(s.PutProject(domain.Project{ID: "ref-proj", Name: "Ref project", OwnerID: 1}))
	box := domain.SandboxProfile{
		ID: "ref-box", Name: "Ref box", ProjectID: "ref-proj", Shared: true, Driver: domain.SandboxDriverDocker,
		Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20"},
	}
	check(s.PutSandbox(box))

	boundLoop := domain.WorkflowDefinition{ID: "ref-loop", Name: "绑定沙箱的 LOOP", ProjectID: "ref-proj", SandboxProfileID: "ref-box", Status: "draft"}
	check(s.PutWorkflow(boundLoop))
	autoLoop := domain.WorkflowDefinition{ID: "ref-auto", Name: "自动选沙箱的 LOOP", ProjectID: "ref-proj", AutoSelectSandbox: true, Status: "draft"}
	check(s.PutWorkflow(autoLoop))

	// 触发型定时任务：经 WorkflowID 关联显式绑定的 LOOP。
	trigger := domain.ScheduleJob{ID: "ref-trigger", Name: "触发任务", ProjectID: "ref-proj", Enabled: true, WorkflowID: "ref-loop", IntervalSec: 60}
	check(s.PutScheduleJob(trigger))
	// 触发 issue 工作流的任务与禁用任务都不是实际依赖。
	issueJob := domain.ScheduleJob{ID: "ref-issue", Name: "Issue 任务", ProjectID: "ref-proj", Enabled: true, WorkflowID: "ref-loop", UseIssueWorkflow: true, IntervalSec: 60}
	check(s.PutScheduleJob(issueJob))
	disabled := domain.ScheduleJob{ID: "ref-disabled", Name: "停用任务", ProjectID: "ref-proj", Enabled: false, WorkflowID: "ref-loop", IntervalSec: 60}
	check(s.PutScheduleJob(disabled))

	// 共享任务：经 SharedScheduleVersion 引用 LOOP（type=sop）。
	publisher := domain.ScheduleJob{ID: "ref-publisher", Name: "发布源任务", ProjectID: "ref-proj", SkipDispatch: true, AssistantPrompt: "start", IntervalSec: 60, References: []domain.AssistantReference{{Type: "sop", ID: "ref-loop"}}}
	check(s.PutScheduleJob(publisher))
	published, err := s.PublishSharedSchedule(publisher.ID, "ref-proj", domain.SharedScheduleVersion{
		Name: "共享任务", Prompt: "start", References: []domain.AssistantReference{{Type: "sop", ID: "ref-loop"}},
	}, 0)
	check(err)
	subscriber := domain.ScheduleJob{ID: "ref-subscriber", Name: "共享任务实例", ProjectID: "ref-proj", Enabled: true, SharedTaskID: published.ID, SharedTaskVersion: published.Version, AssistantPrompt: "start", IntervalSec: 60}
	check(s.PutScheduleJob(subscriber))

	// 仓库首选：仅展示，不阻塞。
	check(s.PutRepository(domain.Repository{ID: "ref-repo", ProjectID: "ref-proj", Name: "参考仓库", Provider: "github", CloneURL: "https://github.com/o/r.git", PreferredSandboxID: "ref-box", DefaultBranch: "main"}))

	refs, err := s.SandboxReferences("ref-box")
	if err != nil {
		t.Fatal(err)
	}
	wantLoops := []domain.SandboxLoopReference{{ID: "ref-loop", Name: "绑定沙箱的 LOOP", Shared: true}}
	if !reflect.DeepEqual(refs.Loops, wantLoops) {
		t.Fatalf("loops = %+v, want %+v", refs.Loops, wantLoops)
	}
	wantJobs := []domain.SandboxScheduleJobReference{
		{ID: "ref-subscriber", Name: "共享任务实例", Kind: "shared"},
		{ID: "ref-trigger", Name: "触发任务", Kind: "trigger"},
	}
	if !reflect.DeepEqual(refs.ScheduleJobs, wantJobs) {
		t.Fatalf("schedule jobs = %+v, want %+v", refs.ScheduleJobs, wantJobs)
	}
	wantRepos := []domain.SandboxRepositoryReference{{ID: "ref-repo", Name: "参考仓库"}}
	if !reflect.DeepEqual(refs.Repositories, wantRepos) {
		t.Fatalf("repositories = %+v, want %+v", refs.Repositories, wantRepos)
	}
	if refs.Total() != 4 || refs.BlockerCount() != 3 {
		t.Fatalf("totals = %d/%d, want 4/3", refs.Total(), refs.BlockerCount())
	}
}

// 解除阻塞依赖后引用随之消失：禁用任务不再是实际依赖。
func TestSandboxReferencesDropDisabledJobs(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(s.PutProject(domain.Project{ID: "drop-proj", Name: "Drop project", OwnerID: 1}))
	check(s.PutSandbox(domain.SandboxProfile{ID: "drop-box", Name: "Drop box", ProjectID: "drop-proj", Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20"}}))
	check(s.PutWorkflow(domain.WorkflowDefinition{ID: "drop-loop", Name: "Drop LOOP", ProjectID: "drop-proj", SandboxProfileID: "drop-box", Status: "draft"}))
	job := domain.ScheduleJob{ID: "drop-job", Name: "Drop job", ProjectID: "drop-proj", Enabled: true, WorkflowID: "drop-loop", IntervalSec: 60}
	check(s.PutScheduleJob(job))
	if _, err := s.DisableScheduleJob(job.ID, func(domain.ScheduleJob) bool { return true }); err != nil {
		t.Fatal(err)
	}
	refs, err := s.SandboxReferences("drop-box")
	if err != nil {
		t.Fatal(err)
	}
	if len(refs.ScheduleJobs) != 0 || refs.BlockerCount() != 1 {
		t.Fatalf("disabled jobs must stop being dependencies: %+v", refs)
	}
}

// 未知或无引用的沙箱返回空引用视图（AC-15 无引用可删）。
func TestSandboxReferencesEmptyForUnreferencedAsset(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.PutProject(domain.Project{ID: "empty-proj", Name: "Empty", OwnerID: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSandbox(domain.SandboxProfile{ID: "empty-box", Name: "Empty box", ProjectID: "empty-proj", Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20"}}); err != nil {
		t.Fatal(err)
	}
	refs, err := s.SandboxReferences("empty-box")
	if err != nil {
		t.Fatal(err)
	}
	if refs.Total() != 0 {
		t.Fatalf("unreferenced sandbox has references: %+v", refs)
	}
}
