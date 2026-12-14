package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// The assistant stores CLI-prefixed model IDs. Bare concrete IDs from older
// CodeBuddy sessions retain the CodeBuddy interpretation.
const (
	assistantEngineCodeBuddy = "codebuddy"
	assistantEngineCodex     = "codex"
	assistantEngineClaude    = "claude-code"
)

// assistantCLIEngines are the CLIs other than CodeBuddy, in switch order.
func assistantCLIEngines() []string {
	return append([]string{assistantEngineCodex, assistantEngineClaude}, runtime.AgentCLIKinds...)
}

func assistantModelEngine(id string) (engine, model string) {
	id = strings.TrimSpace(id)
	if rest, ok := strings.CutPrefix(id, assistantEngineCodeBuddy+":"); ok {
		return assistantEngineCodeBuddy, strings.TrimSpace(rest)
	}
	for _, engine := range assistantCLIEngines() {
		if rest, ok := strings.CutPrefix(id, engine+":"); ok {
			return engine, strings.TrimSpace(rest)
		}
	}
	return assistantEngineCodeBuddy, id
}

// assistantEngineOption is one entry of the chat composer's CLI switch.
// Credential names the 个人配置 field that enables it.
type assistantEngineOption struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Configured bool   `json:"configured"`
	Personal   bool   `json:"personal"`
	Credential string `json:"credential"`
	// Shared is set when the platform's shared key for this CLI stands in for
	// a personal one.
	Shared bool `json:"shared,omitempty"`
	// Missing and installable are reported only for a cloud chat hosted by this platform.
	ServerMissing     bool                             `json:"serverMissing,omitempty"`
	ServerInstallable bool                             `json:"serverInstallable,omitempty"`
	ExecutionTarget   *domain.AssistantExecutionTarget `json:"executionTarget,omitempty"`
	ExecutionMachine  string                           `json:"executionMachine,omitempty"`
	UnavailableReason string                           `json:"unavailableReason,omitempty"`
}

// assistantEngineCredentialField is the 个人配置 field that enables a CLI.
func assistantEngineCredentialField(engine string) string {
	switch engine {
	case assistantEngineCodeBuddy:
		return "codeBuddyApiKey"
	case assistantEngineCodex:
		return "codexApiKey"
	case assistantEngineClaude:
		return "claudeCodeApiKey"
	}
	return "agentCli." + engine
}

// assistantEngineOptions lists every CLI, configured or not, so the switch
// also shows where to add a key. shared holds the CLIs whose key the platform
// lends to this user (see assistantSharedEngineModels): such a CLI counts as
// configured without a personal key.
func assistantEngineOptions(user domain.User, shared map[string][]string) []assistantEngineOption {
	engines := append([]string{assistantEngineCodeBuddy}, assistantCLIEngines()...)
	out := make([]assistantEngineOption, 0, len(engines))
	for _, engine := range engines {
		key, _ := assistantEngineCredential(user, engine)
		sponsored := key == "" && len(shared[engine]) > 0
		out = append(out, assistantEngineOption{
			ID:         engine,
			Name:       assistantEngineLabel(engine),
			Configured: key != "" || len(shared[engine]) > 0,
			Personal:   key != "",
			Credential: assistantEngineCredentialField(engine),
			Shared:     sponsored,
		})
	}
	return out
}

func assistantEngineLabel(engine string) string {
	switch engine {
	case assistantEngineCodex:
		return "Codex"
	case assistantEngineClaude:
		return "Claude Code"
	case assistantEngineCodeBuddy, "":
		return "CodeBuddy"
	}
	return runtime.AgentCLILabel(engine)
}

func assistantEngineCredential(user domain.User, engine string) (apiKey, baseURL string) {
	switch engine {
	case assistantEngineCodex:
		return strings.TrimSpace(user.CodexAPIKey), strings.TrimSpace(user.CodexBaseURL)
	case assistantEngineClaude:
		return strings.TrimSpace(user.ClaudeCodeAPIKey), strings.TrimSpace(user.ClaudeCodeBaseURL)
	case assistantEngineCodeBuddy:
		return strings.TrimSpace(user.CodeBuddyAPIKey), strings.TrimSpace(user.CodeBuddyBaseURL)
	}
	cred := user.AgentCLICredentials[engine]
	if runtime.IsAgentCLI(engine) && engine != runtime.AgentCLICursor {
		baseURL = strings.TrimSpace(cred.BaseURL)
	}
	return strings.TrimSpace(cred.APIKey), baseURL
}

// assistantEngineProtocol selects the model discovery protocol. For enterprise
// CodeBuddy, the edition selects enterprise discovery and scopes its cache.
func assistantEngineProtocol(user domain.User, engine string) string {
	if engine == assistantEngineCodeBuddy && domain.CodeBuddyUsesEnterpriseEndpoint(user.CodeBuddyInternetEnvironment) {
		return strings.ToLower(strings.TrimSpace(user.CodeBuddyInternetEnvironment))
	}
	if !runtime.IsAgentCLI(engine) {
		return ""
	}
	return runtime.AgentCLIProtocol(engine, user.AgentCLICredentials[engine].Protocol)
}

