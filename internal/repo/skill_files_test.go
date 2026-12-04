package repo

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"agentflow/internal/domain"
)

func putTestSkill(t *testing.T, s *Store, id string) {
	t.Helper()
	if err := s.PutSkill(domain.SkillDefinition{ID: id, Name: "Skill " + id, ProjectID: "platform", Content: "# " + id}); err != nil {
		t.Fatal(err)
	}
}

func TestSkillFilesRoundTripAndManifest(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	putTestSkill(t, s, "bin-skill")

	if err := s.PutSkillFiles("bin-skill", []SkillFileInput{
		{Path: "assets/logo.png", Content: []byte{0x89, 0x50, 0x4e, 0x47}, Mode: 0o644},
		{Path: "scripts/run.sh", Content: []byte("#!/bin/sh\n"), Mode: 0o755},
	}); err != nil {
		t.Fatal(err)
	}

	refs := s.SkillFileRefs("bin-skill")
	if len(refs) != 2 || refs[0].Path != "assets/logo.png" || refs[1].Path != "scripts/run.sh" {
		t.Fatalf("unexpected refs: %#v", refs)
	}
	if refs[1].Mode != 0o755 || refs[0].Size != 4 {
		t.Fatalf("unexpected ref metadata: %#v", refs)
	}

	// The payload manifest must mirror the table rows.
	skill, ok := s.Skill("bin-skill")
	if !ok || len(skill.FileRefs) != 2 {
		t.Fatalf("payload manifest not refreshed: %#v", skill)
	}

	contents := s.SkillFileContents("bin-skill")
	if len(contents) != 2 || string(contents["scripts/run.sh"]) != "#!/bin/sh\n" {
		t.Fatalf("unexpected contents: %#v", contents)
	}
	if content, ok := s.SkillFileContent("bin-skill", "assets/logo.png"); !ok || len(content) != 4 {
		t.Fatalf("unexpected single-file load: %d %v", len(content), ok)
	}
	if got := s.SkillFileTotalBytes("bin-skill"); got != int64(4+len("#!/bin/sh\n")) {
		t.Fatalf("unexpected total bytes: %d", got)
	}
}

func TestSkillFileDeleteAndUpsert(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	putTestSkill(t, s, "mut-skill")

	if err := s.PutSkillFiles("mut-skill", []SkillFileInput{{Path: "a.txt", Content: []byte("one"), Mode: 0o644}}); err != nil {
		t.Fatal(err)
	}
	// Upsert replaces content and refreshes the manifest.
	if err := s.PutSkillFiles("mut-skill", []SkillFileInput{{Path: "a.txt", Content: []byte("two"), Mode: 0o644}}); err != nil {
		t.Fatal(err)
	}
	if content, _ := s.SkillFileContent("mut-skill", "a.txt"); string(content) != "two" {
		t.Fatalf("upsert did not replace content: %q", content)
	}
	if refs := s.SkillFileRefs("mut-skill"); len(refs) != 1 {
		t.Fatalf("unexpected refs after upsert: %#v", refs)
	}

	if err := s.DeleteSkillFile("mut-skill", "a.txt"); err != nil {
		t.Fatal(err)
	}
	if refs := s.SkillFileRefs("mut-skill"); len(refs) != 0 {
		t.Fatalf("unexpected refs after delete: %#v", refs)
	}
	if skill, _ := s.Skill("mut-skill"); len(skill.FileRefs) != 0 {
		t.Fatalf("manifest not refreshed after delete: %#v", skill.FileRefs)
	}
	if err := s.DeleteSkillFiles("mut-skill"); err != nil {
		t.Fatal(err)
	}
}

func TestSkillFilesRejectInvalidPathsAndOversize(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	putTestSkill(t, s, "guard-skill")

	for _, input := range []SkillFileInput{
		{Path: "../escape", Content: []byte("x")},
		{Path: "/abs", Content: []byte("x")},
		{Path: "ok.txt", Content: make([]byte, domain.SkillFileMaxBytes+1)},
	} {
		if err := s.PutSkillFiles("guard-skill", []SkillFileInput{input}); err == nil {
			t.Fatalf("expected rejection for %s", input.Path)
		}
	}
	// Nothing may be written for a failed batch.
	if refs := s.SkillFileRefs("guard-skill"); len(refs) != 0 {
		t.Fatalf("partial write leaked: %#v", refs)
	}
	// Unknown skill is rejected.
	if err := s.PutSkillFiles("missing", []SkillFileInput{{Path: "a", Content: []byte("x")}}); err == nil {
		t.Fatal("expected missing skill rejection")
	}
}

