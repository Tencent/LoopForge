package repo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/observability"
	"agentflow/internal/textclip"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// ---------- Run header mapping ----------

func runFromRow(row runRow) domain.Run {
	run := domain.Run{
		ID: row.ID, Kind: row.Kind, WorkflowID: row.WorkflowID, Status: row.Status, Revision: row.Revision,
		Input: row.Input, ToolCalls: row.ToolCalls,
		TelemetrySequence: row.TelemetrySequence, LogSequence: row.LogSequence,
		OwnerInstanceID: row.OwnerInstanceID, Generation: row.Generation,
		WorkspaceHost: row.WorkspaceHost, WorkspaceRoot: row.WorkspaceRoot, WorkspaceEditorID: row.WorkspaceEditorID,
		HumanContext: row.HumanContext, CancelRequested: row.CancelRequested, PauseRequested: row.PauseRequested,
		SandboxID: row.SandboxID, AdmissionState: row.AdmissionState,
		ConcurrencyExempt: row.QuotaExempt != nil && *row.QuotaExempt,
	}
	if row.QueueEntered != nil {
		run.QueueEnteredAt = *row.QueueEntered
	}
	_ = json.Unmarshal(row.Repository, &run.Repository)
	if len(row.Repositories) > 0 {
		_ = json.Unmarshal(row.Repositories, &run.Repositories)
	}
	_ = json.Unmarshal(row.Snapshot, &run.WorkflowSnapshot)
	_ = json.Unmarshal(row.ExecutionContext, &run.ExecutionContext)
	_ = json.Unmarshal(row.UsageJSON, &run.Usage)
	if row.Created != nil {
		run.CreatedAt = *row.Created
	}
	if row.Updated != nil {
		run.UpdatedAt = *row.Updated
	}
	if row.WorkspaceEditUntil != nil {
		run.WorkspaceEditUntil = *row.WorkspaceEditUntil
	}
	if row.LeaseUntil != nil {
		run.LeaseUntil = *row.LeaseUntil
	}
	if row.WorkspaceCleaned != nil {
		run.WorkspaceCleanedAt = *row.WorkspaceCleaned
	}
	if row.CleanupNotBefore != nil {
		run.WorkspaceCleanupNotBefore = *row.CleanupNotBefore
	}
	return run
}

func runRowValues(run domain.Run) map[string]any {
	return map[string]any{
		"id": run.ID, "kind": run.Kind, "workflow_id": run.WorkflowID, "status": run.Status, "revision": run.Revision,
		"input": run.Input, "human_context": run.HumanContext,
		"quota_project_id": strings.TrimSpace(run.ExecutionContext.ProjectID), "quota_parent_run_id": strings.TrimSpace(run.ExecutionContext.ParentRunID),
		"quota_exempt": run.ConcurrencyExempt, "admission_state": run.AdmissionState, "queue_entered_at": timePtr(run.QueueEnteredAt),
		"quota_bucket":     runAdmissionBucketKey(run),
		"cancel_requested": run.CancelRequested, "pause_requested": run.PauseRequested, "sandbox_id": run.SandboxID,
		"repository": jsonBytes(run.Repository),
		// master 的 repositoriesJSON：空集合写 SQL NULL 而不是 '[]'。
		"repositories": repositoriesJSONValue(run.Repositories), "snapshot": jsonBytes(run.WorkflowSnapshot),
		"execution_context": jsonBytes(run.ExecutionContext), "usage_json": jsonBytes(run.Usage),
		"tool_calls": run.ToolCalls, "telemetry_sequence": run.TelemetrySequence, "log_sequence": run.LogSequence,
		"owner_instance_id": run.OwnerInstanceID, "lease_until": timePtr(run.LeaseUntil),
		"execution_generation": run.Generation, "workspace_host": run.WorkspaceHost, "workspace_root": run.WorkspaceRoot,
		"workspace_cleaned_at":         timePtr(run.WorkspaceCleanedAt),
		"workspace_cleanup_not_before": timePtr(run.WorkspaceCleanupNotBefore),
		"workspace_editor_id":          run.WorkspaceEditorID, "workspace_edit_until": timePtr(run.WorkspaceEditUntil),
		"created_at": timePtr(run.CreatedAt), "updated_at": timePtr(run.UpdatedAt),
	}
}

func takeRun(db *gorm.DB, id string) (runRow, bool) {
	var row runRow
	if err := db.Where("id = ?", id).Take(&row).Error; err != nil {
		return runRow{}, false
	}
	return row, true
}

// ---------- Reads ----------

