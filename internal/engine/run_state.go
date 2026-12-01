package engine

import (
	"agentflow/internal/domain"
	"context"
	"fmt"
	"log"
	"time"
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
	return e.updateRunAt(id, true, mutate)
}

func (e *Engine) updateRunAt(id string, allowExpiredLease bool, mutate func(*domain.Run)) bool {
	updated, _ := e.updateRunAtErr(id, allowExpiredLease, mutate)
	return updated
}

// updateRunAtErr reports whether the run was stored and, when the store
// rejected the write, that error. A skipped update (missing run or a lease
// held elsewhere) is not an error.
func (e *Engine) updateRunAtErr(id string, allowExpiredLease bool, mutate func(*domain.Run)) (bool, error) {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	r, ok := e.repo.RunProgress(id)
	if !ok {
		_ = e.takePendingObservations(id)
		return false, nil
	}
	if isLiveStatus(r.Status) && r.OwnerInstanceID != "" && !e.ownsRun(r) && !allowExpiredLease {
		_ = e.takePendingObservations(id)
		return false, nil
	}
	pending := e.takePendingObservations(id)
	if mutate == nil && len(pending) == 0 {
		return true, nil
	}
	for _, item := range pending {
		e.applyObservation(&r, item.nodeID, item.event)
	}
	wasSucceeded := r.Status == "succeeded"
	if mutate != nil {
		mutate(&r)
	}
	if err := e.repo.PutRun(r); err != nil {
		code := runWriteLockErrorCode(err)
		if len(pending) > 0 && (code == mysqlLockWaitTimeout || code == mysqlDeadlock) {
			// Restore the rolled-back observations ahead of newer observations.
			e.obsMu.Lock()
			e.obsPending = append(pending, e.obsPending...)
			e.obsMu.Unlock()
		}
		log.Printf("put run %s: %v", id, err)
		return false, err
	}
	if current, ok := e.repo.RunStreamView(id); ok {
		e.publishRun(current)
	}
	if !wasSucceeded && r.Status == "succeeded" && r.ExecutionContext.ParentRunID == "" && !r.IsWorkspace() {
		e.wakeRunClaimLoop()
	}
	return true, nil
}

// parkRunForApproval rechecks the graph under the same state lock used by
// Approve. An approval committed after the scheduler read its snapshot must
// not be overwritten by a stale transition to waiting.
func (e *Engine) parkRunForApproval(runID string, generation int, wf domain.WorkflowDefinition) bool {
	parked := false
	updated := e.updateRunAt(runID, false, func(current *domain.Run) {
		if current.Generation != generation || !e.ownsRun(*current) || current.Status != "running" || current.CancelRequested || current.PauseRequested {
			return
		}
		if hasWaiting(wf, *current) && len(readyNodes(wf, *current)) == 0 {
			current.Status = "waiting"
			parked = true
		}
	})
	return updated && parked
}

// Subscribe provides provider-neutral live run snapshots. Slow clients receive
// the newest state rather than blocking execution workers.
func (e *Engine) Subscribe(runID string) (<-chan domain.Run, func(), error) {
	current, ok := e.repo.RunStreamView(runID)
	if !ok {
		return nil, nil, fmt.Errorf("run not found")
	}
	ch := make(chan domain.Run, 1)
	e.subMu.Lock()
	if e.subs[runID] == nil {
		e.subs[runID] = map[chan domain.Run]struct{}{}
	}
	e.subs[runID][ch] = struct{}{}
	e.subMu.Unlock()
	ch <- current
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
			latestRevision, ok := e.repo.RunRevision(runID)
			if !ok {
				return
			}
			if latestRevision == revision {
				continue
			}
			current, ok := e.repo.RunStreamView(runID)
			if !ok {
				return
			}
			if current.Revision == revision {
				continue
			}
			revision = current.Revision
			e.publishRun(current)
		}
	}
}

func (e *Engine) StartClaimLoop(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		ticker := time.NewTicker(2 * time.Second)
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

func (e *Engine) publish(runID string) {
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
