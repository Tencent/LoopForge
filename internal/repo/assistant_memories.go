package repo

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

type MemoriesRepo struct {
	*deps
	projects *ProjectsRepo
}

type assistantMemoryRow domain.AssistantMemory

func (assistantMemoryRow) TableName() string { return "assistant_memories" }

var (
	ErrMemoryAccess  = errors.New("无权访问或管理该范围的记忆")
	ErrMemoryChanged = errors.New("记忆已更新或移除，请刷新后重试")
	ErrMemoryInvalid = errors.New("请选择记忆类型，填写 1 到 500 字内容并确认可见范围")
	ErrMemoryLimit   = errors.New("该范围已保存 64 条记忆，请先移除不再需要的内容")
)

// Scope is always derived from the authenticated actor and the live project.
// Open legacy projects and platform administrators have no implied access.
func (r *MemoriesRepo) scope(tx *gorm.DB, actorID int64, projectID string, write bool) (*gorm.DB, bool, error) {
	if actorID <= 0 || projectID != strings.TrimSpace(projectID) || len(projectID) > 64 {
		return nil, false, ErrMemoryAccess
	}
	q := tx.Model(&assistantMemoryRow{}).Where("project_id = ?", projectID)
	if projectID == "" {
		if write {
			// Serialize the size check for simultaneous suggestions and manual saves.
			var user userRow
			if err := r.locking(tx).Select("id").Where("id = ? AND disabled_at IS NULL", actorID).Take(&user).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil, false, ErrMemoryAccess
				}
				return nil, false, err
			}
		}
		return q.Where("creator_id = ?", actorID), true, nil
	}
	if write {
		if err := r.projects.lockProjectInTx(tx, projectID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, false, ErrMemoryAccess
			}
			return nil, false, err
		}
	}
	// Called on every project turn. Fetch one actor's grant without decoding
	// the project configuration or loading the full membership list.
	var grant struct {
		ID          string
		OwnerUserID int64
		Role        string
	}
	err := tx.Table("projects AS p").
		Select("p.id, p.owner_user_id, m.role").
		Joins("LEFT JOIN project_members AS m ON m.project_id = p.id AND m.user_id = ?", actorID).
		Where("p.id = ? AND (p.owner_user_id = ? OR m.user_id IS NOT NULL)", projectID, actorID).
		Where("JSON_EXTRACT(p.payload, '$.archivedAt') IS NULL").
		Take(&grant).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}
	if grant.ID != projectID {
		return nil, false, ErrMemoryAccess
	}
	manage := grant.OwnerUserID == actorID || grant.Role == domain.ProjectRoleMaintainer
	if write && !manage {
		return nil, false, ErrMemoryAccess
	}
	return q, manage, nil
}

func (r *MemoriesRepo) MemoryLibrary(ctx context.Context, actorID int64, projectID string) (domain.MemoryLibrary, error) {
	lib := domain.MemoryLibrary{Items: []domain.AssistantMemory{}, ContextLimit: domain.MemoryContextLimit}
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, manage, err := r.scope(tx, actorID, projectID, false)
		if err != nil {
			return err
		}
		lib.CanManage = manage
		if !manage {
			q = q.Where("confirmed = ?", true)
		}
		return q.Order("updated_at DESC, id DESC").Limit(domain.MemoryLibraryLimit).Find(&lib.Items).Error
	})
	return lib, err
}

// SaveMemory is for explicit human edits only. Confirmation and edits use a
// revision precondition. The destination scope and provenance never change.
func (r *MemoriesRepo) SaveMemory(ctx context.Context, actorID int64, id string, input domain.MemoryInput) (domain.AssistantMemory, error) {
	return r.save(ctx, actorID, id, input, false, "")
}

// SuggestMemory cannot publish a suggestion, modify another record, or choose
// a project. The session ID comes from the authenticated turn, not tool input.
func (r *MemoriesRepo) SuggestMemory(ctx context.Context, actorID int64, sessionID, content string) error {
	_, err := r.save(ctx, actorID, "", domain.MemoryInput{Kind: "preference", Content: content}, true, sessionID)
	return err
}