func (r *RunsRepo) Runs() []domain.Run {
	var rows []runRow
	if err := r.DB.Find(&rows).Error; err != nil {
		return []domain.Run{}
	}
	out := make([]domain.Run, 0, len(rows))
	for _, row := range rows {
		run := runFromRow(row)
		if err := r.loadRunNodes(&run); err != nil {
			continue
		}
		if err := r.loadArtifactMeta(&run); err != nil {
			continue
		}
		out = append(out, run)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// RecoverableRuns returns non-workspace runs in live states ("running" or
// "waiting") for the engine recovery loop without scanning settled history or
// hydrating artifacts. Node statuses are batch-loaded only for align-only
// waiting runs that inspect waiting_approval nodes.
func (r *RunsRepo) RecoverableRuns() []domain.Run {
	var rows []runRow
	if err := r.DB.Where("status IN ? AND (kind IS NULL OR kind <> ?)", []string{"running", "waiting"}, domain.RunKindWorkspace).Find(&rows).Error; err != nil {
		return []domain.Run{}
	}
	out := make([]domain.Run, 0, len(rows))
	var waitingAlignIDs []string
	waitingIndex := make(map[string]int)
	for _, row := range rows {
		run := runFromRow(row)
		if run.HistoricalGroup() {
			continue
		}
		if run.Status == "waiting" && !run.CancelRequested && isAlignOnlyHeader(run) {
			waitingIndex[run.ID] = len(out)
			waitingAlignIDs = append(waitingAlignIDs, run.ID)
		}
		out = append(out, run)
	}
	if len(waitingAlignIDs) > 0 {
		for start := 0; start < len(waitingAlignIDs); start += 500 {
			batch := waitingAlignIDs[start:min(start+500, len(waitingAlignIDs))]
			var nodeRows []runNodeRow
			if err := r.DB.Select("run_id, node_id, status").Where("run_id IN ?", batch).Find(&nodeRows).Error; err != nil {
				continue
			}
			for _, nr := range nodeRows {
				idx, ok := waitingIndex[nr.RunID]
				if !ok {
					continue
				}
				if out[idx].Nodes == nil {
					out[idx].Nodes = map[string]*domain.NodeRun{}
				}
				out[idx].Nodes[nr.NodeID] = &domain.NodeRun{NodeID: nr.NodeID, Status: nr.Status}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func isAlignOnlyHeader(run domain.Run) bool {
	if run.WorkflowID == domain.BaselineAlignWorkflowID || run.WorkflowSnapshot.ID == domain.BaselineAlignWorkflowID {
		return true
	}
	if run.Repository.AlignOnly {
		return true
	}
	for _, rc := range run.Repositories {
		if rc.AlignOnly {
			return true
		}
	}
	return false
}

// ActiveWorkflowRuns returns lightweight headers for runs of workflowID in
// "running" or "waiting" states without hydrating nodes or artifacts.
func (r *RunsRepo) ActiveWorkflowRuns(workflowID string) []domain.Run {
	var rows []runRow
	if err := r.DB.Where("workflow_id = ? AND status IN ?", workflowID, []string{"running", "waiting"}).Find(&rows).Error; err != nil {
		return []domain.Run{}
	}
	out := make([]domain.Run, 0, len(rows))
	for _, row := range rows {
		out = append(out, runFromRow(row))
	}
	// Sorting full headers in MySQL can exhaust sort_buffer_size.
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

// RunSummaries returns list-safe Run data. The database removes large node
// output and workflow snapshots before transfer instead of loading them just to
// discard them in the HTTP layer.
func (r *RunsRepo) RunSummaries() ([]domain.Run, error) {
	return r.RunSummariesFor(domain.AnalyticsFilter{}, "")
}

// RunSummariesFor filters headers before loading child rows. Project fallback
// uses the same Go normalization as legacy runs, without hydrating issue payloads.
func (r *RunsRepo) RunSummariesFor(filter domain.AnalyticsFilter, issueID string) ([]domain.Run, error) {
	runs, _, err := r.runSummariesFor(filter, issueID)
	return runs, err
}

// RunSummariesWithEventsFor returns list-safe summaries together with the timing
// events already read to compute each Run.Timing. Callers that need both (the
// business-domain report) can therefore scan runs, run_nodes and run_events once
// instead of twice; the rows and projections are identical to RunSummariesFor.
func (r *RunsRepo) RunSummariesWithEventsFor(filter domain.AnalyticsFilter, issueID string) ([]domain.Run, map[string][]domain.RunEvent, error) {
	return r.runSummariesFor(filter, issueID)
}

func (r *RunsRepo) runSummariesFor(filter domain.AnalyticsFilter, issueID string) ([]domain.Run, map[string][]domain.RunEvent, error) {
	headers, err := r.RunSummaryHeadersFor(filter, issueID)
	if err != nil {
		return nil, nil, err
	}
	return r.HydrateRunSummaries(headers)
}

// RunSummaryHeadersFor filters and orders the run records before reading any
// related nodes, artifact counts or timing events.
func (r *RunsRepo) RunSummaryHeadersFor(filter domain.AnalyticsFilter, issueID string) ([]domain.Run, error) {
	if filter.ProjectIDs != nil && len(filter.ProjectIDs) == 0 && filter.PersonalOwnerID <= 0 {
		return []domain.Run{}, nil
	}
	q := r.DB
	if filter.ProjectIDs != nil {
		expr := r.sqlExecutionContextJSONText("projectId")
		if len(filter.ProjectIDs) == 0 {
			q = q.Where(expr + " IS NULL OR " + expr + " = ''")
		} else {
			q = q.Where(expr+" IN ? OR "+expr+" IS NULL OR "+expr+" = ''", filter.ProjectIDs)
		}
	}
	if filter.WorkflowID != "" {
		q = q.Where("workflow_id = ?", filter.WorkflowID)
	}
	if projectID := strings.TrimSpace(filter.ProjectID); projectID != "" {
		expr := r.sqlExecutionContextJSONText("projectId")
		// Keep legacy rows with an empty project stamp; filterRunsByScope
		// still resolves those through the linked issue.
		q = q.Where(expr+" = ? OR "+expr+" IS NULL OR "+expr+" = ''", projectID)
	}
	if !filter.From.IsZero() {
		q = q.Where("created_at >= ?", filter.From)
	}
	if !filter.To.IsZero() {
		q = q.Where("created_at <= ? OR created_at IS NULL", filter.To)
	}
	if issueID != "" {
		expr := r.sqlExecutionContextJSONText("issueId")
		q = q.Where(expr+" = ?", issueID)
	}
	var rows []runRow
	// 与 master 的 runSummaryHeaderColumns 一致：列表携带控制位与
	// human_context、多仓 repositories，且 input 在 SQL 层截断到 500 字符
	//（master 用 LEFT(input, 500)，使 handler 的 clip 不再追加省略号）。
	// Keep the frozen LOOP identity, collaboration mode, and publication metadata
	// used in analytics. The graph, scripts, and commands stay in the database.
	snapshotExpr := `json_object('id', json_extract(snapshot, '$.id'), 'name', json_extract(snapshot, '$.name'),
		'collaborationMode', json_extract(snapshot, '$.collaborationMode'), 'status', json_extract(snapshot, '$.status'),
		'version', json_extract(snapshot, '$.version'), 'publishedRevision', json_extract(snapshot, '$.publishedRevision')) AS snapshot`
	if r.isMySQL() {
		snapshotExpr = `JSON_OBJECT('id', JSON_UNQUOTE(JSON_EXTRACT(snapshot, '$.id')), 'name', JSON_UNQUOTE(JSON_EXTRACT(snapshot, '$.name')),
			'collaborationMode', JSON_UNQUOTE(JSON_EXTRACT(snapshot, '$.collaborationMode')), 'status', JSON_UNQUOTE(JSON_EXTRACT(snapshot, '$.status')),
			'version', JSON_EXTRACT(snapshot, '$.version'), 'publishedRevision', JSON_EXTRACT(snapshot, '$.publishedRevision')) AS snapshot`
	}
	// Read each filtered header once. The final in-memory sort below
	// preserves newest-first ordering and its ID tie-breaker without a
	// MySQL filesort over JSON/TEXT columns or a second header fetch.
	if err := q.Select("id", "kind", "workflow_id", "status", "admission_state", "queue_entered_at", "quota_exempt", "cancel_requested", "pause_requested", "human_context", "revision", "SUBSTR(input, 1, 500) AS input", "repository", "repositories", snapshotExpr, "execution_context", "usage_json", "tool_calls", "telemetry_sequence", "log_sequence", "owner_instance_id", "lease_until", "execution_generation", "workspace_host", "workspace_root", "workspace_cleaned_at", "created_at", "updated_at").Find(&rows).Error; err != nil {
		return nil, err
	}
	candidates := make([]domain.Run, 0, len(rows))
	for _, row := range rows {
		run := runFromRow(row)
		if run.ExecutionContext.IsEvolutionReplay() && !filter.IncludeEvolutionReplays {
			continue
		}
		if issueID != "" && run.ExecutionContext.IssueID != issueID {
			continue
		}
		if filter.WorkflowID != "" && run.WorkflowID != filter.WorkflowID {
			continue
		}
		if !analyticsRunInWindow(run, filter) {
			continue
		}
		candidates = append(candidates, run)
	}
	filter.ProjectID = strings.TrimSpace(filter.ProjectID)
	if filter.ProjectID != "" || filter.ProjectIDs != nil || filter.PersonalOwnerID != 0 {
		var err error
		candidates, err = r.filterRunsByScope(candidates, filter)
		if err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(filter.UserID) != "" {
		candidates = r.filterRunsByResponsibleUser(candidates, filter.UserID)
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].CreatedAt.Equal(candidates[j].CreatedAt) {
			return candidates[i].ID > candidates[j].ID
		}
		return candidates[i].CreatedAt.After(candidates[j].CreatedAt)
	})
	if len(candidates) == 0 && strings.TrimSpace(filter.ProjectID) == "" {
		return nil, nil
	}
	return candidates, nil
}

// HydrateRunSummaries attaches list-safe details to runs in their input order.
func (r *RunsRepo) HydrateRunSummaries(candidates []domain.Run) ([]domain.Run, map[string][]domain.RunEvent, error) {
	if len(candidates) == 0 {
		return candidates, nil, nil
	}
	ids := make([]string, 0, len(candidates))
	for _, run := range candidates {
		ids = append(ids, run.ID)
	}
	nodes, err := r.runNodeSummaries(ids)
	if err != nil {
		return nil, nil, err
	}
	artifactCounts, err := r.artifactCounts(ids)
	if err != nil {
		return nil, nil, err
	}
	timingEvents, err := r.runTimingEvents(ids)
	if err != nil {
		return nil, nil, err
	}
	if err := r.attachWaitingApprovers(nodes); err != nil {
		return nil, nil, err
	}
	now := time.Now().UTC()
	out := candidates
	for i := range out {
		run := &out[i]
		// Keep only the summary fields of each node (drop heavy output).
		for nodeID, node := range nodes[run.ID] {
			if run.Nodes == nil {
				run.Nodes = map[string]*domain.NodeRun{}
			}
			run.Nodes[nodeID] = node
		}
		if run.Nodes == nil {
			run.Nodes = map[string]*domain.NodeRun{}
		}
		run.ArtifactCount = artifactCounts[run.ID]
		timing := domain.ComputeRunTiming(*run, timingEvents[run.ID], now)
		run.Timing = &timing
	}
	return out, timingEvents, nil
}

// RunStatuses returns the status of every run without loading run bodies.
func (r *RunsRepo) RunStatuses() map[string]string {
	out := map[string]string{}
	_ = loadRunStatuses(r.DB, out)
	return out
}

func loadRunStatuses(db *gorm.DB, out map[string]string) error {
	var rows []struct{ ID, Status string }
	if err := db.Model(&runRow{}).Select("id", "status").Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		out[row.ID] = row.Status
	}
	return nil
}

// ReadRunStatus reads a single run without loading its graph or event history.
func (r *RunsRepo) ReadRunStatus(ctx context.Context, id string) (status string, found bool, err error) {
	var row runRow
	err = r.DB.WithContext(ctx).Select("status").Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	return row.Status, err == nil, err
}

// ReadChildRunWait checks both runs in one snapshot without loading their graphs,
// events or artifacts. A missing parent does not imply explicit cancellation.
func (r *RunsRepo) ReadChildRunWait(ctx context.Context, parentID, childID string) (parentCancelled bool, childStatus string, childFound bool, err error) {
	var rows []struct {
		ID              string
		Status          string
		CancelRequested bool
	}
	err = r.DB.WithContext(ctx).Model(&runRow{}).
		Select("id", "status", "cancel_requested").
		Where("id IN ?", []string{parentID, childID}).Find(&rows).Error
	if err != nil {
		return false, "", false, err
	}
	for _, row := range rows {
		if row.ID == parentID {
			parentCancelled = row.CancelRequested || row.Status == "cancelled"
		}
		if row.ID == childID {
			childStatus, childFound = row.Status, true
		}
	}
	return parentCancelled, childStatus, childFound, nil
}

// ReadChildRunHandoff rechecks the child after polling. Only successful runs
// need their workflow snapshot and artifact bodies for the SOP handoff.
func (r *RunsRepo) ReadChildRunHandoff(ctx context.Context, id string) (domain.Run, error) {
	var row runRow
	db := r.DB.WithContext(ctx)
	err := db.Select("id", "status", "snapshot").Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Run{}, nil
	}
	if err != nil {
		return domain.Run{}, err
	}
	child := runFromRow(row)
	if child.Status == "succeeded" {
		if err := r.loadArtifactContentsFrom(db, &child); err != nil {
			return domain.Run{}, err
		}
	}
	return child, nil
}

// RunsWithActiveNodes reports runs that still have running or pending_input nodes.
func (r *RunsRepo) RunsWithActiveNodes() map[string]bool {
	out := map[string]bool{}
	_ = loadRunsWithActiveNodes(r.DB, out)
	return out
}

func loadRunsWithActiveNodes(db *gorm.DB, out map[string]bool) error {
	var ids []string
	if err := db.Table("run_nodes").Distinct().
		Where("status IN ?", []string{"running", "pending_input"}).
		Pluck("run_id", &ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		out[id] = true
	}
	return nil
}

// RunStatesForTasks reads only linked runs. Failed and cancelled runs need
// an extra check for nodes still working before their tasks can settle.
func (r *RunsRepo) RunStatesForTasks(ids []string) (map[string]string, map[string]bool, error) {
	statuses := make(map[string]string, len(ids))
	for batch := range slices.Chunk(ids, 500) {
		if err := loadRunStatuses(r.DB.Where("id IN ?", batch), statuses); err != nil {
			return nil, nil, err
		}
	}
	var check []string
	for id, status := range statuses {
		if status == "failed" || status == "cancelled" {
			check = append(check, id)
		}
	}
	active := make(map[string]bool)
	for batch := range slices.Chunk(check, 500) {
		if err := loadRunsWithActiveNodes(r.DB.Where("run_id IN ?", batch), active); err != nil {
			return nil, nil, err
		}
	}
	return statuses, active, nil
}

func (r *RunsRepo) Run(id string) (domain.Run, bool) {
	row, ok := takeRun(r.DB, id)
	if !ok {
		return domain.Run{}, false
	}
	run := runFromRow(row)
	if err := r.loadRunNodes(&run); err != nil {
		return domain.Run{}, false
	}
	if err := r.loadRunHeavy(&run); err != nil {
		return domain.Run{}, false
	}
	return run, true
}

// RunHeader reads identity, execution scope and workspace binding without loading the snapshot,
// nodes, events or artifacts. A missing run is returned as an empty header.
func (r *RunsRepo) RunHeader(id string) (domain.Run, error) {
	var row runRow
	err := r.DB.Select("id", "kind", "workflow_id", "execution_context", "workspace_host", "workspace_root", "workspace_cleaned_at").
		Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Run{}, nil
	}
	return runFromRow(row), err
}

// ReadChildRunBinding returns only what a parent needs to reattach a LOOP
// node after a pause or lease change. Only a confirmed miss has no ID or error.
func (r *RunsRepo) ReadChildRunBinding(ctx context.Context, id string) (domain.Run, error) {
	var row runRow
	err := r.DB.WithContext(ctx).Select("id", "workflow_id", "status", "pause_requested").
		Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Run{}, nil
	}
	if err != nil {
		return domain.Run{}, err
	}
	return runFromRow(row), nil
}

// RunWorkflowProjectID reads the frozen project association without loading
// the workflow graph or execution data.
func (r *RunsRepo) RunWorkflowProjectID(id string) (string, error) {
	project := "JSON_EXTRACT(snapshot, '$.projectId')"
	if r.isMySQL() {
		project = "JSON_UNQUOTE(" + project + ")"
	}
	var row struct{ ProjectID string }
	err := r.DB.Table("runs").Select(project+" AS project_id").Where("id = ?", id).Scan(&row).Error
	return strings.TrimSpace(row.ProjectID), err
}

// RunWithNodes reads only the run header and node state for workspace checks.
func (r *RunsRepo) RunWithNodes(id string) (domain.Run, error) {
	return r.runWithNodes(id, r.DB)
}

// RunObservationState loads only the nodes addressed by a frozen batch.
// Progress writes upsert those nodes and never delete absent ones. No event
// history or artifact payload is needed to append logs or update usage.
func (r *RunsRepo) RunObservationState(id string, nodes []string) (domain.Run, error) {
	return r.runWithNodes(id, r.DB.Where("node_id IN ?", nodes))
}

func (r *RunsRepo) runWithNodes(id string, nodes *gorm.DB) (domain.Run, error) {
	var row runRow
	err := r.DB.Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Run{}, nil
	}
	if err != nil {
		return domain.Run{}, err
	}
	run := runFromRow(row)
	err = r.loadRunNodesFrom(nodes, &run)
	return run, err
}

// RunState returns the durable aggregate needed by the execution engine.
// Worker logs are append-only and are never read by engine decisions, so
// loading the entire log history on every state transition only makes long
// runs progressively slower.
func (r *RunsRepo) RunState(id string) (domain.Run, bool) {
	return r.runState(id, true)
}

// RunProgress is the execution state without artifact bodies. Polling and
// observation writes use it, while consumers of files can still load them.
func (r *RunsRepo) RunProgress(id string) (domain.Run, bool) {
	return r.runState(id, false)
}

func (r *RunsRepo) runState(id string, withArtifactContents bool) (domain.Run, bool) {
	run, err := r.RunWithNodes(id)
	if err != nil || run.ID == "" {
		return domain.Run{}, false
	}
	// Engine decisions only need nodes, events and artifacts. Loading thousands
	// of historical telemetry rows on every lease/heartbeat-adjacent state read
	// made long LOOP runs miss their 30s lease: finishAt then refused to persist
	// succeeded, and ResumeInterruptedRuns parked a completed graph forever.
	// Live telemetry still lands through the observation queue (sequence comes
	// from the header); the paginated API keeps the history.
	var eventRows []runEventRow
	if err := r.DB.Where("run_id = ?", run.ID).Order("seq").Find(&eventRows).Error; err != nil {
		return domain.Run{}, false
	}
	for _, row := range eventRows {
		var ev domain.RunEvent
		if json.Unmarshal(row.Payload, &ev) == nil {
			run.Events = append(run.Events, ev)
		}
	}
	if withArtifactContents {
		err = r.loadArtifactContents(&run)
	} else {
		err = r.loadArtifactMeta(&run)
	}
	if err != nil {
		return domain.Run{}, false
	}
	return run, true
}

// RunView returns header/nodes/artifacts for the UI without hydrating logs.
func (r *RunsRepo) RunView(id string) (domain.Run, bool) {
	row, ok := takeRun(r.DB, id)
	if !ok {
		return domain.Run{}, false
	}
	run := runFromRow(row)
	if err := r.loadRunNodesFrom(r.runViewNodesQuery(), &run); err != nil {
		return domain.Run{}, false
	}
	if err := r.loadArtifactMeta(&run); err != nil {
		return domain.Run{}, false
	}
	run.MarkStaleArtifacts()
	events, err := r.runTimingEvents([]string{run.ID})
	if err != nil {
		return domain.Run{}, false
	}
	timing := domain.ComputeRunTiming(run, events[run.ID], time.Now().UTC())
	run.Timing = &timing
	if run.WorkflowSnapshot.CollaborationMode == "group" {
		var rows []runEventRow
		if err := r.DB.Where("run_id = ?", id).Order("seq DESC").Limit(80).Find(&rows).Error; err != nil {
			return domain.Run{}, false
		}
		for i := len(rows) - 1; i >= 0; i-- {
			var event domain.RunEvent
			if json.Unmarshal(rows[i].Payload, &event) == nil {
				run.Events = append(run.Events, event)
			}
		}
	} else {
		if run.WorkflowSnapshot.AutoSelectSandbox {
			if err := r.loadRunViewEvent(&run, domain.RunEventSandboxSelected, "seq"); err != nil {
				return domain.Run{}, false
			}
		}
		if run.FailedBeforeAutoAssignment() {
			if err := r.loadRunViewEvent(&run, domain.RunEventFailed, "seq DESC"); err != nil {
				return domain.Run{}, false
			}
		}
		if run.Status == "succeeded" {
			if err := r.loadRunViewEvent(&run, domain.RunEventUndeliveredChanges, "seq DESC"); err != nil {
				log.Printf("run view %s: load undelivered changes warning: %v", id, err)
			}
		}
	}
	return run, true
}

func (r *RunsRepo) loadRunViewEvent(run *domain.Run, kind, order string) error {
	var row runEventRow
	result := r.DB.Select("payload").Where("run_id = ? AND type = ?", run.ID, kind).
		Order(order).Limit(1).Find(&row)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		var event domain.RunEvent
		if json.Unmarshal(row.Payload, &event) == nil {
			run.Events = append(run.Events, event)
		}
	}
	return nil
}

// RunStreamView matches the SSE contract, which delivers only the latest 80
// log/telemetry records and artifact metadata, never the historical bodies.
func (r *RunsRepo) RunStreamView(id string) (domain.Run, bool) {
	run, ok := r.RunView(id)
	if !ok {
		return domain.Run{}, false
	}
	var logs []runLogRow
	if err := r.DB.Where("run_id = ?", id).Order("seq DESC").Limit(80).Find(&logs).Error; err != nil {
		return domain.Run{}, false
	}
	for i := len(logs) - 1; i >= 0; i-- {
		var record domain.LogRecord
		if json.Unmarshal(logs[i].Payload, &record) == nil {
			run.Logs = append(run.Logs, record)
		}
	}
	var events []runTelemetryRow
	if err := r.DB.Where("run_id = ?", id).Order("seq DESC").Limit(80).Find(&events).Error; err != nil {
		return domain.Run{}, false
	}
	for i := len(events) - 1; i >= 0; i-- {
		var event domain.TelemetryEvent
		if json.Unmarshal(events[i].Payload, &event) == nil {
			run.Telemetry = append(run.Telemetry, event)
		}
	}
	return run, true
}

