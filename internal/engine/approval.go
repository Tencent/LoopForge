package engine

import (
	"fmt"
	"log"
	"strings"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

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
