package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestRunnerNameOwnerCanRenameAndKeepNameAfterRenewal(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	// Fork: reusing a runner id needs the session it already holds
	// (runnerSessionProofHeader), so renewal passes the first session.
	register := func(id, name, proof string) (string, string) {
		t.Helper()
		bind := cvBRequest(t, f, http.MethodPost, "/api/runners/bind-codes", nil, true)
		var issued struct{ Code string }
		if err := json.Unmarshal(bind.Body.Bytes(), &issued); err != nil || bind.Code != http.StatusOK || issued.Code == "" {
			t.Fatalf("issue bind code: %d %s", bind.Code, bind.Body)
		}
		headers := map[string]string{"X-Bootstrap-Token": issued.Code}
		if proof != "" {
			headers[runnerSessionProofHeader] = proof
		}
		rec := requestWithHeaders(t, f.h, http.MethodPost, "/api/runners/register", map[string]string{
			"runnerId": id, "name": name,
		}, headers)
		var result struct{ RunnerID, SessionToken string }
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || rec.Code != http.StatusOK || result.RunnerID == "" || result.SessionToken == "" {
			t.Fatalf("register: %d %s", rec.Code, rec.Body)
		}
		return result.RunnerID, result.SessionToken
	}
	verifyList := func(id, name string) {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodGet, "/api/runners?mine=1", nil, true)
		var runners []domain.Runner
		if err := json.Unmarshal(rec.Body.Bytes(), &runners); err != nil || rec.Code != http.StatusOK || len(runners) != 1 || runners[0].ID != id || runners[0].Name != name {
			t.Fatalf("listing should show %q as %q: %d %s", id, name, rec.Code, rec.Body)
		}
	}
	runnerID, firstSession := register("", "original-host", "")
	verifyList(runnerID, "original-host")
	renewedID, session := register(runnerID, "updated-host", firstSession)
	if renewedID != runnerID {
		t.Fatalf("renewal changed runner ID to %s", renewedID)
	}
	verifyList(runnerID, "updated-host")
	if rec := requestWithHeaders(t, f.h, http.MethodPost, "/runners/disconnect", nil, map[string]string{"Authorization": "Bearer " + session}); rec.Code != http.StatusOK {
		t.Fatalf("disconnect before offline edit: %d %s", rec.Code, rec.Body)
	}
	path := "/api/runners/" + runnerID + "/name"
	for _, name := range []string{"   ", "two\nlines", strings.Repeat("机", 121)} {
		if rec := cvBRequest(t, f, http.MethodPut, path, map[string]string{"name": name}, true); rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid name %q: %d %s", name, rec.Code, rec.Body)
		}
	}
	verifyList(runnerID, "updated-host")
	const displayName = "构建机器 🖥️"
	for _, name := range []string{"  " + displayName + "  ", displayName} {
		rec := cvBRequest(t, f, http.MethodPut, path, map[string]string{"name": name}, true)
		var renamed struct{ Name string }
		if err := json.Unmarshal(rec.Body.Bytes(), &renamed); err != nil || rec.Code != http.StatusOK || renamed.Name != displayName {
			t.Fatalf("rename: %d %s", rec.Code, rec.Body)
		}
	}
	verifyList(runnerID, displayName)
	renewedID, session = register(runnerID, "third-host", session)
	if renewedID != runnerID {
		t.Fatalf("renewal changed renamed runner ID to %s", renewedID)
	}
	if rec := requestWithHeaders(t, f.h, http.MethodPost, "/runners/heartbeat", map[string]string{"version": "1.0.0"}, map[string]string{"Authorization": "Bearer " + session}); rec.Code != http.StatusOK {
		t.Fatalf("heartbeat after rename: %d %s", rec.Code, rec.Body)
	}
	verifyList(runnerID, displayName)
}

func TestRunnerNameRejectsNonOwner(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	const runnerID = "rename-owner-machine"
	if err := f.s.PutRunner(domain.Runner{ID: runnerID, Name: "Owner laptop", OwnerUserID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	foreign := f
	foreign.user = domain.User{ID: 32, LoginName: "another-owner"}
	if err := f.s.PutUser(foreign.user); err != nil {
		t.Fatal(err)
	}
	platformID, _ := registerTestRunner(t, f.h)
	name := map[string]string{"name": "Another name"}
	for _, c := range []struct {
		id     string
		actor  cvBHTTPFixture
		authed bool
		status int
	}{
		{runnerID, f, false, http.StatusUnauthorized},
		{runnerID, foreign, true, http.StatusForbidden},
		{platformID, f, true, http.StatusForbidden},
		{"missing", f, true, http.StatusNotFound},
	} {
		rec := cvBRequest(t, c.actor, http.MethodPut, "/api/runners/"+c.id+"/name", name, c.authed)
		if rec.Code != c.status {
			t.Fatalf("rename %s (authenticated=%t): got %d, want %d, %s", c.id, c.authed, rec.Code, c.status, rec.Body)
		}
	}
	if runner, found := f.s.Runner(runnerID); !found || runner.Name != "Owner laptop" {
		t.Fatalf("unauthorized rename changed the runner: %+v", runner)
	}
}
