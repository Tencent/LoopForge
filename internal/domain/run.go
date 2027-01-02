package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type Run struct {
	Kind               string             `json:"kind,omitempty"`
	ID                 string             `json:"id"`
	WorkflowID         string             `json:"workflowId"`
	WorkflowSnapshot   WorkflowDefinition `json:"workflowSnapshot"`
	SandboxID          string             `json:"sandboxId,omitempty"`
	OwnerInstanceID    string             `json:"ownerInstanceId,omitempty"`
	LeaseUntil         time.Time          `json:"leaseUntil,omitempty"`
	Generation         int                `json:"executionGeneration,omitempty"`
	WorkspaceHost      string             `json:"workspaceHost,omitempty"`
	WorkspaceEditorID  int64              `json:"workspaceEditorId,omitempty"`
	WorkspaceEditUntil time.Time          `json:"workspaceEditUntil,omitempty"`
	WorkspaceRoot      string             `json:"workspaceRoot,omitempty"`
	WorkspaceCleanedAt time.Time          `json:"workspaceCleanedAt,omitempty"`
	// WorkspaceCleanupNotBefore delays terminal workspace deletion while a
	// preview finalizer still needs the run directory. Zero means no hold.
	WorkspaceCleanupNotBefore time.Time         `json:"workspaceCleanupNotBefore,omitempty"`
	Status                    string            `json:"status"`
	AdmissionState            string            `json:"admissionState,omitempty"`
	QueueEnteredAt            time.Time         `json:"queueEnteredAt,omitempty"`
	ConcurrencyExempt         bool              `json:"concurrencyExempt,omitempty"`
	CancelRequested           bool              `json:"cancelRequested"`
	PauseRequested            bool              `json:"pauseRequested"`
	Input                     string            `json:"input"`
	Repository                RepositoryContext `json:"repository,omitempty"`
	// Repositories lists every repository frozen into this run. Repository
	// mirrors the first entry so old readers (UI cards, tasks) keep working;
	// execution logic must iterate Repositories and treats all entries as
	// equals. Legacy runs only carry Repository.
	Repositories      []RepositoryContext `json:"repositories,omitempty"`
	ExecutionContext  TelemetryContext    `json:"executionContext,omitempty"`
	Nodes             map[string]*NodeRun `json:"nodes"`
	Events            []RunEvent          `json:"events"`
	Telemetry         []TelemetryEvent    `json:"telemetry,omitempty"`
	TelemetrySequence int64               `json:"telemetrySequence"`
	Logs              []LogRecord         `json:"logs,omitempty"`
	LogSequence       int64               `json:"logSequence"`
	Usage             TokenUsage          `json:"usage"`
	ToolCalls         int                 `json:"toolCalls"`
	Artifacts         []Artifact          `json:"artifacts,omitempty"`
	ArtifactCount     int                 `json:"artifactCount,omitempty"`
	HumanContext      string              `json:"humanContext,omitempty"`
	Timing            *RunTiming          `json:"timing,omitempty"`
	CreatedAt         time.Time           `json:"createdAt"`
	UpdatedAt         time.Time           `json:"updatedAt"`
	Revision          int                 `json:"revision"`
}

const RunKindWorkspace = "workspace"
const ConversationWorkspaceWorkflowID = "conversation-workspace"

// IsWorkspace distinguishes an on-demand chat workspace from a scheduled LOOP.
func (r Run) IsWorkspace() bool { return r.Kind == RunKindWorkspace }

// FailedBeforeAutoAssignment reports whether a project-auto run failed while waiting for a machine.
func (r Run) FailedBeforeAutoAssignment() bool {
	return r.Status == "failed" && r.ExecutionContext.ExecutionPool == ExecutionPoolProjectAuto &&
		r.ExecutionContext.ExecutionMode == ""
}

// IsPersonalWorkspace identifies a workspace whose access is scoped to its owner.
func (r Run) IsPersonalWorkspace() bool {
	return r.IsWorkspace() && r.ExecutionContext.ProjectID == ""
}

// LiveWorkspace reports a chat workspace that is open for edits. It has no LOOP
// graph to pause, so Main Bot and people in the IDE edit it side by side and
// rely on expectedSha256 to catch conflicting writes.
func (r Run) LiveWorkspace() bool {
	return r.IsWorkspace() && !r.CancelRequested && r.WorkspaceCleanedAt.IsZero() && (r.Status == "running" || r.Status == "waiting")
}

// HumanEditable reports whether people may edit the workspace in the IDE. Like
// an AI IDE they edit at any time, also while LOOP agents run: nothing pauses,
// expectedSha256 catches conflicting writes and agents re-read what changed.
func (r Run) HumanEditable() bool {
	if !r.WorkspaceCleanedAt.IsZero() {
		return false
	}
	switch r.Status {
	case "succeeded", "failed", "cancelled":
		return true
	case "running", "waiting":
		return !r.CancelRequested
	}
	return false
}

