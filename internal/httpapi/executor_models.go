package httpapi

import (
	"context"
	"net/http"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
)

// executorModelInfo describes one selectable model of a built-in CLI.
type executorModelInfo struct {
	ID      string                 `json:"id"`
	Name    string                 `json:"name"`
	Family  string                 `json:"family"`
	Credits string                 `json:"credits,omitempty"`
	Efforts []executorEffortOption `json:"efforts"`
}

// executorEffortOption is one reasoning-effort level of a built-in CLI.
type executorEffortOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// executorModelCatalog is the per-CLI model and effort catalog used by the
// agent wizard. CustomModel marks CLIs that accept free-form model IDs
// (custom base URLs). Configured means a SOP run can use the CLI for the
// caller; Personal means the caller saved their own key for it.
type executorModelCatalog struct {
	Configured  bool                   `json:"configured"`
	Personal    bool                   `json:"personal"`
	Source      string                 `json:"source,omitempty"`
	Default     string                 `json:"default,omitempty"`
	CustomModel bool                   `json:"customModel,omitempty"`
	Models      []executorModelInfo    `json:"models"`
	Efforts     []executorEffortOption `json:"efforts"`
	// RunnerDisabled marks a CLI the requested machine does not enable.
	RunnerDisabled bool `json:"runnerDisabled,omitempty"`
	// Connections lists the models of each saved connection when a CLI has more
	// than one. Models stays authoritative for the default connection, so a
	// reader that ignores this field still offers a working list.
	Connections []executorModelConnection `json:"connections,omitempty"`
}

// executorModelConnection is one saved connection of a CLI with the models it
// offers. Each connection is an address plus a key, so two of them can expose
// different catalogs under the same CLI.
type executorModelConnection struct {
	ID          string              `json:"id"`
	Name        string              `json:"name,omitempty"`
	Default     bool                `json:"default,omitempty"`
	BaseURL     string              `json:"baseUrl,omitempty"`
	Personal    bool                `json:"personal"`
	Source      string              `json:"source,omitempty"`
	CustomModel bool                `json:"customModel,omitempty"`
	Models      []executorModelInfo `json:"models"`
}


type builtinExecutorModel struct {
	id      string
	name    string
	efforts []string
}

// Reasoning levels offered by the built-in models on each CLI.
var builtinExecutorModels = func() map[string][]builtinExecutorModel {
	legacy := []string{"low", "medium", "high"}
	lowHighMax := []string{"low", "high", "max"}
	offLowHighMax := []string{"none", "low", "high", "max"}
	xhigh := []string{"low", "medium", "high", "xhigh"}
	max := []string{"low", "medium", "high", "xhigh", "max"}
	maxWithoutXHigh := []string{"low", "medium", "high", "max"}
	ultra := []string{"low", "medium", "high", "xhigh", "max", "ultra"}
	return map[string][]builtinExecutorModel{
		assistantEngineCodex: {
			{"gpt-6.1-sol", "GPT-6.1 Sol", ultra},
			{"gpt-6.1-terra", "GPT-6.1 Terra", ultra},
			{"gpt-6.2-sol", "GPT-6.2 Sol", ultra},
			{"gpt-6.2-astra", "GPT-6.2 Astra", ultra},
			{"gpt-6-astra", "GPT-6 Astra", ultra},
			{"gpt-6-sol", "GPT-6 Sol", ultra},
			{"gpt-6-luna", "GPT-6 Luna", max},
			{"gpt-5.6-sol", "GPT-5.6 Sol", ultra},
			{"gpt-5.6-terra", "GPT-5.6 Terra", ultra},
			{"gpt-5.6-luna", "GPT-5.6 Luna", max},
			{"gpt-5.5", "GPT-5.5", xhigh},
		},
		assistantEngineClaude: {
			{"claude-fable-5-1", "Claude Fable 5.1", max},
			{"claude-fable-5-2", "Claude Fable 5.2", max},
			{"claude-fable-5", "Claude Fable 5", max},
			{"claude-opus-5-5", "Claude Opus 5.5", max},
			{"claude-opus-5", "Claude Opus 5", max},
			{"claude-opus-4-8", "Claude Opus 4.8", max},
			{"claude-opus-4-7", "Claude Opus 4.7", max},
			{"claude-opus-4-6", "Claude Opus 4.6", maxWithoutXHigh},
			{"claude-sonnet-5-5", "Claude Sonnet 5.5", max},
			{"claude-sonnet-5", "Claude Sonnet 5", max},
			{"claude-sonnet-4-6", "Claude Sonnet 4.6", maxWithoutXHigh},
			// Keep accepting effort values saved in existing 4.5 conversations.
			{"claude-sonnet-4-5", "Claude Sonnet 4.5", legacy},
			{"claude-haiku-5-5", "Claude Haiku 5.5", max},
			{"claude-haiku-4-5", "Claude Haiku 4.5", legacy},
		},
		runtime.AgentCLIKimi: {
			{"k3.1-pro", "K3.1 Pro", lowHighMax},
			{"k3.1-pro-highspeed", "K3.1 Pro Highspeed", lowHighMax},
			{"k3", "K3", offLowHighMax},
			{"k3-256k", "K3 256K", offLowHighMax},
			{"kimi-for-coding", "K2.8 Preview", offLowHighMax},
			{"kimi-for-coding-highspeed", "K2.7 Code Highspeed", []string{"none", "thinking"}},
		},
		runtime.AgentCLIDeepSeek: {
			{"deepseek-flash", "DeepSeek V4.1 Flash", domain.ExecutorEffortLevels[runtime.AgentCLIDeepSeek]},
			{"deepseek-v4-pro", "DeepSeek V4 Pro", domain.ExecutorEffortLevels[runtime.AgentCLIDeepSeek]},
		},
		runtime.AgentCLIZCode: {
			{"glm-5.3", "GLM-5.3", lowHighMax},
			{"glm-5.3-flash", "GLM-5.3 Flash", lowHighMax},
		},
	}
}()

