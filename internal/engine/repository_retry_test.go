package engine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

func TestPrepareRepositoryStopsOnRemoteFailure(t *testing.T) {
	remote := newBranchRemote(t)
	for _, tc := range []struct {
		name, message string
		cache         bool
	}{
		{"auth without cache", "fatal: could not read Username", false},
		{"auth with cache", "The requested URL returned error: 403", true},
		{"network with cache", "Could not resolve host: example.invalid", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := 0
			failed := errors.New("exit status 128")
			ctx := gitwork.WithWorkspaceExecutor(t.Context(), func(context.Context, string, gitwork.WorkspaceCommand) (string, error) {
				n++
				return tc.message, failed
			})
			if tc.cache {
				ctx = gitwork.WithRepositoryCache(ctx, t.TempDir())
			}
			err := prepareRepository(ctx, t.TempDir(), domain.RepositoryContext{RepositoryID: "app", CloneURL: remote, BaseBranch: "master"})
			if !errors.Is(err, failed) || n != 1 {
				t.Fatalf("commands=%d, want one attempt, err=%v", n, err)
			}
			if strings.HasPrefix(tc.name, "auth") && !strings.Contains(explainGitAuthFailure(err, false).Error(), "未配置 Git Token") {
				t.Fatalf("missing token hint: %v", err)
			}
		})
	}
}
