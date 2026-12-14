package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

func TestProbeCLIModelsUsesOfficialEndpointWithoutBaseURL(t *testing.T) {
	h, owner := workbenchFixture(t)
	original := assistantEngineDiscover
	t.Cleanup(func() { assistantEngineDiscover = original })
	handlers := &usersHandlers{deps: h.deps}
	for _, check := range []struct {
		engine, url string
		anthropic   bool
	}{
		{"codex", "https://api.openai.com/v1", false},
		{"claude-code", "https://api.anthropic.com", true},
		{"kimi", "https://api.kimi.com/coding/v1", false},
		{"dsh", "https://api.deepseek.com", false},
		{"zcode", "https://open.bigmodel.cn/api/coding/paas/v4", false},
	} {
		t.Run(check.engine, func(t *testing.T) {
			called := false
			assistantEngineDiscover = func(_ context.Context, engine string, anthropic bool, key, endpoint string) ([]assistantDiscoveredModel, error) {
				called = true
				if engine != check.engine || anthropic != check.anthropic || endpoint != check.url || key != "fixture-key" {
					t.Fatalf("unexpected probe: Anthropic=%v endpoint=%s", anthropic, endpoint)
				}
				return []assistantDiscoveredModel{{ID: "official-model"}}, nil
			}
			input := bytes.NewBufferString(`{"engine":"` + check.engine + `","apiKey":"fixture-key","baseUrl":""}`)
			c, w := workbenchContext(owner, http.MethodPost, "/", input)
			c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(owner.ID, 10)}}
			handlers.probeCLIModels(c)
			if !called || w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"source":"official"`) ||
				!strings.Contains(w.Body.String(), `"id":"official-model"`) || !strings.Contains(w.Body.String(), `"connected":true`) {
				t.Fatalf("result %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestClaudeCodeCredentialModeDiscoversModels(t *testing.T) {
	h, owner := workbenchFixture(t)
	var requests atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/anthropic/v1/models" || r.Header.Get("anthropic-version") == "" {
			t.Error("gateway did not receive an Anthropic model discovery request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch {
		case r.Header.Get("Authorization") == "Bearer fixture-gateway-token" && r.Header.Get("X-Api-Key") == "":
			_, _ = io.WriteString(w, `{"data":[{"id":"bearer-model"}]}`)
		case r.Header.Get("X-Api-Key") == "fixture-gateway-token" && r.Header.Get("Authorization") == "":
			_, _ = io.WriteString(w, `{"data":[{"id":"api-key-model"}]}`)
		default:
			t.Error("gateway received unexpected credential headers")
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer gateway.Close()
	baseURL := gateway.URL + "/anthropic"
	user, err := h.repo.UpdateUserCredentials(owner.ID, repo.UserCredentialUpdate{
		ClaudeCodeAPIKey: "Bearer fixture-gateway-token", ClaudeCodeBaseURL: &baseURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { invalidateAssistantEngineDiscoveryCache(user) })
	for _, tc := range []struct{ request, model string }{
		{`{"engine":"claude-code"}`, `"id":"bearer-model"`},
		{`{"engine":"claude-code","claudeCodeAuthMode":"api-key"}`, `"id":"api-key-model"`},
		{`{"engine":"claude-code","claudeCodeAuthMode":"bearer","apiKey":"fixture-gateway-token"}`, `"id":"bearer-model"`},
	} {
		c, response := workbenchContext(owner, http.MethodPost, "/", bytes.NewBufferString(tc.request))
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(owner.ID, 10)}}
		(&usersHandlers{deps: h.deps}).probeCLIModels(c)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), tc.model) {
			t.Fatalf("probe did not discover %s: %d %s", tc.model, response.Code, response.Body.String())
		}
	}
	stored, _ := h.repo.User(owner.ID)
	if stored.ClaudeCodeAPIKey != user.ClaudeCodeAPIKey {
		t.Fatal("a credential probe changed the saved token")
	}
	models := assistantDiscoveredModelsFor(t.Context(), stored, assistantEngineClaude).models
	if len(models) != 1 || models[0].ID != "bearer-model" || requests.Load() != 4 {
		t.Fatal("composer discovery did not use the saved token exactly once")
	}
}

func TestProbeCodeBuddyIOAModelsReportsMissingCLI(t *testing.T) {
	h, owner := workbenchFixture(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", "")
	t.Setenv("AGENTFLOW_MANAGED_CLI_ROOT", "")
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", t.TempDir())
	original := assistantCLIGlobalDirs
	assistantCLIGlobalDirs = []string{bin}
	t.Cleanup(func() { assistantCLIGlobalDirs = original })

	payload := bytes.NewBufferString(`{"engine":"codebuddy","environment":"ioa"}`)
	c, w := workbenchContext(owner, http.MethodPost, "/", payload)
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(owner.ID, 10)}}
	(&usersHandlers{deps: h.deps}).probeCLIModels(c)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "没有安装") {
		t.Fatalf("missing CodeBuddy CLI: %d %s", w.Code, w.Body.String())
	}
}

func TestProbeOfficialCodeBuddyConnectionUsesSelectedSite(t *testing.T) {
	h, owner := workbenchFixture(t)
	bin := filepath.Join(t.TempDir(), "codebuddy")
	const fixture = `#!/bin/sh
if [ "$CODEBUDDY_API_KEY" != "ck_fixture" ]; then exit 3; fi
case "$CODEBUDDY_INTERNET_ENVIRONMENT" in
  internal) printf '%s\n' '{"type":"result","is_error":true,"result":"401 Unauthorized"}' ;;
  ioa) printf '%s\n' '{"type":"result","is_error":true,"result":"403 Forbidden"}' ;;
  '') printf '%s\n' '{"type":"result","result":"OK"}' ;;
