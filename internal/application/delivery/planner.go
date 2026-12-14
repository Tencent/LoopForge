package delivery

import (
	"context"
	"slices"
	"strings"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

type Repository struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Reference bool   `json:"reference,omitempty"`
}

type Preview struct {
	ExecutorSetup bool                       `json:"executorSetup,omitempty"`
	Source        string                     `json:"source"`
	SquadRevision int64                      `json:"squadRevision"`
	Request       Request                    `json:"request"`
	Choices       []Choice                   `json:"choices"`
	Roles         []Role                     `json:"roles"`
	Repositories  []Repository               `json:"repositories"`
	WorkflowID    string                     `json:"workflowId"`
	Name          string                     `json:"name"`
	Assets        domain.SOPPlanAssets       `json:"assets"`
	Check         domain.SOPRunPreflight     `json:"check"`
	Draft         *domain.WorkflowDefinition `json:"draft,omitempty"`
	flow          domain.WorkflowDefinition
	scope         string
}

// Plan builds the preview without persisting drafts or launching work.
func (p Planner) Plan(ctx context.Context, issue domain.Issue, in Request, req Dispatch) (Preview, error) {
	var result Preview
	in.Goal = strings.TrimSpace(in.Goal)
	in.Acceptance = strings.TrimSpace(in.Acceptance)
	in.Confirmed = false
	in.Digest = ""
	if in.Goal == "" || in.Acceptance == "" || len(in.Goal) > 4096 || len(in.Acceptance) > 8192 {
		return result, apperr.New(apperr.Invalid, "请填写交付目标和验收标准，分别不超过 4096 和 8192 字节")
	}
	lang := locale.Language(req.Language)
	project, ok := p.Catalog.Project(issue.ProjectID)
	if !ok || issue.ProjectID == "" {
		return result, apperr.New(apperr.Conflict, "找不到需求所属项目")
	}
	result, err := p.selectWorkflow(ctx, issue, project, in, req)
	if err != nil {
		return result, err
	}
	in, req.WorkflowID = result.Request, result.WorkflowID
	// Present every originally authorized repository to allow narrowing. A
	// reference checkout can never be promoted by a request from the browser.
	allowed := p.Catalog.IssueRepositoryIDs(issue)
	for _, id := range slices.Concat(allowed, issue.ReferenceRepositoryIDs) {
		r, ok := p.Catalog.Repository(id)
		if !ok || r.ProjectID != issue.ProjectID {
			return result, apperr.New(apperr.Conflict, "关联仓库不可用，请先编辑需求")
		}
		result.Repositories = append(result.Repositories, Repository{id, r.Name, slices.Contains(issue.ReferenceRepositoryIDs, id)})
	}
	if in.RepositoryIDs == nil {
		ids := append([]string{}, allowed...)
		in.RepositoryIDs = &ids
	} else {
		ids := slices.Clone(*in.RepositoryIDs)
		in.RepositoryIDs = &ids
	}
	result.Request = in
	block := func(reason string) (Preview, error) {
		result.Check.Blocker = reason
		return result, nil
	}
	if issue.Clarification.Status == domain.ClarificationAnalyzing || (SyncedForClarification(issue) && issue.Clarification.Status == domain.ClarificationReady && issue.Clarification.WriteBackStatus == "pending") {
		return block("请先完成并确认需求澄清")
	}
	if in.Squad {
		return p.previewSquad(ctx, issue, project, result, req)
	}
	current, uid, err := p.Resolution.LoadForDispatch(issue.ID, lang)
	if err != nil {
		return block(err.Error())
	}
	if current.ID != issue.ID || current.ProjectID != issue.ProjectID || !current.UpdatedAt.Equal(issue.UpdatedAt) {
		return block("需求已变化，请重新规划")
	}
	scoped, err := ScopeRepositories(current, p.Catalog.IssueRepositoryIDs(current), *in.RepositoryIDs)
	if err != nil {
		return block(err.Error())
	}
	req.PreviewDraft = result.Draft
	repositories, execution, err := p.Resolution.Resolve(req, scoped, uid)
	if err != nil {
		return block(err.Error())
	}
	if !p.check(ctx, &result, issue.ProjectID, repositories, execution, req) {
		return result, nil
	}
	result.scope = Digest(repositories, execution)
	result.Request.Digest = Digest(in, issue.ID, issue.UpdatedAt, req.TriggerUserID, result.reviewRoles(), result.scope, result.Assets.Fingerprint, result.Check)
	return result, nil
}

