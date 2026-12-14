package repo

import (
	"slices"
	"time"

	"agentflow/internal/domain"
)

// PlatformRunnerLoad includes display-only activity. Admission and automatic
// runner selection use the cheaper quota snapshot without these queries.
func (r *RunsRepo) PlatformRunnerLoad() (domain.RunnerLoad, error) {
	loads, err := r.machineLoadSnapshots([]string{PlatformAdmissionBucketKey})
	return loads[PlatformAdmissionBucketKey], err
}

type activeTask struct {
	RunID     string
	Status    string
	CreatedAt time.Time
}

type childEdge struct {
	RunID   string
	ChildID string
}

func (r *RunsRepo) machineLoadSnapshots(keys []string) (map[string]domain.RunnerLoad, error) {
	scope := newAdmissionScope(r.DB)
	scope.runningRoots = make(map[string]string)
	loads, err := scope.loadSnapshots(keys, "")
	if err != nil {
		return nil, err
	}
	for key, load := range loads {
		load.Activity = &domain.RunnerActivity{}
		loads[key] = load
	}
	if len(scope.runningRoots) == 0 {
		return loads, nil
	}

	// Query indexed active rows in batches across machines. Only extract IDs
	// from JSON. Never transfer task prompts, credentials or node outputs.
	now := time.Now().UTC()
	var tasks []activeTask
	err = r.DB.Model(&runnerTaskRow{}).Select(r.taskRunIDExpr()+" AS run_id, status, created_at").
		Where("status IN ?", liveTaskStates()).
		Where("(status = ? OR lease_until > ?)", domain.RunnerTaskQueued, now).
		Where("(desired_state IS NULL OR desired_state <> ?)", domain.RunnerTaskDesiredCancel).
		Where(r.taskActionExpr()+" <> ?", domain.RunnerTaskActionCleanupRun).
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}

	var edges []childEdge
	childID := r.sqlPayloadJSONText("childRunId")
	err = r.DB.Model(&runNodeRow{}).Select("run_id, "+childID+" AS child_id").
		Where("status = ? AND "+childID+" <> ?", "running", "").Find(&edges).Error
	if err != nil {
		return nil, err
	}
	parents := make(map[string]string, len(edges))
	ids := make([]string, 0, len(edges))
	for _, edge := range edges {
		if prev, ok := parents[edge.ChildID]; ok {
			// A corrupt or stale multi-parent link must not attribute work
			// to a random root based on SQL result order.
			if prev != edge.RunID {
				parents[edge.ChildID] = ""
			}
			continue
		}
		parents[edge.ChildID] = edge.RunID
		ids = append(ids, edge.ChildID)
	}
	var waiting []string
	for chunk := range slices.Chunk(ids, 250) {
		var batch []string
		if err := r.DB.Model(&runRow{}).Where("id IN ? AND status = ?", chunk, "waiting").Pluck("id", &batch).Error; err != nil {
			return nil, err
		}
		waiting = append(waiting, batch...)
	}

	// A parent can have parallel children. Prefer live work over a queued
	// sibling, then an explicitly waiting child. Ignore stale or cyclic links.
	root := func(id string) string {
		for i := 0; i <= len(parents) && id != ""; i++ {
			if _, ok := scope.runningRoots[id]; ok {
				return id
			}
			id = parents[id]
		}
		return ""
	}
	claimed := map[string]bool{}
	queued := map[string]time.Time{}
	blocked := map[string]bool{}
	for _, task := range tasks {
		id := root(task.RunID)
		if id == "" {
			continue
		}
		if task.Status != domain.RunnerTaskQueued {
			claimed[id] = true
			continue
		}
		if prev, ok := queued[id]; !ok || task.CreatedAt.Before(prev) {
			queued[id] = task.CreatedAt
		}
	}
	for _, child := range waiting {
		blocked[root(child)] = true
	}
	for id, key := range scope.runningRoots {
		a := loads[key].Activity
		start, pending := queued[id]
		switch {
		case claimed[id]:
			a.ClaimedRuns++
		case pending:
			a.WaitingForRunner++
			if !start.IsZero() {
				a.OldestWaitSeconds = max(a.OldestWaitSeconds, int64(now.Sub(start)/time.Second))
			}
		case blocked[id]:
			a.WaitingForChild++
		default:
			a.OtherRuns++
		}
	}
	return loads, nil
}
