package delivery

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// All dependencies are in memory. Agents deliberately returns a shared,
// unsorted slice so simultaneous previews exercise read-only catalog usage.
type planFixture struct {
	issue  domain.Issue
	agents []domain.AgentDefinition
	saved  domain.WorkflowDefinition
	assets domain.SOPPlanAssets
	check  domain.SOPRunPreflight
}

func newPlanFixture() (*planFixture, Planner, Request) {
	f := &planFixture{
		issue: domain.Issue{ID: "i", ProjectID: "p", Title: "Refactor", Status: "todo"},
		agents: []domain.AgentDefinition{
			{ID: "test", ProjectID: "p", Name: "QA"},
			{ID: "build", ProjectID: "p", Name: "Developer"},
		},
		assets: domain.SOPPlanAssets{Fingerprint: "first"},
	}
	return f, Planner{Catalog: f, Resolution: f, Preflight: f}, Request{
		Goal: "Change implementation", Acceptance: "Preserve behavior", Generate: true,
	}
}

func (f *planFixture) Project(id string) (domain.Project, bool) {
	return domain.Project{ID: id}, id == f.issue.ProjectID
}
func (f *planFixture) Agents() []domain.AgentDefinition                            { return f.agents }
func (f *planFixture) Workflows() []domain.WorkflowDefinition                      { return nil }
func (f *planFixture) Outcomes(context.Context, string) ([]Outcome, error)         { return nil, nil }
func (f *planFixture) EvoFindings(string, ...string) []domain.EvoFinding           { return nil }
func (f *planFixture) ValidateWorkflowAgentScopes(domain.WorkflowDefinition) error { return nil }
func (f *planFixture) ValidateRouting(domain.WorkflowDefinition) error             { return nil }
func (f *planFixture) IssueRepositoryIDs(i domain.Issue) []string                  { return i.RepositoryIDs }
func (f *planFixture) Repository(id string) (domain.Repository, bool) {
	return domain.Repository{ID: id, ProjectID: f.issue.ProjectID}, true
}
func (f *planFixture) UnmetIssuePrerequisites(domain.Issue) []domain.IssuePrerequisite { return nil }
func (f *planFixture) Squad(context.Context, string, string) (domain.Squad, error) {
	return domain.Squad{}, nil
}
func (f *planFixture) Workflow(id string) (domain.WorkflowDefinition, bool) {
	return f.saved, id == f.saved.ID
}
func (f *planFixture) PutWorkflow(flow domain.WorkflowDefinition) error {
	flow.Revision = 1
	f.saved = flow
	return nil
}
func (f *planFixture) LoadForDispatch(string, locale.Language) (domain.Issue, int64, error) {
	return f.issue, 3, nil
}
func (f *planFixture) Resolve(_ Dispatch, _ domain.Issue, uid int64) ([]domain.RepositoryContext, domain.TelemetryContext, error) {
	return nil, domain.TelemetryContext{ResponsibleUserID: uid}, nil
}
func (f *planFixture) SquadRepositories(domain.Issue) ([]domain.RepositoryContext, error) {
	return nil, nil
}
func (f *planFixture) DescribeSOPAssets(domain.WorkflowDefinition, string, int64) (domain.SOPPlanAssets, error) {
	return f.assets, nil
}
func (f *planFixture) PreflightSOPDefinition(context.Context, domain.WorkflowDefinition, []domain.RepositoryContext, domain.TelemetryContext) (domain.SOPRunPreflight, error) {
	return f.check, nil
}

func TestConcurrentPreviewsBindActorAndPreserveCatalog(t *testing.T) {
	f, planner, in := newPlanFixture()
	const count = 12
	var wg sync.WaitGroup
	var digests [count]string
	for i := range count {
		wg.Go(func() {
			out, err := planner.Plan(t.Context(), f.issue, in, Dispatch{TriggerUserID: int64(i%2 + 1)})
			if err != nil || out.Request.Digest == "" || out.Draft == nil || out.Request.BuildRole != "build" || out.Request.TestRole != "test" {
				t.Errorf("invalid plan: %v %+v", err, out.Request)
			}
			digests[i] = out.Request.Digest
		})
	}
	wg.Wait()
	for i, digest := range digests {
		if digest != digests[i%2] || digest == digests[(i+1)%2] {
			t.Fatal("review digest is unstable or transferable between users")
		}
	}
	if f.agents[0].ID != "test" || f.saved.ID != "" {
		t.Fatal("preview mutated the catalog")
	}
}