// HistoricalGroup is a record of the retired role groups. It has no LOOP graph
// that could be resumed or retried.
func (r Run) HistoricalGroup() bool {
	return !r.IsWorkspace() && r.WorkflowSnapshot.CollaborationMode == "group"
}

// HasActiveNode reports whether any node of the run is still executing: it is
// running or paused for input that the agent asked for mid-step.
func (r Run) HasActiveNode() bool {
	for _, nr := range r.Nodes {
		if nr != nil && (nr.Status == "running" || nr.Status == "pending_input") {
			return true
		}
	}
	return false
}

// RepositoryContexts returns the frozen repositories of this run. New runs
// fill Repositories; legacy runs only carry the single Repository field.
func (r Run) RepositoryContexts() []RepositoryContext {
	if len(r.Repositories) > 0 {
		return r.Repositories
	}
	if !r.Repository.IsZero() {
		return []RepositoryContext{r.Repository}
	}
	return nil
}

// UsesConversationWorkspace includes a dispatched LOOP and its child runs.
func (r Run) UsesConversationWorkspace() bool {
	return r.ExecutionContext.ExecutionPinned && r.ExecutionContext.WorkspaceRunID != "" && !r.IsWorkspace()
}

// UnmarshalJSON lifts the shared sandbox instance from historical node runs.
// NodeRun.SandboxID remains readable during the engine transition, but new
// clients consume the run-level field.
func (r *Run) UnmarshalJSON(raw []byte) error {
	type runAlias Run
	var value runAlias
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*r = Run(value)
	if r.SandboxID != "" {
		return nil
	}
	for _, node := range r.Nodes {
		if node == nil || strings.TrimSpace(node.SandboxID) == "" {
			continue
		}
		if r.SandboxID != "" && r.SandboxID != node.SandboxID {
			return fmt.Errorf("run %q has conflicting legacy node sandbox ids %q and %q", r.ID, r.SandboxID, node.SandboxID)
		}
		r.SandboxID = node.SandboxID
	}
	return nil
}

// Run detail views keep the beginning of node output and, for long failed
// runs, a separate suffix for diagnostics. Limits count Unicode characters.
const RunOutputPreviewChars = 2500
const RunFailureTailChars = 600

type NodeRun struct {
	KnowledgeReads  []KnowledgeRead `json:"knowledgeReads,omitempty"`
	NodeID          string          `json:"nodeId"`
	Status          string          `json:"status"`
	Attempt         int             `json:"attempt"`
	ReworkCount     int             `json:"reworkCount"`
	AnswerCount     int             `json:"answerCount,omitempty"`
	SandboxID       string          `json:"sandboxId,omitempty"`
	Output          string          `json:"output,omitempty"`
	OutputTail      string          `json:"outputTail,omitempty"`
	Error           string          `json:"error,omitempty"`
	RecoveryState   string          `json:"recoveryState,omitempty"`
	FailureKind     string          `json:"failureKind,omitempty"` // derived for public run views
	Approvers       *NodeApprovers  `json:"approvers,omitempty"`   // derived for public run views
	Provider        string          `json:"provider,omitempty"`
	Model           string          `json:"model,omitempty"`
	SessionID       string          `json:"sessionId,omitempty"`
	ResumeSessionID string          `json:"resumeSessionId,omitempty"`
	Activity        string          `json:"activity,omitempty"`
	Feedback        string          `json:"feedback,omitempty"`
	Usage           TokenUsage      `json:"usage"`
	UsageSessionID  string          `json:"usageSessionId,omitempty"`
	UsageCursor     TokenUsage      `json:"usageCursor,omitempty"`
	ToolCalls       int             `json:"toolCalls"`
	GateResult      *GateResult     `json:"gateResult,omitempty"`
	RouteDecision   *RouteDecision  `json:"routeDecision,omitempty"`
	SkipReason      string          `json:"skipReason,omitempty"`
	ChildRunID      string          `json:"childRunId,omitempty"`
	StartedAt       time.Time       `json:"startedAt,omitzero"`
	FinishedAt      time.Time       `json:"finishedAt,omitzero"`

	// LegacyRoutingReplay marks an explicit replay of an already attempted
	// artifact router whose original role configuration was not recorded.
	LegacyRoutingReplay bool `json:"legacyRoutingReplay,omitempty"`

	// SOPBindingFailed protects an existing child from automatic retry or
	// rework by an ancestor when this attempt could not recover its outcome.
	SOPBindingFailed bool `json:"sopBindingFailed,omitempty"`

	// Stream cursors are message-scoped; pending usage is already included in
	// Usage until a session result replaces it with authoritative totals.
	UsageStreamCursors map[string]TokenUsage `json:"usageStreamCursors,omitempty"`
	UsagePending       map[string]TokenUsage `json:"usagePending,omitempty"`
}

