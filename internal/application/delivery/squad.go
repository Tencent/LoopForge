package delivery

import (
	"context"
	"fmt"
	"slices"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// Squad plans reuse the planner's role choices. They run single-role jobs,
// with a project member accepting each handoff, never a parallel LOOP.
func (p Planner) previewSquad(ctx context.Context, issue domain.Issue, project domain.Project, result Preview, req Dispatch) (Preview, error) {
	in := result.Request
	block := func(reason string) (Preview, error) { result.Check.Blocker = reason; return result, nil }
	if req.TriggerUserID <= 0 {
		return block("请登录有项目编辑权限的账号后组队")
	}
	if !slices.Equal(p.Catalog.IssueRepositoryIDs(issue), *in.RepositoryIDs) {
		return block("小队沿用需求已授权的仓库，请先在需求中调整范围")
	}
	if cause := issue.ExecutionBlockedReason(); cause != "" {
		return block(cause)
	}
	if cause := domain.IssuePrerequisitesBlockedReason(p.Catalog.UnmetIssuePrerequisites(issue), locale.Language(req.Language)); cause != "" {
		return block(cause)
	}
	snapshot, err := p.Catalog.Squad(ctx, issue.ProjectID, issue.ID)
	if err != nil {
		return result, err
	}
	result.SquadRevision = snapshot.Revision
	for _, t := range snapshot.Tasks {
		if !t.Question && t.Status != "done" {
			return block("小队已有未完成的分工，请进入群聊继续，避免重复执行")
		}
	}
	// Remove LOOP-specific gates. The squad's own task graph enforces a
	// review between successive agents, including before the final handoff.
	flow := result.flow
	flow.Nodes = nil
	flow.Edges = nil
	for _, node := range result.flow.Nodes {
		if node.Type != "agent" {
			continue
		}
		if i := len(flow.Nodes); i > 0 {
			flow.Edges = append(flow.Edges, domain.WorkflowEdge{ID: "to-" + node.ID, Source: flow.Nodes[i-1].ID, Target: node.ID, When: "success"})
		}
		if len(node.NodePrompt)+len(in.Goal)+len(in.Acceptance)+2 > 12<<10 {
			return block("请缩短交付目标或验收标准，分工说明最多 12 KB")
		}
		flow.Nodes = append(flow.Nodes, node)
	}
	result.flow = flow
	result.Draft = nil
	result.Name = locale.Language(req.Language).Text("小队分工", "Squad assignments")
	repositories, err := p.Resolution.SquadRepositories(issue)
	if err != nil {
		return block(err.Error())
	}
	ec := domain.TelemetryContext{ProjectID: project.ID, Language: req.Language, ResponsibleUserID: req.TriggerUserID, IssueRunnerID: issue.ExecutionRunnerID}
	if !p.check(ctx, &result, project.ID, repositories, ec, req) {
		return result, nil
	}
	result.Request.Digest = Digest(in, issue.ID, issue.UpdatedAt, req.TriggerUserID, snapshot.Revision, result.reviewRoles(), result.Assets.Fingerprint, repositories, result.Check)
	return result, nil
}

// Assemble builds all assignments and reserves the first launch on a local
// copy. The caller must commit this copy with the original revision before
// launching a worker. A failed assignment leaves the caller's squad intact.
func (p Planner) Assemble(ctx context.Context, issue domain.Issue, squad *domain.Squad, m domain.SquadMembers, revision *int64, in Request, lang locale.Language) (string, error) {
	if in.AI || !in.Squad || !in.Confirmed || in.Digest == "" {
		return "", apperr.New(apperr.Invalid, "请先预览并确认小队分工")
	}
	if revision == nil || *revision != squad.Revision {
		return "", domain.ErrSquadConflict
	}
	req := Dispatch{TriggerUserID: m.ActorID, Language: string(lang)}
	plan, err := p.Plan(ctx, issue, in, req)
	if err != nil {
		return "", err
	}
	if plan.Request.Digest != in.Digest || plan.Check.Blocker != "" || plan.SquadRevision != squad.Revision {
		return "", domain.ErrSquadConflict
	}
	s := *squad
	s.Tasks = slices.Clone(squad.Tasks)
	s.Messages = slices.Clone(squad.Messages)
	now := time.Now().UTC()
	team := slices.Clone(s.AgentIDs)
	for _, n := range plan.flow.Nodes {
		if !slices.Contains(team, n.AgentID) {
			team = append(team, n.AgentID)
		}
	}
	if _, err := s.Apply(domain.SquadAction{Action: "team", Revision: revision, UserIDs: slices.Clone(s.UserIDs), AgentIDs: team}, m, now); err != nil {
		return "", err
	}
	var first string
	var dependency []string
	for _, n := range plan.flow.Nodes {
		description := fmt.Sprintf("%s\n%s\n%s", n.NodePrompt, plan.Request.Goal, plan.Request.Acceptance)
		_, err := s.Apply(domain.SquadAction{Action: "task", Revision: revision, AgentID: n.AgentID, Title: n.Name, Description: description, DependsOn: dependency}, m, now)
		if err != nil {
			return "", err
		}
		id := s.Tasks[len(s.Tasks)-1].ID
		if first == "" {
			first = id
		}
		dependency = []string{id}
	}
	launch, err := s.Apply(domain.SquadAction{Action: "start", Revision: revision, TaskID: first}, m, now)
	if err != nil {
		return "", err
	}
	*squad = s
	return launch, nil
}