func TestSkillFileModeNormalization(t *testing.T) {
	if got := domain.NormalizeSkillFileMode(0); got != 0o644 {
		t.Fatalf("zero mode should default to 0644, got %o", got)
	}
	if got := domain.NormalizeSkillFileMode(0o1777); got != 0o777 { // setuid bits outside 0777 are masked
		t.Fatalf("unexpected mask result: %o", got)
	}
	if got := domain.NormalizeSkillFileMode(0o755); got != 0o755 {
		t.Fatalf("unexpected mode: %o", got)
	}
}

func TestReplaceSkillFileWhenCurrent(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	// Emulate a case-insensitive storage lookup using the local SQLite store.
	if err := s.DB.Exec("ALTER TABLE skill_files RENAME TO original_skill_files").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec(`CREATE TABLE skill_files (
		skill_id TEXT, path TEXT COLLATE NOCASE, content BLOB, size INTEGER,
		sha256 TEXT, unix_mode INTEGER, updated_at DATETIME, PRIMARY KEY (skill_id, path)
	)`).Error; err != nil {
		t.Fatal(err)
	}
	const id = "replace-skill"
	const path = "scripts/Run.sh"
	putTestSkill(t, s, id)
	if err := s.PutSkillFiles(id, []SkillFileInput{
		{Path: path, Content: []byte("old"), Mode: 0o751},
		{Path: "keep.txt", Content: []byte("keep")},
	}); err != nil {
		t.Fatal(err)
	}
	before, _ := s.Skill(id)
	oldRef := before.FileRefs[1]
	for _, tc := range []struct {
		name, path, sha string
		want            error
	}{
		{"wrong SHA", path, "stale", ErrSkillFilePrecondition},
		{"missing", "missing.txt", oldRef.SHA256, ErrSkillFilePrecondition},
		{"collation alias", "scripts/run.sh", oldRef.SHA256, ErrSkillFilePrecondition},
		{"invalid path", "../Run.sh", oldRef.SHA256, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.ReplaceSkillFileWhenCurrent(before, tc.path, tc.sha, nil)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("replacement error = %v, want %v", err, tc.want)
			}
		})
	}

	content := []byte{0, 0xff, 1, 2}
	saved, err := s.ReplaceSkillFileWhenCurrent(before, path, oldRef.SHA256, content)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.Skill(id)
	if !reflect.DeepEqual(saved, after) {
		t.Fatalf("transaction snapshot differs from saved definition")
	}
	wantRefs := []domain.SkillFileRef{before.FileRefs[0], {
		Path: path, Size: int64(len(content)), Mode: oldRef.Mode,
		SHA256: fmt.Sprintf("%x", sha256.Sum256(content)), UpdatedAt: after.UpdatedAt,
	}}
	if !after.UpdatedAt.After(before.UpdatedAt) || !reflect.DeepEqual(after.FileRefs, wantRefs) ||
		!reflect.DeepEqual(s.SkillFileRefs(id), wantRefs) {
		t.Fatalf("replacement manifest = %#v, want %#v", after.FileRefs, wantRefs)
	}
	wantContents := map[string][]byte{path: content, "keep.txt": []byte("keep")}
	if got := s.SkillFileContents(id); !reflect.DeepEqual(got, wantContents) {
		t.Fatalf("contents = %v, want %v", got, wantContents)
	}
	// A matching file SHA alone cannot authorize a write against a stale skill.
	if _, err := s.ReplaceSkillFileWhenCurrent(before, path, wantRefs[1].SHA256, nil); !errors.Is(err, ErrSkillChanged) {
		t.Fatalf("stale snapshot error = %v", err)
	}
	after.Source = &domain.SkillSource{Provider: "skillhub"}
	if err := s.PutSkill(after); err != nil {
		t.Fatal(err)
	}
	sourced, _ := s.Skill(id)
	if _, err := s.ReplaceSkillFileWhenCurrent(sourced, path, wantRefs[1].SHA256, nil); !errors.Is(err, ErrSkillChanged) {
		t.Fatalf("sourced skill error = %v", err)
	}
}