// Question is what the node asks a human to supply: the actionRequired of
// a "human" decision while the node waits for it. Empty otherwise, also
// for a paused or turn-exhausted node that still carries an earlier
// decision.
func (n *NodeRun) Question() string {
	if n == nil || n.Status != "waiting_approval" || n.GateResult == nil || n.GateResult.Decision != "human" {
		return ""
	}
	if n.Activity != "等待人工确认" && n.Activity != "Waiting for human confirmation" {
		return ""
	}
	question := strings.TrimSpace(n.GateResult.ActionRequired)
	if question != "" && len(n.GateResult.AnswerOptions) > 0 {
		// Text-only clients must see the same choices as form clients.
		return question + "\n- " + strings.Join(n.GateResult.AnswerOptions, "\n- ")
	}
	return question
}

// GateResult is the structured terminal decision submitted by an Agent through
// the invocation-scoped submit_gate_result MCP tool.
type GateResult struct {
	Decision       string        `json:"decision"` // pass, rework, fail, human
	Reason         string        `json:"reason"`
	ActionRequired string        `json:"actionRequired,omitempty"`
	AnswerOptions  []string      `json:"answerOptions,omitempty"`
	Summary        string        `json:"summary,omitempty"`
	Findings       []GateFinding `json:"findings,omitempty"`
	Route          RouteValues   `json:"route,omitempty"`
}

// ParseGateResult validates a submitted decision for both the execution
// monitor and the engine that applies it to a node.
func ParseGateResult(raw []byte) (*GateResult, error) {
	var result GateResult
	// Preserve the difference between an omitted field and explicit null,
	// matching the MCP schema even for directly written result files.
	wire := struct {
		*GateResult
		AnswerOptions json.RawMessage `json:"answerOptions"`
	}{GateResult: &result}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("submit_gate_result payload is invalid: %w", err)
	}
	if wire.AnswerOptions != nil {
		if err := json.Unmarshal(wire.AnswerOptions, &result.AnswerOptions); err != nil || result.AnswerOptions == nil {
			return nil, fmt.Errorf("answerOptions must be an array of strings")
		}
	}
	result.Decision = strings.ToLower(strings.TrimSpace(result.Decision))
	result.Reason = strings.TrimSpace(result.Reason)
	result.ActionRequired = strings.TrimSpace(result.ActionRequired)
	result.Summary = strings.TrimSpace(result.Summary)
	switch result.Decision {
	case "pass", "rework", "fail", "human":
	default:
		return nil, fmt.Errorf("submit_gate_result decision %q is invalid", result.Decision)
	}
	if result.Reason == "" {
		return nil, fmt.Errorf("submit_gate_result reason is required")
	}
	if result.Decision == "human" && result.ActionRequired == "" {
		return nil, fmt.Errorf("submit_gate_result actionRequired is required for human decisions")
	}
	if err := NormalizeAnswerOptions(result.AnswerOptions, result.Decision, result.Route != nil); err != nil {
		return nil, err
	}
	if len(result.Route) > 0 && result.Decision != "pass" && result.Decision != "human" {
		return nil, fmt.Errorf("submit_gate_result route is only valid with pass or human decisions")
	}
	if len(result.Reason) > 4000 || len(result.ActionRequired) > 4000 || len(result.Summary) > 4000 || len(result.Findings) > 50 {
		return nil, fmt.Errorf("submit_gate_result exceeds size limits")
	}
	for _, finding := range result.Findings {
		if strings.TrimSpace(finding.Title) == "" || len(finding.Title) > 500 || len(finding.Severity) > 64 || len(finding.Evidence) > 4000 {
			return nil, fmt.Errorf("submit_gate_result contains an invalid finding")
		}
	}
	return &result, nil
}

// RouteValues accepts either a single label or a list from an agent or script.
type RouteValues []string

func (r *RouteValues) UnmarshalJSON(raw []byte) error {
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		*r = RouteValues{single}
		return nil
	}
	var values []string
	if err := json.Unmarshal(raw, &values); err != nil {
		return err
	}
	*r = values
	return nil
}

// SelectedEdges uses prefixed edge IDs (or indexes for edges without IDs).
// Older decisions without EdgeKeyVersion use unprefixed snapshot indexes.
type RouteDecision struct {
	Values         RouteValues     `json:"values,omitempty"`
	SelectedEdges  map[string]bool `json:"selectedEdges"`
	EdgeKeyVersion int             `json:"edgeKeyVersion,omitempty"`
}

