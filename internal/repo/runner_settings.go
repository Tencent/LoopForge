package repo

import (
	"errors"
	"slices"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// RunnerSetting describes one project's grant or one user's saved preference.
// A cleared project preference inherits the personal default.
type RunnerSetting struct {
	Scope     string  `json:"scope"`
	ProjectID string  `json:"projectId,omitempty"`
	RunnerID  string  `json:"runnerId,omitempty"`
	Mode      string  `json:"mode,omitempty"`
	MemberIDs []int64 `json:"memberIds,omitempty"`
}

type RunnerSettingChange struct {
	Before          RunnerSetting `json:"before"`
	After           RunnerSetting `json:"after"`
	Changed         bool          `json:"changed"`
	RunnerName      string        `json:"runnerName,omitempty"`
	ProjectName     string        `json:"projectName,omitempty"`
	MembersVersion  string        `json:"membersVersion,omitempty"`
	ClearedDefaults int64         `json:"clearedDefaults,omitempty"`
}

var ErrInvalidRunnerSetting = errors.New("执行机器配置参数无效，请检查范围、项目、模式和成员")
var ErrRunnerUnavailable = errors.New("执行机器离线或版本过低，无法设为默认")

// ReviewRunnerSetting verifies the preview under the same locks as the write.
// Returning false from confirm leaves the row untouched, including timestamps.
func (r *RunnersRepo) ReviewRunnerSetting(actor int64, sharing bool, next RunnerSetting, confirm func(RunnerSettingChange) (bool, error)) error {
	if actor <= 0 {
		return ErrRunnerShareForbidden
	}
	if sharing {
		if next.RunnerID == "" || next.ProjectID == "" || next.Mode != "" {
			return ErrInvalidRunnerSetting
		}
		switch next.Scope {
		case "owner", "project":
			if len(next.MemberIDs) != 0 {
				return ErrInvalidRunnerSetting
			}
		case "members":
			if len(next.MemberIDs) == 0 {
				return ErrInvalidRunnerSetting
			}
			next.MemberIDs = slices.Clone(next.MemberIDs)
			slices.Sort(next.MemberIDs)
			next.MemberIDs = slices.Compact(next.MemberIDs)
		default:
			return ErrInvalidRunnerSetting
		}
	} else {
		if len(next.MemberIDs) > 0 || !((next.Scope == "personal" && next.ProjectID == "") || (next.Scope == "project" && next.ProjectID != "")) {
			return ErrInvalidRunnerSetting
		}
		switch next.Mode {
		case "runner":
			if next.RunnerID == "" {
				return ErrInvalidRunnerSetting
			}
		case "auto", "platform":
			if next.Scope != "project" || next.RunnerID != "" {
				return ErrInvalidRunnerSetting
			}
		case "clear":
			if next.RunnerID != "" {
				return ErrInvalidRunnerSetting
			}
		default:
			return ErrInvalidRunnerSetting
		}
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		change := RunnerSettingChange{After: next}
		var machine domain.Runner
		if next.RunnerID != "" {
			row, err := r.lockRunner(tx, next.RunnerID)
			if err != nil {
				return err
			}
			machine = runnerFromRow(row)
			if (sharing || next.Scope == "personal") && machine.OwnerUserID != actor {
				return ErrRunnerShareForbidden
			}
			change.RunnerName = machine.Name
		}
		var project domain.Project
		if next.ProjectID != "" {
			p, err := r.projects.projectWithMembersInTx(tx, next.ProjectID)
			if err != nil || !writableRunnerProject(p, next.ProjectID, actor) {
				return ErrRunnerProjectDenied
			}
			project = p
			change.ProjectName = p.Name
			change.MembersVersion = p.MembersVersion
		}
		if sharing {
			for _, id := range next.MemberIDs {
				if id == actor || !project.HasWritableMember(id) {
					return ErrRunnerProjectDenied
				}
			}
			return r.reviewProjectGrant(tx, machine, change, confirm)
		}
		if next.Mode == "runner" {
			if next.Scope == "project" && !canSetRunnerPreference(machine, project, actor) {
				return ErrRunnerProjectDenied
			}
			if machine.DefaultSelectionBlocker() != "" {
				return ErrRunnerUnavailable
			}
		}
		prev := RunnerSetting{Scope: next.Scope, ProjectID: next.ProjectID}
		if next.Scope == "personal" {
			var pref userRunnerPrefRow
			err := r.locking(tx).Where("user_id = ?", actor).Take(&pref).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			prev.RunnerID = pref.DefaultRunnerID
		} else {
			var pref userProjectRunnerPrefRow
			err := r.locking(tx).Where("user_id = ? AND project_id = ?", actor, next.ProjectID).Take(&pref).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			prev.RunnerID, prev.Mode = pref.DefaultRunnerID, pref.SelectionMode
		}
		if prev.RunnerID != "" {
			prev.Mode = "runner"
		} else if prev.Mode == "" {
			prev.Mode = "clear"
		}
		change.Before = prev
		change.Changed = prev.Mode != next.Mode || prev.RunnerID != next.RunnerID
		if write, err := confirm(change); err != nil || !write || !change.Changed {
			return err
		}
		scoped := &RunnersRepo{deps: &deps{DB: tx}, projects: r.projects}
		if next.Scope == "personal" {
			return scoped.SetDefaultRunner(actor, next.RunnerID, time.Now().UTC())
		}
		mode := next.Mode
		if mode == "runner" || mode == "clear" {
			mode = ""
		}
		return scoped.SetProjectRunnerPreference(actor, next.ProjectID, next.RunnerID, mode)
	})
}

