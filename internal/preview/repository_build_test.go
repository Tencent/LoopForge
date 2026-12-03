package preview

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestRepositoryPreviewServesAndDownloadsBothSites(t *testing.T) {
	svc, store := cvSPreviewService(t)
	workspace := t.TempDir()
	run := domain.Run{
		ID: "multi-repo-preview", Status: "waiting",
		WorkflowSnapshot: domain.WorkflowDefinition{Preview: &domain.PreviewContract{
			Enabled: true, SourcePath: "dist", IndexFile: "public build/start.html", SPAFallback: true,
		}},
		Repositories: []domain.RepositoryContext{
			{Name: "Inventory API", WorkspaceDir: "api"},
			{Name: "Storefront", WorkspaceDir: "shop"},
			{Name: "Tools <Admin>", WorkspaceDir: "admin"},
		},
		Nodes: map[string]*domain.NodeRun{
			domain.PreviewBuildNodeID: {NodeID: domain.PreviewBuildNodeID, Status: "succeeded", Attempt: 2},
		},
	}
	plan := run.RepositoryPreviewBuild(2)
	shop := domain.RepositoryPreviewSiteDir(1)
	admin := domain.RepositoryPreviewSiteDir(2)
	writePreviewFixture(t, workspace, "api/go.mod", "module example.com/api")
	writePreviewFixture(t, workspace, "api/package.json", `{"scripts":{"test":"vitest run"}}`)
	writePreviewFixture(t, workspace, "shop/package.json", `{"devDependencies":{"vite":"1"}}`)
	writePreviewFixture(t, workspace, "admin/frontend/index.html", "<html>source</html>")
	writePreviewFixture(t, workspace, "dist/index.html", "<html>legacy site</html>")
	build, err := InspectRepositoryBuild(workspace, plan)
	if err != nil {
		t.Fatal(err)
	}
	writePreviewFixture(t, workspace, path.Join(plan.SourcePath, shop, plan.IndexFile), `<html><head><script src="/assets/app.js"></script></head><body>shop</body></html>`)
	if err := build.PublishIndex(); err == nil || !strings.Contains(err.Error(), "Tools <Admin>") {
		t.Fatalf("a missing frontend must fail by repository: %v", err)
	}
	writePreviewFixture(t, workspace, path.Join(plan.SourcePath, shop, "assets/app.js"), `history.pushState(null,"","/cart"); const logo = "/assets/shop.png";`)
	writePreviewFixture(t, workspace, path.Join(plan.SourcePath, admin, plan.IndexFile), `<html><head><script src="/assets/app.js"></script></head><body>admin</body></html>`)
	writePreviewFixture(t, workspace, path.Join(plan.SourcePath, admin, "assets/app.js"), `console.log("admin")`)
	if err := build.PublishIndex(); err != nil {
		t.Fatal(err)
	}
	if got := run.BuiltPreviewSource(); got != "dist" {
		t.Fatalf("a run without the new artifact must keep the legacy source: %q", got)
	}
	run.Artifacts = []domain.Artifact{{
		ID: "multi-preview-entry", RunID: run.ID, NodeID: domain.PreviewBuildNodeID, Attempt: 2,
		Name: plan.Artifact().Name, Path: plan.Artifact().Path,
	}}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	storedRun, ok := store.Run(run.ID)
	if !ok || !svc.ArchiveBuiltPreview(storedRun) {
		t.Fatal("the build must queue an archive for its own staging directory")
	}
	p, ok := store.PreviewByRun(run.ID)
	if !ok || p.SourcePath != plan.SourcePath {
		t.Fatalf("archive source = %+v", p)
	}
	if err := svc.ArchiveLocal(context.Background(), storedRun, p, workspace); err != nil {
		t.Fatal(err)
	}
	p, _ = store.PreviewByRun(run.ID)
	_, rawURL, err := svc.CreateSession(p, nil, "https://api.example.test")
	if err != nil {
		t.Fatal(err)
	}
	baseURL, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	get := func(rel string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, rawURL+rel, nil)
		req.Header.Set("Accept", "text/html")
		rec := httptest.NewRecorder()
		svc.ServeHTTP(rec, req)
		return rec
	}
	hub := get("")
	if hub.Code != http.StatusOK || !strings.Contains(hub.Body.String(), `<base href="`+baseURL.Path+`public%20build/">`) ||
		!strings.Contains(hub.Body.String(), `href="`+baseURL.Path+shop+`/"`) ||
		!strings.Contains(hub.Body.String(), `Tools &lt;Admin&gt;`) ||
		strings.Contains(hub.Body.String(), "Inventory API") || strings.Contains(hub.Body.String(), "legacy site") {
		t.Fatalf("unexpected site list: %d %s", hub.Code, hub.Body.String())
	}
	if redirect := get(shop + "/public%20build/start.html?cart=1"); redirect.Code != http.StatusFound || redirect.Header().Get("Location") != baseURL.Path+shop+"/?cart=1" {
		t.Fatalf("site index redirect = %d %s", redirect.Code, redirect.Header().Get("Location"))
	}
	shopRoute := get(shop + "/cart/")
	if shopRoute.Code != http.StatusOK || !strings.Contains(shopRoute.Body.String(), `src="`+baseURL.Path+shop+`/assets/app.js"`) ||
		!strings.Contains(shopRoute.Body.String(), `var routed = true;`) || !strings.Contains(shopRoute.Body.String(), `https://api.example.test`) {
		t.Fatalf("shop SPA fallback must use its own base and backend: %d %s", shopRoute.Code, shopRoute.Body.String())
	}
	adminIndex := get(admin + "/")
	if adminIndex.Code != http.StatusOK || !strings.Contains(adminIndex.Body.String(), `<body>admin</body>`) || !strings.Contains(adminIndex.Body.String(), `var routed = false;`) {
		t.Fatalf("admin site picked up another site's router: %d %s", adminIndex.Code, adminIndex.Body.String())
	}
	if js := get(shop + "/assets/app.js"); js.Code != http.StatusOK || !strings.Contains(js.Body.String(), baseURL.Path+shop+"/assets/shop.png") {
		t.Fatalf("shop assets resolved outside the site: %d %s", js.Code, js.Body.String())
	}
	if js := get(admin + "/assets/app.js"); js.Code != http.StatusOK || js.Body.String() != `console.log("admin")` {
		t.Fatalf("same-named asset was overwritten: %d %s", js.Code, js.Body.String())
	}
	if unknown := get(domain.RepositoryPreviewSiteDir(0) + "/"); unknown.Code != http.StatusNotFound {
		t.Fatalf("non-frontend repository should have no site: %d", unknown.Code)
	}
	stray := httptest.NewRequest(http.MethodGet, "https://preview.example/login?q=1", nil)
	stray.Header.Set("Referer", rawURL+shop+"/cart")
	stray.Header.Set("Sec-Fetch-Mode", "navigate")
	stray.Header.Set("Sec-Fetch-Site", "same-origin")
	if target, ok := svc.StrayNavigationTarget(stray); !ok || target != baseURL.Path+shop+"/login?q=1" {
		t.Fatalf("stray navigation lost the site: %q %v", target, ok)
	}

	download, err := svc.OpenDownload(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	defer download.Close()
	data, err := io.ReadAll(download)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{plan.IndexFile, shop + "/assets/app.js", admin + "/assets/app.js"} {
		file, err := bundle.Open(item)
		if err != nil {
			t.Fatalf("ZIP missing %s: %v", item, err)
		}
		if item == plan.IndexFile {
			raw, err := io.ReadAll(file)
			if err != nil || !strings.Contains(string(raw), `href="../`+shop+`/public%20build/start.html"`) {
				t.Fatalf("ZIP picker must keep the relative file link: %s (%v)", raw, err)
			}
		}
		file.Close()
	}
}

