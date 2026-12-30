package repo

import (
	"errors"
	"strings"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ProjectMemberPatch struct {
	Upsert         []domain.ProjectMember `json:"upsert"`
	Remove         []int64                `json:"remove"`
	MembersVersion string                 `json:"membersVersion,omitempty"`
}

// PatchProjectMembers serializes with project saves and join approvals. Only
// the named rows change, so independent events need no read/replace cycle.
func (r *ProjectsRepo) PatchProjectMembers(id string, actorID int64, admin bool, patch ProjectMemberPatch) (domain.Project, error) {
	var p domain.Project
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.lockProjectInTx(tx, id); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperr.New(apperr.NotFound, "项目不存在或已删除")
			}
			return err
		}
		var err error
		p, err = r.projectWithMembersInTx(tx, id)
		if err != nil {
			return err
		}
		if p.ArchivedAt != nil {
			return apperr.New(apperr.NotFound, "项目不存在或已删除")
		}
		if !admin && (actorID <= 0 || actorID != p.OwnerID) {
			return apperr.New(apperr.Forbidden, "只有项目 Owner 或平台管理员可以修改项目成员")
		}
		if patch.MembersVersion != "" && patch.MembersVersion != p.MembersVersion {
			return apperr.New(apperr.Conflict, "项目成员已变化，请刷新项目后重试")
		}
		now := time.Now().UTC()
		rows, remove, ids, err := patch.changes(p, now)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if ok, err := r.users.usersExistInTx(tx, ids); err != nil {
				return err
			} else if !ok {
				return apperr.New(apperr.Invalid, "项目成员必须是已存在的用户")
			}
		}
		if len(remove)+len(rows) == 0 {
			return nil
		}
		// Removing the last member of an ownerless private project would
		// implicitly grant every signed-in user access.
		if p.OwnerID == 0 && len(ids) == 0 && len(remove) == len(p.Members) {
			return apperr.New(apperr.Conflict, "移除最后一名成员会使项目公开，请先指定项目 Owner")
		}
		if len(remove) > 0 {
			if err := tx.Where("project_id = ? AND user_id IN ?", p.ID, remove).Delete(&projectMemberRow{}).Error; err != nil {
				return err
			}
		}
		if len(rows) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoUpdates: clause.AssignmentColumns([]string{"role"})}).Create(&rows).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&projectRow{}).Where("id = ?", p.ID).Update("updated_at", now).Error; err != nil {
			return err
		}
		p.Members, err = r.projectMembersInTx(tx, p.ID)
		if err != nil {
			return err
		}
		p.MembersVersion = projectMembersVersion(p.OwnerID, p.Members)
		p.UpdatedAt = now
		return nil
	})
	return p, err
}

// changes rejects ambiguous instructions and skips writes that already match.
// Even unchanged upserts are checked against the user directory.
func (patch ProjectMemberPatch) changes(p domain.Project, now time.Time) (rows []projectMemberRow, remove, ids []int64, err error) {
	if n := len(patch.Upsert) + len(patch.Remove); n == 0 || n > 500 {
		return nil, nil, nil, apperr.New(apperr.Invalid, "每次请提交 1–500 个成员变更")
	}

	current := make(map[int64]string, len(p.Members))
	for _, m := range p.Members {
		current[m.UserID] = m.Role
	}
	seen := make(map[int64]bool)
	checkID := func(uid int64) error {
		if uid <= 0 || uid == p.OwnerID || seen[uid] {
			return apperr.New(apperr.Invalid, "成员 ID 必须为正数，不能重复或包含项目 Owner")
		}
		seen[uid] = true
		return nil
	}
	for _, uid := range patch.Remove {
		if err := checkID(uid); err != nil {
			return nil, nil, nil, err
		}
		if _, exists := current[uid]; exists {
			remove = append(remove, uid)
		}
	}
	for _, m := range patch.Upsert {
		if err := checkID(m.UserID); err != nil {
			return nil, nil, nil, err
		}
		role, valid := domain.NormalizeProjectMemberRole(m.Role)
		if !valid || strings.TrimSpace(m.Role) == "" {
			return nil, nil, nil, apperr.New(apperr.Invalid, "请指定成员角色 maintainer、member 或 viewer")
		}
		ids = append(ids, m.UserID)
		if current[m.UserID] != role {
			rows = append(rows, projectMemberRow{ProjectID: p.ID, UserID: m.UserID, Role: role, Created: &now})
		}
	}
	return rows, remove, ids, nil
}
