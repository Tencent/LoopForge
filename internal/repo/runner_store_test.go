package repo

import (
	"encoding/json"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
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

func TestRunnerTaskIndexesHaveStatusLeading(t *testing.T) {
	s := newTestRunner(t)
	type indexCol struct {
		Seqno int    `gorm:"column:seqno"`
		Cid   int    `gorm:"column:cid"`
		Name  string `gorm:"column:name"`
	}
	want := map[string][]string{
		"idx_runner_tasks_dispatch":       {"status", "provider"},
		"idx_runner_tasks_lease":          {"status", "lease_until"},
		"idx_runner_tasks_status_updated": {"status", "updated_at"},
	}
	for idxName, wantCols := range want {
		var cols []indexCol
		if err := s.DB.Raw("PRAGMA index_info(" + idxName + ")").Scan(&cols).Error; err != nil {
			t.Fatalf("PRAGMA index_info(%s): %v", idxName, err)
		}
		got := make([]string, 0, len(cols))
		for _, c := range cols {
			got = append(got, c.Name)
		}
		if !reflect.DeepEqual(got, wantCols) {
			t.Fatalf("index %s columns = %v, want %v", idxName, got, wantCols)
		}
	}
}

func TestExpireRunnerTasksIdleAvoidsPayloadAndWriteLocks(t *testing.T) {
	s := newTestRunner(t)
	now := time.Now().UTC().Truncate(time.Second)
	largePrompt := strings.Repeat("large-payload-", 2048)

	if err := s.PutRunner(domain.Runner{ID: "runner-online", Status: domain.RunnerStatusOnline}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRunner(domain.Runner{ID: "runner-offline", Status: domain.RunnerStatusOffline}); err != nil {
		t.Fatal(err)
	}

	// Completed historical task.
	if err := s.PutRunnerTask(domain.RunnerTask{
		ID: "rt-done", Provider: "codex", Status: domain.RunnerTaskSuccess, Prompt: largePrompt, MaxAttempts: 1,
	}); err != nil {
		t.Fatal(err)
	}
	// Active running task with future lease.
	futureLease := now.Add(5 * time.Minute)
	if err := s.PutRunnerTask(domain.RunnerTask{
		ID: "rt-running", Provider: "codex", Status: domain.RunnerTaskRunning,
		LeaseOwner: "runner-online", LeaseUntil: &futureLease, Prompt: largePrompt, MaxAttempts: 1,
	}); err != nil {
		t.Fatal(err)
	}
	// Queued task assigned to an online runner, older than grace period.
	if err := s.PutRunnerTask(domain.RunnerTask{
		ID: "rt-online-queued", RunnerID: "runner-online", Provider: "codex",
		Status: domain.RunnerTaskQueued, Prompt: largePrompt, MaxAttempts: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Model(&runnerTaskRow{}).Where("id = ?", "rt-online-queued").Update("updated_at", now.Add(-10*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}

	origLogger := s.DB.Logger
	recorder := &queryRecorder{Interface: logger.Default}
	s.DB.Logger = recorder
	recovered, err := s.ExpireRunnerTasks(now)
	s.DB.Logger = origLogger
	if err != nil {
		t.Fatalf("ExpireRunnerTasks idle: %v", err)
	}
	if len(recovered) != 0 {
		t.Fatalf("idle recovered %d tasks, want 0", len(recovered))
	}
	for _, q := range recorder.queries {
		upper := strings.ToUpper(strings.TrimSpace(q))
		if strings.HasPrefix(upper, "UPDATE") || strings.HasPrefix(upper, "INSERT") || strings.HasPrefix(upper, "DELETE") {
			t.Fatalf("idle ExpireRunnerTasks executed write query: %s", q)
		}
		if strings.Contains(upper, "FOR UPDATE") {
			t.Fatalf("idle ExpireRunnerTasks used FOR UPDATE: %s", q)
		}
		if strings.Contains(strings.ToLower(q), "payload") || strings.Contains(upper, "SELECT *") {
			t.Fatalf("idle ExpireRunnerTasks loaded payload or SELECT *: %s", q)
		}
	}

	// Now seed one expired leased task and one stale queued task on an offline runner.
	pastLease := now.Add(-time.Minute)
	if err := s.PutRunnerTask(domain.RunnerTask{
		ID: "rt-expired", Provider: "codex", Status: domain.RunnerTaskLeased,
		LeaseOwner: "runner-offline", LeaseUntil: &pastLease, Attempt: 1, MaxAttempts: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRunnerTask(domain.RunnerTask{
		ID: "rt-offline-queued", RunnerID: "runner-offline", Provider: "codex",
		Status: domain.RunnerTaskQueued, MaxAttempts: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Model(&runnerTaskRow{}).Where("id = ?", "rt-offline-queued").Update("updated_at", now.Add(-5*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}

	recovered, err = s.ExpireRunnerTasks(now)
	if err != nil {
		t.Fatalf("ExpireRunnerTasks active: %v", err)
	}
	if len(recovered) != 2 {
		t.Fatalf("recovered %d tasks, want 2: %+v", len(recovered), recovered)
	}
	if got, ok := s.RunnerTask("rt-expired"); !ok || got.Status != domain.RunnerTaskFailed || got.Error != domain.RunnerTaskLeaseExpired {
		t.Fatalf("unexpected expired task state: ok=%v got=%+v", ok, got)
	}
	if got, ok := s.RunnerTask("rt-offline-queued"); !ok || got.Status != domain.RunnerTaskFailed || !strings.Contains(got.Error, "offline") {
		t.Fatalf("unexpected offline queued task state: ok=%v got=%+v", ok, got)
	}

	// Second run must be idempotent.
	recoveredAgain, err := s.ExpireRunnerTasks(now)
	if err != nil {
		t.Fatalf("ExpireRunnerTasks second run: %v", err)
	}
	if len(recoveredAgain) != 0 {
		t.Fatalf("second run recovered %d tasks, want 0", len(recoveredAgain))
	}
}

func TestClaimRunnerTaskLockFreeDiscoveryAndOrdering(t *testing.T) {
	s := newTestRunner(t)
	base := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	seed := []domain.RunnerTask{
		{ID: "rt-other-provider", Provider: "claude-code", Status: domain.RunnerTaskQueued, CreatedAt: base, MaxAttempts: 1},
		{ID: "rt-other-runner", RunnerID: "runner-other", Provider: "codex", Status: domain.RunnerTaskQueued, CreatedAt: base, MaxAttempts: 1},
		{ID: "rt-b", Provider: "codex", Status: domain.RunnerTaskQueued, CreatedAt: base.Add(time.Second), MaxAttempts: 1},
		{ID: "rt-a", Provider: "codex", Status: domain.RunnerTaskQueued, CreatedAt: base.Add(time.Second), MaxAttempts: 1},
		{ID: "rt-c", Provider: "codex", Status: domain.RunnerTaskQueued, CreatedAt: base.Add(2 * time.Second), MaxAttempts: 1},
	}
	for _, task := range seed {
		if err := s.PutRunnerTask(task); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Now().UTC()
	origLogger := s.DB.Logger
	recorder := &queryRecorder{Interface: logger.Default}
	s.DB.Logger = recorder
	first, claimed, err := s.ClaimRunnerTask("runner-a", []string{"codex"}, now, time.Minute)
	s.DB.Logger = origLogger
	if err != nil || !claimed {
		t.Fatalf("first claim: claimed=%v err=%v", claimed, err)
	}
	if first.ID != "rt-a" {
		t.Fatalf("first claimed = %s, want rt-a (created_at ASC, id ASC)", first.ID)
	}
	if len(recorder.queries) == 0 {
		t.Fatal("expected recorded queries")
	}
	discovery := recorder.queries[0]
	upperDiscovery := strings.ToUpper(discovery)
	if strings.Contains(strings.ToLower(discovery), "payload") || strings.Contains(upperDiscovery, "SELECT *") || strings.Contains(upperDiscovery, "FOR UPDATE") {
		t.Fatalf("discovery query should be lock-free id-only: %s", discovery)
	}

	// Simulate rt-b being claimed by a competitor right after lock-free
	// discovery returns candidateIDs and before claimRunnerTaskByID locks rt-b;
	// ClaimRunnerTask must skip rt-b and claim rt-c cleanly.
	var stolen atomic.Bool
	const cbName = "test:steal-first-candidate"
	if err := s.DB.Callback().Query().After("gorm:query").Register(cbName, func(tx *gorm.DB) {
		if tx.Statement.Table != "runner_tasks" || stolen.Load() {
			return
		}
		if strings.Contains(tx.Statement.SQL.String(), "created_at ASC, id ASC") && stolen.CompareAndSwap(false, true) {
			_ = s.DB.Model(&runnerTaskRow{}).Where("id = ?", "rt-b").Updates(map[string]any{
				"status": domain.RunnerTaskLeased, "lease_owner": "runner-competitor",
			}).Error
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.DB.Callback().Query().Remove(cbName) }()

	next, claimed, err := s.ClaimRunnerTask("runner-a", []string{"codex"}, now, time.Minute)
	if err != nil || !claimed {
		t.Fatalf("second claim after skip: claimed=%v err=%v", claimed, err)
	}
	if !stolen.Load() {
		t.Fatal("steal callback did not fire on discovery query")
	}
	if next.ID != "rt-c" {
		t.Fatalf("claimed %s, want rt-c after skipping already-claimed rt-b", next.ID)
	}
}

func TestRunnerTaskWritesRetryDeadlock(t *testing.T) {
	s := newTestRunner(t)
	now := time.Now().UTC().Truncate(time.Second)
	deadlockErr := &mysqldriver.MySQLError{Number: 1213, Message: "Deadlock found when trying to get lock"}

	withDeadlocks := func(t *testing.T, kind string, injectCount int32, fn func() error) {
		t.Helper()
		var hits atomic.Int32
		const cbName = "test:runner-task-deadlock"
		callback := func(tx *gorm.DB) {
			if tx.Statement.Table != "runner_tasks" {
				return
			}
			if hits.Add(1) <= injectCount {
				tx.AddError(deadlockErr)
			}
		}
		switch kind {
		case "create":
			if err := s.DB.Callback().Create().Before("gorm:create").Register(cbName, callback); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = s.DB.Callback().Create().Remove(cbName) }()
		case "update":
			if err := s.DB.Callback().Update().Before("gorm:update").Register(cbName, callback); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = s.DB.Callback().Update().Remove(cbName) }()
		default:
			t.Fatalf("unknown callback kind %q", kind)
		}
		if err := fn(); err != nil {
			t.Fatalf("%s failed under deadlock injection: %v", t.Name(), err)
		}
		if got := hits.Load(); got < injectCount {
			t.Fatalf("injected deadlock hits = %d, want >= %d", got, injectCount)
		}
	}

	// 1. PutRunnerTask
	t.Run("PutRunnerTask", func(t *testing.T) {
		withDeadlocks(t, "create", 2, func() error {
			return s.PutRunnerTask(domain.RunnerTask{ID: "dl-put", Provider: "codex", Status: domain.RunnerTaskQueued, MaxAttempts: 1})
		})
		if _, ok := s.RunnerTask("dl-put"); !ok {
			t.Fatal("dl-put not persisted")
		}
	})

	// 2. ClaimRunnerTask
	t.Run("ClaimRunnerTask", func(t *testing.T) {
		var claimed domain.RunnerTask
		var ok bool
		withDeadlocks(t, "update", 2, func() error {
			var err error
			claimed, ok, err = s.ClaimRunnerTask("runner-dl", []string{"codex"}, now, time.Minute)
			return err
		})
		if !ok || claimed.ID != "dl-put" || claimed.Status != domain.RunnerTaskLeased {
			t.Fatalf("unexpected claim: ok=%v task=%+v", ok, claimed)
		}
	})

	// 3. StartRunnerTask
	t.Run("StartRunnerTask", func(t *testing.T) {
		withDeadlocks(t, "update", 2, func() error {
			return s.StartRunnerTask("dl-put", "runner-dl", now)
		})
		if got, _ := s.RunnerTask("dl-put"); got.Status != domain.RunnerTaskRunning {
			t.Fatalf("status = %s, want running", got.Status)
		}
	})

	// 4. RenewRunnerTaskLease
	t.Run("RenewRunnerTaskLease", func(t *testing.T) {
		withDeadlocks(t, "update", 2, func() error {
			_, err := s.RenewRunnerTaskLease("dl-put", "runner-dl", 2*time.Minute, now)
			return err
		})
	})

	// 5. CancelRunnerTask (running task -> desired_state=cancel)
	t.Run("CancelRunnerTask", func(t *testing.T) {
		withDeadlocks(t, "update", 2, func() error {
			return s.CancelRunnerTask("dl-put", now)
		})
		if got, _ := s.RunnerTask("dl-put"); got.DesiredState != domain.RunnerTaskDesiredCancel {
			t.Fatalf("desired_state = %q, want cancel", got.DesiredState)
		}
	})

	// 6. CompleteRunnerTask
	t.Run("CompleteRunnerTask", func(t *testing.T) {
		exit := 0
		withDeadlocks(t, "update", 2, func() error {
			return s.CompleteRunnerTask("dl-put", "runner-dl", domain.RunnerTaskSuccess, &exit, "ok", "", nil, nil, now)
		})
		if got, _ := s.RunnerTask("dl-put"); got.Status != domain.RunnerTaskSuccess {
			t.Fatalf("status = %s, want success", got.Status)
		}
	})

	// 7. ExpireRunnerTasks (leased expiry + offline queued expiry, no duplicate recoveries)
	t.Run("ExpireRunnerTasks", func(t *testing.T) {
		if err := s.PutRunner(domain.Runner{ID: "runner-dl-off", Status: domain.RunnerStatusOffline}); err != nil {
			t.Fatal(err)
		}
		past := now.Add(-time.Minute)
		if err := s.PutRunnerTask(domain.RunnerTask{
			ID: "dl-exp-leased", Provider: "codex", Status: domain.RunnerTaskLeased,
			LeaseOwner: "runner-dl-off", LeaseUntil: &past, Attempt: 1, MaxAttempts: 1,
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.PutRunnerTask(domain.RunnerTask{
			ID: "dl-exp-queued", RunnerID: "runner-dl-off", Provider: "codex",
			Status: domain.RunnerTaskQueued, MaxAttempts: 1,
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Model(&runnerTaskRow{}).Where("id = ?", "dl-exp-queued").Update("updated_at", now.Add(-5*time.Minute)).Error; err != nil {
			t.Fatal(err)
		}

		var recovered []domain.RunnerTask
		withDeadlocks(t, "update", 2, func() error {
			var err error
			recovered, err = s.ExpireRunnerTasks(now)
			return err
		})
		if len(recovered) != 2 {
			t.Fatalf("recovered %d tasks, want 2 (no duplicates on retry): %+v", len(recovered), recovered)
		}
	})
}
