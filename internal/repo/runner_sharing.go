package repo

import (
	"errors"
	"slices"
	"strings"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

var (
	ErrRunnerSharingOutdated = errors.New("该机器已设置成员范围，请刷新页面后再编辑共享")
	ErrRunnerShareForbidden  = errors.New("只有机器绑定人可以管理共享项目")
	ErrRunnerProjectDenied   = errors.New("执行机器未向该项目共享，或你没有该项目的执行权限")
)

func (r *RunnersRepo) lockRunner(tx *gorm.DB, id string) (runnerRow, error) {
	var row runnerRow
	err := r.locking(tx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, ErrRunnerNotFound
	}
	return row, err
}

func (r *RunnersRepo) writableRunnerProject(projectID string, userID int64) (domain.Project, bool) {
	if projectID == "" || userID <= 0 {
		return domain.Project{}, false
	}
	project, err := r.projects.projectWithMembersInTx(r.DB, projectID)
	return project, err == nil && writableRunnerProject(project, projectID, userID)
}

func writableRunnerProject(project domain.Project, projectID string, userID int64) bool {
	return project.ID == projectID && project.ArchivedAt == nil && project.HasWritableMember(userID)
}

// canAssignProjectRun checks current membership and sharing on the admission
// transaction's own connection. A nil runner represents the platform.
func (r *RunnersRepo) canAssignProjectRun(tx *gorm.DB, ec domain.TelemetryContext, runner *domain.Runner) (bool, error) {
	project, err := r.projects.projectWithMembersInTx(tx, ec.ProjectID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !writableRunnerProject(project, ec.ProjectID, ec.ResponsibleUserID) {
		return false, nil
	}
	if runner != nil {
		if actor := ec.DelegatedByUserID; actor > 0 && (!project.HasWritableMember(actor) || !runner.GrantsRunnerUse(project.ID, actor)) {
			return false, nil
		}
		return runner.ID == ec.ExecutionRunnerID && runnerSharedByWritableOwner(*runner, project, ec.ResponsibleUserID), nil
	}
	if ec.ExecutionRunnerID == "" {
		return true, nil
	}
	// A pool-backed platform assignment must still point to an online,
	// platform-owned machine when the slot is granted.
	var row runnerRow
	err = tx.Select("owner_user_id", "status").Where("id = ?", ec.ExecutionRunnerID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return (row.OwnerUserID == nil || *row.OwnerUserID == 0) && row.Status == domain.RunnerStatusOnline, err
}

func runnerSharedByWritableOwner(runner domain.Runner, project domain.Project, userID int64) bool {
	return runner.GrantsRunnerUse(project.ID, userID) && project.HasWritableMember(runner.OwnerUserID)
}

// A dispatcher cannot gain access to a machine by assigning a workflow
// to an allowed member. Recheck both the initiator and execution identity.
func (r *RunnersRepo) CanRunOnSharedRunner(runner domain.Runner, ec domain.TelemetryContext) bool {
	if ec.DelegatedByUserID > 0 && !r.CanUseRunner(runner, ec.ProjectID, ec.DelegatedByUserID) {
		return false
	}
	return r.CanUseRunner(runner, ec.ProjectID, ec.ResponsibleUserID)
}

func (r *RunnersRepo) CanUseRunner(runner domain.Runner, projectID string, userID int64) bool {
	if projectID == "" {
		return userID > 0 && runner.OwnerUserID == userID
	}
	project, writable := r.writableRunnerProject(projectID, userID)
	return writable && runnerSharedByWritableOwner(runner, project, userID)
}

// CanUseConversationRunner lets a machine owner use it for their own turns
// in a project where they have write access.
func (r *RunnersRepo) CanUseConversationRunner(runner domain.Runner, projectID string, userID int64) bool {
	project, writable := r.writableRunnerProject(projectID, userID)
	owned := userID > 0 && runner.OwnerUserID == userID
	shared := writable && runnerSharedByWritableOwner(runner, project, userID)
	return canUseRunnerInConversation(projectID, owned, shared, writable)
}

func canUseRunnerInConversation(projectID string, owned, shared, writable bool) bool {
	return shared || (owned && (projectID == "" || writable))
}

type RunnerProjectView struct {
	domain.Runner
	CanUseInProject      bool               `json:"canUseInProject,omitempty"`
	CanUseInConversation bool               `json:"canUseInConversation"`
	SupportsConversation bool               `json:"supportsConversation"`
	Load                 *domain.RunnerLoad `json:"load,omitempty"`
	SharedProjectMembers map[string][]int64 `json:"sharedProjectMembers,omitempty"`
}

func (r *RunnersRepo) RunnersForUser(userID int64, projectID string) []RunnerProjectView {
	project, writable := r.writableRunnerProject(projectID, userID)
	items := r.Runners()
	out := make([]RunnerProjectView, 0, len(items))
	for _, runner := range items {
		owned := userID > 0 && runner.OwnerUserID == userID
		shared := writable && runnerSharedByWritableOwner(runner, project, userID)
		if owned || shared {
			var grants map[string][]int64
			if owned {
				grants = runner.ProjectMemberGrants
			}
			out = append(out, RunnerProjectView{
				Runner:               runner,
				CanUseInProject:      shared,
				CanUseInConversation: canUseRunnerInConversation(projectID, owned, shared, writable),
				SupportsConversation: runner.SupportsConversationCLI(),
				SharedProjectMembers: grants,
			})
		}
	}
	return out
}

// SetRunnerSharedProjects replaces the grant list and clears preferences for
// revoked projects in the same transaction.
func (r *RunnersRepo) SetRunnerSharedProjects(id string, userID int64, projectIDs []string) error {
	return r.SetRunnerSharing(id, userID, projectIDs, nil)
}

// SetRunnerSharing replaces whole-project and member-scoped grants together.
// An empty member list is never interpreted as sharing with everybody.
func (r *RunnersRepo) SetRunnerSharing(id string, userID int64, projectIDs []string, memberIDs map[string][]int64) error {
	projectIDs = append([]string(nil), projectIDs...)
	for i, id := range projectIDs {
		projectIDs[i] = strings.TrimSpace(id)
	}
	slices.Sort(projectIDs)
	projectIDs = slices.Compact(projectIDs)
	grants := make(map[string][]int64, len(memberIDs))
	for projectID, ids := range memberIDs {
		if projectID == "" || strings.TrimSpace(projectID) != projectID || slices.Contains(projectIDs, projectID) || len(ids) == 0 {
			return ErrRunnerProjectDenied
		}
		sorted := slices.Clone(ids)
		slices.Sort(sorted)
		grants[projectID] = slices.Compact(sorted)
	}
	for _, projectID := range projectIDs {
		if _, writable := r.writableRunnerProject(projectID, userID); !writable {
			return ErrRunnerProjectDenied
		}
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		row, err := r.lockRunner(tx, id)
		if err != nil {
			return err
		}
		if userID <= 0 || row.OwnerUserID == nil || *row.OwnerUserID != userID {
			return ErrRunnerShareForbidden
		}
		if memberIDs == nil && len(runnerFromRow(row).ProjectMemberGrants) > 0 && len(projectIDs) > 0 {
			return ErrRunnerSharingOutdated
		}
		for projectID, ids := range grants {
			project, err := r.projects.projectWithMembersInTx(tx, projectID)
			if err != nil || !writableRunnerProject(project, projectID, userID) {
				return ErrRunnerProjectDenied
			}
			for _, id := range ids {
				if id == userID || !project.HasWritableMember(id) {
					return ErrRunnerProjectDenied
				}
			}
		}
		if err := tx.Model(&runnerRow{}).Where("id = ?", id).Updates(map[string]any{
			"shared_project_ids":     jsonBytes(projectIDs),
			"shared_project_members": jsonBytes(grants),
			"updated_at":             time.Now().UTC(),
		}).Error; err != nil {
			return err
		}
		revoked := tx.Where("default_runner_id = ?", id)
		if len(projectIDs) > 0 {
			revoked = revoked.Where("project_id NOT IN ?", projectIDs)
		}
		for projectID, ids := range grants {
			revoked = revoked.Where("NOT (project_id = ? AND user_id IN ?)", projectID, append(slices.Clone(ids), userID))
		}
		return revoked.Delete(&userProjectRunnerPrefRow{}).Error
	})
}

// ProjectDefaultRunner rechecks both memberships and the grant on each resolution
// so a stale preference cannot allocate a new run on a revoked machine.
func (r *RunnersRepo) ProjectDefaultRunner(userID int64, projectID string) domain.Runner {
	runner, _ := r.projectRunnerPreference(userID, projectID)
	return runner
}

func (r *RunnersRepo) projectRunnerPreference(userID int64, projectID string) (domain.Runner, string) {
	project, writable := r.writableRunnerProject(projectID, userID)
	if !writable {
		return domain.Runner{}, ""
	}
	var pref userProjectRunnerPrefRow
	if err := r.DB.Where("user_id = ? AND project_id = ?", userID, projectID).Take(&pref).Error; err != nil {
		return domain.Runner{}, ""
	}
	switch pref.SelectionMode {
	case domain.RunnerSelectionModeAuto, domain.RunnerSelectionModePlatform:
		return domain.Runner{}, pref.SelectionMode
	}
	runner, ok := r.Runner(pref.DefaultRunnerID)
	if !ok || !runnerSharedByWritableOwner(runner, project, userID) {
		return domain.Runner{}, ""
	}
	return runner, ""
}

type RunnerDefaults struct {
	Runner            domain.Runner
	PersonalRunnerID  string
	ProjectRunnerID   string
	ProjectRunnerMode string
}

// ResolveRunnerDefaults chooses the effective machine and returns the preference
// IDs used by the machine settings, even when a project cannot use the personal default.
func (r *RunnersRepo) ResolveRunnerDefaults(userID int64, projectID string) RunnerDefaults {
	return r.resolveRunnerDefaults(userID, projectID, false)
}

// ResolveConversationRunnerDefaults applies the conversation runtime requirement
// while preserving the saved preference IDs used by the machine settings.
func (r *RunnersRepo) ResolveConversationRunnerDefaults(userID int64, projectID string) RunnerDefaults {
	return r.resolveRunnerDefaults(userID, projectID, true)
}

func (r *RunnersRepo) resolveRunnerDefaults(userID int64, projectID string, conversation bool) RunnerDefaults {
	defaults := RunnerDefaults{PersonalRunnerID: r.DefaultRunner(userID)}
	runner, mode := r.projectRunnerPreference(userID, projectID)
	if mode != "" {
		// Both modes suppress the personal fallback. Conversations use the
		// platform even when SOPs in the same project are assigned automatically.
		defaults.ProjectRunnerMode = mode
		return defaults
	}
	if runner.ID != "" {
		defaults.ProjectRunnerID = runner.ID
		if !conversation || runner.SupportsConversationCLI() {
			defaults.Runner = runner
			return defaults
		}
	}
	if defaults.PersonalRunnerID == "" {
		return defaults
	}
	if runner, ok := r.Runner(defaults.PersonalRunnerID); ok {
		// A personal LOOP can still use a legacy ownerless default.
		switch {
		case conversation:
			if runner.SupportsConversationCLI() && r.CanUseConversationRunner(runner, projectID, userID) {
				defaults.Runner = runner
			}
		case (projectID == "" && runner.OwnerUserID == 0) || r.CanUseRunner(runner, projectID, userID):
			defaults.Runner = runner
		}
	}
	return defaults
}

func (r *RunnersRepo) SetProjectDefaultRunner(userID int64, projectID, runnerID string) error {
	return r.SetProjectRunnerPreference(userID, projectID, runnerID, "")
}

func (r *RunnersRepo) SetProjectRunnerPreference(userID int64, projectID, runnerID, mode string) error {
	if userID <= 0 || projectID == "" {
		return ErrRunnerProjectDenied
	}
	if mode == "" && runnerID == "" {
		return r.DB.Where("user_id = ? AND project_id = ?", userID, projectID).Delete(&userProjectRunnerPrefRow{}).Error
	}
	project, writable := r.writableRunnerProject(projectID, userID)
	if !writable {
		return ErrRunnerProjectDenied
	}
	values := map[string]any{
		"user_id": userID, "project_id": projectID, "default_runner_id": runnerID, "selection_mode": mode,
	}
	if mode != "" {
		if runnerID != "" || (mode != domain.RunnerSelectionModeAuto && mode != domain.RunnerSelectionModePlatform) {
			return errors.New("无效的项目执行模式")
		}
		return upsert(r.DB, "user_project_runner_prefs", values)
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		row, err := r.lockRunner(tx, runnerID)
		if err != nil {
			return err
		}
		if !runnerSharedByWritableOwner(runnerFromRow(row), project, userID) {
			return ErrRunnerProjectDenied
		}
		return upsert(tx, "user_project_runner_prefs", values)
	})
}
