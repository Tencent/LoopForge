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
	ErrRunnerShareForbidden = errors.New("只有机器绑定人可以管理共享项目")
	ErrRunnerProjectDenied  = errors.New("执行机器未向该项目共享，或你没有该项目的执行权限")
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
		return runner.ID == ec.ExecutionRunnerID && runnerSharedByWritableOwner(*runner, project), nil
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

func runnerSharedByWritableOwner(runner domain.Runner, project domain.Project) bool {
	return runner.SharedWithProject(project.ID) && project.HasWritableMember(runner.OwnerUserID)
}

// CanUseRunner requires the project share. It guards project configuration
// that other members also run with, such as machine bindings.
func (r *RunnersRepo) CanUseRunner(runner domain.Runner, projectID string, userID int64) bool {
	if projectID == "" {
		return userID > 0 && runner.OwnerUserID == userID
	}
	project, writable := r.writableRunnerProject(projectID, userID)
	return writable && runnerSharedByWritableOwner(runner, project)
}

// CanUseRunnerAsRunUser reports whether a LOOP run or conversation turn that
// acts as userID can execute on the machine. Owners use their own machine in
// a project where they have write access. Other members need the share.
func (r *RunnersRepo) CanUseRunnerAsRunUser(runner domain.Runner, projectID string, userID int64) bool {
	project, writable := r.writableRunnerProject(projectID, userID)
	return (projectID == "" || writable) && runnerUsableAsRunUser(runner, project, userID)
}

// runnerUsableAsRunUser expects the caller to have checked the user's write
// access to the project. Without a project only ownership counts.
func runnerUsableAsRunUser(runner domain.Runner, project domain.Project, userID int64) bool {
	return (userID > 0 && runner.OwnerUserID == userID) || runnerSharedByWritableOwner(runner, project)
}

// OwnsRunner reports whether the user has registered an execution machine.
func (r *RunnersRepo) OwnsRunner(userID int64) bool {
	var count int64
	r.DB.Model(&runnerRow{}).Where("owner_user_id = ?", userID).Count(&count)
	return userID > 0 && count > 0
}

type RunnerProjectView struct {
	domain.Runner
	// CanUseInProject covers the user's own LOOP runs in the project.
	// SharedWithProject is also required to bind the machine to a role,
	// step or requirement, and to join automatic assignment.
	CanUseInProject      bool               `json:"canUseInProject,omitempty"`
	SharedWithProject    bool               `json:"sharedWithProject,omitempty"`
	CanUseInConversation bool               `json:"canUseInConversation"`
	SupportsConversation bool               `json:"supportsConversation"`
	Load                 *domain.RunnerLoad `json:"load,omitempty"`
}

func (r *RunnersRepo) RunnersForUser(userID int64, projectID string) []RunnerProjectView {
	project, writable := r.writableRunnerProject(projectID, userID)
	items := r.Runners()
	out := make([]RunnerProjectView, 0, len(items))
	for _, runner := range items {
		owned := userID > 0 && runner.OwnerUserID == userID
		shared := writable && runnerSharedByWritableOwner(runner, project)
		if owned || shared {
			// An owned machine needs write access only inside a project.
			usable := shared || projectID == "" || writable
			out = append(out, RunnerProjectView{
				Runner:               runner,
				CanUseInProject:      usable && projectID != "",
				SharedWithProject:    shared,
				CanUseInConversation: usable,
				SupportsConversation: runner.SupportsConversationCLI(),
			})
		}
	}
	return out
}

// SetRunnerSharedProjects replaces the grant list and clears other members'
// preferences for revoked projects in the same transaction. The owner's own
// project defaults do not depend on the share.
func (r *RunnersRepo) SetRunnerSharedProjects(id string, userID int64, projectIDs []string) error {
	projectIDs = append([]string(nil), projectIDs...)
	for i, id := range projectIDs {
		projectIDs[i] = strings.TrimSpace(id)
	}
	slices.Sort(projectIDs)
	projectIDs = slices.Compact(projectIDs)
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
		if err := tx.Model(&runnerRow{}).Where("id = ?", id).Updates(map[string]any{
			"shared_project_ids": jsonBytes(projectIDs),
			"updated_at":         time.Now().UTC(),
		}).Error; err != nil {
			return err
		}
		revoked := tx.Where("default_runner_id = ? AND user_id <> ?", id, userID)
		if len(projectIDs) > 0 {
			revoked = revoked.Where("project_id NOT IN ?", projectIDs)
		}
		return revoked.Delete(&userProjectRunnerPrefRow{}).Error
	})
}

// ProjectDefaultRunner rechecks membership and ownership or the grant on each
// resolution so a stale preference cannot allocate a new run on a revoked machine.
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
	if !ok || !runnerUsableAsRunUser(runner, project, userID) {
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
		usable := r.CanUseRunnerAsRunUser(runner, projectID, userID)
		if conversation {
			usable = usable && runner.SupportsConversationCLI()
		} else if projectID == "" && runner.OwnerUserID == 0 {
			// A personal LOOP can still use a legacy ownerless default.
			usable = true
		}
		if usable {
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
		if !runnerUsableAsRunUser(runnerFromRow(row), project, userID) {
			return ErrRunnerProjectDenied
		}
		return upsert(tx, "user_project_runner_prefs", values)
	})
}