func TestRepositoryPickerCanonicalizesArchivedLinksAndResources(t *testing.T) {
	prefix := "/preview/0123456789abcdef0123456789abcdef"
	source := []byte(`<!doctype html><html><head><link rel="stylesheet" href="/_sites.css"><script src="/_picker.js"></script></head>
<body><main><a href='preview/_loopforge-sites/1/index.html'>First</a>
<a href='../_loopforge-sites/3/pages/start.html?tab=1#main'>Third</a>
<a href='https://other.example/_loopforge-sites/4/'>External</a></main></body></html>`)
	out := string(rewriteRepositoryPicker(source, prefix, "pages/start.html"))
	for _, want := range []string{
		`href="` + prefix + `/_sites.css"`,
		`src="` + prefix + `/_picker.js"`,
		`href="` + prefix + `/_loopforge-sites/1/">First`,
		`href="` + prefix + `/_loopforge-sites/3/?tab=1#main">Third`,
		"href='https://other.example/_loopforge-sites/4/'",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("picker missing %q", want)
		}
	}
}

func TestRepositoryPreviewExcludesNestedCheckoutsAndOldAttempts(t *testing.T) {
	workspace := t.TempDir()
	run := domain.Run{
		ID:               "nested-preview",
		WorkflowSnapshot: domain.WorkflowDefinition{Preview: &domain.PreviewContract{Enabled: true}},
		Repositories: []domain.RepositoryContext{
			{Name: "api"},
			{Name: "ui", WorkspaceDir: "ui"},
		},
	}
	writePreviewFixture(t, workspace, "ui/index.html", "<html>source</html>")
	old := run.RepositoryPreviewBuild(1)
	writePreviewFixture(t, workspace, old.Artifact().Path, "<html>old hub</html>")
	plan := run.RepositoryPreviewBuild(2)
	build, err := InspectRepositoryBuild(workspace, plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(build.sites) != 1 || build.sites[0].Name != "ui" {
		t.Fatalf("frontend detection crossed checkout boundaries: %+v", build.sites)
	}
	if err := os.Remove(filepath.Join(workspace, "ui", "index.html")); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectRepositoryBuild(workspace, plan); !errors.Is(err, ErrNoFrontendRepositories) {
		t.Fatalf("an old preview was mistaken for a frontend: %v", err)
	}
}

func writePreviewFixture(t *testing.T, workspace, rel, content string) {
	t.Helper()
	file := filepath.Join(workspace, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
