package httpapi

import (
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// A request over the body limit and one over the per-file limit report both
// limits, not just the total, so the page tells people what to shrink.
func TestIssueAttachmentSizeLimitsShareOneMessage(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "att-size", Name: "Att size", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	issue := requestJSON[domain.Issue](t, f.h, http.MethodPut, "/api/issues", map[string]any{"projectId": project.ID, "title": "Upload"}, http.StatusOK)
	upload := func(size int) (int, string) {
		t.Helper()
		rec := requestMultipart(t, f.h, http.MethodPost, "/api/issues/"+issue.ID+"/attachments", func(w *multipart.Writer) {
			addFilePart(w, "file", "big.txt", make([]byte, size))
		})
		return rec.Code, rec.Body.String()
	}
	want := "单个附件最多 10 MB，合计最多 30 MB"
	if code, body := upload(issueAttachmentLimit + 1); code != http.StatusRequestEntityTooLarge || !strings.Contains(body, want) {
		t.Fatalf("per-file limit = %d %s", code, body)
	}
	if code, body := upload(issueAttachmentTotalLimit + 1); code != http.StatusRequestEntityTooLarge || !strings.Contains(body, want) {
		t.Fatalf("body limit = %d %s", code, body)
	}
}
