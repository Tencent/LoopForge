package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"agentflow/internal/domain"
)

func scheduledConnectionOwnerFixture(t *testing.T) (*assistantHandlers, domain.User) {
	t.Helper()
	st := cvAStore(t)
	// The legacy map only exists so PutUser writes the config row; the
	// connection list is what the task resolves against.
	if err := st.PutUser(domain.User{
		LoginName: "task-connection-owner",
		AgentCLICredentials: map[string]domain.AgentCLICredential{
			"opencode": {APIKey: "mock-a", BaseURL: "http://127.0.0.1:18766/v1"},
		},
		AgentCLIConnections: map[string][]domain.AgentCLIConnection{
			"opencode": {
				{ID: "mock A", Name: "mock A", Default: true, APIKey: "mock-a", BaseURL: "http://127.0.0.1:18766/v1"},
				{ID: "mock B", Name: "mock B", APIKey: "mock-b", BaseURL: "http://127.0.0.1:18766/v1"},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	user, _ := st.UserByLoginName("task-connection-owner")
	if err := st.PutProject(domain.Project{ID: "task-conn-home", Name: "Home", OwnerID: user.ID}); err != nil {
		t.Fatal(err)
	}
	return &assistantHandlers{deps: &deps{repo: st}}, user
}

// A job saved with a connection keeps it, so the nightly run bills the account
// the owner picked while nobody is watching.
func TestPutAssistantTaskStoresTheConnection(t *testing.T) {
	h, user := scheduledConnectionOwnerFixture(t)
	c, rec := cvAContext(t, http.MethodPut, "/api/assistant/tasks",
		`{"id":"nightly","name":"巡检","prompt":"跑一遍","projectId":"task-conn-home","intervalSec":3600,"model":"opencode:mock-model-b","connection":"mock B"}`, &user)
	h.putTask(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("put = %d %s", rec.Code, rec.Body.String())
	}
	stored, err := loadAssistantTask(h.repo, user.ID, "nightly")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Connection != "mock B" {
		t.Fatalf("stored connection = %q, want mock B", stored.Connection)
	}
}

// The name is an identity, so a deleted one is refused at save time instead of
// moving the bill at the next run.
func TestPutAssistantTaskRefusesDeletedConnections(t *testing.T) {
	h, user := scheduledConnectionOwnerFixture(t)
	c, rec := cvAContext(t, http.MethodPut, "/api/assistant/tasks",
		`{"id":"stale","name":"巡检","prompt":"跑一遍","projectId":"task-conn-home","intervalSec":3600,"model":"opencode:mock-model-b","connection":"已删除"}`, &user)
	h.putTask(c)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "连接「已删除」不在你的个人配置里") {
		t.Fatalf("put = %d %s", rec.Code, rec.Body.String())
	}
}

// Running a job whose connection disappeared fails with the same sentence the
// chat shows; it never falls back to the default key.
func TestRunAssistantTaskNowRefusesDeletedConnections(t *testing.T) {
	h, user := scheduledConnectionOwnerFixture(t)
	if err := saveAssistantTask(h.repo, user.ID, assistantTask{
		ID: "gone", Name: "巡检", Prompt: "跑一遍", ProjectID: "task-conn-home",
		IntervalSec: 3600, Model: "opencode:mock-model-b", Connection: "已删除",
	}); err != nil {
		t.Fatal(err)
	}
	c, rec := cvAContext(t, http.MethodPost, "/api/assistant/tasks/gone/run", ``, &user)
	c.Params = gin.Params{{Key: "id", Value: "gone"}}
	h.runTaskNow(c)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "连接「已删除」不在你的个人配置里") {
		t.Fatalf("run = %d %s", rec.Code, rec.Body.String())
	}
}