var effortOptionLabels = map[string]string{
	"none":      "关闭 none",
	"thinking":  "开启 thinking",
	"minimal":   "最低 minimal",
	"low":       "低 low",
	"medium":    "中 medium",
	"high":      "高 high",
	"xhigh":     "超高 xhigh",
	"max":       "最大 max",
	"ultra":     "极致 ultra",
	"ultracode": "极致 ultracode",
}

func effortOptions(levels []string) []executorEffortOption {
	options := make([]executorEffortOption, 0, len(levels))
	for _, level := range levels {
		label, ok := effortOptionLabels[level]
		if !ok {
			label = level
		}
		options = append(options, executorEffortOption{Value: level, Label: label})
	}
	return options
}

// executorModelCatalogs returns built-in options plus the caller's CodeBuddy
// catalog.
func executorModelCatalogs(kimiBaseURL string, codebuddy assistantModelCatalog) map[string]executorModelCatalog {
	codebuddyModels := make([]executorModelInfo, 0)
	for _, model := range selectableCodeBuddyModels(codebuddy.Models) {
		codebuddyModels = append(codebuddyModels, executorModelInfo{ID: model.ID, Name: model.Name, Credits: model.Credits})
	}
	catalogs := map[string]executorModelCatalog{
		"codebuddy": {
			Default: codebuddy.Default,
			Models:  codebuddyModels,
			Efforts: effortOptions(domain.ExecutorEffortLevels["codebuddy"]),
		},
		"codex": {
			CustomModel: true,
			Efforts:     effortOptions(domain.ExecutorEffortLevels["codex"]),
		},
		"claude": {
			CustomModel: true,
			Efforts:     effortOptions(domain.ExecutorEffortLevels["claude-code"]),
		},
		// Official-endpoint catalogs. OpenCode and Pi have none, so their
		// models come from the Base URL.
		"opencode": {CustomModel: true, Efforts: effortOptions(domain.ExecutorEffortLevels["opencode"])},
		"cursor": {
			CustomModel: true,
			Models:      cursorCatalogModels(),
			Efforts:     effortOptions(domain.ExecutorEffortLevels["cursor"]),
		},
		"agy": {
			CustomModel: true,
			// Slugs from agy models in Gemini API mode. Account-login models
			// are queried from the user's runner because they vary by plan.
			Models: []executorModelInfo{
				{ID: "gemini-3.8-flash-medium", Name: "Gemini 3.8 Flash"},
				{ID: "gemini-4-neon-high", Name: "Gemini 4 Neon"},
				{ID: "gemini-4-carbon-medium", Name: "Gemini 4 Carbon"},
				{ID: "gemini-4-argon-medium", Name: "Gemini 4 Argon"},
				{ID: "gemini-4-hydrogen-high", Name: "Gemini 4 Hydrogen"},
				{ID: "gemini-3.7-flash-medium", Name: "Gemini 3.7 Flash"},
				{ID: "gemini-3.6-flash-medium", Name: "Gemini 3.6 Flash"},
				{ID: "gemini-3.1-pro-high", Name: "Gemini 3.1 Pro"},
			},
			Efforts: effortOptions(domain.ExecutorEffortLevels["agy"]),
		},
		"kimi":  {CustomModel: true, Efforts: effortOptions(domain.ExecutorEffortLevels["kimi"])},
		"pi":    {CustomModel: true, Efforts: effortOptions(domain.ExecutorEffortLevels["pi"])},
		"dsh":   {CustomModel: true, Efforts: effortOptions(domain.ExecutorEffortLevels["dsh"])},
		"zcode": {CustomModel: true, Efforts: effortOptions(domain.ExecutorEffortLevels["zcode"])},
	}
	for engine, catalog := range catalogs {
		modelEngine := engine
		if engine == "claude" {
			modelEngine = assistantEngineClaude
		}
		if engine == runtime.AgentCLIKimi && kimiBaseURL != "" {
			catalog.Efforts = effortOptions(nil)
		}
		for _, model := range builtinExecutorModels[modelEngine] {
			catalog.Models = append(catalog.Models, executorModelInfo{ID: model.id, Name: model.name})
		}
		for i := range catalog.Models {
			id := catalog.Models[i].ID
			catalog.Models[i].Family = assistantModelFamily(id, modelEngine)
			if modelEngine != assistantEngineCodeBuddy {
				id = modelEngine + ":" + id
			}
			catalog.Models[i].Efforts = effortOptions(assistantModelEffortsForBaseURL(id, nil, kimiBaseURL))
		}
		catalogs[engine] = catalog
	}
	return catalogs
}