// assistantEngineAnthropicModels reports whether the model list behind a
// Base URL is the Anthropic one ({base}/v1/models, x-api-key).
func assistantEngineAnthropicModels(engine, protocol string) bool {
	return engine == assistantEngineClaude || protocol == runtime.AgentCLIProtocolMessages
}

func antigravityUsesCustomEndpoint(user domain.User) bool {
	_, baseURL := assistantEngineCredential(user, runtime.AgentCLIAntigravity)
	return baseURL != "" || assistantEngineProtocol(user, runtime.AgentCLIAntigravity) == runtime.AgentCLIProtocolChat
}

func assistantEngineCustomModels(user domain.User, engine string) []domain.CLIModel {
	switch engine {
	case assistantEngineCodeBuddy:
		return user.CodeBuddyModels
	case assistantEngineCodex:
		return user.CodexModels
	case assistantEngineClaude:
		return user.ClaudeCodeModels
	}
	return user.AgentCLICredentials[engine].Models
}

// assistantEngineBuiltinModels is the executor catalog for a CLI, used on the
// official endpoint or a runner using local CLI authentication.
func assistantEngineBuiltinModels(engine string) []assistantDiscoveredModel {
	catalogKey := engine
	if engine == assistantEngineClaude {
		catalogKey = "claude"
	}
	var out []assistantDiscoveredModel
	for _, model := range executorModelCatalogs("", assistantFixedCatalog())[catalogKey].Models {
		out = append(out, assistantDiscoveredModel{ID: model.ID, Name: model.Name})
	}
	return out
}

// assistantValidEngineModel guards model IDs that reach a CLI argument or a
// TOML config override.
func assistantValidEngineModel(model string) bool {
	if model == "" || len(model) > 128 || strings.HasPrefix(model, "-") {
		return false
	}
	for _, r := range model {
		if r <= ' ' || r == 0x7f || r == '"' || r == '\'' || r == '`' || r == '\\' {
			return false
		}
	}
	return true
}

// assistantConversationEngine is the CLI that wrote the conversation's latest
// own reply, "" before the first one. Role replies (SpeakerAgentID) run on
// their own executors and do not count. A turn that failed before producing
// anything leaves no reply, so it does not pin the CLI.
//
// Replies saved before model prefixes carry the CLI on the session Executor
// (legacyExecutor) instead. An unprefixed model is not itself proof of CodeBuddy.
func assistantConversationEngine(messages []assistantMessage, legacyExecutor ...string) string {
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		if m.Role != "assistant" || m.SpeakerAgentID != "" || strings.TrimSpace(m.Model) == "" {
			continue
		}
		if assistantModelHasEnginePrefix(m.Model) {
			engine, _ := assistantModelEngine(m.Model)
			return engine
		}
		if legacy := assistantLegacyExecutor(legacyExecutor...); legacy != "" && legacy != assistantEngineCodeBuddy {
			return legacy
		}
		engine, _ := assistantModelEngine(m.Model)
		return engine
	}
	return ""
}

func assistantModelHasEnginePrefix(id string) bool {
	id = strings.TrimSpace(id)
	for _, engine := range append([]string{assistantEngineCodeBuddy}, assistantCLIEngines()...) {
		if _, ok := strings.CutPrefix(id, engine+":"); ok {
			return true
		}
	}
	return false
}

// assistantLegacyExecutor maps a session Executor saved before model prefixes.
// CodeBuddy and an empty value stay unset so an unprefixed model remains CodeBuddy.
func assistantLegacyExecutor(candidates ...string) string {
	for _, raw := range candidates {
		switch id := strings.ToLower(strings.TrimSpace(raw)); id {
		case assistantEngineCodex:
			return assistantEngineCodex
		case "claude", assistantEngineClaude:
			return assistantEngineClaude
		case "", assistantEngineCodeBuddy:
			continue
		default:
			for _, kind := range domain.AgentCLIExecutorKinds {
				if strings.EqualFold(kind, id) {
					return kind
				}
			}
		}
	}
	return ""
}

// assistantEngineSwitchRefusal keeps a conversation on one CLI. Its native
// session holds tool calls and reasoning that no other CLI can resume, so a
// switch would silently drop them; a new conversation is the only way.
func assistantEngineSwitchRefusal(locked, model string) string {
	engine, _ := assistantModelEngine(model)
	if locked == "" || locked == engine {
		return ""
	}
	return fmt.Sprintf("这个对话由 %s 回复，不能中途切换 CLI；请新建对话后使用 %s", assistantEngineLabel(locked), assistantEngineLabel(engine))
}

func assistantEngineMissingKey(engine string) string {
	return fmt.Sprintf("请先在个人配置中配置 %s API Key 后再使用 %s 模型", assistantEngineLabel(engine), assistantEngineLabel(engine))
}

