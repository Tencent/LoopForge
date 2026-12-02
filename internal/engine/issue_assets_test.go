package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestMaterializeAndRunnerIssueAssets(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	issue := domain.Issue{ID: "issue-engine-att", ProjectID: "platform", Title: "With prototype"}
	img := repo.IssueImage{ID: "img1", Name: "screen.png", MediaType: "image/png", Data: []byte("\x89PNG\r\n\x1a\n")}
	md := repo.IssueAttachment{ID: "md1", Name: "prd.md", Kind: repo.IssueAttachmentKindMarkdown, MediaType: "text/markdown; charset=utf-8", Data: []byte("# PRD\n\nBuild checkout")}
	proto := repo.IssueAttachment{ID: "html1", Name: "prototype.html", Kind: repo.IssueAttachmentKindHTML, MediaType: "text/html; charset=utf-8", Data: []byte("<!doctype html><button>Pay</button>")}
	bin := repo.IssueAttachment{ID: "pdf1", Name: "spec.pdf", Kind: repo.IssueAttachmentKindFile, MediaType: "application/pdf", Data: []byte("%PDF-1.7\x00\xff")}
	if err := st.CreateIssueWithAssets(issue, []repo.IssueImage{img}, []repo.IssueAttachment{md, proto, bin}); err != nil {
		t.Fatalf("CreateIssueWithAssets: %v", err)
	}

	ws := t.TempDir()
	manifest, err := materializeIssueAssets(ws, st, issue.ID)
	if err != nil {
		t.Fatalf("materializeIssueAssets: %v", err)
	}
	for _, want := range []string{"需求附件", "screen.png", "prd.md", "prototype.html", "spec.pdf", "HTML 原型", "Markdown 文档"} {
		if !strings.Contains(manifest, want) {
			t.Fatalf("manifest missing %q:\n%s", want, manifest)
		}
	}
	protoPath := filepath.Join(ws, filepath.FromSlash(issueAssetInputRelPath("att", proto.ID, proto.Name)))
	gotProto, err := os.ReadFile(protoPath)
	if err != nil || string(gotProto) != string(proto.Data) {
		t.Fatalf("materialized prototype mismatch: %v %q", err, gotProto)
	}

	// Runner with transfer=true streams all 4 files by ArtifactID.
	rManifest, rFiles := runnerIssueAssetInputs(st, issue.ID, true)
	if len(rFiles) != 4 || !strings.Contains(rManifest, "prototype.html") {
		t.Fatalf("expected 4 runner input files, got %d (%+v)", len(rFiles), rFiles)
	}
	if rFiles[0].ArtifactID != RunnerIssueImagePrefix+"img1" {
		t.Fatalf("expected image artifact prefix, got %q", rFiles[0].ArtifactID)
	}
	if rFiles[1].ArtifactID != RunnerIssueAttachmentPrefix+"md1" {
		t.Fatalf("expected attachment artifact prefix, got %q", rFiles[1].ArtifactID)
	}

	// Legacy runner with transfer=false inlines UTF-8 text attachments (md + html) and skips binary.
	_, inlineFiles := runnerIssueAssetInputs(st, issue.ID, false)
	if len(inlineFiles) != 2 {
		t.Fatalf("expected 2 inline text files for legacy runner, got %d (%+v)", len(inlineFiles), inlineFiles)
	}
	if inlineFiles[0].Content != string(md.Data) || inlineFiles[1].Content != string(proto.Data) {
		t.Fatalf("unexpected inline contents: %+v", inlineFiles)
	}
}

func TestHTMLArtifactInferenceAndHandoffExtension(t *testing.T) {
	if got := inferArtifactMediaType("ui/prototype.html"); got != "text/html" {
		t.Fatalf("inferArtifactMediaType(.html) = %q, want text/html", got)
	}
	if got := inferArtifactMediaType("ui/prototype.HTM"); got != "text/html" {
		t.Fatalf("inferArtifactMediaType(.HTM) = %q, want text/html", got)
	}
	if got := inferArtifactMediaType("report.json"); got != "application/json" {
		t.Fatalf("inferArtifactMediaType(.json) = %q, want application/json", got)
	}
	if got := extensionFor("text/html"); got != ".html" {
		t.Fatalf("extensionFor(text/html) = %q, want .html", got)
	}
	if got := extensionFor("text/html; charset=utf-8"); got != ".html" {
		t.Fatalf("extensionFor(text/html; charset=utf-8) = %q, want .html", got)
	}
	if got := inferArtifactMediaType("diagram.svg"); got != "image/svg+xml" {
		t.Fatalf("inferArtifactMediaType(.svg) = %q, want image/svg+xml", got)
	}
	if got := inferArtifactMediaType("notes.md"); got != "text/markdown" {
		t.Fatalf("inferArtifactMediaType(.md) = %q, want text/markdown", got)
	}

	if got := joinArtifactContexts("", "   ", "first", " second "); got != "first\n\nsecond" {
		t.Fatalf("joinArtifactContexts = %q", got)
	}
	if got := issueAssetKindLabel(repo.IssueAttachmentKindImage); got != "图片" {
		t.Fatalf("issueAssetKindLabel(image) = %q", got)
	}
	if got := issueAssetKindLabel("other"); got != "附件" {
		t.Fatalf("issueAssetKindLabel(other) = %q", got)
	}
	if got, err := materializeIssueAssets(t.TempDir(), nil, "x"); err != nil || got != "" {
		t.Fatalf("materializeIssueAssets(nil) = %q %v", got, err)
	}
	if m, files := runnerIssueAssetInputs(nil, "x", true); m != "" || len(files) != 0 {
		t.Fatalf("runnerIssueAssetInputs(nil) = %q %+v", m, files)
	}
}
