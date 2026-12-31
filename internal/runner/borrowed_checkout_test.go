package runner

import (
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/runtime"
)

func TestTaskRepositoryContextBorrowsWorkspaceWithEligibleHostCache(t *testing.T) {
	if err := runtime.SetRepositoryCacheRoot(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.SetRepositoryCacheRoot("") })
	inv := &domain.RunnerInvocation{Repositories: []domain.RunnerRepository{{RepositoryID: "cold"}, {RepositoryID: "warm", PreserveCheckout: true}}}
	for driver, want := range map[string]string{domain.SandboxDriverDocker: runtime.RepositoryCacheRoot(), domain.SandboxDriverNative: runtime.RepositoryCacheRoot(), domain.SandboxDriverLocal: ""} {
		task := domain.RunnerTask{Sandbox: domain.RunnerSandbox(domain.SandboxProfile{Driver: driver})}
		ctx := taskRepositoryContext(t.Context(), task, nil, inv)
		if got := gitwork.RepositoryCacheFrom(ctx); got != want || !gitwork.HasWorkspaceExecutor(ctx) {
			t.Errorf("driver %q: cache=%q want %q sandbox=%v", driver, got, want, gitwork.HasWorkspaceExecutor(ctx))
		}
	}
}
