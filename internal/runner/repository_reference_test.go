package runner

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestRunnerReferenceRepository(t *testing.T) {
	remote := bareRemoteWithBaseline(t)
	rc := domain.RunnerRepository{RepositoryID: "docs", CloneURL: remote, Dir: "docs", Ref: "master", ReferenceOnly: true}
	dir := t.TempDir()
	if err := checkoutRepository(t.Context(), dir, &rc); err != nil {
		t.Fatal(err)
	}
	if runGitT(t, dir, "branch", "--show-current") != "" || runGitT(t, dir, "rev-parse", "--is-shallow-repository") != "true" || runGitT(t, dir, "remote", "get-url", "--push", "origin") != "file:///dev/null" {
		t.Fatal("reference checkout is not pinned")
	}
	if err := os.WriteFile(filepath.Join(dir, "local.txt"), []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkoutRepositoryForPreparation(t.Context(), dir, &rc, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "local.txt")); err != nil {
		t.Fatal(err)
	}
	inv := &domain.RunnerInvocation{Repositories: []domain.RunnerRepository{{RepositoryID: "api", Dir: "api", CloneURL: remote}, rc}}
	if dirs := patchInventoryDirs(inv); !slices.Equal(dirs, []string{"api"}) {
		t.Fatalf("wrong patch scope: %v", dirs)
	}
	rc.WorkBranch, rc.IntegrateBranch = "feature/new", "main"
	if err := checkoutRepository(t.Context(), dir, &rc); err == nil {
		t.Fatal("accepted conflicting work branch")
	}
	if results, err := integrateTaskRepositories(t.Context(), dir, &domain.RunnerInvocation{Repositories: []domain.RunnerRepository{rc}}, ""); err != nil || len(results) != 0 {
		t.Fatalf("reference targeted by integration: %+v, err=%v", results, err)
	}
}

// An actual registered Runner, two temporary Git repositories and an offline
// Docker sandbox exercise the control-plane wire format and script fanout.
func TestReferenceScopeInConnectedDockerRunner(t *testing.T) {
	if os.Getenv("AGENTFLOW_TEST_DOCKER") != "1" {
		t.Skip("set AGENTFLOW_TEST_DOCKER=1 to use a local Docker daemon")
	}
	useTempDirOutsideTmp(t, os.Getenv("AGENTFLOW_DOCKER_TEST_ROOT"))
	t.Setenv("AGENTFLOW_DOCKER_NETWORK", "none")
	if os.Getenv("AGENTFLOW_ISOLATED_IMAGE") == "" {
		t.Setenv("AGENTFLOW_ISOLATED_IMAGE", "golang:1.26.11-bookworm")
	}
	server, store, en := newDaemonTestServer(t)
	root := t.TempDir()
	base := bareRemoteWithBaseline(t)
	reference := bareRemoteWithBaseline(t)
	daemon, err := New(Config{ServerURL: server.URL, BootstrapToken: "boot-secret", StatePath: filepath.Join(t.TempDir(), "runner.json"), Name: "scope-runner", MaxConcurrency: 1, HeartbeatInterval: time.Second, LongPollTimeout: time.Second, DefaultWorkspaceRoot: root, DisableAutoUpdate: true})
	if err != nil {
		t.Fatal(err)
	}
	// This namespace was generated for a new t.TempDir. Never touch a
	// pre-existing namespace, even in an opt-in integration test.
	cache := runtime.RepositoryCacheRoot()
	if cache != "" {
		if _, err := os.Lstat(cache); !os.IsNotExist(err) {
			t.Fatal("test cache namespace already exists")
		}
		t.Cleanup(func() {
			if err := os.RemoveAll(cache); err != nil {
				t.Error(err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { defer close(stopped); _ = daemon.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-stopped:
		case <-time.After(30 * time.Second):
			t.Error("runner did not stop")
		}
	})
	waitFor(t, 30*time.Second, "connected runner", daemon.wsOnline.Load)
	machine := store.Runners()[0]
	machine.OwnerUserID = 42
	if err := store.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefaultRunner(42, machine.ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	profile := domain.SandboxProfile{ID: "scope-docker", Name: "Scoped repositories", Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: runtime.IsolatedDockerfile}}
	if err := store.PutSandbox(profile); err != nil {
		t.Fatal(err)
	}
	workflow := domain.WorkflowDefinition{ID: "check-reference", Name: "Check scope", SandboxProfileID: profile.ID, Nodes: []domain.WorkflowNode{{
		ID: "check", Name: "Check mixed scope", Type: "script", ExecutionScope: domain.ExecutionScopeRepositories, ScriptLanguage: "shell", MaxAttempts: 1,
		Script: `set -eu
test -f /.dockerenv
test "$AGENTFLOW_REPOSITORY_ID" = api
test "$(git branch --show-current)" = "$AGENTFLOW_WORK_BRANCH"
test -n "$AGENTFLOW_WORK_BRANCH"
test -f ../docs/README.md
test "$(git -C ../docs branch --show-current)" = ""
test "$(git -C ../docs rev-parse --is-shallow-repository)" = true
test "$(git -C ../docs remote get-url --push origin)" = file:///dev/null
test ! -e ../unused
printf 'docker-mixed-scope-ok\n'`,
	}}}
	if err := store.PutWorkflow(workflow); err != nil {
		t.Fatal(err)
	}
	run, err := en.StartWithRepositoriesContext(workflow.ID, "verify", []domain.RepositoryContext{
		{RepositoryID: "api", Name: "api", CloneURL: base, BaseBranch: "master"},
		{RepositoryID: "docs", Name: "docs", CloneURL: reference, BaseBranch: "master", ReadOnly: true, ReferenceOnly: true},
	}, domain.TelemetryContext{ResponsibleUserID: 42})
	if err != nil {
		t.Fatal(err)
	}
	var final domain.Run
	waitFor(t, 2*time.Minute, "Docker run", func() bool {
		final, _ = store.Run(run.ID)
		return domain.TerminalRunStatus(final.Status) || final.Status == "waiting_approval"
	})
	if final.Status != "succeeded" || !strings.Contains(final.Nodes["check"].Output, "docker-mixed-scope-ok") {
		t.Fatalf("status=%s node=%+v", final.Status, final.Nodes["check"])
	}
	if got := runGitT(t, reference, "for-each-ref", "--format=%(refname)"); got != "refs/heads/master" {
		t.Fatalf("unexpected reference remote branches: %s", got)
	}
	t.Logf("run=%s, worker=%s, status=%s, check=%s", run.ID, final.ExecutionContext.ExecutionRunnerID, final.Status, final.Nodes["check"].Output)
}
