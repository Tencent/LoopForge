// Package delivery plans a LOOP or a sequence of squad assignments for a
// project writer. Callers authenticate the actor and authorize the issue
// before passing either to a Planner.
package delivery

import (
	"context"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// Outcome carries only the fields needed to rank the reviewed revision.
type Outcome struct {
	WorkflowID        string
	Version, Revision int
	Status            string
}

type Catalog interface {
	Project(string) (domain.Project, bool)
	Workflows() []domain.WorkflowDefinition
	Agents() []domain.AgentDefinition
	Outcomes(context.Context, string) ([]Outcome, error)
	EvoFindings(string, ...string) []domain.EvoFinding
	ValidateWorkflowAgentScopes(domain.WorkflowDefinition) error
	ValidateRouting(domain.WorkflowDefinition) error
	IssueRepositoryIDs(domain.Issue) []string
	Repository(string) (domain.Repository, bool)
	UnmetIssuePrerequisites(domain.Issue) []domain.IssuePrerequisite
	Squad(context.Context, string, string) (domain.Squad, error)
	Workflow(string) (domain.WorkflowDefinition, bool)
	PutWorkflow(domain.WorkflowDefinition) error
}

// Dispatch carries server-derived execution identity and the fields of a
// dispatch that must agree with a confirmed preview.
type Dispatch struct {
	// Only the planner supplies an in-memory, unpersisted candidate.
	PreviewDraft   *domain.WorkflowDefinition `json:"-"`
	Language       string
	TriggerUserID  int64
	WorkspaceRunID string
	WorkflowID     string
	Rerun          bool
	Clarification  string
}

// Resolution uses the same assignment and checkout rules as the actual start.
type Resolution interface {
	LoadForDispatch(string, locale.Language) (domain.Issue, int64, error)
	Resolve(Dispatch, domain.Issue, int64) ([]domain.RepositoryContext, domain.TelemetryContext, error)
	SquadRepositories(domain.Issue) ([]domain.RepositoryContext, error)
}

type Preflight interface {
	DescribeSOPAssets(domain.WorkflowDefinition, string, int64) (domain.SOPPlanAssets, error)
	PreflightSOPDefinition(context.Context, domain.WorkflowDefinition, []domain.RepositoryContext, domain.TelemetryContext) (domain.SOPRunPreflight, error)
}

// Planner keeps all mutable review state local to each request.
type Planner struct {
	Catalog    Catalog
	Resolution Resolution
	Preflight  Preflight
	Advise     func(context.Context, AdviceRequest) map[string]any
}