esac
`
	if err := os.WriteFile(bin, []byte(fixture), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	for _, test := range []struct{ environment, message string }{
		{"internal", "国内站鉴权失败（HTTP 401）"}, {"ioa", "iOA拒绝访问"}, {"", ""},
	} {
		body := bytes.NewBufferString(`{"engine":"codebuddy","apiKey":"ck_fixture","baseUrl":"","environment":"` + test.environment + `","connectOnly":true}`)
		c, response := workbenchContext(owner, http.MethodPost, "/", body)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(owner.ID, 10)}}
		(&usersHandlers{deps: h.deps}).probeCLIModels(c)
		if response.Code != http.StatusOK || strings.Contains(response.Body.String(), "ck_fixture") {
			t.Fatalf("invalid probe result: %d %s", response.Code, response.Body.String())
		}
		if test.message == "" {
			if !strings.Contains(response.Body.String(), `"connected":true`) {
				t.Fatalf("expected connection on International: %s", response.Body.String())
			}
		} else if !strings.Contains(response.Body.String(), test.message) || !strings.Contains(response.Body.String(), "credential_rejected") {
			t.Fatalf("wrong-site rejection did not surface its scope: %s", response.Body.String())
		}
	}
}

func TestProbeOfficialCodeBuddyModelsReportsSpecificResults(t *testing.T) {
	for _, tt := range []struct {
		name, body, wantError, wantModel string
		deadline                         time.Duration
	}{
		{
			name:      "wrapped help heading",
			body:      `printf 'Currently\n supported :\n (fixture-model, echo, default-model, --invalid)\n'`,
			wantModel: "fixture-model",
		},
		{
			name:      "unrecognized output",
			body:      `printf 'Ordinary CLI help\n'`,
			wantError: "无法解析 CodeBuddy CLI 的模型列表",
		},
		{
			name:      "no selectable models",
			body:      `printf 'Currently supported: (default, echo, default-model)\n'`,
			wantError: "没有列出可添加的模型",
		},
		{
			name:      "unsuccessful process",
			body:      `printf '%s\n' "$CODEBUDDY_API_KEY" >&2; exit 17`,
			wantError: "退出码 17",
		},
		{
			name:      "rejected api key",
			body:      `printf 'HTTP 401: invalid api key %s\n' "$CODEBUDDY_API_KEY" >&2; exit 1`,
			wantError: "拒绝了你的 API Key",
		},
		{
			name:      "timed out",
			body:      `exec /bin/sleep 5`,
			wantError: "获取 CodeBuddy 模型列表超时",
			deadline:  50 * time.Millisecond,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			installCodeBuddyProbeFixture(t, "[ \"$1\" = --help ] || exit 91\n"+tt.body)
			ctx := context.Background()
			if tt.deadline > 0 {
				withDeadline, cancel := context.WithTimeout(ctx, tt.deadline)
				defer cancel()
				ctx = withDeadline
			}
			result := probeOfficialCodeBuddyModels(ctx, "internal", "test-only-catalog-key")
			if result.Connected || strings.Contains(result.Error, "test-only-catalog-key") {
				t.Fatalf("catalog probe returned an unsafe result: %+v", result)
			}
			if tt.wantError != "" {
				if !strings.Contains(result.Error, tt.wantError) || len(result.Models) != 0 {
					t.Fatalf("want %q with no models, got %+v", tt.wantError, result)
				}
			} else if result.Error != "" || result.Source != "official" || len(result.Models) != 1 || result.Models[0].ID != tt.wantModel {
				t.Fatalf("want model %q, got %+v", tt.wantModel, result)
			}
		})
	}
}

func TestCodeBuddyModelDiscoveryUsesTheCallersTimeout(t *testing.T) {
	installCodeBuddyProbeFixture(t, "sleep 0.25\nprintf 'Currently supported: (fixture-model)\\n'\n")
	_, err := readCodeBuddyModels(context.Background(), "ioa", "", 20*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatalf("short timeout: got %v", err)
	}
	models, err := readCodeBuddyModels(context.Background(), "ioa", "", 5*time.Second)
	if err != nil || len(models) != 1 || models[0] != "fixture-model" {
		t.Fatalf("longer timeout: models=%v err=%v", models, err)
	}
}

func TestProbeOfficialCodeBuddyConnectionUsesFormOrSavedCredentials(t *testing.T) {
	installCodeBuddyProbeFixture(t, `
