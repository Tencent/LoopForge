package engine

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestEvolutionReplayRejectsExternalWorkflows(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := New(st, runtime.NewManager(t.TempDir()))
	agent := domain.AgentDefinition{ID: "replay-safe", Name: "Replay", ProjectID: "welcome", ExecutorID: "mock"}
	wf := domain.WorkflowDefinition{ID: "replay-safety", Name: "Replay", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "work", Type: "agent", AgentID: agent.ID}}}
	for _, tc := range []struct {
		name   string
		change func(*domain.WorkflowDefinition, *domain.AgentDefinition, *domain.Run)
		want   string
	}{
		{"repository on remote runner", func(_ *domain.WorkflowDefinition, _ *domain.AgentDefinition, r *domain.Run) {
			r.Repository.RepositoryID = "bound-repo"
			r.ExecutionContext.ExecutionMode = domain.ExecutionModeRunner
		}, "远程执行机器"},
		{"current script", func(w *domain.WorkflowDefinition, _ *domain.AgentDefinition, _ *domain.Run) {
			w.Nodes[0].Type = "script"
			w.Nodes[0].Script = "exit 0"
		}, "script"},
		{"nested LOOP", func(w *domain.WorkflowDefinition, _ *domain.AgentDefinition, _ *domain.Run) { w.Nodes[0].Type = "sop" }, "sop 类型（脚本、命令和子 LOOP 不在首版范围内）"},
		{"external credential", func(w *domain.WorkflowDefinition, _ *domain.AgentDefinition, _ *domain.Run) {
			w.Nodes[0].CredentialEnv = map[string]string{"TOKEN": "deployment"}
		}, "外部凭据"},
		{"hook", func(_ *domain.WorkflowDefinition, a *domain.AgentDefinition, _ *domain.Run) {
			a.Hooks = []domain.AgentHook{{ID: "hook", Name: "Hook", Event: "Stop", Language: "shell", Script: "exit 0"}}
		}, "生命周期脚本"},
		{"MR verification", func(_ *domain.WorkflowDefinition, a *domain.AgentDefinition, _ *domain.Run) {
			a.Verification = []domain.VerificationGate{{ID: "mr", Mode: "mr"}}
		}, "MR 验证"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, a := wf, agent
			w.ID = wf.ID + "-" + strings.ReplaceAll(tc.name, " ", "-")
			w.Nodes = append([]domain.WorkflowNode(nil), wf.Nodes...)
			source := domain.Run{WorkflowID: w.ID, WorkflowSnapshot: wf}
			tc.change(&w, &a, &source)
			if err := st.PutAgent(a); err != nil {
				t.Fatal(err)
			}
			if err := st.PutWorkflow(w); err != nil {
				t.Fatal(err)
			}
			if err := e.ValidateEvolutionReplay(source); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
			if _, _, err := e.StartEvolutionReplay(source, nil, domain.TelemetryContext{}, nil); err == nil {
				t.Fatal("unsupported source created a replay run")
			}
		})
	}
	if err := st.PutAgent(agent); err != nil {
		t.Fatal(err)
	}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	runnerCtx := domain.TelemetryContext{ProjectID: "welcome", Purpose: domain.RunPurposeEvolutionReplay, ExecutionMode: domain.ExecutionModeRunner, ExecutionPinned: true}
	if _, err := e.StartWithExecutionContext(wf.ID, "direct", domain.RepositoryContext{RepositoryID: "repo"}, runnerCtx); err == nil {
		t.Fatal("direct remote-runner replay start bypassed the repository restriction")
	}
	if err := e.ValidateEvolutionReplay(domain.Run{WorkflowID: wf.ID}); err != nil {
		t.Fatal(err)
	}
	if err := e.ValidateEvolutionReplay(domain.Run{WorkflowID: wf.ID, Repository: domain.RepositoryContext{RepositoryID: "bound-repo"}}); err != nil {
		t.Fatalf("cloud bound-repository workflow should be allowed for offline replay, got: %v", err)
	}
	// Command verification gates are ONLY allowed in replay when the workflow runs
	// in a cloud non-privileged Docker sandbox (where gate commands execute inside
	// an ephemeral `--network none` container while Agent keeps model API access).
	cmdAgent := agent
	cmdAgent.ID = "replay-safe-cmd"
	cmdAgent.Verification = []domain.VerificationGate{{ID: "command", Mode: "command", Commands: []string{"exit 0"}, ExecutionScope: "run"}}
	if err := st.PutAgent(cmdAgent); err != nil {
		t.Fatal(err)
	}
	// 1. Native sandbox must reject command gate in replay.
	cmdNativeWF := wf
	cmdNativeWF.ID = "replay-cmd-native"
	cmdNativeWF.Nodes = []domain.WorkflowNode{{ID: "work", Type: "agent", AgentID: cmdAgent.ID}}
	if err := st.PutWorkflow(cmdNativeWF); err != nil {
		t.Fatal(err)
	}
	if err := e.ValidateEvolutionReplay(domain.Run{WorkflowID: cmdNativeWF.ID}); err == nil || !strings.Contains(err.Error(), "非特权 Docker") {
		t.Fatalf("expected command gate on native sandbox to be rejected, got: %v", err)
	}
	// 2. Privileged Docker sandbox must reject command gate in replay.
	dockerFile := &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}
	privDocker := domain.SandboxProfile{ID: "docker-priv", Name: "Priv Docker", Driver: domain.SandboxDriverDocker, Privileged: true, NetworkDisabled: true, Dockerfile: dockerFile}
	if err := st.PutSandbox(privDocker); err != nil {
		t.Fatal(err)
	}
	cmdPrivWF := cmdNativeWF
	cmdPrivWF.ID = "replay-cmd-docker-priv"
	cmdPrivWF.SandboxProfileID = privDocker.ID
	if err := st.PutWorkflow(cmdPrivWF); err != nil {
		t.Fatal(err)
	}
	if err := e.ValidateEvolutionReplay(domain.Run{WorkflowID: cmdPrivWF.ID}); err == nil || !strings.Contains(err.Error(), "非特权 Docker") {
		t.Fatalf("expected command gate on privileged docker sandbox to be rejected, got: %v", err)
	}
	// 3. Non-privileged Docker sandbox (e.g. generic-docker) allows command gate in cloud replay
	// because gateExec runs the gate command in an ephemeral `--network none` container.
	stdDocker := domain.SandboxProfile{ID: "docker-std", Name: "Std Docker", Driver: domain.SandboxDriverDocker, Dockerfile: dockerFile}
	if err := st.PutSandbox(stdDocker); err != nil {
		t.Fatal(err)
	}
	cmdStdDockerWF := cmdNativeWF
	cmdStdDockerWF.ID = "replay-cmd-docker-std"
	cmdStdDockerWF.SandboxProfileID = stdDocker.ID
	if err := st.PutWorkflow(cmdStdDockerWF); err != nil {
		t.Fatal(err)
	}
	if err := e.ValidateEvolutionReplay(domain.Run{WorkflowID: cmdStdDockerWF.ID}); err != nil {
		t.Fatalf("expected command gate on non-privileged docker sandbox to be allowed, got: %v", err)
	}
	// 4. Remote runner execution mode must reject command gate in replay even with a Docker profile.
	if err := e.ValidateEvolutionReplay(domain.Run{
		WorkflowID:       cmdStdDockerWF.ID,
		ExecutionContext: domain.TelemetryContext{ExecutionMode: domain.ExecutionModeRunner},
	}); err == nil || !strings.Contains(err.Error(), "非特权 Docker") {
		t.Fatalf("expected remote runner command gate in replay to be rejected, got: %v", err)
	}
}

