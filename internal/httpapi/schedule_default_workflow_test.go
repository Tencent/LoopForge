package httpapi

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func cr1991Fixture(t *testing.T) cvBHTTPFixture {
	t.Helper()
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "cvb-coverage-session-secret")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	user, ok := s.User(1)
	if !ok {
		t.Fatal("OpenTest user 1 missing")
	}
	e := engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	return cvBHTTPFixture{h: New(s, e, tracker.NewService(), "", ""), s: s, e: e, user: user}
}

// 复审场景：5 条 todo 需求，触发任务用任务默认 LOOP（未开启使用需求自身
// LOOP），MaxDispatch=1，默认 LOOP 被删除后 RunNow。任务应在第一次失败后
// 中止，错误指向任务配置，不产生 5 条 blocked 需求。
func TestScheduleRunAbortsWhenTheDefaultWorkflowIsGone(t *testing.T) {
	f := cr1991Fixture(t)
	for _, id := range []string{"r1", "r2", "r3", "r4", "r5"} {
		if err := f.s.PutIssue(domain.Issue{ID: id, ProjectID: "platform", Status: "todo", Title: "需求-" + id}); err != nil {
			t.Fatal(err)
		}
	}
	job := domain.ScheduleJob{ID: "job", Name: "触发", ProjectID: "platform", WorkflowID: "default-wf", MaxDispatch: 1, IssueStatuses: []string{"todo"}, Enabled: true}
	if err := f.s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	rec := cvBRequest(t, f, http.MethodPost, "/api/schedule-jobs/job/run", nil, true)
	if rec.Code != http.StatusAccepted && rec.Code != http.StatusOK {
		t.Fatalf("run: %d %s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		got, _ := f.s.ScheduleJob("job")
		if got.LastStatus != "running" && got.LastStatus != "" {
			if got.LastStatus == "failed" || got.LastStatus == "success" || got.LastStatus == "waiting" {
				t.Logf("status=%s pulled=%d dispatched=%d error=%q", got.LastStatus, got.LastPulled, got.LastDispatched, got.LastError)
				if got.LastStatus != "failed" || !strings.Contains(got.LastError, "默认 LOOP") {
					t.Fatalf("unexpected job result: %+v", got)
				}
				blocked, tasked := 0, []string{}
				for _, id := range []string{"r1", "r2", "r3", "r4", "r5"} {
					issue, _ := f.s.Issue(id)
					if issue.Status == "blocked" {
						blocked++
					}
					if f.s.IssueHasTask(id) {
						tasked = append(tasked, id)
					}
				}
				if blocked != 0 {
					t.Fatalf("%d issues were blocked by a task-level configuration error", blocked)
				}
				if len(tasked) > 1 {
					t.Fatalf("dispatched to %v after the task-level failure; want at most the first attempt", tasked)
				}
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish: %+v", got)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
