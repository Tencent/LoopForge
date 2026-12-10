package httpapi

import (
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// The issues.title column is 512 characters wide. A longer title used to reach
// MySQL and come back as "Data too long for column 'title'" (HTTP 400 but with
// the raw storage error), which is not actionable for API, MCP or sync clients.
func TestIssueTitleLengthIsValidatedBeforeStorage(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	long := strings.Repeat("长", issuesTitleMaxRunes+1)
	requestJSON[map[string]any](t, h, "POST", "/api/issues", map[string]any{
		"projectId": "platform", "title": long,
	}, 400)

	// Exactly at the column limit is still accepted and stored verbatim.
	title := strings.Repeat("题", issuesTitleMaxRunes)
	issue := requestJSON[map[string]any](t, h, "POST", "/api/issues", map[string]any{
		"projectId": "platform", "title": title,
	}, 200)
	if got, _ := issue["title"].(string); got != title {
		t.Fatalf("title was not stored verbatim: got %d runes", len([]rune(got)))
	}

	// An edit that grows the title past the limit is rejected too.
	requestJSON[map[string]any](t, h, "PUT", "/api/issues", map[string]any{
		"id": "iss-long-title", "projectId": "platform", "title": long,
	}, 400)
}
