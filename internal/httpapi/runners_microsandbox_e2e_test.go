package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestMicrosandboxEndToEndRecoveryNoGraceAndHoneypot(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	owner := f.user
	projID := "msb-e2e-p1"
	if err := f.s.PutProject(domain.Project{
		ID: projID, Name: "MSB E2E", OwnerID: owner.ID,
		Members: []domain.ProjectMember{{UserID: owner.ID, Role: domain.ProjectRoleMaintainer}},
	}); err != nil {
		t.Fatal(err)
	}
	// Enable auto-assign mode for project.
	setMode := requestWithHeaders(t, f.h, http.MethodPut, "/api/runners/default?projectId="+projID, map[string]any{"mode": "auto"}, msbUserHeaders(t, owner))
	if setMode.Code != http.StatusOK {
		t.Fatalf("set auto mode failed: %d %s", setMode.Code, setMode.Body.String())
	}

	id, tok, seq := msbRegisterRunner(t, f, &owner, map[string]any{"name": "e2e-box", "os": "linux", "arch": "amd64", "version": "0.14.0"})
	runnerID := id

	// A running task bound to this machine must never be stopped by readiness changes.
	task := domain.RunnerTask{ID: "msb-e2e-live-task", RunnerID: runnerID, Provider: "mock", Status: domain.RunnerTaskRunning}
	if err := f.s.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	assertTaskRunning := func(stage string) {
		t.Helper()
		got, ok := f.s.RunnerTask(task.ID)
		if !ok || got.Status != domain.RunnerTaskRunning {
			t.Fatalf("%s: running task interrupted (status=%s ok=%v)", stage, got.Status, ok)
		}
	}

	count := func() int {
		t.Helper()
		def := msbGetDefault(t, &f, owner, projID)
		return int(def["microsandboxReady"].(float64))
	}
	readCard := func() map[string]any {
		t.Helper()
		for _, item := range msbGetRunners(t, &f, owner, "?projectId="+projID) {
			if item["id"] == id {
				return item["microsandbox"].(map[string]any)
			}
		}
		t.Fatal("card missing from project list")
		return nil
	}

	now := time.Now().UTC()
	// Latest passing report older than 300s still counts (no time-based expiry of latest pass).
	if rec := msbReport(t, f.h, tok, msbPassBody(seq, true, true, now.Add(-301*time.Second))); rec.Code != http.StatusOK {
		t.Fatalf("pass report failed: %d", rec.Code)
	}
	if count() != 1 || readCard()["ready"] != true {
		t.Fatalf("latest passing report should count regardless of age: count=%d", count())
	}
	assertTaskRunning("initial pass")

	// Latest failure immediately revokes readiness with no grace, forged ready=true and message ignored.
	raw := `{"onlineSeq":` + jsonInt(seq) + `,"ready":true,"doctorReady":true,"dockerReady":false,"checkedAt":"` +
		now.Add(-2*time.Second).Format(time.RFC3339Nano) + `","msbVersion":"0.9.0","message":"token=SECRET 192.168.50.50","commandOutput":"Host setup token=SECRET 192.168.50.50"}`
	req := httptest.NewRequest(http.MethodPost, "/runners/microsandbox/report", strings.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("failure report failed: %d", rec.Code)
	}
	card := readCard()
	if card["ready"] != false || card["message"] != domain.MicrosandboxMsgDocker || count() != 0 {
		t.Fatalf("failure must immediately revoke ready without grace: card=%v count=%d", card, count())
	}
	failCheckedAt := card["checkedAt"]

	// Persisted DB row itself must contain fixed message only.
	stored, _ := f.s.Runner(runnerID)
	if stored.Microsandbox == nil || strings.Contains(stored.Microsandbox.Message, "SECRET") {
		t.Fatalf("DB row leaked client message: %+v", stored.Microsandbox)
	}

	// Repeat heartbeat carrying identical snapshot must not change checkedAt/message/ready.
	hbBody := map[string]any{
		"version": "0.14.0", "status": "idle",
		"microsandbox": map[string]any{
			"onlineSeq": seq, "doctorReady": true, "dockerReady": false, "checkedAt": failCheckedAt,
		},
	}
	hbRec := requestWithHeaders(t, f.h, http.MethodPost, "/runners/heartbeat", hbBody, map[string]string{"Authorization": "Bearer " + tok})
	if hbRec.Code != http.StatusOK {
		t.Fatalf("heartbeat failed: %d", hbRec.Code)
	}
	card = readCard()
	if card["checkedAt"] != failCheckedAt || card["ready"] != false || card["message"] != domain.MicrosandboxMsgDocker {
		t.Fatalf("repeat heartbeat altered failure state: %v", card)
	}
	assertTaskRunning("during docker failure")

	// Environment repaired: fresh passing report restores readiness and count immediately.
	if r := msbReport(t, f.h, tok, msbPassBody(seq, true, true, now)); r.Code != http.StatusOK {
		t.Fatalf("recovery report failed: %d", r.Code)
	}
	if count() != 1 || readCard()["ready"] != true {
		t.Fatal("new passing round must restore readiness")
	}
	assertTaskRunning("after recovery")

	// Go offline: history retained, immediately exits count, task still running.
	if err := f.s.MarkRunnerOffline(id, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if count() != 0 || readCard()["checkedAt"] == nil {
		t.Fatal("offline runner must exit count and keep history")
	}
	assertTaskRunning("while offline")

	// Reconnect: heartbeat brings runner online with new epoch; version info first must NOT restore count.
	reconnHB := requestWithHeaders(t, f.h, http.MethodPost, "/runners/heartbeat", map[string]any{
		"version": "0.14.0", "status": "idle",
		"microsandbox": map[string]any{"onlineSeq": 1, "msbVersion": "0.9.9"}, // old epoch 1 ignored
	}, map[string]string{"Authorization": "Bearer " + tok})
	if reconnHB.Code != http.StatusOK {
		t.Fatalf("reconnect heartbeat failed: %d", reconnHB.Code)
	}
	var hbResp map[string]any
	json.Unmarshal(reconnHB.Body.Bytes(), &hbResp)
	newSeq := int64(hbResp["onlineSeq"].(float64))
	if newSeq <= seq {
		t.Fatalf("reconnect must advance online_seq: %d <= %d", newSeq, seq)
	}
	if r := msbReport(t, f.h, tok, map[string]any{"onlineSeq": newSeq, "msbVersion": "0.9.9"}); r.Code != http.StatusOK {
		t.Fatalf("new epoch version report failed: %d", r.Code)
	}
	if count() != 0 {
		t.Fatal("version info before new passing round must not restore count (R2.2)")
	}
	// Old epoch passing report also cannot restore count.
	if r := msbReport(t, f.h, tok, msbPassBody(seq, true, true, time.Now().UTC().Add(time.Minute))); r.Code != http.StatusOK {
		t.Fatalf("old epoch report HTTP status: %d", r.Code)
	}
	if count() != 0 {
		t.Fatal("old epoch passing report must not restore count after reconnect")
	}
	// New epoch passing report restores.
	if r := msbReport(t, f.h, tok, msbPassBody(newSeq, true, true, time.Now().UTC())); r.Code != http.StatusOK {
		t.Fatal("new epoch report failed")
	}
	if count() != 1 {
		t.Fatal("new epoch passing round must restore count")
	}
	assertTaskRunning("after reconnect recovery")

	// NFR-004: with zero ready machines (all offline), valid FR-001 sandbox asset still saves.
	f.s.MarkRunnerOffline(id, time.Now().UTC())
	if count() != 0 {
		t.Fatal("expected 0 ready machines before saving sandbox asset")
	}
	profile := domain.SandboxProfile{
		ID: "msb-e2e-sandbox", Name: "FR-001 Box", ProjectID: projID,
		Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: "FROM debian:bookworm"},
	}
	saved := requestWithHeaders(t, f.h, http.MethodPut, "/api/sandboxes", profile, msbUserHeaders(t, owner))
	if saved.Code != http.StatusOK {
		t.Fatalf("saving valid FR-001 asset failed without ready machines: %d %s", saved.Code, saved.Body.String())
	}
	if err := domain.ValidateSandboxAssets(profile); err != nil {
		t.Fatalf("ValidateSandboxAssets returned error for valid profile: %v", err)
	}
}

