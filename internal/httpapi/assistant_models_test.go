package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestAssistantDeepSeekCLIDefaultOmitsModelOverride(t *testing.T) {
	const engine = runtime.AgentCLIDeepSeek
	user := domain.User{AgentCLICredentials: map[string]domain.AgentCLICredential{engine: {APIKey: "test-only"}}}
	for _, tc := range []struct{ model, want string }{
		{assistantDefaultModel, ""},
		{"deepseek-flash", "deepseek-flash"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			root := t.TempDir()
			home := filepath.Join(root, "home")
			got, _, err := runAssistantCLI(t.Context(), assistantCLIRequest{
				Executor: engine, Model: tc.model, Prompt: "test", SessionRoot: root,
				Native: true, RemoteBinary: true,
				Execute: func(_ context.Context, _ string, cmd runtime.CommandSpec, creds runtime.RunCredentials, sink runtime.EventSink) (string, error) {
					if _, _, err := runtime.ApplyAgentCLICredential(engine, creds.AgentCLI[engine], cmd.AgentCLI, runtime.HostAgentCLIHome(home), home, cmd.Argv); err != nil {
						return "", err
					}
					sink(domain.TelemetryEvent{Name: "process.stdout", Message: `{"type":"final","reason":{"kind":"completed"},"text":"ok"}`})
					return "", nil
				},
			}, user, nil)
			if err != nil || got != "ok" {
				t.Fatalf("reply = %q, err = %v", got, err)
			}
			data, err := os.ReadFile(filepath.Join(home, ".dsh", "agentflow-model.json"))
			if err != nil {
				t.Fatal(err)
			}
			type modelPatch struct {
				ID     string            `json:"id"`
				Config map[string]string `json:"config"`
			}
			var patch []modelPatch
			if err := json.Unmarshal(data, &patch); err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(patch, func(p modelPatch) bool { return p.ID == "agent-default-model" })
			if i < 0 {
				t.Fatalf("no default configuration in %s", data)
			}
			if model, present := patch[i].Config["model"]; model != tc.want || present != (tc.want != "") {
				t.Fatalf("model patch = %s, want model %q (empty means omitted)", data, tc.want)
			}
		})
	}
}

func TestAssistantModelPickerOmitsCodeBuddyCLIDefault(t *testing.T) {
	t.Setenv("AGENTFLOW_ASSISTANT_MODEL", "")
	t.Setenv("AGENTFLOW_ASSISTANT_MODELS", "default-model,model-a,model-b")
	h, user := workbenchFixture(t)
	stubCLIModelDiscovery(t)

	c, rec := workbenchContext(user, http.MethodGet, "/api/assistant/models", bytes.NewBuffer(nil))
	h.models(c)
	var catalog assistantModelCatalog
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &catalog) != nil {
		t.Fatalf("model picker: %d %s", rec.Code, rec.Body)
	}
	if catalog.Default != assistantDefaultModel || len(catalog.DefaultEfforts) == 0 ||
		assistantCatalogLists(catalog, assistantDefaultModel) || assistantCatalogLists(catalog, "default-model") || !assistantCatalogLists(catalog, "model-b") {
		t.Fatalf("model picker shows the wrong choices: %+v", catalog)
	}
	if got := assistantAllowedModel("", h.chatCatalog(context.Background(), user)); got != assistantDefaultModel {
		t.Fatalf("an omitted request model should still use the CLI fallback, got %q", got)
	}
	t.Setenv("AGENTFLOW_ASSISTANT_MODELS", "")
	c, rec = workbenchContext(user, http.MethodGet, "/api/assistant/models", bytes.NewBuffer(nil))
	h.models(c)
	var unconfigured assistantModelCatalog
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &unconfigured) != nil ||
		unconfigured.Default != assistantDefaultModel || unconfigured.Models == nil || len(unconfigured.Models) != 0 {
		t.Fatalf("unconfigured picker: %d %s", rec.Code, rec.Body)
	}
}

