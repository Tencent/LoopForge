package repo

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"agentflow/internal/domain"
)

// ---------- Repositories ----------

// NormalizeRepositoryWorkBranchNaming resolves the repository's CLI and stores
// a raw model ID, so a model qualifier cannot select a different CLI at runtime.
func NormalizeRepositoryWorkBranchNaming(naming domain.WorkBranchNaming) (domain.WorkBranchNaming, error) {
	if naming.Mode != domain.WorkBranchNamingAI || strings.TrimSpace(naming.ExecutorID) == "" {
		return naming.Normalize()
	}
	executor, ok := BuiltInExecutor(naming.ExecutorID)
	if !ok {
		return domain.WorkBranchNaming{}, fmt.Errorf("AI 分支命名不支持执行器 %q", naming.ExecutorID)
	}
	prefix, model, qualified := strings.Cut(strings.TrimSpace(naming.Model), ":")
	if modelExecutor, known := BuiltInExecutorForKind(prefix); qualified && known {
		if modelExecutor.Kind != executor.Kind {
			return domain.WorkBranchNaming{}, fmt.Errorf("模型 ID 与所选 CLI 不匹配")
		}
		next, _, nested := strings.Cut(strings.TrimSpace(model), ":")
		if _, known := BuiltInExecutorForKind(next); nested && known {
			return domain.WorkBranchNaming{}, fmt.Errorf("请填写模型的原始 ID")
		}
		naming.Model = model
	}
	return naming.Normalize()
}

func (r *CatalogRepo) Repositories() []domain.Repository {
	return r.VisibleRepositories(nil, false)
}

// VisibleRepositories applies tenant scope before deserializing payloads.
// An empty restricted scope includes only the legacy unscoped records.
// The second check protects against stale JSON and case-insensitive collations.
func (r *CatalogRepo) VisibleRepositories(allowed map[string]bool, restricted bool) []domain.Repository {
	var out []domain.Repository
	if !restricted {
		out = payloadList[domain.Repository](r.DB, "repositories", "")
	} else {
		ids := []string{""}
		for id, yes := range allowed {
			if yes && id != "" {
				ids = append(ids, id)
			}
		}
		out = payloadList[domain.Repository](r.DB, "repositories", "project_id IN ? OR project_id IS NULL", ids)
		visible := out[:0]
		for _, item := range out {
			if item.ProjectID == "" || allowed[item.ProjectID] {
				visible = append(visible, item)
			}
		}
		out = visible
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ProjectID == out[j].ProjectID {
			return out[i].Name < out[j].Name
		}
		return out[i].ProjectID < out[j].ProjectID
	})
	return out
}

func (r *CatalogRepo) Repository(id string) (domain.Repository, bool) {
	return payloadOne[domain.Repository](r.DB, "repositories", id)
}

func (r *CatalogRepo) PutRepository(v domain.Repository) error {
	if _, ok := r.projects.Project(v.ProjectID); !ok {
		return fmt.Errorf("project not found")
	}
	now := time.Now().UTC()
	if old, ok := r.Repository(v.ID); ok {
		v.CreatedAt = old.CreatedAt
	} else {
		v.CreatedAt = now
	}
	v.UpdatedAt = now
	return upsert(r.DB, "repositories", map[string]any{
		"id": v.ID, "project_id": v.ProjectID, "name": v.Name, "payload": mustJSON(v),
		"created_at": timePtr(v.CreatedAt), "updated_at": timePtr(v.UpdatedAt),
	})
}

func (r *CatalogRepo) DeleteRepository(id string) error {
	return r.DB.Table("repositories").Where("id = ?", id).Delete(nil).Error
}

// ProjectProviderCounts projects just one scalar per repository. Do not
// hydrate clone URLs, remote credentials or unrelated projects for the UI.
func (r *CatalogRepo) ProjectProviderCounts(ctx context.Context, projectID string) (map[string]int, error) {
	counts := map[string]int{}
	if projectID == "" {
		return counts, nil
	}
	var rows []struct {
		Provider string
		Total    int
	}
	expr := r.sqlPayloadJSONText("provider")
	err := r.DB.WithContext(ctx).Table("repositories").Select("COALESCE("+expr+", '') AS provider, COUNT(*) AS total").Where("project_id = ?", projectID).Group("provider").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		counts[row.Provider] = row.Total
	}
	return counts, nil
}
