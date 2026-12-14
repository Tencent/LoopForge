package engine

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

type SOPExecutorRequirement = domain.SOPExecutorRequirement

var errSOPExecutorUnconfigured = errors.New("请在个人配置中添加当前执行环境可用的执行器，再重试此节点")

type sopExecutorAccess struct {
	user       domain.User
	runner     domain.Runner
	usesRunner bool
	execution  domain.TelemetryContext
	shared     map[string]bool
	// catalogModel is Engine.PersonalCLIModel: the first model the user's
	// CLI lists when no model was saved for it.
	catalogModel func(domain.User, string) string
}

func (e *Engine) sopExecutorAccess(ec domain.TelemetryContext) sopExecutorAccess {
	access := newSOPExecutorAccess(e.repo, ec)
	access.catalogModel = e.PersonalCLIModel
	return access
}

func newSOPExecutorAccess(s *repo.Store, ec domain.TelemetryContext) sopExecutorAccess {
	user, _ := s.User(ec.ResponsibleUserID)
	runner, _ := s.Runner(ec.ExecutionRunnerID)
	shared := map[string]bool{}
	for kind, key := range s.SharedModelKeys() {
		if (key.SponsorID == 0 || key.SponsorID != user.ID) && !user.HasExecutorCredential(kind) && len(key.Models) > 0 {
			shared[kind] = true
		}
	}
	return sopExecutorAccess{
		user: user, runner: runner, usesRunner: ec.ExecutionRunnerID != "", execution: ec,
		shared: shared,
	}
}

// ExecutorCredentialSources reports which CLIs have a credential for a SOP run that
// userID starts in projectID (empty for a personal SOP). It resolves the
// machine the same way a new SOP run does: the user's project default first,
// then the personal default when the project may use it. Pickers use it before
// the run's machine is known, so the run-time check still verifies that the
// machine provides the CLI.
func ExecutorCredentialSources(s *repo.Store, userID int64, projectID string) func(kind string) string {
	runnerID := s.ResolveRunnerDefaults(userID, projectID).Runner.ID
	return newSOPExecutorAccess(s, domain.TelemetryContext{ResponsibleUserID: userID, ProjectID: projectID, ExecutionRunnerID: runnerID}).credentialSource
}

// RunnerExecutorAccess reports which CLIs a run bound to runnerID can use: the
// machine must enable the CLI and the user needs a credential for it there.
func RunnerExecutorAccess(s *repo.Store, userID int64, projectID, runnerID string) func(kind string) bool {
	return newSOPExecutorAccess(s, domain.TelemetryContext{ResponsibleUserID: userID, ProjectID: projectID, ExecutionRunnerID: runnerID}).configured
}

// ExecutorCredentialSources also follows the cloud runner pool: a user without a
// default machine runs on a pool runner, like selectSOPExecutionTarget picks.
// The pick is random, so a CLI counts when any online pool runner logs it in;
// the run-time check still verifies the machine it lands on.
func (e *Engine) ExecutorCredentialSources(userID int64, projectID string) func(kind string) string {
	ec := domain.TelemetryContext{ResponsibleUserID: userID, ProjectID: projectID}
	ec.ExecutionRunnerID = e.repo.ResolveRunnerDefaults(userID, projectID).Runner.ID
	access := newSOPExecutorAccess(e.repo, ec)
	if ec.ExecutionRunnerID != "" {
		return access.credentialSource
	}
	e.mu.Lock()
	pool := e.cloudPool
	e.mu.Unlock()
	if !pool.serves(projectID) {
		return access.credentialSource
	}
	runners := e.eligiblePoolRunners(pool.Label)
	return func(kind string) string {
		for _, runner := range runners {
			onRunner := access
			onRunner.runner, onRunner.usesRunner = runner, true
			onRunner.execution.ExecutionRunnerID = runner.ID
			onRunner.execution.ExecutionPool = domain.ExecutionModeCloud
			if runner.SupportsProvider(kind) && onRunner.runnerLogin(kind) {
				return "runner_login"
			}
		}
		return access.credentialSource(kind)
	}
}

// ExecutorCredentials reports which CLIs are available on the selected machine.
func ExecutorCredentials(s *repo.Store, userID int64, projectID string) func(string) bool {
	source := ExecutorCredentialSources(s, userID, projectID)
	return func(kind string) bool { return source(kind) != "" }
}

