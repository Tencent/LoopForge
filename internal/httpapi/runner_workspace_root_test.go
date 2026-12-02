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

func TestRunnerWorkspaceRootSettingsOnlyForOwner(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	const onlineID = "owns-workspace-root"
	for _, runner := range []domain.Runner{
		{ID: onlineID, OwnerUserID: f.user.ID, RunnerVersion: domain.RunnerVersionWorkspaceRootSettings, Status: domain.RunnerStatusOnline},
		{ID: "old-runner", OwnerUserID: f.user.ID, RunnerVersion: domain.RunnerVersionPrivilegedSandbox, Status: domain.RunnerStatusOnline},
		{ID: "offline-runner", OwnerUserID: f.user.ID, RunnerVersion: domain.RunnerVersionWorkspaceRootSettings, Status: domain.RunnerStatusOffline},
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
		path := "/Volumes/Old workspace"
		for message := range conn.send {
			request := message.WorkspaceRequest
			if request.Operation != domain.RunnerWorkspaceOperationRootSettings {
				t.Errorf("unexpected operation %q", request.Operation)
			}
			if request.WorkspaceRootOwnerID != 0 {
				t.Error("owner check was forwarded to the Runner")
			}
			if settings := request.WorkspaceRootSettings; settings != nil {
				path = settings.Path
				if len(settings.AllowedRoots) != 0 {
					t.Error("allowlist from remote caller was forwarded to the Runner")
				}
			}
			payload, _ := json.Marshal(domain.RunnerWorkspaceRootSettings{Path: path, AllowedRoots: []string{"/Volumes"}})
			hub.resolveWorkspace(conn, message.RequestID, domain.RunnerWorkspaceResponse{Status: http.StatusOK, Payload: payload})
		}
	}()
	t.Cleanup(func() { close(conn.send); <-done })
	router := gin.New()
	router.GET("/api/runners/:id/workspace-root", h.runnerWorkspaceRoot)
	router.PUT("/api/runners/:id/workspace-root", h.runnerWorkspaceRoot)
	other := domain.User{ID: f.user.ID + 1, LoginName: "another-member"}
	for _, tc := range []struct {
		runner, method string
		user           domain.User
		status         int
		path           string
	}{
		{onlineID, http.MethodGet, other, http.StatusForbidden, ""},
		{onlineID, http.MethodPut, other, http.StatusForbidden, ""},
		{onlineID, http.MethodGet, f.user, http.StatusOK, "/Volumes/Old workspace"},
		{onlineID, http.MethodPut, f.user, http.StatusOK, "/Volumes/New workspace"},
		{"old-runner", http.MethodGet, f.user, http.StatusConflict, ""},
		{"offline-runner", http.MethodGet, f.user, http.StatusServiceUnavailable, ""},
	} {
		req := httptest.NewRequest(tc.method, "/api/runners/"+tc.runner+"/workspace-root", strings.NewReader(`{"path":"/Volumes/New workspace","allowedRoots":["/tmp"]}`))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, authedRequest(t, req, tc.user))
		if rec.Code != tc.status {
			t.Fatalf("%s %s: got %d, want %d: %s", tc.method, tc.runner, rec.Code, tc.status, rec.Body)
		}
		var settings domain.RunnerWorkspaceRootSettings
		if err := json.Unmarshal(rec.Body.Bytes(), &settings); err != nil || settings.Path != tc.path {
			t.Fatalf("%s %s: path %q, want %q: %s", tc.method, tc.runner, settings.Path, tc.path, rec.Body)
		}
		if tc.status == http.StatusOK && (len(settings.AllowedRoots) != 1 || settings.AllowedRoots[0] != "/Volumes") {
			t.Fatalf("owner's allowlist: %s", rec.Body)
		}
		if tc.status != http.StatusOK && len(settings.AllowedRoots) != 0 {
			t.Fatalf("unauthorized allowlist disclosure: %s", rec.Body)
		}
	}
}
