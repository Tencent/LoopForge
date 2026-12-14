// Package rollout coordinates versioned, paired replay and monitored workflow releases.
// HTTP, database and execution adapters are wired by the host.
package rollout

import (
	"context"
	"time"

	"agentflow/internal/domain"
)

type Store interface {
	ActiveFlowRollout(context.Context, string, string) (domain.FlowRollout, bool)
	FlowRollouts(context.Context, string) ([]domain.FlowRollout, error)
	SaveFlowRollout(context.Context, domain.FlowRollout) (domain.FlowRollout, error)
	FlowTerminals(context.Context, domain.FlowRollout, int) ([]domain.FlowTerminal, error)
	MaintenanceCatalog(context.Context, string) (domain.MaintenanceCatalog, error)
	LatestFlowBenchmarks(context.Context, string, string) (map[string]domain.EvoBenchmark, error)
	RunState(string) (domain.Run, bool)
	Issue(string) (domain.Issue, bool)
	User(int64) (domain.User, bool)
	EvoSOPPolicy(string, string) domain.EvoSOPPolicy
}

type Engine interface {
	FlowCandidate(context.Context, domain.FlowRollout) (domain.WorkflowDefinition, domain.EvoBenchmark, error)
	StartFlowReplay(domain.Run, domain.FlowRollout, string) (domain.Run, error)
	Cancel(string) error
}

type Service struct {
	Store                    Store
	Engine                   Engine
	Preflight                func(context.Context, domain.Run) error
	Measure                  func(domain.Run, string, domain.EvoBenchmark) domain.EvoDeliveryOutcome
	Budget                   func(string, time.Time) domain.EvoBudgetStatus
	Credentials              func(domain.User, domain.EvoSOPPolicy, domain.WorkflowDefinition) error
	CleanInput               func(string, domain.User, domain.User) string
	Digest                   func(any) string
	NewID                    func() string
	Automatic                func() bool
	Stale                    func(error) bool
	StartGrace, CheckTimeout time.Duration
}