func (e *Engine) ExecutorCredentials(userID int64, projectID string) func(string) bool {
	source := e.ExecutorCredentialSources(userID, projectID)
	return func(kind string) bool { return source(kind) != "" }
}

func sopRunnerAuthMode(ec domain.TelemetryContext, runner domain.Runner, provider string) string {
	if ec.ExecutionPool == domain.ExecutionPoolProjectAuto && runner.OwnerUserID == 0 {
		return domain.RuntimeAuthPersonal
	}
	// A conversation allocated to a platform runner keeps using the
	// responsible user's credentials when it hands off to a LOOP.
	if ec.ExecutionPinned && ec.WorkspaceRunID != "" && runner.OwnerUserID == 0 && ec.ResponsibleUserID > 0 {
		return domain.RuntimeAuthPersonal
	}
	return runner.RuntimeAuthModeForUser(provider, ec.ResponsibleUserID)
}

func (a sopExecutorAccess) runnerLogin(kind string) bool {
	return a.usesRunner && domain.SupportsRunnerLogin(kind) && sopRunnerAuthMode(a.execution, a.runner, kind) == domain.RuntimeAuthLocal
}

func (a sopExecutorAccess) configured(kind string) bool {
	if a.usesRunner {
		if !a.runner.SupportsProvider(kind) {
			return false
		}
		if kind == "codebuddy" && strings.TrimSpace(a.user.CodeBuddyBaseURL) != "" && !a.runner.SupportsCodeBuddyBaseURL() {
			return false
		}
	}
	return a.hasCredential(kind)
}

// hasCredential accepts a personal key, the platform's shared key for that
// CLI, or account login on the run's machine.
func (a sopExecutorAccess) hasCredential(kind string) bool {
	return a.credentialSource(kind) != ""
}

func (a sopExecutorAccess) credentialSource(kind string) string {
	if a.runner.SupportsProvider(kind) && a.runnerLogin(kind) {
		return "runner_login"
	}
	if a.user.HasExecutorCredential(kind) {
		return "personal"
	}
	if a.shared[kind] {
		return "platform_shared"
	}
	return ""
}

func (a sopExecutorAccess) defaults() domain.AssistantDefaults {
	preferred := a.user.AssistantDefaults
	if ex, ok := repo.BuiltInExecutorForKind(preferred.Executor); ok && a.user.HasExecutorCredential(ex.Kind) && a.configured(ex.Kind) {
		return a.defaultsFor(ex, preferred.Model, preferred.Effort)
	}
	executors := repo.BuiltInExecutors()
	for _, ex := range executors {
		if a.user.HasExecutorCredential(ex.Kind) && a.configured(ex.Kind) {
			return a.defaultsFor(ex, "", "")
		}
	}
	for _, ex := range executors {
		if a.runnerLogin(ex.Kind) && a.configured(ex.Kind) {
			return a.defaultsFor(ex, "", "")
		}
	}
	for _, kind := range domain.SharedModelProviders {
		if ex, ok := repo.BuiltInExecutorForKind(kind); ok && a.shared[kind] && a.configured(kind) {
			return a.defaultsFor(ex, "", "")
		}
	}
	return domain.AssistantDefaults{}
}

func (a sopExecutorAccess) defaultsFor(ex domain.ExecutorDefinition, model, effort string) domain.AssistantDefaults {
	if (ex.Kind == "codex" || ex.Kind == "claude-code") && a.runnerLogin(ex.Kind) {
		return a.runnerLoginDefaults(ex)
	}
	model = strings.TrimSpace(model)
	if model == "" && a.user.HasExecutorCredential(ex.Kind) {
		model = a.firstSavedModel(ex.Kind)
	}
	return domain.AssistantDefaults{Executor: ex.ID, Model: model, Effort: effort}
}

// withModel fills the model of an inherited CLI that cannot run without one
// with the first model the user's CLI lists, the one the pickers show as its
// default. Runs created directly and deferred resolution use it; preflight
// checks only need the executor.
func (a sopExecutorAccess) withModel(defaults domain.AssistantDefaults) domain.AssistantDefaults {
	if defaults.Executor == "" || defaults.Model != "" || a.catalogModel == nil {
		return defaults
	}
	if ex, ok := repo.BuiltInExecutor(defaults.Executor); ok && a.requiresModel(ex.Kind) {
		defaults.Model = strings.TrimSpace(a.catalogModel(a.user, ex.Kind))
	}
	return defaults
}

