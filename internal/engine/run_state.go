package engine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func (e *Engine) updateRun(id string, mutate func(*domain.Run)) {
	_ = e.updateRunAt(id, false, mutate)
}

// updateRunErr is updateRun for callers that must react to a failed write,
// such as a LOOP node whose artifact handoff did not reach the store.
func (e *Engine) updateRunErr(id string, mutate func(*domain.Run)) error {
	_, err := e.updateRunAtErr(id, false, mutate)
	return err
}

func (e *Engine) updateRunSettling(id string, mutate func(*domain.Run)) bool {
	// Recompute the settlement if a control request or decision changes the run.
	for range 3 {
		updated, err := e.updateRunAtErr(id, true, mutate)
		if !errors.Is(err, repo.ErrRunDecisionStale) {
			return updated
		}
	}
	return false
}

func (e *Engine) updateRunAt(id string, settling bool, mutate func(*domain.Run)) bool {
	updated, _ := e.updateRunAtErr(id, settling, mutate)
	return updated
}

// updateRunAtErr reports whether the run was stored and, when the store
// rejected the write, that error. A skipped update (missing run or a lease
// held elsewhere) is not an error.
func (e *Engine) updateRunAtErr(id string, settling bool, mutate func(*domain.Run)) (bool, error) {
	return e.updateRunAfterCheck(id, runUpdateOptions{settling: settling}, nil, mutate)
}

type runUpdateOptions struct {
	flushOnly  bool
	settling   bool
	sopOutcome bool
}

func sopParentCancelled(r *domain.Run) bool {
	return r.CancelRequested || r.Status == "cancelled"
}

func (e *Engine) updateNodeOutcome(id string, node domain.WorkflowNode, mutate func(*domain.Run)) error {
	_, err := e.updateRunAfterCheck(id, runUpdateOptions{sopOutcome: node.Type == "sop"}, nil, mutate)
	return err
}

// lockRunWrite serializes changes to one run, including approvals, while
// excluding operations that need to coordinate multiple runs. Always take
// the run lock first so a queued writer does not hold the shared lock.
func (e *Engine) lockRunWrite(id string) func() {
	unlock := e.stateWrites.lock(id)
	e.stateMu.RLock()
	return func() {
		e.stateMu.RUnlock()
		unlock()
	}
}

// updateRunAfterCheck also allows a caller to handle a snapshot with a
// guarded header update before taking observations or writing the full run.
func (e *Engine) updateRunAfterCheck(id string, opts runUpdateOptions, check func(domain.Run) (handled, updated bool, err error), mutate func(*domain.Run)) (bool, error) {
	defer e.lockRunWrite(id)()
	var r domain.Run
	var ok bool
	var pending []pendingObservation
	if opts.flushOnly {
		// Freeze the batch before selecting its nodes. Later arrivals may
		// address different nodes and must stay queued for the next read.
		pending = e.takePendingObservations(id)
		if len(pending) == 0 {
			return true, nil
		}
		nodes := make(map[string]struct{})
		for _, item := range pending {
			nodes[item.nodeID] = struct{}{}
		}
		var err error
		r, err = e.repo.RunObservationState(id, slices.Collect(maps.Keys(nodes)))
		if err != nil {
			e.restoreObservations(pending)
			return false, err
		}
		ok = r.ID != ""
	} else {
		r, ok = e.repo.RunProgress(id)
	}
	if !ok || (isLiveStatus(r.Status) && r.OwnerInstanceID != "" && !e.ownsRun(r) && !opts.settling) {
		if !opts.flushOnly {
			_ = e.takePendingObservations(id)
		}
		return false, nil
	}
	// Keep the running node and its child for normal cancellation settlement.
	if opts.sopOutcome && sopParentCancelled(&r) {
		return false, nil
	}
	if check != nil {
		if handled, updated, err := check(r); handled {
			if updated {
				e.publish(id)
			}
			return updated, err
		}
	}
	if !opts.flushOnly {
		pending = e.takePendingObservations(id)
	}
	pending = slices.DeleteFunc(pending, func(p pendingObservation) bool { return p.stale(r) })
	if mutate == nil && len(pending) == 0 {
		return true, nil
	}
	contexts := make(map[string]domain.TelemetryContext)
	for _, item := range pending {
		e.applyBatchObservation(&r, item.nodeID, item.event, contexts)
	}
	wasSucceeded := r.Status == "succeeded"
	if mutate != nil {
		mutate(&r)
	}
	var err error
	switch {
	case opts.settling || opts.flushOnly:
		// A partial observation snapshot must not overwrite a newer decision.
		err = e.repo.PutRunSettlement(r)
	case opts.sopOutcome:
		err = e.repo.PutRunSOPOutcome(r)
	default:
		err = e.repo.PutRun(r)
	}
	if err != nil {
		stale := errors.Is(err, repo.ErrRunDecisionStale)
		code := runWriteLockErrorCode(err)
		if len(pending) > 0 && (stale || code == mysqlLockWaitTimeout || code == mysqlDeadlock) {
			e.restoreObservations(pending)
		}
		if !stale {
			log.Printf("put run %s: %v", id, err)
		}
		return false, err
	}
	if e.hasRunSubscribers(id) {
		if current, ok := e.repo.RunStreamView(id); ok {
			e.publishRun(current)
		}
	}
	if !wasSucceeded && r.Status == "succeeded" && r.ExecutionContext.ParentRunID == "" && !r.IsWorkspace() {
		e.wakeRunClaimLoop()
	}
	return true, nil
}