// A blocked preview must never carry a confirmable digest.
func (p Planner) check(ctx context.Context, result *Preview, projectID string, repositories []domain.RepositoryContext, execution domain.TelemetryContext, req Dispatch) bool {
	var err error
	block := func(reason string) bool { result.Check.Blocker = reason; return false }
	result.Assets, err = p.Preflight.DescribeSOPAssets(result.flow, projectID, execution.ResponsibleUserID)
	if err != nil {
		return block(err.Error())
	}
	result.Check, err = p.Preflight.PreflightSOPDefinition(ctx, result.flow, repositories, execution)
	if err != nil {
		return block(err.Error())
	}
	for _, ex := range result.Check.Executors {
		if !ex.Configured {
			result.ExecutorSetup = req.TriggerUserID > 0 && req.TriggerUserID == execution.ResponsibleUserID
			return block(missingPlanExecutor(locale.Language(req.Language), ex.Name, result.ExecutorSetup))
		}
	}
	for _, check := range result.Check.RequirementChecks {
		if check.Status == "missing" {
			return block("请先配置流程需要的 " + check.Key)
		}
	}
	return result.Check.Blocker == ""
}

// SyncedForClarification covers the providers that can receive a clarification
// comment. Field updates use a separate connector capability.
func SyncedForClarification(issue domain.Issue) bool {
	return issue.ExternalRef != nil && (issue.Source == "gongfeng" || issue.Source == "tapd")
}

// Narrow the run copy only. Never persist a one-off choice as a project
// default, drop read-only references, or carry an unselected branch over.
func ScopeRepositories(issue domain.Issue, authorized, requested []string) (domain.Issue, error) {
	branches := make(map[string]string)
	var ids []string
	for _, id := range authorized {
		if slices.Contains(requested, id) {
			ids = append(ids, id)
			if b := issue.WorkBranchForRepository(id); b != "" {
				branches[id] = b
			}
		}
	}
	if len(ids) != len(requested) {
		return issue, apperr.New(apperr.Invalid, "执行范围只能包含当前需求已授权的开发仓库")
	}
	issue.RepositoryIDs = ids
	issue.RepositoryID = ""
	issue.BaseBranch = ""
	issue.RepositoryBranches = branches
	issue.SkipDefaultRepository = true
	return issue, nil
}

// Feedback can change after preview without changing a role definition.
func (p Preview) reviewRoles() []string {
	var ids []string
	for _, r := range p.Roles {
		if r.Risk && slices.ContainsFunc(p.flow.Nodes, func(n domain.WorkflowNode) bool { return n.AgentID == r.ID }) {
			ids = append(ids, r.ID)
		}
	}
	slices.Sort(ids)
	return ids
}

func missingPlanExecutor(lang locale.Language, name string, personal bool) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = lang.Text("默认模型", "a default model")
	}
	if personal {
		return lang.Text("当前执行环境无法使用"+name+"。请在个人配置中检查模型和执行机器，然后重新预览。", "This environment cannot use "+name+". Check the model and runner in Personal settings, then preview again.")
	}
	return lang.Text("执行人尚未配置可用的"+name+"。请联系执行人检查模型和执行机器，然后重新预览。", "The assignee needs to configure "+name+". Ask them to check their model and runner, then preview again.")
}
