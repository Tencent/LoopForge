package repo

import (
	"encoding/json"
	"testing"
	"time"

	"agentflow/internal/domain"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

func newTestRunner(t *testing.T) *Store {
	t.Helper()
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestRunnerProjectModeOverridesPersonalDefault(t *testing.T) {
	s := newTestRunner(t)
	const owner = 1
	const project = "mode-project"
	if err := s.PutProject(domain.Project{ID: project, Name: project, OwnerID: owner,
		Members: []domain.ProjectMember{{UserID: 2, Role: domain.ProjectRoleViewer}}}); err != nil {
		t.Fatal(err)
	}
	runner := domain.Runner{ID: "preferred", OwnerUserID: owner, RunnerVersion: domain.RunnerVersionConversationCLI, Status: domain.RunnerStatusOnline}
	if err := s.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRunnerSharedProjects(runner.ID, owner, []string{project}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultRunner(owner, runner.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.SetProjectRunnerPreference(2, project, "", domain.RunnerSelectionModeAuto); err != ErrRunnerProjectDenied {
		t.Fatalf("viewer wrote mode: %v", err)
	}
	for _, mode := range []string{domain.RunnerSelectionModeAuto, domain.RunnerSelectionModePlatform} {
		if err := s.SetProjectRunnerPreference(owner, project, "", mode); err != nil {
			t.Fatal(err)
		}
		for _, defaults := range []RunnerDefaults{s.ResolveRunnerDefaults(owner, project), s.ResolveConversationRunnerDefaults(owner, project)} {
			if defaults.ProjectRunnerMode != mode || defaults.Runner.ID != "" || defaults.ProjectRunnerID != "" || defaults.PersonalRunnerID != runner.ID {
				t.Fatalf("%s did not override the personal default: %+v", mode, defaults)
			}
		}
		if err := s.SetProjectDefaultRunner(owner, project, runner.ID); err != nil {
			t.Fatal(err)
		}
		if got := s.ResolveRunnerDefaults(owner, project); got.ProjectRunnerMode != "" || got.ProjectRunnerID != runner.ID {
			t.Fatalf("single-machine selection did not reset mode: %+v", got)
		}
	}
	if err := s.SetProjectDefaultRunner(owner, project, ""); err != nil {
		t.Fatal(err)
	}
	if got := s.ResolveRunnerDefaults(owner, project); got.ProjectRunnerMode != "" || got.ProjectRunnerID != "" || got.Runner.ID != runner.ID {
		t.Fatalf("clearing should restore the personal fallback: %+v", got)
	}
}

func putQueuedTask(t *testing.T, s *Store, id, provider, runnerID string, createdAgo time.Duration) domain.RunnerTask {
	t.Helper()
	task := domain.RunnerTask{
		ID:          id,
		RunnerID:    runnerID,
		Provider:    provider,
		Prompt:      "do something",
		Status:      domain.RunnerTaskQueued,
		MaxAttempts: 1,
	}
	if err := s.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	return task
}

func TestRunnerTaskClaimIsExclusive(t *testing.T) {
	s := newTestRunner(t)
	putQueuedTask(t, s, "rt-1", "codex", "", 0)

	now := time.Now().UTC()
	first, claimed, err := s.ClaimRunnerTask("runner-a", []string{"codex"}, now, 2*time.Minute)
	if err != nil || !claimed {
		t.Fatalf("first claim failed: claimed=%v err=%v", claimed, err)
	}
	if first.ID != "rt-1" || first.Status != domain.RunnerTaskLeased || first.LeaseOwner != "runner-a" {
		t.Fatalf("unexpected claimed task: %+v", first)
	}
	if first.Attempt != 1 {
		t.Fatalf("attempt = %d, want 1", first.Attempt)
	}

	_, claimed, err = s.ClaimRunnerTask("runner-b", []string{"codex"}, now, 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if claimed {
		t.Fatal("a queued task was leased twice")
	}
}

func TestRunnerTaskClaimRetriesOnlyDeadlocks(t *testing.T) {
	for _, code := range []uint16{1213, 1205} {
		fault := &mysqldriver.MySQLError{Number: code, Message: "injected claim failure"}
		t.Run(fault.Error(), func(t *testing.T) {
			s := newTestRunner(t)
			putQueuedTask(t, s, "retry", "codex", "", 0)
			updates := 0
			// Fail after the write so a retry must start a fresh transaction.
			if err := s.DB.Callback().Update().After("gorm:update").Register("test:claim_failure", func(tx *gorm.DB) {
				if tx.Statement.Table != "runner_tasks" {
					return
				}
				updates++
				if updates == 1 {
					tx.AddError(fault)
				}
			}); err != nil {
				t.Fatal(err)
			}
			task, ok, err := s.ClaimRunnerTask("runner", []string{"codex"}, time.Now().UTC(), time.Minute)
			if code == 1213 {
				if err != nil || !ok || updates != 2 || task.Attempt != 1 || task.LeaseOwner != "runner" {
					t.Fatalf("claim after deadlock: ok=%v err=%v updates=%d attempt=%d owner=%q", ok, err, updates, task.Attempt, task.LeaseOwner)
				}
			} else if err != fault || ok || updates != 1 {
				t.Fatalf("lock timeout: ok=%v err=%v updates=%d", ok, err, updates)
			}
		})
	}
}

func TestRunnerHeartbeatPreservesRuntimeAuthMode(t *testing.T) {
	s := newTestRunner(t)
	now := time.Now().UTC()
	if err := s.PutRunner(domain.Runner{ID: "runner-auth", Status: domain.RunnerStatusOnline, RunnerVersion: "0.1.0", Runtimes: []domain.RunnerRuntime{{Provider: "codex", Status: domain.RuntimeStatusOnline}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRunnerRuntimeAuthMode("runner-auth", "codex", domain.RuntimeAuthPersonal, now); err != nil {
		t.Fatal(err)
	}
	if err := s.RunnerHeartbeat("runner-auth", domain.RunnerHeartbeat{Runtimes: []domain.RunnerRuntime{{Provider: "codex", Status: domain.RuntimeStatusOnline}}}, now.Add(time.Second), now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	runner, _ := s.Runner("runner-auth")
	if got := runner.RuntimeAuthMode("codex"); got != domain.RuntimeAuthPersonal {
		t.Fatalf("auth mode after heartbeat = %q, want personal", got)
	}
	if runner.RunnerVersion != "0.1.0" {
		t.Fatalf("legacy heartbeat erased runner version: %q", runner.RunnerVersion)
	}
	if runner.SessionExpiresAt == nil || !runner.SessionExpiresAt.After(now.Add(29*24*time.Hour)) {
		t.Fatalf("runner session was not renewed: %v", runner.SessionExpiresAt)
	}
	if err := s.SetRunnerRuntimeAuthMode("runner-auth", "codebuddy", domain.RuntimeAuthLocal, now); err == nil {
		t.Fatal("CodeBuddy local auth should be rejected")
	}
}

func TestRunnerHeartbeatPreservesChosenConnection(t *testing.T) {
	s := newTestRunner(t)
	now := time.Now().UTC()
	if err := s.PutRunner(domain.Runner{ID: "runner-conn", Status: domain.RunnerStatusOnline, Runtimes: []domain.RunnerRuntime{{Provider: "opencode", Status: domain.RuntimeStatusOnline}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRunnerRuntimeConnection("runner-conn", "opencode", "oc-2", now); err != nil {
		t.Fatal(err)
	}
	if err := s.RunnerHeartbeat("runner-conn", domain.RunnerHeartbeat{Runtimes: []domain.RunnerRuntime{{Provider: "opencode", Status: domain.RuntimeStatusOnline}}}, now.Add(time.Second), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	runner, _ := s.Runner("runner-conn")
	if got := runner.RuntimeConnectionID("opencode"); got != "oc-2" {
		t.Fatalf("connection after heartbeat = %q, want oc-2", got)
	}
	if err := s.SetRunnerRuntimeConnection("runner-conn", "opencode", "", now); err != nil {
		t.Fatal(err)
	}
	runner, _ = s.Runner("runner-conn")
	if got := runner.RuntimeConnectionID("opencode"); got != "" {
		t.Fatalf("cleared connection = %q, want empty", got)
	}
}

func TestAgentCLIHeartbeatForcesPersonalAuth(t *testing.T) {
	s := newTestRunner(t)
	now := time.Now().UTC()
	if err := s.PutRunner(domain.Runner{ID: "runner-agy", Status: domain.RunnerStatusOnline, Runtimes: []domain.RunnerRuntime{{Provider: "opencode", Status: domain.RuntimeStatusOnline, AuthMode: domain.RuntimeAuthLocal}}}); err != nil {
		t.Fatal(err)
	}
	runner, _ := s.Runner("runner-agy")
	if got := runner.RuntimeAuthMode("opencode"); got != domain.RuntimeAuthPersonal {
		t.Fatalf("stored local agent CLI auth = %q", got)
	}
	if err := s.SetRunnerRuntimeAuthMode("runner-agy", "opencode", domain.RuntimeAuthLocal, now); err == nil {
		t.Fatal("local auth accepted for opencode")
	}
	if err := s.RunnerHeartbeat("runner-agy", domain.RunnerHeartbeat{Runtimes: []domain.RunnerRuntime{{Provider: "opencode", Status: domain.RuntimeStatusOnline}}, Version: "1"}, now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	runner, _ = s.Runner("runner-agy")
	if len(runner.Runtimes) != 1 || runner.Runtimes[0].AuthMode != domain.RuntimeAuthPersonal {
		t.Fatalf("heartbeat = %+v", runner.Runtimes)
	}
}

func TestAntigravityHeartbeatPreservesSelectedAuthentication(t *testing.T) {
	s := newTestRunner(t)
	now := time.Now().UTC()
	if err := s.PutRunner(domain.Runner{ID: "agy-auth", Status: domain.RunnerStatusOnline, Runtimes: []domain.RunnerRuntime{{Provider: "agy", Status: domain.RuntimeStatusOnline}}}); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{domain.RuntimeAuthLocal, domain.RuntimeAuthPersonal} {
		if err := s.SetRunnerRuntimeAuthMode("agy-auth", "agy", mode, now); err != nil {
			t.Fatal(err)
		}
		if err := s.RunnerHeartbeat("agy-auth", domain.RunnerHeartbeat{Runtimes: []domain.RunnerRuntime{{Provider: "agy", Status: domain.RuntimeStatusOnline}}, Version: "1"}, now, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		runner, _ := s.Runner("agy-auth")
		if runner.RuntimeAuthMode("agy") != mode || runner.Runtimes[0].AuthMode != mode {
			t.Fatalf("selected authentication changed: %+v", runner.Runtimes)
		}
	}
}

func TestRunnerTaskClaimRespectsProviderAndTargeting(t *testing.T) {
	s := newTestRunner(t)
	putQueuedTask(t, s, "rt-codex", "codex", "", 0)
	putQueuedTask(t, s, "rt-claude", "claude-code", "", 0)
	putQueuedTask(t, s, "rt-pinned", "codex", "runner-c", 0)

	now := time.Now().UTC()
	// runner-a supports claude only: it must not see the codex tasks.
	task, claimed, err := s.ClaimRunnerTask("runner-a", []string{"claude-code"}, now, time.Minute)
	if err != nil || !claimed {
		t.Fatalf("claude claim failed: claimed=%v err=%v", claimed, err)
	}
	if task.ID != "rt-claude" {
		t.Fatalf("claimed %s, want rt-claude", task.ID)
	}

	// runner-b may take the untargeted codex task.
	task, claimed, err = s.ClaimRunnerTask("runner-b", []string{"codex"}, now, time.Minute)
	if err != nil || !claimed {
		t.Fatalf("untargeted codex claim failed: claimed=%v err=%v", claimed, err)
	}
	if task.ID != "rt-codex" {
		t.Fatalf("claimed %s, want rt-codex", task.ID)
	}

	// runner-c is the only one allowed to take the pinned codex task; another
	// codex runner must not steal it.
	_, claimed, err = s.ClaimRunnerTask("runner-d", []string{"codex"}, now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if claimed {
		t.Fatal("runner-d stole a task pinned to runner-c")
	}
	task, claimed, err = s.ClaimRunnerTask("runner-c", []string{"codex"}, now, time.Minute)
	if err != nil || !claimed {
		t.Fatalf("targeted claim failed: claimed=%v err=%v", claimed, err)
	}
	if task.ID != "rt-pinned" {
		t.Fatalf("claimed %s, want rt-pinned", task.ID)
	}
}

func TestRunnerTaskLeaseLifecycle(t *testing.T) {
	s := newTestRunner(t)
	seed := putQueuedTask(t, s, "rt-1", "codex", "", 0)
	seed.Invocation = &domain.RunnerInvocation{
		CredentialSource: domain.RuntimeAuthPersonal,
		CodexAPIKey:      "codex-secret",
		CodexBaseURL:     "https://gateway.example/v1",
		Repository:       &domain.RunnerRepository{GitToken: "git-secret"},
	}
	if err := s.PutRunnerTask(seed); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()

	task, claimed, _ := s.ClaimRunnerTask("runner-a", []string{"codex"}, now, time.Minute)
	if !claimed {
		t.Fatal("claim failed")
	}

	// Renewal from a different runner must be rejected.
	if _, err := s.RenewRunnerTaskLease(task.ID, "runner-b", time.Minute, now); err != ErrRunnerTaskLeaseLost {
		t.Fatalf("renew by non-owner err = %v, want ErrRunnerTaskLeaseLost", err)
	}
	// Cancellation travels on the renewal response.
	if err := s.CancelRunnerTask(task.ID, now); err != nil {
		t.Fatal(err)
	}
	desired, err := s.RenewRunnerTaskLease(task.ID, "runner-a", time.Minute, now)
	if err != nil || desired != domain.RunnerTaskDesiredCancel {
		t.Fatalf("renew desired=%q err=%v", desired, err)
	}

	exit := 0
	if err := s.CompleteRunnerTask(task.ID, "runner-a", domain.RunnerTaskSuccess, &exit, "done", "", map[string]string{"plan": "# plan"}, nil, now); err != nil {
		t.Fatal(err)
	}
	final, ok := s.RunnerTask(task.ID)
	if !ok || final.Status != domain.RunnerTaskSuccess || final.LeaseOwner != "" || final.ExitCode == nil || *final.ExitCode != 0 {
		t.Fatalf("unexpected final task: %+v", final)
	}
	if final.Artifacts["plan"] != "# plan" {
		t.Fatalf("uploaded artifacts not stored: %+v", final.Artifacts)
	}
	if final.Invocation.CodexAPIKey != "" || final.Invocation.CodexBaseURL != "" || final.Invocation.Repository.GitToken != "" {
		t.Fatalf("task credentials survived completion: %+v", final.Invocation)
	}
	// Completing twice is rejected.
	if err := s.CompleteRunnerTask(task.ID, "runner-a", domain.RunnerTaskFailed, nil, "", "", nil, nil, now); err != ErrRunnerTaskLeaseLost {
		t.Fatalf("double complete err = %v", err)
	}
}

func TestCanceledQueuedRunnerTaskScrubsCredentials(t *testing.T) {
	s := newTestRunner(t)
	task := putQueuedTask(t, s, "rt-cancel-secret", "claude-code", "", 0)
	task.Invocation = &domain.RunnerInvocation{
		CredentialSource:  domain.RuntimeAuthPersonal,
		ClaudeCodeAPIKey:  "claude-secret",
		ClaudeCodeBaseURL: "https://claude.example",
	}
	if err := s.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	if err := s.CancelRunnerTask(task.ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	final, _ := s.RunnerTask(task.ID)
	if final.Invocation.ClaudeCodeAPIKey != "" || final.Invocation.ClaudeCodeBaseURL != "" {
		t.Fatalf("task credentials survived cancellation: %+v", final.Invocation)
	}
}

func TestCanceledRunnerClaimCannotStartOrRetry(t *testing.T) {
	s := newTestRunner(t)
	task := putQueuedTask(t, s, "preparing", "terminal", "", 0)
	task.MaxAttempts = 2
	if err := s.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, claimed, err := s.ClaimRunnerTask("runner", []string{"terminal"}, now, time.Minute); err != nil || !claimed {
		t.Fatalf("claim: %v, %v", claimed, err)
	}
	if err := s.CancelRunnerTask(task.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := s.StartRunnerTask(task.ID, "runner", now); err != ErrRunnerTaskLeaseLost {
		t.Errorf("start after cancellation = %v", err)
	}
	if got, _ := s.RunnerTask(task.ID); got.StartedAt != nil || got.Status != domain.RunnerTaskLeased || got.DesiredState != domain.RunnerTaskDesiredCancel {
		t.Errorf("expected a pending stop, got %s, started %v", got.Status, got.StartedAt)
	}
	if _, err := s.ExpireRunnerTasks(now.Add(2 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.RunnerTask(task.ID); got.Status != domain.RunnerTaskCanceled || got.LeaseOwner != "" {
		t.Errorf("expired canceled claim: status=%s owner=%s", got.Status, got.LeaseOwner)
	}
}

func TestRunnerTaskExpireRequeuesOrFails(t *testing.T) {
	s := newTestRunner(t)
	retryable := putQueuedTask(t, s, "rt-retry", "codex", "", 0)
	retryable.MaxAttempts = 2
	if err := s.PutRunnerTask(retryable); err != nil {
		t.Fatal(err)
	}
	putQueuedTask(t, s, "rt-final", "codex", "", 0)

	now := time.Now().UTC()
	if _, claimed, _ := s.ClaimRunnerTask("runner-a", []string{"codex"}, now, time.Second); !claimed {
		t.Fatal("claim rt-retry failed")
	}
	// rt-final has max_attempts=1 and is already attempted once.
	if _, claimed, _ := s.ClaimRunnerTask("runner-b", []string{"codex"}, now, time.Second); !claimed {
		t.Fatal("claim rt-final failed")
	}

	recovered, err := s.ExpireRunnerTasks(now.Add(2 * time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(recovered) != 2 {
		t.Fatalf("recovered %d tasks, want 2", len(recovered))
	}
	retry, _ := s.RunnerTask("rt-retry")
	if retry.Status != domain.RunnerTaskQueued {
		t.Fatalf("retryable task status = %s, want queued", retry.Status)
	}
	if retry.Attempt != 1 {
		t.Fatalf("retryable attempt = %d, want 1 (a re-claim will make it 2)", retry.Attempt)
	}
	final, _ := s.RunnerTask("rt-final")
	if final.Status != domain.RunnerTaskFailed {
		t.Fatalf("exhausted task status = %s, want failed", final.Status)
	}
}

func TestRunnerTaskEventsIdempotent(t *testing.T) {
	s := newTestRunner(t)
	putQueuedTask(t, s, "rt-1", "codex", "", 0)

	events := []domain.RunnerTaskEvent{
		{Seq: 1, Type: "stdout", Data: "line-1"},
		{Seq: 2, Type: "stdout", Data: "line-2"},
	}
	if n, err := s.AppendRunnerTaskEvents("rt-1", events); err != nil || n != 2 {
		t.Fatalf("append n=%d err=%v", n, err)
	}
	// A retried batch with the same seq numbers must be ignored.
	duplicate := []domain.RunnerTaskEvent{
		{Seq: 1, Type: "stdout", Data: "line-1"},
		{Seq: 3, Type: "stdout", Data: "line-3"},
	}
	if n, err := s.AppendRunnerTaskEvents("rt-1", duplicate); err != nil || n != 1 {
		t.Fatalf("retry append n=%d err=%v", n, err)
	}
	stored := s.RunnerTaskEvents("rt-1")
	if len(stored) != 3 {
		t.Fatalf("stored %d events, want 3", len(stored))
	}
	if stored[2].Data != "line-3" {
		t.Fatalf("unexpected third event: %+v", stored[2])
	}
}

func TestRunnerTaskPayloadTimeFormats(t *testing.T) {
	// MySQL JSON_SET writes DATETIME-shaped strings; Go marshaling writes
	// RFC3339. Both must decode, and neither may break the payload decode.
	cases := []string{
		`{"prompt":"p","startedAt":"2026-09-08 10:31:58.280893"}`,
		`{"prompt":"p","startedAt":"2026-09-08T10:31:58.280893Z"}`,
		`{"prompt":"p","startedAt":"2026-09-08T10:31:58.280893+08:00","completedAt":"2026-09-08 10:32:01"}`,
		`{"prompt":"p","startedAt":"not-a-timestamp"}`,
	}
	for _, raw := range cases {
		var p runnerTaskPayload
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
		if p.Prompt != "p" {
			t.Fatalf("payload %s lost prompt", raw)
		}
	}
	var p runnerTaskPayload
	if err := json.Unmarshal([]byte(cases[0]), &p); err != nil {
		t.Fatal(err)
	}
	if p.StartedAt == nil || p.StartedAt.Year() != 2026 {
		t.Fatalf("MySQL DATETIME not parsed: %+v", p.StartedAt)
	}
}

func TestRunnerSessionLookup(t *testing.T) {
	s := newTestRunner(t)
	expires := time.Now().UTC().Add(time.Hour)
	runner := domain.Runner{
		ID: "runner-1", Name: "mac-1", OS: "darwin", Arch: "arm64",
		Status: domain.RunnerStatusOnline, MaxConcurrency: 2,
		Runtimes:         []domain.RunnerRuntime{{Provider: "codex", BinaryPath: "/usr/local/bin/codex", Status: domain.RuntimeStatusOnline}},
		SessionTokenHash: "hash-1", SessionExpiresAt: &expires,
	}
	if err := s.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.RunnerSessionByHash("hash-1"); !ok {
		t.Fatal("valid session not resolved")
	}
	if _, ok := s.RunnerSessionByHash("hash-2"); ok {
		t.Fatal("unknown session resolved")
	}

	expired := time.Now().UTC().Add(-time.Minute)
	if err := s.PutRunner(domain.Runner{ID: "runner-2", SessionTokenHash: "hash-old", SessionExpiresAt: &expired}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.RunnerSessionByHash("hash-old"); ok {
		t.Fatal("expired session resolved")
	}
}

func TestRunnerTaskEventsBulkInsertKeepsFirstCopyAndRollsBack(t *testing.T) {
	s := newTestRunner(t)
	putQueuedTask(t, s, "rt-batch", "mock", "", 0)
	at := time.Now().UTC().Truncate(time.Second)
	var events []domain.RunnerTaskEvent
	for i := 1; i <= 500; i++ {
		events = append(events, domain.RunnerTaskEvent{Seq: int64(i), Type: "stdout", Data: "first", Ts: at})
	}
	events[250] = domain.RunnerTaskEvent{Seq: 1, Type: "stderr", Data: "duplicate"}
	if err := s.DB.Exec("CREATE TRIGGER fail_late_row BEFORE INSERT ON runner_task_events WHEN NEW.seq = 456 BEGIN SELECT RAISE(ABORT,'late failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	if n, err := s.AppendRunnerTaskEvents("rt-batch", events); err == nil || n != 0 || len(s.RunnerTaskEvents("rt-batch")) != 0 {
		t.Fatalf("not atomic accepted=%d err=%v", n, err)
	}
	if err := s.DB.Exec("DROP TRIGGER fail_late_row").Error; err != nil {
		t.Fatal(err)
	}
	if n, err := s.AppendRunnerTaskEvents("rt-batch", events); err != nil || n != 499 {
		t.Fatalf("accepted=%d err=%v", n, err)
	}
	if n, err := s.AppendRunnerTaskEvents("rt-batch", events); err != nil || n != 0 {
		t.Fatalf("retry accepted=%d err=%v", n, err)
	}
	rows := s.RunnerTaskEventsAfter("rt-batch", 0)
	if len(rows) != 499 || rows[0].Data != "first" || !rows[0].Ts.Equal(at) || rows[498].Seq != 500 {
		t.Fatalf("stored count=%d or invalid row", len(rows))
	}
}