func cursorCatalogModels() []executorModelInfo {
	var out []executorModelInfo
	for _, model := range runtime.CursorModels() {
		out = append(out, executorModelInfo{ID: model.ID, Name: model.Name})
	}
	return out
}

// userOnConnection mirrors one saved connection into the single-credential map
// every credential reader resolves against, so discovery, protocol and saved
// models all answer for that connection instead of the default one.
func userOnConnection(user domain.User, engine string, conn domain.AgentCLIConnection) domain.User {
	creds := make(map[string]domain.AgentCLICredential, len(user.AgentCLICredentials)+1)
	for kind, cred := range user.AgentCLICredentials {
		creds[kind] = cred
	}
	creds[engine] = conn.Credential()
	user.AgentCLICredentials = creds
	return user
}

// connectionModelList resolves the models one connection offers: its saved list
// first, discovery behind its Base URL next.
func connectionModelList(ctx context.Context, user domain.User, engine string) ([]executorModelInfo, string) {
	discovery := assistantDiscoveredModelsFor(ctx, user, engine)
	models := discovery.models
	out := make([]executorModelInfo, 0, len(models))
	personal := cliModelsOf(models)
	_, baseURL := assistantEngineCredential(user, engine)
	for _, model := range models {
		if model.ID == assistantDefaultModel || (engine == assistantEngineCodeBuddy && codeBuddyIsDefaultModel(model.ID)) {
			continue
		}
		name := strings.TrimSpace(model.Name)
		if name == "" {
			name = model.ID
		}
		modelID := model.ID
		if engine != assistantEngineCodeBuddy {
			modelID = engine + ":" + modelID
		}
		out = append(out, executorModelInfo{
			ID:      model.ID,
			Name:    name,
			Family:  assistantModelFamily(model.ID, engine),
			Efforts: effortOptions(assistantModelEffortsForBaseURL(modelID, personal, baseURL)),
		})
	}
	source := ""
	if len(out) > 0 {
		source = "personal"
	}
	return out, source
}

// executorConnectionCatalogs lists what each saved connection of a CLI offers.
// One connection adds nothing the flat catalog lacks, so it returns nil and
// every reader keeps using Models.
func executorConnectionCatalogs(ctx context.Context, user domain.User, engine string, flat executorModelCatalog) []executorModelConnection {
	list := user.AgentCLIConnections[engine]
	if len(list) < 2 {
		return nil
	}
	out := make([]executorModelConnection, 0, len(list))
	for _, conn := range list {
		entry := executorModelConnection{
			ID:          conn.ID,
			Name:        conn.Name,
			Default:     conn.Default,
			BaseURL:     strings.TrimSpace(conn.BaseURL),
			Personal:    strings.TrimSpace(conn.APIKey) != "",
			CustomModel: flat.CustomModel,
		}
		if conn.Default {
			// The flat catalog already resolved the connection a run uses.
			entry.Models, entry.Source = flat.Models, flat.Source
		} else {
			entry.Models, entry.Source = connectionModelList(ctx, userOnConnection(user, engine, conn), engine)
		}
		out = append(out, entry)
	}
	return out
}

