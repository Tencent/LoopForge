package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
)

func msbBindCode(t *testing.T, f cvBHTTPFixture, user domain.User) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/runners/bind-codes", nil)
	req = authedRequest(t, req, user)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("issue bind code failed: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Code string `json:"code"`
	}
	json.Unmarshal(rec.Body.Bytes(), &out)
	return out.Code
}

func msbUserHeaders(t *testing.T, user domain.User) map[string]string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/runners/register", nil)
	req = authedRequest(t, req, user)
	return map[string]string{
		"Cookie": req.Header.Get("Cookie"),
		"Origin": req.Header.Get("Origin"),
	}
}

func msbRegisterRunner(t *testing.T, f cvBHTTPFixture, user *domain.User, overrides map[string]any) (string, string, int64) {
	t.Helper()
	t.Setenv("AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN", "boot-secret")
	body := map[string]any{
		"name": "msb-host", "os": "linux", "arch": "amd64", "version": "0.14.0", "maxConcurrency": 1,
	}
	for k, v := range overrides {
		body[k] = v
	}
	headers := map[string]string{"X-Bootstrap-Token": "boot-secret"}
	if user != nil {
		headers = map[string]string{"X-Bootstrap-Token": msbBindCode(t, f, *user)}
	}
	rec := requestWithHeaders(t, f.h, http.MethodPost, "/api/runners/register", body, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("register failed: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		RunnerID     string `json:"runnerId"`
		SessionToken string `json:"sessionToken"`
		OnlineSeq    int64  `json:"onlineSeq"`
		HeartbeatSec int    `json:"heartbeatInterval"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.OnlineSeq <= 0 {
		t.Fatalf("register response must carry positive onlineSeq, got %d (%s)", out.OnlineSeq, rec.Body.String())
	}
	return out.RunnerID, out.SessionToken, out.OnlineSeq
}

func msbReport(t *testing.T, h http.Handler, token string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	headers := map[string]string{}
	if token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	return requestWithHeaders(t, h, http.MethodPost, "/runners/microsandbox/report", body, headers)
}

func msbPassBody(seq int64, doctor, docker bool, checkedAt time.Time) map[string]any {
	return map[string]any{
		"onlineSeq": seq, "doctorReady": doctor, "dockerReady": docker, "checkedAt": checkedAt.UTC().Format(time.RFC3339Nano),
	}
}

func msbGetDefault(t *testing.T, f *cvBHTTPFixture, user domain.User, projectID string) map[string]any {
	t.Helper()
	rec := requestWithHeaders(t, f.h, http.MethodGet, "/api/runners/default?projectId="+projectID, nil, msbUserHeaders(t, user))
	if rec.Code != http.StatusOK {
		t.Fatalf("runnerDefault = %d %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func msbGetRunners(t *testing.T, f *cvBHTTPFixture, user domain.User, query string) []map[string]any {
	t.Helper()
	rec := requestWithHeaders(t, f.h, http.MethodGet, "/api/runners"+query, nil, msbUserHeaders(t, user))
	if rec.Code != http.StatusOK {
		t.Fatalf("runners list = %d %s", rec.Code, rec.Body.String())
	}
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMicrosandboxReportAuthValidationAndTokenRotation(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	_, token, seq := msbRegisterRunner(t, f, nil, map[string]any{"os": "linux", "arch": "amd64", "version": "0.14.0"})

	if rec := msbReport(t, f.h, "", msbPassBody(seq, true, true, time.Now().UTC())); rec.Code != 401 {
		t.Fatalf("missing token must be 401, got %d", rec.Code)
	}
	if rec := msbReport(t, f.h, "runner_sess_invalid", map[string]any{"onlineSeq": seq, "msbVersion": "0.9.0"}); rec.Code != 401 {
		t.Fatalf("garbage token must be 401, got %d", rec.Code)
	}

	now := time.Now().UTC()
	for name, body := range map[string]map[string]any{
		"zero onlineSeq":       {"onlineSeq": 0, "msbVersion": "0.9.0"},
		"negative onlineSeq":   {"onlineSeq": -1, "msbVersion": "0.9.0"},
		"partial doctorReady":  {"onlineSeq": seq, "doctorReady": true},
		"partial missing time": {"onlineSeq": seq, "doctorReady": true, "dockerReady": true},
		"zero checkedAt":       {"onlineSeq": seq, "doctorReady": true, "dockerReady": true, "checkedAt": "0001-01-01T00:00:00Z"},
		"future checkedAt":     msbPassBody(seq, true, true, now.Add(time.Hour)),
		"no content":           {"onlineSeq": seq},
		"invalid version only": {"onlineSeq": seq, "msbVersion": "not a version"},
	} {
		if rec := msbReport(t, f.h, token, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d body=%s", name, rec.Code, rec.Body.String())
		}
	}

	// Valid readiness report with cross-identity fields and forged text in raw JSON.
	rawBody := fmt.Sprintf(`{"runnerId":"someone-else","onlineSeq":%d,"ready":false,"doctorReady":true,"dockerReady":false,"checkedAt":%q,"msbVersion":"0.9.0","message":"token=SECRET 192.168.1.1"}`,
		seq, now.Add(-5*time.Second).UTC().Format(time.RFC3339Nano))
	req := httptest.NewRequest(http.MethodPost, "/runners/microsandbox/report", strings.NewReader(rawBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid report failed: %d %s", rec.Code, rec.Body.String())
	}

	// Cross-epoch reports return 200 no-op.
	if r := msbReport(t, f.h, token, msbPassBody(seq+10, true, true, now.Add(time.Minute))); r.Code != http.StatusOK {
		t.Fatalf("stale epoch report must return 200, got %d", r.Code)
	}

	// Read back persisted state via HTTP on an owner-visible runner.
	uOwner := domain.User{ID: 205, LoginName: "rep-owner"}
	f.s.PutUser(uOwner)
	repID, repTok, repSeq := msbRegisterRunner(t, f, &uOwner, map[string]any{"os": "linux", "arch": "amd64", "version": "0.14.0"})
	if r := msbReport(t, f.h, repTok, msbPassBody(repSeq, true, false, now.Add(-10*time.Second))); r.Code != http.StatusOK {
		t.Fatalf("report on personal runner failed: %d", r.Code)
	}
	mineList := msbGetRunners(t, &f, uOwner, "?mine=1")
	checkedItem := false
	for _, item := range mineList {
		if item["id"] == repID {
			checkedItem = true
			msb := item["microsandbox"].(map[string]any)
			if msb["ready"] != false || msb["doctorReady"] != true || msb["dockerReady"] != false ||
				msb["message"] != domain.MicrosandboxMsgDocker {
				t.Fatalf("stored microsandbox view incorrect: %v", msb)
			}
			blob, _ := json.Marshal(item)
			if strings.Contains(string(blob), "SECRET") || strings.Contains(string(blob), "192.168") {
				t.Fatalf("sensitive data leaked into API response: %s", blob)
			}
		}
	}
	if !checkedItem {
		t.Fatalf("reported runner %s not found in owner list", repID)
	}
	_ = token
}

func TestLegacyRunnerCompatAndSessionTokenReplacement(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	t.Setenv("AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN", "boot-secret")
	u := f.user

	// Legacy Runner without microsandbox field can register and heartbeat.
	id, tok, seq := msbRegisterRunner(t, f, &u, map[string]any{"name": "legacy", "os": "linux", "arch": "amd64", "version": "0.13.9"})
	hbRec := requestWithHeaders(t, f.h, http.MethodPost, "/runners/heartbeat", map[string]any{
		"version": "0.13.9", "status": "idle",
	}, map[string]string{"Authorization": "Bearer " + tok})
	if hbRec.Code != http.StatusOK {
		t.Fatalf("legacy heartbeat failed: %d %s", hbRec.Code, hbRec.Body.String())
	}
	var hbOut map[string]any
	json.Unmarshal(hbRec.Body.Bytes(), &hbOut)
	if hbOut["onlineSeq"].(float64) <= 0 {
		t.Fatalf("heartbeat response missing onlineSeq: %v", hbOut)
	}
	_ = seq

	list := msbGetRunners(t, &f, u, "?mine=1")
	found := false
	for _, item := range list {
		if item["id"] == id {
			found = true
			msb, _ := item["microsandbox"].(map[string]any)
			if msb == nil || msb["support"] != domain.MicrosandboxSupportRunnerOutdated || msb["countedReady"] != false {
				t.Fatalf("legacy runner card support unexpected: %v", item["microsandbox"])
			}
		}
	}
	if !found {
		t.Fatalf("runner %s not in owner's mine list", id)
	}

	// Re-register renews token: old token rejected with 401 on report & heartbeat, new token works.
	renewBody := map[string]any{"runnerId": id, "name": "legacy", "os": "linux", "arch": "amd64", "version": "0.13.9", "maxConcurrency": 1}
	rec := requestWithHeaders(t, f.h, http.MethodPost, "/api/runners/register", renewBody, map[string]string{"X-Bootstrap-Token": msbBindCode(t, f, u)})
	if rec.Code != http.StatusOK {
		t.Fatalf("renew register failed: %d %s", rec.Code, rec.Body.String())
	}
	var renewed struct {
		SessionToken string `json:"sessionToken"`
		OnlineSeq    int64  `json:"onlineSeq"`
	}
	json.Unmarshal(rec.Body.Bytes(), &renewed)
	if renewed.OnlineSeq <= seq {
		t.Fatalf("renew must bump online_seq: old=%d new=%d", seq, renewed.OnlineSeq)
	}
	if r := msbReport(t, f.h, tok, map[string]any{"onlineSeq": renewed.OnlineSeq, "msbVersion": "0.9.0"}); r.Code != http.StatusUnauthorized {
		t.Fatalf("old token after renew must get 401, got %d", r.Code)
	}
	oldHB := requestWithHeaders(t, f.h, http.MethodPost, "/runners/heartbeat", map[string]any{"version": "0.13.9"}, map[string]string{"Authorization": "Bearer " + tok})
	if oldHB.Code != http.StatusUnauthorized {
		t.Fatalf("old token heartbeat after renew must get 401, got %d", oldHB.Code)
	}
}

func TestMicrosandboxProjectSummaryPermissionsAndDedup(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	owner := f.user // ID=1
	u2 := domain.User{ID: 202, LoginName: "owner2"}
	uViewer := domain.User{ID: 203, LoginName: "viewer1"}
	outsider := domain.User{ID: 204, LoginName: "outsider"}
	for _, u := range []domain.User{u2, uViewer, outsider} {
		if err := f.s.PutUser(u); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.s.PutProject(domain.Project{
		ID: "p1", Name: "P1", OwnerID: owner.ID,
		Members: []domain.ProjectMember{
			{UserID: owner.ID, Role: domain.ProjectRoleMaintainer},
			{UserID: u2.ID, Role: domain.ProjectRoleMaintainer},
			{UserID: uViewer.ID, Role: domain.ProjectRoleViewer},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutProject(domain.Project{
		ID: "p2", Name: "P2", OwnerID: outsider.ID,
		Members: []domain.ProjectMember{{UserID: outsider.ID, Role: domain.ProjectRoleMaintainer}},
	}); err != nil {
		t.Fatal(err)
	}

	checked := time.Now().UTC().Add(-10 * time.Second)
	putReady := func(id string, ownerID int64, shared []string) {
		_ = f.s.PutRunner(domain.Runner{
			ID: id, Name: "dup-name", OwnerUserID: ownerID, SharedProjectIDs: shared,
			OS: "linux", Arch: "amd64", RunnerVersion: "0.14.0", Status: domain.RunnerStatusOnline, MaxConcurrency: 1,
		})
	}
	// Use RunnerHeartbeat to establish a positive epoch online, then report readiness via HTTP-like repo apply.
	setupPassing := func(id string, ownerID int64, shared []string) {
		putReady(id, ownerID, shared)
		if err := f.s.RunnerHeartbeat(id, domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		r, _ := f.s.Runner(id)
		if err := f.s.ApplyRunnerMicrosandboxReport(id, domain.MicrosandboxReport{
			OnlineSeq: r.OnlineSeq, DoctorReady: msbBoolPtr(true), DockerReady: msbBoolPtr(true), CheckedAt: &checked,
		}); err != nil {
			t.Fatal(err)
		}
	}

	setupPassing("own-1", owner.ID, nil)
	setupPassing("own-2-same-name", owner.ID, nil) // same name, distinct ID -> independent
	setupPassing("shared-ok", u2.ID, nil)
	if err := f.s.SetRunnerSharedProjects("shared-ok", u2.ID, []string{"p1"}); err != nil {
		t.Fatal(err)
	}
	setupPassing("shared-other-proj", outsider.ID, nil)
	if err := f.s.SetRunnerSharedProjects("shared-other-proj", outsider.ID, []string{"p2"}); err != nil {
		t.Fatal(err)
	}
	setupPassing("viewer-own", uViewer.ID, nil) // viewer in p1 lacks write -> CanUseInConversation=false
	setupPassing("outdated", owner.ID, nil)
	rOut, _ := f.s.Runner("outdated")
	rOut.RunnerVersion = "0.13.9"
	f.s.PutRunner(rOut)

	// Offline runner with historical pass.
	setupPassing("offline-one", owner.ID, nil)
	if err := f.s.MarkRunnerOffline("offline-one", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	// Platform pool: one node passing -> platform readyCount=1 (not 2).
	f.e.ConfigureCloudRunnerPool(engine.CloudRunnerPool{Label: "pool", Projects: []string{"p1"}})
	poolA := "pool-a-msb-test"
	poolB := "pool-b-msb-test"
	setupPool := func(id string) {
		_ = f.s.PutRunner(domain.Runner{
			ID: id, Name: id, Labels: []string{"pool"}, OS: "linux", Arch: "amd64",
			RunnerVersion: "0.14.0", Status: domain.RunnerStatusOnline, MaxConcurrency: 1,
		})
		if err := f.s.RunnerHeartbeat(id, domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		r, _ := f.s.Runner(id)
		_ = f.s.ApplyRunnerMicrosandboxReport(id, domain.MicrosandboxReport{
			OnlineSeq: r.OnlineSeq, DoctorReady: msbBoolPtr(true), DockerReady: msbBoolPtr(true), CheckedAt: &checked,
		})
	}
	setupPool(poolA)
	setupPool(poolB)

	def := msbGetDefault(t, &f, owner, "p1")
	// own-1 + own-2-same-name + shared-ok = 3 personal/shared; offline/viewer/old/shared-other excluded; + platform 1 = 4.
	if got := def["microsandboxReady"].(float64); got != 4 {
		t.Fatalf("microsandboxReady=%v want 4 (full response keys: %v)", got, def["projectRunnerMode"])
	}

	// Cards in list reflect per-viewer countedReady and support.
	list := msbGetRunners(t, &f, owner, "?projectId=p1")
	seen := map[string]map[string]any{}
	for _, item := range list {
		seen[item["id"].(string)] = item
	}
	if _, ok := seen["shared-other-proj"]; ok {
		t.Fatal("runner not shared to p1 must not appear in p1 list")
	}
	wantCounted := map[string]bool{
		"own-1": true, "own-2-same-name": true, "shared-ok": true,
		"outdated": false, "offline-one": false,
	}
	for id, want := range wantCounted {
		msb := seen[id]["microsandbox"].(map[string]any)
		if msb["countedReady"] != want {
			t.Errorf("runner %s countedReady=%v want %v (%v)", id, msb["countedReady"], want, msb)
		}
	}
	viewerList := msbGetRunners(t, &f, uViewer, "?projectId=p1")
	viewerSeen := map[string]map[string]any{}
	for _, item := range viewerList {
		viewerSeen[item["id"].(string)] = item
	}
	if viewerSeen["viewer-own"]["microsandbox"].(map[string]any)["countedReady"] != false {
		t.Fatal("viewer role in project must not yield countedReady for own machine")
	}
	viewerDef := msbGetDefault(t, &f, uViewer, "p1")
	if viewerDef["microsandboxReady"].(float64) != 0 {
		t.Fatalf("viewer-only member without write permission must get microsandboxReady=0, got %v", viewerDef["microsandboxReady"])
	}
	if seen["outdated"]["microsandbox"].(map[string]any)["support"] != domain.MicrosandboxSupportRunnerOutdated {
		t.Fatal("outdated runner support classification wrong")
	}

	// Project outside pool.Projects must get platform readyCount 0 and no project-1 pool nodes in microsandbox.
	f.e.ConfigureCloudRunnerPool(engine.CloudRunnerPool{Label: "pool", Projects: []string{"other-proj"}})
	defOut := msbGetDefault(t, &f, outsider, "p2")
	// outsider owns shared-other-proj (ready, shared to p2) -> personal count is 1; platform outside pool.Projects must add 0 (not +1 = 2).
	if defOut["microsandboxReady"].(float64) != 1 {
		t.Fatalf("platform must contribute 0 outside pool.Projects (personal=1, total should stay 1), got %v", defOut["microsandboxReady"])
	}
	pm := defOut["platformRunner"].(map[string]any)["microsandbox"].(map[string]any)
	if pm["readyCount"].(float64) != 0 || pm["poolOnline"] != false {
		t.Fatalf("outside pool microsandbox should be poolOnline=false readyCount=0: %v", pm)
	}
}

func TestMicrosandboxPlatformNodeSwitchAndSplitPass(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	owner := f.user
	f.e.ConfigureCloudRunnerPool(engine.CloudRunnerPool{Label: "pool", Projects: []string{"platform"}})

	checkedA := time.Now().UTC().Add(-20 * time.Second)
	checkedB := time.Now().UTC().Add(-10 * time.Second)

	// Pick IDs so we can deterministically order A < B (selected first when tied).
	ids := []string{"pool-node-a-msb", "pool-node-b-msb"}
	for _, id := range ids {
		_ = f.s.PutRunner(domain.Runner{
			ID: id, Name: id, Labels: []string{"pool"}, OS: "linux", Arch: "amd64",
			RunnerVersion: "0.14.0", Status: domain.RunnerStatusOnline, MaxConcurrency: 1,
		})
	}
	for _, id := range ids {
		if err := f.s.RunnerHeartbeat(id, domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}

	// R5.1: node A only msb, node B only docker -> readyCount=0, display snapshot not stitched.
	rA, _ := f.s.Runner(ids[0])
	f.s.ApplyRunnerMicrosandboxReport(ids[0], domain.MicrosandboxReport{
		OnlineSeq: rA.OnlineSeq, DoctorReady: msbBoolPtr(true), DockerReady: msbBoolPtr(false), CheckedAt: &checkedA,
		MSBVersion: msbStrPtrHTTP("0.8.0"),
	})
	rB, _ := f.s.Runner(ids[1])
	f.s.ApplyRunnerMicrosandboxReport(ids[1], domain.MicrosandboxReport{
		OnlineSeq: rB.OnlineSeq, DoctorReady: msbBoolPtr(false), DockerReady: msbBoolPtr(true), CheckedAt: &checkedB,
		DockerVersion: msbStrPtrHTTP("26.1.4"),
	})
	def := msbGetDefault(t, &f, owner, "platform")
	pm := def["platformRunner"].(map[string]any)["microsandbox"].(map[string]any)
	if pm["readyCount"].(float64) != 0 || pm["poolOnline"] != true {
		t.Fatalf("split pass pool must have readyCount=0: %v", pm)
	}
	if pm["ready"] != false {
		t.Fatalf("split pass must never yield ready=true: %v", pm)
	}

	// Make both pass; B has unknown msbVersion.
	f.s.ApplyRunnerMicrosandboxReport(ids[0], domain.MicrosandboxReport{
		OnlineSeq: rA.OnlineSeq, DoctorReady: msbBoolPtr(true), DockerReady: msbBoolPtr(true), CheckedAt: &checkedA,
	})
	bCheckedNew := checkedB.Add(5 * time.Second)
	f.s.ApplyRunnerMicrosandboxReport(ids[1], domain.MicrosandboxReport{
		OnlineSeq: rB.OnlineSeq, DoctorReady: msbBoolPtr(true), DockerReady: msbBoolPtr(true), CheckedAt: &bCheckedNew,
		MSBVersion: msbStrPtrHTTP(""),
	})
	// Clear B's msb version via SQL to simulate unknown before first valid msb version.
	f.s.DB.Table("runner_microsandbox").Where("runner_id = ?", ids[1]).Update("msb_version", nil)

	// A offline -> switch display to B; readyCount stays 1 and B's msbVersion is null (not A's 0.8.0).
	if err := f.s.MarkRunnerOffline(ids[0], time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	def2 := msbGetDefault(t, &f, owner, "platform")
	pm2 := def2["platformRunner"].(map[string]any)["microsandbox"].(map[string]any)
	if pm2["readyCount"].(float64) != 1 || pm2["poolOnline"] != true {
		t.Fatalf("after A offline readyCount must stay 1 via B: %v", pm2)
	}
	if pm2["msbVersion"] != nil {
		t.Fatalf("must not borrow A's msbVersion after switching to B: %v", pm2["msbVersion"])
	}
	if pm2["dockerVersion"] != "26.1.4" {
		t.Fatalf("B dockerVersion expected 26.1.4: %v", pm2)
	}
	if gotStr, _ := pm2["checkedAt"].(string); gotStr == "" || !strings.HasPrefix(gotStr, bCheckedNew.UTC().Format("2006-01-02T15:04:05")) {
		t.Fatalf("checkedAt must come from B (%v), got %v", bCheckedNew, gotStr)
	}

	// B offline too -> pool all offline: poolOnline=false, readyCount=0, microsandboxReady loses platform point.
	f.s.MarkRunnerOffline(ids[1], time.Now().UTC())
	def3 := msbGetDefault(t, &f, owner, "platform")
	pm3 := def3["platformRunner"].(map[string]any)["microsandbox"].(map[string]any)
	if pm3["poolOnline"] != false || pm3["readyCount"].(float64) != 0 {
		t.Fatalf("all offline pool view incorrect: %v", pm3)
	}
}

func msbBoolPtr(b bool) *bool        { return &b }
func msbStrPtrHTTP(s string) *string { return &s }

func TestMicrosandboxReconnectViewEpochValidAndRegisterVersionMerge(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	u := f.user

	// 1) Register payload carrying microsandbox versions merges versions only (no stale readiness recovery on register).
	id, tok, seq := msbRegisterRunner(t, f, &u, map[string]any{
		"os": "linux", "arch": "amd64", "version": "0.14.0",
		"microsandbox": map[string]any{
			"onlineSeq": 99, "msbVersion": "0.9.5", "doctorReady": true, "dockerReady": true,
			"checkedAt": time.Now().UTC().Format(time.RFC3339Nano),
		},
	})
	findCard := func() map[string]any {
		for _, item := range msbGetRunners(t, &f, u, "?mine=1") {
			if item["id"] == id {
				return item["microsandbox"].(map[string]any)
			}
		}
		t.Fatal("registered runner missing from mine list")
		return nil
	}
	msb := findCard()
	if msb["msbVersion"] != "0.9.5" {
		t.Fatalf("register microsandbox valid version must be merged into msb_version, got %v", msb)
	}
	if msb["ready"] != false || msb["checkedAt"] != nil {
		t.Fatalf("register must not write readiness from stale/registration payload: %v", msb)
	}

	// 2) Valid pass in epoch seq -> offline -> heartbeat online bumps epoch; view must flag epochValid=false.
	if rec := msbReport(t, f.h, tok, msbPassBody(seq, true, true, time.Now().UTC().Add(-time.Second))); rec.Code != http.StatusOK {
		t.Fatalf("initial pass report failed: %d", rec.Code)
	}
	if err := f.s.MarkRunnerOffline(id, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	hb := requestWithHeaders(t, f.h, http.MethodPost, "/runners/heartbeat", map[string]any{"version": "0.14.0"}, map[string]string{"Authorization": "Bearer " + tok})
	if hb.Code != http.StatusOK {
		t.Fatalf("reconnect heartbeat failed: %d", hb.Code)
	}
	msb = findCard()
	if msb["countedReady"] != false {
		t.Fatalf("after reconnect before new pass countedReady must be false: %v", msb)
	}
	if msb["epochValid"] != false {
		t.Fatalf("online runner with stale-epoch stored report must have epochValid=false in view: %v", msb)
	}
}

func TestMicrosandboxCrossPlatformMixedCountingAndPoolMac(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	owner := f.user
	u2 := domain.User{ID: 212, LoginName: "mac-share-owner"}
	viewer := domain.User{ID: 213, LoginName: "mac-share-viewer"}
	for _, u := range []domain.User{u2, viewer} {
		if err := f.s.PutUser(u); err != nil {
			t.Fatal(err)
		}
	}
	projID := "p-mac-mix"
	if err := f.s.PutProject(domain.Project{
		ID: projID, Name: "Mix", OwnerID: owner.ID,
		Members: []domain.ProjectMember{
			{UserID: owner.ID, Role: domain.ProjectRoleMaintainer},
			{UserID: u2.ID, Role: domain.ProjectRoleMaintainer},
			{UserID: viewer.ID, Role: domain.ProjectRoleViewer},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if r := requestWithHeaders(t, f.h, http.MethodPut, "/api/runners/default?projectId="+projID, map[string]any{"mode": "auto"}, msbUserHeaders(t, owner)); r.Code != http.StatusOK {
		t.Fatalf("enable auto mode failed: %d %s", r.Code, r.Body.String())
	}
	checked := time.Now().UTC().Add(-5 * time.Second)
	putReadyRepo := func(id, osName, arch, version string, ownerID int64, labels []string) {
		t.Helper()
		if err := f.s.PutRunner(domain.Runner{
			ID: id, Name: "dup-name", OwnerUserID: ownerID, Labels: labels,
			OS: osName, Arch: arch, RunnerVersion: version,
			Status: domain.RunnerStatusOnline, MaxConcurrency: 1,
		}); err != nil {
			t.Fatal(err)
		}
		if err := f.s.RunnerHeartbeat(id, domain.RunnerHeartbeat{Version: version}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		r, _ := f.s.Runner(id)
		if err := f.s.ApplyRunnerMicrosandboxReport(id, domain.MicrosandboxReport{
			OnlineSeq: r.OnlineSeq, DoctorReady: msbBoolPtr(true), DockerReady: msbBoolPtr(true), CheckedAt: &checked,
		}); err != nil {
			t.Fatal(err)
		}
	}

	// 1 personal ready Mac (registered via HTTP as owner) + 1 shared ready Linux + pool of 2 qualified nodes.
	macID, macTok, macSeq := msbRegisterRunner(t, f, &owner, map[string]any{"name": "personal-mac", "os": "darwin", "arch": "arm64", "version": "0.14.0"})
	if r := msbReport(t, f.h, macTok, msbPassBody(macSeq, true, true, time.Now().UTC())); r.Code != http.StatusOK {
		t.Fatalf("personal Mac pass report failed: %d", r.Code)
	}
	putReadyRepo("shared-linux", "linux", "amd64", "0.14.0", u2.ID, nil)
	// Full-load ready machine (occupied slot == MaxConcurrency) must still be counted.
	if err := f.s.PutRunnerTask(domain.RunnerTask{ID: "full-load-task", RunnerID: "shared-linux", Provider: "mock", Status: domain.RunnerTaskRunning}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetRunnerSharedProjects("shared-linux", u2.ID, []string{projID}); err != nil {
		t.Fatal(err)
	}
	// Repeat sharing to the same project (duplicate authorization) must not duplicate the count.
	if err := f.s.SetRunnerSharedProjects("shared-linux", u2.ID, []string{projID}); err != nil {
		t.Fatal(err)
	}
	// Windows personal machine and unsupported Mac variants with passing reports: all excluded.
	putReadyRepo("win-box", "windows", "amd64", "0.14.0", owner.ID, nil)
	putReadyRepo("intel-mac", "darwin", "amd64", "0.14.0", owner.ID, nil)
	putReadyRepo("rosetta-mac", "darwin", "x86_64", "0.14.0", owner.ID, nil)
	putReadyRepo("outdated-mac", "darwin", "arm64", "0.13.9", owner.ID, nil)
	putReadyRepo("unknown-ver-mac", "darwin", "arm64", "abc", owner.ID, nil)
	if err := f.s.PutRunner(domain.Runner{
		ID: "no-report-mac", Name: "no-report", OwnerUserID: owner.ID, OS: "darwin", Arch: "arm64",
		RunnerVersion: "0.14.0", Status: domain.RunnerStatusOnline, MaxConcurrency: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.RunnerHeartbeat("no-report-mac", domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	f.e.ConfigureCloudRunnerPool(engine.CloudRunnerPool{Label: "pool", Projects: []string{projID}})
	putReadyRepo("pool-mac", "darwin", "arm64", "0.14.0", 0, []string{"pool"})
	putReadyRepo("pool-linux", "linux", "arm64", "0.14.0", 0, []string{"pool"})

	def := msbGetDefault(t, &f, owner, projID)
	if got := def["microsandboxReady"].(float64); got != 3 {
		t.Fatalf("AC-05 microsandboxReady=%v want 3", got)
	}
	pm := def["platformRunner"].(map[string]any)["microsandbox"].(map[string]any)
	if pm["readyCount"].(float64) != 1 {
		t.Fatalf("platform readyCount=%v want 1 (two pool nodes must count at most 1)", pm["readyCount"])
	}

	list := msbGetRunners(t, &f, owner, "?projectId="+projID)
	seen := map[string]map[string]any{}
	for _, item := range list {
		seen[item["id"].(string)] = item["microsandbox"].(map[string]any)
	}
	for id, want := range map[string]bool{
		macID: true, "shared-linux": true,
		"win-box": false, "intel-mac": false, "rosetta-mac": false,
		"outdated-mac": false, "unknown-ver-mac": false, "no-report-mac": false,
	} {
		if seen[id] == nil || seen[id]["countedReady"] != want {
			t.Errorf("card %s countedReady=%v want %v (%v)", id, seen[id]["countedReady"], want, seen[id])
		}
	}
	if seen["win-box"]["support"] != domain.MicrosandboxSupportUnsupportedPlatform {
		t.Errorf("Windows support=%v want unsupported_platform", seen["win-box"]["support"])
	}
	// Viewer without project write permission must get microsandboxReady=0.
	if got := msbGetDefault(t, &f, viewer, projID)["microsandboxReady"].(float64); got != 0 {
		t.Fatalf("viewer-only microsandboxReady=%v want 0", got)
	}

	// Platform pool with a single Mac node: offline -> 0 contribution with history; wake + old/version reports stay 0; fresh pass restores 1.
	f.e.ConfigureCloudRunnerPool(engine.CloudRunnerPool{Label: "pool-mac-solo", Projects: []string{projID}})
	putReadyRepo("pool-mac-solo-node", "darwin", "arm64", "0.14.0", 0, []string{"pool-mac-solo"})
	if r := msbReport(t, f.h, "bad-token", msbPassBody(1, true, true, time.Now().UTC())); r.Code != http.StatusUnauthorized {
		t.Fatalf("bad token report must 401, got %d", r.Code)
	}
	poolCount := func() (int, map[string]any) {
		d := msbGetDefault(t, &f, owner, projID)
		return int(d["microsandboxReady"].(float64)), d["platformRunner"].(map[string]any)["microsandbox"].(map[string]any)
	}
	if total, p := poolCount(); total != 3 || p["readyCount"].(float64) != 1 {
		t.Fatalf("solo Mac pool ready expected total=3 readyCount=1, got total=%d pm=%v", total, p)
	}
	rMac, _ := f.s.Runner("pool-mac-solo-node")
	soloSeq := rMac.OnlineSeq
	if err := f.s.MarkRunnerOffline("pool-mac-solo-node", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if total, p := poolCount(); total != 2 || p["readyCount"].(float64) != 0 || p["poolOnline"] != false || p["checkedAt"] == nil {
		t.Fatalf("offline solo Mac pool must drop contribution but keep history: total=%d pm=%v", total, p)
	}
	if err := f.s.RunnerHeartbeat("pool-mac-solo-node", domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	rMac, _ = f.s.Runner("pool-mac-solo-node")
	wakeSeq := rMac.OnlineSeq
	_ = f.s.ApplyRunnerMicrosandboxReport("pool-mac-solo-node", domain.MicrosandboxReport{OnlineSeq: wakeSeq, MSBVersion: msbStrPtrHTTP("0.9.9")})
	_ = f.s.ApplyRunnerMicrosandboxReport("pool-mac-solo-node", domain.MicrosandboxReport{
		OnlineSeq: soloSeq, DoctorReady: msbBoolPtr(true), DockerReady: msbBoolPtr(true), CheckedAt: msbTimePtrHTTP(time.Now().UTC()),
	})
	if total, p := poolCount(); total != 2 || p["readyCount"].(float64) != 0 || p["epochValid"] != false {
		t.Fatalf("after wake, version-only/old-epoch reports must not restore pool ready: total=%d pm=%v", total, p)
	}
	if err := f.s.ApplyRunnerMicrosandboxReport("pool-mac-solo-node", domain.MicrosandboxReport{
		OnlineSeq: wakeSeq, DoctorReady: msbBoolPtr(true), DockerReady: msbBoolPtr(true), CheckedAt: msbTimePtrHTTP(time.Now().UTC()),
	}); err != nil {
		t.Fatal(err)
	}
	if total, p := poolCount(); total != 3 || p["readyCount"].(float64) != 1 {
		t.Fatalf("new epoch pass must restore pool Mac contribution: total=%d pm=%v", total, p)
	}

	// Honeypot strings injected in client message / version on Mac never leak into API JSON.
	req := httptest.NewRequest(http.MethodPost, "/runners/microsandbox/report", strings.NewReader(
		`{"onlineSeq":`+fmt.Sprint(macSeq)+`,"doctorReady":true,"dockerReady":false,"checkedAt":"`+time.Now().UTC().Format(time.RFC3339Nano)+`","message":"token=SECRET 10.99.99.99","msbVersion":"10.99.99.99"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+macTok)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("honeypot report HTTP %d: %s", rec.Code, rec.Body.String())
	}
	for _, item := range msbGetRunners(t, &f, owner, "?projectId="+projID) {
		raw, _ := json.Marshal(item)
		if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "10.99.99.99") {
			t.Fatalf("honeypot leaked into API response: %s", raw)
		}
	}
}

