package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestNewCodeBuddyCredentialsRequireExplicitOfficialSite(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	endpoint := "/api/users/" + strconv.FormatInt(f.user.ID, 10) + "/credentials"
	save := func(body map[string]string, status int) {
		t.Helper()
		response := cvBRequest(t, f, http.MethodPut, endpoint, body, true)
		if response.Code != status {
			t.Fatalf("save status %d, want %d: %s", response.Code, status, response.Body.String())
		}
	}
	const key = "ck_fixture_issuing_site"
	save(map[string]string{"codeBuddyApiKey": key}, http.StatusBadRequest)
	save(map[string]string{"codeBuddyApiKey": key, "codeBuddyBaseUrl": "https://models.example.test/v1"}, http.StatusOK)
	if _, err := f.s.UpdateUserCredentials(f.user.ID, repo.UserCredentialUpdate{CodeBuddyAPIKeyClear: true}); err != nil {
		t.Fatal(err)
	}
	save(map[string]string{"codeBuddyApiKey": key, "codeBuddyInternetEnvironment": ""}, http.StatusOK)
	save(map[string]string{"codeBuddyApiKey": "ck_replacement"}, http.StatusOK)
	stored, _ := f.s.User(f.user.ID)
	if stored.CodeBuddyInternetEnvironment != "" || stored.CodeBuddyBaseURL != "" || stored.CodeBuddyAPIKey != "ck_replacement" {
		t.Fatal("existing international credential did not keep its stored site")
	}
}

func TestCodeBuddyBaseURLSettingsAndCatalog(t *testing.T) {
	const key = "ck_fixture_gateway"
	const model = "fixture-flash"
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/gateway/v1/models" || r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, "unexpected model discovery request", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"`+model+`"}]}`)
	}))
	t.Cleanup(gateway.Close)
	f := cvBNewHTTPFixture(t)
	baseURL := gateway.URL + "/gateway/v1"
	userPath := "/api/users/" + strconv.FormatInt(f.user.ID, 10)
	set := func(fields map[string]any, want int) domain.User {
		t.Helper()
		r := cvBRequest(t, f, http.MethodPut, userPath+"/credentials", fields, true)
		if r.Code != want || strings.Contains(r.Body.String(), key) {
			t.Fatalf("credential update returned %d, want %d with redacted data", r.Code, want)
		}
		var public domain.User
		if want == http.StatusOK {
			if err := json.Unmarshal(r.Body.Bytes(), &public); err != nil {
				t.Fatal(err)
			}
		}
		return public
	}
	set(map[string]any{"codeBuddyApiKey": key, "codeBuddyInternetEnvironment": "ioa"}, http.StatusOK)
	set(map[string]any{"codeBuddyBaseUrl": "https://user:pass@gateway.example/v1"}, http.StatusBadRequest)
	if saved := set(map[string]any{"codeBuddyBaseUrl": " " + baseURL + " "}, http.StatusOK); saved.CodeBuddyBaseURL != baseURL || !saved.CodeBuddyAPIKeyConfigured || saved.CodeBuddyInternetEnvironment != "ioa" {
		t.Fatal("updating the URL did not preserve the key and edition")
	}
	response := cvBRequest(t, f, http.MethodGet, "/api/assistant/models", nil, true)
	var catalog assistantModelCatalog
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &catalog) != nil || catalog.Default != model || !assistantCatalogLists(catalog, model) {
		t.Fatalf("gateway model not offered: %s", response.Body.String())
	}
	probe := cvBRequest(t, f, http.MethodPost, userPath+"/cli-models/probe", map[string]string{"engine": "codebuddy"}, true)
	if probe.Code != http.StatusOK || !strings.Contains(probe.Body.String(), `"id":"`+model+`"`) {
		t.Fatalf("gateway probe returned %d: %s", probe.Code, probe.Body.String())
	}
	if saved := set(map[string]any{"codeBuddyBaseUrl": ""}, http.StatusOK); saved.CodeBuddyBaseURL != "" || !saved.CodeBuddyAPIKeyConfigured {
		t.Fatal("clearing the custom URL must preserve authentication")
	}
	set(map[string]any{"codeBuddyBaseUrl": baseURL}, http.StatusOK)
	if saved := set(map[string]any{"codeBuddyApiKeyClear": true}, http.StatusOK); saved.CodeBuddyBaseURL != "" || saved.CodeBuddyAPIKeyConfigured {
		t.Fatal("deleting the credential must remove the gateway")
	}
}