// RunRevisions returns the current revision of every existing run in ids in
// one query; missing ids are absent from the map. nil means the query failed.
func (r *RunsRepo) RunRevisions(ids []string) map[string]int {
	out := make(map[string]int, len(ids))
	if len(ids) == 0 {
		return out
	}
	var rows []runRow
	if err := r.DB.Select("id", "revision").Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil
	}
	for _, row := range rows {
		out[row.ID] = row.Revision
	}
	return out
}

func (r *RunsRepo) RunRevision(id string) (int, bool) {
	var row runRow
	err := r.DB.Select("revision").Where("id = ?", id).Take(&row).Error
	return row.Revision, err == nil
}

// SupersededIssueRunIDs lists settled runs of an issue that a newer dispatch
// has replaced. A failed run keeps its workspace and container only so it can
// be retried; starting the issue over withdraws that reason, and nothing else
// would ever release them.
func (r *RunsRepo) SupersededIssueRunIDs(issueID, keepRunID string) []string {
	issueID = strings.TrimSpace(issueID)
	if issueID == "" {
		return nil
	}
	expr := r.sqlExecutionContextJSONText("issueId")
	var ids []string
	q := r.DB.Model(&runRow{}).
		Where(expr+" = ?", issueID).
		Where("status IN ?", []string{"failed", "cancelled"}).
		Where("workspace_cleaned_at IS NULL")
	if keep := strings.TrimSpace(keepRunID); keep != "" {
		q = q.Where("id <> ?", keep)
	}
	if err := q.Pluck("id", &ids).Error; err != nil {
		return nil
	}
	return ids
}

// LiveSandboxRunIDs protects existing workspaces and those being restored
// before the restoration can clear the cleanup marker. A nil result means
// the lookup failed and no sandbox may safely be reclaimed.
func (r *RunsRepo) LiveSandboxRunIDs() []string {
	ids := make([]string, 0)
	if err := r.liveSandboxRuns("runs.id", "").Scan(&ids).Error; err != nil {
		return nil
	}
	return ids
}

// Keep both sets in the same read snapshot. Separating the predicates lets
// MySQL use indexes on workspace_cleaned_at and lease_until independently.
// The sets are disjoint and there is only one checkpoint row per run.
// Only pass constant SQL expressions to projection and filter.
func (r *RunsRepo) liveSandboxRuns(projection, filter string) *gorm.DB {
	selectRuns := func() *gorm.DB {
		q := r.DB.Model(&runRow{}).Select(projection)
		if filter != "" {
			q = q.Where(filter)
		}
		return q
	}
	active := selectRuns().Where("runs.workspace_cleaned_at IS NULL")
	restoring := selectRuns().
		Joins("JOIN run_workspace_checkpoints AS cp ON cp.run_id = runs.id").
		Where("runs.workspace_cleaned_at IS NOT NULL AND cp.lease_until > ?", time.Now().UTC())
	return r.DB.Raw("? UNION ALL ?", active, restoring)
}

// LiveSandboxDockerfiles returns the Dockerfiles frozen into runs that still
// own a workspace. Their images must outlive catalog edits: once an idle
// container is discarded, the retry recreates it from the same image.
func (r *RunsRepo) LiveSandboxDockerfiles() ([]domain.DockerfileDefinition, error) {
	// SQLite's json_extract unquotes strings. Preserve the JSON type so an
	// invalid string recipe cannot be mistaken for an object or null.
	expr := "snapshot -> '$.sandboxSnapshot.dockerfile'"
	if r.isMySQL() {
		expr = "JSON_EXTRACT(snapshot, '$.sandboxSnapshot.dockerfile')"
	}
	var rows []struct {
		ID         string
		Dockerfile []byte
	}
	if err := r.liveSandboxRuns("runs.id, "+expr+" AS dockerfile", expr+" IS NOT NULL").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.DockerfileDefinition, 0, len(rows))
	for _, row := range rows {
		var d domain.SandboxDockerfile
		if err := json.Unmarshal(row.Dockerfile, &d); err != nil {
			return nil, fmt.Errorf("decode frozen Dockerfile for run %q: %w", row.ID, err)
		}
		if strings.TrimSpace(d.Content) != "" {
			out = append(out, domain.DockerfileDefinition{Content: d.Content, Files: d.Files})
		}
	}
	return out, nil
}

// IdleSandboxRunIDs returns runs that may still have an idle sandbox even
// though their workspace has not been reclaimed. The checkout of a released
// LOOP can be archived before the waiting timeout. Include children as
// candidates too; the worker rechecks their ancestors before discarding.
func (r *RunsRepo) IdleSandboxRunIDs(terminalBefore, waitingBefore time.Time) []string {
	var ids []string
	if err := r.DB.Model(&runRow{}).
		Where("workspace_cleaned_at IS NULL").
		Where(r.DB.Where("status IN ? AND updated_at <= ?", []string{"failed", "succeeded", "cancelled"}, terminalBefore).
			Or("status = ? AND updated_at <= ?", "waiting", waitingBefore).
			Or(r.idleBorrowedSandboxes())).
		Pluck("id", &ids).Error; err != nil {
		return nil
	}
	return ids
}

func (r *RunsRepo) idleBorrowedSandboxes() *gorm.DB {
	parent := "COALESCE(quota_parent_run_id, " + r.sqlExecutionContextJSONText("parentRunId") + ", '')"
	return r.DB.Where("status IN ? AND (admission_state = ? OR "+parent+" <> '')", []string{"waiting", "failed"}, "released").
		Where(r.sqlExecutionContextJSONText("executionPinned") + " IS NOT NULL").
		Where(r.sqlExecutionContextJSONText("workspaceRunId") + " <> ''")
}

// IdleBorrowedSandboxRuns returns the frozen sandbox and binding used to
// distinguish native checkouts from possible inherited Docker mounts.
func (r *RunsRepo) IdleBorrowedSandboxRuns(owner string) ([]domain.Run, error) {
	var rows []runRow
	if err := r.DB.Select("id", "workspace_root", "sandbox_id", "snapshot").
		Where("workspace_cleaned_at IS NULL").
		Where(r.sqlExecutionContextJSONText("workspaceRunId")+" = ?", owner).
		Where(r.idleBorrowedSandboxes()).Find(&rows).Error; err != nil {
		return nil, err
	}
	runs := make([]domain.Run, len(rows))
	for i, row := range rows {
		runs[i] = runFromRow(row)
	}
	return runs, nil
}

// TerminalWorkspaceCleanupRuns returns uncleaned successful and cancelled runs
// for immediate cleanup or preview finalization recovery.
func (r *RunsRepo) TerminalWorkspaceCleanupRuns() []domain.Run {
	var rows []runRow
	err := r.DB.Where("status IN ? AND workspace_cleaned_at IS NULL", []string{"succeeded", "cancelled"}).Find(&rows).Error
	if err != nil {
		return nil
	}
	result := make([]domain.Run, 0, len(rows))
	for _, row := range rows {
		result = append(result, runFromRow(row))
	}
	return result
}

// FailedRunnerCleanupRunIDs returns run IDs whose durable Runner workspace
// cleanup task failed or was canceled so a later sweep can reset and retry it
// without scanning already-cleaned historical runs.
func (r *RunsRepo) FailedRunnerCleanupRunIDs() []string {
	var rows []runnerTaskRow
	if err := r.DB.Select("id", "payload").
		Where("status IN ? AND id LIKE ?", []string{domain.RunnerTaskFailed, domain.RunnerTaskCanceled}, "rt-cleanup-%").
		Find(&rows).Error; err != nil {
		return nil
	}
	seen := make(map[string]bool, len(rows))
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		task := runnerTaskFromRow(row)
		runID := strings.TrimSpace(task.RunID)
		if task.Action == domain.RunnerTaskActionCleanupRun && runID != "" && !seen[runID] {
			seen[runID] = true
			ids = append(ids, runID)
		}
	}
	return ids
}

func isTopLevelSOP(run domain.Run) bool {
	return run.ExecutionContext.ParentRunID == "" && !run.IsWorkspace() && run.WorkflowID != domain.FreeCollaborationWorkflowID
}

// IdleReclaimableSOPRuns lists stopped LOOPs old enough for checkpoint cleanup.
// The engine checks workspace use and active descendants before saving.
func (r *RunsRepo) IdleReclaimableSOPRuns(idleBefore time.Time) []domain.Run {
	return r.topLevelSOPCleanupRuns(r.DB.Where("status IN ? AND workspace_cleaned_at IS NULL AND updated_at <= ? AND (workspace_cleanup_not_before IS NULL OR workspace_cleanup_not_before <= ?)",
		[]string{"failed", "waiting"}, idleBefore, time.Now().UTC()))
}

// CleanedSOPRunsHoldingAdmission finds cleanup claims still holding a slot.
func (r *RunsRepo) CleanedSOPRunsHoldingAdmission() []domain.Run {
	return r.topLevelSOPCleanupRuns(r.DB.Where("status NOT IN ? AND workspace_cleaned_at IS NOT NULL AND (admission_state IS NULL OR admission_state NOT IN ?)",
		[]string{"running", "queued"}, []string{"released", "unstarted"}))
}

func (r *RunsRepo) topLevelSOPCleanupRuns(query *gorm.DB) []domain.Run {
	var rows []runRow
	if err := query.Where("(kind IS NULL OR kind <> ?) AND (workflow_id IS NULL OR workflow_id <> ?) AND (quota_parent_run_id IS NULL OR quota_parent_run_id = '')",
		domain.RunKindWorkspace, domain.FreeCollaborationWorkflowID).Find(&rows).Error; err != nil {
		return nil
	}
	var runs []domain.Run
	for _, row := range rows {
		run := runFromRow(row)
		if isTopLevelSOP(run) { // Legacy rows may carry the parent only in execution_context.
			runs = append(runs, run)
		}
	}
	return runs
}

// RunsAwaitingBuiltPreview returns runs whose static-site build already
// succeeded and whose workspace is still on disk, but which have no preview
// row yet. The run may still be waiting on a later gate.
func (r *RunsRepo) RunsAwaitingBuiltPreview() []string {
	var ids []string
	err := r.DB.Model(&runRow{}).
		Select("DISTINCT runs.id").
		Joins("JOIN run_nodes ON run_nodes.run_id = runs.id AND run_nodes.node_id = ? AND run_nodes.status = ?", domain.PreviewBuildNodeID, "succeeded").
		Joins("LEFT JOIN run_previews ON run_previews.run_id = runs.id").
		Where("runs.workspace_cleaned_at IS NULL AND runs.status <> ? AND run_previews.id IS NULL", "cancelled").
		Pluck("runs.id", &ids).Error
	if err != nil {
		return nil
	}
	return ids
}

// ClaimRunWorkspaceCleanup atomically makes an expired terminal workspace
// unavailable before cleanup starts. This prevents a concurrent retry from
// reusing a directory while a local deletion or durable Runner cleanup is in
// flight.
func (r *RunsRepo) ClaimRunWorkspaceCleanup(runID string, now time.Time) (bool, error) {
	result := r.DB.Model(&runRow{}).
		Where("id = ? AND status IN ? AND workspace_cleaned_at IS NULL AND (workspace_cleanup_not_before IS NULL OR workspace_cleanup_not_before <= ?)",
			runID, []string{"succeeded", "cancelled"}, now).
		Updates(map[string]any{"workspace_cleaned_at": now, "sandbox_id": ""})
	return result.RowsAffected == 1, result.Error
}

// ResetRunWorkspaceCleanup makes a claimed workspace eligible for a later
// sweep when cleanup could not be safely scheduled or completed.
func (r *RunsRepo) ResetRunWorkspaceCleanup(runID string) error {
	return r.DB.Model(&runRow{}).Where("id = ?", runID).Update("workspace_cleaned_at", nil).Error
}

// ResetSettledRunWorkspaceCleanup retries a failed Runner cleanup without
// clearing the marker of an activation or restoration already in progress.
func (r *RunsRepo) ResetSettledRunWorkspaceCleanup(runID string, cleanedAt, now time.Time) error {
	lease := r.DB.Model(&WorkspaceCheckpoint{}).Select("1").Where("run_id = ? AND lease_until > ?", runID, now)
	return r.DB.Model(&runRow{}).Where("id = ? AND status NOT IN ? AND workspace_cleaned_at = ?",
		runID, []string{"running", "queued"}, cleanedAt).Where("NOT EXISTS (?)", lease).Update("workspace_cleaned_at", nil).Error
}

func (r *RunsRepo) loadRunNodes(run *domain.Run) error {
	return r.loadRunNodesFrom(r.DB, run)
}

// Keep one extra character beyond each HTTP character limit so the existing
// clipRunText still decides whether to append an ellipsis, including UTF-8.
// Engine state reads retain the complete payload through loadRunNodes.
func (r *RunsRepo) runViewNodesQuery() *gorm.DB {
	parts := []string{"payload"}
	for _, field := range []struct {
		name  string
		limit int
	}{{"output", domain.RunOutputPreviewChars + 1}, {"error", 1201}, {"feedback", 801}, {"activity", 301}} {
		path := "'$." + field.name + "'"
		extract := "JSON_EXTRACT(payload, " + path + ")"
		text := extract
		if r.isMySQL() {
			text = "JSON_UNQUOTE(" + extract + ")"
		}
		parts = append(parts, path, fmt.Sprintf("CASE WHEN JSON_TYPE(%s) = 'STRING' THEN SUBSTR(%s, 1, %d) ELSE %s END", extract, text, field.limit, extract))
		if !r.isMySQL() {
			parts[len(parts)-1] = fmt.Sprintf("CASE WHEN JSON_TYPE(payload, %s) = 'text' THEN SUBSTR(%s, 1, %d) ELSE %s END", path, text, field.limit, extract)
		}
		if field.name == "output" {
			// Read the suffix from the stored payload before clipping its prefix.
			tail := fmt.Sprintf("CASE WHEN status = 'failed' AND SUBSTR(%s, %d, 1) <> '' THEN SUBSTR(%s, -%d) END", text, field.limit, text, domain.RunFailureTailChars)
			parts = append(parts, "'$.outputTail'", tail)
		}
	}
	return r.DB.Select("run_id, node_id, JSON_SET(" + strings.Join(parts, ", ") + ") AS payload")
}

