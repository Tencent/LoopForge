package httpapi

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestIssueTitleLengthLimits(t *testing.T) {
	if issueTitleTooLong(strings.Repeat("标", issueTitleMaxRunes)) {
		t.Fatal("512-character title rejected")
	}
	if !issueTitleTooLong(strings.Repeat("标", issueTitleMaxRunes+1)) {
		t.Fatal("513-character title accepted")
	}
	// The column counts characters, not UTF-8 bytes.
	if issueTitleTooLong(strings.Repeat("a", issueTitleMaxRunes)) {
		t.Fatal("512 ASCII title rejected")
	}
}

func TestRunInputLengthLimits(t *testing.T) {
	if runInputTooLong(strings.Repeat("x", runInputMaxBytes)) {
		t.Fatal("262,144-byte input rejected")
	}
	if !runInputTooLong(strings.Repeat("x", runInputMaxBytes+1)) {
		t.Fatal("262,145-byte input accepted")
	}
}

func TestOverlongIssueTitleIsRejectedBeforeTheDatabase(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	title := strings.Repeat("标", issueTitleMaxRunes+1)
	rec := cvBRequest(t, f, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "platform", "title": title, "description": "body",
	}, true)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("overlong title = %d want 400: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "1406") || strings.Contains(body, "Data too long") {
		t.Fatalf("raw database error leaked: %s", body)
	}
	if !strings.Contains(body, "512") {
		t.Fatalf("limit not explained: %s", body)
	}

	// English callers get the English message.
	req := httptest.NewRequest(http.MethodPost, "/api/issues", strings.NewReader(
		`{"projectId":"platform","title":"`+title+`","description":"body"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", "en-US")
	req = authedRequest(t, req, f.user)
	english := httptest.NewRecorder()
	f.h.ServeHTTP(english, req)
	if english.Code != http.StatusBadRequest || !strings.Contains(english.Body.String(), "Title must be 512") {
		t.Fatalf("english overlong title = %d: %s", english.Code, english.Body.String())
	}

	// A title at the limit still saves.
	ok := cvBRequest(t, f, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "platform", "title": strings.Repeat("标", issueTitleMaxRunes), "description": "body",
	}, true)
	if ok.Code != http.StatusOK {
		t.Fatalf("512-character title = %d want 200: %s", ok.Code, ok.Body.String())
	}
}

func TestOverlongRunInputIsRejectedBeforeTheDatabase(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	rec := cvBRequest(t, f, http.MethodPost, "/api/runs/preflight", map[string]any{
		"workflowId": "missing-workflow", "input": strings.Repeat("x", runInputMaxBytes+1),
	}, true)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("overlong input = %d want 400: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "1406") || strings.Contains(body, "Data too long") {
		t.Fatalf("raw database error leaked: %s", body)
	}
	if !strings.Contains(body, "256 KiB") {
		t.Fatalf("limit not explained: %s", body)
	}
}

// A LOOP dispatch freezes the issue title, description and repository context
// into the run input, which is also stored in runs.input TEXT. A requirement
// longer than that column used to fail after the task was reserved with a raw
// MySQL 1406 error, so dispatch now rejects it with an actionable message.
func TestOverlongDispatchedIssueInputIsRejectedBeforeTheDatabase(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	wf := domain.WorkflowDefinition{ID: "input-limit-dispatch", Name: "Input limit", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "run", Name: "Run", Type: "script", ScriptLanguage: "shell", Script: "echo ok"}}}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	issue := domain.Issue{ID: "input-limit-requirement", Title: "Huge requirement", ProjectID: "platform", Kind: "issue",
		WorkflowID: wf.ID, Description: strings.Repeat("D", runInputMaxBytes)}
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	eng := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	deps := &deps{repo: st, engine: eng, sync: tracker.NewService()}
	_, err = dispatchIssue(deps, dispatchRequest{IssueID: issue.ID, Language: "en"})
	if cvBHTTPStatusRound2(err) != http.StatusBadRequest {
		t.Fatalf("overlong dispatch = %v want 400", err)
	}
	if !strings.Contains(err.Error(), "256 KiB") || strings.Contains(err.Error(), "1406") {
		t.Fatalf("dispatch error = %q", err)
	}
}
