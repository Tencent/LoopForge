package repo

import (
	"errors"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// publishPreviewFixture is one project whose job references probe-target
// assets; the tests below flip sharing state between preview and publish.
type publishPreviewFixture struct {
	store *Store
	job   domain.ScheduleJob
}

func newPublishPreviewFixture(t *testing.T) publishPreviewFixture {
	t.Helper()
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.PutProject(domain.Project{ID: "preview-project", Name: "Preview"}))
	must(st.PutSandbox(domain.SandboxProfile{ID: "preview-sandbox", Name: "Sandbox", Driver: "native", Shared: true}))
	must(st.PutRule(domain.RuleDefinition{ID: "preview-rule", Name: "Rule", ProjectID: "preview-project"}))
	must(st.PutSkill(domain.SkillDefinition{ID: "preview-skill", Name: "Skill", ProjectID: "preview-project"}))
	must(st.PutAgent(domain.AgentDefinition{ID: "preview-role", Name: "Role", ProjectID: "preview-project", Rules: []string{"preview-rule"}, Skills: []string{"preview-skill"}}))
	must(st.PutAgent(domain.AgentDefinition{ID: "preview-shared-role", Name: "Shared role", ProjectID: "preview-project", Shared: true, Skills: []string{"preview-skill"}}))
	must(st.PutWorkflow(domain.WorkflowDefinition{ID: "preview-loop", Name: "Loop", ProjectID: "preview-project", SandboxProfileID: "preview-sandbox",
		Nodes: []domain.WorkflowNode{{ID: "a", Type: "agent", AgentID: "preview-role"}}}))
	job := domain.ScheduleJob{ID: "preview-job", Name: "Task", ProjectID: "preview-project", SkipDispatch: true, AssistantPrompt: "inspect", IntervalSec: 3600,
		References: []domain.AssistantReference{{Type: "agent", ID: "preview-role"}}}
	must(st.PutScheduleJob(job))
	return publishPreviewFixture{store: st, job: job}
}

func (f publishPreviewFixture) setReferences(t *testing.T, refs ...domain.AssistantReference) {
	t.Helper()
	f.job.References = refs
	if err := f.store.PutScheduleJob(f.job); err != nil {
		t.Fatal(err)
	}
}

func (f publishPreviewFixture) publish(baseVersion int) error {
	_, err := f.store.PublishSharedSchedule(f.job.ID, f.job.ProjectID, domain.SharedScheduleVersion{Name: "Shared", Prompt: "inspect"}, baseVersion)
	return err
}

// publishPinned sends the pin the dialog shows: the manifest of an earlier
// preview, for the version number it reported.
func (f publishPreviewFixture) publishPinned(t *testing.T, preview domain.SharedSchedulePublishPreview) error {
	t.Helper()
	_, err := f.store.PublishSharedSchedule(f.job.ID, f.job.ProjectID, domain.SharedScheduleVersion{Name: "Shared", Prompt: "inspect", Assets: preview.PinnedAssets}, preview.BaseVersion)
	return err
}

func previewKeys(p domain.SharedSchedulePublishPreview) map[string]bool {
	out := map[string]bool{}
	for _, a := range p.AutoShared {
		out["auto:"+a.Type+"/"+a.ID] = true
	}
	for _, a := range p.AlreadyShared {
		out["already:"+a.Type+"/"+a.ID] = true
	}
	return out
}

// A rule bound only to a role is shared by saving the role, so publishing must
// announce it like any other dependency; otherwise choosing to publish shares a
// private rule the dialog said would not change.
func TestPublishPreviewListsRulesBoundToRoles(t *testing.T) {
	f := newPublishPreviewFixture(t)
	preview, err := f.store.PreviewSharedSchedulePublish(f.job.ID, f.job.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	keys := previewKeys(preview)
	for _, want := range []string{"auto:agent/preview-role", "auto:rule/preview-rule", "auto:skill/preview-skill"} {
		if !keys[want] {
			t.Fatalf("preview missing %s: %+v", want, preview.AutoShared)
		}
	}
}

// Reusing a LOOP shares every private role it binds, so a private role bound to
// a private LOOP must be listed even though only the LOOP is referenced.
func TestPublishPreviewListsRolesOfAPrivateLoop(t *testing.T) {
	f := newPublishPreviewFixture(t)
	f.setReferences(t, domain.AssistantReference{Type: "sop", ID: "preview-loop"})
	preview, err := f.store.PreviewSharedSchedulePublish(f.job.ID, f.job.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.CanPublish {
		t.Fatalf("unexpected blockers: %+v", preview.Blockers)
	}
	keys := previewKeys(preview)
	for _, want := range []string{"auto:sop/preview-loop", "auto:agent/preview-role", "auto:rule/preview-rule", "auto:skill/preview-skill"} {
		if !keys[want] {
			t.Fatalf("preview missing %s: auto=%+v", want, preview.AutoShared)
		}
	}
}

// Saving a shared role shares its private rules and skills. The preview used to
// report a shared role as fully shared and hide those assets, so publishing
// shared them without the user ever seeing them.
func TestPublishPreviewListsDependenciesOfASharedRole(t *testing.T) {
	f := newPublishPreviewFixture(t)
	f.setReferences(t, domain.AssistantReference{Type: "agent", ID: "preview-shared-role"})
	preview, err := f.store.PreviewSharedSchedulePublish(f.job.ID, f.job.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	keys := previewKeys(preview)
	if !keys["already:agent/preview-shared-role"] || !keys["auto:skill/preview-skill"] {
		t.Fatalf("preview = auto %+v already %+v", preview.AutoShared, preview.AlreadyShared)
	}
}

// A dependency that changes between the preview and the publish is re-resolved
// in the publish transaction: the pinned asset list no longer matches the
// dependencies, and the publish is refused before anything is shared instead
// of pinning a version that references what it does not cover.
func TestPublishRefusesADependencyListThatChangedAfterThePreview(t *testing.T) {
	f := newPublishPreviewFixture(t)
	preview, err := f.store.PreviewSharedSchedulePublish(f.job.ID, f.job.ProjectID)
	if err != nil || !preview.CanPublish {
		t.Fatalf("preview = %+v err = %v", preview, err)
	}
	// ...then the referenced role is edited to bind only another project's
	// skill, which saving the role would skip.
	if err := f.store.PutProject(domain.Project{ID: "other-project", Name: "Other"}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.PutSkill(domain.SkillDefinition{ID: "foreign-skill", Name: "Foreign", ProjectID: "other-project"}); err != nil {
		t.Fatal(err)
	}
	role, _ := f.store.Agent("preview-role")
	role.Skills = []string{"foreign-skill"}
	if err := f.store.DB.Table("agents").Where("id = ?", role.ID).Update("payload", mustJSON(role)).Error; err != nil {
		t.Fatal(err)
	}
	err = f.publishPinned(t, preview)
	if err == nil || errors.Is(err, ErrSharedScheduleVersionConflict) || !strings.Contains(err.Error(), ErrSharedScheduleReferences.Error()) {
		t.Fatalf("publish error = %v, want a dependency refusal", err)
	}
	if shared, _ := f.store.Agent("preview-role"); shared.Shared {
		t.Fatal("failed publish shared the role")
	}
	if shared, _ := f.store.Skill("foreign-skill"); shared.Shared {
		t.Fatal("failed publish shared the foreign skill")
	}
	if versions, _ := f.store.SharedScheduleTasks(); len(versions) != 0 {
		t.Fatalf("failed publish left a version: %+v", versions)
	}
}
