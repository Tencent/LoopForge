package engine

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
)

type SOPExecutorRequirement struct {
	Kind             string `json:"kind,omitempty"`
	Name             string `json:"name"`
	Configured       bool   `json:"configured"`
	CredentialSource string `json:"credentialSource,omitempty"`
}

var errSOPExecutorUnconfigured = errors.New("请在个人配置中添加当前执行环境可用的执行器，再重试此节点")

type sopExecutorAccess struct {
	user            domain.User
	runner          domain.Runner
	usesRunner      bool
	execution       domain.TelemetryContext
	sharedCodeBuddy bool
}

func (e *Engine) sopExecutorAccess(ec domain.TelemetryContext) sopExecutorAccess {
	return newSOPExecutorAccess(e.repo, ec)
}

func newSOPExecutorAccess(s *repo.Store, ec domain.TelemetryContext) sopExecutorAccess {
	user, _ := s.User(ec.ResponsibleUserID)
	runner, _ := s.Runner(ec.ExecutionRunnerID)
	return sopExecutorAccess{
		user: user, runner: runner, usesRunner: ec.ExecutionRunnerID != "", execution: ec,
		sharedCodeBuddy: resolveCodeBuddyCredential(s, user.ID).Sponsored,
	}
}

// ExecutorCredentials reports which CLIs have a credential for a SOP run that
// userID starts in projectID (empty for a personal SOP). It resolves the
// machine the same way a new SOP run does: the user's project default first,
// then the personal default when the project may use it. Pickers use it before
// the run's machine is known, so the run-time check still verifies that the
// machine provides the CLI.
func ExecutorCredentials(s *repo.Store, userID int64, projectID string) func(kind string) bool {
	runnerID := s.ResolveRunnerDefaults(userID, projectID).Runner.ID
	return newSOPExecutorAccess(s, domain.TelemetryContext{ResponsibleUserID: userID, ProjectID: projectID, ExecutionRunnerID: runnerID}).hasCredential
}

// RunnerExecutorAccess reports which CLIs a run bound to runnerID can use: the
// machine must enable the CLI and the user needs a credential for it there.
func RunnerExecutorAccess(s *repo.Store, userID int64, projectID, runnerID string) func(kind string) bool {
	return newSOPExecutorAccess(s, domain.TelemetryContext{ResponsibleUserID: userID, ProjectID: projectID, ExecutionRunnerID: runnerID}).configured
}