func jsonInt(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestMicrosandboxMacEndToEndFailureUpgradeAndArch(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	owner := f.user
	projID := "msb-mac-e2e-p"
	if err := f.s.PutProject(domain.Project{
		ID: projID, Name: "Mac E2E", OwnerID: owner.ID,
		Members: []domain.ProjectMember{{UserID: owner.ID, Role: domain.ProjectRoleMaintainer}},
	}); err != nil {
		t.Fatal(err)
	}
	if r := requestWithHeaders(t, f.h, http.MethodPut, "/api/runners/default?projectId="+projID, map[string]any{"mode": "auto"}, msbUserHeaders(t, owner)); r.Code != http.StatusOK {
		t.Fatalf("enable auto mode failed: %d %s", r.Code, r.Body.String())
	}

	count := func() int {
		t.Helper()
		return int(msbGetDefault(t, &f, owner, projID)["microsandboxReady"].(float64))
	}
	card := func(id string) map[string]any {
		t.Helper()
		for _, item := range msbGetRunners(t, &f, owner, "?projectId="+projID) {
			if item["id"] == id {
				return item["microsandbox"].(map[string]any)
			}
		}
		t.Fatalf("runner %s card missing", id)
		return nil
	}

	// AC-01/AC-02: native Apple Silicon 0.14.0, initial no-report state then failure modes and recovery.
	id, tok, seq := msbRegisterRunner(t, f, &owner, map[string]any{"name": "mac-arm", "os": "darwin", "arch": "arm64", "version": "0.14.0"})
	if c := card(id); c["support"] != domain.MicrosandboxSupportSupported || c["epochValid"] != false || c["countedReady"] != false {
		t.Fatalf("fresh Mac card should be supported without valid epoch report: %v", c)
	}
	if count() != 0 {
		t.Fatalf("fresh Mac must not count before valid report: %d", count())
	}

	now := time.Now().UTC()
	for i, tc := range []struct {
		name    string
		dr, dk  bool
		message string
	}{
		{"AC-02 msb doctor failed", false, true, domain.MicrosandboxMsgDoctor},
		{"AC-02 docker service stopped or permission denied", true, false, domain.MicrosandboxMsgDocker},
		{"both failed", false, false, domain.MicrosandboxMsgDoctor + "\n" + domain.MicrosandboxMsgDocker},
	} {
		// Same-epoch satellite merge requires strictly increasing checkedAt.
		checkedAt := now.Add(time.Duration(i)*time.Second - time.Minute)
		if r := msbReport(t, f.h, tok, msbPassBody(seq, tc.dr, tc.dk, checkedAt)); r.Code != http.StatusOK {
			t.Fatalf("%s: report HTTP %d", tc.name, r.Code)
		}
		c := card(id)
		if c["ready"] != false || c["doctorReady"] != tc.dr || c["dockerReady"] != tc.dk ||
			c["message"] != tc.message || c["countedReady"] != false || count() != 0 {
			t.Fatalf("%s: unexpected card/count: card=%v count=%d", tc.name, c, count())
		}
	}
	if r := msbReport(t, f.h, tok, msbPassBody(seq, true, true, now)); r.Code != http.StatusOK {
		t.Fatalf("repair report failed: %d", r.Code)
	}
	if c := card(id); c["ready"] != true || c["countedReady"] != true || count() != 1 {
		t.Fatalf("repaired Mac must show ready and count 1: card=%v", c)
	}

	// AC-03: 0.13.9 on supported Mac arch reports runner_outdated and never counts even with passing triplet.
	outID, outTok, outSeq := msbRegisterRunner(t, f, &owner, map[string]any{"name": "mac-old", "os": "darwin", "arch": "arm64", "version": "0.13.9"})
	if r := msbReport(t, f.h, outTok, msbPassBody(outSeq, true, true, time.Now().UTC())); r.Code != http.StatusOK {
		t.Fatalf("outdated Mac report failed: %d", r.Code)
	}
	if c := card(outID); c["support"] != domain.MicrosandboxSupportRunnerOutdated || c["countedReady"] != false || count() != 1 {
		t.Fatalf("0.13.9 Mac must be runner_outdated and uncounted: card=%v", c)
	}
	// Upgrade via heartbeat version change -> new epoch, support=supported but epochValid=false until new pass.
	hb := requestWithHeaders(t, f.h, http.MethodPost, "/runners/heartbeat", map[string]any{"version": "0.14.0"}, map[string]string{"Authorization": "Bearer " + outTok})
	if hb.Code != http.StatusOK {
		t.Fatalf("upgrade heartbeat failed: %d %s", hb.Code, hb.Body.String())
	}
	var hbOut map[string]any
	json.Unmarshal(hb.Body.Bytes(), &hbOut)
	upSeq := int64(hbOut["onlineSeq"].(float64))
	if upSeq <= outSeq {
		t.Fatalf("version change heartbeat must advance onlineSeq: %d -> %d", outSeq, upSeq)
	}
	if c := card(outID); c["support"] != domain.MicrosandboxSupportSupported || c["epochValid"] != false || c["countedReady"] != false || count() != 1 {
		t.Fatalf("upgraded 0.14.0 Mac before new report must show no valid result: card=%v", c)
	}
	if r := msbReport(t, f.h, outTok, msbPassBody(upSeq, true, true, time.Now().UTC())); r.Code != http.StatusOK {
		t.Fatalf("upgraded Mac pass report failed: %d", r.Code)
	}
	if c := card(outID); c["epochValid"] != true || c["countedReady"] != true || count() != 2 {
		t.Fatalf("upgraded Mac after current epoch pass must count: card=%v", c)
	}

	// AC-06: Intel and Rosetta (darwin/amd64 and darwin/x86_64) unsupported_platform and never counted.
	for _, arch := range []string{"amd64", "x86_64"} {
		rid, rtok, rseq := msbRegisterRunner(t, f, &owner, map[string]any{"name": "mac-" + arch, "os": "darwin", "arch": arch, "version": "0.14.0"})
		_ = msbReport(t, f.h, rtok, msbPassBody(rseq, true, true, time.Now().UTC()))
		if c := card(rid); c["support"] != domain.MicrosandboxSupportUnsupportedPlatform || c["countedReady"] != false {
			t.Fatalf("darwin/%s must be unsupported_platform and uncounted: %v", arch, c)
		}
		// Version 0.13.9 on unsupported arch still prioritizes unsupported_platform.
		_ = requestWithHeaders(t, f.h, http.MethodPost, "/runners/heartbeat", map[string]any{"version": "0.13.9"}, map[string]string{"Authorization": "Bearer " + rtok})
		if c := card(rid); c["support"] != domain.MicrosandboxSupportUnsupportedPlatform || c["countedReady"] != false {
			t.Fatalf("darwin/%s 0.13.9 must prioritize unsupported_platform: %v", arch, c)
		}
	}
	if count() != 2 {
		t.Fatalf("Intel/Rosetta Macs must not increase count: got %d want 2", count())
	}

	// Switch Intel machine to native arm64 via renew register: new epoch requires fresh pass before counting.
	intelCardID := ""
	for _, item := range msbGetRunners(t, &f, owner, "?projectId="+projID) {
		if item["arch"] == "amd64" && item["os"] == "darwin" {
			intelCardID = item["id"].(string)
		}
	}
	rec := requestWithHeaders(t, f.h, http.MethodPost, "/api/runners/register", map[string]any{
		"runnerId": intelCardID, "name": "mac-switch", "os": "darwin", "arch": "arm64", "version": "0.14.0", "maxConcurrency": 1,
	}, map[string]string{"X-Bootstrap-Token": msbBindCode(t, f, owner)})
	if rec.Code != http.StatusOK {
		t.Fatalf("switch to native arm64 register failed: %d %s", rec.Code, rec.Body.String())
	}
	var sw struct {
		SessionToken string `json:"sessionToken"`
		OnlineSeq    int64  `json:"onlineSeq"`
	}
	json.Unmarshal(rec.Body.Bytes(), &sw)
	if c := card(intelCardID); c["support"] != domain.MicrosandboxSupportSupported || c["epochValid"] != false || c["countedReady"] != false || count() != 2 {
		t.Fatalf("switched native arm64 before new report must not count: %v", c)
	}
	if r := msbReport(t, f.h, sw.SessionToken, msbPassBody(sw.OnlineSeq, true, true, time.Now().UTC())); r.Code != http.StatusOK {
		t.Fatalf("switched arm64 pass report failed: %d", r.Code)
	}
	if c := card(intelCardID); c["countedReady"] != true || count() != 3 {
		t.Fatalf("switched native arm64 after pass must count: card=%v count=%d", c, count())
	}
}