// assistantTurnUser checks personal credentials, the chosen runner login, or
// the platform's shared key for the chosen CLI.
func (h *assistantHandlers) assistantTurnUser(stored domain.User, model string, runnerLogin bool) (domain.User, string, string) {
	engine, id := assistantModelEngine(model)
	if engine != assistantEngineCodeBuddy {
		if id == "" {
			id = assistantDefaultModel
		}
		if !assistantValidEngineModel(id) {
			return stored, "", "模型 ID 无效"
		}
		if runnerLogin {
			return stored, engine + ":" + id, ""
		}
		user, shared, ok := h.assistantChatUserForEngine(stored, engine)
		if !ok {
			return stored, "", assistantEngineMissingKey(engine)
		}
		if len(shared) > 0 {
			// Choosing only the CLI asks for the shared key's default model.
			if id == assistantDefaultModel {
				id = ""
			}
			forced, allowed := assistantSponsoredModelFor(shared, id)
			if !allowed {
				return stored, "", errAssistantSponsoredModel(assistantEngineLabel(engine), shared)
			}
			return user, engine + ":" + forced, ""
		}
		return user, engine + ":" + id, ""
	}
	user, shared, ok := h.assistantChatUser(stored)
	if !ok {
		if assistantModelUnspecified(model) {
			return stored, "", errFeatureCredentials.Error()
		}
		if !assistantModelHasEnginePrefix(model) {
			return stored, "", "请指定执行器或使用带 CLI 前缀的模型 ID，例如 codex:<model> 或 claude-code:<model>"
		}
		return stored, "", assistantEngineMissingKey(engine)
	}
	if len(shared) > 0 {
		if codeBuddyIsDefaultModel(id) {
			id = ""
		}
		forced, allowed := assistantSponsoredModelFor(shared, id)
		if !allowed {
			return stored, "", errAssistantSponsoredModel(assistantEngineLabel(engine), shared)
		}
		model = forced
	}
	return user, model, ""
}

// assistantAllowedUserModel keeps a well-formed selection for configured
// non-CodeBuddy CLIs. CodeBuddy validates against the account's catalog when
// available and delegates validation to the CLI during an enterprise outage.
func assistantAllowedUserModel(id string, catalog assistantModelCatalog, user domain.User) string {
	engine, model := assistantModelEngine(id)
	if engine == assistantEngineCodeBuddy {
		useRequested := catalog.codeBuddyDiscoveryUnavailable && !codeBuddyIsDefaultModel(model) && assistantValidEngineModel(model)
		if !useRequested {
			model = assistantAllowedModel(model, catalog)
		}
		// Bare IDs imply CodeBuddy. Qualify a literal ID that begins with a
		// recognized CLI prefix so parsing still selects CodeBuddy and the full ID.
		if assistantModelHasEnginePrefix(model) {
			return assistantEngineCodeBuddy + ":" + model
		}
		return model
	}
	if key, _ := assistantEngineCredential(user, engine); key == "" || !assistantValidEngineModel(model) {
		return catalog.Default
	}
	return engine + ":" + model
}

func assistantTurnCatalogModel(requested string, catalog assistantModelCatalog, user domain.User, exact bool) (string, error) {
	model := assistantAllowedUserModel(requested, catalog, user)
	engine, id := assistantModelEngine(requested)
	useDefault := id == "" || id == assistantDefaultModel ||
		(engine == assistantEngineCodeBuddy && codeBuddyIsDefaultModel(id))
	if exact && !useDefault {
		selectedEngine, selectedID := assistantModelEngine(model)
		if selectedEngine != engine || selectedID != id {
			return "", fmt.Errorf("模型 %s 已不在当前目录，请重新选择模型", id)
		}
	}
	return model, nil
}

// assistantScheduledModel normalizes a scheduled model without replacing a
// well-formed selection. The account bound to the task validates it at run time.
func assistantScheduledModel(id string, catalog assistantModelCatalog) string {
	engine, model := assistantModelEngine(id)
	if assistantValidEngineModel(model) {
		if engine != assistantEngineCodeBuddy || model == assistantDefaultModel && assistantModelHasEnginePrefix(id) {
			return engine + ":" + model
		}
		return model
	}
	return assistantAllowedModel(id, catalog)
}

type assistantModelDiscovery struct {
	models                []assistantDiscoveredModel
	cursorPending         bool
	enterpriseUnavailable bool
}

// assistantDiscoveredModelsFor resolves the model list shared by the chat
// composer and role editor. A saved catalog takes precedence over discovery.
func assistantDiscoveredModelsFor(ctx context.Context, user domain.User, engine string) assistantModelDiscovery {
	key, baseURL := assistantEngineCredential(user, engine)
	protocol := assistantEngineProtocol(user, engine)
	result := assistantModelDiscovery{models: assistantSavedModels(user, engine)}
	if len(result.models) == 0 && key != "" && baseURL != "" {
		if assistantEngineAnthropicModels(engine, protocol) {
			protocol = runtime.AgentCLIProtocolMessages
		}
		result.models, result.enterpriseUnavailable = cachedAssistantEngineDiscovery(ctx, engine, protocol, key, baseURL)
	}
	if engine == runtime.AgentCLICursor && key != "" && !user.AgentCLICredentials[engine].ModelsCustomized {
		fresh, pending := cachedCursorModels(key)
		if len(fresh) > 0 {
			result.models = fresh
		}
		result.cursorPending = pending
	}
	return result
}