model=
while [ "$#" -gt 0 ]; do
    if [ "$1" = --model ]; then
        model=$2
        shift
    fi
    shift
done
case "$CODEBUDDY_API_KEY:$CODEBUDDY_INTERNET_ENVIRONMENT:$model" in
    saved-fixture:internal:deepseek-v4.1-flash|draft-fixture:ioa:manual-model)
        printf '%s\n' '{"type":"result","subtype":"success","result":"OK"}' ;;
    offline-fixture:ioa:manual-model)
        printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"text","text":"502 连接被拒绝：可能是代理未启动或端口被拦截，请检查网络代理设置（connect ECONNREFUSED 127.0.0.1:9）"}]}}' '{"type":"result","subtype":"error_during_execution","is_error":true,"result":null}' ;;
    busy-fixture:ioa:manual-model)
        printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"text","text":"503 Service Unavailable: upstream overloaded"}]}}' '{"type":"result","subtype":"error_during_execution","is_error":true,"result":null}' ;;
    rejected-fixture:ioa:manual-model)
        printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"text","text":"401 Authentication required"}]}}' '{"type":"result","subtype":"success","result":""}' ;;
    *) exit 91 ;;
esac
`)
	f := cvBNewHTTPFixture(t)
	path := "/api/users/" + strconv.FormatInt(f.user.ID, 10)
	saved := cvBRequest(t, f, http.MethodPut, path+"/credentials", map[string]string{
		"codeBuddyApiKey": "saved-fixture", "codeBuddyInternetEnvironment": "internal",
	}, true)
	if saved.Code != http.StatusOK {
		t.Fatalf("saving test credentials: %d", saved.Code)
	}
	for _, tt := range []struct {
		name, key, model, wantError string
	}{
		{name: "saved settings and default test model"},
		{name: "draft settings and manually configured model", key: "draft-fixture", model: "manual-model"},
		{name: "authentication failed even with a clean exit", key: "rejected-fixture", model: "manual-model", wantError: "iOA鉴权失败"},
		{name: "invalid model", key: "draft-fixture", model: "--model", wantError: "模型 ID 无效"},
		// The proxy or network is down: point at the server's network, not the model.
		{name: "network failure", key: "offline-fixture", model: "manual-model", wantError: "无法连接模型服务"},
		{name: "provider unavailable", key: "busy-fixture", model: "manual-model", wantError: "暂时不可用"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := map[string]any{"engine": "codebuddy", "connectOnly": true, "model": tt.model}
			if tt.key != "" {
				body["apiKey"], body["environment"] = tt.key, "ioa"
			}
			response := cvBRequest(t, f, http.MethodPost, path+"/cli-models/probe", body, true)
			var result cliModelProbeResult
			if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil {
				t.Fatalf("connection response: %d %s", response.Code, response.Body)
			}
			if tt.wantError == "" {
				if !result.Connected || result.Error != "" || result.Source != "official" || len(result.Models) != 0 {
					t.Fatalf("expected a live connection result, got %+v", result)
				}
			} else if result.Connected || !strings.Contains(result.Error, tt.wantError) {
				t.Fatalf("want %q with no connection, got %+v", tt.wantError, result)
			}
		})
	}
}

func installCodeBuddyProbeFixture(t *testing.T, script string) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "codebuddy")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
}

func TestDiscoverGeminiModelsKeepsGenerativeIDs(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1beta/models" || r.Header.Get("x-goog-api-key") != "fixture-key" {
			http.Error(w, "unexpected model-list request", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"models":[
			{"name":"models/embedding","supportedGenerationMethods":["embedContent"]},
			{"name":"models/gemini-fixture","displayName":"Gemini Fixture","supportedGenerationMethods":["generateContent"]}
		]}`)
	}))
	t.Cleanup(service.Close)
	models, err := discoverGeminiModels(context.Background(), "fixture-key", service.URL+"/v1beta")
	if err != nil || !reflect.DeepEqual(models, []assistantDiscoveredModel{{ID: "gemini-fixture", Name: "Gemini Fixture"}}) {
		t.Fatalf("models=%+v error=%v", models, err)
	}
}

