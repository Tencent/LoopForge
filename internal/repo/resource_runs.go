package repo

import (
	"agentflow/internal/domain"
	"slices"
)

// Join inventory in bounded reads without loading snapshots, logs or archive blobs.
func (r *RunsRepo) ResourceRuns(ids []string) (map[string]domain.Run, map[string]WorkspaceCheckpoint, error) {
	runs := map[string]domain.Run{}
	checkpoints := map[string]WorkspaceCheckpoint{}
	for chunk := range slices.Chunk(ids, 250) {
		var rows []runRow
		if err := r.DB.Select("id", "kind", "workflow_id", "revision", "status", "execution_context", "updated_at", "workspace_cleaned_at", "workspace_cleanup_not_before", "workspace_edit_until").Where("id IN ?", chunk).Find(&rows).Error; err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			runs[row.ID] = runFromRow(row)
		}
		var metadata []WorkspaceCheckpoint
		if err := r.DB.Omit("archive").Where("run_id IN ?", chunk).Find(&metadata).Error; err != nil {
			return nil, nil, err
		}
		for _, m := range metadata {
			checkpoints[m.RunID] = m
		}
	}
	return runs, checkpoints, nil
}
