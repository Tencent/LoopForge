package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
)

func TestRunnerCLILoginAccessAndForwarding(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	const onlineID = "owns-cli-login"
	for _, runner := range []domain.Runner{
		{ID: onlineID, OwnerUserID: f.user.ID, Status: domain.RunnerStatusOnline},
		{ID: "offline-cli-login", OwnerUserID: f.user.ID, Status: domain.RunnerStatusOffline},
	} {
		if err := f.s.PutRunner(runner); err != nil {
			t.Fatal(err)
		}
	}

	hub := newRunnerControlHub()
	conn := &runnerControlConn{runnerID: onlineID, ownerUserID: f.user.ID, send: make(chan runnerControlMessage, 1), done: make(chan struct{})}
	hub.conns[onlineID] = conn
	h := &runnersHandlers{deps: &deps{repo: f.s}, runnerControls: hub}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for message := range conn.send {
			req := message.WorkspaceRequest
			if req.Operation != domain.RunnerWorkspaceOperationCLILogin {
				t.Errorf("unexpected operation %q", req.Operation)
			}
			if req.CLILoginOwnerID != 0 {
				t.Error("owner check leaked to Runner")
			}
			payload, _ := json.Marshal(map[string]any{"id": "sess-1", "exited": false})
			hub.resolveWorkspace(conn, message.RequestID, domain.RunnerWorkspaceResponse{Status: http.StatusOK, Payload: payload})
		}
	}()
	t.Cleanup(func() { close(conn.send); <-done })

	router := gin.New()
	router.POST("/api/runners/:id/cli-login", h.runnerCLILogin)
	other := domain.User{ID: f.user.ID + 1, LoginName: "other-member"}

	unauthReq := httptest.NewRequest(http.MethodPost, "/api/runners/"+onlineID+"/cli-login", strings.NewReader(`{"provider":"agy","operation":"open"}`))
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated: got %d, want 401", unauthRec.Code)
	}

	for _, tc := range []struct {
		name   string
		runner string
		user   domain.User
		body   string
		status int
	}{
		{"forbidden-non-owner", onlineID, other, `{"provider":"agy","operation":"open"}`, http.StatusForbidden},
		{"not-found", "missing-runner", f.user, `{"provider":"agy","operation":"open"}`, http.StatusNotFound},
		{"offline", "offline-cli-login", f.user, `{"provider":"agy","operation":"open"}`, http.StatusServiceUnavailable},
		{"bad-provider", onlineID, f.user, `{"provider":"bash","operation":"open"}`, http.StatusBadRequest},
		{"bad-op", onlineID, f.user, `{"provider":"agy","operation":"shell"}`, http.StatusBadRequest},
		{"valid-owner-open", onlineID, f.user, `{"provider":"agy","operation":"open"}`, http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/runners/"+tc.runner+"/cli-login", strings.NewReader(tc.body))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, authedRequest(t, req, tc.user))
		if rec.Code != tc.status {
			t.Fatalf("%s: got %d, want %d: %s", tc.name, rec.Code, tc.status, rec.Body)
		}
	}
}
