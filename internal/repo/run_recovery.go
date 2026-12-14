package repo

import (
	"context"
	"slices"
	"sort"
	"time"

	"agentflow/internal/domain"
)

// RunRecoveryCandidates is the cheap discovery pass for the worker's claim
// loop. Its results are hints only: the engine re-reads RunProgress before
// making a decision and must still acquire the lease. Do not load transcripts,
// node output, graphs, or artifact metadata for every historical run.
func (r *RunsRepo) RunRecoveryCandidates() ([]domain.Run, error) {
	// Old alignment runs may identify themselves in the frozen workflow ID,
	// the single repository, or any entry of the repository list. Only waiting
	// runs need the repository fields to decide whether to inspect the gate.
	mode, id := "JSON_EXTRACT(snapshot, '$.collaborationMode')", "JSON_EXTRACT(snapshot, '$.id')"
	if r.isMySQL() {
		mode, id = "JSON_UNQUOTE("+mode+")", "JSON_UNQUOTE("+id+")"
	}
	var rows []runRow
	err := r.DB.Select("id, kind, workflow_id, status, cancel_requested, created_at, "+
		"CASE WHEN status = 'waiting' THEN repository END AS repository, "+
		"CASE WHEN status = 'waiting' THEN repositories END AS repositories, "+
		"CASE WHEN JSON_VALID(snapshot) THEN JSON_OBJECT('id', "+id+", 'collaborationMode', "+mode+") END AS snapshot").
		Where("status IN ?", []string{"running", "waiting"}).
		Where("kind IS NULL OR kind <> ?", domain.RunKindWorkspace).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	runs := make([]domain.Run, 0, len(rows))
	for _, row := range rows {
		run := runFromRow(row)
		if !run.HistoricalGroup() {
			runs = append(runs, run)
		}
	}
	// Match Runs() ordering without filesorting JSON columns on MySQL.
	sort.Slice(runs, func(i, j int) bool { return runs[i].CreatedAt.After(runs[j].CreatedAt) })
	return runs, nil
}

// WorkspaceHandoffs returns only the IDs whose process-local file locks may
// be dropped. A nonempty peerOf requires a different live scheduler owner.
// This does not transfer a database lease or authorize deleting anything.
func (r *RunsRepo) WorkspaceHandoffs(ctx context.Context, ids []string, peerOf string, now time.Time) ([]string, error) {
	var result []string
	for batch := range slices.Chunk(ids, 250) {
		query := r.DB.WithContext(ctx).Model(&runRow{}).
			Where("id IN ? AND (kind IS NULL OR kind <> ?)", batch, domain.RunKindWorkspace).
			Where("workspace_edit_until IS NULL OR workspace_edit_until <= ?", now).
			Where("NOT EXISTS (SELECT 1 FROM run_workspace_checkpoints c WHERE c.run_id = runs.id AND c.lease_until > ?)", now)
		if peerOf != "" {
			query = query.Where("status = ? AND owner_instance_id <> '' AND owner_instance_id <> ? AND lease_until > ?", "running", peerOf, now)
		} else {
			query = query.Where("status NOT IN ?", []string{"succeeded", "cancelled"})
		}
		var found []string
		if err := query.Pluck("id", &found).Error; err != nil {
			return nil, err
		}
		result = append(result, found...)
	}
	return result, nil
}
