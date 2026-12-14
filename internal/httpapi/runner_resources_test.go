package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"github.com/gin-gonic/gin"
)

func TestRunnerResourcesFenceAndAudit(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	const machine = "runner-resource"
	r := domain.Runner{ID: machine, OwnerUserID: f.user.ID, Status: domain.RunnerStatusOnline}
	if err := f.s.PutRunner(r); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{ID: "run-inventory", Status: "running", ExecutionContext: domain.TelemetryContext{ExecutionRunnerID: machine, ExecutionMode: domain.ExecutionModeRunner}}
	if err := f.s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	run, _ = f.s.RunState(run.ID)
	task := domain.RunnerTask{ID: "rt-resource", Provider: "terminal", RunnerID: machine, RunID: run.ID, Status: domain.RunnerTaskQueued}
	if err := f.s.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	hub := newRunnerControlHub()
	conn := &runnerControlConn{runnerID: machine, ownerUserID: f.user.ID, send: make(chan runnerControlMessage, 1), done: make(chan struct{})}
	hub.conns[machine] = conn
	h := &runnersHandlers{deps: &deps{repo: f.s}, runnerControls: hub}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for msg := range conn.send {
			req := msg.WorkspaceRequest
			if req.Operation != domain.RunnerWorkspaceOperationResources || req.Resources == nil {
				t.Error("unexpected request")
				return
			}
			payload := []byte("true")
			if req.Resources.Release == "" {
				payload, _ = json.Marshal(domain.MachineUsage{At: time.Now(), Workspaces: []domain.WorkspaceUsage{{RunID: run.ID, Containers: []domain.ContainerUsage{{ID: "test"}}}}})
			}
			hub.resolveWorkspace(conn, msg.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: payload})
		}
	}()
	t.Cleanup(func() { close(conn.send); <-done })
	router := gin.New()
	router.GET("/api/runners/:id/resources", h.runnerResources)
	router.POST("/api/runners/:id/resources", h.runnerResources)
	call := func(user domain.User, action string, status int) string {
		t.Helper()
		body, _ := json.Marshal(resourceAction{RunID: run.ID, Revision: run.Revision, Action: action, IDs: []string{"test"}})
		method := http.MethodGet
		if action != "" {
			method = http.MethodPost
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/runners/"+machine+"/resources", strings.NewReader(string(body)))
		router.ServeHTTP(rec, authedRequest(t, req, user))
		if rec.Code != status {
			t.Fatalf("want %d, got %d: %s", status, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	other := domain.User{ID: f.user.ID + 1, LoginName: "another-member"}
	call(other, "", 403)
	call(other, "release", 403)
	if result := call(f.user, "", 200); !strings.Contains(result, `"task":"queued"`) || !strings.Contains(result, `"release":true`) {
		t.Fatal(result)
	}
	call(f.user, "release", 200)
	events, err := f.s.ResourceEvents(machine, f.user.ID)
	if err != nil || len(events) != 1 || events[0].UserID != f.user.ID || events[0].Outcome != "completed" {
		t.Fatal(events, err)
	}
	task.Status = domain.RunnerTaskRunning
	if err = f.s.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	call(f.user, "release", 409)
}
