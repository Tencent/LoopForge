package httpapi

import (
	"slices"

	"agentflow/internal/application/delivery"
	"agentflow/internal/domain"
)

type squadHandoffPreview struct {
	domain.SquadHandoff
	Digest string `json:"digest"`
}

// Only a signed-in writer in the squad can delegate. Bind the review to
// the displayed actor, scope and role revision, including changes outside
// squad revision tracking. This is a freshness check, not an access token.
func (v squadView) previewHandoffs(issue domain.Issue, project domain.Project, m domain.SquadMembers) map[string]squadHandoffPreview {
	if !v.AutoHandoff || !v.CanWrite || !slices.Contains(v.UserIDs, v.ActorID) ||
		project.ArchivedAt != nil || issue.ExecutionBlockedReason() != "" {
		return nil
	}
	options := v.Squad.Handoffs(m.Agents)
	if len(options) == 0 {
		return nil
	}
	byID := make(map[string]*domain.SquadTask, len(v.Tasks))
	for i := range v.Tasks {
		byID[v.Tasks[i].ID] = &v.Tasks[i]
	}
	out := make(map[string]squadHandoffPreview, len(options))
	scope := delivery.Digest(issue.ID, issue.UpdatedAt, issue.RepositoryID, issue.RepositoryIDs, issue.ReferenceRepositoryIDs, issue.SkipDefaultRepository, issue.ExecutionRunnerID,
		project.ID, project.DefaultRepositoryID, project.UpdatedAt, v.ActorID)
	for id, next := range options {
		// The request still carries the squad revision for the optimistic
		// write. Keep the preview stable across unrelated chat messages.
		result, target := byID[id], byID[next.TaskID]
		out[id] = squadHandoffPreview{SquadHandoff: next, Digest: delivery.Digest(
			scope, id, result.RunID, result.AgentID, result.UserID, result.Output, result.Artifacts,
			next, target.Title, target.Description, target.DependsOn,
			target.AgentID, m.Agents[target.AgentID], v.roleUpdates[target.AgentID],
		)}
	}
	return out
}
