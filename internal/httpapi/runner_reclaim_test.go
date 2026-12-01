package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// reclaimUserToken issues a personal API token, the user credential a runner
// registers with.
func reclaimUserToken(t *testing.T, f cvBHTTPFixture, userID int64) string {
	t.Helper()
	plain, err := newAPIToken()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(plain))
	if err := f.s.PutAPIToken(domain.APIToken{ID: "tok-" + randomID(), UserID: userID, Name: "runner", TokenHash: hex.EncodeToString(sum[:])}); err != nil {
		t.Fatal(err)
	}
	return plain
}

// reclaimRegister posts a registration and returns the issued id and session.
func reclaimRegister(t *testing.T, f cvBHTTPFixture, credential, runnerID, proof string) (string, string) {
	t.Helper()
	body := map[string]any{"name": "mac", "os": "darwin", "arch": "arm64", "maxConcurrency": 1}
	if runnerID != "" {
		body["runnerId"] = runnerID
	}
	headers := map[string]string{"X-Bootstrap-Token": credential}
	if strings.HasPrefix(credential, "afp_") {
		headers = map[string]string{"Authorization": "Bearer " + credential}
	}
	if proof != "" {
		headers[runnerSessionProofHeader] = proof
	}
	rec := requestWithHeaders(t, f.h, http.MethodPost, "/api/runners/register", body, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("register: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		RunnerID     string `json:"runnerId"`
		SessionToken string `json:"sessionToken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.RunnerID == "" || out.SessionToken == "" {
		t.Fatalf("register response: %s", rec.Body.String())
	}
	return out.RunnerID, out.SessionToken
}

func reclaimHeartbeat(t *testing.T, f cvBHTTPFixture, session string) int {
	t.Helper()
	return requestWithHeaders(t, f.h, http.MethodPost, "/api/runners/heartbeat", map[string]any{"status": "idle"},
		map[string]string{"Authorization": "Bearer " + session}).Code
}

func setRunnerSessionExpiry(t *testing.T, f cvBHTTPFixture, id string, at time.Time) {
	t.Helper()
	runner, _ := f.s.Runner(id)
	runner.SessionExpiresAt = &at
	if err := f.s.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
}

func TestRunnerRegisterCannotTakeOverAnotherUsersRunner(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	t.Setenv("AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN", "boot-secret")
	if err := f.s.PutUser(domain.User{ID: 77, LoginName: "bob"}); err != nil {
		t.Fatal(err)
	}
	alice, bob := reclaimUserToken(t, f, f.user.ID), reclaimUserToken(t, f, 77)
	id, session := reclaimRegister(t, f, alice, "", "")

	for name, c := range map[string]struct{ credential, proof string }{
		"other user without proof":        {bob, ""},
		"other user with a valid proof":   {bob, session},
		"bootstrap token on owned runner": {"boot-secret", session},
		"same user with a wrong proof":    {alice, "ars_wrong"},
	} {
		if got, _ := reclaimRegister(t, f, c.credential, id, c.proof); got == id {
			t.Fatalf("%s: reused runner id %s", name, id)
		}
	}
	if runner, _ := f.s.Runner(id); runner.OwnerUserID != f.user.ID {
		t.Fatalf("owner changed to %d", runner.OwnerUserID)
	}
	if code := reclaimHeartbeat(t, f, session); code != http.StatusOK {
		t.Fatalf("original session heartbeat = %d, want 200", code)
	}
}

func TestRunnerRegisterReclaimsWithSessionProof(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	t.Setenv("AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN", "boot-secret")
	alice := reclaimUserToken(t, f, f.user.ID)

	// A user-owned machine re-registering with its held session keeps its id.
	id, session := reclaimRegister(t, f, alice, "", "")
	got, rotated := reclaimRegister(t, f, alice, id, session)
	if got != id {
		t.Fatalf("reclaim got %s, want %s", got, id)
	}
	if reclaimHeartbeat(t, f, session) != http.StatusUnauthorized || reclaimHeartbeat(t, f, rotated) != http.StatusOK {
		t.Fatal("reclaim must rotate the session")
	}
	if runner, _ := f.s.Runner(id); runner.OwnerUserID != f.user.ID {
		t.Fatalf("owner = %d", runner.OwnerUserID)
	}

	// A shared bootstrap machine (owner 0) reclaims with the same token.
	sharedID, sharedSession := reclaimRegister(t, f, "boot-secret", "", "")
	if got, _ := reclaimRegister(t, f, "boot-secret", sharedID, sharedSession); got != sharedID {
		t.Fatalf("shared reclaim got %s, want %s", got, sharedID)
	}
	// A user cannot claim a shared machine, even holding its session.
	sharedID, sharedSession = reclaimRegister(t, f, "boot-secret", "", "")
	if got, _ := reclaimRegister(t, f, alice, sharedID, sharedSession); got == sharedID {
		t.Fatal("user claimed a shared runner")
	}
	if runner, _ := f.s.Runner(sharedID); runner.OwnerUserID != 0 {
		t.Fatalf("shared runner owner = %d", runner.OwnerUserID)
	}
}

func TestRunnerRegisterReclaimGraceAndLegacyRunners(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	t.Setenv("AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN", "")
	alice := reclaimUserToken(t, f, f.user.ID)

	// Expired within the grace period: reclaimed.
	id, session := reclaimRegister(t, f, alice, "", "")
	setRunnerSessionExpiry(t, f, id, time.Now().Add(-time.Hour))
	if got, _ := reclaimRegister(t, f, alice, id, session); got != id {
		t.Fatalf("within grace got %s, want %s", got, id)
	}

	// Expired beyond the grace period: a new machine id.
	id, session = reclaimRegister(t, f, alice, "", "")
	setRunnerSessionExpiry(t, f, id, time.Now().Add(-runnerSessionReclaimGrace-time.Hour))
	if got, _ := reclaimRegister(t, f, alice, id, session); got == id {
		t.Fatal("reclaimed beyond grace")
	}

	// A legacy runner sends no proof: it registers as a new machine and the
	// old record keeps its owner and session untouched.
	id, session = reclaimRegister(t, f, alice, "", "")
	got, fresh := reclaimRegister(t, f, alice, id, "")
	if got == id {
		t.Fatal("legacy reregister reused id without proof")
	}
	if reclaimHeartbeat(t, f, fresh) != http.StatusOK || reclaimHeartbeat(t, f, session) != http.StatusOK {
		t.Fatal("both the new and the untouched old session should work")
	}
	if runner, _ := f.s.Runner(id); runner.OwnerUserID != f.user.ID {
		t.Fatalf("old record owner = %d", runner.OwnerUserID)
	}
}

// Two registrations racing with the same session proof: the CAS lets exactly
// one keep the id; the other is registered as a new machine.
func TestRunnerRegisterConcurrentReclaimHasOneWinner(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	alice := reclaimUserToken(t, f, f.user.ID)
	for round := 0; round < 5; round++ {
		id, session := reclaimRegister(t, f, alice, "", "")
		const racers = 4
		got := make(chan string, racers)
		var start sync.WaitGroup
		start.Add(1)
		for i := 0; i < racers; i++ {
			go func() {
				start.Wait()
				rec := requestWithHeaders(t, f.h, http.MethodPost, "/api/runners/register",
					map[string]any{"runnerId": id, "name": "mac", "maxConcurrency": 1},
					map[string]string{"Authorization": "Bearer " + alice, runnerSessionProofHeader: session})
				var out struct {
					RunnerID string `json:"runnerId"`
				}
				_ = json.Unmarshal(rec.Body.Bytes(), &out)
				got <- out.RunnerID
			}()
		}
		start.Done()
		winners := 0
		for i := 0; i < racers; i++ {
			switch rid := <-got; {
			case rid == id:
				winners++
			case rid == "":
				t.Fatal("a racing registration failed")
			}
		}
		if winners != 1 {
			t.Fatalf("round %d: %d registrations reused %s, want exactly 1", round, winners, id)
		}
	}
}

func TestRunnerRemovePlatformAdminMayRemoveAnyOfflineRunner(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	t.Setenv("AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN", "boot-secret")
	bob := domain.User{ID: 77, LoginName: "bob"}
	if err := f.s.PutUser(bob); err != nil {
		t.Fatal(err)
	}
	owned, _ := reclaimRegister(t, f, reclaimUserToken(t, f, f.user.ID), "", "")
	shared, _ := reclaimRegister(t, f, "boot-secret", "", "")
	online, _ := reclaimRegister(t, f, "boot-secret", "", "")
	now := time.Now().UTC()
	for _, id := range []string{owned, shared} {
		if err := f.s.MarkRunnerOffline(id, now); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(user domain.User, id string) int {
		req := httptest.NewRequest(http.MethodDelete, "/api/runners/"+id, nil)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, authedRequest(t, req, user))
		return rec.Code
	}
	// A member may not remove another user's or a shared machine.
	if code := remove(bob, owned); code != http.StatusForbidden {
		t.Fatalf("member removing another user's runner = %d, want 403", code)
	}
	if code := remove(bob, shared); code != http.StatusForbidden {
		t.Fatalf("member removing a shared runner = %d, want 403", code)
	}
	if _, err := f.s.GrantPlatformAdmin(bob.LoginName); err != nil {
		t.Fatal(err)
	}
	// An admin still cannot remove an online machine.
	if code := remove(bob, online); code != http.StatusConflict {
		t.Fatalf("admin removing an online runner = %d, want 409", code)
	}
	for _, id := range []string{owned, shared} {
		if code := remove(bob, id); code != http.StatusOK {
			t.Fatalf("admin removing %s = %d, want 200", id, code)
		}
		if _, ok := f.s.Runner(id); ok {
			t.Fatalf("runner %s still present after admin removal", id)
		}
	}
}