func TestEvolutionReplayKeepsOnlyModelCredentials(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutUser(domain.User{ID: 22, LoginName: "replay-owner", CodeBuddyAPIKey: "model-test", CodexAPIKey: "codex-test"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveGitHTTPCredential(22, "", domain.GitHTTPCredentialSecret{GitHTTPCredential: domain.GitHTTPCredential{Host: "github.com", Platform: domain.GitPlatformGitHub}, Token: "git-test"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutMCPServer(domain.MCPServerDefinition{ID: "writer", Name: "Writer", Scope: "project", ProjectID: "welcome", Transport: "http", URL: "https://mcp.example.test", Headers: map[string]string{"Authorization": "test"}}); err != nil {
		t.Fatal(err)
	}
	e := New(st, runtime.NewManager(t.TempDir()))
	business := domain.Run{ExecutionContext: domain.TelemetryContext{ProjectID: "welcome", ResponsibleUserID: 22}}
	live := e.resolveRunCredentials(business)
	if len(live.GitHTTPCredentials) != 1 || len(live.MCPServers) != 1 {
		t.Fatal("business credentials changed")
	}
	replay := business
	replay.ExecutionContext.Purpose = domain.RunPurposeEvolutionReplay
	got := e.resolveRunCredentials(replay)
	if got.CodeBuddy.APIKey != "model-test" || got.Codex.APIKey != "codex-test" {
		t.Fatal("model credentials were removed")
	}
	if len(got.GitHTTPCredentials)+len(got.GitSSHKeys)+len(got.Extra)+len(got.MCPServers) != 0 || got.GitUserName != "" {
		t.Fatal("replay received external credentials")
	}
	if len(e.resolveRunScriptMCPAssets(replay).MCPServers) != 0 {
		t.Fatal("script MCP lookup bypassed replay filtering")
	}
	agent := applyReplayAgent(nil, domain.AgentDefinition{PlatformMCP: true, KnowledgeBase: true, MCPServers: []string{"writer"}}, replay)
	if agent.PlatformMCP || agent.KnowledgeBase || len(agent.MCPServers) != 0 {
		t.Fatal("replay role can still resolve MCPs")
	}
	assets := domain.AgentAssetBundle{MCPServers: live.MCPServers, MCPFiles: map[string]map[string][]byte{"writer": {"config": []byte("secret")}}}
	applyReplayAssets(nil, &assets, replay)
	if len(assets.MCPServers)+len(assets.MCPFiles) != 0 {
		t.Fatal("inline MCP configuration survived")
	}
	inv := &domain.RunnerInvocation{}
	bindRunnerRepositories(inv, replay, "owner", "owner@example.test")
	if inv.GitHTTPUserID != 0 || inv.GitSSHUserID != 0 || inv.Repository != nil || len(inv.Repositories) != 0 {
		t.Fatal("runner claim would rehydrate external credentials")
	}
}

func TestEvolutionCanaryRestrictsProjectAndPrivateAsset(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	a := domain.AgentDefinition{ID: "private-trial", Name: "Private", ProjectID: "welcome", Prompt: "live"}
	if err := st.PutAgent(a); err != nil {
		t.Fatal(err)
	}
	p := domain.EvoProposal{ID: "private-trial", ProjectID: "welcome", AssetKind: "agent", AssetID: a.ID, Status: domain.EvoProposalCanary, BaseContent: a.Prompt, CandidateContent: "candidate", Canary: &domain.EvoCanary{Percent: 90, Status: domain.EvoCanaryRunning, StartedAt: time.Now().UTC()}}
	if err := st.PutEvoProposal(p); err != nil {
		t.Fatal(err)
	}
	e := New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	wf := domain.WorkflowDefinition{ProjectID: "welcome", Nodes: []domain.WorkflowNode{{AgentID: a.ID}}}
	runID := "trial"
	for evolution.CanaryBucket(runID, p.ID) >= 90 {
		runID += "x"
	}
	if ids, _ := e.assignEvolutionCanaries(runID, wf, domain.TelemetryContext{ProjectID: "welcome"}); len(ids) != 1 {
		t.Fatal("own project did not receive the trial")
	}
	if ids, _ := e.assignEvolutionCanaries(runID, wf, domain.TelemetryContext{ProjectID: "other"}); len(ids) != 0 {
		t.Fatal("trial leaked into another project")
	}
	a.Shared = true
	if err := st.PutAgent(a); err != nil {
		t.Fatal(err)
	}
	if ids, _ := e.assignEvolutionCanaries(runID, wf, domain.TelemetryContext{ProjectID: "welcome"}); len(ids) != 0 {
		t.Fatal("a newly shared asset kept assigning trial traffic")
	}
}

func TestEvolutionReplayRunnerDispatchHasNoExternalBindings(t *testing.T) {
	e, _ := cvEEngine(t)
	runner := cvERunner(t, e, "restricted-runner", domain.RunnerStatusOnline, "codex")
	run := cvERunnerRun("restricted-dispatch", runner.ID)
	run.ExecutionContext.ProjectID, run.ExecutionContext.Purpose = "welcome", domain.RunPurposeEvolutionReplay
	run = leaseRunnerDispatch(t, e, run)
	node := domain.WorkflowNode{ID: "work", Type: "agent"}
	sb := &runEnvironment{credentials: runtime.RunCredentials{Codex: runtime.ProviderCredential{APIKey: "model-test"}}}
	if _, err := e.dispatchRunnerTask(context.Background(), runner.ID, run, run.Generation, node, sb, "workspace", domain.ExecutorDefinition{Kind: "codex"}, domain.AgentDefinition{ID: "role"}, domain.AgentAssetBundle{}, "test", "inv", runtime.InvocationOptions{}, nil); err == nil || !strings.Contains(err.Error(), "本机登录") {
		t.Fatalf("replay used machine login: %v", err)
	}
	runner.Runtimes[0].AuthMode = domain.RuntimeAuthPersonal
	runner.RunnerVersion = "0.13.0"
	if err := e.repo.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	if _, err := e.dispatchRunnerTask(context.Background(), runner.ID, run, run.Generation, node, sb, "workspace", domain.ExecutorDefinition{Kind: "codex"}, domain.AgentDefinition{ID: "role"}, domain.AgentAssetBundle{}, "test", "inv", runtime.InvocationOptions{}, nil); err == nil || !strings.Contains(err.Error(), domain.RunnerVersionEvolutionReplay) {
		t.Fatalf("old runner must be rejected for evolution replay: %v", err)
	}
	runner.RunnerVersion = domain.RunnerVersionEvolutionReplay
	if err := e.repo.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.dispatchRunnerTask(ctx, runner.ID, run, run.Generation, node, sb, "workspace", domain.ExecutorDefinition{Kind: "codex"}, domain.AgentDefinition{ID: "role"}, domain.AgentAssetBundle{}, "test", "inv", runtime.InvocationOptions{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("dispatch: %v", err)
	}
	tasks := e.repo.RunnerTasks()
	if len(tasks) != 1 || tasks[0].Invocation == nil {
		t.Fatalf("unexpected queued tasks: %d", len(tasks))
	}
	inv := tasks[0].Invocation
	if !inv.DisableBrowser || inv.GitHTTPUserID != 0 || inv.GitSSHUserID != 0 || len(inv.MCPCallServers) != 0 || len(inv.GitHTTPCredentials) != 0 {
		t.Fatal("runner payload can acquire external bindings")
	}
}

func initTestGitRepo(t *testing.T) (repoDir, sha1, sha2 string) {
	t.Helper()
	repoDir = filepath.Join(t.TempDir(), "origin-repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitCmd := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGitCmd("init", "-b", "main")
	runGitCmd("config", "user.name", "Tester")
	runGitCmd("config", "user.email", "tester@example.test")
	if err := os.WriteFile(filepath.Join(repoDir, "app.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd("add", "app.txt")
	runGitCmd("commit", "-m", "v1")
	sha1 = runGitCmd("rev-parse", "HEAD")

	if err := os.WriteFile(filepath.Join(repoDir, "app.txt"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd("add", "app.txt")
	runGitCmd("commit", "-m", "v2")
	sha2 = runGitCmd("rev-parse", "HEAD")
	return repoDir, sha1, sha2
}

func TestEvolutionReplayBoundRepositoryOfflineSnapshot(t *testing.T) {
	srcRepo, sha1, sha2 := initTestGitRepo(t)
	// 1. Direct offline snapshot checkout pins BaseCommit and strips remotes.
	wsDir := filepath.Join(t.TempDir(), "replay-ws")
	rc := domain.RepositoryContext{
		RepositoryID: "repo-app",
		Name:         "app",
		LocalPath:    srcRepo,
		BaseBranch:   "main",
		BaseCommit:   sha1,
		WorkBranch:   "evo/evr-snap",
	}
	if err := prepareReplayRepository(context.Background(), wsDir, rc); err != nil {
		t.Fatalf("prepareReplayRepository: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(wsDir, "app.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(body)) != "v1" {
		t.Fatalf("replay checked out %q, want pinned v1 commit (not newer %s)", strings.TrimSpace(string(body)), sha2)
	}
	if head, ok := gitRevParse(context.Background(), wsDir, "HEAD"); !ok || head != sha1 {
		t.Fatalf("replay HEAD = %q, want %q", head, sha1)
	}
	if baseline := readRepositoryBaselineCommit(wsDir); baseline != sha1 {
		t.Fatalf("replay baseline = %q, want %q", baseline, sha1)
	}
	if branch, err := gitC(context.Background(), wsDir, "branch", "--show-current"); err != nil || strings.TrimSpace(branch) != "evo/evr-snap" {
		t.Fatalf("replay branch = %q (%v), want evo/evr-snap", strings.TrimSpace(branch), err)
	}
	if remotes, err := gitC(context.Background(), wsDir, "remote"); err != nil || strings.TrimSpace(remotes) != "" {
		t.Fatalf("replay remotes must be empty, got %q (%v)", strings.TrimSpace(remotes), err)
	}
	if _, err := gitC(context.Background(), wsDir, "push", "origin", "HEAD"); err == nil {
		t.Fatal("git push from offline replay workspace must fail")
	}
	// Idempotent resume when .git already exists must succeed without any remote.
	if err := prepareReplayRepository(context.Background(), wsDir, rc); err != nil {
		t.Fatalf("resume prepareReplayRepository: %v", err)
	}

	// 2. End-to-end StartEvolutionReplay with a bound repository runs in cloud mode,
	// isolates branch/integration settings, injects offline prompt hints, and never touches srcRepo.
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	agent := domain.AgentDefinition{
		ID:         "repo-replay-agent",
		Name:       "Repo Replay",
		ProjectID:  "welcome",
		ExecutorID: "mock",
		Prompt:     "repo={{repository}}\nmr={{existingMR}}\ninput={{input}}",
	}
	if err := st.PutAgent(agent); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{
		ID:               "repo-replay-wf",
		Name:             "Repo Replay WF",
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "work", Type: "agent", AgentID: agent.ID, ExecutorID: "mock", MaxAttempts: 1}},
	}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	source := domain.Run{
		ID:               "src-repo-run",
		WorkflowID:       wf.ID,
		WorkflowSnapshot: wf,
		Status:           "failed",
		Input:            "修复登录校验",
		Repository: domain.RepositoryContext{
			RepositoryID:    "repo-app",
			Name:            "app",
			LocalPath:       srcRepo,
			BaseBranch:      "main",
			BaseCommit:      sha1,
			WorkBranch:      "feature/prod",
			IntegrateBranch: "release",
		},
		ExecutionContext: domain.TelemetryContext{ProjectID: "welcome"},
		Nodes:            map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "failed"}},
	}
	if err := st.PutRun(source); err != nil {
		t.Fatal(err)
	}
	execCtx := domain.TelemetryContext{
		ProjectID:         "welcome",
		Purpose:           domain.RunPurposeEvolutionReplay,
		EvolutionReplayID: "evr-e2e",
	}
	run, _, err := e.StartEvolutionReplay(source, evolution.ReplayRepositories(source, "evr-e2e"), execCtx, nil)
	if err != nil {
		t.Fatalf("StartEvolutionReplay bound repo: %v", err)
	}
	waitFor(t, st, run.ID, "succeeded")
	done, _ := st.RunState(run.ID)
	if done.Repository.WorkBranch != "evo/evr-e2e" || done.Repository.IntegrateBranch != "" {
		t.Fatalf("replay repository not isolated: %+v", done.Repository)
	}
	if done.ExecutionContext.ExecutionMode != domain.ExecutionModeCloud {
		t.Fatalf("replay execution mode = %q, want cloud", done.ExecutionContext.ExecutionMode)
	}
	out := done.Nodes["work"].Output
	if !strings.Contains(out, "离线进化回放副本") || !strings.Contains(out, "不要尝试 git push") {
		t.Fatalf("replay prompt missing offline git hint: %s", out)
	}
	// Verify origin repo was completely untouched (no evo branch pushed, HEAD still sha2).
	if branches, err := gitC(context.Background(), srcRepo, "branch", "--list", "evo/*"); err != nil || strings.TrimSpace(branches) != "" {
		t.Fatalf("origin repo must not receive replay branches: %q (%v)", branches, err)
	}
	if head, ok := gitRevParse(context.Background(), srcRepo, "main"); !ok || head != sha2 {
		t.Fatalf("origin main moved: got %q, want %q", head, sha2)
	}
}

func TestNormalRunRecordsRepositoryBaseCommit(t *testing.T) {
	srcRepo, _, sha2 := initTestGitRepo(t)
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	agent := domain.AgentDefinition{ID: "base-commit-agent", Name: "BaseCommit", ProjectID: "welcome", ExecutorID: "mock", Prompt: "{{input}}"}
	if err := st.PutAgent(agent); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{
		ID:               "base-commit-wf",
		Name:             "BaseCommit WF",
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "work", Type: "agent", AgentID: agent.ID, ExecutorID: "mock", MaxAttempts: 1}},
	}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	run, err := e.StartWithExecutionContext(wf.ID, "check baseline", domain.RepositoryContext{
		RepositoryID: "repo-app",
		Name:         "app",
		LocalPath:    srcRepo,
		BaseBranch:   "main",
		WorkBranch:   "feature/baseline-test",
	}, domain.TelemetryContext{ProjectID: "welcome", ExecutionMode: domain.ExecutionModeCloud, ExecutionPinned: true})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, st, run.ID, "succeeded")
	done, _ := st.RunState(run.ID)
	if done.Repository.BaseCommit != sha2 {
		t.Fatalf("recorded BaseCommit = %q, want %q", done.Repository.BaseCommit, sha2)
	}
	if len(done.Repositories) != 1 || done.Repositories[0].BaseCommit != sha2 {
		t.Fatalf("recorded Repositories[0].BaseCommit = %+v, want %q", done.Repositories, sha2)
	}
}

// Regression for P1: continuing an existing work branch must record its actual
// checked-out HEAD (including prior work-branch commits), not origin/BaseBranch.
func TestNormalRunContinuedWorkBranchRecordsHeadCommit(t *testing.T) {
	srcRepo, sha1, _ := initTestGitRepo(t)
	runGit := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", srcRepo}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("checkout", "-b", "feature/continue", sha1)
	if err := os.WriteFile(filepath.Join(srcRepo, "continued.txt"), []byte("from-work-branch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "continued.txt")
	runGit("commit", "-m", "feat: continue branch commit")
	shaFeature := runGit("rev-parse", "HEAD")
	runGit("checkout", "main")

	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	agent := domain.AgentDefinition{ID: "continue-head-agent", Name: "ContinueHead", ProjectID: "welcome", ExecutorID: "mock", Prompt: "{{input}}"}
	if err := st.PutAgent(agent); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{
		ID:               "continue-head-wf",
		Name:             "ContinueHead WF",
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "work", Type: "agent", AgentID: agent.ID, ExecutorID: "mock", MaxAttempts: 1}},
	}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	run, err := e.StartWithExecutionContext(wf.ID, "continue branch", domain.RepositoryContext{
		RepositoryID:              "repo-app",
		Name:                      "app",
		LocalPath:                 srcRepo,
		BaseBranch:                "main",
		WorkBranch:                "feature/continue",
		RequireExistingWorkBranch: true,
	}, domain.TelemetryContext{ProjectID: "welcome", ExecutionMode: domain.ExecutionModeCloud, ExecutionPinned: true})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, st, run.ID, "succeeded")
	done, _ := st.RunState(run.ID)
	if done.Repository.BaseCommit != shaFeature {
		t.Fatalf("continued work branch BaseCommit = %q, want feature HEAD %q (not main %q)", done.Repository.BaseCommit, shaFeature, sha1)
	}

	// Replaying with the recorded BaseCommit must reproduce continued.txt at shaFeature.
	wsDir := filepath.Join(t.TempDir(), "replay-continued")
	replayRepos := evolution.ReplayRepositories(done, "evr-continued")
	if len(replayRepos) != 1 || replayRepos[0].BaseCommit != shaFeature {
		t.Fatalf("ReplayRepositories = %+v, want BaseCommit %q", replayRepos, shaFeature)
	}
	if err := prepareReplayRepository(context.Background(), wsDir, replayRepos[0]); err != nil {
		t.Fatalf("prepareReplayRepository for continued branch: %v", err)
	}
	if head, ok := gitRevParse(context.Background(), wsDir, "HEAD"); !ok || head != shaFeature {
		t.Fatalf("replay HEAD = %q, want %q", head, shaFeature)
	}
	gotFile, err := os.ReadFile(filepath.Join(wsDir, "continued.txt"))
	if err != nil || strings.TrimSpace(string(gotFile)) != "from-work-branch" {
		t.Fatalf("replay missing continued branch file: %q (%v)", string(gotFile), err)
	}
}

// Regression for P1: when BaseCommit is recorded on the source run, an unavailable
// SHA must abort replay rather than silently falling back to the latest branch tip.
func TestEvolutionReplayFailsWhenRecordedBaseCommitUnavailable(t *testing.T) {
	srcRepo, _, _ := initTestGitRepo(t)
	wsDir := filepath.Join(t.TempDir(), "replay-missing-sha")
	err := prepareReplayRepository(context.Background(), wsDir, domain.RepositoryContext{
		RepositoryID: "repo-app",
		Name:         "app",
		LocalPath:    srcRepo,
		BaseBranch:   "main",
		BaseCommit:   "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
		WorkBranch:   "evo/evr-missing",
	})
	if err == nil || !strings.Contains(err.Error(), "deadbeef") {
		t.Fatalf("expected unavailable BaseCommit error, got: %v", err)
	}
}

// Regression for P2: a frozen BaseCommit must survive BaseBranch rename (e.g. main -> trunk).
func TestEvolutionReplayPinnedBaseCommitSurvivesBranchRename(t *testing.T) {
	srcRepo, sha1, _ := initTestGitRepo(t)
	if out, err := exec.Command("git", "-C", srcRepo, "branch", "-m", "main", "trunk").CombinedOutput(); err != nil {
		t.Fatalf("rename branch: %v\n%s", err, out)
	}
	wsDir := filepath.Join(t.TempDir(), "replay-renamed-branch")
	if err := prepareReplayRepository(context.Background(), wsDir, domain.RepositoryContext{
		RepositoryID: "repo-app",
		Name:         "app",
		LocalPath:    srcRepo,
		BaseBranch:   "main",
		BaseCommit:   sha1,
		WorkBranch:   "evo/evr-renamed",
	}); err != nil {
		t.Fatalf("prepareReplayRepository across renamed branch: %v", err)
	}
	if head, ok := gitRevParse(context.Background(), wsDir, "HEAD"); !ok || head != sha1 {
		t.Fatalf("replay HEAD = %q, want %q", head, sha1)
	}
	body, err := os.ReadFile(filepath.Join(wsDir, "app.txt"))
	if err != nil || strings.TrimSpace(string(body)) != "v1" {
		t.Fatalf("replay checked out %q (%v), want v1", strings.TrimSpace(string(body)), err)
	}
	if remotes, err := gitC(context.Background(), wsDir, "remote"); err != nil || strings.TrimSpace(remotes) != "" {
		t.Fatalf("replay remotes must be empty, got %q (%v)", remotes, err)
	}
}

// Regression for P2: an interrupted clone (having .git without the completion marker)
// must be rebuilt cleanly, while a completed snapshot preserves local replay commits on resume.
func TestEvolutionReplayRebuildsInterruptedCloneAndPreservesCompletedWork(t *testing.T) {
	srcRepo, sha1, sha2 := initTestGitRepo(t)
	wsDir := filepath.Join(t.TempDir(), "replay-interrupted")
	// Simulate crash right after `git clone` landed at sha2 (no ready marker, no baseline).
	if out, err := exec.Command("git", "clone", "--no-hardlinks", srcRepo, wsDir).CombinedOutput(); err != nil {
		t.Fatalf("simulate partial clone: %v\n%s", err, out)
	}
	if head, ok := gitRevParse(context.Background(), wsDir, "HEAD"); !ok || head != sha2 {
		t.Fatalf("simulated interrupted clone HEAD = %q, want %q", head, sha2)
	}
	rc := domain.RepositoryContext{
		RepositoryID: "repo-app",
		Name:         "app",
		LocalPath:    srcRepo,
		BaseBranch:   "main",
		BaseCommit:   sha1,
		WorkBranch:   "evo/evr-rebuild",
	}
	if err := prepareReplayRepository(context.Background(), wsDir, rc); err != nil {
		t.Fatalf("prepareReplayRepository after interrupted clone: %v", err)
	}
	if head, ok := gitRevParse(context.Background(), wsDir, "HEAD"); !ok || head != sha1 {
		t.Fatalf("rebuilt HEAD = %q, want pinned %q", head, sha1)
	}
	if baseline := readRepositoryBaselineCommit(wsDir); baseline != sha1 {
		t.Fatalf("rebuilt baseline = %q, want %q", baseline, sha1)
	}
	if !isReplaySnapshotReady(wsDir) {
		t.Fatal("expected completion marker after rebuild")
	}

	// Now create a local commit during replay execution and verify resume preserves it.
	if err := os.WriteFile(filepath.Join(wsDir, "replay_edit.txt"), []byte("candidate fix\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitC(context.Background(), wsDir, "add", "replay_edit.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitC(context.Background(), wsDir, "commit", "-m", "replay local edit"); err != nil {
		t.Fatal(err)
	}
	localCommit := readRepositoryHeadCommit(wsDir)
	if err := prepareReplayRepository(context.Background(), wsDir, rc); err != nil {
		t.Fatalf("resume completed replay snapshot: %v", err)
	}
	if got := readRepositoryHeadCommit(wsDir); got != localCommit {
		t.Fatalf("resume lost local replay commit: got %q, want %q", got, localCommit)
	}
}

// Regression for P2: plain non-Git local directories cannot reproduce historical
// contents once mutated on disk and must be rejected fail-closed.
func TestEvolutionReplayRejectsPlainLocalDirectory(t *testing.T) {
	plainDir := filepath.Join(t.TempDir(), "plain-src")
	if err := os.MkdirAll(plainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plainDir, "doc.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	agent := domain.AgentDefinition{ID: "plain-dir-agent", Name: "Plain", ProjectID: "welcome", ExecutorID: "mock"}
	wf := domain.WorkflowDefinition{ID: "plain-dir-wf", Name: "Plain", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "work", Type: "agent", AgentID: agent.ID}}}
	if err := st.PutAgent(agent); err != nil {
		t.Fatal(err)
	}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(st, runtime.NewManager(t.TempDir()))
	rc := domain.RepositoryContext{RepositoryID: "plain-repo", Name: "plain", LocalPath: plainDir, BaseBranch: "main"}
	if err := e.ValidateEvolutionReplay(domain.Run{WorkflowID: wf.ID, Repository: rc}); err == nil || !strings.Contains(err.Error(), "非 Git") {
		t.Fatalf("ValidateEvolutionReplay should reject plain non-Git directory, got: %v", err)
	}
	if err := prepareReplayRepository(context.Background(), filepath.Join(t.TempDir(), "ws"), rc); err == nil || !strings.Contains(err.Error(), "not a Git repository") {
		t.Fatalf("prepareReplayRepository should reject plain non-Git directory, got: %v", err)
	}
}

// Regression for P2: preflight ValidateEvolutionReplay must evaluate the project's
// current execution target (e.g. mandatory cloud runner pool), not just the source run's historic mode.
func TestEvolutionReplayPreflightChecksMandatoryCloudPool(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	agent := domain.AgentDefinition{ID: "pool-check-agent", Name: "PoolCheck", ProjectID: "welcome", ExecutorID: "mock"}
	wf := domain.WorkflowDefinition{ID: "pool-check-wf", Name: "PoolCheck", ProjectID: "welcome", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "work", Type: "agent", AgentID: agent.ID}}}
	if err := st.PutAgent(agent); err != nil {
		t.Fatal(err)
	}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(st, runtime.NewManager(t.TempDir()))
	source := domain.Run{
		WorkflowID:       wf.ID,
		Repository:       domain.RepositoryContext{RepositoryID: "bound-repo", Name: "app"},
		ExecutionContext: domain.TelemetryContext{ProjectID: "welcome", ExecutionMode: domain.ExecutionModeCloud},
	}
	if err := e.ValidateEvolutionReplay(source); err != nil {
		t.Fatalf("without mandatory pool, cloud repo sample should be allowed: %v", err)
	}
	e.ConfigureCloudRunnerPool(CloudRunnerPool{Label: "pool", Projects: []string{"welcome"}, Required: true})
	if err := e.ValidateEvolutionReplay(source); err == nil || !strings.Contains(err.Error(), "远程执行机器") {
		t.Fatalf("with mandatory runner pool enabled, preflight must reject bound-repo sample, got: %v", err)
	}
}

// Regression for P2: nodeFailedAt must commit ReplayWorkspaceBlocked and the
// terminal failed node state atomically in the same transaction, honoring
// attempt/generation checks and clearing ReplayWorkspaceBlocked on agent failures.
func TestNodeFailedAtPersistsReplayWorkspaceBlockedAtomically(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := New(st, runtime.NewManager(t.TempDir()))
	node := domain.WorkflowNode{ID: "work", Name: "Work", Type: "agent", MaxAttempts: 1}
	run := domain.Run{
		ID:         "replay-atomic-blocked",
		WorkflowID: "wf-atomic",
		Status:     "running",
		Generation: 1,
		ExecutionContext: domain.TelemetryContext{
			ProjectID: "welcome",
			Purpose:   domain.RunPurposeEvolutionReplay,
		},
		Nodes: map[string]*domain.NodeRun{
			"work": {NodeID: "work", Status: "running", Attempt: 1},
		},
	}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	// Stale attempt must not mutate ReplayWorkspaceBlocked or status.
	e.nodeFailedAt(run.ID, node, 99, 1, replayWorkspaceBlockedError{err: errors.New("stale attempt")}, false)
	mid, _ := st.RunState(run.ID)
	if mid.Nodes["work"].Status != "running" || mid.Nodes["work"].ReplayWorkspaceBlocked != "" {
		t.Fatalf("stale attempt mutated node: %+v", mid.Nodes["work"])
	}
	// Matching attempt persists ReplayWorkspaceBlocked, blocked event, and failed status atomically.
	e.nodeFailedAt(run.ID, node, 1, 1, replayWorkspaceBlockedError{err: errors.New("base commit unavailable")}, false)
	got, _ := st.RunState(run.ID)
	nr := got.Nodes["work"]
	if nr.Status != "failed" || nr.ReplayWorkspaceBlocked != "base commit unavailable" || nr.Error != "base commit unavailable" {
		t.Fatalf("expected atomic blocked failure state, got: %+v", nr)
	}
	sawBlockedEvent := false
	for _, ev := range got.Events {
		if ev.Type == domain.EvoReplayEventWorkspaceBlocked && ev.Message == "base commit unavailable" {
			sawBlockedEvent = true
		}
	}
	if !sawBlockedEvent {
		t.Fatalf("expected %s event persisted atomically, events=%+v", domain.EvoReplayEventWorkspaceBlocked, got.Events)
	}
	// A non-workspace failure on a subsequent attempt must clear ReplayWorkspaceBlocked.
	got.Nodes["work"].Status = "running"
	got.Nodes["work"].Attempt = 2
	if err := st.PutRun(got); err != nil {
		t.Fatal(err)
	}
	e.nodeFailedAt(run.ID, node, 2, 1, errors.New("agent submitted fail"), false)
	final, _ := st.RunState(run.ID)
	if final.Nodes["work"].Status != "failed" || final.Nodes["work"].ReplayWorkspaceBlocked != "" {
		t.Fatalf("non-workspace failure must clear ReplayWorkspaceBlocked, got: %+v", final.Nodes["work"])
	}
}
