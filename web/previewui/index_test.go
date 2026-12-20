package previewui

import (
	"strings"
	"testing"
)

func TestSiteIndexKeepsDistinctCheckoutDirectories(t *testing.T) {
	sites := []struct{ Name, WorkspaceDir, Href string }{
		{"Storefront", "storefront", "_loopforge-sites/1/index.html"},
		{"Admin", "apps/admin", "_loopforge-sites/2/index.html"},
	}
	var out strings.Builder
	if err := WriteIndex(&out, sites); err != nil {
		t.Fatal(err)
	}
	doc := out.String()
	if !strings.Contains(doc, `href="_loopforge-sites/1/index.html" data-site-href="_loopforge-sites/1/index.html" data-site-name="Storefront">`) ||
		strings.Contains(doc, `data-site-dir="storefront"`) ||
		strings.Contains(doc, `<code>storefront</code>`) {
		t.Fatalf("matching checkout directory should not be repeated: %s", doc)
	}
	if !strings.Contains(doc, `href="_loopforge-sites/2/index.html" data-site-href="_loopforge-sites/2/index.html" data-site-name="Admin" data-site-dir="apps/admin">`) ||
		!strings.Contains(doc, `<code>apps/admin</code>`) {
		t.Fatalf("distinct checkout directory missing: %s", doc)
	}
	if !strings.Contains(doc, `2 个站点`) {
		t.Fatalf("site count badge missing: %s", doc)
	}
	if got := StyleIndex(doc); got != doc {
		t.Fatal("the current style should be applied only once")
	}
}

func TestStyleIndexRefreshesAnArchivedPicker(t *testing.T) {
	legacy := `<!doctype html><html><head><style>main { margin: 48px auto; }</style></head><body><main><h1>选择预览站点</h1><ul>` +
		`<li><a href="_loopforge-sites/1/index.html">Storefront<small>storefront</small></a></li>` +
		`<li><a href="_loopforge-sites/2/index.html">Admin<small>apps/admin</small></a></li></ul></main></body></html>`
	updated := StyleIndex(legacy)
	if !strings.Contains(updated, presentation+"</head>") ||
		!strings.Contains(updated, `href="_loopforge-sites/1/index.html">Storefront</a>`) ||
		!strings.Contains(updated, `href="_loopforge-sites/2/index.html">Admin<small>apps/admin</small></a>`) ||
		!strings.Contains(updated, `main:not(.site-picker) > ul > li + li`) {
		t.Fatalf("archived picker was not updated: %s", updated)
	}
	if got := StyleIndex(updated); got != updated {
		t.Fatal("updating the archived style again should produce the same document")
	}
}

func TestSiteSearchStartsAtMinimum(t *testing.T) {
	sites := make([]struct{ Name, WorkspaceDir, Href string }, SiteSearchMinimum)
	for _, n := range []int{SiteSearchMinimum - 1, SiteSearchMinimum} {
		var out strings.Builder
		if err := WriteIndex(&out, sites[:n]); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(out.String(), `<input type="search" data-site-search`); got != (n == SiteSearchMinimum) {
			t.Fatalf("search rendered for %d sites: %v", n, got)
		}
	}
}