func assistantSavedModels(user domain.User, engine string) []assistantDiscoveredModel {
	var listed []assistantDiscoveredModel
	for _, model := range assistantEngineCustomModels(user, engine) {
		if model.ID != assistantDefaultModel && assistantValidEngineModel(model.ID) {
			listed = append(listed, assistantDiscoveredModel{
				ID: model.ID, Name: model.Name, Efforts: model.Efforts, DefaultEffort: model.DefaultEffort,
				ReasoningEfforts: model.ReasoningEfforts, DiscoveredReasoningEfforts: model.DiscoveredReasoningEfforts,
			})
		}
	}
	return listed
}

// A custom gateway owns its model names. Its catalog may be empty even when
// it accepts completions for a model supplied by the user.
func assistantUsesBuiltinModels(user domain.User, engine string) bool {
	_, baseURL := assistantEngineCredential(user, engine)
	return baseURL == "" && !(engine == runtime.AgentCLIAntigravity && antigravityUsesCustomEndpoint(user))
}

// assistantModelsForEngine returns unprefixed IDs for the single-CLI picker.
// The combined catalog prefixes those same IDs to identify their executor.
func assistantModelsForEngine(ctx context.Context, user domain.User, engine string, runnerLogin bool) ([]assistantModel, bool) {
	var listed []assistantDiscoveredModel
	var pending bool
	if runnerLogin {
		listed = assistantSavedModels(user, engine)
	} else {
		discovery := assistantDiscoveredModelsFor(ctx, user, engine)
		listed, pending = discovery.models, discovery.cursorPending
	}
	if len(listed) == 0 && (runnerLogin || assistantUsesBuiltinModels(user, engine)) {
		listed = assistantEngineBuiltinModels(engine)
	}
	_, baseURL := assistantEngineCredential(user, engine)
	catalog := cliModelsOf(listed)
	models := make([]assistantModel, 0, len(listed))
	for _, item := range listed {
		if item.ID == assistantDefaultModel {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = item.ID
		}
		models = append(models, assistantModel{
			ID: item.ID, Name: name, Family: assistantModelFamily(item.ID, engine), Engine: engine,
			Efforts: assistantModelEffortsForBaseURL(engine+":"+item.ID, catalog, baseURL),
		})
	}
	return models, pending
}

func assistantEngineModels(ctx context.Context, user domain.User, runnerLogin map[string]bool, shared map[string][]string) (models []assistantModel, cursorModelsPending bool) {
	// Bound gateway fan-out per request. Merge by CLI order, never by
	// response time: callers can use the first model as their default.
	engines := assistantCLIEngines()
	lists := make([][]assistantModel, len(engines))
	pending := make([]bool, len(engines))
	slots := make(chan struct{}, 4)
	var probes sync.WaitGroup
	for i, engine := range engines {
		key, _ := assistantEngineCredential(user, engine)
		if key == "" && !runnerLogin[engine] && len(shared[engine]) > 0 {
			for _, model := range assistantSharedPickerModels(engine, nil, shared[engine]) {
				model.ID = engine + ":" + model.ID
				models = append(models, model)
			}
			continue
		}
		if key == "" && !runnerLogin[engine] && len(assistantSavedModels(user, engine)) == 0 {
			continue
		}
		slots <- struct{}{}
		probes.Go(func() {
			defer func() { <-slots }()
			lists[i], pending[i] = assistantModelsForEngine(ctx, user, engine, runnerLogin[engine])
		})
	}
	probes.Wait()
	for i, listed := range lists {
		cursorModelsPending = cursorModelsPending || pending[i]
		for _, model := range listed {
			model.ID = engines[i] + ":" + model.ID
			models = append(models, model)
		}
	}
	return models, cursorModelsPending
}

type assistantDiscoveredModel struct {
	ID   string
	Name string
	// Efforts and DefaultEffort describe a Cursor family folded out of the
	// CLI's list (domain.CLIModel).
	Efforts                    map[string]string
	DefaultEffort              string
	ReasoningEfforts           *[]string
	DiscoveredReasoningEfforts *[]string
}

type assistantDiscoveryEntry struct {
	models                []assistantDiscoveredModel
	expires               time.Time
	enterpriseUnavailable bool
}

const (
	assistantDiscoveryTTL        = 10 * time.Minute
	assistantDiscoveryFailureTTL = time.Minute
	assistantDiscoveryTimeout    = 4 * time.Second
	// assistantModelPageLimit is the page size requested from providers that
	// paginate model lists. It is not a result cap: discovery keeps requesting
	// pages until the provider reports that none remain.
	assistantModelPageLimit = 1000
	// assistantModelListMaxBytes bounds one model-list page so an oversized
	// response is rejected instead of decoded from a silently truncated body.
	assistantModelListMaxBytes = 4 << 20
	// These are defensive limits for a broken provider that never stops
	// paginating, not product caps. Reaching them returns an error rather than
	// a partial model list.
	assistantDiscoverySafetyMaxModels = 10000
	assistantDiscoveryMaxPages        = 100
)

var (
	assistantDiscoveryCache sync.Map // sha256(engine, protocol, baseURL, key) -> *assistantDiscoveryCall
	// assistantEngineDiscover is a variable so tests can stub the network.
	assistantEngineDiscover = discoverAssistantEngineModels
)