func TestAntigravityGeminiCredentialAndProbeBaseURL(t *testing.T) {
	h, owner := workbenchFixture(t)
	handlers := &usersHandlers{deps: h.deps}
	var requests atomic.Int32
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/gemini/v1beta/models" || r.Header.Get("x-goog-api-key") != "fixture-key" {
			http.Error(w, "unexpected Gemini model request", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"models":[{"name":"models/gemini-fixture","supportedGenerationMethods":["generateContent"]}]}`)
	}))
	t.Cleanup(service.Close)
	request := func(method, body string) *httptest.ResponseRecorder {
		c, w := workbenchContext(owner, method, "/", bytes.NewBufferString(body))
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(owner.ID, 10)}}
		if method == http.MethodPut {
			handlers.user(c)
		} else {
			handlers.probeCLIModels(c)
		}
		return w
	}
	const update = `{"agentCliCredentials":{"agy":{"apiKey":%q,"baseUrl":%q}}}`
	const probe = `{"engine":"agy","baseUrl":%q}`
	baseURL := service.URL + "/gemini"
	versioned := baseURL + "/v1beta/"
	saved := request(http.MethodPut, fmt.Sprintf(update, "fixture-key", versioned))
	if saved.Code != http.StatusOK || !strings.Contains(saved.Body.String(), fmt.Sprintf(`"baseUrl":%q`, baseURL)) {
		t.Fatalf("normalized credential: %d %s", saved.Code, saved.Body.String())
	}
	result := request(http.MethodPost, fmt.Sprintf(probe, versioned))
	if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"id":"gemini-fixture"`) || requests.Load() != 1 {
		t.Fatalf("normalized model probe: %d %s; requests=%d", result.Code, result.Body.String(), requests.Load())
	}
	invalid := baseURL + "/v1beta/interactions"
	message := domain.ErrInvalidAntigravityGeminiBaseURL.Error()
	if failed := request(http.MethodPut, fmt.Sprintf(update, "replacement-key", invalid)); failed.Code != http.StatusBadRequest || !strings.Contains(failed.Body.String(), message) {
		t.Fatalf("invalid credential: %d %s", failed.Code, failed.Body.String())
	}
	if failed := request(http.MethodPost, fmt.Sprintf(probe, invalid)); failed.Code != http.StatusOK || !strings.Contains(failed.Body.String(), message) || requests.Load() != 1 {
		t.Fatalf("invalid model probe: %d %s; requests=%d", failed.Code, failed.Body.String(), requests.Load())
	}
	stored, _ := h.repo.User(owner.ID)
	if cred := stored.AgentCLICredentials["agy"]; cred.BaseURL != baseURL || cred.APIKey != "fixture-key" {
		t.Fatal("invalid update changed the saved credential")
	}
}

func TestAntigravityCatalogFollowsCredentialSource(t *testing.T) {
	ctx := context.Background()
	user := domain.User{AgentCLICredentials: map[string]domain.AgentCLICredential{
		"agy": {APIKey: "fixture-key", Protocol: domain.AgentCLIProtocolGemini},
	}}
	builtin, _ := assistantEngineModels(ctx, user, nil, nil)
	for id, efforts := range map[string][]string{
		"gemini-4-neon-high":     {"low", "medium", "high", "xhigh"},
		"gemini-4-carbon-medium": {"low", "medium", "high"},
		"gemini-4-argon-medium":  {"low", "medium", "high"},
		"gemini-4-hydrogen-high": {"low", "medium", "high", "xhigh"},
	} {
		var found []string
		for _, model := range builtin {
			if model.ID == "agy:"+id {
				found = model.Efforts
				break
			}
		}
		if !reflect.DeepEqual(found, efforts) {
			t.Errorf("built-in %s efforts = %v, want %v", id, found, efforts)
		}
	}

	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1beta/models" && r.Header.Get("x-goog-api-key") == "fixture-key":
			_, _ = io.WriteString(w, `{"models":[{"name":"models/gemini-gateway","displayName":"Gateway Gemini","supportedGenerationMethods":["generateContent"]}]}`)
		case (r.URL.Path == "/models" || r.URL.Path == "/v1/models") && r.Header.Get("Authorization") == "Bearer fixture-key":
			_, _ = io.WriteString(w, `{"data":[]}`)
		default:
			t.Errorf("unexpected Gemini catalog request: %s", r.URL.Path)
		}
	}))
	t.Cleanup(service.Close)
	cred := user.AgentCLICredentials["agy"]
	cred.BaseURL = service.URL
	user.AgentCLICredentials["agy"] = cred
	custom, _ := assistantEngineModels(ctx, user, nil, nil)
	if len(custom) != 1 || custom[0].ID != "agy:gemini-gateway" {
		t.Fatalf("custom endpoint models = %+v", custom)
	}
	cred.Protocol = domain.AgentCLIProtocolChat
	user.AgentCLICredentials["agy"] = cred
	if fallback, _ := assistantEngineModels(ctx, user, nil, nil); len(fallback) != 0 {
		t.Fatalf("an unavailable gateway offered native models: %+v", fallback)
	}
}

