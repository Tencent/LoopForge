package httpapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
)

func TestAssistantScheduledModelKeepsCLIModels(t *testing.T) {
	catalog := assistantFixedCatalog()
	for in, want := range map[string]string{
		"codex:gpt-6-sol":    "codex:gpt-6-sol",
		" claude-code:opus ": "claude-code:opus",
		"codebuddy:default":  "codebuddy:default",
		catalog.Default:      catalog.Default,
		"glm-5.3-ioa":        "glm-5.3-ioa",
		" unknown-model ":    "unknown-model",
		"bad model":          catalog.Default,
		"codex:bad model":    catalog.Default,
		"":                   catalog.Default,
	} {
		if got := assistantScheduledModel(in, catalog); got != want {
			t.Errorf("assistantScheduledModel(%q) = %q, want %q", in, got, want)
		}
	}
}

// The CodeBuddy model list is empty after a restart: a scheduled run refreshes
// it with the owner's key and never swaps an unavailable model for the default.
func TestScheduledRunModelRefreshesAndNeverFallsBack(t *testing.T) {
	t.Setenv("AGENTFLOW_ASSISTANT_MODEL", "")
	t.Setenv("AGENTFLOW_ASSISTANT_MODELS", "")
	old := discoverCLIModels
	discoverCLIModels = func(_ context.Context, environment, apiKey string) []string {
		if environment == "internal" && apiKey == "owner-key" {
			return []string{"deepseek-v4.1-flash"}
		}
		return nil
	}
	cliModelMu.Lock()
	cliModelCache = map[string]cliModelEntry{}
	cliModelMu.Unlock()
	t.Cleanup(func() {
		discoverCLIModels = old
		cliModelMu.Lock()
		cliModelCache = map[string]cliModelEntry{}
		cliModelMu.Unlock()
	})
	owner := domain.User{CodeBuddyAPIKey: "owner-key", CodeBuddyInternetEnvironment: "internal"}
	if got, err := scheduledRunModel(context.Background(), "deepseek-v4.1-flash", owner); err != nil || got != "deepseek-v4.1-flash" {
		t.Fatalf("model = %q, %v", got, err)
	}
	if got, err := scheduledRunModel(context.Background(), "", owner); err != nil || got != assistantFixedCatalog().Default {
		t.Fatalf("empty model = %q, %v", got, err)
	}
	if got, err := scheduledRunModel(context.Background(), assistantDefaultModel, owner); err != nil || got != assistantDefaultModel {
		t.Fatalf("legacy CLI default = %q, %v", got, err)
	}
	if got, err := scheduledRunModel(context.Background(), "gone-model", owner); err == nil || !strings.Contains(err.Error(), "gone-model") {
		t.Fatalf("unavailable model = %q, %v", got, err)
	}
}

