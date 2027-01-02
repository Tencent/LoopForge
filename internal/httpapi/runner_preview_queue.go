package httpapi

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

const (
	legacyPreviewConcurrency   = 4
	previewQueueWait           = 30 * time.Second
	previewQueueLimit          = 2048
	previewWorkspaceQueueLimit = 512
	previewQueueRequestBytes   = 16 << 20
)

var errRunnerPreviewBusy = errors.New("预览转发繁忙，请稍后重试")

// runnerPreviewQueue hands freed slots to workspaces in round-robin order.
// Idle slots are shared, and admission never blocks the Runner's socket reader.
type runnerPreviewQueue struct {
	mu      sync.Mutex
	active  int
	waiting int
	bytes   int
	order   []string
	queues  map[string][]*previewWaiter
}

type previewWaiter struct {
	ready chan struct{}
	bytes int
}

func (q *runnerPreviewQueue) acquire(ctx context.Context, closed <-chan struct{}, workspace string, size, concurrency int) (func(), error) {
	if err := previewWaitError(ctx, closed); err != nil {
		return nil, err
	}
	q.mu.Lock()
	if q.active < concurrency && q.waiting == 0 {
		q.active++
		q.mu.Unlock()
		return q.release, nil
	}
	waiting := q.queues[workspace]
	if q.waiting >= previewQueueLimit || len(waiting) >= previewWorkspaceQueueLimit || size > previewQueueRequestBytes-q.bytes {
		q.mu.Unlock()
		return nil, errRunnerPreviewBusy
	}
	if len(waiting) == 0 {
		q.order = append(q.order, workspace)
	}
	if q.queues == nil {
		q.queues = make(map[string][]*previewWaiter)
	}
	waiter := &previewWaiter{ready: make(chan struct{}), bytes: size}
	q.queues[workspace] = append(waiting, waiter)
	q.waiting++
	q.bytes += size
	q.mu.Unlock()

	timer := time.NewTimer(previewQueueWait)
	defer timer.Stop()
	select {
	case <-waiter.ready:
		if err := previewWaitError(ctx, closed); err != nil {
			q.release()
			return nil, err
		}
		return q.release, nil
	case <-ctx.Done():
		q.cancel(workspace, waiter)
		return nil, ctx.Err()
	case <-closed:
		q.cancel(workspace, waiter)
		return nil, errRunnerWorkspaceUnavailable
	case <-timer.C:
		q.cancel(workspace, waiter)
		return nil, errRunnerPreviewBusy
	}
}

func previewWaitError(ctx context.Context, closed <-chan struct{}) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-closed:
		return errRunnerWorkspaceUnavailable
	default:
		return nil
	}
}

func (q *runnerPreviewQueue) cancel(workspace string, waiter *previewWaiter) {
	q.mu.Lock()
	defer q.mu.Unlock()
	waiting := q.queues[workspace]
	if index := slices.Index(waiting, waiter); index >= 0 {
		q.queues[workspace] = slices.Delete(waiting, index, index+1)
		q.waiting--
		q.bytes -= waiter.bytes
		if len(q.queues[workspace]) == 0 {
			delete(q.queues, workspace)
			index := slices.Index(q.order, workspace)
			q.order = slices.Delete(q.order, index, index+1)
		}
		return
	}
	// Admission won the race with cancellation. Pass its slot to the next waiter.
	q.releaseLocked()
}

func (q *runnerPreviewQueue) release() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.releaseLocked()
}

func (q *runnerPreviewQueue) releaseLocked() {
	if q.waiting == 0 {
		q.active--
		return
	}
	workspace := q.order[0]
	q.order[0] = ""
	q.order = q.order[1:]
	waiting := q.queues[workspace]
	waiter := waiting[0]
	waiting[0] = nil
	if len(waiting) == 1 {
		delete(q.queues, workspace)
	} else {
		q.queues[workspace] = waiting[1:]
		q.order = append(q.order, workspace)
	}
	q.waiting--
	q.bytes -= waiter.bytes
	close(waiter.ready)
}
