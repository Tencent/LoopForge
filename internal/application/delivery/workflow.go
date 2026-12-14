package delivery

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// A recommendation is a choice among visible catalog entries or a bounded
// draft. Nobody can supply a workflow body through the planning request.
func (p Planner) selectWorkflow(ctx context.Context, issue domain.Issue, project domain.Project, in Request, req Dispatch) (Preview, error) {
	var result Preview
	lang := locale.Language(req.Language)
	flows := p.Catalog.Workflows()
	history, err := p.Catalog.Outcomes(ctx, issue.ProjectID)
	if err != nil {
		return result, err
	}
	text := in.Goal + " " + issue.Title + " " + truncateRunes(issue.Description, 1024) + " " + in.Acceptance
	risks := map[string]bool{}
	for _, f := range p.Catalog.EvoFindings(issue.ProjectID, domain.EvoFindingOpen, domain.EvoFindingProposed) {
		if f.AssetKind == domain.EvoAssetAgent && f.ProjectID == issue.ProjectID {
			risks[f.AssetID] = true
		}
	}
	result.Choices = reusableIssueLoops(issue, project, text, flows, history, risks, lang)
	roles, build, test := issuePlannerRoles(issue.ProjectID, text, p.Catalog.Agents(), risks)
	if len(roles) == 0 {
		// With no role slots available there is nothing for a model to
		// assign. An existing template can still run on its own.
		if in.Squad || in.Generate || len(result.Choices) == 0 {
			return result, apperr.New(apperr.Conflict, "请先为项目添加可用的 Agent 角色").With("code", "starter_roles_required")
		}
		in.AI = false
	}
	result.Source = "rules"
	if in.AI {
		in.AI = false
		result.Source = "fallback"
		if p.suggestIssuePlan(ctx, req.TriggerUserID, issue, project, roles, result.Choices, &in) {
			result.Source = "model"
		}
	}
	if in.Squad {
		in.Generate = true
	}
	result.Roles = roles
	var selected *domain.WorkflowDefinition
	if in.WorkflowID == "" && len(result.Choices) > 0 {
		choice := result.Choices[0]
		// Unrelated public templates should not silently replace an unbound
		// requirement. Prefer a project-private plan when roles are available.
		if !choice.Bound && len(choice.Matched) == 0 && choice.Success == 0 && len(roles) > 0 {
			in.Generate = true
		}
		in.WorkflowID = choice.ID
	}
	if in.WorkflowID != "" {
		if !slices.ContainsFunc(result.Choices, func(v Choice) bool { return v.ID == in.WorkflowID }) {
			return result, apperr.New(apperr.Conflict, "所选 LOOP 不可用，请重新规划")
		}
		for i := range flows {
			if flows[i].ID == in.WorkflowID {
				selected = &flows[i]
				break
			}
		}
	}
	if selected == nil {
		in.Generate = true
	}
	if in.Generate {
		in.BuildRole = cmp.Or(in.BuildRole, build)
		in.TestRole = cmp.Or(in.TestRole, test)
		if in.DesignRole == "" && designRequired(issue, in) {
			in.DesignRole = in.BuildRole
			for _, r := range roles {
				if !r.Risk && loopMatches(r.Name+" "+r.summary, loopTopics[8]...) {
					in.DesignRole = r.ID
					break
				}
			}
		}
		flow, err := generateIssueLoop(issue, in, roles, selected, lang)
		if err != nil {
			return result, apperr.New(apperr.Conflict, err.Error())
		}
		if !in.Squad && slices.ContainsFunc(flows, func(w domain.WorkflowDefinition) bool { return w.ID == flow.ID }) {
			return result, apperr.New(apperr.Conflict, "已存在相同的规划，请选择已有 LOOP")
		}
		if err := p.validateDraft(flow); err != nil {
			return result, apperr.New(apperr.Conflict, err.Error())
		}
		result.Draft = &flow
		selected = &flow
	} else {
		in.BuildRole, in.TestRole, in.DesignRole = "", "", ""
	}
	result.flow = *selected
	result.Name = selected.LocalizedTemplate(lang).Name
	result.WorkflowID = selected.ID
	result.Request = in
	return result, nil
}

func (p Planner) validateDraft(flow domain.WorkflowDefinition) error {
	if err := p.Catalog.ValidateWorkflowAgentScopes(flow); err != nil {
		return err
	}
	if err := domain.ValidateWorkflowRejectTargets(flow); err != nil {
		return err
	}
	return p.Catalog.ValidateRouting(flow)
}

