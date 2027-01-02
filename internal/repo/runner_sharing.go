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
	ErrRunnerInvalidManualProjects = errors.New("仅指定使用的项目必须在共享范围内")
	ErrRunnerShareForbidden        = errors.New("只有机器绑定人可以管理共享项目")
	ErrRunnerProjectDenied         = errors.New("执行机器未向该项目共享，或你没有该项目的执行权限")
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

// canAssignProjectRun rechecks membership and auto-assignment on the admission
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
		return runner.ID == ec.ExecutionRunnerID && !runner.ManualOnlyInProject(project.ID) &&
			runnerSharedByWritableOwner(*runner, project), nil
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

func (r *RunnersRepo) CanUseRunner(runner domain.Runner, projectID string, userID int64) bool {
	if projectID == "" {
		return userID > 0 && runner.OwnerUserID == userID
	}
	project, writable := r.writableRunnerProject(projectID, userID)
	return writable && runnerSharedByWritableOwner(runner, project)
}

// CanUseConversationRunner lets a machine owner use it for their own turns
// in a project where they have write access.
func (r *RunnersRepo) CanUseConversationRunner(runner domain.Runner, projectID string, userID int64) bool {
	project, writable := r.writableRunnerProject(projectID, userID)
	owned := userID > 0 && runner.OwnerUserID == userID
	shared := writable && runnerSharedByWritableOwner(runner, project)
	return canUseRunnerInConversation(projectID, owned, shared, writable)
}

func canUseRunnerInConversation(projectID string, owned, shared, writable bool) bool {
	return shared || (owned && (projectID == "" || writable))
}

type RunnerProjectView struct {
	domain.Runner
	CanAutoAssign        bool               `json:"canAutoAssign"`
	CanUseInProject      bool               `json:"canUseInProject,omitempty"`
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
			out = append(out, RunnerProjectView{
				Runner:               runner,
				CanUseInProject:      shared,
				CanAutoAssign:        shared && !runner.ManualOnlyInProject(projectID),
				CanUseInConversation: canUseRunnerInConversation(projectID, owned, shared, writable),
				SupportsConversation: runner.SupportsConversationCLI(),
			})
		}
	}
	return out
}

// SetRunnerSharedProjects replaces the grant list and clears preferences for
// revoked projects in the same transaction.
func (r *RunnersRepo) SetRunnerSharedProjects(id string, userID int64, projectIDs []string) error {
	return r.SetRunnerProjectSharing(id, userID, projectIDs, nil)
}

func normalizedRunnerProjects(projectIDs []string) []string {
	projectIDs = append([]string(nil), projectIDs...)
	for i, id := range projectIDs {
		projectIDs[i] = strings.TrimSpace(id)
	}
	slices.Sort(projectIDs)
	return slices.Compact(projectIDs)
}

// SetRunnerProjectSharing updates both lists under the same lock. Older callers
// omit manualOnly (nil); an explicit empty list opts every share back in.
func (r *RunnersRepo) SetRunnerProjectSharing(id string, userID int64, projectIDs, manualOnly []string) error {
	projectIDs = normalizedRunnerProjects(projectIDs)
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
		if manualOnly == nil {
			manualOnly = slices.DeleteFunc(runnerFromRow(row).ManualOnlyProjectIDs, func(project string) bool {
				return !slices.Contains(projectIDs, project)
			})
		} else {
			manualOnly = normalizedRunnerProjects(manualOnly)
			for _, project := range manualOnly {
				if !slices.Contains(projectIDs, project) {
					return ErrRunnerInvalidManualProjects
				}
			}
		}
		if err := tx.Model(&runnerRow{}).Where("id = ?", id).Updates(map[string]any{
			"shared_project_ids":      jsonBytes(projectIDs),
			"manual_only_project_ids": jsonBytes(manualOnly),
			"updated_at":              time.Now().UTC(),
		}).Error; err != nil {
			return err
		}
		revoked := tx.Where("default_runner_id = ?", id)
		if len(projectIDs) > 0 {
			revoked = revoked.Where("project_id NOT IN ?", projectIDs)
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
	if !ok || !runnerSharedByWritableOwner(runner, project) {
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
		if !runnerSharedByWritableOwner(runnerFromRow(row), project) {
			return ErrRunnerProjectDenied
		}
		return upsert(tx, "user_project_runner_prefs", values)
	})
}