func assistantDiscoveryKey(engine, protocol, apiKey, baseURL string) string {
	sum := sha256.Sum256([]byte(engine + "\x00" + protocol + "\x00" + baseURL + "\x00" + apiKey))
	return hex.EncodeToString(sum[:])
}

func invalidateAssistantEngineDiscoveryCache(user domain.User) {
	for _, engine := range append([]string{assistantEngineCodeBuddy}, assistantCLIEngines()...) {
		key, baseURL := assistantEngineCredential(user, engine)
		if key == "" || baseURL == "" {
			continue
		}
		protocol := assistantEngineProtocol(user, engine)
		if assistantEngineAnthropicModels(engine, protocol) {
			protocol = runtime.AgentCLIProtocolMessages
		}
		assistantDiscoveryCache.Delete(assistantDiscoveryKey(engine, protocol, key, baseURL))
	}
}

// A refresh deletes the call itself. The old owner's result can therefore
// never overwrite a newer catalog, even if the older network request wins last.
type assistantDiscoveryCall struct {
	done chan struct{}
	assistantDiscoveryEntry
}

func cachedAssistantEngineDiscovery(ctx context.Context, engine, protocol, apiKey, baseURL string) ([]assistantDiscoveredModel, bool) {
	cacheKey := assistantDiscoveryKey(engine, protocol, apiKey, baseURL)
	for ctx.Err() == nil {
		call := &assistantDiscoveryCall{done: make(chan struct{})}
		existing, loaded := assistantDiscoveryCache.LoadOrStore(cacheKey, call)
		if loaded {
			current := existing.(*assistantDiscoveryCall)
			select {
			case <-ctx.Done():
				return nil, false
			case <-current.done:
			}
			if time.Now().Before(current.expires) {
				return current.models, current.enterpriseUnavailable
			}
			assistantDiscoveryCache.CompareAndDelete(cacheKey, current)
			continue
		}
		defer close(call.done)
		entry := probeAssistantEngineDiscovery(ctx, engine, protocol, apiKey, baseURL)
		if ctx.Err() == nil {
			call.assistantDiscoveryEntry = entry
		} else {
			// A canceled owner must not leave a shared outage entry.
			assistantDiscoveryCache.CompareAndDelete(cacheKey, call)
		}
		return entry.models, entry.enterpriseUnavailable
	}
	return nil, false
}

func probeAssistantEngineDiscovery(ctx context.Context, engine, protocol, apiKey, baseURL string) assistantDiscoveryEntry {
	now := time.Now()
	probeCtx, cancel := context.WithTimeout(ctx, assistantDiscoveryTimeout)
	defer cancel()
	var models []assistantDiscoveredModel
	var err error
	if engine == assistantEngineCodeBuddy && domain.CodeBuddyUsesEnterpriseEndpoint(protocol) {
		models, err = discoverEnterpriseCodeBuddyModels(probeCtx, apiKey, baseURL)
	} else if protocol == runtime.AgentCLIProtocolGemini {
		models, err = discoverGeminiModels(probeCtx, apiKey, baseURL)
	} else {
		models, err = assistantEngineDiscover(probeCtx, engine, protocol == runtime.AgentCLIProtocolMessages, apiKey, baseURL)
	}
	ttl := assistantDiscoveryTTL
	if err != nil || len(models) == 0 {
		models, ttl = nil, assistantDiscoveryFailureTTL
	}
	var unavailable codeBuddyEnterpriseCatalogUnavailable
	enterpriseUnavailable := errors.As(err, &unavailable)
	return assistantDiscoveryEntry{models: models, expires: now.Add(ttl), enterpriseUnavailable: enterpriseUnavailable}
}

var (
	assistantCursorModelsCache    sync.Map // sha256(key) -> assistantDiscoveryEntry
	assistantCursorModelsInflight sync.Map
	// assistantCursorModels is a variable so tests can stub cursor-agent.
	assistantCursorModels = cursorAgentModels
)

// cachedCursorModels lists the models the key's Cursor plan offers. The CLI
// takes seconds, so a miss answers with the built-in catalog (nil) while a
// background refresh fills the cache. The second result identifies snapshots
// that should be fetched again after discovery completes.
func cachedCursorModels(apiKey string) ([]assistantDiscoveredModel, bool) {
	sum := sha256.Sum256([]byte("cursor\x00" + apiKey))
	cacheKey := hex.EncodeToString(sum[:])
	var stale []assistantDiscoveredModel
	if cached, ok := assistantCursorModelsCache.Load(cacheKey); ok {
		entry := cached.(assistantDiscoveryEntry)
		if time.Now().Before(entry.expires) {
			return entry.models, false
		}
		stale = entry.models
	}
	if _, running := assistantCursorModelsInflight.LoadOrStore(cacheKey, true); !running {
		discover := assistantCursorModels
		go func() {
			defer assistantCursorModelsInflight.Delete(cacheKey)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			found, err := discover(ctx, apiKey)
			var models []assistantDiscoveredModel
			for _, model := range found {
				if assistantValidEngineModel(model.ID) {
					models = append(models, assistantDiscoveredModel{ID: model.ID, Name: model.Name, Efforts: model.Efforts, DefaultEffort: model.DefaultEffort})
				}
			}
			ttl := assistantDiscoveryTTL
			if err != nil || len(models) == 0 {
				models, ttl = stale, assistantDiscoveryFailureTTL
			}
			assistantCursorModelsCache.Store(cacheKey, assistantDiscoveryEntry{models: models, expires: time.Now().Add(ttl)})
		}()
	}
	return stale, true
}

