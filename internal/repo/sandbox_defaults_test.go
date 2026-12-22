package repo

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestMySQLReservedSandboxIDUsesCatalogCollation(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	const alias = "genéric-docker"
	if reserved, err := s.IsReservedSandboxID(alias); err != nil || !reserved {
		t.Fatalf("default alias = %t, error = %v", reserved, err)
	}
	if profile, ok := s.Sandbox(alias); !ok || profile.ID != DefaultSandboxProfileID {
		t.Fatalf("default alias did not resolve to the canonical ID: %+v", profile)
	}
	profile := domain.SandboxProfile{ID: alias, Name: "Project alias", ProjectID: "other", Driver: domain.SandboxDriverNative}
	if err := s.PutSandbox(profile); err == nil {
		t.Fatal("a project was allowed to claim the MySQL-equivalent ID")
	}
}

func TestConversationSandboxLegacyDockerfileReference(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	payload := `{"id":"legacy","projectId":"p","driver":"docker","dockerfileId":"old-recipe"}`
	if err := s.DB.Table("sandboxes").Create(map[string]any{"id": "legacy", "name": "Legacy", "payload": payload}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConversationSandbox("p", "legacy"); err == nil || !strings.Contains(err.Error(), "041_native_sandbox_inline_assets.sql") {
		t.Fatalf("expected a migration hint, got %v", err)
	}
	if _, err := s.ConversationSandbox("other", "legacy"); err == nil || strings.Contains(err.Error(), "041") {
		t.Fatalf("another project must not see sandbox details, got %v", err)
	}
}

func TestDefaultSandboxWithoutSeedDoesNotWriteRows(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.DB.Exec("DELETE FROM sandboxes").Error; err != nil {
		t.Fatal(err)
	}
	profile, ok := s.Sandbox(DefaultSandboxProfileID)
	if !ok || profile.ID != GenericDockerSandboxID || profile.Driver != domain.SandboxDriverDocker || !profile.Shared {
		t.Fatalf("missing shared default: %+v, found=%v", profile, ok)
	}
	profiles := s.Sandboxes()
	if len(profiles) != 1 || !reflect.DeepEqual(profiles[0], profile) {
		t.Fatalf("list and lookup disagree: %+v / %+v", profiles, profile)
	}
	var count int64
	if err := s.DB.Table("sandboxes").Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("default lookup wrote catalog data: rows=%d, err=%v", count, err)
	}
	if _, ok := s.Sandbox("not-configured"); ok {
		t.Fatal("an unknown sandbox must not use the default")
	}
}

func TestStoredDefaultSandboxWinsWithoutDuplicatesAndCannotBeDeleted(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	configured := domain.SandboxProfile{ID: DefaultSandboxProfileID, Name: "Operator configured", ProjectID: "platform", Shared: true, Driver: "native", Environment: map[string]string{"PRESERVE": "yes"}}
	if err := s.PutSandbox(configured); err != nil {
		t.Fatal(err)
	}
	profile, ok := s.Sandbox(configured.ID)
	if !ok || !reflect.DeepEqual(profile, configured) {
		t.Fatalf("operator configuration changed: %+v", profile)
	}
	count := 0
	for _, candidate := range s.Sandboxes() {
		if candidate.ID == configured.ID {
			count++
			if !reflect.DeepEqual(candidate, configured) {
				t.Fatalf("list replaced operator configuration: %+v", candidate)
			}
		}
	}
	if count != 1 {
		t.Fatalf("default appears %d times", count)
	}
	if err := s.DeleteSandbox(configured.ID); err == nil || !strings.Contains(err.Error(), "不能删除") {
		t.Fatalf("default deletion must be explicit: %v", err)
	}
	profile, _ = s.Sandbox(configured.ID)
	if !reflect.DeepEqual(profile, configured) {
		t.Fatal("rejected deletion changed the configured execution policy")
	}
}