// requiresModel reports whether the responsible user's API key run of kind
// cannot start without a model.
func (a sopExecutorAccess) requiresModel(kind string) bool {
	return a.user.HasExecutorCredential(kind) && !a.runnerLogin(kind) &&
		runtime.AgentCLIRequiresModel(kind, a.user.AgentCLICredentials[kind].BaseURL)
}

// modelFor is the model an inherited role runs with on ex: the user's
// default model for that executor, else the first model their CLI lists.
func (a sopExecutorAccess) modelFor(ex domain.ExecutorDefinition) string {
	preferred := a.user.AssistantDefaults
	model := ""
	if current, ok := repo.BuiltInExecutorForKind(preferred.Executor); ok && current.ID == ex.ID {
		model = preferred.Model
	}
	return a.withModel(a.defaultsFor(ex, model, "")).Model
}

func (a sopExecutorAccess) runnerLoginDefaults(ex domain.ExecutorDefinition) domain.AssistantDefaults {
	defaults := domain.AssistantDefaults{Executor: ex.ID}
	for _, model := range a.runner.LoginModels[ex.Kind] {
		if model.ID == "" || model.ID == "default" || model.ID == ex.Kind+":default" || strings.HasPrefix(model.ID, "-") {
			continue
		}
		defaults.Model = model.ID
		levels := model.ReasoningEfforts
		if levels == nil {
			levels = model.DiscoveredReasoningEfforts
		}
		if levels != nil {
			for _, level := range *levels {
				if slices.Contains(domain.ExecutorEffortLevels[ex.Kind], level) {
					defaults.Effort = level
					break
				}
			}
		}
		break
	}
	return defaults
}

func (a sopExecutorAccess) firstSavedModel(kind string) string {
	var models []domain.CLIModel
	switch kind {
	case "codebuddy":
		models = a.user.CodeBuddyModels
	case "codex":
		models = a.user.CodexModels
	case "claude-code":
		models = a.user.ClaudeCodeModels
	default:
		models = a.user.AgentCLICredentials[kind].Models
	}
	if len(models) != 0 {
		return models[0].ID
	}
	return ""
}

func templateSOPRoleIDs(st *repo.Store, wf domain.WorkflowDefinition) map[string]bool {
	// A copied template role can be reused by another workflow in its own project.
	ids := make(map[string]bool)
	for _, tpl := range st.GenericTemplates() {
		for _, role := range tpl.Agents {
			ids[role.ID] = true
			if !wf.Generic && wf.ProjectID != "" {
				ids[role.ID+"-"+wf.ProjectID] = true
			}
		}
	}
	return ids
}

// Only roles without a pinned model or effort can inherit an executor.
// The caller decides which legacy CodeBuddy roles are eligible.
func followsSOPExecutorDefault(node domain.WorkflowNode, role domain.AgentDefinition) bool {
	return node.Type == "agent" && node.ExecutorID == "" &&
		(role.ExecutorID == "" || role.ExecutorID == "codebuddy") &&
		strings.TrimSpace(role.Model) == "" && strings.TrimSpace(role.Effort) == ""
}

func usesSOPExecutorDefault(roleIDs map[string]bool, wf domain.WorkflowDefinition, node domain.WorkflowNode, role domain.AgentDefinition) bool {
	legacyTemplate := roleIDs[role.ID] && role.ProjectID == wf.ProjectID
	baselineResolver := wf.ID == BaselineAlignWorkflowID && role.ID == BaselineAlignAgentID
	return (role.ExecutorID == "" || legacyTemplate || baselineResolver) && followsSOPExecutorDefault(node, role)
}

func (e *Engine) planSOPExecutors(wf domain.WorkflowDefinition, ec domain.TelemetryContext, preflight bool) (map[string]domain.AssistantDefaults, []SOPExecutorRequirement, error) {
	return e.planSOPExecutorSteps(wf, ec, preflight, nil)
}

