package engine

import (
	"context"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// localeRun stores a run in one language with a single script step.
func localeRun(t *testing.T, store *repo.Store, id, language, status, nodeStatus string) domain.Run {
	t.Helper()
	run := domain.Run{
		ID: id, Status: status,
		ExecutionContext: domain.TelemetryContext{Language: language},
		WorkflowSnapshot: domain.WorkflowDefinition{
			ID: "wf", Version: 1,
			Nodes: []domain.WorkflowNode{
				{ID: "implement", Type: "script", ScriptLanguage: "shell", Script: "true", MaxAttempts: 1, RejectTo: "implement"},
			},
		},
		Nodes: map[string]*domain.NodeRun{
			"implement": {NodeID: "implement", Status: nodeStatus},
		},
	}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	return run
}

// Run-control rejections used to surface raw English to Chinese users even
// though sibling messages in the same calls were already localized (#1877).
// An English run must not answer in Han text, and a Chinese run must not fall
// back to the English copy.
func TestRunControlRejectionsFollowRunLanguage(t *testing.T) {
	t.Parallel()
	for _, lang := range []locale.Language{locale.English, locale.Chinese} {
		lang := lang
		t.Run(string(lang), func(t *testing.T) {
			t.Parallel()
			engine, store := retryEngine(t)
			prefix := map[locale.Language]string{locale.English: "en", locale.Chinese: "zh"}[lang]
			expect := func(name string, err error) {
				t.Helper()
				if err == nil {
					t.Fatalf("%s: expected a rejection", name)
				}
				msg := err.Error()
				if strings.TrimSpace(msg) == "" {
					t.Fatalf("%s: empty message", name)
				}
				if lang == locale.English && locale.ContainsHan(msg) {
					t.Fatalf("%s: English run answered with Han text: %q", name, msg)
				}
				// A Chinese UI must not show the run's raw English copy. Every
				// localized Chinese sentence carries Han text, so a message
				// with none is the untranslated English one.
				if lang == locale.Chinese && !locale.ContainsHan(msg) {
					t.Fatalf("%s: Chinese run surfaced an untranslated English message: %q", name, msg)
				}
			}

			running := localeRun(t, store, prefix+"-running", string(lang), "running", "running")
			expect("approve", engine.Approve(running.ID, "implement", ""))

			active := localeRun(t, store, prefix+"-active", string(lang), "running", "failed")
			expect("pass", engine.Pass(active.ID, "implement", ""))

			notPaused := localeRun(t, store, prefix+"-failed", string(lang), "failed", "failed")
			expect("resume", engine.ResumePausedContext(context.Background(), notPaused.ID, ""))

			// Pause used to pass the repository's "run is not active" through
			// untouched, so a settled run answered in English on a Chinese UI.
			expect("pause", engine.Pause(notPaused.ID))
			expect("cancel", engine.Cancel(notPaused.ID))

			gate := localeRun(t, store, prefix+"-gate", string(lang), "waiting", "waiting_approval")
			expect("pause", engine.Pause(gate.ID))
		})
	}
}

// A run that no longer exists has no language of its own; the engine keeps the
// historical sentinel text and the HTTP layer translates it per request.
func TestRunControlMissingRunKeepsSentinel(t *testing.T) {
	t.Parallel()
	_, store := retryEngine(t)
	engine := New(store, runtime.NewManager(t.TempDir()))
	ctx := context.Background()
	checks := map[string]func() error{
		"approve":       func() error { return engine.Approve("missing-run", "n", "") },
		"pass":          func() error { return engine.Pass("missing-run", "n", "") },
		"reject":        func() error { return engine.Reject("missing-run", domain.RejectRequest{NodeID: "n"}) },
		"retry":         func() error { return engine.RetryContext(ctx, "missing-run", "n", "", "") },
		"decline-retry": func() error { return engine.DeclineRetry("missing-run", "n") },
		"cancel":        func() error { return engine.Cancel("missing-run") },
		"pause":         func() error { return engine.Pause("missing-run") },
		"resume":        func() error { return engine.ResumePausedContext(ctx, "missing-run", "") },
		"refresh-sop":   func() error { return engine.RefreshRunSOP("missing-run") },
	}
	for name, call := range checks {
		if err := call(); err == nil || err.Error() != "run not found" {
			t.Errorf("%s: err = %v, want run not found", name, err)
		}
	}
}
