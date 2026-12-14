package domain

import "time"

// EvoBenchmark freezes the business outcomes and the scoring policy together.
// It is independent of EvoSample, whose "must keep passing" semantics only
// permit successful runs. Failures and rework are first-class here.
type EvoBenchmark struct {
	ProjectID  string                `json:"projectId"`
	WorkflowID string                `json:"workflowId"`
	Version    int                   `json:"version"`
	Name       string                `json:"name"`
	Scorer     string                `json:"scorer"`
	PolicyHash string                `json:"policyHash"`
	CreatedAt  time.Time             `json:"createdAt"`
	CreatedBy  int64                 `json:"createdBy"`
	Examples   []EvoBenchmarkExample `json:"examples"`
	Assertions []EvoSOPAssertion     `json:"assertions,omitempty"`
	Baseline   *EvoSOPScoreBaseline  `json:"baseline,omitempty"`
}

type EvoBenchmarkExample struct {
	IssueID         string             `json:"issueId"`
	RunID           string             `json:"runId"`
	WorkflowVersion int                `json:"workflowVersion"`
	Revision        int                `json:"revision"`
	RunRevision     int                `json:"runRevision"`
	SourceDigest    string             `json:"sourceDigest"`
	Outcome         EvoDeliveryOutcome `json:"outcome"`
}

// No prompts, file contents, repository URLs, credentials or raw logs are
// persisted. Missing prices and durations are unknown, distinct from zero.
// Pilot effort is optional and reported by the project editor in person-minutes.
// Unknown data stays nil. Waiting for a gate or a model does not count.
type EvoEffort struct {
	Setup       *int `json:"setup"`
	Maintenance *int `json:"maintenance"`
	Handling    *int `json:"handling"`
}

type EvoDeliveryOutcome struct {
	Effort         *EvoEffort `json:"effort,omitempty"`
	Status         string     `json:"status"`
	ProcessScore   int        `json:"processScore"`
	Checks         int        `json:"checks"`
	PassedChecks   int        `json:"passedChecks"`
	Artifacts      int        `json:"artifacts"`
	Findings       int        `json:"findings"`
	Reworks        int        `json:"reworks"`
	Retries        int        `json:"retries"`
	Rejections     int        `json:"rejections"`
	Decisions      int        `json:"decisions"`
	ApprovalWaitMs *int64     `json:"approvalWaitMs,omitempty"`
	CycleMs        *int64     `json:"cycleMs,omitempty"`
	MergeMs        *int64     `json:"mergeMs,omitempty"`
	CostUSD        *float64   `json:"costUsd,omitempty"`
	CostStatus     string     `json:"costStatus,omitempty"`
	Tokens         int64      `json:"tokens"`
	Evaluation     *int       `json:"evaluation,omitempty"`
	EvalFindings   int        `json:"evalFindings"`
	Evidence       []string   `json:"evidence,omitempty"`
}