func (e *Engine) planSOPExecutorSteps(wf domain.WorkflowDefinition, ec domain.TelemetryContext, preflight bool, steps []SOPPreflightStep, languages ...locale.Language) (map[string]domain.AssistantDefaults, []SOPExecutorRequirement, error) {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	roleIDs := templateSOPRoleIDs(e.repo, wf)
	access := e.sopExecutorAccess(ec)
	defaults := access.defaults()
	if !preflight {
		// Only a run being created freezes a catalog model: preflight checks
		// and auto-assign candidates must not wait on the user's gateway.
		// Runs that start without one resolve it before their first role.
		defaults = access.withModel(defaults)
	}
	preferred := access.user.AssistantDefaults
	selected := make(map[string]domain.AssistantDefaults)
	requirements := make([]SOPExecutorRequirement, 0)
	seen := make(map[string]bool)
	for index, node := range wf.ExecutionRoles() {
		if node.Type != "agent" {
			continue
		}
		role, ok := workflowAgent(e.repo, wf, node.AgentID)
		if !ok {
			if !preflight {
				continue
			}
			return nil, nil, fmt.Errorf("agent %q not found", node.AgentID)
		}
		var ex domain.ExecutorDefinition
		// A role pinned to the same executor can use the responsible user's
		// selected model without changing its executor.
		matchesPreferredExecutor := role.ExecutorID == defaults.Executor && role.ExecutorID == preferred.Executor &&
			strings.TrimSpace(preferred.Model) != ""
		if usesSOPExecutorDefault(roleIDs, wf, node, role) ||
			(matchesPreferredExecutor && followsSOPExecutorDefault(node, role)) {
			selected[node.ID] = defaults
			if defaults.Executor != "" {
				ex, _ = repo.BuiltInExecutor(defaults.Executor)
			}
		} else if preflight {
			var err error
			ex, err = resolveNodeExecutor(e.repo, node, role)
			if err != nil {
				return nil, nil, err
			}
		}
		if preflight {
			requirement := SOPExecutorRequirement{
				Kind: ex.Kind, Name: ex.Name, Configured: ex.Kind == "mock" || (ex.Kind != "" && access.configured(ex.Kind)),
			}
			if index < len(steps) && wf.Squad == nil {
				if requirement.Configured {
					requirement.CredentialSource = access.credentialSource(ex.Kind)
				}
				roleName := role.Name
				if lang == locale.English && (wf.Generic || wf.ID == BaselineAlignWorkflowID || roleIDs[role.ID]) {
					roleName = role.LocalizedTemplateRole(lang).Name
				}
				steps[index].Role, steps[index].Executor = roleName, &requirement
			}
			if !seen[ex.Kind] {
				seen[ex.Kind] = true
				requirements = append(requirements, requirement)
			}
		}
	}
	return selected, requirements, nil
}

// SOPExecutorRequirements checks the same executor configuration a manual
// start uses. It only reports provider names and configuration status.
func (e *Engine) SOPExecutorRequirements(wf domain.WorkflowDefinition, userID int64, projectID string) ([]SOPExecutorRequirement, error) {
	wf, err := configureBaselineAlignCLI(wf)
	if err != nil {
		return nil, err
	}
	wf, err = domain.AttachPreviewBuild(wf)
	if err != nil {
		return nil, err
	}
	ec := domain.TelemetryContext{ResponsibleUserID: userID, ProjectID: projectID}
	if e.selectSOPExecutionTarget(&ec, true) {
		var best []SOPExecutorRequirement
		var fewestMissing int
		for _, candidate := range e.autoAssignCandidates(ec, false) {
			_, requirements, err := e.planSOPExecutors(wf, candidate.bind(ec), true)
			if err != nil {
				return nil, err
			}
			missing := 0
			for _, req := range requirements {
				if !req.Configured {
					missing++
				}
			}
			if missing == 0 {
				return requirements, nil
			}
			if best == nil || missing < fewestMissing {
				best, fewestMissing = requirements, missing
			}
		}
		if best != nil {
			return best, nil
		}
	}
	_, requirements, err := e.planSOPExecutors(wf, ec, true)
	return requirements, err
}

func workflowNodeExecutor(st *repo.Store, wf domain.WorkflowDefinition, node domain.WorkflowNode, role domain.AgentDefinition) (domain.ExecutorDefinition, error) {
	if choice, ok := wf.ExecutorDefaults[wf.ExecutorDefaultKey(node)]; ok {
		if followsSOPExecutorDefault(node, role) {
			if choice.Executor == "" && choice.Model == "" {
				return domain.ExecutorDefinition{}, errSOPExecutorUnconfigured
			}
			if choice.Executor != "" {
				role.ExecutorID = choice.Executor
			}
		}
		if choice.Executor == "" || (node.ExecutorID == "" && choice.Executor == role.ExecutorID) {
			if role.Model == "" {
				role.Model = choice.Model
			}
			if role.Effort == "" {
				role.Effort = choice.Effort
			}
		}
	}
	return resolveNodeExecutor(st, node, role)
}

