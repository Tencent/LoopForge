package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// The project key has its own varchar(64) column; an over-long key must be
// rejected with a localised limit message instead of a raw MySQL 1406 error.
func TestProjectKeyLengthValidation(t *testing.T) {
	f := cvBNewHTTPFixture(t)

	long := strings.Repeat("K", projectKeyMaxRunes+1)
	rec := cvBRequest(t, f, http.MethodPost, "/api/projects", map[string]any{
		"id": "nm-key", "key": long, "name": "Key probe", "ownerId": f.user.ID,
	}, true)
	if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "Data too long") || !strings.Contains(rec.Body.String(), "64") {
		t.Fatalf("over-long key: %d %s", rec.Code, rec.Body.String())
	}

	boundary := strings.Repeat("K", projectKeyMaxRunes)
	rec = cvBRequest(t, f, http.MethodPost, "/api/projects", map[string]any{
		"id": "nm-key-ok", "key": boundary, "name": "Key probe", "ownerId": f.user.ID,
	}, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("64-character key rejected: %d %s", rec.Code, rec.Body.String())
	}
}
