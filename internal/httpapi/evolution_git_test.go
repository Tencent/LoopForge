package httpapi

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestGitReplayDiagnosticEvidenceScrubsSamples(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	const secret = "fixture-personal-credential"
	if _, err := st.UpdateUserCredentials(1, repo.UserCredentialUpdate{CodeBuddyAPIKey: secret}); err != nil {
		t.Fatal(err)
	}
	h := evolutionHandlers{deps: &deps{repo: st}}
	actor := domain.User{ID: 2, CodexAPIKey: "fixture-actor-secret"}
	source := domain.Run{ID: "test", Input: "Verify invoices " + secret + " " + actor.CodexAPIKey + "\nhttps://example.invalid/secret\nemail@example.invalid\npassword=private-data", ExecutionContext: domain.TelemetryContext{ResponsibleUserID: 1}, Repository: domain.RepositoryContext{RepositoryID: "fixture"}, Telemetry: []domain.TelemetryEvent{{Name: "tool", Message: "unredacted command"}}}
	ev := h.diagnosticEvidence(source, domain.EvoFinding{}, actor)
	if ev.ToolTrace != nil || !strings.Contains(ev.Input, "Verify invoices") {
		t.Fatalf("missing or unsafe evidence %+v", ev)
	}
	for _, v := range []string{"fixture", "example.invalid", "private-data"} {
		if strings.Contains(ev.Input, v) {
			t.Fatal("unredacted diagnostic evidence")
		}
	}
}
