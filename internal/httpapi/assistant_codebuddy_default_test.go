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
test "$CODEBUDDY_API_KEY" = ck_enterprise_fixture
test -z "${CODEBUDDY_BASE_URL:-}"
test "$1" = --settings
test "$2" = '{"endpoint":"https://enterprise.example.test/tenant"}'
case "$CODEBUDDY_INTERNET_ENVIRONMENT" in
  cloudhosted|selfhosted) ;;
  *) exit 1 ;;
esac
if [ "$3" = --help ]; then
  printf 'Currently supported: (%s-model)\n' "$CODEBUDDY_INTERNET_ENVIRONMENT"
else
  printf '%s\n' '{"type":"result","result":"OK"}'
fi
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	for _, environment := range []string{domain.CodeBuddyCloudHosted, domain.CodeBuddySelfHosted} {
		t.Run(environment, func(t *testing.T) {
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
			body["codeBuddyBaseUrl"] = "https://enterprise.example.test/tenant/"
			send(http.MethodPut, "/credentials", body, http.StatusOK, `"codeBuddyInternetEnvironment":"`+environment+`"`)
			send(http.MethodPut, "/credentials", map[string]any{"codeBuddyBaseUrl": ""}, http.StatusBadRequest, "企业服务地址")
			send(http.MethodPost, "/cli-models/probe", map[string]any{"engine": "codebuddy", "baseUrl": ""}, http.StatusOK, "企业服务地址")
			send(http.MethodPost, "/cli-models/probe", map[string]any{"engine": "codebuddy", "connectOnly": true}, http.StatusOK, `"connected":true`)
			send(http.MethodPost, "/cli-models/probe", map[string]any{"engine": "codebuddy"}, http.StatusOK, `"id":"`+environment+`-model"`)
			catalog := cvBRequest(t, f, http.MethodGet, "/api/assistant/models", nil, true)
			if catalog.Code != http.StatusOK || !strings.Contains(catalog.Body.String(), `"id":"`+environment+`-model"`) {
				t.Fatalf("enterprise model missing from picker: %s", catalog.Body.String())
			}
			send(http.MethodPut, "/credentials", map[string]any{"codeBuddyApiKeyClear": true}, http.StatusOK, "")
			saved, _ := f.s.User(f.user.ID)
			if saved.CodeBuddyBaseURL != "" || saved.CodeBuddyInternetEnvironment != "" || saved.CodeBuddyAPIKey != "" {
				t.Fatal("enterprise credential still set after deletion")
			}
		})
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