func TestCursorModelFamiliesFoldGemini4(t *testing.T) {
	output := `
gemini-4-neon-low - Gemini 4 Neon Low
gemini-4-neon-medium - Gemini 4 Neon Medium
gemini-4-neon-high - Gemini 4 Neon High
gemini-4-neon-xhigh - Gemini 4 Neon Extra High
gemini-4-carbon-low - Gemini 4 Carbon Low
gemini-4-carbon-medium - Gemini 4 Carbon Medium
gemini-4-carbon-high - Gemini 4 Carbon High
gemini-4-hydrogen-low - Gemini 4 Hydrogen Low
gemini-4-hydrogen-medium - Gemini 4 Hydrogen Medium
gemini-4-hydrogen-high - Gemini 4 Hydrogen High
gemini-4-hydrogen-xhigh - Gemini 4 Hydrogen Extra High
gemini-4-argon-low - Gemini 4 Argon Low
gemini-4-argon-medium - Gemini 4 Argon Medium (default)
gemini-4-argon-high - Gemini 4 Argon High
`
	got := cursorModelFamilies(parseCursorModels(output))
	want := []domain.CLIModel{
		{ID: "gemini-4-neon", Name: "Gemini 4 Neon"},
		{ID: "gemini-4-carbon", Name: "Gemini 4 Carbon"},
		{ID: "gemini-4-hydrogen", Name: "Gemini 4 Hydrogen"},
		{ID: "gemini-4-argon", Name: "Gemini 4 Argon"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("families:\n got %v\nwant %v", got, want)
	}
}

func TestCodeBuddySettingsActionsAllowColdStartup(t *testing.T) {
	if testing.Short() {
		t.Skip("exercises CLI startup beyond the background discovery deadline")
	}
	installCodeBuddyProbeFixture(t, `sleep 23
if [ "$1" = "--help" ]; then
  printf 'Currently supported: (fixture-model)\n'
else
  printf '%s\n' '{"type":"result","subtype":"success","result":"OK"}'
fi`)
	// Both manual actions start the CLI. Run their independent probes together
	// so the test only pays for one cold-start interval.
	catalog := make(chan cliModelProbeResult, 1)
	go func() { catalog <- probeOfficialCodeBuddyModels(context.Background(), "ioa", "fixture") }()
	connection := probeCodeBuddyConnectionWithModel(context.Background(), "ioa", "fixture", "fixture-model")
	models := <-catalog
	if models.Error != "" || len(models.Models) != 1 || models.Models[0].ID != "fixture-model" {
		t.Errorf("cold catalog: %+v", models)
	}
	if !connection.Connected || connection.Error != "" {
		t.Errorf("cold connection: %+v", connection)
	}
}

// 「获取可用模型」在官方环境下必须走设置页的 catalog 探测：CLI 异常时
// 返回结构化原因（例如退出码），而不是 15s 超时后的一句通用错误。
func TestProbeOfficialCodeBuddyModelsUsesTheSettingsProbe(t *testing.T) {
	h, owner := workbenchFixture(t)
	installCodeBuddyProbeFixture(t, `[ "$1" = --help ] || exit 91
exit 17`)
	body := bytes.NewBufferString(`{"engine":"codebuddy","apiKey":"ck_fixture","baseUrl":"","environment":"ioa"}`)
	c, response := workbenchContext(owner, http.MethodPost, "/", body)
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(owner.ID, 10)}}
	(&usersHandlers{deps: h.deps}).probeCLIModels(c)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "退出码 17") {
		t.Fatalf("official catalog probe did not use the settings probe: %d %s", response.Code, response.Body.String())
	}
}
