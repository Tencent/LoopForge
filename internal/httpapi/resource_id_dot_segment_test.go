package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// A URL path segment "." or ".." normalizes away. Clients percent-encode the
// id, the router then answers 404 for /api/projects/%2E%2E, and the project or
// role can no longer be opened or deleted from its own endpoint. Validate the
// id before it is stored.
func TestResourceIDDotSegmentsRejectedOnWrite(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	for _, id := range []string{".", ".."} {
		rec := cvBRequest(t, f, http.MethodPost, "/api/projects", map[string]any{"id": id, "name": "dot segment"}, false)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("project id %q: status = %d, want 400: %s", id, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), ". 或 ..") {
			t.Fatalf("project id %q: error does not name the dot segments: %s", id, rec.Body.String())
		}
		if _, ok := f.s.Project(id); ok {
			t.Fatalf("project id %q was stored", id)
		}
	}

	if rec := cvBRequest(t, f, http.MethodPost, "/api/projects", map[string]any{"id": "dot-probe", "name": "dot probe"}, false); rec.Code != http.StatusOK {
		t.Fatalf("setup project: %d %s", rec.Code, rec.Body.String())
	}
	for _, id := range []string{".", ".."} {
		rec := cvBRequest(t, f, http.MethodPut, "/api/agents", map[string]any{
			"id": id, "name": "dot role", "projectId": "dot-probe", "executorId": "codebuddy",
		}, false)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("role id %q: status = %d, want 400: %s", id, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), ". 或 ..") {
			t.Fatalf("role id %q: error does not name the dot segments: %s", id, rec.Body.String())
		}
		if _, ok := f.s.Agent(id); ok {
			t.Fatalf("role id %q was stored", id)
		}
	}

	// A dot inside a name is still an ordinary character.
	if rec := cvBRequest(t, f, http.MethodPost, "/api/projects", map[string]any{"id": "v1.2", "name": "dotted"}, false); rec.Code != http.StatusOK {
		t.Fatalf("dotted id rejected: %d %s", rec.Code, rec.Body.String())
	}
}
