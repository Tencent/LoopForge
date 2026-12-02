package httpapi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestIssueAttachmentsCRUDPreviewSecurityAndAIContext(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	mdBytes := []byte("# 支付改版\n\n- 支持分期付款")
	htmlBytes := []byte("<!doctype html><html><body><button onclick=\"alert(1)\">支付</button></body></html>")
	svgBytes := []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"><script>alert(1)</script></svg>")
	pdfBytes := []byte("%PDF-1.4\n%fake pdf")

	type uploadFile struct {
		name string
		data []byte
	}
	createWithAttachments := func(files ...uploadFile) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		payload, _ := json.Marshal(domain.Issue{Title: "Checkout v2", ProjectID: "platform", Description: "见附件与 HTML 原型"})
		if err := form.WriteField("issue", string(payload)); err != nil {
			t.Fatal(err)
		}
		for _, uf := range files {
			part, err := form.CreateFormFile("attachments", uf.name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write(uf.data); err != nil {
				t.Fatal(err)
			}
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/issues", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, authedRequest(t, req, f.user))
		return rec
	}

	// Empty file must be rejected cleanly.
	if rec := createWithAttachments(uploadFile{name: "empty.md", data: nil}); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty file should fail with 400: %d %s", rec.Code, rec.Body.String())
	}

	// Create issue with PNG + Markdown + HTML prototype + SVG + PDF.
	rec := createWithAttachments(
		uploadFile{name: "mockup.png", data: pngBuf.Bytes()},
		uploadFile{name: "spec.md", data: mdBytes},
		uploadFile{name: "checkout.html", data: htmlBytes},
		uploadFile{name: "icon.svg", data: svgBytes},
		uploadFile{name: "architecture.pdf", data: pdfBytes},
	)
	var saved domain.Issue
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &saved) != nil || saved.ID == "" {
		t.Fatalf("create issue with attachments failed: %d %s", rec.Code, rec.Body.String())
	}

	// Detail response includes classified attachments.
	detailRec := cvBRequest(t, f, http.MethodGet, "/api/issues/"+saved.ID, nil, true)
	var detail struct {
		Attachments []repo.IssueAttachment `json:"attachments"`
	}
	if detailRec.Code != http.StatusOK || json.Unmarshal(detailRec.Body.Bytes(), &detail) != nil || len(detail.Attachments) != 5 {
		t.Fatalf("issue detail attachments: %d %s", detailRec.Code, detailRec.Body.String())
	}
	byName := map[string]repo.IssueAttachment{}
	for _, att := range detail.Attachments {
		byName[att.Name] = att
	}
	if byName["mockup.png"].Kind != repo.IssueAttachmentKindImage ||
		byName["spec.md"].Kind != repo.IssueAttachmentKindMarkdown ||
		byName["checkout.html"].Kind != repo.IssueAttachmentKindHTML ||
		byName["icon.svg"].Kind != repo.IssueAttachmentKindFile ||
		byName["architecture.pdf"].Kind != repo.IssueAttachmentKindFile {
		t.Fatalf("unexpected classifications: %+v", byName)
	}

	attURL := func(name, query string) string {
		u := "/api/issues/" + saved.ID + "/attachments/" + byName[name].ID
		if query != "" {
			u += "?" + query
		}
		return u
	}

	// Unauthenticated request denied.
	if unauth := cvBRequest(t, f, http.MethodGet, attURL("checkout.html", ""), nil, false); unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", unauth.Code)
	}

	// HTML prototype runs in strict opaque sandbox (NO allow-same-origin).
	htmlRec := cvBRequest(t, f, http.MethodGet, attURL("checkout.html", "preview=1"), nil, true)
	csp := htmlRec.Header().Get("Content-Security-Policy")
	if htmlRec.Code != http.StatusOK ||
		!strings.Contains(htmlRec.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(csp, "sandbox allow-scripts allow-forms") ||
		strings.Contains(csp, "allow-same-origin") ||
		!strings.Contains(csp, "connect-src 'none'") ||
		htmlRec.Header().Get("X-Frame-Options") != "SAMEORIGIN" ||
		!bytes.Equal(htmlRec.Body.Bytes(), htmlBytes) {
		t.Fatalf("unsafe or invalid html prototype headers: %d ct=%q csp=%q xfo=%q", htmlRec.Code, htmlRec.Header().Get("Content-Type"), csp, htmlRec.Header().Get("X-Frame-Options"))
	}

	// HTML prototype with ?download=1 forces download as octet-stream.
	htmlDL := cvBRequest(t, f, http.MethodGet, attURL("checkout.html", "download=1"), nil, true)
	if htmlDL.Code != http.StatusOK ||
		!strings.Contains(htmlDL.Header().Get("Content-Disposition"), "attachment") ||
		htmlDL.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("html download headers mismatch: %d cd=%q ct=%q", htmlDL.Code, htmlDL.Header().Get("Content-Disposition"), htmlDL.Header().Get("Content-Type"))
	}

	// SVG must NEVER render inline as image/svg+xml.
	svgRec := cvBRequest(t, f, http.MethodGet, attURL("icon.svg", ""), nil, true)
	if svgRec.Code != http.StatusOK ||
		!strings.Contains(svgRec.Header().Get("Content-Disposition"), "attachment") ||
		strings.Contains(svgRec.Header().Get("Content-Type"), "svg") {
		t.Fatalf("svg must force attachment download: %d cd=%q ct=%q", svgRec.Code, svgRec.Header().Get("Content-Disposition"), svgRec.Header().Get("Content-Type"))
	}

	// Markdown serves text/plain for safe client rendering.
	mdRec := cvBRequest(t, f, http.MethodGet, attURL("spec.md", ""), nil, true)
	if mdRec.Code != http.StatusOK || !strings.Contains(mdRec.Header().Get("Content-Type"), "text/plain") || !bytes.Equal(mdRec.Body.Bytes(), mdBytes) {
		t.Fatalf("markdown fetch failed: %d ct=%q", mdRec.Code, mdRec.Header().Get("Content-Type"))
	}

	// Image serves exact raster content type.
	imgRec := cvBRequest(t, f, http.MethodGet, attURL("mockup.png", ""), nil, true)
	if imgRec.Code != http.StatusOK || imgRec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(imgRec.Body.Bytes(), pngBuf.Bytes()) {
		t.Fatalf("image fetch failed: %d ct=%q", imgRec.Code, imgRec.Header().Get("Content-Type"))
	}

	// Upload additional attachment via POST /api/issues/:id/attachments.
	var addBody bytes.Buffer
	addForm := multipart.NewWriter(&addBody)
	part, _ := addForm.CreateFormFile("attachments", "notes.txt")
	_, _ = part.Write([]byte("extra notes"))
	_ = addForm.Close()
	addReq := httptest.NewRequest(http.MethodPost, "/api/issues/"+saved.ID+"/attachments", &addBody)
	addReq.Header.Set("Content-Type", addForm.FormDataContentType())
	addRec := httptest.NewRecorder()
	f.h.ServeHTTP(addRec, authedRequest(t, addReq, f.user))
	var added []repo.IssueAttachment
	if addRec.Code != http.StatusCreated || json.Unmarshal(addRec.Body.Bytes(), &added) != nil || len(added) != 1 || added[0].Name != "notes.txt" {
		t.Fatalf("add attachment failed: %d %s", addRec.Code, addRec.Body.String())
	}

	// Text file preview works with ?preview=1.
	txtRec := cvBRequest(t, f, http.MethodGet, "/api/issues/"+saved.ID+"/attachments/"+added[0].ID+"?preview=1", nil, true)
	if txtRec.Code != http.StatusOK || txtRec.Body.String() != "extra notes" {
		t.Fatalf("text preview failed: %d %q", txtRec.Code, txtRec.Body.String())
	}

	// Delete attachment via DELETE /api/issues/:id/attachments/:attachmentId.
	delRec := cvBRequest(t, f, http.MethodDelete, "/api/issues/"+saved.ID+"/attachments/"+added[0].ID, nil, true)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("delete attachment failed: %d %s", delRec.Code, delRec.Body.String())
	}
	if gone := cvBRequest(t, f, http.MethodGet, "/api/issues/"+saved.ID+"/attachments/"+added[0].ID, nil, true); gone.Code != http.StatusNotFound {
		t.Fatalf("deleted attachment still accessible: %d", gone.Code)
	}

	// AI workbench materializes issue attachments and lists their paths.
	cliRoot := t.TempDir()
	aReq := assistantRequest{referencedIssueIDs: []string{saved.ID}}
	if err := writeConversationIssueAttachments(cliRoot, f.s, aReq); err != nil {
		t.Fatalf("writeConversationIssueAttachments: %v", err)
	}
	expectedPath := filepath.Join(cliRoot, conversationIssueAttachmentPath(saved.ID, byName["checkout.html"].ID, "checkout.html"))
	gotData, err := os.ReadFile(expectedPath)
	if err != nil || !bytes.Equal(gotData, htmlBytes) {
		t.Fatalf("conversation issue attachment not materialized: %v %q", err, gotData)
	}
	note := conversationIssueAttachmentNote(cliRoot, f.s, aReq, assistantEngineClaude)
	if !strings.Contains(note, "HTML 原型") || !strings.Contains(note, expectedPath) || !strings.Contains(note, "Read") {
		t.Fatalf("conversation note missing attachment details: %s", note)
	}

	// Clarify summary includes Markdown and HTML prototype excerpts.
	clarify := issueAssetsClarifySummary(f.s, saved.ID)
	if !strings.Contains(clarify, "支付改版") || !strings.Contains(clarify, "<button") {
		t.Fatalf("clarify summary missing inline excerpts: %s", clarify)
	}
}
