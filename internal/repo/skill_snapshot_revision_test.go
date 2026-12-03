package repo

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestSkillSnapshotRevisionGuardsMetadataAndFiles(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	now := time.Now().UTC()
	newSource := func() *domain.SkillSource {
		at := time.Now().UTC()
		return &domain.SkillSource{Provider: domain.SkillSourceSkillHub, Namespace: "team", Slug: "guard", Version: "1.0.0", ArchiveSHA256: "old", InstalledAt: at, UpdatedAt: at}
	}
	skill := domain.SkillDefinition{ID: "revision-guard", Name: "Old", ProjectID: "platform", Source: newSource(), UpdatedAt: now}
	oldFiles := []SkillFileInput{{Path: "SKILL.md", Content: []byte("# old")}}
	if err := st.PutSkillSnapshot(skill, oldFiles, true); err != nil {
		t.Fatal(err)
	}
	original, _ := st.Skill(skill.ID)

	// A market update preserves metadata committed after the download began.
	renamed := original
	renamed.Name, renamed.Shared = "Renamed", true
	if err := st.UpdateSkillMetadata(original, renamed); err != nil {
		t.Fatal(err)
	}
	updated, err := st.UpdateSkillSnapshot(original, "2.0.0", "new", "https://skillhub.cn/skills/team/guard", []SkillFileInput{{Path: "SKILL.md", Content: []byte("# new")}})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Renamed" || !updated.Shared || updated.Source.Version != "2.0.0" || updated.Source.ArchiveSHA256 != "new" {
		t.Fatalf("snapshot update lost metadata: %+v", updated)
	}

	// A catalog save that read an obsolete version must not overwrite current
	// source/version/digest or file refs, even with a client-supplied source.
	stale := original
	stale.Description = "stale edit"
	stale.Source = newSource()
	stale.FileRefs = nil
	if err := st.UpdateSkillMetadata(original, stale); !errors.Is(err, ErrSkillChanged) {
		t.Fatalf("stale metadata error: %v", err)
	}
	persisted, _ := st.Skill(skill.ID)
	if !reflect.DeepEqual(persisted, updated) {
		t.Fatalf("stale metadata changed snapshot: %+v", persisted)
	}
	if file, _ := st.SkillFileContent(skill.ID, "SKILL.md"); string(file) != "# new" {
		t.Fatalf("unexpected file %q", file)
	}

	if err := st.DeleteSkill(skill.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateSkillSnapshot(updated, "3.0.0", "other", "", oldFiles); !errors.Is(err, ErrSkillChanged) {
		t.Fatalf("deleted snapshot error: %v", err)
	}
	if err := st.UpdateSkillMetadata(updated, updated); !errors.Is(err, ErrSkillChanged) {
		t.Fatalf("deleted metadata error: %v", err)
	}
	if _, exists := st.Skill(skill.ID); exists || len(st.SkillFileRefs(skill.ID)) != 0 {
		t.Fatal("deleted skill resurrected")
	}

	// A manual upload/delete validated before the ID was reinstalled as a
	// SkillHub snapshot must not mutate the installed package.
	if err := st.CreateSkill(domain.SkillDefinition{ID: skill.ID, Name: "Manual", ProjectID: "platform"}); err != nil {
		t.Fatal(err)
	}
	manual, _ := st.Skill(skill.ID)
	if err := st.DeleteSkill(skill.ID); err != nil {
		t.Fatal(err)
	}
	skill.Source = newSource()
	if err := st.PutSkillSnapshot(skill, oldFiles, true); err != nil {
		t.Fatal(err)
	}
	if err := st.PutSkillFilesWhenCurrent(manual, []SkillFileInput{{Path: "SKILL.md", Content: []byte("# wrong")}}); !errors.Is(err, ErrSkillChanged) {
		t.Fatalf("stale upload error: %v", err)
	}
	if err := st.DeleteSkillFileWhenCurrent(manual, "SKILL.md"); !errors.Is(err, ErrSkillChanged) {
		t.Fatalf("stale file deletion error: %v", err)
	}
	if file, ok := st.SkillFileContent(skill.ID, "SKILL.md"); !ok || string(file) != "# old" {
		t.Fatalf("reinstalled skill was changed: %q", file)
	}
}

func TestSkillSnapshotRejectsDuplicatePathsAndRollsBack(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	skill := domain.SkillDefinition{ID: "duplicate-path", Name: "Duplicate", ProjectID: "platform", Source: &domain.SkillSource{Provider: "skillhub", Namespace: "team", Slug: "duplicate", Version: "1.0.0"}}
	dup := []SkillFileInput{{Path: "SKILL.md", Content: []byte("one")}, {Path: "SKILL.md", Content: []byte("two")}}
	if err := st.PutSkillSnapshot(skill, dup, true); !errors.Is(err, ErrSkillFileConflict) {
		t.Fatalf("duplicate paths not rejected: %v", err)
	}
	if _, ok := st.Skill(skill.ID); ok || len(st.SkillFileRefs(skill.ID)) != 0 {
		t.Fatal("failed install left partial skill")
	}
	if err := st.PutSkillSnapshot(skill, dup[:1], true); err != nil {
		t.Fatal(err)
	}
	old, _ := st.Skill(skill.ID)
	if _, err := st.UpdateSkillSnapshot(old, "2.0.0", "changed", "", dup); !errors.Is(err, ErrSkillFileConflict) {
		t.Fatalf("duplicate update not rejected: %v", err)
	}
	after, _ := st.Skill(skill.ID)
	if !reflect.DeepEqual(old, after) {
		t.Fatal("failed update modified metadata")
	}
	if file, _ := st.SkillFileContent(skill.ID, "SKILL.md"); string(file) != "one" {
		t.Fatal("failed update modified files")
	}
}
