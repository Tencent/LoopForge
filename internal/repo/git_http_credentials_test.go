package repo

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestGitHTTPCredentialSnapshotDiagnostics(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	var logs bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logs)
	if got := st.GitHTTPCredentialSecrets(t.Context(), 1); len(got) != 0 || strings.Contains(logs.String(), "Git HTTP credential snapshot") {
		t.Errorf("no configured credentials should not report a load failure: %q", logs.String())
	}
	cred := domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Host: "private.example.org", Username: "private-user", Platform: domain.GitPlatformGitLab},
		Token:             "private-value",
	}
	if err := st.SaveGitHTTPCredential(1, "", cred); err != nil {
		t.Fatal(err)
	}
	if got := st.GitHTTPCredentialSecrets(t.Context(), 1); len(got) != 1 || strings.Contains(logs.String(), "Git HTTP credential snapshot") {
		t.Errorf("valid credential should resolve without diagnostics: %q", logs.String())
	}
	if err := st.DB.Model(&gitHTTPCredentialRow{}).Where("user_id = ?", 1).Update("token", "").Error; err != nil {
		t.Fatal(err)
	}
	if got := st.GitHTTPCredentialSecrets(t.Context(), 1); len(got) != 0 ||
		!strings.Contains(logs.String(), "reason=none_resolved") || strings.Contains(logs.String(), "private") {
		t.Errorf("expected a redacted snapshot resolution diagnostic, got %q", logs.String())
	}
	logs.Reset()
	if err := st.DB.Migrator().DropTable(&gitHTTPCredentialRow{}); err != nil {
		t.Fatal(err)
	}
	if got := st.GitHTTPCredentialSecrets(t.Context(), 1); len(got) != 0 ||
		!strings.Contains(logs.String(), "reason=list_failed") || strings.Contains(logs.String(), "no such table") {
		t.Errorf("expected a snapshot list diagnostic without the database error, got %q", logs.String())
	}
}