func TestDefaultSandboxDoesNotMaskCorruptConfigurationOrDatabaseFailure(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.DB.Table("sandboxes").Where("id = ?", DefaultSandboxProfileID).Update("payload", `"invalid profile"`).Error; err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Sandbox(DefaultSandboxProfileID); ok {
		t.Fatal("invalid stored configuration must not fall back to the built-in default")
	}
	if err := s.DB.Exec("DELETE FROM sandboxes").Error; err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, ok := s.Sandbox(DefaultSandboxProfileID); ok {
		t.Fatal("database failure must not fall back to the built-in default")
	}
	if profiles := s.Sandboxes(); len(profiles) != 0 {
		t.Fatalf("database failure reported available sandboxes: %+v", profiles)
	}
}

func TestProjectSandboxCannotReplacePlatformDefault(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	configured := domain.SandboxProfile{ID: "GENERIC-DOCKER", Name: "Project sandbox", ProjectID: "other", Driver: domain.SandboxDriverNative}
	if err := s.PutSandbox(configured); err == nil {
		t.Fatal("a project was allowed to claim the default ID")
	}
	// Simulate an existing row on an installation that still needs migration.
	configured.ID, configured.ProjectID = DefaultSandboxProfileID, "platform"
	if err := upsert(s.DB, "sandboxes", map[string]any{"id": configured.ID, "name": configured.Name, "payload": mustJSON(configured)}); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.Sandbox(DefaultSandboxProfileID); !ok || got.Driver != domain.SandboxDriverDocker {
		t.Fatalf("project-owned row replaced the built-in default: %+v", got)
	}
	count := 0
	for _, profile := range s.Sandboxes() {
		if profile.ID == DefaultSandboxProfileID {
			count++
			if profile.Driver != domain.SandboxDriverDocker {
				t.Fatalf("catalog exposed the legacy project row as the default: %+v", profile)
			}
		}
	}
	if count != 1 {
		t.Fatalf("catalog listed %d platform defaults", count)
	}
}

// The public catalog seed stored generic-docker without the shared flag; it is
// still the platform fallback for conversation workspaces in every project.
func TestSeededGenericDockerSandboxIsSharedForConversations(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	seeded := `{"id":"generic-docker","name":"Docker 隔离沙箱","driver":"docker","dockerfile":{"content":"FROM debian"},"readOnlyRootFS":false}`
	if err := s.DB.Table("sandboxes").Where("id = ?", GenericDockerSandboxID).Update("payload", seeded).Error; err != nil {
		t.Fatal(err)
	}
	profile, ok := s.Sandbox(GenericDockerSandboxID)
	if !ok || !profile.Shared {
		t.Fatalf("seeded generic-docker is not shared: %+v", profile)
	}
	if got, err := s.ResolveConversationSandbox("any-project", ""); err != nil || got.ID != GenericDockerSandboxID {
		t.Fatalf("default conversation sandbox = %+v, %v", got, err)
	}
	found := false
	for _, candidate := range s.ConversationSandboxes("any-project") {
		found = found || candidate.ID == GenericDockerSandboxID
	}
	if !found {
		t.Fatal("generic-docker missing from the project's conversation sandboxes")
	}
}

