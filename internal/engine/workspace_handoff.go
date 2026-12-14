package engine

import (
	"context"
	"log"
	"time"

	"agentflow/internal/domain"
)

// Opening a sandbox takes a cross-process flock and may involve Docker. Never
// hold runEnvMu during that work. Serialize open, close and detach only for
// the same ID, and let a cancelled waiter leave without queuing a goroutine.
func (e *Engine) lockEnvironment(ctx context.Context, id string) (func(), error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		e.runEnvMu.Lock()
		busy := e.envChanges[id]
		if busy == nil {
			if e.envChanges == nil {
				e.envChanges = make(map[string]chan struct{})
			}
			done := make(chan struct{})
			e.envChanges[id] = done
			e.runEnvMu.Unlock()
			return func() {
				e.runEnvMu.Lock()
				delete(e.envChanges, id)
				close(done)
				e.runEnvMu.Unlock()
			}, nil
		}
		e.runEnvMu.Unlock()
		select {
		case <-busy:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (e *Engine) environment(id string) *runEnvironment {
	e.runEnvMu.Lock()
	defer e.runEnvMu.Unlock()
	return e.runEnvs[id]
}

// A parked scheduler gives up its database lease. Its process may remain
// online indefinitely. Detach its idle handle first, otherwise the next
// worker can own the lease but wait forever for the old worker's flock.
// Detach never removes a checkout, Docker writable layer or saved state.
func (e *Engine) handoffEnvironment(id string) {
	env := e.environment(id)
	if env == nil || !env.workflow {
		return
	}
	e.handoffIdleHandles(context.Background(), map[string]*runEnvironment{id: env}, "")
}

// A conversation or terminal may have pinned the handle when the scheduler
// parked. The API process may also have reopened it later. Check only
// cached, idle workflow handles for a live lease on a different worker.
func (e *Engine) handoffLoop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.handoffToPeers(ctx)
		}
	}
}

func (e *Engine) handoffToPeers(ctx context.Context) {
	e.runEnvMu.Lock()
	handles := make(map[string]*runEnvironment)
	for id, env := range e.runEnvs {
		if env != nil && env.workflow && !env.preparing.Load() && env.activeExecutions.Load() == 0 && e.envChanges[id] == nil {
			handles[id] = env
		}
	}
	e.runEnvMu.Unlock()
	if len(handles) == 0 {
		return
	}
	e.mu.Lock()
	instance := e.instanceID
	for id := range handles {
		if _, live := e.running[id]; live {
			delete(handles, id)
		}
	}
	e.mu.Unlock()
	if instance != "" && len(handles) > 0 {
		e.handoffIdleHandles(ctx, handles, instance)
	}
}

func (e *Engine) handoffIdleHandles(ctx context.Context, handles map[string]*runEnvironment, peerOf string) {
	ids := make([]string, 0, len(handles))
	for id := range handles {
		ids = append(ids, id)
	}
	eligible, err := e.repo.WorkspaceHandoffs(ctx, ids, peerOf, time.Now().UTC())
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("inspect workspace handoff: %v", err)
		}
		return
	}
	for _, id := range eligible {
		if peerOf != "" && e.isRunSchedulerActive(id) {
			continue
		}
		if e.workspaceTerminals.HasRunScope(id) || e.WorkspaceActive != nil && e.WorkspaceActive(domain.Run{ID: id}) {
			continue
		}
		e.detachIdleHandle(id, handles[id])
	}
}

func (e *Engine) detachIdleHandle(id string, env *runEnvironment) {
	if env == nil || !env.nodeMu.TryLock() {
		return
	}
	defer env.nodeMu.Unlock()
	if env.preparing.Load() || env.activeExecutions.Load() != 0 {
		return
	}
	// Never act on a replacement, even if it uses the same checkout.
	e.runEnvMu.Lock()
	if e.envChanges[id] != nil || e.runEnvs[id] != env {
		e.runEnvMu.Unlock()
		return
	}
	delete(e.runEnvs, id)
	e.runEnvMu.Unlock()
	if err := env.Detach(); err != nil {
		log.Printf("detach idle checkout %s: %v", id, err)
	}
}