type GateFinding struct {
	Severity string `json:"severity,omitempty"`
	Title    string `json:"title"`
	Evidence string `json:"evidence,omitempty"`
}

type TokenUsage struct {
	InputTokens      int64   `json:"inputTokens"`
	OutputTokens     int64   `json:"outputTokens"`
	CacheReadTokens  int64   `json:"cacheReadTokens"`
	CacheWriteTokens int64   `json:"cacheWriteTokens"`
	TotalTokens      int64   `json:"totalTokens"`
	CostUSD          float64 `json:"costUsd"`
	ReasoningTokens  int64   `json:"reasoningTokens,omitempty"`
	ContextWindow    int64   `json:"contextWindow,omitempty"`
	// CostStatus 区分"成本为 0"与"成本未知"：reported（适配器上报）、estimated（按 token 估算）、
	// unknown（未识别，展示为"未识别"而不是 ¥0）。空值视为 unknown，旧数据向后兼容。
	CostStatus string `json:"costStatus,omitempty"`
	// Marks a platform-priced total so a sum of reported and fallback-priced
	// invocations is not repriced as though it came from one model call.
	CostPricingVersion string `json:"costPricingVersion,omitempty"`
}

type TelemetryEvent struct {
	// ActorUserID identifies the account that made a manual gate decision.
	// A configured approver or run owner need not have acted.
	ActorUserID    int64             `json:"actorUserId,omitempty"`
	SpecVersion    string            `json:"specVersion"`
	ID             string            `json:"id"`
	RunID          string            `json:"runId"`
	NodeID         string            `json:"nodeId,omitempty"`
	Sequence       int64             `json:"sequence"`
	Timestamp      time.Time         `json:"timestamp"`
	Category       string            `json:"category"` // lifecycle, model, reasoning, output, tool, usage, process, verification, sandbox
	Name           string            `json:"name"`
	Phase          string            `json:"phase,omitempty"` // start, progress, finish
	Level          string            `json:"level,omitempty"`
	Message        string            `json:"message,omitempty"`
	Provider       string            `json:"provider,omitempty"`
	Model          string            `json:"model,omitempty"`
	SessionID      string            `json:"sessionId,omitempty"`
	ToolCallID     string            `json:"toolCallId,omitempty"`
	ParentID       string            `json:"parentId,omitempty"`
	Usage          *TokenUsage       `json:"usage,omitempty"`
	Attributes     map[string]any    `json:"attributes,omitempty"`
	Source         TelemetrySource   `json:"source"`
	Context        TelemetryContext  `json:"context"`
	Metrics        []MetricPoint     `json:"metrics,omitempty"`
	Tool           *ToolObservation  `json:"tool,omitempty"`
	ModelOperation *ModelObservation `json:"modelOperation,omitempty"`
	Error          *ErrorObservation `json:"error,omitempty"`
}

const (
	RunEventSandboxSelected    = "sandbox.selected"
	RunEventFailed             = "run.failed"
	RunEventUndeliveredChanges = "workspace.undelivered_changes"
)

type RunEvent struct {
	ID        string    `json:"id"`
	RunID     string    `json:"runId"`
	NodeID    string    `json:"nodeId,omitempty"`
	Type      string    `json:"type"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

// Artifact is an immutable, attempt-scoped snapshot. Keeping old attempts makes
// rework auditable while downstream nodes consume the newest successful version.
type Artifact struct {
	ID        string `json:"id"`
	RunID     string `json:"runId"`
	NodeID    string `json:"nodeId"`
	Attempt   int    `json:"attempt"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	MediaType string `json:"mediaType"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Content   string `json:"content"`
	BlobID    string `json:"-"`
	Stale     bool   `json:"stale,omitempty"` // derived from the current node attempt
	// RepositoryDir records which run repository workspace the artifact was
	// collected from (empty = run workspace root, where LOOP deliverables live).
	RepositoryDir string    `json:"repositoryDir,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

// ArtifactIsStale identifies outputs from an inactive execution attempt.
func (r Run) ArtifactIsStale(a Artifact) bool {
	n := r.Nodes[a.NodeID]
	// Run-level handoffs and legacy records without node state are unversioned.
	if n == nil {
		return false
	}
	if n.Status != "succeeded" && n.Status != "waiting_approval" {
		return true
	}
	return n.Attempt != a.Attempt && !(a.Attempt == 0 && n.Attempt == 1)
}

// MarkStaleArtifacts retains history while identifying outputs from inactive attempts.
func (r *Run) MarkStaleArtifacts() {
	for i := range r.Artifacts {
		r.Artifacts[i].Stale = r.ArtifactIsStale(r.Artifacts[i])
	}
}