func TestConfirmRevalidatesBeforeSavingAndBindsDispatch(t *testing.T) {
	f, planner, in := newPlanFixture()
	req := Dispatch{TriggerUserID: 3}
	out, err := planner.Plan(t.Context(), f.issue, in, req)
	if err != nil || out.Request.Digest == "" {
		t.Fatalf("preview: %v %+v", err, out.Check)
	}
	in = out.Request
	in.Confirmed = true
	req.WorkflowID = out.WorkflowID
	reject := func(want apperr.Kind) {
		t.Helper()
		approval, err := planner.Confirm(t.Context(), f.issue, in, req)
		if e, ok := apperr.As(err); !ok || e.Kind != want || approval != nil || f.saved.ID != "" {
			t.Fatalf("invalid confirmation accepted or saved: %v %+v", err, approval)
		}
	}
	in.AI = true
	reject(apperr.Invalid)
	in.AI = false
	req.TriggerUserID = 4
	reject(apperr.Conflict)
	req.TriggerUserID = 3
	f.assets.Fingerprint = "new role prompt"
	reject(apperr.Conflict)
	f.assets.Fingerprint = "first"
	f.check.Blocker = "provider unavailable"
	reject(apperr.Conflict)
	f.check = domain.SOPRunPreflight{}
	approval, err := planner.Confirm(t.Context(), f.issue, in, req)
	if err != nil || !approval.MatchesIssue(f.issue) || !strings.Contains(approval.Clarification, in.Acceptance) {
		t.Fatalf("reviewed plan was rejected: %v", err)
	}
	if f.saved.Shared || f.saved.Status != "draft" || len(f.saved.Nodes) != 5 {
		t.Fatal("invalid draft")
	}
	for _, index := range []int{1, 4} {
		node := f.saved.Nodes[index]
		if node.Type != "approval" || node.Approvers == nil || !slices.Equal(node.Approvers.Roles, []string{domain.ApproverRoleResponsible}) {
			t.Fatal("missing human review")
		}
	}
	execution := domain.TelemetryContext{ResponsibleUserID: 3}
	if !approval.MatchesExecution(f.saved, nil, execution) || approval.MatchesExecution(f.saved, []domain.RepositoryContext{{RepositoryID: "extra"}}, execution) {
		t.Fatal("reviewed scope changed")
	}
	f.issue.UpdatedAt = time.Now()
	f.saved.Revision++
	if approval.MatchesIssue(f.issue) || approval.MatchesExecution(f.saved, nil, execution) {
		t.Fatal("stale approval still valid")
	}
}

func TestPreviewScopeCannotPromoteReferencesOrChangeIssue(t *testing.T) {
	f, planner, in := newPlanFixture()
	f.issue.RepositoryIDs = []string{"main", "other"}
	f.issue.ReferenceRepositoryIDs = []string{"reference"}
	f.issue.RepositoryBranches = map[string]string{"main": "fix-one", "other": "fix-two"}
	for _, ids := range [][]string{{"reference"}, {"unknown"}, {"main", "main"}} {
		in.RepositoryIDs = &ids
		out, err := planner.Plan(t.Context(), f.issue, in, Dispatch{})
		if err != nil || out.Check.Blocker == "" || out.Request.Digest != "" {
			t.Fatalf("unauthorized selection %v accepted: %v %+v", ids, err, out.Check)
		}
	}
	scoped, err := ScopeRepositories(f.issue, f.issue.RepositoryIDs, []string{"other"})
	if err != nil || !slices.Equal(scoped.RepositoryIDs, []string{"other"}) || !slices.Equal(scoped.ReferenceRepositoryIDs, []string{"reference"}) || !scoped.SkipDefaultRepository || len(scoped.RepositoryBranches) != 1 || scoped.RepositoryBranches["other"] != "fix-two" {
		t.Fatalf("unexpected scoped checkout: %v %+v", err, scoped)
	}
	if len(f.issue.RepositoryIDs) != 2 || f.issue.RepositoryBranches["main"] != "fix-one" {
		t.Fatal("preview altered saved issue")
	}
}

func TestSquadRejectsStaleOrChangedAssignment(t *testing.T) {
	f, planner, in := newPlanFixture()
	in.Squad = true
	req := Dispatch{TriggerUserID: 3, Language: string(locale.English)}
	out, err := planner.Plan(t.Context(), f.issue, in, req)
	if err != nil || out.Request.Digest == "" || out.Draft != nil {
		t.Fatalf("could not preview squad: %v %+v", err, out.Check)
	}
	in = out.Request
	in.Confirmed = true
	squad := domain.Squad{ProjectID: "p", IssueID: "i"}
	members := domain.SquadMembers{ActorID: 3, Users: map[int64]string{3: "owner"}, Agents: map[string]string{"build": "Developer", "test": "QA"}}
	assemble := func(revision int64) (string, error) {
		return planner.Assemble(t.Context(), f.issue, &squad, members, &revision, in, locale.English)
	}
	if _, err := assemble(1); err != domain.ErrSquadConflict {
		t.Fatalf("accepted stale squad: %v", err)
	}
	in.TestRole = "build"
	if _, err := assemble(0); err != domain.ErrSquadConflict || len(squad.Tasks) != 0 || len(squad.Messages) != 0 {
		t.Fatalf("accepted or partially applied unreviewed task: %v", err)
	}
	in.TestRole = "test"
	first, err := assemble(0)
	if err != nil || len(squad.Tasks) != 3 || first != squad.Tasks[0].ID || squad.Tasks[0].Status != "running" || squad.Tasks[1].Status != "blocked" || f.saved.ID != "" {
		t.Fatalf("invalid assembly: %v %+v", err, squad)
	}
}
