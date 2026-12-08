package runtime

import (
	"errors"
	"sync"
)

const workspaceRequestConcurrency = 8

var ErrWorkspaceRequestLimit = errors.New("too many workspace requests")

// WorkspaceRequestSlots bounds the number of active requests for each key.
// Its zero value is ready to use.
type WorkspaceRequestSlots struct {
	mu     sync.Mutex
	active map[string]int
}

// TryAcquire returns nil when the key is at capacity. Call a returned release once.
func (s *WorkspaceRequestSlots) TryAcquire(key string) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active[key] >= workspaceRequestConcurrency {
		return nil
	}
	if s.active == nil {
		s.active = make(map[string]int)
	}
	s.active[key]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.active[key] == 1 {
			delete(s.active, key)
			return
		}
		s.active[key]--
	}
}
