package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
)

func TestEvolutionSharedAssetCannotStartOrPublish(t *testing.T) {
	env := newEvoTestEnv(t)
	p := env.seedPendingProposal(t, "shared-blocked")
	agent, _ := env.store.Agent(env.agent.ID)
	agent.Shared = true
	if err := env.store.PutAgent(agent); err != nil {
		t.Fatal(err)
	}
	requestJSONAuthed[map[string]any](t, env.router, env.user, http.MethodPost, "/api/evolution/proposals", map[string]any{"projectId": "evo-p", "assetKind": "agent", "assetId": agent.ID}, http.StatusConflict)
	for _, body := range []map[string]any{{"mode": "canary"}, {"mode": "release"}, {"force": true}} {
		requestJSONAuthed[map[string]any](t, env.router, env.user, http.MethodPost, "/api/evolution/proposals/"+p.ID+"/approve", body, http.StatusConflict)
	}
	requestJSON[map[string]any](t, env.router, http.MethodPut, "/api/evolution/policies/agent/"+agent.ID, map[string]any{"level": 2}, http.StatusConflict)
	stored, _ := env.store.EvoProposal(p.ID)
	live, _ := env.store.Agent(agent.ID)
	if stored.Status != domain.EvoProposalPending || live.Prompt != p.BaseContent {
		t.Fatal("blocked mutation changed live state")
	}
}

func TestEvolutionL3RequiresDeploymentOptIn(t *testing.T) {
	t.Setenv("AGENTFLOW_EVOLUTION_AUTO_ENABLED", "false")
	env := newEvoTestEnv(t)
	requestJSON[map[string]any](t, env.router, http.MethodPut, "/api/evolution/policies/agent/"+env.agent.ID, map[string]any{"level": 3}, http.StatusConflict)
	// A previously stored L3 policy cannot bypass the deployment switch.
	if err := env.store.PutEvoPolicy(domain.EvoPolicy{AssetKind: "agent", AssetID: env.agent.ID, ProjectID: "evo-p", Level: 3}); err != nil {
		t.Fatal(err)
	}
	p := env.seedPendingProposal(t, "auto-disabled")
	asset, _ := env.h.loadAsset(p.AssetKind, p.AssetID)
	if env.h.autoEvolution(asset) {
		t.Fatal("L3 default enabled")
	}
	if _, err := env.h.startCanary(p, asset, 0, 50, 5, "", true); err == nil {
		t.Fatal("automatic trial bypassed opt-in")
	}
	if _, err := env.h.startCanary(p, asset, env.user.ID, 50, 5, "", false); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		env.seedArmRun(t, "disabled-canary-"+string(rune('a'+i)), domain.ContentHash(p.CandidateContent), time.Now().UTC(), "succeeded")
		env.seedArmRun(t, "disabled-control-"+string(rune('a'+i)), p.BaseHash, time.Now().UTC(), "succeeded")
	}
	env.h.sweepTrials(time.Now().UTC())
	got, _ := env.store.EvoProposal(p.ID)
	if got.Status != domain.EvoProposalCanary || got.Canary.Status != domain.EvoCanaryPassed {
		t.Fatal("stored L3 policy automatically released while disabled")
	}
	overview := requestJSON[domain.EvoOverview](t, env.router, http.MethodGet, "/api/evolution/overview?projectId=evo-p", nil, http.StatusOK)
	if overview.AutoEnabled {
		t.Fatal("UI advertised automatic evolution")
	}
	t.Setenv("AGENTFLOW_EVOLUTION_AUTO_ENABLED", "true")
	env.h.sweepTrials(time.Now().UTC())
	got, _ = env.store.EvoProposal(p.ID)
	if got.Status != domain.EvoProposalReleased {
		t.Fatal("explicit opt-in did not enable L3")
	}
}

