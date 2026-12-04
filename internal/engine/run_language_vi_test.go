package engine

import (
	"context"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
)

func TestSOPRunPersistsExplicitVietnameseRequestLocaleWithoutChangingLegacyDefault(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	workflow := domain.WorkflowDefinition{
		ID: "run-locale-vi-boundary", Name: "Language boundary", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "gate", Name: "Manual gate", Type: "approval"}},
	}
	if err := store.PutWorkflow(workflow); err != nil {
		t.Fatal(err)
	}
	e := New(store, nil)
	// Inspect the persisted real Run, without launching a sandbox or executor.
	e.executeRuns = false

	start := func(label string, ctx context.Context, execution domain.TelemetryContext) domain.Run {
		t.Helper()
		run, err := e.StartWithRepositories(ctx, workflow.ID, label, nil, execution)
		if err != nil {
			t.Fatalf("%s: start run: %v", label, err)
		}
		stored, ok := store.Run(run.ID)
		if !ok {
			t.Fatalf("%s: run %s was not persisted", label, run.ID)
		}
		return stored
	}

	for _, tc := range []struct {
		name string
		lang locale.Language
		want string
	}{
		{"explicit-vi", locale.Vietnamese, "vi"},
		{"explicit-en", locale.English, "en"},
		{"explicit-zh", locale.Chinese, ""},
		{"no-language", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			if tc.lang != "" {
				ctx = locale.WithContext(ctx, tc.lang)
			}
			stored := start(tc.name, ctx, domain.TelemetryContext{})
			if stored.ExecutionContext.Language != tc.want {
				t.Errorf("%s run language = %q, want %q", tc.name, stored.ExecutionContext.Language, tc.want)
			}
		})
	}

	// A child SOP inherits the parent's execution language, even when the
	// current HTTP request says Vietnamese. The empty/default parent stays
	// legacy Chinese, and explicit parent EN/ZH/VI are not overridden.
	for _, parentLanguage := range []string{"en", "zh", "vi", ""} {
		parent := start("parent-"+parentLanguage, context.Background(), domain.TelemetryContext{Language: parentLanguage})
		child := start("child-of-"+parentLanguage, locale.WithContext(context.Background(), locale.Vietnamese), domain.TelemetryContext{
			ParentRunID: parent.ID, ParentNodeID: "gate",
		})
		if child.ExecutionContext.Language != parentLanguage {
			t.Errorf("child inherited language = %q, want parent %q", child.ExecutionContext.Language, parentLanguage)
		}
	}
}
