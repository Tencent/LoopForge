package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

type issueFilePart struct {
	field   string
	name    string
	content []byte
}

// postIssueWrite sends a requirement write with file parts, the way the
// editor does when a requirement carries images or attachments.
func postIssueWrite(t *testing.T, f cvBHTTPFixture, parts ...issueFilePart) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	payload, _ := json.Marshal(domain.Issue{Title: "上传上限", ProjectID: "platform"})
	if err := form.WriteField("issue", string(payload)); err != nil {
		t.Fatal(err)
	}
	for _, p := range parts {
		addFilePart(form, p.field, p.name, p.content)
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

// postIssueAttachments uploads file parts to one requirement's own endpoint.
func postIssueAttachments(t *testing.T, f cvBHTTPFixture, id string, sizes ...int) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for i, size := range sizes {
		addFilePart(form, "attachments", fmt.Sprintf("part-%d.txt", i), bytes.Repeat([]byte("x"), size))
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/issues/"+id+"/attachments", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, authedRequest(t, req, f.user))
	return rec
}

// The transport limit of a requirement write names both totals it guards, so
// a request too large to parse tells people both caps at once.
func TestIssueWriteBodyLimitNamesBothTotals(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	over := issueAttachmentTotalLimit + issueImageTotalLimit + (2 << 20) + (129 << 10)
	rec := postIssueWrite(t, f, issueFilePart{field: "attachments", name: "big.bin", content: bytes.Repeat([]byte("x"), over)})
	want := fmt.Sprintf("本次上传的内容过大：需求附件合计最多 %d MB，图片合计最多 %d MB", issueAttachmentTotalLimit>>20, issueImageTotalLimit>>20)
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("write body limit = %d %s", rec.Code, rec.Body.String())
	}
}

// The per-issue upload endpoint's own transport limit still names the
// attachment total, whichever limit the payload also crosses.
func TestIssueAttachmentEndpointBodyLimitNamesTheTotal(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	if rec := cvBRequest(t, f, http.MethodPost, "/api/issues", domain.Issue{ID: "iss-att-body", Title: "端点上限", ProjectID: "platform"}, true); rec.Code != http.StatusOK {
		t.Fatalf("create requirement: %d %s", rec.Code, rec.Body.String())
	}
	rec := postIssueAttachments(t, f, "iss-att-body", issueAttachmentTotalLimit+(2<<20))
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "需求附件合计最多 30 MB") {
		t.Fatalf("endpoint body limit = %d %s", rec.Code, rec.Body.String())
	}
}

// More files than the count limit is rejected with the count named.
func TestIssueAttachmentCountLimitNamesTheCount(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	if rec := cvBRequest(t, f, http.MethodPost, "/api/issues", domain.Issue{ID: "iss-att-count", Title: "数量上限", ProjectID: "platform"}, true); rec.Code != http.StatusOK {
		t.Fatalf("create requirement: %d %s", rec.Code, rec.Body.String())
	}
	sizes := make([]int, issueAttachmentCountLimit+1)
	for i := range sizes {
		sizes[i] = 1 << 10
	}
	rec := postIssueAttachments(t, f, "iss-att-count", sizes...)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "每条需求最多添加 12 个附件") {
		t.Fatalf("count limit = %d %s", rec.Code, rec.Body.String())
	}
}

// Image limits each name the limit that was crossed.
func TestIssueImageLimitsNameTheLimitCrossed(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	// A PNG signature is all the format check reads; the rest is padding.
	png := func(size int) []byte {
		body := bytes.Repeat([]byte("x"), size)
		copy(body, "\x89PNG\r\n\x1a\n")
		return body
	}
	img := func(name string, size int) issueFilePart {
		return issueFilePart{field: "images", name: name, content: png(size)}
	}
	if rec := postIssueWrite(t, f, img("big.png", issueImageLimit+1)); rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "单张图片最多 10 MB") {
		t.Fatalf("oversized image = %d %s", rec.Code, rec.Body.String())
	}
	seven := 7 << 20
	rec := postIssueWrite(t, f, img("a.png", seven), img("b.png", seven), img("c.png", seven))
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "需求图片合计最多 20 MB") {
		t.Fatalf("image total limit = %d %s", rec.Code, rec.Body.String())
	}
	many := make([]issueFilePart, issueImageCountLimit+1)
	for i := range many {
		many[i] = img(fmt.Sprintf("i-%d.png", i), 1<<10)
	}
	rec = postIssueWrite(t, f, many...)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "每条需求最多添加 8 张图片") {
		t.Fatalf("image count limit = %d %s", rec.Code, rec.Body.String())
	}
}