// Conversation workspaces run in Docker, in the execution machine's native
// lightweight sandbox, or on the machine a local sandbox is bound to. A stored
// local row that lost its binding is refused instead of running unbound.
func TestConversationSandboxAcceptsDockerNativeAndBoundLocal(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, profile := range []domain.SandboxProfile{
		{ID: "cs-native", Name: "Native", ProjectID: "p", Driver: domain.SandboxDriverNative},
		{ID: "cs-bwrap", Name: "Bwrap", ProjectID: "p", Driver: domain.SandboxDriverBwrap},
		{ID: "cs-other", Name: "Other", ProjectID: "q", Driver: domain.SandboxDriverNative},
	} {
		if err := s.PutSandbox(profile); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DB.Table("sandboxes").Create(map[string]any{"id": "cs-legacy", "name": "Legacy", "payload": `{"id":"cs-legacy","name":"Legacy","projectId":"p","driver":"local","runnerId":"runner-1"}`}).Error; err != nil {
		t.Fatal(err)
	}
	for id, ok := range map[string]bool{"cs-native": true, "cs-bwrap": true, GenericDockerSandboxID: true, "cs-legacy": true, "cs-other": false} {
		if _, err := s.ConversationSandbox("p", id); (err == nil) != ok {
			t.Fatalf("ConversationSandbox(%s) err=%v, want ok=%v", id, err, ok)
		}
	}
	listed := map[string]bool{}
	for _, profile := range s.ConversationSandboxes("p") {
		listed[profile.ID] = true
	}
	if !listed["cs-native"] || !listed["cs-legacy"] || listed["cs-other"] {
		t.Fatalf("conversation sandboxes = %v", listed)
	}
	if legacy, ok := s.Sandbox("cs-legacy"); !ok || legacy.Driver != domain.SandboxDriverNative {
		t.Fatalf("an unmigrated local sandbox reads as native: %+v", legacy)
	}
}

func TestWorkflowSandboxFallsBackFromLegacyLocalOnlyWhenRowMissing(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	// Without a "local" row, strict catalog lookup still rejects "local", while
	// workflow execution lookup falls back to DefaultSandboxProfileID.
	if _, ok := s.Sandbox("local"); ok {
		t.Fatal("strict Sandbox(\"local\") must stay false without a stored row")
	}
	for _, legacyID := range []string{"local", "LOCAL", " local "} {
		profile, ok := s.WorkflowSandbox(legacyID)
		if !ok || profile.ID != DefaultSandboxProfileID {
			t.Fatalf("WorkflowSandbox(%q) = %+v, ok=%v; want %s", legacyID, profile, ok, DefaultSandboxProfileID)
		}
	}
	if _, ok := s.WorkflowSandbox("missing-sandbox"); ok {
		t.Fatal("unknown sandbox must not fall back to the default")
	}
	for _, blank := range []string{"", "  "} {
		if _, ok := s.WorkflowSandbox(blank); ok {
			t.Fatalf("WorkflowSandbox(%q) must not fall back to the default", blank)
		}
	}

	// Trimmed lookup resolves an existing profile.
	if profile, ok := s.Sandbox(" " + TestNativeSandboxID + " "); !ok || profile.ID != TestNativeSandboxID {
		t.Fatalf("Sandbox with whitespace = %+v, ok=%v", profile, ok)
	}
	if profile, ok := s.WorkflowSandbox(" " + TestNativeSandboxID + " "); !ok || profile.ID != TestNativeSandboxID {
		t.Fatalf("WorkflowSandbox with whitespace = %+v, ok=%v", profile, ok)
	}

	// An operator-stored "local" row takes priority over the fallback.
	if err := s.DB.Table("sandboxes").Create(map[string]any{
		"id":      "local",
		"name":    "Custom local",
		"payload": `{"id":"local","name":"Custom local","projectId":"p","driver":"local","environment":{"CUSTOM":"1"}}`,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if profile, ok := s.WorkflowSandbox("local"); !ok || profile.ID != "local" || profile.Driver != domain.SandboxDriverNative || profile.Environment["CUSTOM"] != "1" {
		t.Fatalf("stored local row did not win: %+v, ok=%v", profile, ok)
	}

	// Corrupt "local" row must not be masked by the default fallback.
	if err := s.DB.Table("sandboxes").Where("id = ?", "local").Update("payload", `"corrupt"`).Error; err != nil {
		t.Fatal(err)
	}
	if _, ok := s.WorkflowSandbox("local"); ok {
		t.Fatal("corrupt stored local row must not fall back to the default")
	}

	// Database errors must not be masked either.
	if err := s.DB.Exec("DELETE FROM sandboxes WHERE id = ?", "local").Error; err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, ok := s.WorkflowSandbox("local"); ok {
		t.Fatal("database error must not fall back to the default")
	}
}
