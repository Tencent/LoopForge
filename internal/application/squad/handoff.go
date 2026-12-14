package squad

import (
	"slices"
	"time"

	"agentflow/internal/application/delivery"
	"agentflow/internal/domain"
)

// Access is rebuilt for each request. A review digest is never a permission.
type Access struct {
	Issue       domain.Issue
	Project     domain.Project
	Members     domain.SquadMembers
	CanWrite    bool
	RoleUpdates map[string]time.Time
}

func (a Access) matches(s *domain.Squad) bool {
	return s != nil && s.ProjectID != "" && s.ProjectID == a.Project.ID && s.ProjectID == a.Issue.ProjectID && s.IssueID != "" && s.IssueID == a.Issue.ID
}

type Preview struct {
	domain.SquadHandoff
	Digest string `json:"digest"`
}

// Only a signed-in writer in the squad can delegate. Bind the review to
// the displayed actor, scope and role revision, including changes outside
// squad revision tracking. This is a freshness check, not an access token.
func (a Access) Previews(v *domain.Squad) map[string]Preview {
	issue, project, m := a.Issue, a.Project, a.Members
	if !a.matches(v) {
		return nil
	}
	if !v.AutoHandoff || !a.CanWrite || !slices.Contains(v.UserIDs, m.ActorID) ||
		project.ArchivedAt != nil || issue.ExecutionBlockedReason() != "" {
		return nil
	}
	options := v.Handoffs(m.Agents)
	if len(options) == 0 {
		return nil
	}
	byID := make(map[string]*domain.SquadTask, len(v.Tasks))
	for i := range v.Tasks {
		byID[v.Tasks[i].ID] = &v.Tasks[i]
	}
	out := make(map[string]Preview, len(options))
	scope := delivery.Digest(issue.ID, issue.UpdatedAt, issue.RepositoryID, issue.RepositoryIDs, issue.ReferenceRepositoryIDs, issue.SkipDefaultRepository, issue.ExecutionRunnerID,
		project.ID, project.DefaultRepositoryID, project.UpdatedAt, m.ActorID, v.UserIDs, v.AgentIDs)
	for id, next := range options {
		// The request still carries the squad revision for the optimistic
		// write. Keep the preview stable across unrelated chat messages.
		result, target := byID[id], byID[next.TaskID]
		out[id] = Preview{SquadHandoff: next, Digest: delivery.Digest(
			scope, id, result.RunID, result.AgentID, result.UserID, result.Output, result.Artifacts,
			next, target.Title, target.Description, target.DependsOn,
			target.AgentID, m.Agents[target.AgentID], a.RoleUpdates[target.AgentID],
		)}
	}
	return out
}