func TestCodeBuddyEnterpriseCredentialsAndProbe(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "codebuddy")
	const script = `#!/bin/sh
set -eu
if [ "${1:-}" = --help ] || [ "${3:-}" = --help ]; then
  test -z "${CODEBUDDY_API_KEY:-}"
  printf '%s\n' 'Currently supported: (codewise-chat)'
  exit 0
fi
test "$CODEBUDDY_API_KEY" = ck_enterprise_fixture
test -z "${CODEBUDDY_BASE_URL:-}"
test "$1" = --settings
test "$2" = "{\"endpoint\":\"$LOOPFORGE_ENTERPRISE_FIXTURE_URL\",\"env\":{\"CODEBUDDY_INTERNET_ENVIRONMENT\":\"$CODEBUDDY_INTERNET_ENVIRONMENT\"}}"
case "$CODEBUDDY_INTERNET_ENVIRONMENT" in
  cloudhosted|selfhosted) ;;
  *) exit 1 ;;
esac
printf '%s\n' '{"type":"result","result":"OK"}'
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	t.Setenv("AGENTFLOW_ASSISTANT_MODELS", "public-fixture")
	for _, environment := range []string{domain.CodeBuddyCloudHosted, domain.CodeBuddySelfHosted} {
		t.Run(environment, func(t *testing.T) {
			service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer ck_enterprise_fixture" || r.Header.Get("X-Api-Key") != "ck_enterprise_fixture" {
					t.Error("enterprise catalog request must use the enterprise key")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				switch r.URL.Path {
				case "/tenant/v3/config":
					_, _ = io.WriteString(w, `{"code":0,"data":{"models":[{"id":"other-agent-model"},{"id":"second","name":"Second"},{"id":"first","name":"First"}],"agents":[{"name":"cli","models":["default","first","second","first"]}]}}`)
				case "/offline/v3/config":
					w.WriteHeader(http.StatusServiceUnavailable)
			case "/no-catalog/v3/config":
				w.WriteHeader(http.StatusNotFound)
				case "/denied/v3/config":
					w.WriteHeader(http.StatusUnauthorized)
				case "/redirect/v3/config":
					http.Redirect(w, r, "/tenant/v3/config", http.StatusFound)
				default:
					t.Errorf("unexpected enterprise request: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			t.Cleanup(service.Close)
			t.Setenv("LOOPFORGE_ENTERPRISE_FIXTURE_URL", service.URL+"/tenant")
			f := cvBNewHTTPFixture(t)
			path := "/api/users/" + strconv.FormatInt(f.user.ID, 10)
			send := func(method, suffix string, body map[string]any, wantStatus int, want string) string {
				t.Helper()
				res := cvBRequest(t, f, method, path+suffix, body, true)
				text := res.Body.String()
				if res.Code != wantStatus || !strings.Contains(text, want) || strings.Contains(text, "ck_enterprise_fixture") {
					t.Fatalf("%s %s returned %d: %s", method, suffix, res.Code, text)
				}
				return text
			}
			body := map[string]any{"codeBuddyApiKey": "ck_enterprise_fixture", "codeBuddyInternetEnvironment": environment}
			send(http.MethodPut, "/credentials", body, http.StatusBadRequest, "企业服务地址")
			body["codeBuddyBaseUrl"] = service.URL + "/tenant/"
			send(http.MethodPut, "/credentials", body, http.StatusOK, `"codeBuddyInternetEnvironment":"`+environment+`"`)
			send(http.MethodPut, "/credentials", map[string]any{"codeBuddyBaseUrl": ""}, http.StatusBadRequest, "企业服务地址")
			send(http.MethodPost, "/cli-models/probe", map[string]any{"engine": "codebuddy", "baseUrl": ""}, http.StatusOK, "企业服务地址")
			send(http.MethodPost, "/cli-models/probe", map[string]any{"engine": "codebuddy", "connectOnly": true}, http.StatusOK, `"connected":true`)
			raw := send(http.MethodPost, "/cli-models/probe", map[string]any{"engine": "codebuddy"}, http.StatusOK, `"source":"enterprise"`)
			var models cliModelProbeResult
			if err := json.Unmarshal([]byte(raw), &models); err != nil || len(models.Models) != 2 || models.Models[0].ID != "first" || models.Models[0].Name != "First" || models.Models[1].ID != "second" {
				t.Fatalf("enterprise catalog did not follow the published CLI models: %s", raw)
			}
			send(http.MethodPost, "/cli-models/probe", map[string]any{"engine": "codebuddy", "baseUrl": service.URL + "/no-catalog"}, http.StatusOK, `"source":"cli"`)
			for suffix, want := range map[string]string{"/offline": "HTTP 503", "/denied": "credential_rejected", "/redirect": "HTTP 302"} {
				raw := send(http.MethodPost, "/cli-models/probe", map[string]any{"engine": "codebuddy", "baseUrl": service.URL + suffix}, http.StatusOK, want)
				if strings.Contains(raw, "codewise-chat") || strings.Contains(raw, `"source":"official"`) {
					t.Fatalf("failed enterprise discovery returned an official fallback: %s", raw)
				}
				if suffix == "/offline" && !strings.Contains(raw, `"code":"enterprise_catalog_unavailable"`) {
					t.Fatalf("enterprise outage did not return a code for manual model entry: %s", raw)
				}
			}
			catalog := cvBRequest(t, f, http.MethodGet, "/api/assistant/models", nil, true)
			if catalog.Code != http.StatusOK || !strings.Contains(catalog.Body.String(), `"id":"first"`) || strings.Contains(catalog.Body.String(), "public-fixture") {
				t.Fatalf("enterprise model missing from picker: %s", catalog.Body.String())
			}
			send(http.MethodPut, "/credentials", map[string]any{"codeBuddyBaseUrl": service.URL + "/offline"}, http.StatusOK, "/offline")
			catalog = cvBRequest(t, f, http.MethodGet, "/api/assistant/models", nil, true)
			if catalog.Code != http.StatusOK || !strings.Contains(catalog.Body.String(), `"default":"default"`) || strings.Contains(catalog.Body.String(), "codewise-chat") || strings.Contains(catalog.Body.String(), "public-fixture") {
				t.Fatalf("failed enterprise discovery exposed unverified models: %s", catalog.Body.String())
			}
			send(http.MethodPut, "/credentials", map[string]any{"codeBuddyApiKeyClear": true}, http.StatusOK, "")
			saved, _ := f.s.User(f.user.ID)
			if saved.CodeBuddyBaseURL != "" || saved.CodeBuddyInternetEnvironment != "" || saved.CodeBuddyAPIKey != "" {
				t.Fatal("enterprise credential still set after deletion")
			}
		})
	}
}

func TestCodeBuddyExplicitModelSurvivesEnterpriseDiscoveryOutage(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/offline/v3/config":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/denied/v3/config":
			w.WriteHeader(http.StatusUnauthorized)
		case "/available/v3/config":
			_, _ = io.WriteString(w, `{"data":{"models":[{"id":"company-other-model"}]}}`)
		case "/published/v3/config":
			_, _ = io.WriteString(w, `{"data":{"models":[{"id":"company-model"},{"id":"codex:company-model"}]}}`)
		case "/empty/v3/config":
			_, _ = io.WriteString(w, `{"data":{"models":[]}}`)
		default:
			t.Errorf("unexpected catalog path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(service.Close)
	user := domain.User{CodeBuddyAPIKey: "ck_fixture", CodeBuddyInternetEnvironment: domain.CodeBuddySelfHosted}
	ctx := context.Background()
	const requested = "codebuddy:company-model"
	catalogAt := func(path string) assistantModelCatalog {
		user.CodeBuddyBaseURL = service.URL + path
		return withCodeBuddyPersonalModels(ctx, loadAssistantModels(user.CodeBuddyInternetEnvironment, user.CodeBuddyAPIKey), user)
	}
	for _, path := range []string{"/offline", "/published"} {
		catalog := catalogAt(path)
		for _, tc := range []struct{ request, want string }{
			{request: "company-model", want: "company-model"},
			{request: requested, want: "company-model"},
			{request: "codebuddy:codex:company-model", want: "codebuddy:codex:company-model"},
		} {
			model, err := assistantTurnCatalogModel(tc.request, catalog, user, true)
			if err != nil || model != tc.want {
				t.Fatalf("model %q with %s catalog = %q, %v; want %q", tc.request, path, model, err, tc.want)
			}
		}
	}
	catalog := catalogAt("/offline")
	if model, err := assistantTurnCatalogModel(requested, catalog, user, false); err != nil || model != "company-model" {
		t.Fatalf("preserve the model for a non-exact request during an outage: %q, %v", model, err)
	}
	if model, err := assistantTurnCatalogModel("", catalog, user, true); err != nil || model != assistantDefaultModel {
		t.Fatalf("a request without a model keeps the CLI default: %q, %v", model, err)
	}
	if _, err := assistantTurnCatalogModel("codebuddy:--unsafe", catalog, user, true); err == nil {
		t.Fatal("invalid model ID was accepted during an outage")
	}
	for _, path := range []string{"/denied", "/available", "/empty"} {
		if _, err := assistantTurnCatalogModel(requested, catalogAt(path), user, true); err == nil {
			t.Fatalf("unlisted model was accepted after a response from %s", path)
		}
	}
	user.CodeBuddyModels = []domain.CLIModel{{ID: "company-manual"}}
	catalog = catalogAt("/offline")
	if _, err := assistantTurnCatalogModel(requested, catalog, user, true); err == nil {
		t.Fatal("the outage bypassed the user's saved model catalog")
	}
}

func TestCodeBuddyEndpointTypeChangesDropInheritedURLs(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	path := "/api/users/" + strconv.FormatInt(f.user.ID, 10)
	const enterpriseURL = "https://enterprise.example.test"
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("enterprise probe contacted the stored gateway at %s", r.URL.Path)
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(gateway.Close)
	gatewayURL := gateway.URL + "/v1"
	save := func(fields map[string]any) domain.User {
		t.Helper()
		res := cvBRequest(t, f, http.MethodPut, path+"/credentials", fields, true)
		var user domain.User
		if err := json.Unmarshal(res.Body.Bytes(), &user); res.Code != http.StatusOK || err != nil {
			t.Fatalf("save returned %d: %s", res.Code, res.Body)
		}
		return user
	}
	enterprise := map[string]any{"codeBuddyApiKey": "ck_edition_fixture", "codeBuddyInternetEnvironment": "cloudhosted", "codeBuddyBaseUrl": enterpriseURL}
	save(enterprise)
	oldDiscover := discoverCLIModels
	discoverCLIModels = func(_ context.Context, environment, apiKey string) []string {
		if environment != "ioa" || apiKey != "ck_edition_fixture" {
			t.Error("the new issuing site should use the official CLI path")
		}
		return []string{"official-model"}
	}
	t.Cleanup(func() { discoverCLIModels = oldDiscover })
	probe := cvBRequest(t, f, http.MethodPost, path+"/cli-models/probe", map[string]any{"engine": "codebuddy", "environment": "ioa"}, true)
	if probe.Code != http.StatusOK || !strings.Contains(probe.Body.String(), `"id":"official-model"`) {
		t.Fatalf("probe inherited the enterprise endpoint: %s", probe.Body)
	}
	if stored, _ := f.s.User(f.user.ID); stored.CodeBuddyBaseURL != enterpriseURL {
		t.Fatal("probe changed the stored enterprise credential")
	}
	if saved := save(map[string]any{"codeBuddyInternetEnvironment": "ioa"}); saved.CodeBuddyBaseURL != "" || !saved.CodeBuddyAPIKeyConfigured {
		t.Fatal("switching to iOA should clear the enterprise endpoint and keep the key")
	}
	save(enterprise)
	if saved := save(map[string]any{"codeBuddyInternetEnvironment": "ioa", "codeBuddyBaseUrl": gatewayURL}); saved.CodeBuddyBaseURL != gatewayURL {
		t.Fatal("switching to iOA lost the explicit gateway")
	}
	if saved := save(map[string]any{"codeBuddyInternetEnvironment": "internal"}); saved.CodeBuddyBaseURL != gatewayURL {
		t.Fatal("switching between official sites lost the configured gateway")
	}
	save(map[string]any{"codeBuddyInternetEnvironment": "ioa"})
	probe = cvBRequest(t, f, http.MethodPost, path+"/cli-models/probe", map[string]any{"engine": "codebuddy", "environment": "selfhosted"}, true)
	if probe.Code != http.StatusOK || !strings.Contains(probe.Body.String(), "企业服务地址") {
		t.Fatalf("switching the probe to enterprise should require a service URL: %d %s", probe.Code, probe.Body)
	}
	res := cvBRequest(t, f, http.MethodPut, path+"/credentials", map[string]any{"codeBuddyInternetEnvironment": "selfhosted"}, true)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "企业服务地址") {
		t.Fatalf("switching to enterprise should require a service URL: %d %s", res.Code, res.Body)
	}
	if stored, _ := f.s.User(f.user.ID); stored.CodeBuddyInternetEnvironment != "ioa" || stored.CodeBuddyBaseURL != gatewayURL {
		t.Fatal("switching to enterprise without an address changed the stored credential")
	}
	if saved := save(map[string]any{"codeBuddyInternetEnvironment": "selfhosted", "codeBuddyBaseUrl": gatewayURL}); saved.CodeBuddyBaseURL != gatewayURL {
		t.Fatal("switching to enterprise lost the explicitly supplied URL")
	}
}

// A request without a model runs on the default the picker shows: the first
// saved personal CodeBuddy model. Environment models stay accepted.
func TestCodeBuddyPersonalModelsDefaultMatchesPicker(t *testing.T) {
	user := domain.User{CodeBuddyAPIKey: "test-only", CodeBuddyModels: []domain.CLIModel{{ID: "personal-a"}, {ID: "personal-b", Name: "B"}}}
	base := assistantModelCatalog{Default: "env-default", Models: []assistantModel{{ID: "env-default"}, {ID: "env-other"}}}

	ctx := context.Background()
	catalog := withCodeBuddyPersonalModels(ctx, base, user)
	if catalog.Default != "personal-a" {
		t.Fatalf("default = %q, want the first saved model", catalog.Default)
	}
	for _, id := range []string{"env-default", "env-other", "personal-a", "personal-b"} {
		if got := assistantAllowedUserModel(id, catalog, user); got != id {
			t.Fatalf("model %s not accepted: %q", id, got)
		}
	}
	if got := assistantAllowedUserModel("", catalog, user); got != "personal-a" {
		t.Fatalf("empty request runs on %q, want personal-a", got)
	}

	// Without saved models (or without a personal key) nothing changes.
	if got := withCodeBuddyPersonalModels(ctx, base, domain.User{CodeBuddyAPIKey: "test-only"}); got.Default != "env-default" || len(got.Models) != 2 {
		t.Fatalf("catalog without saved models changed: %+v", got)
	}
	if got := withCodeBuddyPersonalModels(ctx, base, domain.User{CodeBuddyModels: user.CodeBuddyModels}); got.Default != "env-default" {
		t.Fatalf("saved models without a key changed the default: %+v", got)
	}

	if model, err := scheduledRunModel(context.Background(), "", user); err != nil || model != "personal-a" {
		t.Fatalf("scheduled run without a model = %q, %v; want personal-a", model, err)
	}
	if model, err := scheduledRunModel(context.Background(), "personal-b", user); err != nil || model != "personal-b" {
		t.Fatalf("scheduled run with a saved model = %q, %v", model, err)
	}
}

func TestCodeBuddySwitchToInternationalDropsEnterpriseURL(t *testing.T) {
	oldService := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("international probe contacted the old enterprise service at %s", r.URL.Path)
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(oldService.Close)

	bin := filepath.Join(t.TempDir(), "codebuddy")
	script := `#!/bin/sh