// A scheduled task on another CLI runs with that CLI's own key, needs no
// CodeBuddy key, and records the CLI on its conversation.
func TestScheduledTaskRunsOnTaskCLI(t *testing.T) {
	st := cvAStore(t)
	_ = st.PutProject(domain.Project{ID: "cli-project", Name: "CLI"})
	_ = st.PutUser(domain.User{LoginName: "codex-only", CodexAPIKey: "codex-secret"})
	user, _ := st.UserByLoginName("codex-only")
	h := &assistantHandlers{deps: &deps{repo: st}}
	task := assistantTask{ID: "cli-job", Name: "巡检", Prompt: "检查", ProjectID: "cli-project", Model: "codex:gpt-6-sol", IntervalSec: 60, Enabled: true}
	h.generate = func(context.Context, string, domain.User) (string, error) { return "完成 codex-secret", nil }
	if err := h.executeAssistantTask(context.Background(), user, &task); err != nil {
		t.Fatalf("codex task = %v %+v", err, task)
	}
	if task.Model != "codex:gpt-6-sol" || strings.Contains(task.LastMessage, "codex-secret") || strings.Contains(task.LastMessage, "[redacted]完") {
		t.Fatalf("codex task result = %+v", task)
	}
	session, _ := st.AssistantSession(user.ID, task.SessionID)
	if session.Model != "codex:gpt-6-sol" || assistantConversationEngine(session.Messages) != assistantEngineCodex {
		t.Fatalf("codex session = model %q engine %q", session.Model, assistantConversationEngine(session.Messages))
	}

	task.Model = "claude-code:opus"
	if err := h.executeAssistantTask(context.Background(), user, &task); err == nil || !strings.Contains(task.LastError, "Claude Code API Key") {
		t.Fatalf("missing claude key = %v %q", err, task.LastError)
	}
	task.Model = ""
	if err := h.executeAssistantTask(context.Background(), user, &task); err != nil || !strings.HasPrefix(task.Model, "codex:") {
		t.Fatalf("unset scheduled model did not use Codex: %v %q", err, task.Model)
	}
	task.Model = "codebuddy:default"
	if err := h.executeAssistantTask(context.Background(), user, &task); err == nil || !strings.Contains(task.LastError, "CodeBuddy API Key") {
		t.Fatalf("missing codebuddy key = %v %q", err, task.LastError)
	}
}

func TestScheduleJobAssistantUserNeedsModelCLIKey(t *testing.T) {
	st := cvAStore(t)
	_ = st.PutUser(domain.User{LoginName: "owner-codex", CodexAPIKey: "k"})
	owner, _ := st.UserByLoginName("owner-codex")
	_ = st.PutProject(domain.Project{ID: "owner-project", Name: "Owner", OwnerID: owner.ID})
	h := &assistantHandlers{deps: &deps{repo: st}}
	job := domain.ScheduleJob{ProjectID: "owner-project"}
	for _, model := range []string{"codex:gpt-6-sol", "default", ""} {
		if got, shared, err := h.scheduleJobAssistantUser(job, model); err != nil || got.ID != owner.ID || shared != nil {
			t.Fatalf("codex owner for %q = %+v %v %v", model, got, shared, err)
		}
	}
	if _, _, err := h.scheduleJobAssistantUser(job, "glm-5.3-ioa"); err == nil || !strings.Contains(err.Error(), "CodeBuddy") {
		t.Fatalf("codebuddy without key = %v", err)
	}
}