func (r *RunsRepo) loadRunNodesFrom(q *gorm.DB, run *domain.Run) error {
	var rows []runNodeRow
	if err := q.Where("run_id = ?", run.ID).Find(&rows).Error; err != nil {
		return err
	}
	run.Nodes = map[string]*domain.NodeRun{}
	for _, row := range rows {
		var node domain.NodeRun
		if json.Unmarshal(row.Payload, &node) != nil {
			continue
		}
		run.Nodes[row.NodeID] = &node
	}
	return nil
}

// runNodeSummaries projects a whitelist in SQL: worker output, feedback and
// session state never cross the database connection on a summary path.
func (r *RunsRepo) runNodeSummaries(ids []string) (map[string]map[string]*domain.NodeRun, error) {
	byRun := map[string]map[string]*domain.NodeRun{}
	projection := `JSON_OBJECT(
		'reworkCount', JSON_EXTRACT(payload, '$.reworkCount'),
		'provider', JSON_EXTRACT(payload, '$.provider'),
		'model', JSON_EXTRACT(payload, '$.model'),
		'recoveryState', JSON_EXTRACT(payload, '$.recoveryState'),
		'childRunId', JSON_EXTRACT(payload, '$.childRunId'),
		'usage', JSON_EXTRACT(payload, '$.usage'),
		'toolCalls', JSON_EXTRACT(payload, '$.toolCalls'),
		'startedAt', JSON_EXTRACT(payload, '$.startedAt'),
		'finishedAt', JSON_EXTRACT(payload, '$.finishedAt'),
		'error', SUBSTR(%s, 1, 160)) AS payload`
	errorExpr := "json_extract(payload, '$.error')"
	if r.isMySQL() {
		errorExpr = "JSON_UNQUOTE(JSON_EXTRACT(payload, '$.error'))"
	}
	for start := 0; start < len(ids); start += 500 {
		batch := ids[start:min(start+500, len(ids))]
		var rows []runNodeRow
		if err := r.DB.Select("run_id, node_id, status, attempt, "+fmt.Sprintf(projection, errorExpr)).Where("run_id IN ?", batch).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			var node domain.NodeRun
			if json.Unmarshal(row.Payload, &node) != nil {
				continue
			}
			summary := summarizeNode(node, row.NodeID, row.Status, row.Attempt)
			if byRun[row.RunID] == nil {
				byRun[row.RunID] = map[string]*domain.NodeRun{}
			}
			byRun[row.RunID][row.NodeID] = &summary
		}
	}
	return byRun, nil
}

// attachWaitingApprovers reads the frozen graph only for runs that wait on an
// approval node, so list views can tell designated approvers apart without
// transferring every snapshot.
func (r *RunsRepo) attachWaitingApprovers(byRun map[string]map[string]*domain.NodeRun) error {
	var waiting []string
	for runID, nodes := range byRun {
		for _, node := range nodes {
			if node != nil && node.Status == "waiting_approval" {
				waiting = append(waiting, runID)
				break
			}
		}
	}
	for start := 0; start < len(waiting); start += 500 {
		var rows []runRow
		if err := r.DB.Select("id", "snapshot").Where("id IN ?", waiting[start:min(start+500, len(waiting))]).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			var snapshot struct {
				Nodes []domain.WorkflowNode `json:"nodes"`
			}
			if json.Unmarshal(row.Snapshot, &snapshot) != nil {
				continue
			}
			domain.AttachWaitingApprovers(byRun[row.ID], domain.WorkflowDefinition{Nodes: snapshot.Nodes})
		}
	}
	return nil
}

// summarizeNode keeps only the fields a list view needs, matching the previous
// MySQL JSON_OBJECT projection (error text truncated, no worker output).
func summarizeNode(node domain.NodeRun, nodeID, status string, attempt int) domain.NodeRun {
	summary := domain.NodeRun{
		NodeID: nodeID, Status: status, Attempt: attempt,
		ReworkCount: node.ReworkCount, Provider: node.Provider, Model: node.Model, RecoveryState: node.RecoveryState,
		ChildRunID: node.ChildRunID,
		Usage:      node.Usage, ToolCalls: node.ToolCalls,
		StartedAt: node.StartedAt, FinishedAt: node.FinishedAt,
	}
	if len(node.Error) > 160 {
		summary.Error = node.Error[:160]
	} else {
		summary.Error = node.Error
	}
	return summary
}

func (r *RunsRepo) loadRunHeavy(run *domain.Run) error {
	run.Events, run.Telemetry, run.Logs, run.Artifacts = nil, nil, nil, nil
	var eventRows []runEventRow
	if err := r.DB.Where("run_id = ?", run.ID).Order("seq").Find(&eventRows).Error; err != nil {
		return err
	}
	for _, row := range eventRows {
		var ev domain.RunEvent
		if json.Unmarshal(row.Payload, &ev) == nil {
			run.Events = append(run.Events, ev)
		}
	}
	var telemetryRows []runTelemetryRow
	if err := r.DB.Where("run_id = ?", run.ID).Order("seq").Find(&telemetryRows).Error; err != nil {
		return err
	}
	for _, row := range telemetryRows {
		var ev domain.TelemetryEvent
		if json.Unmarshal(row.Payload, &ev) == nil {
			run.Telemetry = append(run.Telemetry, ev)
		}
	}
	var logRows []runLogRow
	if err := r.DB.Where("run_id = ?", run.ID).Order("seq").Find(&logRows).Error; err != nil {
		return err
	}
	for _, row := range logRows {
		var rec domain.LogRecord
		if json.Unmarshal(row.Payload, &rec) == nil {
			run.Logs = append(run.Logs, rec)
		}
	}
	return r.loadArtifactContents(run)
}

func (r *RunsRepo) loadArtifactMeta(run *domain.Run) error {
	var rows []runArtifactRow
	if err := r.DB.Select("id", "run_id", "node_id", "attempt", "name", "path", "media_type", "size_bytes", "sha256", "repository_dir", "blob_id", "created_at").
		Where("run_id = ?", run.ID).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		run.Artifacts = append(run.Artifacts, artifactFromRow(row, false))
	}
	run.ArtifactCount = len(run.Artifacts)
	return nil
}

func (r *RunsRepo) loadArtifactContents(run *domain.Run) error {
	return r.loadArtifactContentsFrom(r.DB, run)
}

func (r *RunsRepo) loadArtifactContentsFrom(db *gorm.DB, run *domain.Run) error {
	var rows []runArtifactRow
	if err := db.Where("run_id = ?", run.ID).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		art := artifactFromRow(row, true)
		if err := r.hydrateArtifact(&art); err != nil {
			return fmt.Errorf("read artifact %s: %w", art.ID, err)
		}
		run.Artifacts = append(run.Artifacts, art)
	}
	return nil
}

func (r *RunsRepo) artifactCounts(ids []string) (map[string]int, error) {
	type countRow struct {
		RunID string
		Count int
	}
	counts := make(map[string]int)
	for start := 0; start < len(ids); start += 500 {
		var rows []countRow
		if err := r.DB.Table("run_artifacts").Select("run_id, COUNT(*) AS count").Where("run_id IN ?", ids[start:min(start+500, len(ids))]).Group("run_id").Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			counts[row.RunID] = row.Count
		}
	}
	return counts, nil
}

// runTimingEvents reads only the columns ComputeRunTiming needs. The payload
// column is skipped; run.resumed heartbeats are excluded by the type filter.
func (r *RunsRepo) runTimingEvents(ids []string) (map[string][]domain.RunEvent, error) {
	out := make(map[string][]domain.RunEvent)
	for start := 0; start < len(ids); start += 500 {
		var rows []runEventRow
		if err := r.DB.Select("run_id", "seq", "node_id", "type", "ts").
			Where("run_id IN ? AND type IN ?", ids[start:min(start+500, len(ids))], domain.RunTimingEventTypes).
			Order("run_id, seq").Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.Ts == nil {
				continue
			}
			out[row.RunID] = append(out[row.RunID], domain.RunEvent{RunID: row.RunID, NodeID: row.NodeID, Type: row.Type, Timestamp: *row.Ts})
		}
	}
	return out, nil
}

// RunProjectIDs batches authorization metadata without loading run snapshots,
// nodes, events or artifact content. Missing runs are absent from the map.
func (r *RunsRepo) RunProjectIDs(ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	project := r.sqlExecutionContextJSONText("projectId")
	for start := 0; start < len(ids); start += 500 {
		var rows []struct {
			ID        string
			ProjectID string
		}
		if err := r.DB.Table("runs").Select("id, "+project+" AS project_id").
			Where("id IN ?", ids[start:min(start+500, len(ids))]).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.ID] = row.ProjectID
		}
	}
	return out, nil
}

// RunExists performs a primary-key lookup without loading nodes or snapshots.
func (r *RunsRepo) RunExists(id string) bool {
	var row runRow
	return r.DB.Select("id").Where("id = ?", id).Take(&row).Error == nil
}

// TelemetryEventExists provides the durable half of event-id idempotency.
// RunState intentionally does not hydrate telemetry, so checking only the
// in-memory aggregate would accept the same worker event after a flush.
func (r *RunsRepo) TelemetryEventExists(runID, eventID string) bool {
	runID, eventID = strings.TrimSpace(runID), strings.TrimSpace(eventID)
	if runID == "" || eventID == "" {
		return false
	}
	expr := "json_extract(payload, '$.id')"
	if r.isMySQL() {
		expr = "JSON_UNQUOTE(JSON_EXTRACT(payload, '$.id'))"
	}
	var count int64
	err := r.DB.Table("run_telemetry").Where("run_id = ? AND "+expr+" = ?", runID, eventID).Limit(1).Count(&count).Error
	return err == nil && count > 0
}

func artifactFromRow(row runArtifactRow, withContent bool) domain.Artifact {
	art := domain.Artifact{
		ID: row.ID, RunID: row.RunID, NodeID: row.NodeID, Attempt: row.Attempt,
		Name: row.Name, Path: row.Path, MediaType: row.MediaType, Size: row.SizeBytes,
		SHA256: row.SHA256, RepositoryDir: row.RepositoryDir, BlobID: row.BlobID,
	}
	if withContent {
		art.Content = row.Content
	}
	if row.Created != nil {
		art.CreatedAt = *row.Created
	}
	return art
}

func (r *RunsRepo) Artifact(runID, artifactID string) (domain.Artifact, bool) {
	var row runArtifactRow
	if err := r.DB.Where("run_id = ? AND id = ?", runID, artifactID).Take(&row).Error; err != nil {
		return domain.Artifact{}, false
	}
	art := artifactFromRow(row, true)
	if err := r.hydrateArtifact(&art); err != nil {
		return domain.Artifact{}, false
	}
	return art, true
}

func (r *RunsRepo) hydrateArtifact(art *domain.Artifact) error {
	if art.BlobID == "" {
		return nil
	}
	_, body, err := r.OpenArtifactBlob(context.Background(), art.RunID, art.BlobID)
	if err != nil {
		return err
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	// A hydrated snapshot can be copied into another run and archived there.
	art.Content, art.BlobID = string(data), ""
	return nil
}

func (r *RunsRepo) OpenArtifactContent(ctx context.Context, runID, artifactID string) (domain.Artifact, io.ReadCloser, error) {
	var row runArtifactRow
	if err := r.DB.WithContext(ctx).Where("run_id = ? AND id = ?", runID, artifactID).Take(&row).Error; err != nil {
		return domain.Artifact{}, nil, err
	}
	art := artifactFromRow(row, false)
	if art.BlobID != "" {
		blob, body, err := r.OpenArtifactBlob(ctx, runID, art.BlobID)
		art.Size = blob.Size
		return art, body, err
	}
	art.Size = int64(len(row.Content))
	return art, io.NopCloser(strings.NewReader(row.Content)), nil
}

// TaskRunContexts reads the authorization fields for tasks without a linked
// project. Match the normal run list by excluding evolution replays.
func (r *RunsRepo) TaskRunContexts(ids []string) (map[string]domain.TelemetryContext, error) {
	out := make(map[string]domain.TelemetryContext, len(ids))
	for batch := range slices.Chunk(ids, 500) {
		var rows []runRow
		if err := r.DB.Select("id", "execution_context").Where("id IN ?", batch).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			var ctx domain.TelemetryContext
			if err := json.Unmarshal(row.ExecutionContext, &ctx); err != nil || ctx.IsEvolutionReplay() {
				continue
			}
			out[row.ID] = ctx
		}
	}
	return out, nil
}

// RunIssueProjectIDs is only needed for legacy runs without a stamped
// project. A list of current runs normally needs no issue query at all.
func (r *RunsRepo) RunIssueProjectIDs(runs []domain.Run) (map[string]string, error) {
	var ids []string
	for _, run := range runs {
		if domain.RunProjectID(run, "") == "" && run.ExecutionContext.IssueID != "" {
			ids = append(ids, run.ExecutionContext.IssueID)
		}
	}
	return r.issues.IssueProjectIDs(ids)
}