// Only the selected project changes. Unrelated grants (including those on
// projects the owner has left) are never reconstructed from a client list.
func (r *RunnersRepo) reviewProjectGrant(tx *gorm.DB, m domain.Runner, change RunnerSettingChange, confirm func(RunnerSettingChange) (bool, error)) error {
	next := change.After
	p := next.ProjectID
	prev := RunnerSetting{ProjectID: p, RunnerID: m.ID, Scope: "owner"}
	if ids, limited := m.ProjectMemberGrants[p]; limited {
		prev.Scope, prev.MemberIDs = "members", slices.Clone(ids)
		slices.Sort(prev.MemberIDs)
	} else if m.SharedWithProject(p) {
		prev.Scope = "project"
	}
	change.Before = prev
	change.Changed = prev.Scope != next.Scope || !slices.Equal(prev.MemberIDs, next.MemberIDs)
	revoke := func() *gorm.DB {
		q := tx.Where("default_runner_id = ? AND project_id = ? AND user_id <> ?", m.ID, p, m.OwnerUserID)
		if len(next.MemberIDs) > 0 {
			q = q.Where("user_id NOT IN ?", next.MemberIDs)
		}
		return q
	}
	if change.Changed && next.Scope != "project" {
		if err := revoke().Model(&userProjectRunnerPrefRow{}).Count(&change.ClearedDefaults).Error; err != nil {
			return err
		}
	}
	if write, err := confirm(change); err != nil || !write || !change.Changed {
		return err
	}
	ids := slices.DeleteFunc(m.SharedProjectIDs, func(id string) bool { return id == p })
	grants := m.ProjectMemberGrants
	if grants == nil {
		grants = map[string][]int64{}
	}
	delete(grants, p)
	switch next.Scope {
	case "members":
		grants[p] = next.MemberIDs
	case "project":
		ids = append(ids, p)
		slices.Sort(ids)
	}
	if err := tx.Model(&runnerRow{}).Where("id = ?", m.ID).Updates(map[string]any{
		"shared_project_ids": jsonBytes(ids), "shared_project_members": jsonBytes(grants), "updated_at": time.Now().UTC(),
	}).Error; err != nil {
		return err
	}
	if next.Scope != "project" {
		return revoke().Delete(&userProjectRunnerPrefRow{}).Error
	}
	return nil
}
