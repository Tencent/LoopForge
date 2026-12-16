package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
)

const assistantDefaultModel = "default"

// assistantChatDefaultModel is the model the legacy sponsor account lends.
// New chat conversations preselect the shared key's default model when one is
// configured; otherwise chat uses the operator's default, like clarification,
// scheduled prompts, reports and executors.
const assistantChatDefaultModel = assistantSponsoredModel

type assistantModel struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Family  string   `json:"family"`
	Credits string   `json:"credits"`
	Efforts []string `json:"efforts"`
	// Engine is set for models that run on a CLI other than CodeBuddy.
	Engine string `json:"engine,omitempty"`
}

type assistantModelCatalog struct {
	Default        string           `json:"default"`
	CustomModel    bool             `json:"customModel,omitempty"`
	DefaultEfforts []string         `json:"defaultEfforts,omitempty"`
	Models         []assistantModel `json:"models"`
	// SponsoredModels is set when users without their own CodeBuddy API Key
	// may still chat on the platform's shared key, limited to these models;
	// SponsoredModel is the first (the default).
	SponsoredModel  string   `json:"sponsoredModel,omitempty"`
	SponsoredModels []string `json:"sponsoredModels,omitempty"`
	// Engines lists the CLIs a signed-in user can switch between.
	Engines             []assistantEngineOption   `json:"engines,omitempty"`
	Preferences         *domain.AssistantDefaults `json:"preferences,omitempty"`
	CursorModelsPending bool                      `json:"cursorModelsPending,omitempty"`
	// An explicit model can reach the CLI during a temporary enterprise catalog outage.
	codeBuddyDiscoveryUnavailable bool
	// Connections lists the models of each saved connection when the CLI has
	// more than one, so the composer can group the picker and send the chosen
	// connection with the turn. Models stays authoritative for the default.
	Connections []assistantModelConnection `json:"connections,omitempty"`
}

// assistantModelConnection is one saved connection with the models it offers.
// Two connections can share an address and differ only by key, so the picker
// groups by this entry rather than by the endpoint.
type assistantModelConnection struct {
	ID          string           `json:"id"`
	Name        string           `json:"name,omitempty"`
	Default     bool             `json:"default,omitempty"`
	BaseURL     string           `json:"baseUrl,omitempty"`
	Personal    bool             `json:"personal"`
	CustomModel bool             `json:"customModel,omitempty"`
	Models      []assistantModel `json:"models"`
}

// assistantConnectionCatalogs lists each saved connection's models for the
// composer. A single connection returns nothing: the flat list already is it.
func assistantConnectionCatalogs(ctx context.Context, user domain.User, engine string, flat []assistantModel, custom bool) []assistantModelConnection {
	list := user.AgentCLIConnections[engine]
	if len(list) < 2 {
		return nil
	}
	out := make([]assistantModelConnection, 0, len(list))
	for _, conn := range list {
		entry := assistantModelConnection{
			ID:          conn.ID,
			Name:        conn.Name,
			Default:     conn.Default,
			BaseURL:     strings.TrimSpace(conn.BaseURL),
			Personal:    strings.TrimSpace(conn.APIKey) != "",
			CustomModel: custom,
		}
		if conn.Default {
			// The flat list was resolved from the default connection's key.
			entry.Models = flat
		} else {
			entry.Models, _ = assistantModelsForEngine(ctx, userOnConnection(user, engine, conn), engine, false)
		}
		out = append(out, entry)
	}
	return out
}

func prefetchAssistantModels() {}