// Runs can be queued before their responsible user has configured an executor.
// Resolve the deferred default on the bound machine before the first role runs.
func (e *Engine) resolveDeferredSOPExecutor(run domain.Run, node domain.WorkflowNode) (domain.Run, error) {
	defaults, pending := run.WorkflowSnapshot.ExecutorDefaults[run.WorkflowSnapshot.ExecutorDefaultKey(node)]
	if !pending || defaults.Model != "" {
		return run, nil
	}
	role, found := workflowAgent(e.repo, run.WorkflowSnapshot, node.AgentID)
	if !found || strings.TrimSpace(role.Model) != "" {
		return run, nil
	}
	if defaults.Executor != "" {
		access := e.sopExecutorAccess(run.ExecutionContext)
		resolved := defaults
		ex, builtin := repo.BuiltInExecutor(defaults.Executor)
		if !builtin {
			ex, _ = e.repo.Executor(defaults.Executor)
		}
		if ex.Kind == "" {
			return run, nil
		}
		if access.requiresModel(ex.Kind) && access.firstSavedModel(ex.Kind) == "" {
			// The catalog is resolved once for all equivalent inherited roles.
			return e.resolveDeferredSOPModel(run, defaults.Executor)
		}
		resolved.Model = e.defaultExecutorModel(run.ExecutionContext, ex.Kind)
		if resolved.Model == "" {
			return run, nil
		}
		key := run.WorkflowSnapshot.ExecutorDefaultKey(node)
		err := e.updateRunErr(run.ID, func(current *domain.Run) {
			if current.WorkflowSnapshot.ExecutorDefaults[key] == defaults {
				current.WorkflowSnapshot.ExecutorDefaults[key] = resolved
			}
			run = *current
		})
		return run, err
	}
	if !followsSOPExecutorDefault(node, role) {
		return run, nil
	}
	access := e.sopExecutorAccess(run.ExecutionContext)
	selected := access.withModel(access.defaults())
	if selected.Executor == "" {
		return run, errSOPExecutorUnconfigured
	}
	err := e.updateRunErr(run.ID, func(current *domain.Run) {
		for id, choice := range current.WorkflowSnapshot.ExecutorDefaults {
			if choice.Executor == "" && choice.Model == "" {
				current.WorkflowSnapshot.ExecutorDefaults[id] = selected
			}
		}
		run = *current
	})
	return run, err
}

// Resolve the model for the chosen executor, never switch providers to fill a blank.
func (e *Engine) defaultExecutorModel(ec domain.TelemetryContext, kind string) string {
	if kind == "" {
		return ""
	}
	a := e.sopExecutorAccess(ec)
	if !a.configured(kind) {
		return ""
	}
	if ex, ok := repo.BuiltInExecutorForKind(kind); ok {
		if v := strings.TrimSpace(a.modelFor(ex)); v != "" && v != "default" {
			return v
		}
	}
	if model := strings.TrimSpace(a.firstSavedModel(kind)); model != "default" {
		return model
	}
	return ""
}

// resolveDeferredSOPModel fills the model of an inherited executor that was
// chosen without one, such as a CLI whose gateway listed no model when the
// run started. A model the user saves afterwards lets a retry proceed; the
// executor itself stays the one the run started with.
func (e *Engine) resolveDeferredSOPModel(run domain.Run, executorID string) (domain.Run, error) {
	ex, ok := repo.BuiltInExecutor(executorID)
	if !ok {
		return run, nil
	}
	access := e.sopExecutorAccess(run.ExecutionContext)
	if !access.requiresModel(ex.Kind) {
		return run, nil
	}
	model := access.modelFor(ex)
	if model == "" {
		label := runtime.AgentCLILabel(ex.Kind)
		return run, fmt.Errorf("%s 需要指定模型：请在个人配置的「AI 默认设置」为 %s 选择默认模型，或在 %s 执行器里添加模型，再重试此节点", label, label, label)
	}
	err := e.updateRunErr(run.ID, func(current *domain.Run) {
		for id, choice := range current.WorkflowSnapshot.ExecutorDefaults {
			if choice.Executor == executorID && choice.Model == "" {
				choice.Model = model
				current.WorkflowSnapshot.ExecutorDefaults[id] = choice
			}
		}
		run = *current
	})
	return run, err
}
