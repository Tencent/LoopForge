package repo

import (
	"context"
	"errors"
	"strings"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// The executor, model and runner are deliberately unset. The normal LOOP
// executor resolver uses the executing user's credentials on the selected
// machine at preflight and freezes their defaults at run creation.
func starterRoles(projectID string, now time.Time) []domain.AgentDefinition {
	prefix := "starter-" + hexSHA256(projectID)[:24] + "-"
	return []domain.AgentDefinition{
		{ID: prefix + "build", Name: "开发实现", ProjectID: projectID, Version: 1, UpdatedAt: now,
			Description: "根据需求与项目约定实施改动，交付代码或文档并说明影响范围。",
			Prompt:      "你负责实现已确认的交付目标。先阅读相关项目约定和现有实现，只在获准的工作区内做必要的修改。不要覆盖他人工作、推送代码、发布或调整权限。遇到需求冲突、数据风险或需要扩大范围时暂停并请求确认。交付时列出改动文件、关键决策、实际执行的检查和待确认项。"},
		{ID: prefix + "verify", Name: "测试验收", ProjectID: projectID, Version: 1, UpdatedAt: now,
			Description: "独立测试交付物，逐项核对验收标准，检查回归风险并提供证据。",
			Prompt:      "你负责独立验证交付物。先对照目标和验收条件列出检查项，在授权范围内运行适用的测试，覆盖正常、边界和失败场景。逐项列出通过、失败和未验证的内容，附可复现步骤与证据。不要改动原实现、推送代码、修改权限或代替人工审批。无法验证时说明原因。"},
	}
}

// CreateIssueStarterRoles serializes concurrent onboarding attempts on the
// project. Re-read ownership, issue scope and current catalog while locked.
// Never upsert: an ID collision in any project must roll back both inserts.
func (r *ProjectsRepo) CreateIssueStarterRoles(ctx context.Context, issueID, projectID string, actor int64, admin bool) error {
	if actor <= 0 || projectID == "" {
		return apperr.New(apperr.Forbidden, "请先登录有项目编辑权限的账号")
	}
	return RetryDeadlock(func() error {
		return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := r.lockProjectInTx(tx, projectID); err != nil {
				return err
			}
			project, err := r.projectWithMembersInTx(tx, projectID)
			if err != nil {
				return err
			}
			if !admin && (project.OwnerID != 0 || len(project.Members) > 0) && !project.HasWritableMember(actor) {
				return apperr.New(apperr.Forbidden, "仅项目编辑成员可以创建角色")
			}
			if project.ArchivedAt != nil {
				return apperr.New(apperr.Conflict, "项目已归档，无法创建角色")
			}
			var issue issueRow
			if err := r.locking(tx).Select("id").Where("id = ? AND project_id = ?", issueID, projectID).Take(&issue).Error; err != nil {
				return err
			}
			roles := starterRoles(projectID, time.Now().UTC())
			owner, shared := r.sqlPayloadJSONText("projectId"), r.sqlPayloadJSONText("shared")
			var current []agentRow
			if err := tx.Select("id", "name").Where("id IN ? OR "+owner+" = ? OR ("+owner+" <> '' AND "+shared+" IN ('true', 1))", []string{roles[0].ID, roles[1].ID}, projectID).Find(&current).Error; err != nil {
				return err
			}
			for _, role := range current {
				if strings.TrimSpace(role.Name) == roles[0].Name || strings.TrimSpace(role.Name) == roles[1].Name || (!domain.IsPreviewBuildAgent(role.ID) && role.ID != domain.BaselineAlignAgentID) {
					return apperr.New(apperr.Conflict, "角色已存在，请刷新并重新规划")
				}
			}
			for _, role := range roles {
				row := agentRow{ID: role.ID, Name: role.Name, Payload: mustJSON(role), Updated: timePtr(role.UpdatedAt)}
				if err := tx.Create(&row).Error; err != nil {
					if errors.Is(err, gorm.ErrDuplicatedKey) {
						return apperr.New(apperr.Conflict, "角色已存在，请刷新并重新规划")
					}
					return err
				}
			}
			return nil
		})
	})
}
