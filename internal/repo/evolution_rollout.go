package repo

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// Only live rows own the unique workflow key. Closing a trial releases its
// slot atomically and preserves its replay evidence for audit.
type evoFlowRolloutRow struct {
	ID             string  `gorm:"primaryKey;size:64"`
	ProjectID      string  `gorm:"size:64;index:idx_rollout_project,priority:1"`
	ActiveWorkflow *string `gorm:"size:128;uniqueIndex:idx_rollout_active"`
	Revision       int
	Started        time.Time `gorm:"index:idx_rollout_project,priority:2"`
	Payload        []byte    `gorm:"type:json"`
}

// Cache only the per-revision score, never the run output or credentials.
type storedFlow struct {
	domain.FlowRollout
	Window map[string]int `json:"window,omitempty"`
}

func readFlow(raw []byte, dst *domain.FlowRollout) error {
	var stored storedFlow
	if err := json.Unmarshal(raw, &stored); err != nil {
		return err
	}
	*dst = stored.FlowRollout
	dst.Scores = stored.Window
	return nil
}

func (evoFlowRolloutRow) TableName() string { return "evo_flow_rollouts" }

func (r *EvolutionRepo) SaveFlowRollout(ctx context.Context, f domain.FlowRollout) (domain.FlowRollout, error) {
	if f.ID == "" || f.WorkflowID == "" || f.ProjectID == "" || f.Actor <= 0 || f.Digest == "" || f.Stage == "" {
		return f, ErrEvoStale
	}
	previous := f.Revision
	f.Revision++
	row := evoFlowRolloutRow{ID: f.ID, ProjectID: f.ProjectID, Revision: f.Revision, Started: f.Started, Payload: mustJSON(storedFlow{FlowRollout: f, Window: f.Scores})}
	if f.Stage != domain.FlowClosed {
		row.ActiveWorkflow = &f.WorkflowID
	}
	db := r.DB.WithContext(ctx)
	if previous == 0 {
		err := db.Create(&row).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			err = ErrEvoBusy
		}
		return f, err
	}
	tx := db.Model(&evoFlowRolloutRow{}).Where("id=? AND project_id=? AND active_workflow=? AND revision=?", f.ID, f.ProjectID, f.WorkflowID, previous).
		Select("active_workflow", "revision", "payload").Updates(row)
	if tx.Error != nil {
		return f, tx.Error
	}
	if tx.RowsAffected != 1 {
		return f, ErrEvoStale
	}
	return f, nil
}

func (r *EvolutionRepo) ActiveFlowRollout(ctx context.Context, project, workflow string) (domain.FlowRollout, bool) {
	var row evoFlowRolloutRow
	var f domain.FlowRollout
	tx := r.DB.WithContext(ctx).Where("active_workflow=? AND project_id=?", workflow, project).Limit(1).Find(&row)
	if tx.Error != nil || tx.RowsAffected != 1 || readFlow(row.Payload, &f) != nil || f.ID != row.ID || f.ProjectID != project || f.WorkflowID != workflow || f.Revision != row.Revision {
		return f, false
	}
	return f, true
}

func (r *EvolutionRepo) FlowRollouts(ctx context.Context, project string) ([]domain.FlowRollout, error) {
	db := r.DB.WithContext(ctx)
	active := db.Where("active_workflow IS NOT NULL")
	if project != "" {
		active = active.Where("project_id=?", project)
	}
	var rows []evoFlowRolloutRow
	if err := active.Order("started DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	if project != "" {
		var recent []evoFlowRolloutRow
		if err := db.Where("project_id=? AND active_workflow IS NULL", project).Order("started DESC").Limit(10).Find(&recent).Error; err != nil {
			return nil, err
		}
		rows = append(rows, recent...)
	}
	items := make([]domain.FlowRollout, 0, len(rows))

	for _, row := range rows {
		var f domain.FlowRollout
		if err := readFlow(row.Payload, &f); err != nil {
			return nil, err
		}
		if f.ProjectID != row.ProjectID || f.ID != row.ID || f.Revision != row.Revision {
			return nil, ErrEvoStale
		}
		items = append(items, f)
	}
	return items, nil
}

// Look at the most recently completed runs. A slow trial must still be
// considered even when newer starts have filled the monitoring window.
type FlowTerminal struct {
	RunID    string
	Revision int
	Hash     string
}

func (r *EvolutionRepo) FlowTerminals(ctx context.Context, f domain.FlowRollout, limit int) ([]FlowTerminal, error) {
	var out []FlowTerminal
	err := r.DB.WithContext(ctx).Table("run_asset_pins AS p").
		Select("p.run_id,p.hash,r.revision").
		Joins("JOIN runs AS r ON r.id=p.run_id").
		Where("p.asset_kind=? AND p.asset_id=? AND r.workflow_id=? AND r.status IN ?", "flow", f.ID, f.WorkflowID, []string{"failed", "succeeded"}).
		Order("r.updated_at DESC, p.run_id DESC").Limit(limit).Scan(&out).Error
	return out, err
}

// LatestFlowBenchmarks loads at most one bounded evaluation per workflow,
// without a scan of full run histories or a query per workflow. Select the
// latest version first so a newer, unsuitable set supersedes an older one.
func (r *EvolutionRepo) LatestFlowBenchmarks(ctx context.Context, projectID, workflowID string) (map[string]domain.EvoBenchmark, error) {
	db := r.DB.WithContext(ctx)
	q := db.Model(&evoBenchmarkRow{}).Select("workflow_id, MAX(version) AS version").Where("project_id = ?", projectID)
	if workflowID != "" {
		q = q.Where("workflow_id = ?", workflowID)
	}
	var rows []evoBenchmarkRow
	err := db.Table("evo_benchmarks AS b").
		Select("b.workflow_id, b.version, b.payload").
		Joins("JOIN (?) AS latest ON latest.workflow_id = b.workflow_id AND latest.version = b.version", q.Group("workflow_id")).
		Where("b.project_id = ? AND b.samples BETWEEN 2 AND 3", projectID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]domain.EvoBenchmark, len(rows))
	for _, row := range rows {
		var b domain.EvoBenchmark
		if err := json.Unmarshal(row.Payload, &b); err != nil {
			return nil, err
		}
		if b.ProjectID != projectID || b.WorkflowID != row.WorkflowID || b.Version != row.Version {
			return nil, ErrEvoStale
		}
		out[b.WorkflowID] = b
	}
	return out, nil
}

// HasFlowPin uses the leading columns of the asset-pin primary key. Closed
// rollouts still own their historical samples; do not filter by active stage.
func (r *EvolutionRepo) HasFlowPin(ctx context.Context, runID string) (bool, error) {
	var row runAssetPinRow
	tx := r.DB.WithContext(ctx).Select("run_id").Where("run_id = ? AND asset_kind = ?", runID, "flow").Limit(1).Find(&row)
	return tx.RowsAffected > 0, tx.Error
}