func TestEvolutionTrialStatsExcludeForeignProjects(t *testing.T) {
	env := newEvoTestEnv(t)
	hash := domain.ContentHash(env.agent.Prompt)
	env.seedArmRun(t, "own", hash, time.Now().UTC(), "succeeded")
	foreign, _ := env.store.RunState("own")
	foreign.ID, foreign.Status = "foreign", "failed"
	foreign.Revision = 0
	foreign.ExecutionContext.ProjectID = "other"
	foreign.Nodes = map[string]*domain.NodeRun{"code": {NodeID: "code", Status: "failed"}}
	if err := env.store.PutRun(foreign); err != nil {
		t.Fatal(err)
	}
	if err := env.store.PutRunAssetPins([]domain.RunAssetPin{{RunID: foreign.ID, AssetKind: "agent", AssetID: env.agent.ID, Hash: hash, CreatedAt: time.Now().UTC()}}); err != nil {
		t.Fatal(err)
	}
	asset, _ := env.h.loadAsset("agent", env.agent.ID)
	if _, ok := env.h.trialScore("other", "foreign", asset); !ok {
		t.Fatal("missing foreign fixture")
	}
	pins := env.store.AssetPinsBetween("agent", env.agent.ID, time.Time{}, time.Time{}, 100)
	stats := env.h.armStats("evo-p", pins, hash, asset, 0)
	if stats.Runs != 1 || stats.Clean != 1 || stats.Failed != 0 {
		t.Fatalf("foreign project polluted trial stats: %+v", stats)
	}
}

func TestEvolutionUnsupportedSamplesDoNotCallImprover(t *testing.T) {
	env := newEvoTestEnv(t)
	source := env.seedRun(t, "repository-runner-source", "failed", "failed", "failed")
	source.Repository.RepositoryID = "bound-repo"
	source.ExecutionContext.ExecutionMode = domain.ExecutionModeRunner
	if err := env.store.PutRun(source); err != nil {
		t.Fatal(err)
	}
	called := make(chan struct{}, 1)
	setEvoImproveForTest(func(context.Context, domain.EvoProposal, string, string, domain.User) (string, error) {
		called <- struct{}{}
		return "", nil
	})
	t.Cleanup(func() { setEvoImproveForTest(nil) })
	p := requestJSONAuthed[domain.EvoProposal](t, env.router, env.user, http.MethodPost, "/api/evolution/proposals", map[string]any{"projectId": "evo-p", "assetKind": "agent", "assetId": env.agent.ID}, http.StatusAccepted)
	failed := env.waitProposal(t, p.ID, domain.EvoProposalFailed)
	if !strings.Contains(failed.Error, "远程执行机器") || len(env.store.EvoReplays(p.ID)) != 0 {
		t.Fatalf("unsupported sample was not rejected early: %+v", failed)
	}
	select {
	case <-called:
		t.Fatal("unsupported sample incurred a model call")
	default:
	}
}

func TestEvolutionBoundRepositoryCloudSampleRunsReplay(t *testing.T) {
	env := newEvoTestEnv(t)
	repoDir := filepath.Join(t.TempDir(), "sample-repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repoDir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-b", "main")
	runGit("config", "user.name", "Tester")
	runGit("config", "user.email", "tester@example.test")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "init")
	sha := runGit("rev-parse", "HEAD")

	source := env.seedRun(t, "bound-repo-cloud-source", "failed", "failed", "failed")
	source.Repository = domain.RepositoryContext{
		RepositoryID:    "bound-repo",
		Name:            "sample-repo",
		LocalPath:       repoDir,
		BaseBranch:      "main",
		BaseCommit:      sha,
		WorkBranch:      "feature/prod",
		IntegrateBranch: "release",
	}
	if err := env.store.PutRun(source); err != nil {
		t.Fatal(err)
	}
	setEvoImproveForTest(func(context.Context, domain.EvoProposal, string, string, domain.User) (string, error) {
		return `{"title":"改进代码修复提示","rationale":"明确检查仓库代码后再输出","content":"{{input}}\n先检查仓库代码再修复问题。"}`, nil
	})
	t.Cleanup(func() { setEvoImproveForTest(nil) })

	p := requestJSONAuthed[domain.EvoProposal](t, env.router, env.user, http.MethodPost, "/api/evolution/proposals", map[string]any{"projectId": "evo-p", "assetKind": "agent", "assetId": env.agent.ID}, http.StatusAccepted)
	done := env.waitProposal(t, p.ID, domain.EvoProposalPending)
	replays := env.store.EvoReplays(done.ID)
	if len(replays) == 0 {
		t.Fatalf("expected offline git replay to run, got proposal=%+v", done)
	}
	for _, r := range replays {
		if r.Status != "succeeded" || r.Outcome == domain.EvoOutcomeBlocked {
			t.Fatalf("unexpected bound-repo replay result: %+v", r)
		}
		run, ok := env.store.RunState(r.RunID)
		if !ok {
			t.Fatalf("missing replay run %s", r.RunID)
		}
		if run.Repository.IntegrateBranch != "" || !strings.HasPrefix(run.Repository.WorkBranch, "evo/") {
			t.Fatalf("replay run repository not isolated: %+v", run.Repository)
		}
		if run.Repository.BaseCommit != sha {
			t.Fatalf("replay run lost BaseCommit: got %q, want %q", run.Repository.BaseCommit, sha)
		}
	}
}

