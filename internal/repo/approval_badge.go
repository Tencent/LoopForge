package repo

import (
	"context"
	"encoding/json"
	"strings"

	"agentflow/internal/domain"
)

// ApprovalBadgeRuns is a projection for the navigation badge, never a run
// detail. A waiting run can be paused or have no waiting_approval node.
// Keep those rows: approvalItems uses responsibleUserId for them.
func (r *RunsRepo) ApprovalBadgeRuns(ctx context.Context) ([]domain.Run, error) {
	db := r.DB.WithContext(ctx)
	text := func(column, path string) string {
		expr := "JSON_EXTRACT(" + column + ", '$." + path + "')"
		if r.isMySQL() {
			return "JSON_UNQUOTE(" + expr + ")"
		}
		return expr
	}
	var rows []struct {
		ID, Kind, Status, WorkflowID, SnapshotID, CollaborationMode string
		ProjectID, IssueID, RepositoryID, Purpose                   string
		ResponsibleUserID                                           int64
		PauseRequested                                              bool
	}
	columns := "id,kind,status,workflow_id,pause_requested, " +
		text("snapshot", "id") + " AS snapshot_id, " + text("snapshot", "collaborationMode") + " AS collaboration_mode, " +
		text("execution_context", "projectId") + " AS project_id, " + text("execution_context", "issueId") + " AS issue_id, " +
		text("execution_context", "responsibleUserId") + " AS responsible_user_id, " + text("execution_context", "purpose") + " AS purpose, " +
		text("repository", "repositoryId") + " AS repository_id"
	if err := db.Table("runs").Select(columns).Where("status = ? AND (kind IS NULL OR kind <> ?)", "waiting", domain.RunKindWorkspace).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Run, 0, len(rows))
	var ids, issueIDs []string
	for _, row := range rows {
		if row.Status != "waiting" || row.Kind == domain.RunKindWorkspace || row.CollaborationMode == "group" || row.WorkflowID == domain.BaselineAlignWorkflowID || row.SnapshotID == domain.BaselineAlignWorkflowID || row.Purpose == domain.RunPurposeEvolutionReplay {
			continue
		}
		run := domain.Run{ID: row.ID, Status: row.Status, PauseRequested: row.PauseRequested}
		run.ExecutionContext = domain.TelemetryContext{ProjectID: strings.TrimSpace(row.ProjectID), IssueID: row.IssueID, ResponsibleUserID: row.ResponsibleUserID}
		run.Repository.RepositoryID = row.RepositoryID
		if run.ExecutionContext.ProjectID == "" && row.IssueID != "" {
			issueIDs = append(issueIDs, row.IssueID)
		}
		out = append(out, run)
		ids = append(ids, row.ID)
	}
	issueProjects := map[string]string{}
	for i := 0; i < len(issueIDs); i += 500 {
		var issues []issueRow
		if err := db.Select("id", "project_id").Where("id IN ?", issueIDs[i:min(i+500, len(issueIDs))]).Find(&issues).Error; err != nil {
			return nil, err
		}
		for _, issue := range issues {
			issueProjects[issue.ID] = issue.ProjectID
		}
	}
	nodes := map[string]map[string]*domain.NodeRun{}
	for i := 0; i < len(ids); i += 500 {
		var gates []runNodeRow
		if err := db.Select("run_id", "node_id", "status").Where("run_id IN ? AND status = ?", ids[i:min(i+500, len(ids))], "waiting_approval").Find(&gates).Error; err != nil {
			return nil, err
		}
		for _, n := range gates {
			if nodes[n.RunID] == nil {
				nodes[n.RunID] = map[string]*domain.NodeRun{}
			}
			nodes[n.RunID][n.NodeID] = &domain.NodeRun{NodeID: n.NodeID, Status: n.Status}
		}
	}
	if err := r.badgeApprovers(ctx, nodes); err != nil {
		return nil, err
	}
	for i := range out {
		run := &out[i]
		run.ExecutionContext.ProjectID = domain.RunProjectID(*run, issueProjects[run.ExecutionContext.IssueID])
		run.Nodes = nodes[run.ID]
	}
	return out, nil
}

// Extract the frozen approval assignments, not prompts, commands or graphs.
// Older MySQL versions without JSON_TABLE keep the existing batched reader.
func (r *RunsRepo) badgeApprovers(ctx context.Context, nodes map[string]map[string]*domain.NodeRun) error {
	var ids []string
	for id := range nodes {
		ids = append(ids, id)
	}
	query := `SELECT r.id AS run_id, json_extract(n.value,'$.id') AS node_id, json_extract(n.value,'$.approvers') AS approvers
		FROM runs r JOIN json_each(r.snapshot,'$.nodes') n
		WHERE r.id IN ? AND json_extract(n.value,'$.type')='approval' AND json_extract(n.value,'$.approvers') IS NOT NULL`
	if r.isMySQL() {
		query = `SELECT r.id AS run_id, n.node_id, JSON_EXTRACT(r.snapshot,CONCAT('$.nodes[',n.ordinality-1,'].approvers')) AS approvers
			FROM runs r JOIN JSON_TABLE(r.snapshot,'$.nodes[*]' COLUMNS (
				ordinality FOR ORDINALITY, node_id VARCHAR(255) PATH '$.id', node_kind VARCHAR(32) PATH '$.type')) AS n
			WHERE r.id IN ? AND n.node_kind='approval'`
	}
	for i := 0; i < len(ids); i += 500 {
		var rows []struct {
			RunID, NodeID string
			Approvers     []byte
		}
		if err := r.DB.WithContext(ctx).Raw(query, ids[i:min(i+500, len(ids))]).Scan(&rows).Error; err != nil {
			if r.isMySQL() && summaryProjectionUnsupported(err) {
				return r.attachWaitingApprovers(nodes)
			}
			return err
		}
		for _, row := range rows {
			if node := nodes[row.RunID][row.NodeID]; node != nil && len(row.Approvers) > 0 {
				if err := json.Unmarshal(row.Approvers, &node.Approvers); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