func (r *RunsRepo) filterRunsByScope(runs []domain.Run, filter domain.AnalyticsFilter) ([]domain.Run, error) {
	issueProject, err := r.RunIssueProjectIDs(runs)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Run, 0, len(runs))
	for _, run := range runs {
		projectID := domain.RunProjectID(run, issueProject[run.ExecutionContext.IssueID])
		if filter.MatchesPersonalRun(projectID, run.IsWorkspace(), run.ExecutionContext.ResponsibleUserID) {
			out = append(out, run)
		}
	}
	return out, nil
}

// filterRunsByResponsibleUser keeps runs whose executor or linked issue assignee matches.
func (r *RunsRepo) filterRunsByResponsibleUser(runs []domain.Run, userID string) []domain.Run {
	want := strings.TrimSpace(userID)
	if want == "" {
		return runs
	}
	issueIDs := make([]string, 0)
	seen := map[string]struct{}{}
	for _, run := range runs {
		id := strings.TrimSpace(run.ExecutionContext.IssueID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		issueIDs = append(issueIDs, id)
	}
	assignees := map[string]int64{}
	if r.DB != nil && len(issueIDs) > 0 {
		for start := 0; start < len(issueIDs); start += 500 {
			var issues []issueRow
			_ = r.DB.Select("id", "assignee_user_id").Where("id IN ?", issueIDs[start:min(start+500, len(issueIDs))]).Find(&issues).Error
			for _, issue := range issues {
				if issue.AssigneeUserID != nil {
					assignees[issue.ID] = *issue.AssigneeUserID
				}
			}
		}
	}
	out := make([]domain.Run, 0, len(runs))
	for _, run := range runs {
		issue := domain.Issue{AssigneeUserID: assignees[strings.TrimSpace(run.ExecutionContext.IssueID)]}
		if analyticsRunMatchesUser(run, want, issue) {
			out = append(out, run)
		}
	}
	return out
}

// ---------- Writes ----------

// PutRun writes the complete current Run to the database before returning.
// There is no process-local production copy: the next read queries the
// database again.
func (r *RunsRepo) PutRun(v domain.Run) error {
	v.UpdatedAt = time.Now().UTC()
	v.Revision++
	return r.writeRun(v)
}

// CreateRun admits and inserts a new run. A start must never turn into an
// update of an existing run, even when both have the same lease generation.
func (r *RunsRepo) CreateRun(v domain.Run) error {
	return r.putGuardedRun(v, runWriteGuard{createOnly: true})
}

type runWriteGuard struct {
	createOnly      bool
	revision        int
	clearControls   bool
	unlessCancelled bool
	waitingOwner    string
	waitingTTL      time.Duration
	wasPaused       bool
}

func (g runWriteGuard) stale(current *runRow) bool {
	if g.unlessCancelled {
		return current.CancelRequested || current.Status == "cancelled"
	}
	if g.waitingOwner != "" && (current.Status != "waiting" || current.PauseRequested != g.wasPaused || current.CancelRequested) {
		return true
	}
	return current.Revision != g.revision
}

// writeRun persists the run header plus whatever telemetry/logs/events arrived
// since the last write. A run is the one entity written on a hot path, so the
// header and its append-only children go in a single transaction.
//
// Most writes keep or release a slot and take no admission lock. A write that
// turns out to claim one (new running run, restart of a released/unstarted
// run) is rolled back and retried with its bucket locked first, so a bucket
// lock is never awaited while a run row is held. Child writes lock their
// ancestor chain top-down before locking the child row, and transient MySQL
// deadlocks (error 1213) are retried on the rolled-back transaction.
func (r *RunsRepo) writeRun(run domain.Run, guard ...runWriteGuard) error {
	lockKey := ""
	var ancestors []string
	if runNeedsParentAdmissionLock(run) {
		ancestors = []string{strings.TrimSpace(run.ExecutionContext.ParentRunID)}
	}
	return RetryDeadlock(func() error {
		for attempt := 0; ; attempt++ {
			err := r.writeRunOnce(run, lockKey, ancestors, guard...)
			var need *admissionLockRequired
			if errors.As(err, &need) && attempt < 3 {
				lockKey = need.key
				continue
			}
			var needParents *parentLockRequired
			if errors.As(err, &needParents) && attempt < 3 {
				resolved, resolveErr := r.resolveAncestorRunIDs(run.ID, needParents.parentID)
				if resolveErr != nil {
					return resolveErr
				}
				ancestors = resolved
				continue
			}
			return err
		}
	})
}

func (r *RunsRepo) writeRunOnce(run domain.Run, lockKey string, ancestors []string, guard ...runWriteGuard) error {
	workspaceAdmission := run.UsesConversationWorkspace() && run.ExecutionContext.ParentRunID == "" &&
		(run.Status == "running" || run.Status == "queued")
	// Under MySQL REPEATABLE READ, a missing run ID takes a gap lock on runs,
	// so concurrent inserts (child LOOPs, workspaces, or queued dispatches)
	// can deadlock against each other. READ COMMITTED avoids those gap locks
	// and lets admission and ancestor checks observe every prior commit.
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if lockKey != "" {
			if err := lockAdmissionGate(r.deps, tx, lockKey); err != nil {
				return err
			}
		}
		lockedParents, parentErrs, err := r.lockParentRunsForUpdate(tx, run.ID, ancestors)
		if err != nil {
			return err
		}
		current, err := r.takeRunForUpdate(tx, run.ID)
		if err == nil {
			if len(guard) > 0 && guard[0].createOnly {
				return ErrRunIDConflict
			}
			if len(guard) > 0 && guard[0].stale(&current) {
				return ErrRunDecisionStale
			}
			if run.Generation != current.Generation {
				return ErrRunLeaseLost
			}
			leaseExpired := current.OwnerInstanceID != "" && (current.LeaseUntil == nil || !current.LeaseUntil.After(time.Now().UTC()))
			if len(guard) > 0 && guard[0].waitingOwner != "" {
				if current.OwnerInstanceID != "" && current.OwnerInstanceID != guard[0].waitingOwner && !leaseExpired {
					return ErrRunLeaseHeld
				}
			} else if leaseExpired && !domain.TerminalRunStatus(run.Status) {
				return ErrRunLeaseLost
			}
			if run.WorkspaceCleanedAt.IsZero() && current.WorkspaceCleaned != nil {
				run.WorkspaceCleanedAt = *current.WorkspaceCleaned
			}
			if run.WorkspaceCleanupNotBefore.IsZero() && current.CleanupNotBefore != nil {
				run.WorkspaceCleanupNotBefore = *current.CleanupNotBefore
			}
			if run.IsWorkspace() {
				keepConversationRunFields(&run, current)
			}
		} else if err != gorm.ErrRecordNotFound {
			return err
		}
		if workspaceAdmission && current.Status != "running" && current.Status != "queued" {
			if err := r.checkConversationWorkspaceForSOP(tx, run, current.ID == ""); err != nil {
				return err
			}
		}
		if len(guard) > 0 && !guard[0].createOnly {
			if err != nil {
				return ErrRunDecisionStale
			}
			if guard[0].clearControls && (run.Status == "running" || (!run.PauseRequested && !run.CancelRequested)) {
				updates := map[string]any{
					"cancel_requested": false, "pause_requested": false,
					"workspace_editor_id": 0, "workspace_edit_until": nil,
				}
				if g := guard[0]; g.waitingOwner != "" {
					// A waiting run always starts a fresh dispatch generation.
					updates["owner_instance_id"] = g.waitingOwner
					updates["lease_until"] = time.Now().UTC().Add(g.waitingTTL)
					updates["execution_generation"] = current.Generation + 1
				}
				if err := tx.Model(&runRow{}).Where("id = ?", run.ID).Updates(updates).Error; err != nil {
					return err
				}
			}
		}
		if err := r.prepareRunAdmission(tx, &run, current, err == nil, lockKey, lockedParents, parentErrs); err != nil {
			return err
		}
		if run.Status == "queued" {
			if err := tx.Model(&runRow{}).Where("id = ?", run.ID).Updates(map[string]any{"owner_instance_id": "", "lease_until": nil, "cancel_requested": false, "pause_requested": false}).Error; err != nil {
				return err
			}
		}
		return r.persistRun(tx, run, current)
	}, r.admissionTxOptions()...)
}

func (r *RunsRepo) persistRun(tx *gorm.DB, run domain.Run, current runRow) error {
	// Scan into exported fields. Otherwise GORM leaves all cursors zero
	// and replays historical events and their notification work on each save.
	var cur struct {
		Logs, Telemetry, Events int64
		LastEventID             string
	}
	if current.ID != "" {
		if err := tx.Raw(`SELECT
		COALESCE((SELECT MAX(seq) FROM run_logs WHERE run_id=?), 0) AS logs,
		COALESCE((SELECT MAX(seq) FROM run_telemetry WHERE run_id=?), 0) AS telemetry,
		COALESCE((SELECT MAX(seq) FROM run_events WHERE run_id=? AND seq<?), -1) + 1 AS events,
        COALESCE((SELECT event_id FROM run_events WHERE run_id=? AND seq<? ORDER BY seq DESC LIMIT 1), '') AS last_event_id`,
			run.ID, run.ID, run.ID, len(run.Events), run.ID, len(run.Events)).Scan(&cur).Error; err != nil {
			return err
		}
		// A full snapshot may replace a waiting event with a different
		// outcome at the same index. Only skip a matching history prefix.
		// The replacement must still go through the notification outbox.
		if cur.Events > 0 && (cur.LastEventID == "" || run.Events[cur.Events-1].ID != cur.LastEventID) {
			cur.Events = 0
		}
	}
	// On conflict only the run header is refreshed. Lease fields
	// (owner_instance_id, lease_until, execution_generation) and workspace
	// bindings are owned by the lease operations and must survive PutRun.
	// The control flags (cancel_requested/pause_requested) are likewise
	// excluded: they are written exclusively via RequestRunControl/
	// ClearRunControl, so a worker PutRun can never clobber an API-side
	// cancel/pause request (master's writeRun has the same omission).
	var err error
	if current.ID == "" {
		err = tx.Table("runs").Create(runRowValues(run)).Error
		// Under READ COMMITTED another writer can insert between the
		// missing-row read and this INSERT. Only retry a run key collision.
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrRunIDConflict
		}
	} else {
		err = upsertColumns(tx, "runs", runRowValues(run), []string{
			"kind", "workflow_id", "status", "revision", "input", "human_context", "sandbox_id", "repository", "repositories", "snapshot",
			"execution_context", "usage_json", "tool_calls", "telemetry_sequence",
			"log_sequence", "workspace_cleaned_at", "updated_at", "admission_state", "queue_entered_at", "quota_project_id", "quota_parent_run_id", "quota_exempt", "quota_bucket",
		})
	}
	if err != nil {
		return fmt.Errorf("write run %s: %w", run.ID, err)
	}
	if current.ID == "" {
		if err := r.freezeRunIssueAssets(tx, run); err != nil {
			return fmt.Errorf("freeze run %s issue attachments: %w", run.ID, err)
		}
	}
	// Nodes: upsert every node of the run.
	for id, node := range run.Nodes {
		if node == nil {
			continue
		}
		if err := upsert(tx, "run_nodes", map[string]any{
			"run_id": run.ID, "node_id": id, "status": node.Status, "attempt": node.Attempt, "payload": mustJSON(node),
		}); err != nil {
			return err
		}
	}
	// Events: append-only by index.
	if int64(len(run.Events)) > cur.Events {
		for i := cur.Events; i < int64(len(run.Events)); i++ {
			ev := run.Events[i]
			if err := r.notifications.enqueueRunNotifications(tx, run, ev, i); err != nil {
				return err
			}
			if err := upsert(tx, "run_events", map[string]any{
				"run_id": run.ID, "seq": i, "event_id": ev.ID, "node_id": ev.NodeID,
				"type": ev.Type, "message": eventMessageColumn(ev.Message), "payload": mustJSON(ev), "ts": timePtr(ev.Timestamp),
			}); err != nil {
				return err
			}
		}
	}
	if current.ID != "" && current.Status != "queued" && run.Status == "queued" && run.AdmissionState == "queued" {
		if err := appendAdmissionRunEvent(tx, run.ID, "run.queued", queuedMessage(runAdmissionBucketKey(run)), run.QueueEnteredAt); err != nil {
			return err
		}
	}
	if err := writeProgressRows(tx, "run_telemetry", run.ID, cur.Telemetry, run.Telemetry, func(ev *domain.TelemetryEvent) int64 { return ev.Sequence }); err != nil {
		return err
	}
	if err := writeProgressRows(tx, "run_logs", run.ID, cur.Logs, run.Logs, func(rec *domain.LogRecord) int64 { return rec.Sequence }); err != nil {
		return err
	}
	return writeRunArtifacts(tx, run)
}

func writeRunArtifacts(tx *gorm.DB, run domain.Run) error {
	if len(run.Artifacts) == 0 {
		return nil
	}
	var ids []string
	if err := tx.Table("run_artifacts").Where("run_id = ?", run.ID).Pluck("id", &ids).Error; err != nil {
		return err
	}
	stored := make(map[string]bool, len(ids))
	for _, id := range ids {
		stored[id] = true
	}
	for _, art := range run.Artifacts {
		id := normalizeArtifactID(art.ID, run.ID, art.NodeID, art.Attempt, art.Name)
		if stored[id] {
			continue
		}
		if err := writeRunArtifact(tx, run.ID, id, art); err != nil {
			return err
		}
		stored[id] = true
	}
	return nil
}