func TestEvolutionMandatoryCloudPoolRejectsBeforeImprover(t *testing.T) {
	env := newEvoTestEnv(t)
	source := env.seedRun(t, "cloud-then-pool-source", "failed", "failed", "failed")
	source.Repository.RepositoryID = "bound-repo"
	source.ExecutionContext.ExecutionMode = domain.ExecutionModeCloud
	if err := env.store.PutRun(source); err != nil {
		t.Fatal(err)
	}
	env.engine.ConfigureCloudRunnerPool(engine.CloudRunnerPool{
		Label:    "cloud-pool",
		Projects: []string{"evo-p"},
		Required: true,
	})
	called := make(chan struct{}, 1)
	setEvoImproveForTest(func(context.Context, domain.EvoProposal, string, string, domain.User) (string, error) {
		called <- struct{}{}
		return "", nil
	})
	t.Cleanup(func() { setEvoImproveForTest(nil) })

	p := requestJSONAuthed[domain.EvoProposal](t, env.router, env.user, http.MethodPost, "/api/evolution/proposals", map[string]any{"projectId": "evo-p", "assetKind": "agent", "assetId": env.agent.ID}, http.StatusAccepted)
	failed := env.waitProposal(t, p.ID, domain.EvoProposalFailed)
	if !strings.Contains(failed.Error, "远程执行机器") || len(env.store.EvoReplays(p.ID)) != 0 {
		t.Fatalf("mandatory cloud pool sample was not rejected before improver: %+v", failed)
	}
	select {
	case <-called:
		t.Fatal("mandatory cloud pool sample incurred a model call")
	default:
	}
}

