package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// schedule_jobs.name is VARCHAR(255). An over-long name used to reach the
// driver and surface "Error 1406 ... Data too long for column 'name'"; the API
// must reject it with a localized message first.
func TestScheduleJobNameLengthIsValidatedBeforeStorage(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	cvBGiveCodeBuddyKey(t, &f)
	if err := f.s.PutProject(domain.Project{ID: "name-limit-project", Key: "NLP", Name: "name limit", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	body := func(name string) map[string]any {
		return map[string]any{
			"id": "name-limit-job", "projectId": "name-limit-project", "name": name,
			"skipDispatch": true, "assistantPrompt": "整理进展", "intervalSec": 3600,
		}
	}

	accepted := cvBRequest(t, f, http.MethodPost, "/api/schedule-jobs", body(strings.Repeat("检", 255)), true)
	if accepted.Code != http.StatusOK {
		t.Fatalf("255-character name = %d: %s", accepted.Code, accepted.Body.String())
	}

	rejected := cvBRequest(t, f, http.MethodPost, "/api/schedule-jobs", body(strings.Repeat("检", 256)), true)
	if rejected.Code != http.StatusBadRequest {
		t.Fatalf("256-character name = %d: %s", rejected.Code, rejected.Body.String())
	}
	message := rejected.Body.String()
	if !strings.Contains(message, "定时任务名称最多 255 个字符") {
		t.Fatalf("missing localized message: %s", message)
	}
	for _, leak := range []string{"1406", "Data too long", "schedule_jobs", "column"} {
		if strings.Contains(message, leak) {
			t.Fatalf("response leaks storage detail %q: %s", leak, message)
		}
	}

	english := cvBRequestWithHeaders(t, f, http.MethodPost, "/api/schedule-jobs", body(strings.Repeat("x", 256)), true,
		map[string]string{"X-LoopForge-Language": "en"})
	if english.Code != http.StatusBadRequest || !strings.Contains(english.Body.String(), "at most 255 characters") {
		t.Fatalf("English rejection = %d: %s", english.Code, english.Body.String())
	}
}

func cvBRequestWithHeaders(t *testing.T, f cvBHTTPFixture, method, path string, body any, authed bool, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if authed {
		req = authedRequest(t, req, f.user)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}
