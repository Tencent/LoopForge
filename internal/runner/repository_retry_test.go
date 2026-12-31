package runner

import (
	"context"
	"errors"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

func TestRunnerCacheKeepsRemoteFailures(t *testing.T) {
	repo := &domain.RunnerRepository{RepositoryID: "app", CloneURL: bareRemoteWithBaseline(t), Ref: "master"}
	for _, msg := range []string{"fatal: Authentication failed", "Connection timed out"} {
		n := 0
		failed := errors.New(msg)
		ctx := gitwork.WithWorkspaceExecutor(t.Context(), func(context.Context, string, gitwork.WorkspaceCommand) (string, error) {
			n++
			return "", failed
		})
		ctx = gitwork.WithRepositoryCache(ctx, t.TempDir())
		if err := cloneRepository(ctx, t.TempDir(), repo); !errors.Is(err, failed) || n != 1 {
			t.Fatalf("commands=%d, want one attempt, err=%v", n, err)
		}
	}
}
