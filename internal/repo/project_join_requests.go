package repo

import (
	"errors"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// ---------- Project join requests ----------

func joinRequestFromRow(row projectJoinRequestRow) domain.ProjectJoinRequest {
	v := domain.ProjectJoinRequest{
		ID: row.ID, ProjectID: row.ProjectID, UserID: row.UserID, Role: row.Role,
		Reason: row.Reason, Status: row.Status, ReviewedAt: row.Reviewed,
	}
	if row.ReviewerID != nil {
		v.ReviewerID = *row.ReviewerID
	}
	if row.Created != nil {
		v.CreatedAt = *row.Created
	}
	if row.Updated != nil {
		v.UpdatedAt = *row.Updated
	}
	return v
}

// CreateProjectJoinRequest records a pending request. A user can hold at most
// one pending request per project and cannot apply to a project they already
// own or belong to.
func (r *ProjectsRepo) CreateProjectJoinRequest(projectID string, userID int64, role, reason string) (domain.ProjectJoinRequest, error) {
	var out projectJoinRequestRow
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var project projectRow
		if err := r.locking(tx).Where("id = ?", projectID).Take(&project).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperr.New(apperr.NotFound, "项目不存在")
			}
			return err
		}
		var archived struct {
			ArchivedAt *time.Time `json:"archivedAt"`
		}
		_ = jsonUnmarshal(project.Payload, &archived)
		if archived.ArchivedAt != nil {
			return apperr.New(apperr.NotFound, "项目不存在或已删除")
		}
		if project.OwnerUserID != nil && *project.OwnerUserID == userID {
			return apperr.New(apperr.Conflict, "你已经是该项目的 Owner")
		}
		var members int64
		if err := tx.Model(&projectMemberRow{}).Where("project_id = ? AND user_id = ?", projectID, userID).Count(&members).Error; err != nil {
			return err
		}
		if members > 0 {
			return apperr.New(apperr.Conflict, "你已经是该项目的成员")
		}
		var pending projectJoinRequestRow
		err := tx.Where("project_id = ? AND user_id = ? AND status = ?", projectID, userID, domain.JoinRequestPending).Take(&pending).Error
		if err == nil {
			return apperr.New(apperr.Conflict, "已有待审批的申请，请等待处理").With("requestId", pending.ID)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		now := timePtr(time.Now().UTC())
		out = projectJoinRequestRow{ProjectID: projectID, UserID: userID, Role: role, Reason: reason,
			Status: domain.JoinRequestPending, Created: now, Updated: now}
		return tx.Create(&out).Error
	})
	if err != nil {
		return domain.ProjectJoinRequest{}, err
	}
	return joinRequestFromRow(out), nil
}

func (r *ProjectsRepo) ProjectJoinRequest(id int64) (domain.ProjectJoinRequest, bool) {
	var row projectJoinRequestRow
	if err := r.DB.Where("id = ?", id).Take(&row).Error; err != nil {
		return domain.ProjectJoinRequest{}, false
	}
	return joinRequestFromRow(row), true
}

// ProjectJoinRequests lists requests newest first. Empty projectIDs and a
// zero userID match every project and applicant; status "" matches all.
func (r *ProjectsRepo) ProjectJoinRequests(projectIDs []string, userID int64, status string) ([]domain.ProjectJoinRequest, error) {
	q := r.DB.Order("id DESC")
	if len(projectIDs) > 0 {
		q = q.Where("project_id IN ?", projectIDs)
	}
	if userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var rows []projectJoinRequestRow
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.ProjectJoinRequest, 0, len(rows))
	for _, row := range rows {
		out = append(out, joinRequestFromRow(row))
	}
	return out, nil
}

