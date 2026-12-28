package gitwork

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"agentflow/internal/domain"
	"agentflow/internal/procwatch"
)

const cloneConcurrencyEnv = "AGENTFLOW_REPOSITORY_CLONE_CONCURRENCY"

var simpleCheckoutDir = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*$`)

// Only parallelize new, unambiguous siblings on the host. Existing workspaces,
// local sources, non-portable names, borrowed sandboxes and legacy root layouts
// retain the original ordered path, including its validation and error messages.
func checkoutWorkers(ctx context.Context, root string, repos []domain.RepositoryContext) int {
	if len(repos) < 2 || HasWorkspaceExecutor(ctx) || !filepath.IsAbs(root) {
		return 1
	}
	limit := 2
	if raw := strings.TrimSpace(os.Getenv(cloneConcurrencyEnv)); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 1 {
			return 1
		}
		limit = min(n, 4)
	}
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		return 1
	}
	seenDir, seenID, seenRemote := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, rc := range repos {
		dir := strings.ToLower(rc.WorkspaceDir)
		id := strings.ToLower(strings.TrimSpace(rc.RepositoryID))
		remote := strings.ToLower(strings.TrimSpace(rc.CloneURL))
		if id == "" || rc.LocalPath != "" || ValidateRemoteURL(rc.CloneURL, false) != nil {
			return 1
		}
		if !simpleCheckoutDir.MatchString(rc.WorkspaceDir) || strings.HasSuffix(dir, ".") || !filepath.IsLocal(dir) {
			return 1
		}
		if seenDir[dir] || seenID[id] || seenRemote[remote] {
			return 1
		}
		if _, err := os.Lstat(filepath.Join(root, rc.WorkspaceDir)); !os.IsNotExist(err) {
			return 1
		}
		seenDir[dir], seenID[id], seenRemote[remote] = true, true, true
	}
	return min(limit, len(repos))
}

type priorCheckoutKey struct{}

// WaitForPriorCheckouts is used before the rare fallback that may initialize a
// remote branch. A later repository must never publish if an earlier one failed.
func WaitForPriorCheckouts(ctx context.Context) error {
	if wait, ok := ctx.Value(priorCheckoutKey{}).(func() error); ok {
		return wait()
	}
	return ctx.Err()
}

// PrepareCheckouts runs a bounded number of independent checkouts per workspace.
// Stop scheduling at the first failure and join every started checkout before
// handing the workspace back. Preserve error precedence in repository order.
func PrepareCheckouts(ctx context.Context, root string, repos []domain.RepositoryContext, prepare func(context.Context, int) error) error {
	workers := checkoutWorkers(ctx, root, repos)
	if workers == 1 {
		for i := range repos {
			if err := prepare(ctx, i); err != nil {
				return err
			}
		}
		return nil
	}
	ctx = procwatch.SerializeObserver(ctx)
	var mu sync.Mutex
	var wg sync.WaitGroup
	next, stopped := 0, false
	done := make([]chan struct{}, len(repos))
	errs := make([]error, len(repos))
	for range workers {
		wg.Go(func() {
			for {
				mu.Lock()
				if stopped || next == len(repos) || ctx.Err() != nil {
					mu.Unlock()
					return
				}
				i := next
				next++
				done[i] = make(chan struct{})
				mu.Unlock()
				wait := func() error {
					for j := 0; j < i; j++ {
						select {
						case <-done[j]:
							if errs[j] != nil {
								return errs[j]
							}
						case <-ctx.Done():
							return ctx.Err()
						}
					}
					return ctx.Err()
				}
				err := prepare(context.WithValue(ctx, priorCheckoutKey{}, wait), i)
				mu.Lock()
				errs[i] = err
				close(done[i])
				if err != nil {
					stopped = true
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	if next < len(repos) {
		return ctx.Err()
	}
	return nil
}