// assistantEngineConnections lists a CLI's saved connections with the models
// each one remembers. The chat catalog is fetched once for every CLI, so the
// menu's grouping has to travel with it; reading the stored lists keeps that
// request free of a second model discovery.
func assistantEngineConnections(user domain.User, engine string) []assistantModelConnection {
	list := user.AgentCLIConnections[engine]
	if len(list) < 2 {
		return nil
	}
	out := make([]assistantModelConnection, 0, len(list))
	for _, conn := range list {
		models := make([]assistantModel, 0, len(conn.Models))
		for _, model := range conn.Models {
			models = append(models, assistantModel{ID: model.ID, Name: model.Name, Engine: engine})
		}
		out = append(out, assistantModelConnection{
			ID:       conn.ID,
			Name:     conn.Name,
			Default:  conn.Default,
			BaseURL:  strings.TrimSpace(conn.BaseURL),
			Personal: strings.TrimSpace(conn.APIKey) != "",
			Models:   models,
		})
	}
	return out
}

// CodeBuddy publishes the models available in each network environment in its
// --help output; the list differs between international, internal and iOA.
var (
	cliModelPattern    = regexp.MustCompile(`Currently supported: \(([^)]*)\)`)
	cliModelMu         sync.Mutex
	cliModelCache      = map[string]cliModelEntry{}
	cliModelGeneration uint64
	discoverCLIModels  = discoverCodeBuddyModels
)

const (
	cliModelTTL = time.Hour
	// cliModelRetryTTL bounds how long a failed discovery is remembered. The
	// CLI may be installed a moment later, or the network may recover, and the
	// pickers must not stay empty for a whole cliModelTTL.
	cliModelRetryTTL = time.Minute
)

type cliModelEntry struct {
	environment string
	models      []string
	// expires is when the next read runs discovery again: cliModelTTL after a
	// successful discovery, cliModelRetryTTL after a failed one.
	expires time.Time
}

// cliModelCacheKey separates accounts within one environment: without a key
// the CLI only prints the environment's fallback list, while an authenticated
// account may unlock extra models (e.g. claude-opus-5.5).
func cliModelCacheKey(environment, apiKey string) string {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return environment
	}
	sum := sha256.Sum256([]byte(apiKey))
	return environment + "|" + hex.EncodeToString(sum[:8])
}

func discoverCodeBuddyModels(ctx context.Context, environment, apiKey string) []string {
	bin, err := resolveCodeBuddyBin()
	if err != nil {
		return nil
	}
	dir, err := os.MkdirTemp("", "loopforge-models-")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--help")
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "CODEBUDDY_CONFIG_DIR=" + dir, "CODEBUDDY_INTERNET_ENVIRONMENT=" + environment}
	if key := strings.TrimSpace(apiKey); key != "" {
		cmd.Env = append(cmd.Env, "CODEBUDDY_API_KEY="+key)
	}
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseCodeBuddyModels(string(out))
}

func codeBuddyDiscoveredModels(ids []string) []assistantDiscoveredModel {
	var models []assistantDiscoveredModel
	for _, id := range ids {
		if !codeBuddyIsDefaultModel(id) && assistantValidEngineModel(id) {
			models = append(models, assistantDiscoveredModel{ID: id})
		}
	}
	return models
}

func parseCodeBuddyModels(help string) []string {
	m := cliModelPattern.FindStringSubmatch(help)
	if m == nil {
		return nil
	}
	var models []string
	for _, id := range strings.Split(m[1], ",") {
		id = strings.TrimSpace(id)
		if id == "" || id == "echo" || strings.Contains(id, ":") {
			continue
		}
		models = append(models, id)
	}
	return models
}

// refreshCLIModels runs discovery when the cached list is missing or stale.
// A failed discovery keeps the last good list and is retried after
// cliModelRetryTTL, so neither a CLI installed later nor a transient failure
// hides the catalog for a full cliModelTTL.
func refreshCLIModels(ctx context.Context, environment, apiKey string) {
	environment = strings.TrimSpace(environment)
	cacheKey := cliModelCacheKey(environment, apiKey)
	cliModelMu.Lock()
	entry, ok := cliModelCache[cacheKey]
	generation := cliModelGeneration
	cliModelMu.Unlock()
	if ok && time.Now().Before(entry.expires) {
		return
	}
	models := discoverCLIModels(ctx, environment, apiKey)
	cliModelMu.Lock()
	defer cliModelMu.Unlock()
	if generation != cliModelGeneration {
		return
	}
	entry = cliModelCache[cacheKey]
	now := time.Now()
	entry.environment = environment
	if models != nil {
		entry.models = models
		entry.expires = now.Add(cliModelTTL)
	} else if now.Before(entry.expires) {
		return
	} else {
		entry.expires = now.Add(cliModelRetryTTL)
	}
	cliModelCache[cacheKey] = entry
}