// saveCursorCatalog stores as many discovered Cursor models as the credential
// catalog accepts. Chat turns and LOOP nodes use the saved effort-to-ID mappings
// across instances and restarts.
func (h *assistantHandlers) saveCursorCatalog(user domain.User) {
	if h == nil || h.repo == nil || user.ID <= 0 || user.AgentCLICredentials[runtime.AgentCLICursor].ModelsCustomized {
		return
	}
	key, _ := assistantEngineCredential(user, runtime.AgentCLICursor)
	if key == "" {
		return
	}
	fresh, _ := cachedCursorModels(key)
	if len(fresh) == 0 {
		return
	}
	if len(fresh) > repo.MaxCLIModels {
		fresh = fresh[:repo.MaxCLIModels]
	}
	models := cliModelsOf(fresh)
	if cursorCatalogEqual(models, assistantCursorCatalog(user)) {
		return
	}
	if _, err := h.repo.UpdateUserCredentials(user.ID, repo.UserCredentialUpdate{
		AgentCLICredentials: map[string]repo.AgentCLICredentialUpdate{runtime.AgentCLICursor: {Models: &models, DiscoveredForKey: key}},
	}); err != nil {
		log.Printf("cursor model catalog save skipped user=%d: %v", user.ID, err)
	}
}

func cursorCatalogEqual(a, b []domain.CLIModel) bool {
	return slices.EqualFunc(a, b, func(x, y domain.CLIModel) bool {
		return x.ID == y.ID && (x.Name == y.Name || x.Name == x.ID && y.Name == "" || y.Name == y.ID && x.Name == "") &&
			x.DefaultEffort == y.DefaultEffort && maps.Equal(x.Efforts, y.Efforts)
	})
}

// discoverAssistantEngineModels reads the OpenAI-style model list behind a
// Base URL: {base}/models for OpenAI-style Base URLs (which already end in
// /v1) and {base}/v1/models for Anthropic ones. Gateways answer both with
// {"data":[{"id":…,"display_name"|"name":…}]}.
func discoverAssistantEngineModels(ctx context.Context, engine string, anthropic bool, apiKey, baseURL string) ([]assistantDiscoveredModel, error) {
	var authMode string
	if engine == assistantEngineClaude {
		apiKey, authMode = domain.SplitClaudeCodeCredential(apiKey)
		if authMode == domain.ClaudeCodeAuthBearer && apiKey == "" {
			return nil, domain.ErrInvalidClaudeCodeBearerCredential
		}
	}
	return discoverAssistantEngineModelsWithClient(ctx, http.DefaultClient, anthropic, authMode, apiKey, baseURL)
}

func discoverAssistantEngineModelsWithClient(ctx context.Context, client *http.Client, anthropic bool, authMode, apiKey, baseURL string) ([]assistantDiscoveredModel, error) {
	if client == nil {
		client = http.DefaultClient
	}
	endpoint := strings.TrimRight(baseURL, "/")
	if anthropic {
		if strings.HasSuffix(endpoint, "/v1") {
			endpoint += "/models"
		} else {
			endpoint += "/v1/models"
		}
	} else {
		endpoint += "/models"
	}
	if !strings.HasPrefix(endpoint, "https://") && !strings.HasPrefix(endpoint, "http://") {
		return nil, fmt.Errorf("Base URL 必须以 http:// 或 https:// 开头")
	}
	schemes := []string{"bearer"}
	switch {
	case authMode == domain.ClaudeCodeAuthAPIKey || authMode == "" && anthropic && strings.TrimRight(baseURL, "/") == assistantAnthropicAPIBase:
		schemes = []string{"x-api-key"}
	case authMode == "" && anthropic:
		schemes = append(schemes, "x-api-key")
	}
	var lastErr error
	for _, scheme := range schemes {
		out, err := discoverAssistantEngineModelPages(ctx, client, endpoint, anthropic, scheme, apiKey)
		if err == nil {
			return out, nil
		}
		var authErr *assistantModelListAuthError
		if errors.As(err, &authErr) {
			// Only a rejected first page falls back to the next credential
			// header. A failure on a later page is a real discovery error.
			lastErr = err
			continue
		}
		return nil, err
	}
	return nil, lastErr
}

type assistantModelListAuthError struct {
	message string
}

func (e *assistantModelListAuthError) Error() string { return e.message }