// executorModels returns built-in defaults and effort levels, with the
// signed-in editor's model lists substituted where available.
func (h *catalogHandlers) executorModels(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if c.Query("builtin") == "1" {
		c.JSON(http.StatusOK, executorModelCatalogs("", loadAssistantModels("", "")))
		return
	}
	var user domain.User
	if current, ok := h.requestUser(c.Request, true); ok {
		if stored, found := h.repo.User(current.ID); found {
			user = stored
			refreshOfficialCodeBuddyModels(c.Request.Context(), user)
		}
	}
	_, kimiBaseURL := assistantEngineCredential(user, runtime.AgentCLIKimi)
	catalogs := executorModelCatalogs(kimiBaseURL, loadAssistantModels(user.CodeBuddyInternetEnvironment, user.CodeBuddyAPIKey))
	// A project SOP runs on the caller's project default machine, so the
	// picker resolves credentials against the same machine.
	// Without a default machine the run goes to the cloud pool, if any.
	projectID := strings.TrimSpace(c.Query("projectId"))
	hasCredential := engine.ExecutorCredentials(h.repo, user.ID, projectID)
	if h.engine != nil {
		hasCredential = h.engine.ExecutorCredentials(user.ID, projectID)
	}
	// A role or step bound to a machine runs only the CLIs that machine enables.
	var boundRunner *domain.Runner
	if runnerID := strings.TrimSpace(c.Query("runnerId")); runnerID != "" && projectID != "" {
		if runner, found := h.repo.Runner(runnerID); found && h.repo.CanUseRunner(runner, projectID, user.ID) {
			boundRunner = &runner
			hasCredential = engine.RunnerExecutorAccess(h.repo, user.ID, projectID, runner.ID)
		}
	}
	for _, engine := range append([]string{assistantEngineCodeBuddy}, assistantCLIEngines()...) {
		id := engine
		if engine == assistantEngineClaude {
			id = "claude"
		}
		catalog := catalogs[id]
		key, baseURL := assistantEngineCredential(user, engine)
		catalog.Configured = hasCredential(engine)
		catalog.RunnerDisabled = boundRunner != nil && !boundRunner.SupportsProvider(engine)
		catalog.Personal = key != ""
		catalogs[id] = catalog
		models := assistantDiscoveredModelsFor(c.Request.Context(), user, engine).models
		if len(models) == 0 {
			if engine != assistantEngineCodeBuddy && !assistantUsesBuiltinModels(user, engine) {
				catalog.Models = []executorModelInfo{}
				catalogs[id] = catalog
			}
			continue
		}
		catalog.Source = "personal"
		catalog.Models = make([]executorModelInfo, 0, len(models))
		personal := cliModelsOf(models)
		for _, model := range models {
			if model.ID == assistantDefaultModel || (engine == assistantEngineCodeBuddy && codeBuddyIsDefaultModel(model.ID)) {
				continue
			}
			name := strings.TrimSpace(model.Name)
			if name == "" {
				name = model.ID
			}
			modelID := model.ID
			if engine != assistantEngineCodeBuddy {
				modelID = engine + ":" + modelID
			}
			catalog.Models = append(catalog.Models, executorModelInfo{
				ID:      model.ID,
				Name:    name,
				Family:  assistantModelFamily(model.ID, engine),
				Efforts: effortOptions(assistantModelEffortsForBaseURL(modelID, personal, baseURL)),
			})
		}
		if len(catalog.Models) > 0 {
			catalogs[id] = catalog
		}
	}
	// A CLI with several saved connections carries each one's catalog, so the
	// picker can group models the way the personal settings group connections.
	for _, engine := range append([]string{assistantEngineCodeBuddy}, assistantCLIEngines()...) {
		id := engine
		if engine == assistantEngineClaude {
			id = "claude"
		}
		catalog := catalogs[id]
		catalog.Connections = executorConnectionCatalogs(c.Request.Context(), user, engine, catalog)
		catalogs[id] = catalog
	}
	c.JSON(http.StatusOK, catalogs)
}