// forgetCLIModels drops every discovered CodeBuddy catalog so the next read
// asks the CLI again, e.g. right after the CLI was installed on this server.
func forgetCLIModels() {
	cliModelMu.Lock()
	// An in-flight discovery from before installation must not refill the cache.
	cliModelGeneration++
	clear(cliModelCache)
	cliModelMu.Unlock()
}

func refreshOfficialCodeBuddyModels(ctx context.Context, user domain.User) {
	if user.CodeBuddyBaseURL == "" && strings.TrimSpace(user.CodeBuddyAPIKey) != "" && !domain.CodeBuddyUsesEnterpriseEndpoint(user.CodeBuddyInternetEnvironment) {
		refreshCLIModels(ctx, user.CodeBuddyInternetEnvironment, user.CodeBuddyAPIKey)
	}
}

// assistantKnownCatalog validates settings that are not tied to one user's
// environment, such as LOOP roles and notification bots.
func assistantKnownCatalog() assistantModelCatalog {
	catalog := assistantFixedCatalog()
	seen := map[string]bool{}
	for _, model := range catalog.Models {
		seen[model.ID] = true
	}
	cliModelMu.Lock()
	defer cliModelMu.Unlock()
	for _, entry := range cliModelCache {
		for _, id := range entry.models {
			if !seen[id] {
				catalog.Models = append(catalog.Models, assistantListedModel(id, id, ""))
				seen[id] = true
			}
		}
	}
	return catalog
}

func cachedCLIModels(environment, apiKey string) []string {
	cacheKey := cliModelCacheKey(strings.TrimSpace(environment), apiKey)
	cliModelMu.Lock()
	defer cliModelMu.Unlock()
	return cliModelCache[cacheKey].models
}