func msbTimePtrHTTP(t time.Time) *time.Time { return &t }

func TestPlatformMicrosandboxViewCarriesSelectedOSArch(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	owner := f.user
	projID := "p-platform-os-arch"
	if err := f.s.PutProject(domain.Project{
		ID: projID, Name: "P", OwnerID: owner.ID,
		Members: []domain.ProjectMember{{UserID: owner.ID, Role: domain.ProjectRoleMaintainer}},
	}); err != nil {
		t.Fatal(err)
	}
	f.e.ConfigureCloudRunnerPool(engine.CloudRunnerPool{Label: "pool-oa", Projects: []string{projID}})
	putPool := func(id, osName, arch string) {
		t.Helper()
		if err := f.s.PutRunner(domain.Runner{
			ID: id, Name: id, Labels: []string{"pool-oa"}, OS: osName, Arch: arch,
			RunnerVersion: "0.14.0", Status: domain.RunnerStatusOnline, MaxConcurrency: 1,
		}); err != nil {
			t.Fatal(err)
		}
		if err := f.s.RunnerHeartbeat(id, domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	putPool("pool-oa-intel", "darwin", "amd64")
	def := msbGetDefault(t, &f, owner, projID)
	pm := def["platformRunner"].(map[string]any)["microsandbox"].(map[string]any)
	if pm["os"] != "darwin" || pm["arch"] != "amd64" || pm["support"] != domain.MicrosandboxSupportUnsupportedPlatform {
		t.Fatalf("platform microsandbox view must expose selected Intel Mac os/arch: %v", pm)
	}
	// Ready Linux node in the same pool takes selection priority and exposes its own os/arch.
	putPool("pool-oa-lin", "linux", "arm64")
	checked := time.Now().UTC()
	rLin, _ := f.s.Runner("pool-oa-lin")
	if err := f.s.ApplyRunnerMicrosandboxReport("pool-oa-lin", domain.MicrosandboxReport{
		OnlineSeq: rLin.OnlineSeq, DoctorReady: msbBoolPtr(true), DockerReady: msbBoolPtr(true), CheckedAt: &checked,
	}); err != nil {
		t.Fatal(err)
	}
	pm = msbGetDefault(t, &f, owner, projID)["platformRunner"].(map[string]any)["microsandbox"].(map[string]any)
	if pm["os"] != "linux" || pm["arch"] != "arm64" || pm["readyCount"].(float64) != 1 {
		t.Fatalf("after Linux pool node ready, selected os/arch must be linux/arm64: %v", pm)
	}
}