func writeRunArtifact(tx *gorm.DB, runID, id string, art domain.Artifact) error {
	values := map[string]any{
		"id": id, "run_id": runID, "node_id": textclip.Prefix(art.NodeID, 64), "attempt": art.Attempt,
		"name": textclip.Prefix(art.Name, 128), "path": textclip.Prefix(art.Path, 512), "media_type": textclip.Prefix(art.MediaType, 128),
		"size_bytes": art.Size, "sha256": textclip.Prefix(art.SHA256, 64), "repository_dir": textclip.Prefix(art.RepositoryDir, 128),
		"content": "", "blob_id": textclip.Prefix(art.BlobID, 64), "created_at": timePtr(art.CreatedAt),
	}
	if art.BlobID != "" {
		return upsert(tx, "run_artifacts", values)
	}
	if len(art.Content) <= domain.MaxInlineRunnerArtifactBytes && utf8.ValidString(art.Content) {
		values["content"] = art.Content
		err := upsert(tx, "run_artifacts", values)
		const mysqlDataTooLong = 1406
		var sqlErr *mysql.MySQLError
		if art.Content == "" || !errors.As(err, &sqlErr) || sqlErr.Number != mysqlDataTooLong ||
			!strings.Contains(sqlErr.Message, "'content'") {
			return err
		}
		// Old MySQL TEXT columns reject inline bodies over 65,535 bytes.
		// The failed statement leaves the transaction usable for chunk storage.
		values["content"] = ""
	}
	blob, err := saveArtifactBlob(tx, runID, id, strings.NewReader(art.Content))
	if err != nil {
		return fmt.Errorf("save artifact %s: %w", art.Name, err)
	}
	values["blob_id"], values["size_bytes"], values["sha256"] = blob.ID, blob.Size, blob.SHA256
	return upsert(tx, "run_artifacts", values)
}

func normalizeArtifactID(id, runID, nodeID string, attempt int, name string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		id = fmt.Sprintf("%s-%s-%d-%s", runID, nodeID, attempt, name)
	}
	if len(id) <= 64 {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	return "art-" + hex.EncodeToString(sum[:20])
}

// run_events.message is a bounded TEXT projection. Keep the entire event
// in payload for timeline reads, including when a legacy Runner sends a
// message that exceeds the projection or ends with a partial character.
func eventMessageColumn(message string) string {
	return textclip.Prefix(strings.ToValidUTF8(message, "\uFFFD"), 65535)
}

// DeleteRun removes a settled run together with all of its children (nodes,
// events, telemetry, logs, artifacts and issue inputs). Live runs must be
// cancelled first so engine scheduler state stays consistent. Deleting only
// releases a slot, so no admission lock is needed; the row lock and status
// re-check keep a queued run from being promoted mid-delete.
func (r *RunsRepo) DeleteRun(id string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		row, err := r.takeRunForUpdate(tx, id)
		if err != nil {
			return err
		}
		if row.Status == "running" || row.Status == "waiting" || row.Status == "queued" {
			return fmt.Errorf("run %s is %s: cancel it before deleting", id, row.Status)
		}
		if row.Kind == domain.RunKindWorkspace {
			inUse, err := workspaceSOPRunExists(r.workspaceSOPRuns(tx, id, nil))
			if err != nil {
				return err
			}
			if inUse {
				return fmt.Errorf("工作区仍有关联的 LOOP 运行：%w", ErrWorkspaceInUse)
			}
		}
		for _, table := range []string{"run_nodes", "run_events", "run_telemetry", "run_logs", "run_artifacts", "run_artifact_blob_chunks", "run_artifact_blobs", "run_evals", "run_workspace_checkpoint_chunks", "run_workspace_checkpoints", "run_issue_assets"} {
			if err := tx.Table(table).Where("run_id = ?", id).Delete(nil).Error; err != nil {
				return fmt.Errorf("runs delete %s: %w", id, err)
			}
		}
		return tx.Where("id = ?", id).Delete(&runRow{}).Error
	})
}

// ---------- Run leases ----------

func (r *RunsRepo) takeRunForUpdate(tx *gorm.DB, id string) (runRow, error) {
	var row runRow
	err := r.locking(tx.Where("id = ?", id)).Take(&row).Error
	return row, err
}

func (r *RunsRepo) TryAcquireRunLease(runID, instanceID string, generation int, ttl time.Duration) error {
	if strings.TrimSpace(instanceID) == "" || ttl <= 0 {
		return ErrRunLeaseLost
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		current, err := r.takeRunForUpdate(tx, runID)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return fmt.Errorf("run not found")
			}
			return err
		}
		if current.Status != "running" && current.Status != "waiting" && current.Status != "failed" && current.Status != "cancelled" && current.Status != "succeeded" {
			return fmt.Errorf("run cannot be leased")
		}
		now := time.Now().UTC()
		live := current.LeaseUntil != nil && current.LeaseUntil.After(now)
		if current.OwnerInstanceID != "" && current.OwnerInstanceID != instanceID && live {
			return ErrRunLeaseHeld
		}
		if generation != current.Generation && !(current.Generation == 0 && generation == 1) {
			return ErrRunLeaseLost
		}
		newGeneration := current.Generation
		if current.OwnerInstanceID == instanceID {
			if generation != current.Generation {
				return ErrRunLeaseLost
			}
			// A restarted container can reuse the same host and PID. Only
			// reacquiring a live running lease may keep its dispatch generation.
			if current.Status != "running" || !live {
				newGeneration++
			}
		} else if current.Generation == 0 {
			newGeneration = 1
		} else {
			newGeneration++
		}
		return tx.Model(&runRow{}).Where("id = ?", runID).Updates(map[string]any{
			"owner_instance_id": instanceID, "lease_until": now.Add(ttl), "execution_generation": newGeneration,
		}).Error
	})
}

func (r *RunsRepo) RenewRunLease(runID, instanceID string, generation int, ttl time.Duration) error {
	if instanceID == "" || ttl <= 0 {
		return ErrRunLeaseLost
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		// Start the TTL after acquiring the row. A busy writer can otherwise
		// spend the renewal interval before the UPDATE even takes effect.
		current, err := r.takeRunForUpdate(tx.Select("owner_instance_id", "execution_generation", "lease_until"), runID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrRunLeaseLost
		}
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if current.OwnerInstanceID != instanceID || current.Generation != generation ||
			current.LeaseUntil == nil || !current.LeaseUntil.After(now) {
			return ErrRunLeaseLost
		}
		res := tx.Model(&runRow{}).
			Where("id = ? AND owner_instance_id = ? AND execution_generation = ?", runID, instanceID, generation).
			Update("lease_until", now.Add(ttl))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrRunLeaseLost
		}
		return nil
	})
}

// QueueRunnerTaskAtLease serializes a node dispatch with lease takeover. An
// old scheduler must either enqueue before the recovery scan, or lose the
// lease and enqueue nothing, even if it spent a long time preparing the task.
func (r *RunsRepo) QueueRunnerTaskAtLease(task domain.RunnerTask, instanceID string, generation int) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		current, err := r.takeRunForUpdate(tx.Select("status", "owner_instance_id", "execution_generation", "lease_until"), task.RunID)
		if err != nil {
			return err
		}
		if instanceID == "" || generation <= 0 || current.Status != "running" ||
			current.OwnerInstanceID != instanceID || current.Generation != generation ||
			current.LeaseUntil == nil || !current.LeaseUntil.After(time.Now().UTC()) {
			return ErrRunLeaseLost
		}
		return r.runners.putRunnerTask(tx, task)
	})
}

func (r *RunsRepo) ReleaseRunLease(runID, instanceID string, generation int) error {
	res := r.DB.Model(&runRow{}).
		Where("id = ? AND owner_instance_id = ? AND execution_generation = ?", runID, instanceID, generation).
		Updates(map[string]any{"owner_instance_id": "", "lease_until": nil})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrRunLeaseLost
	}
	return nil
}

// ParkRunForApproval applies a scheduler's waiting decision only to the
// snapshot that still owns the lease and has not changed since the check.
// clearPause drops a pause flag that raced with the gate: with no pause
// checkpoint parked anywhere, the gate supersedes the pause, and leaving the
// flag set would block the very decision the gate is waiting for.
func (r *RunsRepo) ParkRunForApproval(run domain.Run, clearPause bool) (bool, error) {
	now := time.Now().UTC()
	updates := map[string]any{
		"status":     "waiting",
		"revision":   gorm.Expr("revision + 1"),
		"updated_at": now,
	}
	if clearPause {
		updates["pause_requested"] = false
	}
	res := r.DB.Model(&runRow{}).
		Where("id = ? AND status = ? AND revision = ? AND execution_generation = ? AND owner_instance_id = ? AND lease_until > ?",
			run.ID, "running", run.Revision, run.Generation, run.OwnerInstanceID, now).
		Updates(updates)
	return res.RowsAffected == 1, res.Error
}

func (r *RunsRepo) BindRunWorkspace(runID, instanceID string, generation int, host, root string) (bool, error) {
	var bound bool
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		current, err := r.takeRunForUpdate(tx, runID)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return ErrRunLeaseLost
			}
			return err
		}
		if current.OwnerInstanceID != instanceID || current.Generation != generation {
			return ErrRunLeaseLost
		}
		if strings.TrimSpace(current.WorkspaceRoot) != "" {
			if current.WorkspaceHost == host && current.WorkspaceRoot == root {
				bound = false
				return nil
			}
			return ErrRunWorkspaceBound
		}
		bound = true
		return tx.Model(&runRow{}).Where("id = ?", runID).Updates(map[string]any{
			"workspace_host": host, "workspace_root": root,
		}).Error
	})
	return bound, err
}

// RebindRunWorkspace moves the workspace bind of a run to (host, root). Only
// the current lease holder may do it; callers use it when the previously
// bound host is gone and the checkout has to be rebuilt elsewhere.
func (r *RunsRepo) RebindRunWorkspace(runID, instanceID string, generation int, host, root string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		current, err := r.takeRunForUpdate(tx, runID)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return ErrRunLeaseLost
			}
			return err
		}
		if current.OwnerInstanceID != instanceID || current.Generation != generation {
			return ErrRunLeaseLost
		}
		return tx.Model(&runRow{}).Where("id = ?", runID).Updates(map[string]any{
			"workspace_host": host, "workspace_root": root,
		}).Error
	})
}

// ---------- Workflow metrics ----------

func (r *RunsRepo) WorkflowMetrics() []domain.WorkflowMetrics {
	return r.WorkflowMetricsFor("")
}

func (r *RunsRepo) WorkflowMetricsFor(projectID string) []domain.WorkflowMetrics {
	metrics := map[string]*domain.WorkflowMetrics{}
	nodeDurations := map[string]map[string]int64{}
	workflowDefs := map[string]domain.WorkflowDefinition{}
	for _, workflow := range r.catalog.Workflows() {
		workflowDefs[workflow.ID] = workflow
		metrics[workflow.ID] = &domain.WorkflowMetrics{WorkflowID: workflow.ID}
		nodeDurations[workflow.ID] = map[string]int64{}
	}
	runs, _ := r.RunSummariesFor(domain.AnalyticsFilter{ProjectID: projectID}, "")
	sort.Slice(runs, func(i, j int) bool { return runs[i].CreatedAt.After(runs[j].CreatedAt) })
	durations := map[string]int64{}
	terminal := map[string]int{}
	for _, run := range runs {
		m := metrics[run.WorkflowID]
		if m == nil {
			m = &domain.WorkflowMetrics{WorkflowID: run.WorkflowID}
			metrics[run.WorkflowID] = m
			nodeDurations[run.WorkflowID] = map[string]int64{}
		}
		m.TotalRuns++
		m.TotalTokens += run.Usage.TotalTokens
		m.TotalToolCalls += run.ToolCalls
		m.TotalArtifacts += runArtifactCount(run)
		switch run.Status {
		case "running":
			// 超过 4 分钟没有任何进度的 running 视为中断残留，不计入「进行中」。
			if run.UpdatedAt.IsZero() || time.Since(run.UpdatedAt) > 4*time.Minute {
				break
			}
			m.ActiveRuns++
		case "waiting":
			m.WaitingRuns++
		case "succeeded":
			m.SucceededRuns++
			terminal[run.WorkflowID]++
		case "failed":
			m.FailedRuns++
			terminal[run.WorkflowID]++
		case "cancelled":
			m.CancelledRuns++
		}
		reworks := 0
		for _, node := range run.Nodes {
			reworks += node.ReworkCount
		}
		if reworks > 0 {
			m.ReworkedRuns++
		}
		duration := runDuration(run, time.Now().UTC())
		if duration > 0 && (run.Status == "succeeded" || run.Status == "failed") {
			durations[run.WorkflowID] += duration
		}
		if len(m.RecentRuns) < 5 {
			m.RecentRuns = append(m.RecentRuns, domain.RunSummary{ID: run.ID, Status: run.Status, CreatedAt: run.CreatedAt, UpdatedAt: run.UpdatedAt, DurationMs: duration, ReworkCount: reworks, TotalTokens: run.Usage.TotalTokens, ToolCalls: run.ToolCalls, Artifacts: runArtifactCount(run)})
		}
		if m.LastRunAt == nil {
			createdAt := run.CreatedAt
			m.LastRunAt = &createdAt
			m.LastRunStatus = run.Status
		}
		accumulateNodeMetrics(m, run, workflowDefs[run.WorkflowID], nodeDurations[run.WorkflowID])
	}
	out := make([]domain.WorkflowMetrics, 0, len(metrics))
	for id, m := range metrics {
		if m.TotalRuns > 0 {
			m.ClosureRate = float64(m.SucceededRuns) * 100 / float64(m.TotalRuns)
			m.ReworkRate = float64(m.ReworkedRuns) * 100 / float64(m.TotalRuns)
		}
		if terminal[id] > 0 {
			m.SuccessRate = float64(m.SucceededRuns) * 100 / float64(terminal[id])
			m.AverageDuration = durations[id] / int64(terminal[id])
		}
		for i := range m.NodeMetrics {
			nm := &m.NodeMetrics[i]
			completed := nm.Succeeded + nm.Failed
			if completed > 0 {
				nm.SuccessRate = float64(nm.Succeeded) * 100 / float64(completed)
				nm.AverageDuration = nodeDurations[id][nm.NodeID] / int64(completed)
			}
		}
		item := *m
		if item.TotalRuns == 0 {
			item.LastRunAt = nil
			item.LastRunStatus = ""
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		var left, right time.Time
		if out[i].LastRunAt != nil {
			left = *out[i].LastRunAt
		}
		if out[j].LastRunAt != nil {
			right = *out[j].LastRunAt
		}
		return left.After(right)
	})
	return out
}