// Subscribe provides provider-neutral live run snapshots. Slow clients receive
// the newest state rather than blocking execution workers.
func (e *Engine) Subscribe(runID string) (<-chan domain.Run, func(), error) {
	current, ok := e.repo.RunStreamView(runID)
	if !ok {
		return nil, nil, fmt.Errorf("run not found")
	}
	// Seed before exposing the channel. A concurrent publisher can fill a
	// registered channel before Subscribe has returned it to its reader.
	ch := make(chan domain.Run, 1)
	ch <- current
	e.subMu.Lock()
	if e.subs[runID] == nil {
		e.subs[runID] = map[chan domain.Run]struct{}{}
	}
	e.subs[runID][ch] = struct{}{}
	e.subMu.Unlock()
	stop := make(chan struct{})
	go e.pollRun(runID, stop, current.Revision)
	cancel := func() {
		select {
		case <-stop:
		default:
			close(stop)
		}
		e.subMu.Lock()
		if _, exists := e.subs[runID][ch]; exists {
			delete(e.subs[runID], ch)
			close(ch)
		}
		if len(e.subs[runID]) == 0 {
			delete(e.subs, runID)
		}
		e.subMu.Unlock()
	}
	return ch, cancel, nil
}

func (e *Engine) pollRun(runID string, stop <-chan struct{}, revision int) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			revisions := e.repo.RunRevisions([]string{runID})
			if revisions == nil {
				continue // A failed read can recover on the next poll.
			}
			latestRevision, ok := revisions[runID]
			if !ok {
				return // The read succeeded and the run no longer exists.
			}
			if latestRevision == revision {
				continue
			}
			current, ok := e.repo.RunStreamView(runID)
			if !ok {
				continue
			}
			if current.Revision == revision {
				continue
			}
			revision = current.Revision
			e.publishRun(current)
		}
	}
}

const defaultRunClaimInterval = 2 * time.Second

func runClaimInterval() time.Duration {
	if raw := strings.TrimSpace(os.Getenv("AGENTFLOW_RUN_CLAIM_INTERVAL")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed >= 100*time.Millisecond && parsed <= 5*time.Minute {
			return parsed
		}
	}
	return defaultRunClaimInterval
}

func (e *Engine) StartClaimLoop(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	interval := runClaimInterval()
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		e.ResumeInterruptedRuns()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-e.claimKick:
			}
			if !e.executes() {
				return
			}
			if resumed := e.ResumeInterruptedRuns(); len(resumed) > 0 {
				log.Printf("claimed %d run(s): %v", len(resumed), resumed)
			}
		}
	}()
}

func (e *Engine) wakeRunClaimLoop() {
	select {
	case e.claimKick <- struct{}{}:
	default:
	}
}

// Each subscriber loads its own initial view and polls for remote changes.
// Don't rehydrate the view on this worker when nobody is watching it.
func (e *Engine) hasRunSubscribers(runID string) bool {
	e.subMu.Lock()
	defer e.subMu.Unlock()
	return len(e.subs[runID]) != 0
}

func (e *Engine) publish(runID string) {
	if !e.hasRunSubscribers(runID) {
		return
	}
	current, ok := e.repo.RunState(runID)
	if !ok {
		return
	}
	e.publishRun(current)
}

func (e *Engine) publishRun(current domain.Run) {
	e.subMu.Lock()
	defer e.subMu.Unlock()
	for ch := range e.subs[current.ID] {
		select {
		case ch <- current:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- current:
			default:
			}
		}
	}
}
