package repo

import (
	"errors"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// An unverified timer or dependency may use an all-writers machine, never
// a member's personal grant. A trigger does not change the credential owner.
func runnerAllowsDispatch(m domain.Runner, p domain.Project, ec domain.TelemetryContext) bool {
	if !writableRunnerProject(p, ec.ProjectID, ec.ResponsibleUserID) || !p.HasWritableMember(m.OwnerUserID) {
		return false
	}
	if _, limited := m.ProjectMemberGrants[p.ID]; limited && (ec.UnattributedDispatch ||
		((ec.ScheduleJobID != "" || ec.SharedScheduleID != "" || ec.IsEvolutionReplay()) && ec.RunnerTriggerUserID <= 0)) {
		return false
	}
	for _, id := range []int64{ec.ResponsibleUserID, ec.DelegatedByUserID, ec.RunnerTriggerUserID} {
		if id != 0 && (!p.HasWritableMember(id) || !m.GrantsRunnerUse(p.ID, id)) {
			return false
		}
	}
	return true
}

// Private access is frozen on an interactive LOOP or a personal chat workspace.
// Merely being the assigned user of a scheduled job does not confer it.
func runnerAllowsRun(m domain.Runner, p domain.Project, run domain.Run) bool {
	ec := run.ExecutionContext
	if ec.ResponsibleUserID <= 0 || (ec.ExecutionRunnerID != "" && ec.ExecutionRunnerID != m.ID) {
		return false
	}
	if ec.ProjectID == "" {
		return ec.ResponsibleUserID == m.OwnerUserID && ec.DelegatedByUserID == 0
	}
	if !writableRunnerProject(p, ec.ProjectID, ec.ResponsibleUserID) {
		return false
	}
	if ec.PrivateRunnerOwnerID != 0 || (run.IsWorkspace() && m.OwnerUserID == ec.ResponsibleUserID && ec.ScheduleJobID == "" && ec.SharedScheduleID == "") {
		return ec.ResponsibleUserID == m.OwnerUserID && (ec.PrivateRunnerOwnerID == 0 || ec.PrivateRunnerOwnerID == m.OwnerUserID) &&
			ec.DelegatedByUserID == 0 && !ec.UnattributedDispatch && ec.RunnerTriggerUserID == 0 && ec.ScheduleJobID == "" && ec.SharedScheduleID == "" && !ec.IsEvolutionReplay()
	}
	return runnerAllowsDispatch(m, p, ec)
}

func (r *RunnersRepo) CanExecuteRunnerRun(m domain.Runner, run domain.Run) bool {
	project, _ := r.writableRunnerProject(run.ExecutionContext.ProjectID, run.ExecutionContext.ResponsibleUserID)
	return runnerAllowsRun(m, project, run)
}

// Recheck under the same transaction as the lease transition. A denial
// finishes the queued task so it cannot block later work or be handed out.
func (r *RunnersRepo) rejectRevokedTask(tx *gorm.DB, task domain.RunnerTask, runnerID string, now time.Time) (bool, error) {
	if task.RunID == "" || task.Action == domain.RunnerTaskActionCleanupRun {
		return false, nil
	}
	machine, err := r.lockRunner(tx, runnerID)
	if err != nil {
		return false, err
	}
	if machine.OwnerUserID == nil || *machine.OwnerUserID == 0 {
		return false, nil
	}
	run, err := runHeaderInTx(tx, task.RunID)
	if err != nil {
		return false, err
	}
	var p domain.Project
	if run.ExecutionContext.ProjectID != "" {
		p, err = r.projects.projectWithMembersInTx(tx, run.ExecutionContext.ProjectID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return false, err
		}
	}
	if run.ID != "" && runnerAllowsRun(runnerFromRow(machine), p, run) {
		return false, nil
	}
	task.Status = domain.RunnerTaskFailed
	task.Error = ErrRunnerProjectDenied.Error()
	task.CompletedAt = &now
	task.LeaseOwner, task.LeaseUntil, task.UpdatedAt = "", nil, now
	scrubRunnerTaskCredentials(&task)
	return true, tx.Model(&runnerTaskRow{}).Where("id = ?", task.ID).Updates(runnerTaskRowValues(task)).Error
}
