package runtime

import (
	"container/list"
	"context"
	"sync"
)

const workspaceRequestConcurrency = 8

// WorkspaceRequestSlots gives each workspace its own request queue.
// Its zero value is ready to use.
type WorkspaceRequestSlots struct {
	mu     sync.Mutex
	queues map[string]*workspaceRequestQueue
}

type workspaceRequestQueue struct {
	active  int
	waiting list.List
}

// WorkspaceRequestSlot represents one request in a workspace's queue.
type WorkspaceRequestSlot struct {
	slots *WorkspaceRequestSlots
	key   string
	ready chan struct{}
	entry *list.Element
}

func (s *WorkspaceRequestSlots) Acquire(ctx context.Context, key string) (func(), error) {
	return s.Enqueue(key).Wait(ctx)
}

// Enqueue registers a request in arrival order without blocking the caller.
func (s *WorkspaceRequestSlots) Enqueue(key string) *WorkspaceRequestSlot {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.queues == nil {
		s.queues = make(map[string]*workspaceRequestQueue)
	}
	queue := s.queues[key]
	if queue == nil {
		queue = &workspaceRequestQueue{}
		s.queues[key] = queue
	}
	slot := &WorkspaceRequestSlot{slots: s, key: key, ready: make(chan struct{})}
	if queue.active < workspaceRequestConcurrency {
		queue.active++
		close(slot.ready)
	} else {
		slot.entry = queue.waiting.PushBack(slot)
	}
	return slot
}

// Wait blocks until the request has a slot or ctx ends. Call Wait once, and
// call the returned release once if it succeeds.
func (slot *WorkspaceRequestSlot) Wait(ctx context.Context) (func(), error) {
	select {
	case <-slot.ready:
	case <-ctx.Done():
	}
	if err := ctx.Err(); err != nil {
		slot.release()
		return nil, err
	}
	return slot.release, nil
}

func (slot *WorkspaceRequestSlot) release() {
	s := slot.slots
	s.mu.Lock()
	defer s.mu.Unlock()
	queue := s.queues[slot.key]
	if slot.entry != nil {
		queue.waiting.Remove(slot.entry)
		return
	}
	if next := queue.waiting.Front(); next != nil {
		waiting := queue.waiting.Remove(next).(*WorkspaceRequestSlot)
		waiting.entry = nil
		close(waiting.ready)
		return
	}
	queue.active--
	if queue.active == 0 {
		delete(s.queues, slot.key)
	}
}
