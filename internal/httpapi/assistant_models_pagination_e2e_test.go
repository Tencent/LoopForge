package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"agentflow/internal/repo"
)

// TestE2EAssistantModelsPaginatesRealUpstream exercises the real HTTP handler
// through the real discovery client against a paginating upstream, so a
// regression in either layer that reintroduces truncation is caught end to end.
func TestE2EAssistantModelsPaginatesRealUpstream(t *testing.T) {
	h, owner := workbenchFixture(t)
	var requests int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer e2e-key" {
			t.Errorf("unexpected upstream request: %s auth=%q", r.URL.Path, r.Header.Get("Authorization"))
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		switch r.URL.Query().Get("after_id") {
		case "":
			writeOpenAIModelPage(t, w, paginationModels("e2e", 0, 100), true, "e2e-099")
		case "e2e-099":
			writeOpenAIModelPage(t, w, paginationModels("e2e", 100, 50), false, "")
		default:
			http.Error(w, "unexpected cursor", http.StatusBadRequest)
		}
	}))
	defer upstream.Close()

	baseURL := upstream.URL + "/v1"
	if _, err := h.repo.UpdateUserCredentials(owner.ID, repo.UserCredentialUpdate{
		AgentCLICredentials: map[string]repo.AgentCLICredentialUpdate{"opencode": {
			APIKey: "e2e-key", BaseURL: &baseURL,
		}},
	}); err != nil {
		t.Fatal(err)
	}

	c, rec := workbenchContext(owner, http.MethodGet, "/api/assistant/models?executor=opencode", bytes.NewBuffer(nil))
	h.models(c)
	var catalog assistantModelCatalog
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body)
	}
	if len(catalog.Models) != 150 || catalog.Models[0].ID != "e2e-000" || catalog.Models[149].ID != "e2e-149" {
		t.Fatalf("models=%d first=%q last=%q", len(catalog.Models), catalog.Models[0].ID, catalog.Models[len(catalog.Models)-1].ID)
	}
	if requests != 2 {
		t.Fatalf("upstream requests=%d, want 2", requests)
	}
}