func assistantModelListPageURL(endpoint string, anthropic bool, cursor string) (string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	if anthropic {
		query.Set("limit", strconv.Itoa(assistantModelPageLimit))
	}
	if cursor != "" {
		query.Set("after_id", cursor)
	}
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

// discoverAssistantEngineModelPages follows the provider's pagination until it
// stops advertising a next page. Anthropic uses limit + after_id and
// has_more/last_id; OpenAI-compatible gateways normally return every model in
// one response, so they are only asked for another page when the response
// explicitly supplies has_more/last_id. Every page is deduplicated by model ID
// in first-seen order, and any failed page aborts discovery instead of
// returning a partial list.
func discoverAssistantEngineModelPages(ctx context.Context, client *http.Client, endpoint string, anthropic bool, scheme, apiKey string) ([]assistantDiscoveredModel, error) {
	var out []assistantDiscoveredModel
	seen := map[string]bool{}
	seenCursors := map[string]bool{}
	cursor := ""
	for page := 1; ; page++ {
		pageURL, err := assistantModelListPageURL(endpoint, anthropic, cursor)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
		if err != nil {
			return nil, err
		}
		if anthropic {
			req.Header.Set("anthropic-version", "2023-06-01")
		}
		if scheme == "bearer" {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		} else {
			req.Header.Set("x-api-key", apiKey)
		}
		resp, err := client.Do(req)
		if err != nil {
			var urlErr *url.Error
			if errors.As(err, &urlErr) {
				err = urlErr.Err
			}
			return nil, fmt.Errorf("无法连接 %s：%w", endpoint, err)
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			resp.Body.Close()
			return nil, fmt.Errorf("%s 返回重定向 HTTP %d，已拒绝跟随跳转", endpoint, resp.StatusCode)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, assistantModelListMaxBytes+1))
		resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if len(body) > assistantModelListMaxBytes {
			return nil, fmt.Errorf("%s 的模型列表页超过 %d 字节", endpoint, assistantModelListMaxBytes)
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			message := fmt.Sprintf("%s 拒绝了 API Key（HTTP %d）", endpoint, resp.StatusCode)
			if page == 1 && len(out) == 0 {
				return nil, &assistantModelListAuthError{message: message}
			}
			return nil, fmt.Errorf("%s 在第 %d 页拒绝了 API Key（HTTP %d）", endpoint, page, resp.StatusCode)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s 返回 HTTP %d", endpoint, resp.StatusCode)
		}
		var payload struct {
			Data []struct {
				ID                        string    `json:"id"`
				Name                      string    `json:"name"`
				DisplayName               string    `json:"display_name"`
				ReasoningEfforts          *[]string `json:"reasoningEfforts"`
				SupportedReasoningEfforts *[]string `json:"supported_reasoning_efforts"`
			} `json:"data"`
			HasMore bool   `json:"has_more"`
			LastID  string `json:"last_id"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, fmt.Errorf("%s 返回的不是模型列表", endpoint)
		}
		for _, item := range payload.Data {
			id := strings.TrimSpace(item.ID)
			if !assistantValidEngineModel(id) || seen[id] {
				continue
			}
			seen[id] = true
			name := strings.TrimSpace(item.DisplayName)
			if name == "" {
				name = strings.TrimSpace(item.Name)
			}
			efforts := item.ReasoningEfforts
			if efforts == nil {
				efforts = item.SupportedReasoningEfforts
			}
			out = append(out, assistantDiscoveredModel{ID: id, Name: truncateRunes(name, 64), DiscoveredReasoningEfforts: efforts})
			if len(out) > assistantDiscoverySafetyMaxModels {
				return nil, fmt.Errorf("%s 返回的模型超过防御上限 %d", endpoint, assistantDiscoverySafetyMaxModels)
			}
		}
		next := strings.TrimSpace(payload.LastID)
		if !payload.HasMore {
			return out, nil
		}
		if next == "" {
			return nil, fmt.Errorf("%s 声明还有更多模型但未返回分页游标", endpoint)
		}
		if seenCursors[next] {
			return nil, fmt.Errorf("%s 返回了重复的分页游标 %q", endpoint, next)
		}
		if page >= assistantDiscoveryMaxPages {
			return nil, fmt.Errorf("%s 的模型分页超过 %d 页", endpoint, assistantDiscoveryMaxPages)
		}
		seenCursors[next] = true
		cursor = next
	}
}

func discoverApprovalReviewAPIModels(ctx context.Context, protocol, apiKey, baseURL string) ([]assistantDiscoveredModel, error) {
	baseURL = strings.TrimSpace(baseURL)
	client := approvalHTTPClientFactory(10 * time.Second)
	switch protocol {
	case runtime.AgentCLIProtocolMessages:
		if baseURL == "" {
			baseURL = assistantAnthropicAPIBase
		}
		return discoverAssistantEngineModelsWithClient(ctx, client, true, "", apiKey, baseURL)
	case runtime.AgentCLIProtocolChat, runtime.AgentCLIProtocolResponses:
		if baseURL == "" {
			baseURL = "https://api.openai.com/v1"
		}
		return discoverAssistantEngineModelsWithClient(ctx, client, false, "", apiKey, baseURL)
	case runtime.AgentCLIProtocolGemini:
		if baseURL == "" {
			baseURL = domain.GeminiAPIBaseURL
		}
		baseURL = strings.TrimSuffix(strings.TrimRight(baseURL, "/"), "/v1beta")
		return discoverGeminiModelsWithClient(ctx, client, apiKey, baseURL)
	default:
		return nil, fmt.Errorf("不支持的接口协议：%s", protocol)
	}
}

// assistantEngineState records which CLI holds a personal conversation's
// native transcript. A turn on another CLI cannot resume it: it starts a new
// CLI session from the full transcript, so switching back never continues a
// transcript that misses the turns in between.
type assistantEngineState struct {
	// Edited history starts a new journal once; errors resume that revision.
	HistoryRevision         int    `json:"historyRevision,omitempty"`
	Engine                  string `json:"engine"`
	SessionID               string `json:"sessionId"`
	Unstarted               bool   `json:"unstarted,omitempty"`
	WorkspaceRepositoryHash string `json:"workspaceRepositoryHash,omitempty"`
}

func readAssistantEngineState(root string) assistantEngineState {
	state := assistantEngineState{Engine: assistantEngineCodeBuddy}
	data, err := os.ReadFile(filepath.Join(root, "engine.json"))
	if err != nil || json.Unmarshal(data, &state) != nil || state.Engine == "" {
		return assistantEngineState{Engine: assistantEngineCodeBuddy}
	}
	return state
}

func writeAssistantEngineState(root string, state assistantEngineState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "engine.json"), data, 0o600)
}

// assistantChatRequestModel keeps an existing conversation's model when
// omitted, or chooses a personal CLI for a new conversation with no selection.
func (h *assistantHandlers) assistantChatRequestModel(req assistantRequest, saved domain.AssistantSession, user domain.User) string {
	req.Model = strings.TrimSpace(req.Model)
	if strings.TrimSpace(req.Executor) != "" {
		if req.Executor == assistantEngineCodeBuddy && !assistantModelHasEnginePrefix(req.Model) {
			return assistantEngineCodeBuddy + ":" + strings.TrimSpace(req.Model)
		}
		return assistantRequestModel(req.Executor, req.Model)
	}
	if assistantModelHasEnginePrefix(req.Model) {
		return req.Model
	}
	if saved.Model != "" || saved.Executor != "" {
		if assistantModelUnspecified(req.Model) {
			return assistantRequestModel(saved.Executor, saved.Model)
		}
		engine, _ := assistantModelEngine(saved.Model)
		return assistantRequestModel(firstNonEmpty(saved.Executor, engine), req.Model)
	}
	if assistantModelUnspecified(req.Model) {
		if preferred := personalDefaultModel(user); preferred != "" {
			return preferred
		}
	}
	if _, shared, available := h.assistantChatUser(user); available {
		if len(shared) == 0 {
			return req.Model
		}
		if strings.TrimSpace(req.Model) == "" || codeBuddyIsDefaultModel(req.Model) {
			// The shared key only accepts its own model list. Leaving the
			// request empty would fall through to the CLI's "default" model,
			// which the shared key cannot use, so preselect the model the
			// catalog advertises as the sponsor default.
			return shared[0]
		}
		if slices.Contains(shared, req.Model) {
			return req.Model
		}
	}
	if assistantModelUnspecified(req.Model) {
		// A key of the caller's own comes first: their CodeBuddy key (above)
		// or another CLI they configured. Only without one does a new
		// conversation start on a CLI whose key the platform shares.
		if model, err := resolveFeatureModel(user, ""); err == nil {
			return model
		}
		return h.assistantSharedDefaultModel(user)
	}
	// With no legacy CodeBuddy credential, a new chat can use a bare ID
	// explicitly saved for one CLI. Ambiguous selections need a prefix.
	var matched string
	for _, engine := range assistantCLIEngines() {
		if key, _ := assistantEngineCredential(user, engine); key == "" {
			continue
		}
		for _, entry := range assistantSavedModels(user, engine) {
			if entry.ID == req.Model {
				if matched != "" {
					return req.Model
				}
				matched = engine
				break
			}
		}
	}
	return assistantRequestModel(matched, req.Model)
}

// assistantSharedDefaultModel is the model a new conversation starts on when
// the caller configured no key of their own: the shared CodeBuddy default
// first, then the default of another CLI the platform shares.
func (h *assistantHandlers) assistantSharedDefaultModel(user domain.User) string {
	if h == nil || h.deps == nil {
		return ""
	}
	shared := assistantSharedEngineModels(h.repo, user)
	for _, engine := range domain.SharedModelProviders {
		models := shared[engine]
		if len(models) == 0 {
			continue
		}
		if engine == domain.SharedModelProviderCodeBuddy {
			return models[0]
		}
		return engine + ":" + models[0]
	}
	return ""
}

// assistantRequestModel maps a legacy executor field onto the model prefix
// the conversation engines use. A model that already names its CLI is kept.
func assistantRequestModel(executor, model string) string {
	model = strings.TrimSpace(model)
	if assistantModelHasEnginePrefix(model) {
		return model
	}
	switch assistantExecutor(executor) {
	case assistantEngineCodex:
		return assistantEngineCodex + ":" + model
	case "claude", assistantEngineClaude:
		return assistantEngineClaude + ":" + model
	default:
		if runtime.IsAgentCLI(executor) {
			return strings.TrimSpace(executor) + ":" + model
		}
	}
	return model
}
