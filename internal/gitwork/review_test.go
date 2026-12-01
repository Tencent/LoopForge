package gitwork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestWorkspaceReviewDiffShowsCommittedChangesAgainstFrozenBaseline(t *testing.T) {
	_, checkout := workBranchFixture(t)
	if err := RecordBaseline(checkout, "main"); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{"code.txt": "committed change\n", "mcporter.json": "local credential fixture\n"} {
		if err := os.WriteFile(filepath.Join(checkout, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	workBranchGit(t, checkout, "add", "code.txt", "mcporter.json")
	workBranchGit(t, checkout, "commit", "-qm", "Deliver code")
	if err := os.WriteFile(filepath.Join(checkout, "code.txt"), []byte("working tree draft\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got := WorkspaceReviewDiff(t.Context(), checkout, []domain.RepositoryContext{
		{Name: "Application"}, {Name: "Outside workspace", WorkspaceDir: "../source"},
	})
	if len(got) != 2 || got[0].Problem != "" || got[1].Problem != "checkout_unavailable" {
		t.Fatalf("unexpected review diff: %+v", got)
	}
	if !strings.Contains(got[0].Diff, "+committed change") ||
		strings.Contains(got[0].Diff, "credential fixture") || strings.Contains(got[0].Diff, "working tree draft") {
		t.Fatalf("review diff compared the wrong content: %q", got[0].Diff)
	}
}