func (r *MemoriesRepo) save(ctx context.Context, actorID int64, id string, in domain.MemoryInput, suggestion bool, sessionID string) (domain.AssistantMemory, error) {
	var item domain.AssistantMemory
	in.Content = strings.TrimSpace(in.Content)
	if in.Content == "" || utf8.RuneCountInString(in.Content) > domain.MemoryTextMax || (in.Kind != "preference" && in.Kind != "convention" && in.Kind != "decision") || (id == "" && (in.Revision != 0 || (!in.Confirmed && !suggestion))) || (id != "" && in.Revision <= 0) {
		return item, ErrMemoryInvalid
	}
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, _, err := r.scope(tx, actorID, in.ProjectID, true)
		if err != nil {
			return err
		}
		now := time.Now().UTC().Truncate(time.Millisecond)
		if id == "" {
			var n int64
			if err := q.Count(&n).Error; err != nil {
				return err
			}
			if n >= domain.MemoryLibraryLimit {
				return ErrMemoryLimit
			}
			item = domain.AssistantMemory{ID: rand.Text(), ProjectID: in.ProjectID, CreatorID: actorID, UpdatedBy: actorID, Source: "manual", Kind: in.Kind, Content: in.Content, Confirmed: in.Confirmed, Revision: 1, CreatedAt: now, UpdatedAt: now}
			if suggestion {
				var pref assistantPreferenceRow
				if err := tx.Select("memory_enabled").Where("user_id = ?", actorID).Take(&pref).Error; err != nil || !pref.MemoryEnabled {
					return ErrMemoryAccess
				}
				item.Source = "assistant"
				if sessionID != "" {
					var session assistantSessionRow
					if err := tx.Select(assistantSessionMetadataColumns).Where("id = ? AND user_id = ? AND project_id = ?", sessionID, actorID, "").Take(&session).Error; err != nil {
						return ErrMemoryAccess
					}
					s := decodeAssistantSession(session)
					if s.Shared || s.RunID != "" || s.TaskID != "" || (s.Source != "" && s.Source != domain.AssistantSourceChat) {
						return ErrMemoryAccess
					}
					item.SessionID, item.SourceLabel = session.ID, session.Title
				}
			}
			row := assistantMemoryRow(item)
			return tx.Create(&row).Error
		}
		change := q.Where("id = ? AND revision = ?", id, in.Revision).Updates(map[string]any{
			"updated_at": now, "updated_by": actorID, "revision": in.Revision + 1, "confirmed": in.Confirmed, "content": in.Content, "kind": in.Kind,
		})
		if change.Error != nil {
			return change.Error
		}
		if change.RowsAffected != 1 {
			return ErrMemoryChanged
		}
		return tx.Model(&assistantMemoryRow{}).Where("id = ?", id).Take(&item).Error
	})
	return item, err
}

func (r *MemoriesRepo) DeleteMemory(ctx context.Context, actorID int64, projectID, id string, revision int64) error {
	if revision < 1 || id == "" {
		return ErrMemoryInvalid
	}
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, _, err := r.scope(tx, actorID, projectID, true)
		if err != nil {
			return err
		}
		deleted := q.Where("id = ? AND revision = ?", id, revision).Delete(&assistantMemoryRow{})
		if deleted.Error != nil {
			return deleted.Error
		}
		if deleted.RowsAffected != 1 {
			return ErrMemoryChanged
		}
		return nil
	})
}

// ProjectMemoryContext must never fall back to the caller's private scope.
func (r *MemoriesRepo) ProjectMemoryContext(ctx context.Context, projectID string, actorID int64) (string, error) {
	if projectID == "" {
		return "", ErrMemoryAccess
	}
	return r.contextData(ctx, actorID, projectID)
}

// PersonalMemoryContext is only used after verifying a private interactive turn.
func (r *MemoriesRepo) PersonalMemoryContext(ctx context.Context, actorID int64) (string, error) {
	return r.contextData(ctx, actorID, "")
}

func (r *MemoriesRepo) contextData(ctx context.Context, actorID int64, projectID string) (string, error) {
	var data []struct {
		Kind    string `json:"kind"`
		Content string `json:"content"`
	}
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, _, err := r.scope(tx, actorID, projectID, false)
		if err != nil {
			return err
		}
		if projectID == "" {
			q = q.Where("EXISTS (?)", tx.Model(&assistantPreferenceRow{}).Select("1").Where("user_id = ? AND memory_enabled = ?", actorID, true))
		}
		return q.Select("kind, content").Where("confirmed = ?", true).Order("updated_at DESC, id DESC").Limit(domain.MemoryContextLimit).Find(&data).Error
	})
	if err != nil || len(data) == 0 {
		return "", err
	}
	b, err := json.Marshal(data)
	return string(b), err
}