// This draft can contain only authorized role references, success edges and
// mandatory human acceptance. Free-form issue text is always input data, never
// interpreted as script, tool binding, approval policy or shell command.
func generateIssueLoop(issue domain.Issue, in Request, roles []Role, base *domain.WorkflowDefinition, lang locale.Language) (domain.WorkflowDefinition, error) {
	flow := domain.WorkflowDefinition{
		ProjectID: issue.ProjectID, Name: lang.Text("交付 · ", "Delivery · ") + truncateRunes(issue.Title, 80),
		Version: 1, Status: "draft", AutoSelectSandbox: true,
		Description: lang.Text("按需求目标执行，逐项验证后由执行责任人验收。", "Implement the goal, verify the criteria and request acceptance from the responsible user."),
	}
	add := func(n domain.WorkflowNode) {
		i := len(flow.Nodes)
		n.Position = domain.Position{X: 80 + float64(i)*280, Y: 100}
		n.MaxAttempts = 1
		if i > 0 {
			flow.Edges = append(flow.Edges, domain.WorkflowEdge{ID: "to-" + n.ID, Source: flow.Nodes[i-1].ID, Target: n.ID, When: "success"})
		}
		flow.Nodes = append(flow.Nodes, n)
	}
	if len(roles) == 0 {
		if base == nil || in.DesignRole != "" || in.BuildRole != "" || in.TestRole != "" {
			return flow, fmt.Errorf("请先为项目创建角色，或选择可复用的 LOOP")
		}
		add(domain.WorkflowNode{ID: "deliver", Type: "sop", Name: base.LocalizedTemplate(lang).Name, SOPWorkflowID: base.ID})
		add(domain.WorkflowNode{ID: "verify", Type: "approval", Name: lang.Text("核验测试与交付证据", "Check test evidence"), TaskPrompt: lang.Text("对照运行输入中的验收条件逐条核实交付物和测试结果。", "Verify the deliverables and test evidence against each acceptance criterion.")})
	} else {
		allowed := func(id string) bool { return slices.ContainsFunc(roles, func(a Role) bool { return a.ID == id }) }
		if !allowed(in.BuildRole) || !allowed(in.TestRole) || (in.DesignRole != "" && !allowed(in.DesignRole)) {
			return flow, fmt.Errorf("只能选择当前项目可用的角色")
		}
		if in.DesignRole != "" || designRequired(issue, in) {
			add(domain.WorkflowNode{ID: "design", Type: "agent", AgentID: cmp.Or(in.DesignRole, in.BuildRole), Name: lang.Text("设计与风险分析", "Design and risk analysis"), MetricStage: "clarification", NodePrompt: lang.Text("先只读分析影响范围、回滚条件和验证方案，列出需人工决策的风险。", "Analyze impact, rollback and verification without changes. List decisions for review.")})
			add(domain.WorkflowNode{ID: "review", Type: "approval", Name: lang.Text("确认变更范围", "Review change scope"), TaskPrompt: lang.Text("核对影响范围、权限与回滚方案后再批准实施。", "Verify scope, permissions and rollback before implementation."), Approvers: &domain.NodeApprovers{Roles: []string{domain.ApproverRoleResponsible}}})
		}
		add(domain.WorkflowNode{ID: "deliver", Type: "agent", Name: lang.Text("完成交付目标", "Implement the goal"), AgentID: in.BuildRole, MetricStage: "development", NodePrompt: lang.Text("按运行输入中的目标和验收条件执行，只修改获准的范围，记录交付物及改动。", "Implement the requested goal in the approved scope. Document changes and outputs.")})
		add(domain.WorkflowNode{ID: "verify", Type: "agent", Name: lang.Text("验证验收条件", "Verify acceptance criteria"), AgentID: in.TestRole, MetricStage: "testing", NodePrompt: lang.Text("逐项验证输入的验收条件。运行适用的项目测试，给出每项的证据、失败原因和未验证项，禁止虚报通过。", "Verify each criterion with applicable project tests. Report evidence, failures and unverified items.")})
	}
	add(domain.WorkflowNode{ID: "accept", Type: "approval", Name: lang.Text("人工验收", "Human acceptance"), TaskPrompt: lang.Text("逐项核对验收标准、交付物与测试证据。未达标时退回实施步骤。", "Check the acceptance criteria and test evidence. Return incomplete work to implementation."), Approvers: &domain.NodeApprovers{Roles: []string{domain.ApproverRoleResponsible}}, RejectTo: "deliver", MaxReworks: 2})
	flow.ID = "plan-" + Digest(issue.ID, flow)[:24]
	return flow, nil
}