// A scheduled run sees the project's skills and every shared skill in its CLI
// home, as a chat turn does, so the CLI's skill tool can load them. Another
// project's private skill stays out.
func TestScheduledTaskWritesProjectSkills(t *testing.T) {
	h, user := workbenchFixture(t)
	if err := h.repo.PutProject(domain.Project{ID: "other", Name: "Other"}); err != nil {
		t.Fatal(err)
	}
	for _, skill := range []domain.SkillDefinition{
		{ID: "repo-reader", Name: "repo-reader", ProjectID: "workbench", Description: "读取仓库", Content: "# repo-reader\n读取仓库内容"},
		{ID: "golang-defect-scanner", Name: "golang静态扫描", ProjectID: "other", Shared: true, Content: "# scan\n扫描"},
		{ID: "private-scanner", Name: "私有扫描", ProjectID: "other", Content: "# private\n不可见"},
	} {
		if err := h.repo.PutSkill(skill); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(t.TempDir(), "codebuddy")
	script := `#!/bin/sh
skills=$(ls "$HOME/.codebuddy/skills" 2>/dev/null | tr '\n' ' ')
printf '{"type":"result","result":"skills: %s"}\n' "$skills"
`
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	task := assistantTask{ID: "skill-job", Name: "skill", ProjectID: "workbench", Prompt: "加载 skill"}
	if err := h.executeAssistantTask(context.Background(), user, &task); err != nil {
		t.Fatalf("run = %v %+v", err, task)
	}
	if !strings.Contains(task.LastMessage, "repo-reader") || !strings.Contains(task.LastMessage, "golang-defect-scanner") || strings.Contains(task.LastMessage, "private-scanner") {
		t.Fatalf("CLI home skills = %q", task.LastMessage)
	}
}

// joinScheduledProject makes userID a member of projectID. A scheduled run is
// an ordinary project conversation, so its runner must be able to continue
// that project's conversations.
func joinScheduledProject(t *testing.T, st *repo.Store, projectID string, userID int64) {
	t.Helper()
	p, ok := st.Project(projectID)
	if !ok {
		t.Fatalf("project %s missing", projectID)
	}
	p.Members = append(p.Members, domain.ProjectMember{UserID: userID, Role: "member"})
	if err := st.PutProject(p); err != nil {
		t.Fatal(err)
	}
}

// A scheduled run is an ordinary chat turn: a live generation the page can
// follow, a transcript saved by chat, and the scheduled session's metadata.
func TestScheduledTaskRunsAsChatTurn(t *testing.T) {
	st := cvAStore(t)
	_ = st.PutProject(domain.Project{ID: "turn-project", Name: "Turn"})
	_ = st.PutIssue(domain.Issue{ID: "turn-issue", ProjectID: "turn-project", Title: "最新需求标题", Description: "需求详情", Status: "todo"})
	_ = st.PutUser(domain.User{LoginName: "turn-user", CodeBuddyAPIKey: "secret"})
	user, _ := st.UserByLoginName("turn-user")
	h := &assistantHandlers{deps: &deps{repo: st}}
	task := assistantTask{ID: "turn-job", Name: "巡检", Prompt: "检查", ProjectID: "turn-project", IntervalSec: 60, Enabled: true, References: []domain.AssistantReference{{Type: "issue", ID: "turn-issue", Name: "客户端伪造名称"}}}

	var during domain.AssistantGeneration
	live := false
	var generatedPrompt string
	h.generate = func(_ context.Context, prompt string, _ domain.User) (string, error) {
		generatedPrompt = prompt
		during, _ = st.AssistantGeneration(user.ID, task.SessionID)
		_, live = assistantLiveGenerations.Load(during.ID)
		return "巡检完成\n\n```notification\n{\"title\":\"T\",\"summary\":\"S\",\"body\":\"B\"}\n```", nil
	}
	if err := h.executeAssistantTask(context.Background(), user, &task); err != nil {
		t.Fatalf("run = %v %+v", err, task)
	}
	if during.Status != "running" || !live {
		t.Fatalf("generation during run = %+v live=%v", during, live)
	}
	done, _ := st.AssistantGeneration(user.ID, task.SessionID)
	if done.ID != during.ID || done.Status != "completed" {
		t.Fatalf("generation after run = %+v", done)
	}
	if task.LastStatus != "ok" || task.LastMessage != "巡检完成" || !strings.Contains(task.NotificationResult, "```notification") {
		t.Fatalf("task result = %+v", task)
	}
	if !strings.Contains(generatedPrompt, "最新需求标题") || strings.Contains(generatedPrompt, "客户端伪造名称") {
		t.Fatalf("scheduled reference context = %q", generatedPrompt)
	}
	session, _ := st.AssistantSession(user.ID, task.SessionID)
	if session.Source != domain.AssistantSourceScheduled || session.TaskID != task.ID || !strings.HasPrefix(session.Title, "定时 · 巡检 · ") {
		t.Fatalf("scheduled session metadata = source %q task %q title %q", session.Source, session.TaskID, session.Title)
	}
	if _, err := time.Parse("01-02 15:04:05", strings.TrimPrefix(session.Title, "定时 · 巡检 · ")); err != nil {
		t.Fatalf("scheduled session title stamp = %q", session.Title)
	}
	if n := len(session.Messages); n != 2 || session.Messages[1].Model == "" || strings.Contains(session.Messages[1].Content, "```notification") {
		t.Fatalf("stored transcript = %+v", session.Messages)
	}
	if len(session.Messages[0].References) != 1 || session.Messages[0].References[0].Name != "最新需求标题" {
		t.Fatalf("resolved scheduled references = %+v", session.Messages[0].References)
	}

	first := task.SessionID
	if err := h.executeAssistantTask(context.Background(), user, &task); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.AssistantSession(user.ID, first); ok || task.SessionID == first {
		t.Fatal("a new run must replace the previous scheduled session")
	}
}

// Successive runs of one job must not share one title, otherwise the history
// cannot tell which run acted. The run's start time in the user clock makes
// them distinct while the "定时 · " prefix that cleanup and source detection
// rely on stays first (#1989).
func TestScheduledSessionTitleCarriesRunStart(t *testing.T) {
	start := time.Date(2026, 12, 9, 1, 44, 5, 0, time.UTC)
	if got, want := scheduledSessionTitle(locale.Chinese, "巡检", start), "定时 · 巡检 · 12-09 09:44:05"; got != want {
		t.Fatalf("chinese title = %q, want %q", got, want)
	}
	if got, want := scheduledSessionTitle(locale.English, "Patrol", start), "Scheduled · Patrol · 12-09 09:44:05"; got != want {
		t.Fatalf("english title = %q, want %q", got, want)
	}
	if later := scheduledSessionTitle(locale.Chinese, "巡检", start.Add(time.Minute)); later == scheduledSessionTitle(locale.Chinese, "巡检", start) {
		t.Fatalf("consecutive runs share one title %q", later)
	}
	if got := scheduledSessionTitle(locale.Chinese, "巡检", time.Time{}); got != "定时 · 巡检" {
		t.Fatalf("unknown start title = %q", got)
	}
	// saveAssistantConversation keeps 36 runes and cuts the tail, so a long job
	// name must shrink instead of pushing the run stamp out of the stored title.
	long := strings.Repeat("每日构建巡检告警汇总", 3)
	stored := scheduledSessionTitle(locale.Chinese, long, start)
	if runes := []rune(stored); len(runes) > assistantTitleLimit {
		t.Fatalf("title keeps %d runes: %q", len(runes), stored)
	}
	if !strings.HasSuffix(stored, " · 12-09 09:44:05") {
		t.Fatalf("long name lost the run stamp: %q", stored)
	}
	if !strings.Contains(stored, "…") {
		t.Fatalf("chopped name is not marked: %q", stored)
	}
}

// Stopping a scheduled run from its page cancels it like a chat turn.
func TestScheduledTaskStopFromPage(t *testing.T) {
	st := cvAStore(t)
	_ = st.PutProject(domain.Project{ID: "stop-project", Name: "Stop"})
	_ = st.PutUser(domain.User{LoginName: "stop-user", CodeBuddyAPIKey: "secret"})
	user, _ := st.UserByLoginName("stop-user")
	h := &assistantHandlers{deps: &deps{repo: st}}
	task := assistantTask{ID: "stop-job", Name: "巡检", Prompt: "检查", ProjectID: "stop-project", IntervalSec: 60, Enabled: true}
	h.generate = func(ctx context.Context, _ string, _ domain.User) (string, error) {
		g, _ := st.AssistantGeneration(user.ID, task.SessionID)
		if err := st.CancelAssistantGeneration(user.ID, task.SessionID, g.ID); err != nil {
			t.Error(err)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(5 * time.Second):
			return "", errors.New("run was not cancelled")
		}
	}
	if err := h.executeAssistantTask(context.Background(), user, &task); err == nil {
		t.Fatal("stopped run reported success")
	}
	g, _ := st.AssistantGeneration(user.ID, task.SessionID)
	if g.Status != "cancelled" || task.LastStatus != "error" {
		t.Fatalf("stopped generation = %+v task = %+v", g, task)
	}
}