// models returns the available CLIs and the caller's models. Public catalog
// reads require no credential. Running a model requires a configured identity.
func (h *assistantHandlers) models(c *gin.Context) {
	designer := c.Query("surface") == assistantSurfaceSOPDesigner
	projectID := strings.TrimSpace(c.Query("projectId"))
	if designer {
		current, ok := h.requestUser(c.Request, true)
		if !ok {
			c.JSON(401, gin.H{"error": "请先登录后使用编排助手"})
			return
		}
		if projectID == "" || !h.workbenchProjectAllowed(c, projectID, current.ID) {
			c.JSON(403, gin.H{"error": "请选择可访问的项目后使用编排助手"})
			return
		}
	}
	if raw := strings.TrimSpace(c.Query("executor")); raw != "" && assistantExecutor(raw) != "codebuddy" {
		engine := assistantExecutor(raw)
		if engine == "claude" {
			engine = assistantEngineClaude
		}
		if !slices.Contains(assistantCLIEngines(), engine) {
			c.JSON(400, gin.H{"error": "不支持的执行器"})
			return
		}
		c.Header("Cache-Control", "private, no-store")
		var user domain.User
		if h.repo != nil && c.Query("builtin") != "1" {
			if current, signedIn := h.requestUser(c.Request, true); signedIn {
				user, _ = h.repo.User(current.ID)
			}
		}
		models, pending := assistantModelsForEngine(c.Request.Context(), user, engine, false)
		key, baseURL := assistantEngineCredential(user, engine)
		result := assistantModelCatalog{Models: models, CustomModel: key != "" && baseURL != "", CursorModelsPending: pending}
		if len(models) > 0 {
			result.Default = models[0].ID
		}
		result.Connections = assistantConnectionCatalogs(c.Request.Context(), user, engine, models, result.CustomModel)
		c.JSON(200, result)
		return
	}

	var catalog assistantModelCatalog
	key, shared := h.assistantSharedKey()
	user, signedIn := domain.User{}, false
	if current, ok := h.requestUser(c.Request, true); ok {
		user, signedIn = h.repo.User(current.ID)
	}
	usingSharedKey := signedIn && shared && strings.TrimSpace(user.CodeBuddyAPIKey) == ""
	if designer && key.SponsorID == user.ID {
		usingSharedKey = false
	}
	switch {
	case usingSharedKey:
		// Chat runs on the shared key, so list what that key's environment offers.
		refreshCLIModels(c.Request.Context(), key.InternetEnvironment, key.APIKey)
		catalog = restrictAssistantCatalog(assistantChatCatalog(key.InternetEnvironment, key.APIKey, key.Models), key.Models)
	case signedIn && strings.TrimSpace(user.CodeBuddyAPIKey) != "":
		// A user's own key keeps their environment's models and default: the
		// shared key's default may not exist in that environment.
		catalog = personalCodeBuddyCatalog(c.Request.Context(), user)
	case signedIn:
		// Do not probe a CLI the user has not configured.
		catalog.Default = assistantDefaultModel
	default:
		catalog = assistantChatCatalog("", "", nil)
	}
	if catalog.Default == assistantDefaultModel {
		models := user.CodeBuddyModels
		if usingSharedKey {
			models = nil
		}
		catalog.DefaultEfforts = assistantModelEffortsIn(catalog.Default, models)
	}
	catalog.Models = selectableCodeBuddyModels(catalog.Models)
	if shared {
		catalog.SponsoredModel, catalog.SponsoredModels = key.Models[0], key.Models
	}
	if signedIn {
		c.Header("Cache-Control", "private, no-store")
		if user.AssistantDefaults != (domain.AssistantDefaults{}) {
			catalog.Preferences = &user.AssistantDefaults
		}
		if strings.TrimSpace(c.Query("refresh")) == "1" {
			invalidateAssistantEngineDiscoveryCache(user)
		}
		catalog.Engines = assistantEngineOptions(user, usingSharedKey)
		for i := range catalog.Engines {
			catalog.Engines[i].Connections = assistantEngineConnections(user, catalog.Engines[i].ID)
		}
		cloudPool := false
		if h.engine != nil {
			cloudPool, _ = h.engine.CloudPoolStatus()
		}
		if !cloudPool {
			for i := range catalog.Engines {
				option := &catalog.Engines[i]
				if _, err := resolveAssistantEngineBin(option.ID); errors.Is(err, errAssistantCLIMissing) {
					option.ServerMissing = true
					option.ServerInstallable = runtime.OnDemandInstallable(option.ID)
				}
			}
		}
		var runnerLogin map[string]bool
		if !designer && c.Query("schedule") == "1" {
			projectID := strings.TrimSpace(c.Query("projectId"))
			runnerLogin = make(map[string]bool)
			for i := range catalog.Engines {
				engine := catalog.Engines[i].ID
				if scheduleLoginRunner(h.repo, user.ID, projectID, engine).ID != "" {
					runnerLogin[engine] = true
					catalog.Engines[i].Configured = true
				}
			}
		}
		models, pending := assistantEngineModels(c.Request.Context(), user, runnerLogin)
		catalog.Models = append(catalog.Models, models...)
		catalog.CursorModelsPending = pending
		if designer {
			h.addSOPDesignerRunnerModels(c.Request.Context(), user, projectID, &catalog)
		}
		h.saveCursorCatalog(user)
	}
	c.JSON(200, catalog)
}

func personalCodeBuddyCatalog(ctx context.Context, user domain.User) assistantModelCatalog {
	if strings.TrimSpace(user.CodeBuddyAPIKey) == "" {
		return assistantModelCatalog{Default: assistantDefaultModel}
	}
	refreshOfficialCodeBuddyModels(ctx, user)
	catalog := assistantChatCatalog(user.CodeBuddyInternetEnvironment, user.CodeBuddyAPIKey, nil)
	if personal, _ := codeBuddyPersonalModels(ctx, user); len(personal) > 0 {
		catalog.Default = personal[0].ID
		if listed := selectableCodeBuddyModels(personal); len(listed) > 0 {
			catalog.Models = listed
		}
	}
	return catalog
}

