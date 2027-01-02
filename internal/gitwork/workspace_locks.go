package gitwork

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type workspaceLockEntry struct {
	sem  chan struct{}
	refs int
}

// WorkspaceLocks serializes Git operations by canonical directory. Use
// separate tables for preparation and identity: preparation also sets the
// identity. The zero value is ready to use and keeps no idle workspaces.
type WorkspaceLocks struct {
	mu      sync.Mutex
	entries map[string]*workspaceLockEntry
}

// Lock waits for the workspace until ctx is canceled. The caller must
// release the returned lock when the Git operation is complete.
func (t *WorkspaceLocks) Lock(ctx context.Context, workspace string) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := workspaceLockKey(workspace)

	t.mu.Lock()
	if t.entries == nil {
		t.entries = make(map[string]*workspaceLockEntry)
	}
	entry, ok := t.entries[key]
	if !ok {
		entry = &workspaceLockEntry{sem: make(chan struct{}, 1)}
		t.entries[key] = entry
	}
	entry.refs++
	t.mu.Unlock()

	releaseRef := func() {
		t.mu.Lock()
		entry.refs--
		if entry.refs == 0 && t.entries[key] == entry {
			delete(t.entries, key)
		}
		t.mu.Unlock()
	}

	select {
	case entry.sem <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-entry.sem
			releaseRef()
			return nil, err
		}
	case <-ctx.Done():
		releaseRef()
		return nil, ctx.Err()
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			<-entry.sem
			releaseRef()
		})
	}, nil
}

func workspaceLockKey(workspace string) string {
	return canonicalWorkspaceLockKey(workspace, isCaseInsensitiveOS(runtime.GOOS))
}

func isCaseInsensitiveOS(goos string) bool {
	return goos == "darwin" || goos == "windows"
}

func canonicalWorkspaceLockKey(workspace string, caseInsensitive bool) string {
	key := filepath.Clean(strings.TrimSpace(workspace))
	if abs, err := filepath.Abs(key); err == nil {
		key = abs
	}
	if resolved, err := filepath.EvalSymlinks(key); err == nil {
		key = filepath.Clean(resolved)
	} else if resolved, ok := resolveExistingAncestor(key); ok {
		key = resolved
	}
	if caseInsensitive {
		key = strings.ToLower(key)
	}
	return key
}

func resolveExistingAncestor(path string) (string, bool) {
	var tail []string
	cur := path
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", false
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, filepath.Clean(resolved))
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Join(parts...), true
		}
	}
}