func TestReplaceSkillFileWhenCurrentSizeLimits(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	const id = "replace-limit"
	if err := s.PutSkill(domain.SkillDefinition{ID: id, Name: id, Content: "body", Files: map[string]string{"notes": "é"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSkillFiles(id, []SkillFileInput{{Path: "file", Content: []byte("x")}}); err != nil {
		t.Fatal(err)
	}
	// Set up the stored size budget without allocating 64 MiB of blobs.
	if err := s.DB.Create(&skillFileRow{SkillID: id, Path: "other", Size: domain.SkillTotalMaxBytes - 8}).Error; err != nil {
		t.Fatal(err)
	}
	before, _ := s.Skill(id)
	sha := before.FileRefs[0].SHA256
	for _, size := range []int64{domain.SkillFileMaxBytes + 1, 3} {
		if _, err := s.ReplaceSkillFileWhenCurrent(before, "file", sha, make([]byte, size)); !errors.Is(err, ErrSkillFileTooLarge) {
			t.Fatalf("replacement of %d bytes error = %v", size, err)
		}
	}
	after, _ := s.Skill(id)
	if got, ok := s.SkillFileContent(id, "file"); !ok || string(got) != "x" || !reflect.DeepEqual(before, after) {
		t.Fatalf("oversize replacement changed stored content or snapshot")
	}
	// The old row's size is subtracted before checking the inclusive limit.
	if _, err := s.ReplaceSkillFileWhenCurrent(before, "file", sha, []byte("xx")); err != nil {
		t.Fatal(err)
	}
}

// Two distinct writes based on the same snapshot cannot both commit.
func TestReplaceSkillFileWhenCurrentConcurrentWriters(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	const id = "cas-concurrent"
	const file = "docs/reference.md"
	putTestSkill(t, s, id)
	if err := s.PutSkillFiles(id, []SkillFileInput{{Path: file, Content: []byte("original"), Mode: 0751}, {Path: "keep.txt", Content: []byte("sibling")}}); err != nil {
		t.Fatal(err)
	}
	before, ok := s.Skill(id)
	if !ok {
		t.Fatal("missing skill")
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("original")))
	type outcome struct {
		content string
		err     error
	}
	ready := make(chan struct{}, 2)
	start := make(chan struct{})
	results := make(chan outcome, 2)
	for _, value := range []string{"writer-one", "writer-two"} {
		go func(value string) {
			ready <- struct{}{}
			<-start
			_, err := s.ReplaceSkillFileWhenCurrent(before, file, digest, []byte(value))
			results <- outcome{value, err}
		}(value)
	}
	<-ready
	<-ready
	close(start)
	success, conflict := 0, 0
	var winner string
	for i := 0; i < 2; i++ {
		result := <-results
		switch {
		case result.err == nil:
			success++
			winner = result.content
		case errors.Is(result.err, ErrSkillChanged) || errors.Is(result.err, ErrSkillFilePrecondition):
			conflict++
		default:
			t.Fatalf("unexpected error: %v", result.err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("success=%d conflict=%d", success, conflict)
	}
	stored, ok := s.Skill(id)
	if !ok {
		t.Fatal("missing committed skill")
	}
	if got := s.SkillFileContents(id); string(got[file]) != winner || string(got["keep.txt"]) != "sibling" {
		t.Fatalf("unexpected bytes: %v", got)
	}
	refs := s.SkillFileRefs(id)
	if !reflect.DeepEqual(stored.FileRefs, refs) || len(refs) != 2 || refs[0].Path != file || refs[0].Mode != 0751 || refs[0].Size != int64(len(winner)) || refs[0].SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(winner))) || !reflect.DeepEqual(refs[1], before.FileRefs[1]) {
		t.Fatalf("unexpected manifest: %#v", refs)
	}
}

// Every signed-user Skill mutation must enforce current membership inside the
// repository transaction, even if an HTTP middleware check was previously OK.
func TestSkillMutationsRecheckProjectWriterInTransaction(t *testing.T) {
	for _, action := range []string{"delete-file", "multipart", "delete-skill", "metadata", "create-empty", "create-file"} {
		for _, access := range []string{"revoked", "viewer"} {
			t.Run(action+"/"+access, func(t *testing.T) {
				s, err := OpenTest()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(s.Close)
				const ownerID, writerID int64 = 813501, 813502
				const projectID, skillID = "repo-acl-project", "repo-acl-skill"
				if err := s.PutProject(domain.Project{
					ID: projectID, Name: "Skill ACL transaction", OwnerID: ownerID,
					Members: []domain.ProjectMember{{UserID: writerID, Role: domain.ProjectRoleMember}},
				}); err != nil {
					t.Fatal(err)
				}
				original := []byte("original file")
				if err := s.PutSkillSnapshot(domain.SkillDefinition{
					ID: skillID, ProjectID: projectID, Name: "Original",
				}, []SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
					t.Fatal(err)
				}
				before, ok := s.Skill(skillID)
				if !ok {
					t.Fatal("missing Skill")
				}
				project, ok := s.Project(projectID)
				if !ok || !project.HasWritableMember(writerID) {
					t.Fatal("test writer should initially be authorized")
				}
				project.Members = []domain.ProjectMember{}
				if access == "viewer" {
					project.Members = []domain.ProjectMember{{UserID: writerID, Role: domain.ProjectRoleViewer}}
				}
				if err := s.PutProject(project); err != nil {
					t.Fatal(err)
				}
				after, ok := s.Project(projectID)
				if !ok || after.HasWritableMember(writerID) {
					t.Fatal("test writer still has write access")
				}
				attempt := func(userID int64) error {
					switch action {
					case "delete-file":
						return s.DeleteSkillFileWhenCurrentForUser(before, "SKILL.md", userID)
					case "multipart":
						return s.PutSkillFilesWhenCurrentForUser(before, []SkillFileInput{{Path: "SKILL.md", Content: []byte("replacement")}}, userID)
					case "delete-skill":
						return s.DeleteSkillWhenCurrentForUser(before, userID)
					case "metadata":
						next := before
						next.Name = "Changed"
						return s.UpdateSkillMetadataForUser(before, next, userID)
					case "create-empty":
						return s.CreateSkillForUser(domain.SkillDefinition{
							ID: skillID + "-new", ProjectID: projectID, Name: "New",
						}, userID)
					case "create-file":
						return s.CreateSkillForUser(domain.SkillDefinition{
							ID: skillID + "-new", ProjectID: projectID, Name: "New", Content: "# new",
						}, userID)
					}
					t.Fatalf("unexpected action %q", action)
					return nil
				}
				if err := attempt(writerID); !errors.Is(err, ErrSkillFileAccessDenied) {
					t.Fatalf("non-writer %s %s = %v, want ErrSkillFileAccessDenied", access, action, err)
				}
				skill, ok := s.Skill(skillID)
				if !ok || skill.Name != "Original" {
					t.Fatal("denied mutation changed or removed Skill")
				}
				if content, ok := s.SkillFileContent(skillID, "SKILL.md"); !ok || string(content) != string(original) {
					t.Fatalf("denied mutation changed SKILL.md: exists=%v content=%q", ok, content)
				}
				if _, ok := s.Skill(skillID + "-new"); ok {
					t.Fatal("denied mutation created a new Skill")
				}
				if err := attempt(ownerID); err != nil {
					t.Fatalf("owner %s unexpectedly denied: %v", action, err)
				}
				if action == "create-empty" || action == "create-file" {
					if _, ok := s.Skill(skillID + "-new"); !ok {
						t.Fatal("owner failed to create new Skill")
					}
					if err := attempt(ownerID); !errors.Is(err, ErrSkillExists) {
						t.Fatalf("duplicate owner create = %v, want ErrSkillExists", err)
					}
				}
			})
		}
	}
}
