package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ExecutorEffortLevels lists the reasoning-effort values each built-in CLI
// can apply. An empty level uses the CLI default.
var ExecutorEffortLevels = map[string][]string{
	"claude-code": {"low", "medium", "high", "xhigh", "max", "ultracode"},
	"codebuddy":   {"low", "medium", "high", "xhigh", "max", "ultracode"},
	"codex":       {"low", "medium", "high", "xhigh", "max", "ultra"},
	"opencode":    {"low", "medium", "high"},
	"cursor":      {"none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra"},
	"agy":         {"low", "medium", "high", "xhigh", "max"},
	"kimi":        {"none", "thinking", "low", "high", "max"},
	"pi":          {"minimal", "low", "medium", "high", "xhigh", "max"},
	"dsh":         {"none", "low", "high", "max"},
	"zcode":       {"low", "high", "max"},
}

// AgentCLIExecutorKinds are the agent CLIs beyond CodeBuddy / Codex / Claude
// Code. Their model and MCP configuration lives in a private HOME, so they
// only run with the responsible user's personal credentials.
var AgentCLIExecutorKinds = []string{"opencode", "cursor", "agy", "kimi", "pi", "dsh", "zcode"}

func IsAgentCLIKind(kind string) bool {
	kind = strings.TrimSpace(kind)
	return slices.ContainsFunc(AgentCLIExecutorKinds, func(k string) bool {
		return strings.EqualFold(k, kind)
	})
}

// Shared model credential engines: the CLIs whose API Key a platform
// administrator may share with members who configured none of their own
// (平台管理 → 共享模型 Key). The agent CLIs above are excluded because their
// model configuration lives in a private HOME that only personal credentials
// fill. The order is the switch order on that page.
const (
	SharedModelProviderCodeBuddy = "codebuddy"
	SharedModelProviderCodex     = "codex"
	SharedModelProviderClaude    = "claude-code"
)

var SharedModelProviders = []string{SharedModelProviderCodeBuddy, SharedModelProviderCodex, SharedModelProviderClaude}

// NormalizeSharedModelProvider accepts the shared-credential engine names,
// including the "claude" alias older personal settings used, and returns the
// canonical one.
func NormalizeSharedModelProvider(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", SharedModelProviderCodeBuddy:
		return SharedModelProviderCodeBuddy, true
	case SharedModelProviderCodex:
		return SharedModelProviderCodex, true
	case "claude", SharedModelProviderClaude:
		return SharedModelProviderClaude, true
	}
	return "", false
}

// ValidateAgentEffort checks a role's reasoning-effort choice against the
// levels published for the resolved executor kind.
func ValidateAgentEffort(effort, executorKind string) error {
	effort = strings.TrimSpace(effort)
	if effort == "" {
		return nil
	}
	levels, ok := ExecutorEffortLevels[strings.TrimSpace(executorKind)]
	if !ok {
		return errors.New("当前 CLI 不支持设置思考强度")
	}
	if slices.Contains(levels, effort) {
		return nil
	}
	return errors.New("思考强度取值不被当前 CLI 支持")
}

// BaselineAlignAgentID is the platform-shared role that only merges the
// default branch into the integrate baseline. Project issue-fix agents must
// not be reused for this job.
const BaselineAlignAgentID = "baseline-align-resolver"

const BaselineAlignWorkflowID = "scheduled-baseline-align"

// PlatformMCPServerID is the reserved id of AgentFlow's own platform MCP
// server (Streamable HTTP at /mcp). It is a synthetic binding resolved by the
// engine at run time, never a row in the mcp_servers table.
const PlatformMCPServerID = "agentflow-platform"

type AgentDefinition struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     int    `json:"version"`
	ProjectID   string `json:"projectId,omitempty"`
	Shared      bool   `json:"shared,omitempty"`
	Description string `json:"description"`
	// Prompt is the role's single free-form brief: identity, task, order and
	// limits. The engine wraps it with the role name plus deliverable, gate and
	// retry sections derived from the artifact contract, verification gates and
	// node retry policy. Mock executors also read [[mock:...]] directives here.
	Prompt     string   `json:"prompt,omitempty"`
	Rules      []string `json:"rules"`
	Skills     []string `json:"skills"`
	MCPServers []string `json:"mcpServers"`
	// PlatformMCP binds the reserved agentflow-platform MCP to this role as an
	// independent toggle (not an mcpServers entry). When enabled, every run
	// invocation of this role receives the platform's public operations
	// (issues, tasks, runs, projects, ...) as MCP tools.
	PlatformMCP bool `json:"platformMcp,omitempty"`
	// KnowledgeBase binds the reserved read-only agentflow-knowledge MCP and
	// the built-in knowledge usage rule. Upstream credentials stay on the
	// platform; the role only receives a short-lived project-scoped token.
	KnowledgeBase bool        `json:"knowledgeBase,omitempty"`
	Hooks         []AgentHook `json:"hooks,omitempty"`
	// ExecutionRunnerID is the project-shared machine LOOP steps using this
	// role run on, unless the step or the requirement picks another one.
	ExecutionRunnerID string                   `json:"executionRunnerId,omitempty"`
	ExecutorID        string                   `json:"executorId,omitempty"`
	Model             string                   `json:"model,omitempty"`
	Effort            string                   `json:"effort,omitempty"`
	Loop              AgentLoopPolicy          `json:"loop"`
	Interventions     []HumanInterventionPoint `json:"interventions,omitempty"`
	ArtifactOutputs   []ArtifactContract       `json:"artifactOutputs,omitempty"`
	Verification      []VerificationGate       `json:"verification"`
	UpdatedAt         time.Time                `json:"updatedAt"`
}

