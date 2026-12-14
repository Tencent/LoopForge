package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"agentflow/internal/domain"
	"github.com/gin-gonic/gin"
)

// Legacy assistant tasks follow the schedule-job rule: once their project is
// deleted they can be edited, turned off or deleted, but not turned on or run
// until the project is restored.
func TestAssistantTaskOfDeletedProjectCannotBeEnabledOrRun(t *testing.T) {
	st := cvAStore(t)
	_ = st.PutProject(domain.Project{ID: "task-gone", Name: "Gone"})
	_ = st.PutUser(domain.User{LoginName: "task-gone-user", CodeBuddyAPIKey: "secret"})
	user, _ := st.UserByLoginName("task-gone-user")
	h := &assistantHandlers{deps: &deps{repo: st}}
	put := func(body string) int {
		t.Helper()
		c, rec := cvAContext(t, http.MethodPut, "/api/assistant/tasks", body, &user)
		h.putTask(c)
		return rec.Code
	}
	run := func() int {
		t.Helper()
		c, rec := cvAContext(t, http.MethodPost, "/api/assistant/tasks/gone-job/run", "", &user)
		c.Params = gin.Params{{Key: "id", Value: "gone-job"}}
		h.runTaskNow(c)
		return rec.Code
	}
	const disabled = `{"id":"gone-job","name":"job","prompt":"do it","projectId":"task-gone","intervalSec":3600}`
	const enabled = `{"id":"gone-job","name":"job","prompt":"do it","projectId":"task-gone","intervalSec":3600,"enabled":true}`
	if code := put(disabled); code != http.StatusOK {
		t.Fatalf("create = %d", code)
	}
	now := time.Now().UTC()
	if err := st.SetProjectArchived("task-gone", &now, 0); err != nil {
		t.Fatal(err)
	}

	if code := put(enabled); code != http.StatusConflict {
		t.Fatalf("enable on deleted project = %d", code)
	}
	if task, _ := loadAssistantTask(st, user.ID, "gone-job"); task.Enabled {
		t.Fatal("deleted project's task was enabled")
	}
	if code := run(); code != http.StatusConflict {
		t.Fatalf("run on deleted project = %d", code)
	}
	if code := put(`{"id":"gone-job","name":"renamed","prompt":"do it","projectId":"task-gone","intervalSec":3600}`); code != http.StatusOK {
		t.Fatalf("edit disabled task = %d", code)
	}
	if task, _ := loadAssistantTask(st, user.ID, "gone-job"); task.Name != "renamed" {
		t.Fatalf("edit not saved: %+v", task)
	}

	if err := st.SetProjectArchived("task-gone", nil, 0); err != nil {
		t.Fatal(err)
	}
	if code := put(enabled); code != http.StatusOK {
		t.Fatalf("enable after restore = %d", code)
	}
	h.generate = func(context.Context, string, domain.User) (string, error) { return "ok", nil }
	if code := run(); code != http.StatusAccepted {
		t.Fatalf("run after restore = %d", code)
	}
	// Wait for the background run so it does not outlive the test store.
	deadline := time.Now().Add(5 * time.Second)
	for {
		if task, _ := loadAssistantTask(st, user.ID, "gone-job"); task.LastStatus == "ok" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("restored project's task did not run")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
