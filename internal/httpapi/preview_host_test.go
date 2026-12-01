package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/previewenv"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

func TestPreviewHostSettingLifecycle(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	users := map[string]domain.User{}
	for _, name := range []string{"ph-admin", "ph-member"} {
		if err := st.PutUser(domain.User{LoginName: name}); err != nil {
			t.Fatal(err)
		}
		users[name], _ = st.UserByLoginName(name)
	}
	if _, err := st.GrantPlatformAdmin("ph-admin"); err != nil {
		t.Fatal(err)
	}
	session := func(id string) string {
		plain := "afr_" + id
		sum := sha256.Sum256([]byte(plain))
		report := &domain.RunnerPreviewHost{HostIP: "192.0.2.10", EdgePort: 8088}
		version := domain.RunnerVersionComposePreview
		if id == "ph-old" {
			version, report = domain.RunnerVersionFeishu, nil
		}
		if err := st.PutRunner(domain.Runner{ID: id, Status: domain.RunnerStatusOnline, RunnerVersion: version, SessionTokenHash: hex.EncodeToString(sum[:])}); err != nil {
			t.Fatal(err)
		}
		if err := st.SetRunnerPreviewHost(id, report); err != nil {
			t.Fatal(err)
		}
		return plain
	}
	hostToken, otherToken := session("ph-host"), session("ph-other")
	session("ph-old")

	eng := engine.New(st, nil)
	d := &deps{repo: st, engine: eng}
	runners := &runnersHandlers{deps: d}
	h := &previewHostHandlers{deps: d, runners: runners}
	call := func(user string, handler gin.HandlerFunc, method, id, body string) *httptest.ResponseRecorder {
		c, rec := workbenchContext(users[user], method, "/", bytes.NewBufferString(body))
		c.Params = gin.Params{{Key: "id", Value: id}}
		handler(c)
		return rec
	}
	view := func(rec *httptest.ResponseRecorder) previewHostView {
		t.Helper()
		var out previewHostView
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("response = %d %s", rec.Code, rec.Body.String())
		}
		return out
	}
	runnerCall := func(token string, handler gin.HandlerFunc, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		c.Request.Header.Set("Authorization", "Bearer "+token)
		handler(c)
		return rec
	}
	selfConfig := func(token string) map[string]any {
		t.Helper()
		rec := runnerCall(token, h.selfConfig, "")
		var out map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("self config = %d %s", rec.Code, rec.Body.String())
		}
		return out
	}
	heartbeatVersion := func(token string) float64 {
		t.Helper()
		rec := runnerCall(token, runners.runnerHeartbeat, `{"status":"idle","previewHost":{"hostIp":"192.0.2.10","edgePort":8088,"caddyRunning":true,"verify":"waiting"}}`)
		var out map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("heartbeat = %d %s", rec.Code, rec.Body.String())
		}
		version, _ := out["previewConfigVersion"].(float64)
		return version
	}

	// Off: the problem points at the runners page.
	if got := view(call("ph-member", h.get, http.MethodGet, "", "")); got.Enabled || got.Source != "" || got.CanManage || !strings.Contains(got.Problem, "设为预览主机") {
		t.Fatalf("initial view = %+v", got)
	}
	if v := heartbeatVersion(hostToken); v != 0 {
		t.Fatalf("heartbeat before designation = %v", v)
	}
	if r, _ := st.Runner("ph-host"); r.PreviewHost == nil || !r.PreviewHost.CaddyRunning || r.PreviewHost.ReportedAt.IsZero() {
		t.Fatalf("heartbeat did not store the preview host report: %+v", r.PreviewHost)
	}
	if got := selfConfig(hostToken); got["previewHost"] != false || got["secret"] != nil {
		t.Fatalf("self config before designation = %v", got)
	}

	// Only platform administrators, only 0.14.2+ runners.
	if rec := call("ph-member", h.set, http.MethodPut, "ph-host", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("member set = %d", rec.Code)
	}
	if rec := call("ph-admin", h.set, http.MethodPut, "ph-old", `{"baseUrl":"http://{id}.192-0-2-11.sslip.io:8088"}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), domain.RunnerVersionComposePreview) {
		t.Fatalf("old runner set = %d %s", rec.Code, rec.Body.String())
	}
	if rec := call("ph-admin", h.set, http.MethodPut, "ph-host", `{"baseUrl":"http://fixed.example:8088"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad base url = %d %s", rec.Code, rec.Body.String())
	}

	// The default URL comes from the reported host IP and edge port.
	set := call("ph-admin", h.set, http.MethodPut, "ph-host", "")
	got := view(set)
	if !got.Enabled || got.Source != engine.ComposePreviewSourceSettings || got.BaseURL != "http://{id}.192-0-2-10.sslip.io:8088" || !got.SecretSet || got.Version != 1 || !got.CanManage || got.Runner == nil {
		t.Fatalf("set view = %+v", got)
	}
	stored, _ := st.ComposePreviewHost()
	if len(stored.Secret) != 64 || strings.Contains(set.Body.String(), stored.Secret) {
		t.Fatalf("secret %d bytes, or leaked: %s", len(stored.Secret), set.Body.String())
	}
	if v := heartbeatVersion(hostToken); v != 1 {
		t.Fatalf("host heartbeat version = %v", v)
	}
	if v := heartbeatVersion(otherToken); v != 0 {
		t.Fatalf("other runner heartbeat version = %v", v)
	}
	if got := selfConfig(hostToken); got["previewHost"] != true || got["secret"] != stored.Secret || got["version"] != float64(1) {
		t.Fatalf("host self config = %v", got)
	}
	if got := selfConfig(otherToken); got["previewHost"] != false || got["secret"] != nil {
		t.Fatalf("other runner got the secret: %v", got)
	}
	if rec := runnerCall("afr_wrong", h.selfConfig, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad session = %d", rec.Code)
	}
	for _, rec := range []*httptest.ResponseRecorder{call("ph-member", h.get, http.MethodGet, "", ""), call("ph-admin", h.get, http.MethodGet, "", "")} {
		if strings.Contains(rec.Body.String(), stored.Secret) {
			t.Fatal("GET /api/preview-host leaked the secret")
		}
	}

	// Editing the URL keeps the secret; the version still moves.
	got = view(call("ph-admin", h.set, http.MethodPut, "ph-host", `{"baseUrl":"http://{id}.preview.example:8088"}`))
	if again, _ := st.ComposePreviewHost(); again.Secret != stored.Secret || got.Version != 2 || got.BaseURL != "http://{id}.preview.example:8088" {
		t.Fatalf("url edit: %+v", got)
	}

	// Rotation: admins only, the current host only, new secret, version+1.
	if rec := call("ph-member", h.rotate, http.MethodPost, "ph-host", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("member rotate = %d", rec.Code)
	}
	if rec := call("ph-admin", h.rotate, http.MethodPost, "ph-other", ""); rec.Code != http.StatusConflict {
		t.Fatalf("rotate other runner = %d", rec.Code)
	}
	rotated := call("ph-admin", h.rotate, http.MethodPost, "ph-host", "")
	got = view(rotated)
	after, _ := st.ComposePreviewHost()
	if got.Version != 3 || after.Secret == stored.Secret || strings.Contains(rotated.Body.String(), after.Secret) {
		t.Fatalf("rotate: %+v", got)
	}
	if v := heartbeatVersion(hostToken); v != 3 {
		t.Fatalf("heartbeat after rotate = %v", v)
	}
	// The host learns the mode from its preview config: grace after a
	// graceful rotation, none after an immediate one.
	if got := selfConfig(hostToken); got["grace"] != true || got["secret"] != after.Secret {
		t.Fatalf("self config after graceful rotate = %v", got)
	}
	if rec := call("ph-admin", h.rotate, http.MethodPost, "ph-host", `{"immediate":true}`); rec.Code != http.StatusOK {
		t.Fatalf("immediate rotate = %d %s", rec.Code, rec.Body.String())
	}
	revoked, _ := st.ComposePreviewHost()
	if got := selfConfig(hostToken); got["grace"] != false || got["secret"] != revoked.Secret || got["version"] != float64(revoked.Version) {
		t.Fatalf("self config after immediate rotate = %v", got)
	}
	after = revoked

	// Moving the host to another runner issues a new secret.
	view(call("ph-admin", h.set, http.MethodPut, "ph-other", ""))
	moved, _ := st.ComposePreviewHost()
	if moved.RunnerID != "ph-other" || moved.Secret == after.Secret || moved.Version != 5 {
		t.Fatalf("move: %+v", moved)
	}
	if got := selfConfig(hostToken); got["previewHost"] != false {
		t.Fatalf("previous host still gets config: %v", got)
	}

	// Clear: admins only, the current host only.
	if rec := call("ph-member", h.clear, http.MethodDelete, "ph-other", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("member clear = %d", rec.Code)
	}
	if rec := call("ph-admin", h.clear, http.MethodDelete, "ph-host", ""); rec.Code != http.StatusConflict {
		t.Fatalf("clear non-host = %d", rec.Code)
	}
	if got := view(call("ph-admin", h.clear, http.MethodDelete, "ph-other", "")); got.Enabled || got.RunnerID != "" {
		t.Fatalf("clear view = %+v", got)
	}
	if v := heartbeatVersion(otherToken); v != 0 {
		t.Fatalf("heartbeat after clear = %v", v)
	}

	// Environment variables win, and the page cannot change them.
	eng.SetComposePreview(engine.ComposePreviewConfig{RunnerID: "ph-host", BaseURL: "http://{id}.env.example:8088", Secret: []byte(strings.Repeat("e", 32))})
	if got := view(call("ph-admin", h.get, http.MethodGet, "", "")); got.Source != engine.ComposePreviewSourceEnv || got.CanManage || got.RunnerID != "ph-host" || got.Version == 0 {
		t.Fatalf("env view = %+v", got)
	}
	if rec := call("ph-admin", h.set, http.MethodPut, "ph-other", ""); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "AGENTFLOW_COMPOSE_PREVIEW_") {
		t.Fatalf("set under env = %d %s", rec.Code, rec.Body.String())
	}
	if got := selfConfig(hostToken); got["secret"] != strings.Repeat("e", 32) {
		t.Fatalf("env host self config = %v", got)
	}
	// A runner that stops reporting has its report cleared.
	if rec := runnerCall(hostToken, runners.runnerHeartbeat, `{"status":"idle"}`); rec.Code != http.StatusOK {
		t.Fatalf("plain heartbeat = %d", rec.Code)
	}
	if r, _ := st.Runner("ph-host"); r.PreviewHost != nil {
		t.Fatalf("report not cleared: %+v", r.PreviewHost)
	}
}