// accumulateNodeMetrics folds one run's node results into m.NodeMetrics,
// appending a metric (named from def, falling back to the node ID) for nodes
// not seen before, and adds finished node durations to durations by node ID.
func accumulateNodeMetrics(m *domain.WorkflowMetrics, run domain.Run, def domain.WorkflowDefinition, durations map[string]int64) {
	index := map[string]int{}
	for i := range m.NodeMetrics {
		index[m.NodeMetrics[i].NodeID] = i + 1
	}
	for nodeID, node := range run.Nodes {
		pos := index[nodeID] - 1
		if pos < 0 {
			name := nodeID
			for _, definition := range def.Nodes {
				if definition.ID == nodeID {
					name = definition.Name
				}
			}
			m.NodeMetrics = append(m.NodeMetrics, domain.WorkflowNodeMetric{NodeID: nodeID, Name: name})
			pos = len(m.NodeMetrics) - 1
		}
		nm := &m.NodeMetrics[pos]
		if node.Attempt > 0 {
			nm.Executions += node.Attempt
		}
		switch node.Status {
		case "succeeded":
			nm.Succeeded++
		case "failed":
			nm.Failed++
		case "waiting_approval":
			nm.Waiting++
		}
		nm.Reworks += node.ReworkCount
		if !node.StartedAt.IsZero() && !node.FinishedAt.IsZero() {
			durations[nodeID] += node.FinishedAt.Sub(node.StartedAt).Milliseconds()
		}
	}
}

// parallel waits for a set of concurrent loads and returns the first error.
func parallel(fns ...func() error) error {
	var load sync.WaitGroup
	errs := make([]error, len(fns))
	for i, fn := range fns {
		load.Add(1)
		go func(i int, fn func() error) {
			defer load.Done()
			errs[i] = fn()
		}(i, fn)
	}
	load.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func runArtifactCount(run domain.Run) int {
	if run.ArtifactCount > 0 {
		return run.ArtifactCount
	}
	return len(run.Artifacts)
}

// ---------- duration helpers ----------

func runEndedAt(run domain.Run, now time.Time) time.Time {
	switch run.Status {
	case "succeeded", "failed", "cancelled":
		end := time.Time{}
		for _, node := range run.Nodes {
			if node == nil || node.FinishedAt.IsZero() {
				continue
			}
			if end.IsZero() || node.FinishedAt.After(end) {
				end = node.FinishedAt
			}
		}
		if end.IsZero() {
			end = run.UpdatedAt
		}
		if end.IsZero() {
			return now
		}
		return end
	default:
		return now
	}
}

func runDuration(run domain.Run, now time.Time) int64 {
	end := runEndedAt(run, now)
	if run.CreatedAt.IsZero() || end.Before(run.CreatedAt) {
		return 0
	}
	return end.Sub(run.CreatedAt).Milliseconds()
}

// runExecutionDuration 统计 LOOP 节点真实执行耗时之和：Σ(节点 FinishedAt − StartedAt)。
// 与 runDuration（Run 创建 → 最后结束的墙钟差）不同，它不含审批、排队、恢复等待，
// 因此执行耗时 ≤ 端到端墙钟。起止时间缺失或倒挂的节点跳过。
// 纯聚合层只读计算，不触碰执行链路；既有的 runDuration/runEndedAt 语义保持不变。
// 有事件流算出的 Timing 时以它为准：节点行只保留最近一次尝试，会漏掉重试前的执行。
func runExecutionDuration(run domain.Run) int64 {
	if run.Timing != nil {
		return run.Timing.ExecutionMs
	}
	var total int64
	for _, node := range run.Nodes {
		if node == nil || node.StartedAt.IsZero() || node.FinishedAt.IsZero() {
			continue
		}
		elapsed := node.FinishedAt.Sub(node.StartedAt).Milliseconds()
		if elapsed <= 0 {
			continue
		}
		total += elapsed
	}
	return total
}

// runActiveDuration returns the union of node execution intervals. Unlike
// runExecutionDuration it does not double-count parallel nodes, so it can be
// subtracted from wall-clock duration when estimating time spent waiting.
func runActiveDuration(run domain.Run, now time.Time) int64 {
	wallStart, wallEnd := run.CreatedAt, runEndedAt(run, now)
	if wallStart.IsZero() || !wallEnd.After(wallStart) {
		return 0
	}
	type interval struct{ start, end time.Time }
	intervals := make([]interval, 0, len(run.Nodes))
	for _, node := range run.Nodes {
		if node == nil || node.StartedAt.IsZero() || node.FinishedAt.IsZero() || !node.FinishedAt.After(node.StartedAt) {
			continue
		}
		start, end := node.StartedAt, node.FinishedAt
		if start.Before(wallStart) {
			start = wallStart
		}
		if end.After(wallEnd) {
			end = wallEnd
		}
		if end.After(start) {
			intervals = append(intervals, interval{start: start, end: end})
		}
	}
	if len(intervals) == 0 {
		return 0
	}
	sort.Slice(intervals, func(i, j int) bool { return intervals[i].start.Before(intervals[j].start) })
	current := intervals[0]
	var total time.Duration
	for _, next := range intervals[1:] {
		if !next.start.After(current.end) {
			if next.end.After(current.end) {
				current.end = next.end
			}
			continue
		}
		total += current.end.Sub(current.start)
		current = next
	}
	total += current.end.Sub(current.start)
	return total.Milliseconds()
}

// runWaitDuration 为等待时长：端到端墙钟 − 节点活跃区间并集，下限 0。
// 节点活跃区间使用并集，避免并行节点被重复扣减。
func runWaitDuration(run domain.Run, now time.Time) int64 {
	if run.Timing != nil {
		return run.Timing.WaitingMs
	}
	wait := runDuration(run, now) - runActiveDuration(run, now)
	if wait < 0 {
		return 0
	}
	return wait
}

// queryAnalyticsWorkflowSnapshots loads frozen workflow definitions only for
// analytics candidates. RunSummaries stays lightweight for ordinary list/API
// consumers and therefore deliberately does not include the snapshot column.
func queryAnalyticsWorkflowSnapshots(db *gorm.DB, runIDs []string) (map[string]domain.WorkflowDefinition, error) {
	out := make(map[string]domain.WorkflowDefinition, len(runIDs))
	const batchSize = 500
	for start := 0; start < len(runIDs); start += batchSize {
		end := start + batchSize
		if end > len(runIDs) {
			end = len(runIDs)
		}
		batch := runIDs[start:end]
		var rows []runRow
		if err := db.Select("id", "snapshot").Where("id IN ?", batch).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			var snapshot domain.WorkflowDefinition
			if err := json.Unmarshal(row.Snapshot, &snapshot); err != nil {
				return nil, err
			}
			out[row.ID] = snapshot
		}
	}
	return out, nil
}

// repositoriesJSONValue 与 master 的 repositoriesJSON 一致：空集合写 SQL
// NULL 而不是 '[]'，保证按 NULL 过滤的查询语义相同。
func repositoriesJSONValue(repositories []domain.RepositoryContext) any {
	if len(repositories) == 0 {
		return nil
	}
	return jsonBytes(repositories)
}

// ---------- Run log/telemetry pages ----------

const defaultLogPageSize = 100
const maxLogPageSize = 200

type LogPage struct {
	Logs       []domain.LogRecord `json:"logs"`
	Sequence   int64              `json:"sequence"`
	NextAfter  int64              `json:"nextAfter"`
	NextBefore int64              `json:"nextBefore"`
	HasMore    bool               `json:"hasMore"`
}

type TelemetryPage struct {
	Events     []domain.TelemetryEvent `json:"events"`
	Sequence   int64                   `json:"sequence"`
	NextAfter  int64                   `json:"nextAfter"`
	NextBefore int64                   `json:"nextBefore"`
	HasMore    bool                    `json:"hasMore"`
}

// RunFact is a persisted lifecycle event with a one-based resume cursor.
type RunFact struct {
	EventID   string     `json:"id"`
	NodeID    string     `json:"nodeId,omitempty"`
	Type      string     `json:"type"`
	Timestamp *time.Time `json:"timestamp,omitempty"`
	Cursor    int64      `json:"cursor"`
}

type RunFactPage struct {
	Events    []RunFact `json:"events"`
	NextAfter int64     `json:"nextAfter"`
	HasMore   bool      `json:"hasMore"`
}

// QueryRunFacts reads the existing append-only run event history in source order.
func (r *RunsRepo) QueryRunFacts(runID string, after int64, limit int) (RunFactPage, error) {
	limit = clampPageLimit(limit)
	var rows []runEventRow
	err := r.DB.Select("seq", "event_id", "node_id", "type", "ts").
		Where("run_id = ? AND seq >= ? AND type IN ?", runID, after, []string{
			"gate.waiting", "gate.approved", "gate.rejected", "run.succeeded", "run.failed", "run.cancelled",
		}).Order("seq ASC").Limit(limit + 1).Find(&rows).Error
	if err != nil {
		return RunFactPage{}, err
	}
	page := RunFactPage{Events: make([]RunFact, 0, min(len(rows), limit)), NextAfter: after, HasMore: len(rows) > limit}
	for _, row := range rows[:min(len(rows), limit)] {
		page.NextAfter = row.Seq + 1
		page.Events = append(page.Events, RunFact{
			EventID: row.EventID, NodeID: row.NodeID, Type: row.Type, Timestamp: row.Ts, Cursor: page.NextAfter,
		})
	}
	return page, nil
}

// ---------- Log pages ----------

func (r *RunsRepo) QueryRunLogs(runID, nodeID string, after, before int64, afterSet, beforeSet bool, limit int) (LogPage, error) {
	limit = clampPageLimit(limit)
	var row runRow
	if err := r.DB.Select("log_sequence").Where("id = ?", runID).Take(&row).Error; err != nil {
		return LogPage{}, fmt.Errorf("run not found")
	}
	if r.isMySQL() {
		// The generated `level` column plus a JSON path filter keep this a
		// single indexed query in production.
		nodeWhere, nodeArgs := r.nodeIDFilter("$.context.nodeId", nodeID)
		raws, hasMore, err := r.queryJSONSeqPage("run_logs", runID, nodeWhere, nodeArgs, sqlFilter{}, after, before, afterSet, beforeSet, limit)
		if err != nil {
			return LogPage{}, err
		}
		out := make([]domain.LogRecord, 0, len(raws))
		for _, raw := range raws {
			var rec domain.LogRecord
			if json.Unmarshal(raw, &rec) == nil {
				out = append(out, rec)
			}
		}
		return finishLogPage(out, row.LogSequence, hasMore), nil
	}
	logs, err := r.loadRunLogsAll(runID)
	if err != nil {
		return LogPage{}, err
	}
	return buildLogPage(logs, row.LogSequence, nodeID, after, before, afterSet, beforeSet, limit), nil
}

const maxLogDump = 20000

func (r *RunsRepo) DumpRunLogs(runID, nodeID string) ([]domain.LogRecord, error) {
	var all []domain.LogRecord
	after := int64(0)
	for {
		page, err := r.QueryRunLogs(runID, nodeID, after, 0, true, false, maxLogPageSize)
		if err != nil {
			return nil, err
		}
		all = append(all, page.Logs...)
		if !page.HasMore || len(page.Logs) == 0 || len(all) >= maxLogDump {
			break
		}
		if page.NextAfter <= after {
			break
		}
		after = page.NextAfter
	}
	if len(all) > maxLogDump {
		all = all[:maxLogDump]
	}
	return all, nil
}

// ---------- Telemetry pages ----------

func (r *RunsRepo) QueryRunTelemetry(runID, nodeID, adapter string, after, before int64, afterSet, beforeSet bool, limit int) (TelemetryPage, error) {
	limit = clampPageLimit(limit)
	var row runRow
	if err := r.DB.Select("telemetry_sequence").Where("id = ?", runID).Take(&row).Error; err != nil {
		return TelemetryPage{}, fmt.Errorf("run not found")
	}
	if r.isMySQL() {
		nodeWhere, nodeArgs := r.nodeIDFilter("$.nodeId", nodeID)
		page := func(filter sqlFilter) ([][]byte, bool, error) {
			return r.queryJSONSeqPage("run_telemetry", runID, nodeWhere, nodeArgs, filter, after, before, afterSet, beforeSet, limit)
		}
		raws, hasMore, err := page(adapterSQLFilter(adapter))
		if missingObservationColumn(err) {
			raws, hasMore, err = page(adapterFilterFor(adapter, payloadAdapterSQL))
		}
		if err != nil {
			return TelemetryPage{}, err
		}
		out := make([]domain.TelemetryEvent, 0, len(raws))
		for _, raw := range raws {
			var rec domain.TelemetryEvent
			if json.Unmarshal(raw, &rec) == nil {
				out = append(out, rec)
			}
		}
		return finishTelemetryPage(out, row.TelemetrySequence, hasMore), nil
	}
	events, err := r.loadRunTelemetryAll(runID)
	if err != nil {
		return TelemetryPage{}, err
	}
	return buildTelemetryPage(events, row.TelemetrySequence, nodeID, adapter, after, before, afterSet, beforeSet, limit), nil
}

