package httpapi

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/preview"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

type previewReleaseHost struct {
	preview.Host
	released chan struct{}
}

func (h *previewReleaseHost) ReleaseWorkspace(runID string) {
	h.Host.ReleaseWorkspace(runID)
	close(h.released)
}

func TestPreviewAPIAndPathGateway(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	root := t.TempDir()
	eng := engine.New(store, runtime.NewManager(filepath.Join(root, "workspaces")))
	svc := preview.NewService(store, preview.NewDBStore(store), preview.Config{
		PublicScheme: "http", FrameAncestors: "http://studio.test", MaxFiles: 20,
		MaxCompressed: 1 << 20, MaxExpanded: 1 << 20, DefaultRetention: time.Hour,
		FinalizationTimeout: time.Minute, SessionTTL: time.Hour,
	})
	eng.SetPreview(svc)
	host := &previewReleaseHost{Host: eng, released: make(chan struct{})}
	svc.SetHost(host)
	run := domain.Run{
		ID: "run-preview-api", Status: "succeeded",
		WorkflowSnapshot: domain.WorkflowDefinition{Preview: &domain.PreviewContract{Enabled: true, Kind: "static", SourcePath: "dist", SPAFallback: true}},
		Nodes:            map[string]*domain.NodeRun{},
	}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	workspace := eng.RunWorkspace(run.ID)
	if err := os.MkdirAll(filepath.Join(workspace, "dist", "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "dist", "index.html"), []byte("<html><head></head><body>hello<script src=\"/assets/app.js\"></script></body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "dist", "assets", "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !svc.BeginFinalization(run) {
		t.Fatal("finalization did not start")
	}
	// The preview becomes ready before the finalizer releases its workspace.
	// Test the archived site after release and avoid racing TempDir cleanup.
	select {
	case <-host.released:
	case <-time.After(5 * time.Second):
		t.Fatal("preview finalizer did not release the workspace")
	}
	if p, ok := store.PreviewByRun(run.ID); !ok || p.Status != domain.PreviewReady {
		t.Fatalf("preview status after release = %q, want ready", p.Status)
	}
	if _, err := os.Lstat(workspace); !os.IsNotExist(err) {
		t.Fatalf("expected the preview workspace to be removed, got %v", err)
	}

	h := New(store, eng, tracker.NewService(), "", "")
	req := httptest.NewRequest(http.MethodGet, "/api/runs/run-preview-api/preview", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("preview api %d %s", rec.Code, rec.Body.String())
	}

	sessionReq := httptest.NewRequest(http.MethodPost, "/api/runs/run-preview-api/preview/session", bytes.NewReader(nil))
	sessionReq.Host = "studio.test"
	sessionRec := httptest.NewRecorder()
	h.ServeHTTP(sessionRec, sessionReq)
	if sessionRec.Code != 200 {
		t.Fatalf("session %d %s", sessionRec.Code, sessionRec.Body.String())
	}
	var session struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(sessionRec.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(session.URL, "/preview/") || !strings.HasSuffix(session.URL, "/") {
		t.Fatalf("expected path preview URL, got %s", session.URL)
	}
	u, err := url.Parse(session.URL)
	if err != nil {
		t.Fatal(err)
	}
	token, _, ok := preview.ParsePreviewPath(u.Path)
	if !ok {
		t.Fatalf("could not parse token from %s", session.URL)
	}
	p, ok := store.PreviewByRun(run.ID)
	if !ok || p.ContentSHA256 == "" {
		t.Fatal("ready preview missing content hash")
	}
	if _, _, ok := store.PreviewBlob(p.ContentSHA256); !ok {
		t.Fatal("preview blob was not stored in the database")
	}

	pageReq := httptest.NewRequest(http.MethodGet, "/preview/"+token+"/", nil)
	pageReq.Host = "studio.test"
	pageReq.Header.Set("Accept", "text/html")
	pageRec := httptest.NewRecorder()
	h.ServeHTTP(pageRec, pageReq)
	if pageRec.Code != 200 || !strings.Contains(pageRec.Body.String(), "hello") {
		t.Fatalf("preview page %d %s", pageRec.Code, pageRec.Body.String())
	}
	if !strings.Contains(pageRec.Body.String(), `/preview/`+token+`/assets/app.js`) {
		t.Fatalf("path hosting should prefix root-relative assets: %s", pageRec.Body.String())
	}
	if strings.Contains(pageRec.Body.String(), `__AGENTFLOW_PREVIEW_BACKEND__`) {
		t.Fatalf("empty backend must not inject a backend global: %s", pageRec.Body.String())
	}
	if !strings.Contains(pageRec.Body.String(), `var root = "/preview/`+token+`";`) {
		t.Fatalf("preview page must keep client routes under the session path: %s", pageRec.Body.String())
	}
	if !strings.Contains(pageRec.Body.String(), `var routed = false;`) {
		t.Fatalf("a bundle without a router must keep the preview path from the start: %s", pageRec.Body.String())
	}
	routeReq := httptest.NewRequest(http.MethodGet, "/preview/"+token+"/skills/42", nil)
	routeReq.Host = "studio.test"
	routeReq.Header.Set("Accept", "text/html")
	routeRec := httptest.NewRecorder()
	h.ServeHTTP(routeRec, routeReq)
	if routeRec.Code != 200 || !strings.Contains(routeRec.Body.String(), "hello") || !strings.Contains(routeRec.Body.String(), `data-af-preview-history`) {
		t.Fatalf("refreshing a client route must serve the entry with the history shim: %d %s", routeRec.Code, routeRec.Body.String())
	}
	if csp := pageRec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "allow-same-origin") || !strings.Contains(csp, "frame-ancestors") || !strings.Contains(csp, "connect-src 'none'") {
		t.Fatalf("csp %q", csp)
	}
	if got := pageRec.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Fatalf("referrer %q", got)
	}
	strayReq := httptest.NewRequest(http.MethodGet, "/login?next=%2Fskills", nil)
	strayReq.Host = "studio.test"
	strayReq.Header.Set("Sec-Fetch-Mode", "navigate")
	strayReq.Header.Set("Sec-Fetch-Site", "same-origin")
	strayReq.Header.Set("Referer", "http://studio.test/preview/"+token+"/skills")
	strayRec := httptest.NewRecorder()
	h.ServeHTTP(strayRec, strayReq)
	if strayRec.Code != http.StatusSeeOther || strayRec.Header().Get("Location") != "/preview/"+token+"/login?next=%2Fskills" {
		t.Fatalf("navigation leaving the preview must return under its session path: %d %q", strayRec.Code, strayRec.Header().Get("Location"))
	}
	homeReq := httptest.NewRequest(http.MethodGet, "/", nil)
	homeReq.Host = "studio.test"
	homeReq.Header.Set("Sec-Fetch-Mode", "navigate")
	homeReq.Header.Set("Sec-Fetch-Site", "same-origin")
	homeReq.Header.Set("Referer", "http://studio.test/#/runs/run-preview-api")
	homeRec := httptest.NewRecorder()
	h.ServeHTTP(homeRec, homeReq)
	if homeRec.Code == http.StatusSeeOther || homeRec.Header().Get("Location") != "" {
		t.Fatalf("platform navigation must not be redirected: %d %q", homeRec.Code, homeRec.Header().Get("Location"))
	}

	assetReq := httptest.NewRequest(http.MethodGet, "/preview/"+token+"/assets/app.js", nil)
	assetReq.Host = "studio.test"
	assetRec := httptest.NewRecorder()
	h.ServeHTTP(assetRec, assetReq)
	if assetRec.Code != 200 || !strings.Contains(assetRec.Body.String(), "console.log") {
		t.Fatalf("asset %d %s", assetRec.Code, assetRec.Body.String())
	}

	guessReq := httptest.NewRequest(http.MethodGet, "/preview/deadbeefdeadbeefdeadbeefdeadbeef/", nil)
	guessReq.Host = "studio.test"
	guessRec := httptest.NewRecorder()
	h.ServeHTTP(guessRec, guessReq)
	if guessRec.Code == 200 {
		t.Fatal("guessed token must not serve preview")
	}

	badReq := httptest.NewRequest(http.MethodPost, "/api/runs/run-preview-api/preview/session", strings.NewReader(`{"backendUrl":"javascript:alert(1)"}`))
	badReq.Host = "studio.test"
	badReq.Header.Set("Content-Type", "application/json")
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid backend %d %s", badRec.Code, badRec.Body.String())
	}

	backendBody, _ := json.Marshal(map[string]string{"backendUrl": "https://api.example.com/v1"})
	backendReq := httptest.NewRequest(http.MethodPost, "/api/runs/run-preview-api/preview/session", bytes.NewReader(backendBody))
	backendReq.Host = "studio.test"
	backendReq.Header.Set("Content-Type", "application/json")
	backendRec := httptest.NewRecorder()
	h.ServeHTTP(backendRec, backendReq)
	if backendRec.Code != 200 {
		t.Fatalf("backend session %d %s", backendRec.Code, backendRec.Body.String())
	}
	var backendSession struct {
		URL        string `json:"url"`
		BackendURL string `json:"backendUrl"`
	}
	if err := json.Unmarshal(backendRec.Body.Bytes(), &backendSession); err != nil {
		t.Fatal(err)
	}
	if backendSession.BackendURL != "https://api.example.com/v1" {
		t.Fatalf("backendUrl %q", backendSession.BackendURL)
	}
	backendToken, _, ok := preview.ParsePreviewPath(mustParseURL(t, backendSession.URL).Path)
	if !ok {
		t.Fatalf("backend session url %s", backendSession.URL)
	}
	backedReq := httptest.NewRequest(http.MethodGet, "/preview/"+backendToken+"/", nil)
	backedReq.Host = "studio.test"
	backedReq.Header.Set("Accept", "text/html")
	backedRec := httptest.NewRecorder()
	h.ServeHTTP(backedRec, backedReq)
	if backedRec.Code != 200 || !strings.Contains(backedRec.Body.String(), `window.__AGENTFLOW_PREVIEW_BACKEND__="https://api.example.com/v1"`) {
		t.Fatalf("backend inject %d %s", backedRec.Code, backedRec.Body.String())
	}
	if !strings.Contains(backedRec.Body.String(), `window.fetch = function`) || !strings.Contains(backedRec.Body.String(), `XMLHttpRequest.prototype.open`) || !strings.Contains(backedRec.Body.String(), `navigator.sendBeacon`) {
		t.Fatalf("backend intercept missing: %s", backedRec.Body.String())
	}
	if csp := backedRec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "connect-src 'self' https://api.example.com") || strings.Contains(csp, "connect-src 'none'") {
		t.Fatalf("backend csp %q", csp)
	}

	// Test persisting backend URL via PUT /api/runs/:id/preview/backend
	persistBody, _ := json.Marshal(map[string]string{"backendUrl": "https://persisted-api.example.com"})
	persistReq := httptest.NewRequest(http.MethodPut, "/api/runs/run-preview-api/preview/backend", bytes.NewReader(persistBody))
	persistReq.Host = "studio.test"
	persistReq.Header.Set("Content-Type", "application/json")
	persistRec := httptest.NewRecorder()
	h.ServeHTTP(persistRec, persistReq)
	if persistRec.Code != 200 {
		t.Fatalf("persist backend failed %d %s", persistRec.Code, persistRec.Body.String())
	}
	var persistResp struct {
		Preview struct {
			BackendURL string `json:"backendUrl"`
		} `json:"preview"`
		Session struct {
			BackendURL string `json:"backendUrl"`
		} `json:"session"`
	}
	if err := json.Unmarshal(persistRec.Body.Bytes(), &persistResp); err != nil {
		t.Fatal(err)
	}
	if persistResp.Preview.BackendURL != "https://persisted-api.example.com" {
		t.Fatalf("expected preview backendUrl https://persisted-api.example.com, got %q", persistResp.Preview.BackendURL)
	}
	if persistResp.Session.BackendURL != "https://persisted-api.example.com" {
		t.Fatalf("expected session backendUrl https://persisted-api.example.com, got %q", persistResp.Session.BackendURL)
	}

	// Verify GET /api/runs/:id/preview returns the persisted backendUrl
	getReq := httptest.NewRequest(http.MethodGet, "/api/runs/run-preview-api/preview", nil)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)
	if getRec.Code != 200 {
		t.Fatalf("get preview %d %s", getRec.Code, getRec.Body.String())
	}
	var getResp struct {
		BackendURL string `json:"backendUrl"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getResp); err != nil {
		t.Fatal(err)
	}
	if getResp.BackendURL != "https://persisted-api.example.com" {
		t.Fatalf("expected persisted backendUrl from GET, got %q", getResp.BackendURL)
	}

	// Simulate another person visiting: POST /api/runs/:id/preview/session without backendUrl
	otherReq := httptest.NewRequest(http.MethodPost, "/api/runs/run-preview-api/preview/session", bytes.NewReader(nil))
	otherReq.Host = "studio.test"
	otherRec := httptest.NewRecorder()
	h.ServeHTTP(otherRec, otherReq)
	if otherRec.Code != 200 {
		t.Fatalf("other session %d %s", otherRec.Code, otherRec.Body.String())
	}
	var otherSession struct {
		URL        string `json:"url"`
		BackendURL string `json:"backendUrl"`
	}
	if err := json.Unmarshal(otherRec.Body.Bytes(), &otherSession); err != nil {
		t.Fatal(err)
	}
	if otherSession.BackendURL != "https://persisted-api.example.com" {
		t.Fatalf("other visitor must receive persisted backendUrl, got %q", otherSession.BackendURL)
	}
	otherToken, _, ok := preview.ParsePreviewPath(mustParseURL(t, otherSession.URL).Path)
	if !ok {
		t.Fatalf("parse token failed from %s", otherSession.URL)
	}
	otherPageReq := httptest.NewRequest(http.MethodGet, "/preview/"+otherToken+"/", nil)
	otherPageReq.Host = "studio.test"
	otherPageReq.Header.Set("Accept", "text/html")
	otherPageRec := httptest.NewRecorder()
	h.ServeHTTP(otherPageRec, otherPageReq)
	if otherPageRec.Code != 200 || !strings.Contains(otherPageRec.Body.String(), `window.__AGENTFLOW_PREVIEW_BACKEND__="https://persisted-api.example.com"`) {
		t.Fatalf("other visitor html must contain injected persisted backend: %s", otherPageRec.Body.String())
	}

	// Test clearing backend URL
	clearBody, _ := json.Marshal(map[string]string{"backendUrl": ""})
	clearReq := httptest.NewRequest(http.MethodPut, "/api/runs/run-preview-api/preview/backend", bytes.NewReader(clearBody))
	clearReq.Host = "studio.test"
	clearReq.Header.Set("Content-Type", "application/json")
	clearRec := httptest.NewRecorder()
	h.ServeHTTP(clearRec, clearReq)
	if clearRec.Code != 200 {
		t.Fatalf("clear backend %d %s", clearRec.Code, clearRec.Body.String())
	}
	pAfterClear, ok := store.PreviewByRun(run.ID)
	if !ok || pAfterClear.BackendURL != "" {
		t.Fatalf("expected backendUrl to be cleared, got %q", pAfterClear.BackendURL)
	}
}

func repositoryPreviewBackendFixture(t *testing.T) (http.Handler, string) {
	t.Helper()
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	root := t.TempDir()
	eng := engine.New(store, runtime.NewManager(filepath.Join(root, "workspaces")))
	svc := preview.NewService(store, nil, preview.Config{
		PublicScheme: "http", MaxFiles: 20, MaxCompressed: 1 << 20, MaxExpanded: 1 << 20,
		DefaultRetention: time.Hour, FinalizationTimeout: time.Minute, SessionTTL: time.Hour,
	})
	run := domain.Run{
		ID: "run-preview-site-backends", Status: "waiting",
		WorkflowSnapshot: domain.WorkflowDefinition{Preview: &domain.PreviewContract{
			Enabled: true, Kind: "static", SourcePath: "dist", IndexFile: "pages/start.html", SPAFallback: true,
		}},
		Repositories: []domain.RepositoryContext{
			{Name: "Storefront", WorkspaceDir: "shop"},
			{Name: "Backend only", WorkspaceDir: "api"},
			{Name: "Admin", WorkspaceDir: "admin"},
		},
		Nodes: map[string]*domain.NodeRun{
			domain.PreviewBuildNodeID: {NodeID: domain.PreviewBuildNodeID, Status: "succeeded", Attempt: 1},
		},
	}
	workspace := filepath.Join(root, "repo-preview")
	plan := run.RepositoryPreviewBuild(1)
	for i, repository := range run.Repositories {
		if i == 1 {
			continue
		}
		page := []byte("<!doctype html><html><head></head><body><h1>" + repository.Name + "</h1></body></html>")
		entry := filepath.Join(workspace, plan.SourcePath, domain.RepositoryPreviewSiteDir(i), plan.IndexFile)
		if err := os.MkdirAll(filepath.Dir(entry), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(entry, page, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pickerEntry := filepath.Join(workspace, plan.Artifact().Path)
	if err := os.MkdirAll(filepath.Dir(pickerEntry), 0o755); err != nil {
		t.Fatal(err)
	}
	// A legacy picker can include a directory before the site path.
	picker := `<!doctype html><html><head><link rel="stylesheet" href="/_sites.css"></head><body><main>` +
		`<a href="preview/_loopforge-sites/1/pages/start.html">Storefront</a>` +
		`<a href="../_loopforge-sites/3/pages/start.html">Admin</a></main></body></html>`
	if err := os.WriteFile(pickerEntry, []byte(picker), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, plan.SourcePath, "_sites.css"), []byte("main{color:navy}"), 0o644); err != nil {
		t.Fatal(err)
	}
	run.Artifacts = []domain.Artifact{{
		ID: "preview-picker", RunID: run.ID, NodeID: domain.PreviewBuildNodeID, Attempt: 1,
		Name: plan.Artifact().Name, Path: plan.Artifact().Path,
	}}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if !svc.ArchiveBuiltPreview(run) {
		t.Fatal("could not queue the repository preview")
	}
	p, ok := store.PreviewByRun(run.ID)
	if !ok {
		t.Fatal("preview was not created")
	}
	if err := svc.ArchiveLocal(t.Context(), run, p, workspace); err != nil {
		t.Fatal(err)
	}
	eng.SetPreview(svc)
	return New(store, eng, tracker.NewService(), "", ""), "/api/runs/" + run.ID + "/preview"
}

func TestRepositoryPreviewSiteBackendAPI(t *testing.T) {
	h, apiPath := repositoryPreviewBackendFixture(t)
	request := func(method, target, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Host = "studio.test"
		req.Header.Set("Accept", "text/html, application/json")
		req.Header.Set("Content-Type", "application/json")
		if strings.HasPrefix(target, "/preview/") && strings.HasSuffix(target, "/") {
			req.Header.Set("If-Modified-Since", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat))
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s = %d, want %d: %s", method, target, rec.Code, status, rec.Body.String())
		}
		return rec
	}
	newSession := func() string {
		t.Helper()
		rec := request(http.MethodPost, apiPath+"/session", "", http.StatusOK)
		var session struct{ URL string }
		if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
			t.Fatal(err)
		}
		return mustParseURL(t, session.URL).Path
	}
	assertBackend := func(target, backend string) {
		t.Helper()
		rec := request(http.MethodGet, target, "", http.StatusOK)
		csp := rec.Header().Get("Content-Security-Policy")
		if backend == "" {
			if strings.Contains(rec.Body.String(), "__AGENTFLOW_PREVIEW_BACKEND__") || !strings.Contains(csp, "connect-src 'none';") {
				t.Fatalf("cleared backend was still injected: %s", csp)
			}
		} else if !strings.Contains(rec.Body.String(), "window.__AGENTFLOW_PREVIEW_BACKEND__="+strconv.Quote(backend)) ||
			!strings.Contains(csp, "connect-src 'self' "+backend+";") {
			t.Fatalf("unexpected backend at %s: %s", target, csp)
		}
	}

	request(http.MethodPut, apiPath+"/backend", "{\"backendUrl\":\"https://default.example.test\"}", http.StatusOK)
	session := newSession()
	first := session + domain.RepositoryPreviewSiteDir(0) + "/"
	hub := request(http.MethodGet, session, "", http.StatusOK).Body.String()
	if !strings.Contains(hub, `href="`+first+`">Storefront`) || !strings.Contains(hub, `href="`+session+`_sites.css"`) {
		t.Fatalf("unexpected picker links: %s", hub)
	}
	if css := request(http.MethodGet, session+"_sites.css", "", http.StatusOK).Body.String(); css != "main{color:navy}" {
		t.Fatalf("picker stylesheet: %q", css)
	}
	admin := session + domain.RepositoryPreviewSiteDir(2) + "/settings/"
	assertBackend(first, "https://default.example.test")
	assertBackend(admin, "https://default.example.test")
	request(http.MethodPut, apiPath+"/sites/2/backend", "{\"backendUrl\":\"https://missing.example.test\"}", http.StatusNotFound)
	request(http.MethodPut, apiPath+"/sites/03/backend", "{\"backendUrl\":\"https://invalid.example.test\"}", http.StatusNotFound)
	request(http.MethodPut, apiPath+"/sites/3/backend", "{\"backendUrl\":\"ftp://invalid.example.test\"}", http.StatusBadRequest)

	request(http.MethodPut, apiPath+"/sites/1/backend", "{\"backendUrl\":\"https://shop.example.test\"}", http.StatusOK)
	request(http.MethodPut, apiPath+"/sites/3/backend", "{\"backendUrl\":\"https://admin.example.test#fragment\"}", http.StatusOK)
	assertBackend(first, "https://shop.example.test")
	assertBackend(admin, "https://admin.example.test")
	request(http.MethodPut, apiPath+"/sites/1/backend", "{\"backendUrl\":\"\"}", http.StatusOK)
	assertBackend(first, "")
	assertBackend(admin, "https://admin.example.test")
	assertBackend(newSession()+domain.RepositoryPreviewSiteDir(2)+"/", "https://admin.example.test")

	rec := request(http.MethodGet, apiPath, "", http.StatusOK)
	var info struct {
		BackendURL    string
		SiteBackends  map[string]string
		SiteSearchMin int
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{domain.RepositoryPreviewSiteDir(0): "", domain.RepositoryPreviewSiteDir(2): "https://admin.example.test"}
	if info.BackendURL != "https://default.example.test" || !maps.Equal(info.SiteBackends, expected) || info.SiteSearchMin != 5 {
		t.Fatalf("unexpected persisted backend configuration: %+v", info)
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
