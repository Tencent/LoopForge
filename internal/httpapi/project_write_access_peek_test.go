package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type peekCountReader struct {
	io.Reader
	bytesRead int
}

func (r *peekCountReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.bytesRead += n
	return n, err
}

// The guard must reject a streaming body before loading it into memory. A
// 2.5 MiB JSON body cannot be consumed entirely by an auth-only peek.
func TestPeekJSONRejectsOversizeWithBoundedReadAnd413(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const limit = 2 << 20
	raw := `{"projectId":"target","padding":"` + strings.Repeat("z", limit+200000) + `"}`
	tracked := &peekCountReader{Reader: strings.NewReader(raw)}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/rules", io.NopCloser(tracked))
	c.Request.ContentLength = -1 // chunked clients must be bounded too
	var body struct {
		ProjectID string `json:"projectId"`
	}
	peekJSON(c, &body)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d want=413: %s", rec.Code, rec.Body.String())
	}
	if !c.IsAborted() {
		t.Fatal("oversize peek did not abort the handler chain")
	}
	if tracked.bytesRead > limit+1 {
		t.Fatalf("peek read %d bytes, limit=%d", tracked.bytesRead, limit+1)
	}
	if !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("413 response is not JSON: %s", rec.Body.String())
	}
}

// At the exact 2 MiB boundary the middleware must leave bytes unchanged for
// the actual handler and decode the routing project ID correctly.
func TestPeekJSONRestoresBodyAtAllowedLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const limit = 2 << 20
	const prefix = `{"projectId":"target","padding":"`
	const suffix = `"}`
	raw := prefix + strings.Repeat("a", limit-len(prefix)-len(suffix)) + suffix
	if len(raw) != limit {
		t.Fatalf("fixture length %d", len(raw))
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/rules", strings.NewReader(raw))
	var body struct {
		ProjectID string `json:"projectId"`
	}
	peekJSON(c, &body)
	if c.IsAborted() {
		t.Fatalf("valid boundary body aborted with %d", rec.Code)
	}
	if body.ProjectID != "target" {
		t.Fatalf("project ID=%q", body.ProjectID)
	}
	restored, err := io.ReadAll(c.Request.Body)
	if err != nil || string(restored) != raw {
		t.Fatalf("handler body changed: %v len=%d", err, len(restored))
	}
}

func TestAssetWriteGuardOversizeReturnsSingle413(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	raw := `{"projectId":"any","content":"` + strings.Repeat("z", (2<<20)+100) + `"}`
	req := httptest.NewRequest(http.MethodPut, "/api/rules", strings.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req = authedRequest(t, req, f.user)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d want=413 body=%s", rec.Code, rec.Body.String())
	}
	if !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("expected one JSON 413 response, got %q", rec.Body.String())
	}
}
