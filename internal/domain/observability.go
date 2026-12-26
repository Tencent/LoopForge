package domain

import "time"

const ObservabilitySpecVersion = "agentflow.observability/v1"

const (
	ExecutionModeCloud         = "cloud"
	ExecutionModeRunner        = "runner"
	ExecutionScopeRun          = "run"
	ExecutionScopeRepositories = "repositories"

	RunnerWorkspaceLayoutShared = "shared"
	ExecutionPoolProjectAuto    = "project-auto"
)

// TelemetrySource identifies the layer that produced an observation and the
// adapter that normalized it. Consumers must not branch on native payloads.
type TelemetrySource struct {
	Layer    string `json:"layer"` // executor, orchestrator, agent, sandbox, verification
	Adapter  string `json:"adapter"`
	Provider string `json:"provider,omitempty"`
	Protocol string `json:"protocol,omitempty"`
}

// TelemetryContext correlates all three platform layers plus product context.
type TelemetryContext struct {
	// Language is pinned when the run starts so retries and child runs use the same language.
	Language string `json:"language,omitempty"`
	// PrivateRunnerOwnerID freezes who may restart an owner-only run.
	PrivateRunnerOwnerID int64  `json:"privateRunnerOwnerId,omitempty"`
	ExecutionPinned      bool   `json:"executionPinned,omitempty"`
	ProjectID            string `json:"projectId,omitempty"`
	IssueID              string `json:"issueId,omitempty"`
	// TAPDID is the external requirement key; local IssueID may differ across imports.
	TAPDID            string `json:"tapdId,omitempty"`
	ResponsibleUserID int64  `json:"responsibleUserId,omitempty"`
	// DelegatedByUserID records the authenticated dispatcher when a LOOP
	// binding selected a different responsible user.
	DelegatedByUserID int64 `json:"delegatedByUserId,omitempty"`
	// RunnerTriggerUserID is the verified initiator of an automated dispatch.
	RunnerTriggerUserID  int64 `json:"runnerTriggerUserId,omitempty"`
	UnattributedDispatch bool  `json:"unattributedDispatch,omitempty"`
	// ClarificationInput records which conclusion was included when dispatch froze the run input.
	ClarificationInput *ClarificationInput `json:"clarificationInput,omitempty"`
	// KnowledgeRefs optionally pins the running user's connector bindings for
	// this SOP Run (nil = follow node KnowledgeRefs / role toggle).
	KnowledgeRefs *[]KnowledgeRef `json:"knowledgeRefs,omitempty"`
	// ExecutionMode and ExecutionRunnerID freeze the execution target when a
	// run starts. Retries reconnect to this target instead of following a
	// user's later default-runner changes.
	ExecutionMode     string `json:"executionMode,omitempty"` // cloud, runner
	ExecutionRunnerID string `json:"executionRunnerId,omitempty"`
	// WorkflowRunnerPinned means a requirement, step or role binding chose
	// ExecutionRunnerID instead of the project or personal default.
	WorkflowRunnerPinned bool `json:"workflowRunnerPinned,omitempty"`
	// IssueRunnerID is the machine the requirement asked for at dispatch.
	IssueRunnerID string `json:"issueRunnerId,omitempty"`
	// ExecutionPool records cloud-pool or automatic project assignment.
	// A project-auto run without an ExecutionMode still awaits assignment.
	ExecutionPool string `json:"executionPool,omitempty"`
	// RunnerWorkspaceLayout freezes how a self-hosted runner maps workflow
	// nodes to disk. Empty is the legacy per-node layout; shared gives every
	// node in a new Run the same repository and Git index.
	RunnerWorkspaceLayout string `json:"runnerWorkspaceLayout,omitempty"`
	IssueNumber           int    `json:"issueNumber,omitempty"`
	TaskID                string `json:"taskId,omitempty"`
	ScheduleJobID         string `json:"scheduleJobId,omitempty"`
	SharedScheduleID      string `json:"sharedScheduleId,omitempty"`
	SharedScheduleVersion int    `json:"sharedScheduleVersion,omitempty"`
	// BotOriginID is the chat origin (bot_chat_origins) a top-level run was
	// started from, stored with the run so that its first events already
	// go back to that chat.
	BotOriginID  string `json:"botOriginId,omitempty"`
	RunID        string `json:"runId"`
	ParentRunID  string `json:"parentRunId,omitempty"`
	ParentNodeID string `json:"parentNodeId,omitempty"`
	// WorkspaceRunID names the run that owns the checkout, either a
	// conversation workspace or the root LOOP in a nested run. Empty means
	// this run owns its workspace.
	WorkspaceRunID  string `json:"workspaceRunId,omitempty"`
	WorkflowID      string `json:"workflowId,omitempty"`
	WorkflowVersion int    `json:"workflowVersion,omitempty"`
	NodeID          string `json:"nodeId,omitempty"`
	MetricStage     string `json:"metricStage,omitempty"`
	Attempt         int    `json:"attempt,omitempty"`
	AgentID         string `json:"agentId,omitempty"`
	AgentVersion    int    `json:"agentVersion,omitempty"`
	ExecutorID      string `json:"executorId,omitempty"`
	SandboxID       string `json:"sandboxId,omitempty"`
	SessionID       string `json:"sessionId,omitempty"`
	TraceID         string `json:"traceId"`
	SpanID          string `json:"spanId,omitempty"`
	ParentSpanID    string `json:"parentSpanId,omitempty"`
	// Purpose marks non-business runs. RunPurposeEvolutionReplay runs
	// validate an asset candidate: they never deliver issues, send
	// notifications, use platform MCP writes or count in analytics. Child
	// SOP runs inherit it with the rest of the context.
	Purpose string `json:"purpose,omitempty"`
	// EvolutionReplayID names the replay whose asset overrides this run uses.
	EvolutionReplayID string `json:"evolutionReplayId,omitempty"`
	// EvolutionCanaryIDs name the proposals in a trial whose candidate this
	// business run uses instead of the live body (assigned at run start).
	EvolutionCanaryIDs []string `json:"evolutionCanaryIds,omitempty"`
}

