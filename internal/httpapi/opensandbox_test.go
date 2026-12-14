package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
)

func TestOpenSandboxRegistrationAndCloudRouting(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	const key = "test-only-nonsecret-loopforge-credential"
	for k, v := range map[string]string{"ENDPOINT": "https://cloud.invalid/v1", "API_KEY": key, "RUNNER_SERVER": "https://lf.invalid", "POOL": "test-a", "IMAGE": "lf/runner:test", "SIZE": "1", "TTL": "", "CPU": "", "MEMORY": ""} {
		t.Setenv("AGENTFLOW_OPENSANDBOX_"+k, v)
	}
	t.Setenv("AGENTFLOW_CLOUD_RUNNER_LABEL", "pool=osb")
	t.Setenv("AGENTFLOW_CLOUD_RUNNER_PROJECTS", "p1")
	t.Setenv("AGENTFLOW_LOCAL_EXECUTION", "false")
	t.Setenv("AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN", "")
	const id = "runner-osb-9876543210abcdef9876543210abcdef"
	// Independent wire-format fixture. The supplied runner ID, label, name and
	// concurrency intentionally disagree with the signed identity.
	msg := fmt.Sprintf("osb1.%s.%d", id, time.Now().Add(time.Minute).Unix())
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte("loopforge-runner-v1\x00test-a\x00pool=osb\x00https://lf.invalid\x00" + msg))
	ticket := msg + "." + hex.EncodeToString(mac.Sum(nil))
	register := func(token string, native bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		body := fmt.Sprintf(`{"runnerId":"runner-other","labels":["pool=external"],"name":"external","maxConcurrency":32,"os":"linux","arch":"amd64","version":%q,"nativeSandboxAvailable":%t}`, domain.RunnerVersionCodeBuddyEnterprise, native)
		req := httptest.NewRequest("POST", "/api/runners/register", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Bootstrap-Token", token)
		out := httptest.NewRecorder()
		f.h.ServeHTTP(out, req)
		if out.Code != want {
			t.Fatalf("register %d, want %d", out.Code, want)
		}
		return out
	}
	register(ticket+"x", true, 401)
	register(ticket, false, 422)
	out := register(ticket, true, 200)
	var auth struct {
		SessionToken string
		ExpiresAt    time.Time
	}
	if json.Unmarshal(out.Body.Bytes(), &auth) != nil || auth.SessionToken == "" || time.Until(auth.ExpiresAt) > 5*time.Minute {
		t.Fatal("missing or overlong session")
	}
	register(ticket, true, 409)
	record, ok := f.s.Runner(id)
	if !ok || record.OwnerUserID != 0 || record.Name != id || record.MaxConcurrency != 1 || len(record.Labels) != 1 || record.Labels[0] != "pool=osb" {
		t.Fatal("ticket constraints not enforced")
	}
	f.e.ConfigureCloudRunnerPool(engine.CloudRunnerPool{Label: "pool=osb", Projects: []string{"p1"}, Required: true})
	if got, err := f.e.ConversationCloudRunner("p1"); err != nil || got != id {
		t.Fatalf("cloud route=%q err=%v", got, err)
	}
	if got, err := f.e.ConversationCloudRunner("p2"); err != nil || got != "" {
		t.Fatal("routed outside project scope")
	}
	online, err := f.s.OnlinePoolIDs(t.Context(), []string{id})
	if err != nil || !online[id] {
		t.Fatal("missing registry presence", err)
	}
	req := httptest.NewRequest("POST", "/api/runners/heartbeat", strings.NewReader(`{"nativeSandboxAvailable":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+auth.SessionToken)
	out = httptest.NewRecorder()
	f.h.ServeHTTP(out, req)
	if out.Code != 200 {
		t.Fatalf("original session discarded after replay: %d", out.Code)
	}
	record, _ = f.s.Runner(id)
	if record.SessionExpiresAt == nil || time.Until(*record.SessionExpiresAt) > 5*time.Minute {
		t.Fatal("heartbeat exceeded session budget")
	}

	if err := f.s.DeregisterRunner(id, time.Now()); err != nil {
		t.Fatal(err)
	}
	register(ticket, true, 409)
	if presence, err := f.s.OnlinePoolIDs(t.Context(), []string{id}); err != nil || len(presence) != 0 {
		t.Fatal("consumed enrollment was revived", err)
	}
}