set -eu
test -z "${CODEBUDDY_INTERNET_ENVIRONMENT:-}"
test -z "${CODEBUDDY_BASE_URL:-}"
test "$CODEBUDDY_API_KEY" = "ck_international_fixture"
printf '%s\n' '{"type":"result","result":"OK"}'
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	oldDiscover := discoverCLIModels
	discoverCLIModels = func(_ context.Context, environment, apiKey string) []string {
		if environment != "" || apiKey != "ck_international_fixture" {
			t.Error("model discovery did not use the international site")
		}
		return []string{"international-fixture"}
	}
	t.Cleanup(func() { discoverCLIModels = oldDiscover })

	for _, tc := range []struct {
		name, environment string
		explicitEmpty     bool
	}{
		{name: "alias with omitted URL", environment: "public"},
		{name: "alias with empty URL", environment: "public", explicitEmpty: true},
		{name: "official option with empty URL", explicitEmpty: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := cvBNewHTTPFixture(t)
			path := "/api/users/" + strconv.FormatInt(f.user.ID, 10)
			res := cvBRequest(t, f, http.MethodPut, path+"/credentials", map[string]any{
				"codeBuddyApiKey": "ck_international_fixture", "codeBuddyInternetEnvironment": "cloudhosted", "codeBuddyBaseUrl": oldService.URL,
			}, true)
			if res.Code != http.StatusOK {
				t.Fatalf("save enterprise credential: %d %s", res.Code, res.Body)
			}
			probe := map[string]any{"engine": "codebuddy", "environment": tc.environment}
			save := map[string]any{"codeBuddyInternetEnvironment": tc.environment}
			if tc.explicitEmpty {
				probe["baseUrl"], save["codeBuddyBaseUrl"] = "", ""
			}
			res = cvBRequest(t, f, http.MethodPost, path+"/cli-models/probe", probe, true)
			if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"id":"international-fixture"`) {
				t.Fatalf("fetch international models: %d %s", res.Code, res.Body)
			}
			probe["connectOnly"] = true
			res = cvBRequest(t, f, http.MethodPost, path+"/cli-models/probe", probe, true)
			if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"connected":true`) {
				t.Fatalf("test international connection: %d %s", res.Code, res.Body)
			}
			if stored, _ := f.s.User(f.user.ID); stored.CodeBuddyBaseURL != oldService.URL {
				t.Fatal("probing a different site changed the stored enterprise URL")
			}
			res = cvBRequest(t, f, http.MethodPut, path+"/credentials", save, true)
			stored, _ := f.s.User(f.user.ID)
			if res.Code != http.StatusOK || stored.CodeBuddyInternetEnvironment != "" || stored.CodeBuddyBaseURL != "" {
				t.Fatalf("save international credential and clear the old URL: %d %s", res.Code, res.Body)
			}
		})
	}
}