// ExecutorCredentials also follows the cloud runner pool: a user without a
// default machine runs on a pool runner, like selectSOPExecutionTarget picks.
// The pick is random, so a CLI counts when any online pool runner logs it in;
// the run-time check still verifies the machine it lands on.
func (e *Engine) ExecutorCredentials(userID int64, projectID string) func(kind string) bool {
	ec := domain.TelemetryContext{ResponsibleUserID: userID, ProjectID: projectID}
	ec.ExecutionRunnerID = e.repo.ResolveRunnerDefaults(userID, projectID).Runner.ID
	access := newSOPExecutorAccess(e.repo, ec)
	if ec.ExecutionRunnerID != "" {
		return access.hasCredential
	}
	e.mu.Lock()
	pool := e.cloudPool
	e.mu.Unlock()
	if !pool.serves(projectID) {
		return access.hasCredential
	}
	candidates := []sopExecutorAccess{access}
	for _, runner := range e.eligiblePoolRunners(pool.Label) {
		onRunner := access
		onRunner.runner, onRunner.usesRunner = runner, true
		onRunner.execution.ExecutionRunnerID = runner.ID
		onRunner.execution.ExecutionPool = domain.ExecutionModeCloud
		candidates = append(candidates, onRunner)
	}
	return func(kind string) bool {
		for _, candidate := range candidates {
			if candidate.hasCredential(kind) {
				return true
			}
		}
		return false
	}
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

// hasCredential accepts a personal key, the platform's shared CodeBuddy Key,
// or account login on the run's machine.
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
	if kind == "codebuddy" && a.sharedCodeBuddy {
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
	if a.configured("codebuddy") {
		return domain.AssistantDefaults{Executor: "codebuddy"}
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
	source := wf.ID
	if !wf.Generic {
		source = ""
		for _, tag := range wf.Tags {
			if id, found := strings.CutPrefix(tag, "generic-source:"); found {
				source = id
				break
			}
		}
	}
	template, ok := st.GenericTemplateByWorkflow(source)
	if !ok {
		return nil
	}
	ids := make(map[string]bool, len(template.Agents))
	for _, role := range template.Agents {
		ids[role.ID] = true
		if !wf.Generic {
			ids[role.ID+"-"+wf.ProjectID] = true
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
	preferred := access.user.AssistantDefaults
	selected := make(map[string]domain.AssistantDefaults)
	requirements := make([]SOPExecutorRequirement, 0)
	seen := make(map[string]bool)
	for index, node := range wf.Nodes {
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
				Kind: ex.Kind, Name: ex.Name, Configured: ex.Kind != "" && access.configured(ex.Kind),
			}
			if steps != nil {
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
	if defaults, ok := wf.ExecutorDefaults[node.ID]; ok {
		// An explicit executor on the role or the node always wins: a stale
		// plan entry for another executor never moves it.
		mayPin := node.ExecutorID == "" && (role.ExecutorID == "" || role.ExecutorID == "codebuddy")
		switch {
		case defaults.Executor != "" && mayPin && (followsSOPExecutorDefault(node, role) || isTemplateSOPRole(st, wf, role)):
			// The plan pinned this role to another executor.
			if strings.TrimSpace(defaults.Model) != "" {
				role.Model = defaults.Model
			}
			if strings.TrimSpace(defaults.Effort) != "" {
				role.Effort = defaults.Effort
			}
			role.ExecutorID = defaults.Executor
			node.ExecutorID = ""
		case defaults.Executor == "" && followsSOPExecutorDefault(node, role):
			// The default was not configured when the run was queued.
			return domain.ExecutorDefinition{}, errSOPExecutorUnconfigured
		case defaults.Executor == "":
			// Model/effort-only entry: keep the role's executor, honour the plan.
			if strings.TrimSpace(defaults.Model) != "" {
				role.Model = defaults.Model
			}
			if strings.TrimSpace(defaults.Effort) != "" {
				role.Effort = defaults.Effort
			}
		}
		// A stale plan entry without an executor leaves the node on the
		// executor resolved from its role and node.
	}
	return resolveNodeExecutor(st, node, role)
}

// defaultExecutorModel is the model a role runs on when the responsible user's
// default executor is pinned without a model: the same first saved model a
// manual start uses (sopExecutorAccess.defaults). Some agent CLIs (OpenCode,
// ZCode) refuse to start without a model, so a node left on the bare executor
// would fail where the same user's conversation would not.
func (e *Engine) defaultExecutorModel(ec domain.TelemetryContext, kind string) string {
	if strings.TrimSpace(kind) == "" {
		return ""
	}
	access := newSOPExecutorAccess(e.repo, ec)
	if !access.user.HasExecutorCredential(kind) && !access.runnerLogin(kind) {
		return ""
	}
	model := access.firstSavedModel(kind)
	if strings.TrimSpace(model) == "default" {
		return ""
	}
	return model
}

// isTemplateSOPRole reports a generic-template role or its copy in the
// workflow's project: the only roles a plan may pin to another executor.
func isTemplateSOPRole(st *repo.Store, wf domain.WorkflowDefinition, role domain.AgentDefinition) bool {
	return templateSOPRoleIDs(st, wf)[role.ID] && role.ProjectID == wf.ProjectID
}

// resolvePlannedRoleModel fills the model of a role that the plan pinned to an
// executor other than the current default and that has no explicit model of
// its own. The role keeps that executor, so a retry after the user saves a
// model for it runs instead of reporting the old "needs a model" error.
func (e *Engine) resolvePlannedRoleModel(run domain.Run, node domain.WorkflowNode, role domain.AgentDefinition, choice domain.AssistantDefaults) (domain.Run, error) {
	if strings.TrimSpace(choice.Model) != "" || strings.TrimSpace(role.Model) != "" {
		return run, nil
	}
	model := e.executorModel(run.ExecutionContext, choice.Executor)
	if model == "" || model == choice.Model {
		return run, nil
	}
	choice.Model = model
	err := e.updateRunErr(run.ID, func(current *domain.Run) {
		current.WorkflowSnapshot.ExecutorDefaults[node.ID] = choice
		run = *current
	})
	return run, err
}

// executorModel is the model an executor starts with for the responsible
// user: the one a manual start would use. Executor IDs that are not built in
// are resolved through their legacy provider kind first.
func (e *Engine) executorModel(ec domain.TelemetryContext, executorID string) string {
	kind := ""
	if ex, ok := repo.BuiltInExecutor(executorID); ok {
		kind = ex.Kind
	} else if ex, ok := e.repo.Executor(executorID); ok {
		kind = ex.Kind
	}
	return e.defaultExecutorModel(ec, kind)
}

// Runs can be queued before their responsible user has configured an executor.
// Resolve the deferred default on the bound machine before the first role runs.
func (e *Engine) resolveDeferredSOPExecutor(run domain.Run, node domain.WorkflowNode) (domain.Run, error) {
	// A role that only named the executor (or that the plan left open) still
	// needs the model that executor would start with now: OpenCode and ZCode
	// refuse to start without one. Any other role is left untouched, and a role
	// with an explicit model is never overridden.
	defaults, pending := run.WorkflowSnapshot.ExecutorDefaults[node.ID]
	if !pending {
		return run, nil
	}
	role, found := workflowAgent(e.repo, run.WorkflowSnapshot, node.AgentID)
	if !found {
		return run, nil
	}
	// A pinned model is never overridden.
	if strings.TrimSpace(defaults.Model) != "" {
		return run, nil
	}
	access := e.sopExecutorAccess(run.ExecutionContext)
	switch {
	case defaults.Executor != "" && defaults.Executor != access.defaults().Executor:
		// The plan pinned another executor than the current default, as
		// configured when the run was queued. Whoever runs it now, the node
		// keeps that executor and gets the model it starts with.
		return e.resolvePlannedRoleModel(run, node, role, defaults)
	case !followsSOPExecutorDefault(node, role):
		// The role keeps its own executor; a stale plan entry without an
		// executor changes nothing.
		return run, nil
	case defaults.Executor != "":
		// The plan names the current default without a model. OpenCode and
		// ZCode refuse to start like that, so the node gets the model a
		// manual start on the same executor picks; a model the plan already
		// carries stays in fillModel below.
		break
	}
	selected := access.defaults()
	if selected.Executor == "" {
		return run, errSOPExecutorUnconfigured
	}
	// A role that only named the default executor (or that the plan left open)
	// also gets the model that executor would start with now: OpenCode and
	// ZCode refuse to start without one. A plan that already names the
	// executor keeps every model it carries for the other nodes.
	changed := false
	fillModel := func(choice domain.AssistantDefaults) domain.AssistantDefaults {
		if choice.Executor == "" {
			choice = selected
		} else if defaults.Executor != "" && choice.Executor != selected.Executor {
			return choice
		}
		filled := choice
		if ex, ok := repo.BuiltInExecutor(choice.Executor); ok && strings.TrimSpace(choice.Model) == "" {
			filled.Model = e.defaultExecutorModel(run.ExecutionContext, ex.Kind)
		}
		if filled != choice {
			changed = true
		}
		return filled
	}
	err := e.updateRunErr(run.ID, func(current *domain.Run) {
		for id, choice := range current.WorkflowSnapshot.ExecutorDefaults {
			current.WorkflowSnapshot.ExecutorDefaults[id] = fillModel(choice)
		}
		run = *current
	})
	// An unchanged plan has nothing to fill: there is no new state to read
	// back, and the returned run is the stored one.
	if !changed {
		return run, nil
	}
	return run, err
}