func TestScopedAssistantCatalogUsesPersonalModelsAndKeepsRunnerFallbackSeparate(t *testing.T) {
	h, owner := workbenchFixture(t)
	efforts := []string{"low"}
	baseURL := "https://gateway.example/v1"
	models := []domain.CLIModel{
		{ID: "provider/second", Name: "My second model", ReasoningEfforts: &efforts},
		{ID: "first"},
	}
	_, err := h.repo.UpdateUserCredentials(owner.ID, repo.UserCredentialUpdate{
		AgentCLICredentials: map[string]repo.AgentCLICredentialUpdate{"opencode": {
			APIKey: "fixture", BaseURL: &baseURL, Models: &models,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	get := func(user domain.User, query string) assistantModelCatalog {
		t.Helper()
		c, rec := workbenchContext(user, http.MethodGet, "/api/assistant/models?executor=opencode"+query, &bytes.Buffer{})
		h.models(c)
		var catalog assistantModelCatalog
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "private, no-store" || json.Unmarshal(rec.Body.Bytes(), &catalog) != nil {
			t.Fatalf("scoped catalog: %d %s", rec.Code, rec.Body)
		}
		return catalog
	}
	catalog := get(owner, "")
	if len(catalog.Models) != 2 || catalog.Default != "provider/second" || catalog.Models[0].Name != "My second model" ||
		!slices.Equal(catalog.Models[0].Efforts, efforts) || catalog.Models[1].Name != "first" || !catalog.CustomModel {
		t.Fatalf("saved order, names or efforts lost: %+v", catalog)
	}
	other := domain.User{LoginName: "other-catalog-user"}
	if err := h.repo.PutUser(other); err != nil {
		t.Fatal(err)
	}
	other, _ = h.repo.UserByLoginName(other.LoginName)
	for _, isolated := range []assistantModelCatalog{get(other, ""), get(owner, "&builtin=1")} {
		if len(isolated.Models) != 0 || isolated.CustomModel || isolated.Default != "" {
			t.Fatalf("personal catalog in another credential context: %+v", isolated)
		}
	}
}

func TestEmptyGatewayDoesNotAdvertiseOfficialCodexModels(t *testing.T) {
	h, owner := workbenchFixture(t)
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	if _, err := h.repo.UpdateUserCredentials(owner.ID, repo.UserCredentialUpdate{CodexAPIKey: "fixture", CodexBaseURL: &server.URL}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/assistant/models", "/api/assistant/models?executor=codex", "/api/executor-models"} {
		c, rec := workbenchContext(owner, http.MethodGet, path, &bytes.Buffer{})
		if path == "/api/executor-models" {
			(&catalogHandlers{deps: h.deps}).executorModels(c)
			var catalogs map[string]executorModelCatalog
			if json.Unmarshal(rec.Body.Bytes(), &catalogs) != nil || !catalogs["codex"].Configured || len(catalogs["codex"].Models) != 0 {
				t.Fatalf("role gateway catalog: %s", rec.Body)
			}
		} else {
			h.models(c)
			var catalog assistantModelCatalog
			if json.Unmarshal(rec.Body.Bytes(), &catalog) != nil || slices.ContainsFunc(catalog.Models, func(m assistantModel) bool { return m.Engine == "codex" }) ||
				(path == "/api/assistant/models?executor=codex" && !catalog.CustomModel) {
				t.Fatalf("%s gateway catalog: %s", path, rec.Body)
			}
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
	}
}

func TestCodeBuddyModelPickersUseOnlyTheCurrentAccount(t *testing.T) {
	t.Setenv("AGENTFLOW_ASSISTANT_MODEL", "")
	t.Setenv("AGENTFLOW_ASSISTANT_MODELS", "")
	t.Setenv(assistantSponsorLoginEnv, "")
	h, first := workbenchFixture(t)
	if err := h.repo.PutUser(domain.User{LoginName: "second-account", CodeBuddyAPIKey: "second-key"}); err != nil {
		t.Fatal(err)
	}
	second, _ := h.repo.UserByLoginName("second-account")
	stubCLIModelDiscovery(t)
	discoverCLIModels = func(_ context.Context, environment, key string) []string {
		switch key {
		case first.CodeBuddyAPIKey:
			return []string{"first-account-model"}
		case second.CodeBuddyAPIKey:
			return []string{"second-account-model"}
		case "":
			return []string{"public-model"}
		default:
			t.Fatalf("unexpected discovery account in environment %q", environment)
			return nil
		}
	}
	for _, user := range []domain.User{first, second, {}} {
		refreshCLIModels(context.Background(), user.CodeBuddyInternetEnvironment, user.CodeBuddyAPIKey)
	}

	executors := &catalogHandlers{deps: h.deps}
	for _, tc := range []struct {
		name string
		user domain.User
		want string
	}{
		{"first", first, "first-account-model"},
		{"second", second, "second-account-model"},
		{"guest", domain.User{}, "public-model"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := workbenchContext(tc.user, http.MethodGet, "/api/assistant/models", &bytes.Buffer{})
			var chat assistantModelCatalog
			h.models(c)
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &chat) != nil {
				t.Fatalf("chat models: %d %s", rec.Code, rec.Body)
			}
			var chatIDs []string
			for _, model := range chat.Models {
				if model.Engine == "" || model.Engine == assistantEngineCodeBuddy {
					chatIDs = append(chatIDs, model.ID)
				}
			}
			if !slices.Equal(chatIDs, []string{tc.want}) {
				t.Errorf("chat models = %v, want only %q", chatIDs, tc.want)
			}

			c, rec = workbenchContext(tc.user, http.MethodGet, "/api/executor-models", &bytes.Buffer{})
			var catalog map[string]executorModelCatalog
			executors.executorModels(c)
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &catalog) != nil {
				t.Fatalf("executor models: %d %s", rec.Code, rec.Body)
			}
			var executorIDs []string
			for _, model := range catalog["codebuddy"].Models {
				executorIDs = append(executorIDs, model.ID)
			}
			if !slices.Equal(executorIDs, []string{tc.want}) {
				t.Errorf("executor models = %v, want only %q", executorIDs, tc.want)
			}
		})
	}
}

func TestCodeBuddyModelDiscoveryPerEnvironment(t *testing.T) {
	help := "  --model <model>  Model for the current session. Currently supported: (gpt-5.5, glm-5.3, echo, custom-local:glm-5.2, kimi-k3)\n"
	if got := parseCodeBuddyModels(help); !slices.Equal(got, []string{"gpt-5.5", "glm-5.3", "kimi-k3"}) {
		t.Fatalf("parsed %v", got)
	}
	t.Setenv("AGENTFLOW_ASSISTANT_MODEL", "")
	t.Setenv("AGENTFLOW_ASSISTANT_MODELS", "")
	calls := map[string]int{}
	stubCLIModelDiscovery(t)
	discoverCLIModels = func(_ context.Context, environment, apiKey string) []string {
		calls[environment+"|"+apiKey]++
		if environment == "ioa" && apiKey != "" {
			return []string{"claude-sonnet-5", "claude-opus-5.5"}
		}
		if environment == "ioa" {
			return []string{"claude-sonnet-5"}
		}
		return []string{"gpt-5.5"}
	}
	for range 2 {
		refreshCLIModels(context.Background(), "ioa", "")
	}
	refreshCLIModels(context.Background(), "", "")
	if calls["ioa|"] != 1 || calls["|"] != 1 {
		t.Fatalf("discovery must be cached per environment: %v", calls)
	}
	ioa := loadAssistantModels("ioa", "")
	if ioa.Default != "default" || assistantAllowedModel("claude-sonnet-5", ioa) != "claude-sonnet-5" || assistantAllowedModel("gpt-5.5", ioa) != "default" || assistantAllowedModel("claude-opus-5.5", ioa) != "default" {
		t.Fatalf("ioa catalog: %+v", ioa)
	}
	for range 2 {
		refreshCLIModels(context.Background(), "ioa", "user-key")
	}
	if calls["ioa|user-key"] != 1 {
		t.Fatalf("keyed discovery must be cached per account: %v", calls)
	}
	if account := loadAssistantModels("ioa", "user-key"); !assistantCatalogLists(account, "claude-opus-5.5") {
		t.Fatalf("account models must be listed: %+v", account)
	}
	if public := loadAssistantModels("ioa", ""); assistantCatalogLists(public, "claude-opus-5.5") {
		t.Fatalf("account models appeared in the public catalog: %+v", public)
	}
	if intl := loadAssistantModels("", ""); assistantAllowedModel("gpt-5.5", intl) != "gpt-5.5" {
		t.Fatalf("international catalog: %+v", intl)
	}
}

func TestCodeBuddyModelDiscoveryDuringInstall(t *testing.T) {
	stubCLIModelDiscovery(t)
	started, resume, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	calls := 0
	discoverCLIModels = func(context.Context, string, string) []string {
		calls++
		if calls == 1 {
			close(started)
			<-resume
			return nil
		}
		return []string{"deepseek-v4.1-flash"}
	}
	go func() {
		defer close(finished)
		refreshCLIModels(context.Background(), "ioa", "key")
	}()
	<-started
	forgetCLIModels()
	close(resume)
	<-finished

	refreshCLIModels(context.Background(), "ioa", "key")
	if got := cachedCLIModels("ioa", "key"); !slices.Equal(got, []string{"deepseek-v4.1-flash"}) {
		t.Fatalf("a discovery started before CLI installation kept the catalog empty: %v", got)
	}
}

func TestCodeBuddyModelDiscoveryRetriesFailuresSoon(t *testing.T) {
	stubCLIModelDiscovery(t)
	available, calls := false, 0
	discoverCLIModels = func(context.Context, string, string) []string {
		calls++
		if !available {
			return nil
		}
		return []string{"deepseek-v4.1-flash"}
	}
	key := cliModelCacheKey("ioa", "key")
	expire := func() {
		cliModelMu.Lock()
		defer cliModelMu.Unlock()
		entry := cliModelCache[key]
		entry.expires = time.Now().Add(-time.Second)
		cliModelCache[key] = entry
	}
	cachedFor := func() time.Duration {
		cliModelMu.Lock()
		defer cliModelMu.Unlock()
		return time.Until(cliModelCache[key].expires)
	}
	listed := func() bool { return assistantCatalogLists(loadAssistantModels("ioa", "key"), "deepseek-v4.1-flash") }

	// The CLI is not installed yet: remember the failure briefly instead of
	// probing on every read, but not for the full TTL.
	refreshCLIModels(context.Background(), "ioa", "key")
	refreshCLIModels(context.Background(), "ioa", "key")
	if calls != 1 {
		t.Fatalf("a failed discovery must not be retried on every read: %d calls", calls)
	}
	if window := cachedFor(); window <= 0 || window > cliModelRetryTTL {
		t.Fatalf("failed discovery is cached for %s, want at most %s", window, cliModelRetryTTL)
	}

	// Once the retry window passes, the installed CLI's models are listed.
	available = true
	expire()
	refreshCLIModels(context.Background(), "ioa", "key")
	if calls != 2 || !listed() {
		t.Fatalf("models after the retry window: calls=%d listed=%v", calls, listed())
	}
	if window := cachedFor(); window <= cliModelRetryTTL {
		t.Fatalf("successful discovery is cached for %s, want the full TTL", window)
	}

	// A later failure keeps the last good list and retries soon.
	available = false
	expire()
	refreshCLIModels(context.Background(), "ioa", "key")
	refreshCLIModels(context.Background(), "ioa", "key")
	if calls != 3 || !listed() {
		t.Fatalf("a failed refresh must keep the last good list: calls=%d listed=%v", calls, listed())
	}
	if window := cachedFor(); window <= 0 || window > cliModelRetryTTL {
		t.Fatalf("failed refresh is cached for %s, want at most %s", window, cliModelRetryTTL)
	}
}

func TestCodeBuddyModelDiscoveryBoundsInheritedPipes(t *testing.T) {
	// A child of --help may keep stdout open after the parent is cancelled.
	bin := filepath.Join(t.TempDir(), "codebuddy")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nsleep 6 & wait\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	models := discoverCodeBuddyModels(ctx, "internal", "")
	if models != nil || ctx.Err() == nil || time.Since(start) > 4*time.Second {
		t.Fatalf("discovery returned %d models in %s, context: %v", len(models), time.Since(start), ctx.Err())
	}
}

func TestCodeBuddyModelDiscoveryKeepsCompleteHelpWithInheritedPipes(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "codebuddy")
	script := "#!/bin/sh\necho 'Currently supported: (first-review-model)'\nsleep 4 &\n"
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	if models := discoverCodeBuddyModels(t.Context(), "internal", ""); !slices.Equal(models, []string{"first-review-model"}) {
		t.Fatalf("lost successful --help result: %v", models)
	}
}
