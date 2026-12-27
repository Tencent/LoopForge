package gitwork

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var localIdentityLocks sync.Map

func workspaceIdentityMutex(workspace string) *sync.Mutex {
	key := filepath.Clean(CommandDir(workspace))
	if mu, ok := localIdentityLocks.Load(key); ok {
		return mu.(*sync.Mutex)
	}
	fresh := &sync.Mutex{}
	actual, _ := localIdentityLocks.LoadOrStore(key, fresh)
	return actual.(*sync.Mutex)
}

func isGitConfigLockError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "config.lock") ||
		strings.Contains(msg, "could not lock config file") ||
		strings.Contains(msg, "无法锁定配置文件")
}

func readLocalConfigValue(ctx context.Context, workspace, key string) (string, bool) {
	out, err := C(ctx, workspace, "config", "--local", "--get", key)
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(out), true
}

// EnsureLocalIdentity configures local git user.name and user.email safely
// across parallel nodes sharing one workspace. When both values already match,
// it exits via a read-only check without touching .git/config.lock. When a
// write is required, it serializes callers per workspace and retries bounded
// cross-process .git/config.lock contention.
func EnsureLocalIdentity(ctx context.Context, workspace, name, email string) error {
	name = strings.TrimSpace(name)
	email = strings.TrimSpace(email)
	if name == "" || email == "" {
		return nil
	}
	items := []struct {
		key, value string
	}{
		{key: "user.name", value: name},
		{key: "user.email", value: email},
	}

	// Fast read-only path: parallel read-only nodes (e.g. review-astra and
	// review-carbon) never touch .git/config.lock once identity is already set.
	allMatch := true
	for _, item := range items {
		if cur, ok := readLocalConfigValue(ctx, workspace, item.key); !ok || cur != item.value {
			allMatch = false
			break
		}
	}
	if allMatch {
		return nil
	}

	mu := workspaceIdentityMutex(workspace)
	mu.Lock()
	defer mu.Unlock()

	const maxAttempts = 8
	for _, item := range items {
		if cur, ok := readLocalConfigValue(ctx, workspace, item.key); ok && cur == item.value {
			continue
		}
		var lastErr error
		backoff := 25 * time.Millisecond
		for attempt := 1; attempt <= maxAttempts; attempt++ {
			if _, err := C(ctx, workspace, "config", "--local", item.key, item.value); err == nil {
				lastErr = nil
				break
			} else {
				lastErr = err
				if !isGitConfigLockError(err) || attempt == maxAttempts {
					break
				}
				if cur, ok := readLocalConfigValue(ctx, workspace, item.key); ok && cur == item.value {
					lastErr = nil
					break
				}
				select {
				case <-ctx.Done():
					return fmt.Errorf("configure git %s: %w", item.key, ctx.Err())
				case <-time.After(backoff):
				}
				if backoff < 200*time.Millisecond {
					backoff *= 2
				}
			}
		}
		if lastErr != nil {
			return fmt.Errorf("configure git %s: %w", item.key, lastErr)
		}
	}
	return nil
}
