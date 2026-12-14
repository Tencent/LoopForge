package runtime

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestBindCodeBuddyEnterpriseCredentialPreservesSettings(t *testing.T) {
	workspace := t.TempDir()
	dir, err := EnsureControlDirectory(workspace, "config")
	if err != nil {
		t.Fatal(err)
	}
	const original = `{"hooks":{"PreToolUse":[{"matcher":"Bash"}]},"endpoint":"https://old.example","env":{"CODEBUDDY_API_KEY":"old-key","CODEBUDDY_AUTH_TOKEN":"old-token","CODEBUDDY_BASE_URL":"https://old.example","CODEBUDDY_INTERNET_ENVIRONMENT":"internal","EXISTING_SETTING":"keep"}}`
	settings := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(settings, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	// SOP materialization links each Agent to its own managed settings file.
	if err := os.Symlink("config/settings.json", filepath.Join(workspace, ".agentflow", "role-settings.json")); err != nil {
		t.Fatal(err)
	}
	argv := []string{"codebuddy", "-p", "--settings", ".agentflow/role-settings.json", "--", "prompt"}
	credential := CodeBuddyCredential{APIKey: "ck_fixture", BaseURL: "https://enterprise.example/", InternetEnvironment: domain.CodeBuddySelfHosted}
	for _, docker := range []bool{false, true} {
		env := map[string]string{"CODEBUDDY_AUTH_TOKEN": "other-account"}
		bound, err := BindCodeBuddyCredential(argv, env, credential, workspace, "", docker)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(bound[3:], []string{"-p", "--", "prompt"}) {
			t.Fatalf("unexpected CLI arguments: %v", bound)
		}
		path := bound[2]
		if docker {
			relative, ok := strings.CutPrefix(path, "/workspace/")
			if !ok {
				t.Fatalf("settings are not mounted in the container: %s", path)
			}
			path = filepath.Join(workspace, relative)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if string(doc["endpoint"]) != `"https://enterprise.example"` || string(doc["hooks"]) != `{"PreToolUse":[{"matcher":"Bash"}]}` ||
			string(doc["env"]) != `{"CODEBUDDY_INTERNET_ENVIRONMENT":"selfhosted","EXISTING_SETTING":"keep"}` ||
			env["CODEBUDDY_API_KEY"] != credential.APIKey || env["CODEBUDDY_INTERNET_ENVIRONMENT"] != domain.CodeBuddySelfHosted ||
			env["CODEBUDDY_AUTH_TOKEN"] != "" || env["CODEBUDDY_BASE_URL"] != "" || strings.Contains(string(raw), credential.APIKey) {
			t.Fatal("enterprise binding did not preserve hooks or isolate the credential")
		}
	}
	if raw, err := os.ReadFile(settings); err != nil || string(raw) != original {
		t.Fatal("enterprise binding changed the original settings")
	}
	credential.BaseURL = ""
	if _, err := BindCodeBuddyCredential(argv, map[string]string{}, credential, workspace, "", false); !errors.Is(err, domain.ErrCodeBuddyEnterpriseEndpointRequired) {
		t.Fatalf("missing enterprise endpoint returned %v", err)
	}
}