type ClarificationInput struct {
	Status   string `json:"status"` // included, not_ready, missing
	Revision string `json:"revision,omitempty"`
	// Source is "conversation" when the dispatch carried a clarification
	// agreed in an AI workspace conversation.
	Source string `json:"source,omitempty"`
}

type MetricPoint struct {
	Name       string            `json:"name"`
	Value      float64           `json:"value"`
	Unit       string            `json:"unit"`
	Kind       string            `json:"kind"` // counter, gauge, histogram
	Dimensions map[string]string `json:"dimensions,omitempty"`
}

type ToolObservation struct {
	Name       string `json:"name"`
	Command    string `json:"command,omitempty"` // Shell command detail, when available.
	Operation  string `json:"operation,omitempty"`
	CallID     string `json:"callId,omitempty"`
	Success    *bool  `json:"success,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
}

type ModelObservation struct {
	Provider      string `json:"provider,omitempty"`
	Model         string `json:"model,omitempty"`
	Operation     string `json:"operation,omitempty"`
	FinishReason  string `json:"finishReason,omitempty"`
	ContextWindow int64  `json:"contextWindow,omitempty"`
}

type ErrorObservation struct {
	Code      string `json:"code,omitempty"`
	Type      string `json:"type,omitempty"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

type AdapterDescriptor struct {
	ID              string   `json:"id"`
	SpecVersion     string   `json:"specVersion"`
	ExecutorKinds   []string `json:"executorKinds"`
	NativeProtocols []string `json:"nativeProtocols"`
	Capabilities    []string `json:"capabilities"`
	RawEventPolicy  string   `json:"rawEventPolicy"`
}

type ObservabilitySpec struct {
	Version           string              `json:"version"`
	Categories        []string            `json:"categories"`
	Phases            []string            `json:"phases"`
	RequiredContext   []string            `json:"requiredContext"`
	MetricConventions map[string]string   `json:"metricConventions"`
	Adapters          []AdapterDescriptor `json:"adapters"`
}

// LogRecord is the separate, cursor-addressable diagnostic channel. It shares
// correlation with telemetry but is not used for metrics aggregation.
type LogRecord struct {
	SpecVersion string           `json:"specVersion"`
	ID          string           `json:"id"`
	Sequence    int64            `json:"sequence"`
	Timestamp   time.Time        `json:"timestamp"`
	Level       string           `json:"level"`
	Stream      string           `json:"stream"` // stdout, stderr, worker, platform
	Body        string           `json:"body"`
	Source      TelemetrySource  `json:"source"`
	Context     TelemetryContext `json:"context"`
	Attributes  map[string]any   `json:"attributes,omitempty"`
}

// WorkerEnvelope is the vendor-neutral ingress contract implemented by any
// CLI, remote worker, SDK, container runner, or future execution backend.
type WorkerEnvelope struct {
	SpecVersion string          `json:"specVersion"`
	Type        string          `json:"type"` // observation, log
	Observation *TelemetryEvent `json:"observation,omitempty"`
	Log         *LogRecord      `json:"log,omitempty"`
}