// Keep the CLI default as an execution fallback and for older saved records.
// The model pickers offer the concrete models available to the caller.
func selectableCodeBuddyModels(models []assistantModel) []assistantModel {
	listed := make([]assistantModel, 0, len(models))
	for _, model := range models {
		if !codeBuddyIsDefaultModel(model.ID) {
			listed = append(listed, model)
		}
	}
	return listed
}

func codeBuddyIsDefaultModel(id string) bool {
	return id == assistantDefaultModel || id == "default-model"
}

// withCodeBuddyPersonalModels accepts the user's own CodeBuddy catalog and
// defaults requests without a model to the first of them. The environment's
// models stay accepted.
func withCodeBuddyPersonalModels(ctx context.Context, catalog assistantModelCatalog, user domain.User) assistantModelCatalog {
	personal, unavailable := codeBuddyPersonalModels(ctx, user)
	catalog.codeBuddyDiscoveryUnavailable = unavailable
	if len(personal) == 0 {
		return catalog
	}
	catalog.Models = append(catalog.Models, personal...)
	catalog.Default = personal[0].ID
	return catalog
}

func codeBuddyPersonalModels(ctx context.Context, user domain.User) ([]assistantModel, bool) {
	if strings.TrimSpace(user.CodeBuddyAPIKey) == "" {
		return nil, false
	}
	var models []assistantModel
	discovery := assistantDiscoveredModelsFor(ctx, user, assistantEngineCodeBuddy)
	for _, item := range discovery.models {
		name := item.Name
		if name == "" {
			name = item.ID
		}
		model := assistantListedModel(item.ID, name, "")
		model.Efforts = assistantModelEffortsIn(item.ID, user.CodeBuddyModels)
		models = append(models, model)
	}
	return models, discovery.enterpriseUnavailable
}

// assistantChatCatalog is the catalog used by chat conversations: the same
// models, with the shared key's models listed and its default preselected.
// Pass shared only for turns that run on the shared key (see chatCatalog).
func assistantChatCatalog(environment, apiKey string, shared []string) assistantModelCatalog {
	catalog := loadAssistantModels(environment, apiKey)
	if len(shared) == 0 {
		return catalog
	}
	listed := map[string]bool{}
	for _, model := range catalog.Models {
		listed[model.ID] = true
	}
	for _, id := range shared {
		if !listed[id] {
			name := id
			if id == assistantChatDefaultModel {
				name = "Deepseek-V4.1-Flash"
			}
			catalog.Models = append(catalog.Models, assistantListedModel(id, name, ""))
			listed[id] = true
		}
	}
	catalog.Default = shared[0]
	return catalog
}

// loadAssistantModels never blocks on discovery; validation accepts models the
// caller's environment has advertised.
func loadAssistantModels(environment, apiKey string) assistantModelCatalog {
	if domain.CodeBuddyUsesEnterpriseEndpoint(environment) {
		return assistantModelCatalog{Default: assistantDefaultModel}
	}
	catalog := assistantFixedCatalog()
	seen := map[string]bool{}
	for _, model := range catalog.Models {
		seen[model.ID] = true
	}
	for _, id := range cachedCLIModels(environment, apiKey) {
		if !seen[id] {
			catalog.Models = append(catalog.Models, assistantListedModel(id, id, ""))
			seen[id] = true
		}
	}
	return catalog
}

// assistantModelsForRequest looks up a concrete model with the execution
// account's credentials, including after the local discovery cache expired.
func assistantModelsForRequest(ctx context.Context, user domain.User, model string) assistantModelCatalog {
	environment, key := user.CodeBuddyInternetEnvironment, user.CodeBuddyAPIKey
	catalog := withCodeBuddyPersonalModels(ctx, loadAssistantModels(environment, key), user)
	if model != "" && !assistantCatalogLists(catalog, model) {
		refreshOfficialCodeBuddyModels(ctx, user)
		catalog = withCodeBuddyPersonalModels(ctx, loadAssistantModels(environment, key), user)
	}
	return catalog
}