// AgentContentChanges carries the fields expressly changed in a role draft.
// An omitted binding list is kept, and an empty list clears the bindings.
type AgentContentChanges struct {
	Name        *string   `json:"name,omitempty"`
	Description *string   `json:"description,omitempty"`
	Prompt      *string   `json:"prompt,omitempty"`
	Rules       *[]string `json:"rules,omitempty"`
	Skills      *[]string `json:"skills,omitempty"`
	MCPServers  *[]string `json:"mcpServers,omitempty"`
}

func (c AgentContentChanges) Validate() error {
	if c.Name == nil && c.Description == nil && c.Prompt == nil && c.Rules == nil && c.Skills == nil && c.MCPServers == nil {
		return errors.New("role changes require a text field or a binding list")
	}
	if c.Name != nil && strings.TrimSpace(*c.Name) == "" {
		return errors.New("role name cannot be empty")
	}
	for _, list := range []*[]string{c.Rules, c.Skills, c.MCPServers} {
		if list == nil {
			continue
		}
		seen := make(map[string]bool, len(*list))
		for _, id := range *list {
			key := strings.ToLower(id)
			if id == "" || strings.TrimSpace(id) != id || seen[key] {
				return fmt.Errorf("invalid or repeated asset ID %q", id)
			}
			seen[key] = true
		}
	}
	return nil
}

func (c AgentContentChanges) Apply(v *AgentDefinition) {
	if c.Name != nil {
		v.Name = strings.TrimSpace(*c.Name)
	}
	if c.Description != nil {
		v.Description = *c.Description
	}
	if c.Prompt != nil {
		v.Prompt = *c.Prompt
	}
	if c.Rules != nil {
		v.Rules = *c.Rules
	}
	if c.Skills != nil {
		v.Skills = *c.Skills
	}
	if c.MCPServers != nil {
		v.MCPServers = *c.MCPServers
	}
}

// AgentHook is a role-scoped lifecycle script. The runtime compiles the common
// subset into the native hook configuration of Claude Code, Codex, or CodeBuddy
// only for invocations of this Agent.
type AgentHook struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Event      string `json:"event"` // SessionStart, UserPromptSubmit, PreToolUse, PostToolUse, Stop
	Matcher    string `json:"matcher,omitempty"`
	Language   string `json:"language"` // shell, python
	Script     string `json:"script"`
	TimeoutSec int    `json:"timeoutSec"`
	// ExecutionScope controls whether the hook runs once at the Run workspace
	// root or once for every repository checkout. Empty keeps legacy Run scope.
	ExecutionScope string `json:"executionScope,omitempty"`
}

// AgentLoopPolicy belongs to the reusable Agent role rather than a LOOP node.
// A node may still cap attempts, while this policy controls self-correction
// inside one Agent invocation and one sandbox workspace.
type AgentLoopPolicy struct {
	Enabled        bool   `json:"enabled"`
	MaxIterations  int    `json:"maxIterations"`
	ExitCondition  string `json:"exitCondition"` // all_gates_pass, executor_success
	OnExhausted    string `json:"onExhausted"`   // fail, human
	FeedbackPrompt string `json:"feedbackPrompt,omitempty"`
}

// HumanInterventionPoint declares a reusable checkpoint owned by the Agent.
// after_execution and before_publish are enforced by the current engine;
// before_execution and on_failure are reserved explicitly for remote workers.
type HumanInterventionPoint struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Stage        string `json:"stage"` // before_execution, after_execution, before_publish, on_failure
	Required     bool   `json:"required"`
	Instructions string `json:"instructions,omitempty"`
}

type ExecutorDefinition struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	ProjectID string   `json:"projectId,omitempty"`
	Kind      string   `json:"kind"` // mock, claude-code, codex, codebuddy
	Binary    string   `json:"binary"`
	Args      []string `json:"args"`
	Protocol  string   `json:"protocol"`
	Model     string   `json:"model,omitempty"`
	Effort    string   `json:"effort,omitempty"`
}