// nodeIDFilter renders the JSON path filter for the current dialect.
func (r *RunsRepo) nodeIDFilter(path, nodeID string) (string, []any) {
	if nodeID == "" {
		return "", nil
	}
	return r.sqlJSONText(path) + " = ?", []any{path, nodeID}
}

type sqlFilter struct {
	clause string
	args   []any
}

// Keep these expressions in sync with migrations/001_run_obs_generated_columns.sql.
// A missing generated column must not force callers to fetch full event payloads.
const (
	payloadAdapterSQL = "COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(payload, '$.source.adapter')), ''), 'unknown')"
	payloadLevelSQL   = "COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(payload, '$.level')), ''), 'info')"
)

func missingObservationColumn(err error) bool {
	var e *mysql.MySQLError
	return err != nil && errors.As(err, &e) && e.Number == 1054 &&
		(strings.Contains(e.Message, "'adapter'") || strings.Contains(e.Message, "'level'"))
}

// adapterSQLFilter filters on the MySQL generated `adapter` column.
func adapterSQLFilter(adapter string) sqlFilter {
	return adapterFilterFor(adapter, "adapter")
}

// Use only fixed SQL expressions for the field; values remain parameters.
func adapterFilterFor(adapter, field string) sqlFilter {
	switch strings.TrimSpace(adapter) {
	case "", "all":
		return sqlFilter{}
	case "hooks":
		return sqlFilter{clause: " AND " + field + " IN (?, ?)", args: []any{observability.AdapterHooks, observability.AdapterLegacyHooks}}
	case "otel":
		return sqlFilter{clause: " AND " + field + " IN (?, ?)", args: []any{observability.AdapterOTEL, observability.AdapterLegacyOTEL}}
	case "live":
		return sqlFilter{clause: " AND " + field + " NOT IN (?, ?, ?, ?)", args: []any{observability.AdapterHooks, observability.AdapterLegacyHooks, observability.AdapterOTEL, observability.AdapterLegacyOTEL}}
	default:
		return sqlFilter{clause: " AND " + field + "=?", args: []any{strings.TrimSpace(adapter)}}
	}
}

func (r *RunsRepo) queryJSONSeqPage(table, runID, nodeWhere string, nodeArgs []any, extra sqlFilter, after, before int64, afterSet, beforeSet bool, limit int) ([][]byte, bool, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "SELECT payload FROM %s WHERE run_id=?", table)
	args := []any{runID}
	if nodeWhere != "" {
		b.WriteString(" AND ")
		b.WriteString(nodeWhere)
		args = append(args, nodeArgs...)
	}
	if extra.clause != "" {
		b.WriteString(extra.clause)
		args = append(args, extra.args...)
	}
	order := "ASC"
	if afterSet {
		b.WriteString(" AND seq>?")
		args = append(args, after)
	} else {
		if beforeSet && before > 0 {
			b.WriteString(" AND seq<?")
			args = append(args, before)
		}
		order = "DESC"
	}
	fmt.Fprintf(&b, " ORDER BY seq %s LIMIT ?", order)
	args = append(args, limit+1)
	var raws [][]byte
	if err := r.DB.Raw(b.String(), args...).Scan(&raws).Error; err != nil {
		return nil, false, err
	}
	hasMore := len(raws) > limit
	if hasMore {
		raws = raws[:limit]
	}
	if order == "DESC" {
		for i, j := 0, len(raws)-1; i < j; i, j = i+1, j-1 {
			raws[i], raws[j] = raws[j], raws[i]
		}
	}
	return raws, hasMore, nil
}

func (r *RunsRepo) loadRunLogsAll(runID string) ([]domain.LogRecord, error) {
	var rows []runLogRow
	if err := r.DB.Where("run_id = ?", runID).Order("seq").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.LogRecord, 0, len(rows))
	for _, row := range rows {
		var rec domain.LogRecord
		if json.Unmarshal(row.Payload, &rec) == nil {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (r *RunsRepo) loadRunTelemetryAll(runID string) ([]domain.TelemetryEvent, error) {
	var rows []runTelemetryRow
	if err := r.DB.Where("run_id = ?", runID).Order("seq").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.TelemetryEvent, 0, len(rows))
	for _, row := range rows {
		var rec domain.TelemetryEvent
		if json.Unmarshal(row.Payload, &rec) == nil {
			out = append(out, rec)
		}
	}
	return out, nil
}

// ---------- Shared paging helpers ----------

func clampPageLimit(limit int) int {
	if limit <= 0 {
		return defaultLogPageSize
	}
	if limit > maxLogPageSize {
		return maxLogPageSize
	}
	return limit
}

func buildLogPage(logs []domain.LogRecord, seq int64, nodeID string, after, before int64, afterSet, beforeSet bool, limit int) LogPage {
	filtered := make([]domain.LogRecord, 0, len(logs))
	for _, rec := range logs {
		if nodeID != "" && rec.Context.NodeID != nodeID {
			continue
		}
		filtered = append(filtered, rec)
	}
	sortSliceStable(filtered, func(a, b domain.LogRecord) bool { return a.Sequence < b.Sequence })
	page, hasMore := pageByCursor(len(filtered), after, before, afterSet, beforeSet, limit, func(i int) int64 { return filtered[i].Sequence })
	out := make([]domain.LogRecord, 0, len(page))
	for _, i := range page {
		out = append(out, filtered[i])
	}
	return finishLogPage(out, seq, hasMore)
}

func buildTelemetryPage(events []domain.TelemetryEvent, seq int64, nodeID, adapter string, after, before int64, afterSet, beforeSet bool, limit int) TelemetryPage {
	filtered := make([]domain.TelemetryEvent, 0, len(events))
	for _, rec := range events {
		if nodeID != "" && rec.NodeID != nodeID {
			continue
		}
		if !observability.MatchAdapter(rec, adapter) {
			continue
		}
		filtered = append(filtered, rec)
	}
	sortSliceStable(filtered, func(a, b domain.TelemetryEvent) bool { return a.Sequence < b.Sequence })
	page, hasMore := pageByCursor(len(filtered), after, before, afterSet, beforeSet, limit, func(i int) int64 { return filtered[i].Sequence })
	out := make([]domain.TelemetryEvent, 0, len(page))
	for _, i := range page {
		out = append(out, filtered[i])
	}
	return finishTelemetryPage(out, seq, hasMore)
}

func pageByCursor(n int, after, before int64, afterSet, beforeSet bool, limit int, seqAt func(int) int64) ([]int, bool) {
	if n == 0 {
		return nil, false
	}
	if afterSet {
		idx := make([]int, 0, limit+1)
		for i := 0; i < n; i++ {
			if seqAt(i) <= after {
				continue
			}
			idx = append(idx, i)
			if len(idx) == limit+1 {
				break
			}
		}
		hasMore := len(idx) > limit
		if hasMore {
			idx = idx[:limit]
		}
		return idx, hasMore
	}
	idx := make([]int, 0, limit+1)
	for i := n - 1; i >= 0; i-- {
		if beforeSet && before > 0 && seqAt(i) >= before {
			continue
		}
		idx = append(idx, i)
		if len(idx) == limit+1 {
			break
		}
	}
	hasMore := len(idx) > limit
	if hasMore {
		idx = idx[:limit]
	}
	for i, j := 0, len(idx)-1; i < j; i, j = i+1, j-1 {
		idx[i], idx[j] = idx[j], idx[i]
	}
	return idx, hasMore
}

func finishLogPage(logs []domain.LogRecord, seq int64, hasMore bool) LogPage {
	page := LogPage{Logs: logs, Sequence: seq, HasMore: hasMore}
	if len(logs) > 0 {
		page.NextAfter = logs[len(logs)-1].Sequence
		page.NextBefore = logs[0].Sequence
	}
	return page
}

func finishTelemetryPage(events []domain.TelemetryEvent, seq int64, hasMore bool) TelemetryPage {
	page := TelemetryPage{Events: events, Sequence: seq, HasMore: hasMore}
	if len(events) > 0 {
		page.NextAfter = events[len(events)-1].Sequence
		page.NextBefore = events[0].Sequence
	}
	return page
}

// RequestRunCancel durably flags a live run (running or waiting) for
// cancellation so any worker observing the heartbeat will settle it.
func (r *RunsRepo) RequestRunCancel(id string) (domain.Run, error) {
	return r.requestRunControl(id, true, false)
}

// RequestRunPause flags a running or waiting run for an explicit pause.
func (r *RunsRepo) RequestRunPause(id string) (domain.Run, error) {
	return r.requestRunControl(id, false, true)
}

// RunControlRequested reads only the durable pause/cancel bits. The worker
// uses this as a lease-heartbeat fallback and to ignore stray interrupts.
func (r *RunsRepo) RunControlRequested(id string) bool {
	var flags struct {
		CancelRequested bool `gorm:"column:cancel_requested"`
		PauseRequested  bool `gorm:"column:pause_requested"`
	}
	if err := r.DB.Model(&runRow{}).Select("cancel_requested", "pause_requested").Where("id = ?", id).Take(&flags).Error; err != nil {
		return false
	}
	return flags.CancelRequested || flags.PauseRequested
}

// ClearRunControl clears pending cancel/pause flags once the request has been
// observed by the run's owner instance.
func (r *RunsRepo) ClearRunControl(id string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		_, err := r.takeRunForUpdate(tx, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("run not found")
		}
		if err != nil {
			return err
		}
		return tx.Model(&runRow{}).Where("id = ?", id).Updates(map[string]any{
			"cancel_requested": false, "pause_requested": false,
			"workspace_editor_id": 0, "workspace_edit_until": nil,
		}).Error
	})
}

// SettleRunPauseAtGate drops a superseded pause without rewriting any nodes.
// A newer decision, cancellation or execution owner takes precedence.
func (r *RunsRepo) SettleRunPauseAtGate(run domain.Run) (bool, error) {
	now := time.Now().UTC()
	res := r.DB.Model(&runRow{}).
		Where("id = ? AND status IN ('running', 'waiting') AND execution_generation = ? AND revision = ? AND pause_requested = ? AND cancel_requested = ?",
			run.ID, run.Generation, run.Revision, true, false).
		Where("COALESCE(owner_instance_id, '') = ? AND (COALESCE(owner_instance_id, '') = '' OR lease_until > ?)", run.OwnerInstanceID, now).
		Updates(map[string]any{
			"status":          "waiting",
			"pause_requested": false,
			"revision":        gorm.Expr("revision + 1"),
			"updated_at":      now,
		})
	return res.RowsAffected == 1, res.Error
}

func (r *RunsRepo) requestRunControl(id string, cancelRequested, pauseRequested bool) (domain.Run, error) {
	now := time.Now().UTC()
	allowed := "status IN ('running', 'waiting')"
	res := r.DB.Model(&runRow{}).Where("id = ? AND "+allowed, id).Updates(map[string]any{
		"cancel_requested": cancelRequested,
		"pause_requested":  pauseRequested,
		"revision":         gorm.Expr("revision + 1"),
		"updated_at":       now,
	})
	if res.Error != nil {
		return domain.Run{}, fmt.Errorf("request run control: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		if _, ok := takeRun(r.DB, id); !ok {
			return domain.Run{}, fmt.Errorf("run not found")
		}
		return domain.Run{}, fmt.Errorf("run is not active")
	}
	row, ok := takeRun(r.DB, id)
	if !ok {
		return domain.Run{}, fmt.Errorf("run not found")
	}
	return runFromRow(row), nil
}

func sortSliceStable[T any](values []T, less func(a, b T) bool) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && less(values[j], values[j-1]); j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// PutRunAtRevision fences a chat-card decision against concurrent API/worker
// writes. Control flags are cleared in the same guarded transaction.
func (r *RunsRepo) PutRunAtRevision(v domain.Run, revision int) error {
	return r.putGuardedRun(v, runWriteGuard{revision: revision, clearControls: true})
}

// PutWaitingRunWithLease commits the decision, readmission and lease as one
// change. A competing control action or failed write leaves no lease to unwind.
func (r *RunsRepo) PutWaitingRunWithLease(v domain.Run, instanceID string, ttl time.Duration, wasPaused bool) error {
	if v.Status != "running" || strings.TrimSpace(instanceID) == "" || ttl <= 0 {
		return ErrRunLeaseLost
	}
	return r.putGuardedRun(v, runWriteGuard{
		revision: v.Revision, clearControls: true,
		waitingOwner: instanceID, waitingTTL: ttl, wasPaused: wasPaused,
	})
}

// PutRunSettlement protects the scheduler's final write from newer decisions
// while preserving any durable control flags.
func (r *RunsRepo) PutRunSettlement(v domain.Run) error {
	return r.putGuardedRun(v, runWriteGuard{revision: v.Revision})
}

// PutRunSOPOutcome fences child results against cancellation of their parent.
// Unrelated revision changes must not discard the outcome of an active node.
func (r *RunsRepo) PutRunSOPOutcome(v domain.Run) error {
	return r.putGuardedRun(v, runWriteGuard{unlessCancelled: true})
}

func (r *RunsRepo) putGuardedRun(v domain.Run, guard runWriteGuard) error {
	v.UpdatedAt = time.Now().UTC()
	v.Revision++
	return r.writeRun(v, guard)
}
