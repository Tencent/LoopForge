package engine

import (
	"cmp"
	"fmt"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
)

// CanOperateRunRunner authorizes the person making this decision, independently
// of the identities that own the run and its credentials. A later grant cannot
// turn a previously private run into a shared one.
func (e *Engine) CanOperateRunRunner(run domain.Run, actor int64) bool {
	ec := run.ExecutionContext
	if ec.PrivateRunnerOwnerID != 0 && ec.PrivateRunnerOwnerID != actor {
		return false
	}
	id := ec.ExecutionRunnerID
	if id == "" {
		id = e.defaultExecutionRunner(run)
	}
	if id == "" {
		return ec.PrivateRunnerOwnerID == 0
	}
	machine, ok := e.repo.Runner(id)
	if !ok {
		return false
	}
	if machine.OwnerUserID == 0 {
		return ec.PrivateRunnerOwnerID == 0
	}
	if ec.PrivateRunnerOwnerID != 0 && ec.PrivateRunnerOwnerID != machine.OwnerUserID {
		return false
	}
	return e.repo.CanUseConversationRunner(machine, ec.ProjectID, actor)
}

// Check the intersection of the machine grant and the approval rule. Optional
// paths are warnings, not blockers. Keep the runtime checks for later changes.
func (e *Engine) checkRunnerApprovers(wf domain.WorkflowDefinition, ec domain.TelemetryContext, warnings *[]string) error {
	if ec.ExecutionRunnerID == "" || ec.ProjectID == "" || ec.IsEvolutionReplay() {
		return nil
	}
	machine, ok := e.repo.Runner(ec.ExecutionRunnerID)
	if !ok || machine.OwnerUserID == 0 || (ec.PrivateRunnerOwnerID == 0 && machine.SharedWithProject(ec.ProjectID)) {
		return nil
	}
	project, ok := e.repo.Project(ec.ProjectID)
	if !ok {
		return apperr.New(apperr.Forbidden, repo.ErrRunnerProjectDenied.Error())
	}
	var candidates []int64
	var admins map[int64]bool
	load := func() {
		admins = map[int64]bool{}
		ids := []int64{project.OwnerID}
		for _, member := range project.Members {
			ids = append(ids, member.UserID)
		}
		for _, id := range ids {
			if ec.PrivateRunnerOwnerID != 0 && id != ec.PrivateRunnerOwnerID {
				continue
			}
			if !project.HasWritableMember(id) || !e.repo.CanUseConversationRunner(machine, project.ID, id) {
				continue
			}
			if u, found := e.repo.User(id); found && !u.Disabled() {
				candidates = append(candidates, id)
				admins[id] = e.repo.IsPlatformAdmin(u.LoginName)
			}
		}
	}
	lang := locale.Language(ec.Language)
	var visit func(domain.WorkflowDefinition, bool, int) error
	visited := map[string]bool{}
	visit = func(graph domain.WorkflowDefinition, required bool, depth int) error {
		if depth > maxSOPNesting || visited[graph.ID] {
			return nil
		}
		visited[graph.ID] = true
		defer delete(visited, graph.ID)
		unconditional := unconditionalSOPSteps(graph)
		for _, node := range graph.Nodes {
			mandatory := required && unconditional[node.ID]
			if node.Type == "sop" {
				if child, found := e.repo.Workflow(node.SOPWorkflowID); found && nestedLOOPVisible(child, ec.ProjectID) {
					if err := visit(child, mandatory, depth+1); err != nil {
						return err
					}
				}
				continue
			}
			if node.Type != "approval" || node.Approvers.Empty() {
				continue
			}
			if admins == nil {
				load()
			}
			allowed := false
			for _, id := range candidates {
				if admins[id] || node.Approvers.Allows(id, project, ec.ResponsibleUserID) {
					allowed = true
					break
				}
			}
			if allowed {
				continue
			}
			message := fmt.Sprintf(lang.Text("「%s」没有可使用当前执行机器的审批人，请调整审批人、共享范围或切换执行机器", "No approver for %q can use this runner. Change the approvers, sharing or runner."), cmp.Or(node.Name, node.ID))
			if mandatory {
				return apperr.New(apperr.Conflict, message)
			}
			if warnings != nil {
				*warnings = append(*warnings, message)
			}
		}
		return nil
	}
	return visit(wf, true, 0)
}