// S2/S3/S6: an explicit-secret runner cannot be chosen, tickets wait for the
// host to sync the current secret, and only admins see the edge error.
func TestPreviewHostSecretSyncAndRedaction(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	users := map[string]domain.User{}
	for _, name := range []string{"ps-admin", "ps-owner"} {
		if err := st.PutUser(domain.User{LoginName: name}); err != nil {
			t.Fatal(err)
		}
		users[name], _ = st.UserByLoginName(name)
	}
	if _, err := st.GrantPlatformAdmin("ps-admin"); err != nil {
		t.Fatal(err)
	}
	for id, report := range map[string]*domain.RunnerPreviewHost{
		"ps-explicit": {HostIP: "192.0.2.11", EdgePort: 8088, SecretSource: domain.PreviewSecretExplicit},
		"ps-host":     {HostIP: "192.0.2.10", EdgePort: 8088, SecretSource: domain.PreviewSecretPlatform, Error: "lf-caddy is not running"},
	} {
		if err := st.PutRunner(domain.Runner{ID: id, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
			t.Fatal(err)
		}
		if err := st.SetRunnerPreviewHost(id, report); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.PutProject(domain.Project{ID: "ps-proj", Name: "P", OwnerID: users["ps-owner"].ID}); err != nil {
		t.Fatal(err)
	}
	env := domain.PreviewEnvironment{ID: domain.PreviewEnvID("ps-issue", "repo"), ProjectID: "ps-proj", RepositoryID: "repo", RunnerID: "ps-host", Status: domain.PreviewEnvReady}
	if err := repo.SeedPreviewEnvironment(st, env, ""); err != nil {
		t.Fatal(err)
	}
	d := &deps{repo: st, engine: engine.New(st, nil)}
	h := &previewHostHandlers{deps: d, runners: &runnersHandlers{deps: d}}
	envs := &previewEnvHandlers{deps: d}
	call := func(user string, handler gin.HandlerFunc, method, id, body string) *httptest.ResponseRecorder {
		c, rec := workbenchContext(users[user], method, "/", bytes.NewBufferString(body))
		c.Params = gin.Params{{Key: "id", Value: id}}
		handler(c)
		return rec
	}
	if rec := call("ps-admin", h.set, http.MethodPut, "ps-explicit", ""); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "LOOPFORGE_PREVIEW_SECRET") {
		t.Fatalf("explicit-secret runner set = %d %s", rec.Code, rec.Body.String())
	}
	if rec := call("ps-admin", h.set, http.MethodPut, "ps-host", ""); rec.Code != http.StatusOK {
		t.Fatalf("set = %d %s", rec.Code, rec.Body.String())
	}
	// The host still reports configVersion 0: tickets wait.
	if rec := call("ps-owner", envs.ticket, http.MethodPost, env.ID, ""); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "同步") {
		t.Fatalf("ticket before sync = %d %s", rec.Code, rec.Body.String())
	}
	if err := st.SetRunnerPreviewHost("ps-host", &domain.RunnerPreviewHost{HostIP: "192.0.2.10", EdgePort: 8088, SecretSource: domain.PreviewSecretPlatform, ConfigVersion: 1, Error: "lf-caddy is not running"}); err != nil {
		t.Fatal(err)
	}
	if rec := call("ps-owner", envs.ticket, http.MethodPost, env.ID, ""); rec.Code != http.StatusOK {
		t.Fatalf("ticket after sync = %d %s", rec.Code, rec.Body.String())
	}
	before, _ := st.ComposePreviewHost()
	if rec := call("ps-admin", h.rotate, http.MethodPost, "ps-host", ""); rec.Code != http.StatusOK {
		t.Fatalf("rotate = %d", rec.Code)
	}
	after, _ := st.ComposePreviewHost()
	if after.PreviousSecret != before.Secret || after.Secret == before.Secret {
		t.Fatalf("rotation did not keep the old secret for the grace window")
	}
	// Right after a rotation the host still verifies with the old secret:
	// tickets are signed with it instead of being refused.
	ticketSecret := func() string {
		t.Helper()
		rec := call("ps-owner", envs.ticket, http.MethodPost, env.ID, "")
		var body struct{ URL string }
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
			t.Fatalf("ticket = %d %s", rec.Code, rec.Body.String())
		}
		u, _ := url.Parse(body.URL)
		for _, secret := range []string{before.Secret, after.Secret} {
			if previewenv.VerifyTicket([]byte(secret), u.Query().Get(previewenv.TicketParam), env.ID, time.Now(), previewenv.NewNonces()) == nil {
				return secret
			}
		}
		t.Fatal("ticket verifies with neither secret")
		return ""
	}
	if ticketSecret() != before.Secret {
		t.Fatal("ticket during sync not signed with the previous secret")
	}
	if err := st.SetRunnerPreviewHost("ps-host", &domain.RunnerPreviewHost{HostIP: "192.0.2.10", EdgePort: 8088, SecretSource: domain.PreviewSecretPlatform, ConfigVersion: after.Version, Error: "lf-caddy is not running"}); err != nil {
		t.Fatal(err)
	}
	if ticketSecret() != after.Secret {
		t.Fatal("ticket after sync not signed with the new secret")
	}
	// After the grace window the previous secret is gone (and purged).
	if err := st.DB.Table("compose_preview_hosts").Where("id = ?", "default").Update("previous_until", time.Now().UTC().Add(-time.Second)).Error; err != nil {
		t.Fatal(err)
	}
	if expired, _ := st.ComposePreviewHost(); expired.PreviousSecret != "" {
		t.Fatal("expired previous secret still served")
	}
	if err := st.ExpireComposePreviewPreviousSecret(time.Now()); err != nil {
		t.Fatal(err)
	}
	var left int64
	st.DB.Table("compose_preview_hosts").Where("previous_secret <> ''").Count(&left)
	if left != 0 {
		t.Fatal("expired previous secret not purged")
	}

	// Immediate rotation (suspected leak): nothing of the old secret is
	// kept, so tickets wait for the host instead of using it, and the host
	// is told not to grant old cookies any grace.
	leaked, _ := st.ComposePreviewHost()
	if rec := call("ps-admin", h.rotate, http.MethodPost, "ps-host", `{"immediate":true}`); rec.Code != http.StatusOK {
		t.Fatalf("immediate rotate = %d %s", rec.Code, rec.Body.String())
	}
	now, _ := st.ComposePreviewHost()
	if now.PreviousSecret != "" || now.Secret == leaked.Secret || now.Version != leaked.Version+1 {
		t.Fatalf("immediate rotation kept the old secret: %+v", now)
	}
	if rec := call("ps-owner", envs.ticket, http.MethodPost, env.ID, ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("ticket after immediate rotation = %d %s", rec.Code, rec.Body.String())
	}
	// The query form works too, and a graceful rotation answers grace:true.
	c, rec := workbenchContext(users["ps-admin"], http.MethodPost, "/?immediate=1", bytes.NewBufferString(""))
	c.Params = gin.Params{{Key: "id", Value: "ps-host"}}
	h.rotate(c)
	if again, _ := st.ComposePreviewHost(); rec.Code != http.StatusOK || again.PreviousSecret != "" {
		t.Fatalf("?immediate=1 rotate = %d, previous kept=%v", rec.Code, again.PreviousSecret != "")
	}
	for body, grace := range map[string]bool{`{"immediate":true}`: false, "": true} {
		if rec := call("ps-admin", h.rotate, http.MethodPost, "ps-host", body); rec.Code != http.StatusOK {
			t.Fatalf("rotate %q = %d", body, rec.Code)
		}
		cfg := h.engine.ComposePreview()
		if got := len(cfg.PreviousSecret) > 0; got != grace {
			t.Fatalf("rotate %q: grace = %v", body, got)
		}
	}
	// Edge error text: admins only, in both the host view and the runner list.
	for user, visible := range map[string]bool{"ps-admin": true, "ps-owner": false} {
		for _, rec := range []*httptest.ResponseRecorder{call(user, h.get, http.MethodGet, "", ""), call(user, h.runners.runners, http.MethodGet, "", "")} {
			if strings.Contains(rec.Body.String(), "lf-caddy is not running") != visible {
				t.Fatalf("%s sees edge error = %v: %s", user, !visible, rec.Body.String())
			}
		}
	}
}

