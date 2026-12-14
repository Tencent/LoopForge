package domain

import "time"

// A release is an execution overlay, never a write to an editor's definition.
// It has its own immutable ID and is effective only for the reviewed digest.
const (
	FlowQueued       = "queued"
	FlowStarting     = "starting"
	FlowChecking     = "checking"
	FlowVerified     = "verified"
	FlowTrial        = "trial"
	FlowReady        = "ready"
	FlowReleased     = "released"
	FlowClosed       = "closed"
	FlowTrialPercent = 20
	FlowTrialMinimum = 5
)

// A paired check runs both arms in isolation. Retain only the numeric
// measurements needed for the comparison, never inputs or evidence text.
type FlowReference struct {
	RunID        string `json:"runId"`
	ReplayID     string `json:"replayId"`
	Revision     int    `json:"revision"`
	Status       string `json:"status"`
	Checks       int    `json:"checks"`
	PassedChecks int    `json:"passedChecks"`
	Score        int    `json:"score"`
	Findings     int    `json:"findings"`
	Retries      int    `json:"retries"`
	Reworks      int    `json:"reworks"`
}

type FlowCheck struct {
	Improved     bool           `json:"improved,omitempty"`
	Baseline     *FlowReference `json:"baseline,omitempty"`
	ReplayID     string         `json:"replayId,omitempty"`
	Findings     int            `json:"findings,omitempty"`
	Retries      int            `json:"retries,omitempty"`
	Reworks      int            `json:"reworks,omitempty"`
	SourceID     string         `json:"sourceId"`
	RunID        string         `json:"runId,omitempty"`
	Passed       bool           `json:"passed"`
	Checks       int            `json:"checks"`
	PassedChecks int            `json:"passedChecks"`
	Score        int            `json:"score"`
}

type FlowRollout struct {
	EvidenceVersion int            `json:"evidenceVersion,omitempty"`
	ID              string         `json:"id"`
	ProjectID       string         `json:"projectId"`
	WorkflowID      string         `json:"workflowId"`
	WorkflowName    string         `json:"workflowName"`
	Digest          string         `json:"digest"`
	Revision        int            `json:"revision"`
	Actor           int64          `json:"actor"`
	DecisionBy      int64          `json:"decisionBy,omitempty"`
	Benchmark       int            `json:"benchmark"`
	Paired          bool           `json:"paired,omitempty"`
	Automatic       bool           `json:"automatic"`
	Stage           string         `json:"stage"`
	Reason          string         `json:"reason"`
	Steps           []string       `json:"steps"`
	Instructions    string         `json:"instructions"`
	Checks          []FlowCheck    `json:"checks"`
	Trial           EvoArmStats    `json:"trial"`
	Control         EvoArmStats    `json:"control"`
	Started         time.Time      `json:"started"`
	Changed         time.Time      `json:"changed"`
	Scores          map[string]int `json:"-"` // Bounded to the latest terminal run revisions; never returned to the browser.
	TrialAt         time.Time      `json:"trialAt,omitempty"`
	ReleaseAt       time.Time      `json:"releaseAt,omitempty"`
}

func (r FlowRollout) ReplayingBaseline() bool {
	for _, check := range r.Checks {
		if !check.Passed {
			return r.Paired && check.Baseline == nil
		}
	}
	return false
}

func (r FlowRollout) Serving() bool {
	return r.Stage == FlowTrial || r.Stage == FlowReady || r.Stage == FlowReleased
}

// FlowTerminal identifies a monitored run revision and the exact policy arm.
type FlowTerminal struct {
	RunID    string
	Revision int
	Hash     string
}
