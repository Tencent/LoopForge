package repo

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

type evoBenchmarkRow struct {
	ProjectID  string    `gorm:"column:project_id;primaryKey;size:64"`
	WorkflowID string    `gorm:"column:workflow_id;primaryKey;size:64"`
	Version    int       `gorm:"column:version;primaryKey;autoIncrement:false"`
	Name       string    `gorm:"column:name;size:128"`
	Samples    int       `gorm:"column:samples"`
	CreatedAt  time.Time `gorm:"column:created_at"`
	Payload    []byte    `gorm:"column:payload;type:json"`
}

func (evoBenchmarkRow) TableName() string { return "evo_benchmarks" }

var ErrBenchmarkConflict = errors.New("评测样本已有新版本，请刷新后重新选择")

// The compound key arbitrates concurrent snapshots. Never upsert or replace
// an earlier version. The caller supplies the version they last observed.
func (r *EvolutionRepo) AppendEvoBenchmark(ctx context.Context, b domain.EvoBenchmark, base int) (domain.EvoBenchmark, error) {
	if b.ProjectID == "" || b.WorkflowID == "" || base < 0 || len(b.Examples) == 0 {
		return b, errors.New("无效的评测样本集")
	}
	var last int
	db := r.DB.WithContext(ctx)
	if err := db.Model(&evoBenchmarkRow{}).Where("project_id = ? AND workflow_id = ?", b.ProjectID, b.WorkflowID).Select("COALESCE(MAX(version),0)").Scan(&last).Error; err != nil {
		return b, err
	}
	if last != base {
		return b, ErrBenchmarkConflict
	}
	b.Version = last + 1
	b.CreatedAt = time.Now().UTC()
	raw, err := json.Marshal(b)
	if err != nil {
		return b, err
	}
	err = db.Create(&evoBenchmarkRow{ProjectID: b.ProjectID, WorkflowID: b.WorkflowID, Version: b.Version, Name: b.Name, Samples: len(b.Examples), CreatedAt: b.CreatedAt, Payload: raw}).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		err = ErrBenchmarkConflict
	}
	return b, err
}

func (r *EvolutionRepo) EvoBenchmark(ctx context.Context, projectID, workflowID string, version int) (domain.EvoBenchmark, error) {
	var row evoBenchmarkRow
	var result domain.EvoBenchmark
	if err := r.DB.WithContext(ctx).Where("project_id = ? AND workflow_id = ? AND version = ?", projectID, workflowID, version).Take(&row).Error; err != nil {
		return result, err
	}
	if err := json.Unmarshal(row.Payload, &result); err != nil {
		return result, err
	}
	if result.ProjectID != projectID || result.WorkflowID != workflowID || result.Version != version {
		return result, errors.New("评测版本与项目不符")
	}
	return result, nil
}

type EvoBenchmarkVersion struct {
	Version   int       `json:"version"`
	Name      string    `json:"name"`
	Samples   int       `json:"samples"`
	CreatedAt time.Time `json:"createdAt"`
}

func (r *EvolutionRepo) EvoBenchmarkVersions(ctx context.Context, projectID, workflowID string) ([]EvoBenchmarkVersion, error) {
	var out []EvoBenchmarkVersion
	err := r.DB.WithContext(ctx).Model(&evoBenchmarkRow{}).Where("project_id = ? AND workflow_id = ?", projectID, workflowID).Select("version,name,samples,created_at").Order("version DESC").Find(&out).Error
	return out, err
}

type EvoBenchmarkCandidate struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// Only the selected candidate needs full replay and override details.
func (r *EvolutionRepo) BenchmarkCandidates(ctx context.Context, projectID, workflowID string) ([]EvoBenchmarkCandidate, error) {
	var out []EvoBenchmarkCandidate
	filter := r.sqlPayloadJSONText("workflowId")
	err := r.DB.WithContext(ctx).Model(&evoProposalRow{}).
		Where("project_id = ? AND ("+filter+" = ? OR COALESCE("+filter+", '') = '')", projectID, workflowID).
		Select("id,status," + r.sqlPayloadJSONText("title") + " AS title").
		Order("updated_at DESC,id DESC").Limit(100).Scan(&out).Error
	return out, err
}