// B2: re-registering with the preview host's public runner id must not give
// another user the platform preview secret.
func TestPreviewHostSecretNotObtainableByReregistering(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	users := map[string]domain.User{}
	for _, name := range []string{"b2-admin", "b2-ops", "b2-member"} {
		if err := st.PutUser(domain.User{LoginName: name}); err != nil {
			t.Fatal(err)
		}
		users[name], _ = st.UserByLoginName(name)
	}
	if _, err := st.GrantPlatformAdmin("b2-admin"); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRunner(domain.Runner{ID: "b2-host", OwnerUserID: users["b2-ops"].ID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionComposePreview}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRunnerPreviewHost("b2-host", &domain.RunnerPreviewHost{HostIP: "192.0.2.10", EdgePort: 8088, SecretSource: domain.PreviewSecretPlatform}); err != nil {
		t.Fatal(err)
	}
	d := &deps{repo: st, engine: engine.New(st, nil)}
	runners := &runnersHandlers{deps: d, runnerBindCodes: map[string]runnerBindCode{}}
	h := &previewHostHandlers{deps: d, runners: runners}
	c, rec := workbenchContext(users["b2-admin"], http.MethodPut, "/", bytes.NewBufferString(""))
	c.Params = gin.Params{{Key: "id", Value: "b2-host"}}
	h.set(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("set = %d %s", rec.Code, rec.Body.String())
	}
	secret := func() string { host, _ := st.ComposePreviewHost(); return host.Secret }()

	c, rec = workbenchContext(users["b2-member"], http.MethodPost, "/", bytes.NewBufferString(`{"runnerId":"b2-host","name":"x","version":"`+domain.RunnerVersionComposePreview+`"}`))
	// The member presents their own login credential (resolved from the context).
	c.Request.Header.Set("Authorization", "Bearer afp_member-token")
	runners.runnerRegister(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("member registration = %d %s", rec.Code, rec.Body.String())
	}
	var reg struct {
		RunnerID     string `json:"runnerId"`
		SessionToken string `json:"sessionToken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reg); err != nil {
		t.Fatal(err)
	}
	cfg := httptest.NewRecorder()
	gc, _ := gin.CreateTestContext(cfg)
	gc.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	gc.Request.Header.Set("Authorization", "Bearer "+reg.SessionToken)
	h.selfConfig(gc)
	if reg.RunnerID == "" || reg.RunnerID == "b2-host" {
		t.Fatalf("member reused the preview host id: %q", reg.RunnerID)
	}
	if cfg.Code != http.StatusOK || strings.Contains(cfg.Body.String(), secret) || !strings.Contains(cfg.Body.String(), `"previewHost":false`) {
		t.Fatalf("new runner %s got: %d %s", reg.RunnerID, cfg.Code, cfg.Body.String())
	}
	if r, _ := st.Runner("b2-host"); r.OwnerUserID != users["b2-ops"].ID {
		t.Fatalf("preview host ownership changed: %d", r.OwnerUserID)
	}
	if host, _ := st.ComposePreviewHost(); host.RunnerID != "b2-host" {
		t.Fatalf("preview host moved: %+v", host)
	}
}

// The connect command prefers AGENTFLOW_PUBLIC_URL; malformed values are ignored.
func TestRunnerBindCodeCarriesPublicURL(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutUser(domain.User{LoginName: "pu-user"}); err != nil {
		t.Fatal(err)
	}
	user, _ := st.UserByLoginName("pu-user")
	h := &runnersHandlers{deps: &deps{repo: st}, runnerBindCodes: map[string]runnerBindCode{}}
	for env, want := range map[string]string{
		"https://loopforge.example.com/": "https://loopforge.example.com",
		"http://192.0.2.5:8090":          "http://192.0.2.5:8090",
		"loopforge.example.com":          "",
		"https://x.example/sub":          "",
		"":                               "",
	} {
		t.Setenv("AGENTFLOW_PUBLIC_URL", env)
		c, rec := workbenchContext(user, http.MethodPost, "/", bytes.NewBufferString("{}"))
		h.issueRunnerBindCode(c)
		var out struct {
			Code      string `json:"code"`
			PublicURL string `json:"publicUrl"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Code == "" || out.PublicURL != want {
			t.Fatalf("AGENTFLOW_PUBLIC_URL=%q: %d %s", env, rec.Code, rec.Body.String())
		}
	}
}
