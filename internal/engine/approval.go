package engine

import (
	"cmp"
	"fmt"
	"log"
	"strings"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

// validateRunApprovers rejects launching a LOOP in a project where any
// designated member cannot approve or no active writable member satisfies a
// restricted approval policy (for example, running a shared LOOP or a copy
// whose duties have no assignee in the target project), so a run never stalls
// on an unapprovable gate.
func (e *Engine) validateRunApprovers(wf domain.WorkflowDefinition, execution domain.TelemetryContext) error {
	if execution.IsEvolutionReplay() {
		return nil
	}
	projectID := strings.TrimSpace(execution.ProjectID)
	if projectID == "" && execution.IssueID != "" {
		if issue, ok := e.repo.Issue(execution.IssueID); ok {
			projectID = strings.TrimSpace(issue.ProjectID)
		}
	}
	if projectID == "" {
		projectID = strings.TrimSpace(wf.ProjectID)
	}
	var project domain.Project
	loaded := false
	seen := make(map[string]bool)
	var visit func(domain.WorkflowDefinition, int) error
	visit = func(current domain.WorkflowDefinition, depth int) error {
		if depth > maxSOPNesting || (current.ID != "" && seen[current.ID]) {
			return nil
		}
		if current.ID != "" {
			seen[current.ID] = true
		}
		for _, node := range current.Nodes {
			if node.Type == "approval" && node.Approval.Restricted() {
				if !loaded {
					if projectID != "" {
						project, _ = e.repo.Project(projectID)
					}
					loaded = true
				}
				step := cmp.Or(node.Name, node.ID)
				for _, userID := range node.Approval.UserIDs {
					if projectID == "" || !project.HasWritableMember(userID) {
						if current.ProjectID != "" && projectID != "" && current.ProjectID != projectID {
							return apperr.Newf(apperr.Invalid, "节点「%s」的指定审批人不是当前项目的 Owner 或可写成员，请先复制到本项目并重新选择审批人", step)
						}
						return apperr.Newf(apperr.Invalid, "节点「%s」的审批人必须是项目 Owner 或可写成员，请先更新审批配置", step)
					}
				}
				if projectID == "" || !e.projectHasActiveApprover(project, node.Approval) {
					if len(node.Approval.Duties) > 0 {
						return apperr.Newf(apperr.Invalid, "节点「%s」要求具备职责「%s」的审批人，当前项目暂无符合条件的可写成员，请先在项目成员中分配对应职责或调整审批配置", step, strings.Join(node.Approval.Duties, "、"))
					}
					return apperr.Newf(apperr.Invalid, "节点「%s」的指定审批人在当前项目中不可用，请先更新审批配置", step)
				}
			}
			if node.Type == "sop" {
				childID := strings.TrimSpace(node.SOPWorkflowID)
				if childID != "" && !seen[childID] {
					if child, ok := e.repo.Workflow(childID); ok {
						if err := visit(child, depth+1); err != nil {
							return err
						}
					}
				}
			}
		}
		return nil
	}
	return visit(wf, 0)
}

func (e *Engine) projectHasActiveApprover(project domain.Project, policy domain.ApprovalPolicy) bool {
	active := func(userID int64) bool {
		if userID <= 0 || !project.MatchesApprover(policy, userID) {
			return false
		}
		if user, found := e.repo.User(userID); found && user.Disabled() {
			return false
		}
		return true
	}
	if active(project.OwnerID) {
		return true
	}
	for _, member := range project.Members {
		if active(member.UserID) {
			return true
		}
	}
	return false
}

func (e *Engine) approvalIdentity(run domain.Run, nodeID string, userID int64) (*domain.ApprovalIdentity, error) {
	policy := run.ApprovalPolicy(nodeID)
	var project domain.Project
	if userID > 0 {
		projectID := run.ExecutionContext.ProjectID
		if projectID == "" {
			if issue, ok := e.repo.Issue(run.ExecutionContext.IssueID); ok {
				projectID = issue.ProjectID
			}
		}
		if projectID == "" {
			projectID = run.WorkflowSnapshot.ProjectID
		}
		project, _ = e.repo.Project(projectID)
	}
	if user, found := e.repo.User(userID); found && !user.Disabled() {
		if !policy.Restricted() || project.MatchesApprover(policy, userID) || e.repo.IsPlatformAdmin(user.LoginName) {
			name := strings.TrimSpace(user.ChineseName)
			if name == "" {
				name = user.LoginName
			}
			return &domain.ApprovalIdentity{UserID: userID, Name: name, Duties: project.MemberDuties(userID)}, nil
		}
	}
	if policy.Restricted() {
		return nil, apperr.New(apperr.Forbidden, "只有指定审批人或平台管理员可以处理此节点")
	}
	return nil, nil
}

func (e *Engine) approvalEvent(run *domain.Run, nodeID, kind, message string, actor *domain.ApprovalIdentity) {
	e.event(run, nodeID, kind, message)
	run.Events[len(run.Events)-1].Approver = actor
}

func (e *Engine) endRejectedApproval(runID string, req domain.RejectRequest, userID int64, expected ...NodeExpectation) error {
	run, err := e.settleRejectedApproval(runID, req, userID, expected...)
	if err != nil {
		return err
	}
	e.stopRunScheduler(runID)
	e.notifyRunControl(runID)
	if err := e.cancelRunnerTasksForRun(runID); err != nil {
		log.Printf("cancel rejected run %s runner tasks: %v", runID, err)
	}
	e.cancelLiveChildRuns(childRunIDs(run))
	e.publish(runID)
	return nil
}

func (e *Engine) settleRejectedApproval(runID string, req domain.RejectRequest, userID int64, expected ...NodeExpectation) (domain.Run, error) {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	r, ok := e.repo.RunState(runID)
	if !ok {
		return r, fmt.Errorf("run not found")
	}
	if e.executes() && e.workspaceBlocked(r) {
		return r, fmt.Errorf("run %s 的工作区绑定在 %s:%s，请在绑定实例上拒绝（或清理该 run 的 workspace 绑定后重试）", runID, r.WorkspaceHost, r.WorkspaceRoot)
	}
	if e.executes() {
		var err error
		r, err = e.acquireLease(r)
		if err != nil {
			return r, err
		}
		defer func() { _ = e.repo.ReleaseRunLease(runID, e.instanceID, r.Generation) }()
	}
	if err := checkNodeExpectation(r, expected); err != nil {
		return r, err
	}
	if err := forbidClosedGongfengIssue(e.repo, r); err != nil {
		return r, err
	}
	node := r.Nodes[req.NodeID]
	if !r.AcceptsApproval() || node == nil || node.Status != "waiting_approval" || node.RecoveryKind() != "" || node.AwaitingRetryDecision() {
		return r, apperr.New(apperr.Conflict, "节点已不在等待审批")
	}
	actor, err := e.approvalIdentity(r, req.NodeID, userID)
	if err != nil {
		return r, err
	}
	if req.TargetID != "" {
		return r, apperr.New(apperr.Invalid, "拒绝并结束时不能同时指定打回目标")
	}
	feedback := recordHumanContext(&r, req.NodeID, req.Reason, req.Context)
	message := "人工拒绝，本次运行已结束"
	if feedback != "" {
		message += "：" + feedback
	}
	now := time.Now().UTC()
	node.Status, node.Error, node.Activity, node.FinishedAt = "failed", message, "人工拒绝", now
	node.RecoveryState = domain.RunRecoveryNone
	for id, sibling := range r.Nodes {
		if id == req.NodeID || sibling == nil {
			continue
		}
		switch sibling.Status {
		case "pending", "running", "waiting_approval", "pending_input":
			sibling.Status, sibling.Activity, sibling.FinishedAt = "cancelled", "审批拒绝，运行已结束", now
			sibling.RecoveryState = domain.RunRecoveryNone
		}
	}
	r.Status = "failed"
	e.approvalEvent(&r, req.NodeID, "gate.rejected", message, actor)
	appendControlTelemetry(&r, req.NodeID, "gate.rejected", message)
	e.event(&r, "", "run.failed", "人工拒绝，本次运行已结束")
	return r, e.repo.PutRunAtRevision(r, r.Revision)
}
