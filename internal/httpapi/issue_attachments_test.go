package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
	"agentflow/internal/runtime"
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
	files, err := conversationInputFiles(cliRoot)
	if err != nil {
		t.Fatal(err)
	}
	remoteRoot := t.TempDir()
	pool := &runtime.ConversationProcessPool{}
	if _, err := pool.Handle(context.Background(), remoteRoot, "", nil, runtime.ConversationProcessRequest{
		Operation: "sync", SourceRoot: cliRoot, Files: files,
	}, nil); err != nil {
		t.Fatal(err)
	}
	remotePath := filepath.Join(remoteRoot, conversationIssueAttachmentPath(saved.ID, byName["checkout.html"].ID, "checkout.html"))
	if got, err := os.ReadFile(remotePath); err != nil || !bytes.Equal(got, htmlBytes) {
		t.Fatalf("conversation issue attachment missing on remote execution host: %v", err)
	}

	// Clarify summary includes Markdown and HTML prototype excerpts.
	clarify := issueAssetsClarifySummary(f.s, saved.ID)
	if !strings.Contains(clarify, "支付改版") || !strings.Contains(clarify, "<button") {
		t.Fatalf("clarify summary missing inline excerpts: %s", clarify)
	}

	// GET /api/issues/:id/attachments lists remaining attachments.
	listRec := cvBRequest(t, f, http.MethodGet, "/api/issues/"+saved.ID+"/attachments", nil, true)
	var listed []repo.IssueAttachment
	if listRec.Code != http.StatusOK || json.Unmarshal(listRec.Body.Bytes(), &listed) != nil || len(listed) != 5 {
		t.Fatalf("list attachments failed: %d %s", listRec.Code, listRec.Body.String())
	}

	// Deleting a missing attachment returns 404.
	if missDel := cvBRequest(t, f, http.MethodDelete, "/api/issues/"+saved.ID+"/attachments/nonexistent", nil, true); missDel.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting missing attachment, got %d", missDel.Code)
	}

	// Non-multipart POST and empty multipart POST both return 400.
	if badPost := cvBRequest(t, f, http.MethodPost, "/api/issues/"+saved.ID+"/attachments", map[string]string{"x": "1"}, true); badPost.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on non-multipart upload, got %d", badPost.Code)
	}
	var emptyMP bytes.Buffer
	emptyWriter := multipart.NewWriter(&emptyMP)
	_ = emptyWriter.WriteField("note", "no files")
	_ = emptyWriter.Close()
	emptyReq := httptest.NewRequest(http.MethodPost, "/api/issues/"+saved.ID+"/attachments", &emptyMP)
	emptyReq.Header.Set("Content-Type", emptyWriter.FormDataContentType())
	emptyRec := httptest.NewRecorder()
	f.h.ServeHTTP(emptyRec, authedRequest(t, emptyReq, f.user))
	if emptyRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty multipart upload, got %d %s", emptyRec.Code, emptyRec.Body.String())
	}

	// Exceeding per-issue attachment count limit returns 400.
	var tooMany bytes.Buffer
	tooManyW := multipart.NewWriter(&tooMany)
	for i := 0; i < issueAttachmentCountLimit; i++ {
		p, _ := tooManyW.CreateFormFile("attachments", "extra.txt")
		_, _ = p.Write([]byte("x"))
	}
	_ = tooManyW.Close()
	tooManyReq := httptest.NewRequest(http.MethodPost, "/api/issues/"+saved.ID+"/attachments", &tooMany)
	tooManyReq.Header.Set("Content-Type", tooManyW.FormDataContentType())
	tooManyRec := httptest.NewRecorder()
	f.h.ServeHTTP(tooManyRec, authedRequest(t, tooManyReq, f.user))
	if tooManyRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when exceeding attachment count limit, got %d %s", tooManyRec.Code, tooManyRec.Body.String())
	}

}