// assistantFixedCatalog mirrors `codebuddy --help` (CodeBuddy Code 2.180.0)
// --model list, names/credits from the CLI's remote product catalog. Two ids
// are kept although the CLI no longer advertises them: deepseek-v4-flash-ioa
// is pinned by live roles (and was the old built-in executor default), and
// hy4-preview-ioa stays alongside hy4std for existing users.
func assistantFixedCatalog() assistantModelCatalog {
	defaultID := strings.TrimSpace(os.Getenv("AGENTFLOW_ASSISTANT_MODEL"))
	if defaultID == "" {
		defaultID = assistantDefaultModel
	}
	defaultName := defaultID
	if defaultID == assistantDefaultModel {
		defaultName = "CLI 默认模型"
	}
	models := []assistantModel{assistantListedModel(defaultID, defaultName, "")}
	seen := map[string]bool{defaultID: true}
	for _, id := range strings.Split(os.Getenv("AGENTFLOW_ASSISTANT_MODELS"), ",") {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			models = append(models, assistantListedModel(id, id, ""))
			seen[id] = true
		}
	}
	return assistantModelCatalog{Default: defaultID, Models: models}
}

func assistantListedModel(id, name, credits string) assistantModel {
	return assistantModel{ID: id, Name: name, Family: assistantModelFamily(id, assistantEngineCodeBuddy), Credits: credits, Efforts: assistantModelEffortsIn(id, nil)}
}

func assistantModelFamily(id, engine string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if engine == assistantEngineCodeBuddy {
		switch id {
		case "fast-model", "balanced-model", "primary-model", "deep-model":
			return "codebuddy"
		}
	}
	id = id[strings.LastIndexByte(id, '/')+1:]
	switch {
	case strings.HasPrefix(id, "claude"):
		return "claude"
	case strings.HasPrefix(id, "gpt") || strings.Contains(id, "codex"):
		return "gpt"
	case strings.HasPrefix(id, "glm"):
		return "glm"
	case strings.HasPrefix(id, "gemini"):
		return "gemini"
	case id == "grok" || strings.HasPrefix(id, "grok-") || strings.HasPrefix(id, "cursor-grok-"):
		return "grok"
	case id == "muse" || strings.HasPrefix(id, "muse-"):
		return "muse"
	case id == "composer" || strings.HasPrefix(id, "composer-") || (engine == runtime.AgentCLICursor && (id == "auto" || id == "auto-smart")):
		return "cursor"
	case strings.HasPrefix(id, "kimi") || id == "k3" || strings.HasPrefix(id, "k3-") || strings.HasPrefix(id, "k3."):
		return "kimi"
	case strings.HasPrefix(id, "moonshot"):
		return "moonshot"
	case strings.HasPrefix(id, "qwen") || strings.HasPrefix(id, "qvq"):
		return "qwen"
	case strings.HasPrefix(id, "doubao") || strings.HasPrefix(id, "seed-") || strings.HasPrefix(id, "seedream"):
		return "doubao"
	case strings.HasPrefix(id, "ernie") || strings.HasPrefix(id, "wenxin") || strings.HasPrefix(id, "qianfan"):
		return "qianfan"
	case strings.HasPrefix(id, "deepseek"):
		return "deepseek"
	case strings.HasPrefix(id, "minimax"):
		return "minimax"
	case strings.HasPrefix(id, "hy") || strings.Contains(id, "hunyuan"):
		return "hunyuan"
	case strings.HasPrefix(id, "mimo"):
		return "mimo"
	default:
		return "other"
	}
}

func assistantAllowedModel(id string, catalog assistantModelCatalog) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return catalog.Default
	}
	for _, model := range catalog.Models {
		if model.ID == id {
			return id
		}
	}
	return catalog.Default
}