// Regression for P2: when a replay fails during offline repository snapshot
// preparation (e.g., recorded BaseCommit is no longer available), it must
// settle as EvoOutcomeBlocked with the checkout error rather than regressed.
func TestEvolutionUnavailableBaseCommitSettlesAsBlockedNotRegressed(t *testing.T) {
	env := newEvoTestEnv(t)
	repoDir := filepath.Join(t.TempDir(), "blocked-sha-repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repoDir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-b", "main")
	runGit("config", "user.name", "Tester")
	runGit("config", "user.email", "tester@example.test")
	if err := os.WriteFile(filepath.Join(repoDir, "app.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "app.txt")
	runGit("commit", "-m", "init")
	validSHA := runGit("rev-parse", "HEAD")

	// Diagnosis sample with valid BaseCommit (fixed on replay) + succeeded
	// regression sample whose BaseCommit is no longer available in the repo.
	diag := env.seedRun(t, "diag-valid-sha", "failed", "failed", "failed")
	diag.Repository = domain.RepositoryContext{
		RepositoryID: "bound-repo",
		Name:         "app",
		LocalPath:    repoDir,
		BaseBranch:   "main",
		BaseCommit:   validSHA,
		WorkBranch:   "feature/diag",
	}
	if err := env.store.PutRun(diag); err != nil {
		t.Fatal(err)
	}
	reg := env.seedRun(t, "reg-missing-sha", "succeeded", "succeeded", "")
	reg.Repository = domain.RepositoryContext{
		RepositoryID: "bound-repo",
		Name:         "app",
		LocalPath:    repoDir,
		BaseBranch:   "main",
		BaseCommit:   "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
		WorkBranch:   "feature/gone",
	}
	if err := env.store.PutRun(reg); err != nil {
		t.Fatal(err)
	}
	setEvoImproveForTest(func(context.Context, domain.EvoProposal, string, string, domain.User) (string, error) {
		return `{"title":"改进代码检查","rationale":"先读代码再改","content":"{{input}}\n先检查代码后再完成修复。"}`, nil
	})
	t.Cleanup(func() { setEvoImproveForTest(nil) })

	p := requestJSONAuthed[domain.EvoProposal](t, env.router, env.user, http.MethodPost, "/api/evolution/proposals", map[string]any{"projectId": "evo-p", "assetKind": "agent", "assetId": env.agent.ID}, http.StatusAccepted)
	done := env.waitProposal(t, p.ID, domain.EvoProposalPending)
	replays := env.store.EvoReplays(done.ID)
	foundBlocked := false
	for _, r := range replays {
		if r.SourceRunID == reg.ID {
			foundBlocked = true
			if r.Outcome != domain.EvoOutcomeBlocked {
				t.Fatalf("unavailable BaseCommit replay outcome = %q, want %q (error=%q)", r.Outcome, domain.EvoOutcomeBlocked, r.Error)
			}
			if !strings.Contains(r.Error, "deadbeef") {
				t.Fatalf("blocked replay must preserve unavailable commit error, got: %q", r.Error)
			}
		}
	}
	if !foundBlocked {
		t.Fatalf("missing replay record for %s: %+v", reg.ID, replays)
	}
	if done.Summary.Regressed != 0 || done.Summary.Blocked != 1 {
		t.Fatalf("unexpected ReplaySummary: %+v", done.Summary)
	}
}

// Regression for P2: preflight must resolve execution target using the proposal
// initiator's configuration, not the historic source run's ResponsibleUserID.
func TestEvolutionPreflightUsesProposalInitiatorNotSourceUserRunner(t *testing.T) {
	env := newEvoTestEnv(t)
	dockerProfile := domain.SandboxProfile{
		ID:         "docker-std-evo",
		Name:       "Std Docker",
		Driver:     domain.SandboxDriverDocker,
		Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"},
	}
	if err := env.store.PutSandbox(dockerProfile); err != nil {
		t.Fatal(err)
	}
	agent, _ := env.store.Agent(env.agent.ID)
	agent.Verification = []domain.VerificationGate{{ID: "cmd", Mode: "command", Commands: []string{"exit 0"}, ExecutionScope: "run"}}
	if err := env.store.PutAgent(agent); err != nil {
		t.Fatal(err)
	}
	wf, _ := env.store.Workflow(env.wf.ID)
	wf.SandboxProfileID = dockerProfile.ID
	if err := env.store.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}

	// Source user originally ran on cloud, then later selected a personal CLI runner.
	if err := env.store.PutUser(domain.User{StaffID: 3199, LoginName: "source-runner-user", ChineseName: "源用户"}); err != nil {
		t.Fatal(err)
	}
	srcUser, _ := env.store.UserByLoginName("source-runner-user")
	proj, _ := env.store.Project("evo-p")
	proj.Members = []domain.ProjectMember{
		{UserID: env.user.ID, Role: "admin"},
		{UserID: srcUser.ID, Role: "member"},
	}
	if err := env.store.PutProject(proj); err != nil {
		t.Fatal(err)
	}
	runner := domain.Runner{
		ID:               "src-personal-runner",
		Name:             "Src Personal Runner",
		OwnerUserID:      srcUser.ID,
		SharedProjectIDs: []string{"evo-p"},
		Status:           domain.RunnerStatusOnline,
		RunnerVersion:    domain.RunnerVersionEvolutionReplay,
	}
	if err := env.store.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	if err := env.store.SetRunnerSharedProjects(runner.ID, srcUser.ID, []string{"evo-p"}); err != nil {
		t.Fatal(err)
	}
	if err := env.store.SetDefaultRunner(srcUser.ID, runner.ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if got := env.store.ResolveRunnerDefaults(srcUser.ID, "evo-p").Runner.ID; got != runner.ID {
		t.Fatalf("source user default runner did not resolve for evo-p: got %q, want %q", got, runner.ID)
	}

	source := env.seedRun(t, "cloud-cmd-source", "failed", "failed", "failed")
	source.WorkflowSnapshot = wf
	source.ExecutionContext.ResponsibleUserID = srcUser.ID
	source.ExecutionContext.ExecutionMode = domain.ExecutionModeCloud
	if err := env.store.PutRun(source); err != nil {
		t.Fatal(err)
	}

	// 1. Proposal initiator (env.user) runs on cloud Docker -> preflight MUST pass
	// and invoke the improver despite source user's personal runner.
	called := make(chan struct{}, 1)
	setEvoImproveForTest(func(context.Context, domain.EvoProposal, string, string, domain.User) (string, error) {
		called <- struct{}{}
		return "", context.Canceled // stop after verifying preflight passed and improver was invoked
	})
	t.Cleanup(func() { setEvoImproveForTest(nil) })

	p := requestJSONAuthed[domain.EvoProposal](t, env.router, env.user, http.MethodPost, "/api/evolution/proposals", map[string]any{"projectId": "evo-p", "assetKind": "agent", "assetId": env.agent.ID}, http.StatusAccepted)
	_ = env.waitProposal(t, p.ID, domain.EvoProposalFailed)
	select {
	case <-called:
	default:
		t.Fatal("preflight wrongly rejected proposal due to source user's personal runner instead of initiator's cloud config")
	}

	// 2. Conversely, when the proposal initiator (env.user) selects a personal runner,
	// preflight MUST reject the command-gate workflow before calling the improver.
	initRunner := domain.Runner{
		ID:               "init-personal-runner",
		Name:             "Init Personal Runner",
		OwnerUserID:      env.user.ID,
		SharedProjectIDs: []string{"evo-p"},
		Status:           domain.RunnerStatusOnline,
		RunnerVersion:    domain.RunnerVersionEvolutionReplay,
	}
	if err := env.store.PutRunner(initRunner); err != nil {
		t.Fatal(err)
	}
	if err := env.store.SetRunnerSharedProjects(initRunner.ID, env.user.ID, []string{"evo-p"}); err != nil {
		t.Fatal(err)
	}
	if err := env.store.SetDefaultRunner(env.user.ID, initRunner.ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	p2 := requestJSONAuthed[domain.EvoProposal](t, env.router, env.user, http.MethodPost, "/api/evolution/proposals", map[string]any{"projectId": "evo-p", "assetKind": "agent", "assetId": env.agent.ID}, http.StatusAccepted)
	failed2 := env.waitProposal(t, p2.ID, domain.EvoProposalFailed)
	if !strings.Contains(failed2.Error, "非特权 Docker") {
		t.Fatalf("expected initiator runner rejection for command gate, got: %+v", failed2)
	}
	select {
	case <-called:
		t.Fatal("initiator with personal runner should have been rejected before calling improver")
	default:
	}
}

// Regression for P2: when Attempt 1 fails during offline checkout (transient
// HTTP 503) and Attempt 2 retries, checks out successfully, and then the agent
// explicitly submits fail, settlement must count it as regressed (not blocked
// by Attempt 1's historical workspace_blocked event).
func TestEvolutionTransientCheckout503ThenAgentFailSettlesAsRegressed(t *testing.T) {
	env := newEvoTestEnv(t)
	wf, _ := env.store.Workflow(env.wf.ID)
	wf.Nodes[0].MaxAttempts = 2
	if err := env.store.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	env.wf, _ = env.store.Workflow(wf.ID)

	// Prepare a bare Git repository served over dumb HTTP.
	workRepo := filepath.Join(t.TempDir(), "work-repo")
	bareRepo := filepath.Join(t.TempDir(), "bare-repo.git")
	if err := os.MkdirAll(workRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitIn := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git -C %s %v: %v\n%s", dir, args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGitIn(workRepo, "init", "-b", "main")
	runGitIn(workRepo, "config", "user.name", "Tester")
	runGitIn(workRepo, "config", "user.email", "tester@example.test")
	if err := os.WriteFile(filepath.Join(workRepo, "app.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitIn(workRepo, "add", "app.txt")
	runGitIn(workRepo, "commit", "-m", "init")
	sha := runGitIn(workRepo, "rev-parse", "HEAD")
	if out, err := exec.Command("git", "clone", "--bare", workRepo, bareRepo).CombinedOutput(); err != nil {
		t.Fatalf("clone bare: %v\n%s", err, out)
	}
	runGitIn(bareRepo, "update-server-info")

	// Return HTTP 503 on Attempt 1's 3 clone/fetch probes (cloneBranch,
	// cloneDefault, initCommitRepo), then serve the real bare repo on Attempt 2.
	var infoRefsHits atomic.Int32
	fs := http.FileServer(http.Dir(bareRepo))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/info/refs") {
			if infoRefsHits.Add(1) <= 3 {
				http.Error(w, "temporary git 503", http.StatusServiceUnavailable)
				return
			}
		}
		fs.ServeHTTP(w, r)
	}))
	defer srv.Close()

	// Seed a failed diagnosis sample using the local git repo (always clones cleanly)
	// and a succeeded regression sample using srv.URL (deterministically gets 503 on
	// Attempt 1 and 200 on Attempt 2).
	diag := env.seedRun(t, "diag-transient", "failed", "failed", "failed")
	diag.Repository = domain.RepositoryContext{
		RepositoryID: "local-repo",
		Name:         "app",
		LocalPath:    workRepo,
		BaseBranch:   "main",
		BaseCommit:   sha,
		WorkBranch:   "feature/diag",
	}
	if err := env.store.PutRun(diag); err != nil {
		t.Fatal(err)
	}
	reg := env.seedRun(t, "reg-transient", "succeeded", "succeeded", "")
	reg.Repository = domain.RepositoryContext{
		RepositoryID: "http-repo",
		Name:         "app",
		Provider:     domain.RepositoryProviderHTTP,
		CloneURL:     srv.URL,
		BaseBranch:   "main",
		BaseCommit:   sha,
		WorkBranch:   "feature/transient",
	}
	if err := env.store.PutRun(reg); err != nil {
		t.Fatal(err)
	}

	// Candidate forces the mock agent to explicitly submit fail once checkout succeeds.
	// Return a distinct candidate on reflection rounds and reset infoRefsHits so every
	// round exercises Attempt 1 HTTP 503 -> Attempt 2 clean checkout + agent fail.
	var draftCalls atomic.Int32
	setEvoImproveForTest(func(context.Context, domain.EvoProposal, string, string, domain.User) (string, error) {
		n := draftCalls.Add(1)
		infoRefsHits.Store(0)
		return `{"title":"触发候选失败","rationale":"测试重试成功后候选退化","content":"原始正文：请完成开发任务并自测。\n[[mock:gate=fail]]\n请先检查代码再提交结果（第 ` + string(rune('0'+n)) + ` 轮）。"}`, nil
	})
	t.Cleanup(func() { setEvoImproveForTest(nil) })

	p := requestJSONAuthed[domain.EvoProposal](t, env.router, env.user, http.MethodPost, "/api/evolution/proposals", map[string]any{"projectId": "evo-p", "assetKind": "agent", "assetId": env.agent.ID}, http.StatusAccepted)
	done := env.waitProposal(t, p.ID, domain.EvoProposalPending, domain.EvoProposalFailed)
	replays := env.store.EvoReplays(done.ID)
	foundReg := false
	for _, r := range replays {
		if r.SourceRunID != reg.ID {
			continue
		}
		foundReg = true
		if r.Outcome != domain.EvoOutcomeRegressed {
			t.Fatalf("after transient 503 retry succeeded and agent failed, outcome = %q, want %q (error=%q)", r.Outcome, domain.EvoOutcomeRegressed, r.Error)
		}
		run, ok := env.store.RunState(r.RunID)
		if !ok {
			t.Fatalf("missing replay run %s", r.RunID)
		}
		nr := run.Nodes["code"]
		if nr == nil || nr.Attempt != 2 || nr.Status != "failed" || nr.ReplayWorkspaceBlocked != "" {
			t.Fatalf("unexpected final node state after retry: %+v", nr)
		}
		sawBlockedEvent := false
		for _, ev := range run.Events {
			if ev.Type == domain.EvoReplayEventWorkspaceBlocked {
				sawBlockedEvent = true
				break
			}
		}
		if !sawBlockedEvent {
			t.Fatalf("expected Attempt 1 transient 503 to record %s event before Attempt 2 succeeded checkout", domain.EvoReplayEventWorkspaceBlocked)
		}
	}
	if !foundReg {
		t.Fatalf("missing replay record for %s: %+v", reg.ID, replays)
	}
	if done.Summary.Regressed < 1 || done.Summary.Blocked != 0 {
		t.Fatalf("expected Regressed>=1 and Blocked=0, got summary=%+v", done.Summary)
	}
}