func postIssueWithAttachment(t *testing.T, f cvBHTTPFixture, id string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	payload, _ := json.Marshal(domain.Issue{ID: id, Title: "自带 id 的需求", ProjectID: "platform"})
	if err := form.WriteField("issue", string(payload)); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("attachments", "spec.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("# spec")); err != nil {
		t.Fatal(err)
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

// A client may choose the id of a new requirement and still send its
// attachments with it.
func TestIssueCreateWithClientIDKeepsAttachments(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	if rec := postIssueWithAttachment(t, f, "iss-att-client"); rec.Code != http.StatusOK {
		t.Fatalf("new requirement with a client id and an attachment: %d %s", rec.Code, rec.Body.String())
	}
	detail := cvBRequest(t, f, http.MethodGet, "/api/issues/iss-att-client", nil, true)
	var got struct {
		Issue       domain.Issue           `json:"issue"`
		Attachments []repo.IssueAttachment `json:"attachments"`
	}
	if detail.Code != http.StatusOK || json.Unmarshal(detail.Body.Bytes(), &got) != nil || got.Issue.ID != "iss-att-client" || len(got.Attachments) != 1 || got.Attachments[0].Name != "spec.md" {
		t.Fatalf("stored requirement = %d %s", detail.Code, detail.Body.String())
	}
}

// An existing requirement must add attachments through its own endpoint.
func TestIssueUpdateRefusesAttachmentsSentWithTheRequirement(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	if rec := cvBRequest(t, f, http.MethodPost, "/api/issues", domain.Issue{ID: "iss-att-existing", Title: "已有需求", ProjectID: "platform"}, true); rec.Code != http.StatusOK {
		t.Fatalf("create requirement: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postIssueWithAttachment(t, f, "iss-att-existing"); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "附件只能随新需求一起保存到平台") {
		t.Fatalf("attachments sent with an existing requirement must be refused: %d %s", rec.Code, rec.Body.String())
	}
}

// Per-file and total limits each name the limit that was crossed.
func TestIssueAttachmentLimitsNameTheLimitCrossed(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	if rec := cvBRequest(t, f, http.MethodPost, "/api/issues", domain.Issue{ID: "iss-att-limits", Title: "附件上限", ProjectID: "platform"}, true); rec.Code != http.StatusOK {
		t.Fatalf("create requirement: %d %s", rec.Code, rec.Body.String())
	}
	upload := func(sizes ...int) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for i, size := range sizes {
			part, err := form.CreateFormFile("attachments", fmt.Sprintf("part-%d.txt", i))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write(bytes.Repeat([]byte("x"), size)); err != nil {
				t.Fatal(err)
			}
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/issues/iss-att-limits/attachments", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, authedRequest(t, req, f.user))
		return rec
	}
	if rec := upload(issueAttachmentLimit + 1); rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "单个附件最多 10 MB") {
		t.Fatalf("oversized file: %d %s", rec.Code, rec.Body.String())
	}
	nine := 9 << 20
	if rec := upload(nine, nine, nine); rec.Code != http.StatusCreated {
		t.Fatalf("27 MB of attachments: %d %s", rec.Code, rec.Body.String())
	}
	rec := upload(nine)
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "需求附件合计最多 30 MB") || strings.Contains(rec.Body.String(), "单个") {
		t.Fatalf("a file that only crosses the total limit: %d %s", rec.Code, rec.Body.String())
	}
}

func TestIssueAttachmentHelpersAndSummaryTruncation(t *testing.T) {
	// sanitizeAttachmentFilename edge cases.
	if got := sanitizeAttachmentFilename("  \x00../dir/sub\\demo\x7f.html "); got != "demo.html" {
		t.Fatalf("sanitize path/control chars = %q", got)
	}
	if got := sanitizeAttachmentFilename("..."); got != "..." {
		t.Fatalf("sanitize triple dot = %q", got)
	}
	if got := sanitizeAttachmentFilename(".."); got != "attachment" {
		t.Fatalf("sanitize dotdot = %q", got)
	}
	if got := sanitizeAttachmentFilename("   "); got != "attachment" {
		t.Fatalf("sanitize blank = %q", got)
	}
	longName := strings.Repeat("a", 300)
	if got := sanitizeAttachmentFilename(longName); len([]rune(got)) != 255 {
		t.Fatalf("expected 255 runes, got %d", len([]rune(got)))
	}

	// classifyIssueAttachment rejects invalid UTF-8 .html and .md to generic file.
	if kind, mt := classifyIssueAttachment("broken.html", []byte{0xff, 0xfe, 0x00}); kind != repo.IssueAttachmentKindFile || mt != "application/octet-stream" {
		t.Fatalf("invalid utf8 html = (%q, %q)", kind, mt)
	}
	if kind, mt := classifyIssueAttachment("broken.md", []byte{0xff, 0xfe, 0x00}); kind != repo.IssueAttachmentKindFile || mt != "application/octet-stream" {
		t.Fatalf("invalid utf8 md = (%q, %q)", kind, mt)
	}

	// issueAttachmentFileMIME covers all mapped extensions and fallbacks.
	cases := map[string]string{
		".pdf":  "application/pdf",
		".txt":  "text/plain; charset=utf-8",
		".log":  "text/plain; charset=utf-8",
		".json": "application/json",
		".csv":  "text/csv; charset=utf-8",
		".yaml": "application/yaml",
		".yml":  "application/yaml",
		".xml":  "application/xml",
		".svg":  "image/svg+xml",
		".zip":  "application/zip",
		".doc":  "application/msword",
		".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		".xls":  "application/vnd.ms-excel",
		".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		".ppt":  "application/vnd.ms-powerpoint",
		".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	}
	for ext, want := range cases {
		if got := issueAttachmentFileMIME(ext, "application/octet-stream"); got != want {
			t.Fatalf("issueAttachmentFileMIME(%q) = %q, want %q", ext, got, want)
		}
	}
	if got := issueAttachmentFileMIME(".unknown", "text/plain; charset=utf-8"); got != "text/plain" {
		t.Fatalf("fallback charset strip = %q", got)
	}
	if got := issueAttachmentFileMIME(".unknown", ""); got != "application/octet-stream" {
		t.Fatalf("empty fallback = %q", got)
	}

	// Clarify summary truncates oversized inline text and lists legacy issue images.
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if got := issueAssetsClarifySummary(nil, "x"); got != "" {
		t.Fatalf("nil store clarify = %q", got)
	}
	issue := domain.Issue{ID: "issue-clarify-trunc", ProjectID: "platform", Title: "Large"}
	img := repo.IssueImage{ID: "img-1", Name: "shot.png", MediaType: "image/png", Data: []byte("\x89PNG\r\n\x1a\n")}
	big := repo.IssueAttachment{
		ID:        "att-big",
		Name:      "big.html",
		Kind:      repo.IssueAttachmentKindHTML,
		MediaType: "text/html; charset=utf-8",
		Data:      []byte(strings.Repeat("<p>demo</p>", 1200)),
	}
	if err := st.CreateIssueWithAssets(issue, []repo.IssueImage{img}, []repo.IssueAttachment{big}); err != nil {
		t.Fatal(err)
	}
	summary := issueAssetsClarifySummary(st, issue.ID)
	if !strings.Contains(summary, "shot.png") || !strings.Contains(summary, "以上附件内容已截断") {
		t.Fatalf("expected image + truncation notice in clarify summary, got len=%d", len(summary))
	}
}
