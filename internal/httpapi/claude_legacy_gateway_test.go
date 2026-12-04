package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Before credential-mode UI existed, custom Claude gateway tokens were raw
// strings and always used Authorization: Bearer. Model discovery is a real HTTP
// client boundary, so a wrong x-api-key header must not pass this regression.
func TestLegacyClaudeGatewayModelDiscoveryUsesBearerHeader(t *testing.T) {
	const modelID = "claude-custom-fixture-model"
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" ||
			r.Header.Get("Authorization") != "Bearer legacy-discovery-fixture" ||
			r.Header.Get("x-api-key") != "" {
			http.Error(w, "wrong gateway endpoint or authentication scheme", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{{"id": modelID}},
		})
	}))
	defer gateway.Close()

	models, err := discoverAssistantEngineModels(
		context.Background(), assistantEngineClaude, true,
		"legacy-discovery-fixture", gateway.URL,
	)
	if err != nil {
		t.Fatalf("legacy model discovery rejected previously working Bearer token: %v", err)
	}
	if len(models) != 1 || models[0].ID != modelID {
		t.Fatalf("unexpected gateway model catalog: %+v", models)
	}
}
