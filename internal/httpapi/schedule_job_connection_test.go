package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// scheduleJobConnectionFixture builds a project owner with two connections of
// the same CLI, so a job can name one and mean it.
func scheduleJobConnectionFixture(t *testing.T) (*scheduleHandlers, *assistantHandlers, domain.User) {
	t.Helper()
	h, user := scheduledConnectionOwnerFixture(t)
	return &scheduleHandlers{deps: h.deps}, h, user
}

func putScheduleJob(t *testing.T, h *scheduleHandlers, body string, user *domain.User) int {
	t.Helper()
	c, rec := cvAContext(t, http.MethodPut, "/api/schedule-jobs", body, user)
	h.scheduleJobs(c)
	return rec.Code
}

// A Studio AI job keeps the connection it was saved with, the same as the
// assistant task form: the schedule form sends both fields and the run must see
// both, or the 3am run falls back to whatever key is default that night.
func TestScheduleJobStoresTheAssistantConnection(t *testing.T) {
	h, _, user := scheduleJobConnectionFixture(t)
	code := putScheduleJob(t, h, `{"id":"nightly","name":"巡检","projectId":"task-conn-home","intervalSec":3600,"skipDispatch":true,"assistantPrompt":"跑一遍","assistantModel":"opencode:mock-model-b","assistantConnection":"mock B"}`, &user)
	if code != http.StatusOK {
		t.Fatalf("put job = %d", code)
	}
	stored, ok := h.repo.ScheduleJob("nightly")
	if !ok {
		t.Fatal("job not stored")
	}
	if stored.AssistantConnection != "mock B" {
		t.Fatalf("stored connection = %q, want mock B", stored.AssistantConnection)
	}
	if stored.RunAsUserID != user.ID {
		t.Fatalf("run-as user = %d, want %d", stored.RunAsUserID, user.ID)
	}
}

// The identity is checked when the job is saved, with the same sentence the
// chat uses, so a deleted name never becomes a silently repointed schedule.
func TestScheduleJobRefusesADeletedAssistantConnection(t *testing.T) {
	h, _, user := scheduleJobConnectionFixture(t)
	c, rec := cvAContext(t, http.MethodPut, "/api/schedule-jobs",
		`{"id":"stale","name":"巡检","projectId":"task-conn-home","intervalSec":3600,"skipDispatch":true,"assistantPrompt":"跑一遍","assistantModel":"opencode:mock-model-b","assistantConnection":"已删除"}`, &user)
	h.scheduleJobs(c)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "连接「已删除」不在你的个人配置里") {
		t.Fatalf("put job = %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := h.repo.ScheduleJob("stale"); ok {
		t.Fatal("a job with a deleted connection was stored")
	}
}

// A trigger job runs a LOOP, not a model, so it carries no model and no
// connection; the form may still send the stale pair, and the save drops both.
func TestTriggerScheduleJobDropsTheConnection(t *testing.T) {
	h, _, user := scheduleJobConnectionFixture(t)
	if err := h.repo.PutWorkflow(domain.WorkflowDefinition{ID: "wf-conn", Name: "巡检 LOOP", ProjectID: "task-conn-home"}); err != nil {
		t.Fatal(err)
	}
	code := putScheduleJob(t, h, `{"id":"trigger","name":"触发","projectId":"task-conn-home","intervalSec":3600,"workflowId":"wf-conn","assistantModel":"opencode:mock-model-b","assistantConnection":"mock B"}`, &user)
	if code != http.StatusOK {
		t.Fatalf("put trigger job = %d", code)
	}
	stored, ok := h.repo.ScheduleJob("trigger")
	if !ok {
		t.Fatal("trigger job not stored")
	}
	if stored.AssistantConnection != "" || stored.AssistantModel != "" {
		t.Fatalf("trigger job kept a model or connection: %+v", stored)
	}
}

// The run hands the job's connection to the turn, so a name that disappeared
// fails the run with the chat's sentence instead of spending another key.
func TestScheduleJobRunRefusesADeletedAssistantConnection(t *testing.T) {
	_, h, user := scheduleJobConnectionFixture(t)
	_, _, err := h.runScheduleJobPrompt(domain.ScheduleJob{
		ID: "gone", Name: "巡检", ProjectID: "task-conn-home", SkipDispatch: true,
		AssistantPrompt: "跑一遍", AssistantModel: "opencode:mock-model-b",
		AssistantConnection: "已删除", RunAsUserID: user.ID,
	})
	if err == nil || !strings.Contains(err.Error(), "连接「已删除」不在你的个人配置里") {
		t.Fatalf("run error = %v, want the deleted-connection sentence", err)
	}
}