// ReviewProjectJoinRequest settles a pending request. Approval adds the
// applicant with role in the same transaction. Membership and reviewer
// permissions are checked again while the project is locked.
func (r *ProjectsRepo) ReviewProjectJoinRequest(id, reviewerID int64, admin, approve bool, role string) (domain.ProjectJoinRequest, error) {
	notFound := func(err error) error {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.New(apperr.NotFound, "申请不存在")
		}
		return err
	}
	// Lock the project before the request. A project save holds the project
	// row and then settles this request (settleGrantedJoinRequests), so taking
	// the request lock first would deadlock against it. A request never moves
	// to another project, so its project is read before the transaction: an
	// unlocked read inside it would open a snapshot ahead of the locking reads.
	var target projectJoinRequestRow
	if err := r.DB.Select("id", "project_id").Where("id = ?", id).Take(&target).Error; err != nil {
		return domain.ProjectJoinRequest{}, notFound(err)
	}
	var out projectJoinRequestRow
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var project projectRow
		if err := r.locking(tx).Where("id = ?", target.ProjectID).Take(&project).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperr.New(apperr.NotFound, "项目不存在或已删除")
			}
			return err
		}
		if err := r.locking(tx).Where("id = ?", id).Take(&out).Error; err != nil {
			return notFound(err)
		}
		if out.Status != domain.JoinRequestPending {
			return apperr.New(apperr.Conflict, "申请已处理，请刷新后查看")
		}
		var p domain.Project
		if err := jsonUnmarshal(project.Payload, &p); err != nil {
			return err
		}
		if p.ArchivedAt != nil {
			return apperr.New(apperr.NotFound, "项目不存在或已删除")
		}
		p.OwnerID = 0
		if project.OwnerUserID != nil {
			p.OwnerID = *project.OwnerUserID
		}
		var err error
		p.Members, err = r.projectMembersInTx(r.locking(tx), out.ProjectID)
		if err != nil {
			return err
		}
		if !admin && !domain.CanReviewProjectJoin(p, reviewerID) {
			return apperr.New(apperr.Forbidden, "只有项目 Owner、维护者或平台管理员可以审批加入申请")
		}
		if approve {
			var valid bool
			role, valid = domain.NormalizeProjectMemberRole(role)
			if !valid {
				return apperr.New(apperr.Invalid, "角色只能是 maintainer、member 或 viewer")
			}
			if role == domain.ProjectRoleMaintainer && !admin && p.OwnerID != reviewerID {
				return apperr.New(apperr.Forbidden, "只有项目 Owner 或平台管理员可以授予维护者角色")
			}
			if p.OwnerID == out.UserID || domain.ProjectMemberRole(p, out.UserID) != "" {
				return apperr.New(apperr.Conflict, "申请人已是项目 Owner 或成员，请刷新后查看")
			}
		}
		now := timePtr(time.Now().UTC())
		out.Status, out.ReviewerID, out.Reviewed, out.Updated = domain.JoinRequestRejected, &reviewerID, now, now
		if approve {
			out.Status, out.Role = domain.JoinRequestApproved, role
			if err := tx.Create(&projectMemberRow{
				ProjectID: out.ProjectID, UserID: out.UserID, Role: role, Created: now,
			}).Error; err != nil {
				return err
			}
			if err := tx.Model(&projectRow{}).Where("id = ?", out.ProjectID).Update("updated_at", now).Error; err != nil {
				return err
			}
		}
		return tx.Save(&out).Error
	})
	if err != nil {
		return domain.ProjectJoinRequest{}, err
	}
	return joinRequestFromRow(out), nil
}

// settleGrantedJoinRequests closes the pending requests of users a project
// save made owner or member. Access granted outside the review flow (adding
// the applicant from the members list, transferring ownership) otherwise left
// the request pending forever: reviewers kept seeing it, approving it failed
// because the applicant already belongs to the project, and a later removal
// would let that stale request re-add them. The request is recorded as
// approved with the role actually granted; the reviewer stays unset because
// the save does not go through a review.
func (r *ProjectsRepo) settleGrantedJoinRequests(tx *gorm.DB, p domain.Project, now time.Time) error {
	granted := map[int64]string{}
	for _, member := range p.Members {
		if member.UserID <= 0 {
			continue
		}
		role, valid := domain.NormalizeProjectMemberRole(member.Role)
		if !valid {
			role = domain.ProjectRoleMember
		}
		granted[member.UserID] = role
	}
	if p.OwnerID > 0 {
		if _, member := granted[p.OwnerID]; !member {
			granted[p.OwnerID] = ""
		}
	}
	if len(granted) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(granted))
	for id := range granted {
		ids = append(ids, id)
	}
	// Lock the rows: an applicant may withdraw concurrently, and that
	// withdrawal must not be overwritten with a stale pending snapshot.
	var pending []projectJoinRequestRow
	if err := r.locking(tx).Where("project_id = ? AND status = ? AND user_id IN ?", p.ID, domain.JoinRequestPending, ids).Find(&pending).Error; err != nil {
		return err
	}
	at := timePtr(now)
	for _, row := range pending {
		updates := map[string]any{"status": domain.JoinRequestApproved, "reviewed_at": at, "updated_at": at}
		if role := granted[row.UserID]; role != "" {
			updates["role"] = role
		}
		if err := tx.Model(&projectJoinRequestRow{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
			return err
		}
	}
	return nil
}

// WithdrawProjectJoinRequest lets the applicant cancel a pending request.
func (r *ProjectsRepo) WithdrawProjectJoinRequest(id, userID int64) (domain.ProjectJoinRequest, error) {
	var out projectJoinRequestRow
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.locking(tx).Where("id = ?", id).Take(&out).Error; err != nil || out.UserID != userID {
			if err == nil || errors.Is(err, gorm.ErrRecordNotFound) {
				return apperr.New(apperr.NotFound, "申请不存在")
			}
			return err
		}
		if out.Status != domain.JoinRequestPending {
			return apperr.New(apperr.Conflict, "申请已处理，无法撤回")
		}
		now := timePtr(time.Now().UTC())
		out.Status, out.Updated = domain.JoinRequestWithdrawn, now
		return tx.Save(&out).Error
	})
	if err != nil {
		return domain.ProjectJoinRequest{}, err
	}
	return joinRequestFromRow(out), nil
}
