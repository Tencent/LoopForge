package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestChatClarifyRejectsForeignProjectRepositoryWithoutBranches(t *testing.T) {
	called := make(chan domain.Issue, 1)
	setClarifyExecForTest(func(_ context.Context, issue domain.Issue, _ chatClarifyRequest, _ func(string, any)) (any, string, map[string]any, error) {
		called <- issue
		return map[string]any{"summary": "ok", "ready": false}, "", nil, nil
	})
	t.Cleanup(func() { setClarifyExecForTest(nil) })
	st, h := clarifyTestServer(t)
	if err := st.PutProject(domain.Project{ID: "clarify-foreign", Name: "Foreign"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRepository(domain.Repository{ID: "clarify-foreign-repo", ProjectID: "clarify-foreign", Name: "Foreign", LocalPath: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	for _, payload := range []map[string]any{
		{"projectId": "platform", "repositoryIds": []string{"clarify-foreign-repo"}, "message": "analyze"},
		{"projectId": "platform", "repositoryId": "clarify-foreign-repo", "message": "analyze"},
		{"projectId": "platform", "repositoryIds": []string{"missing-repository"}, "message": "analyze"},
	} {
		body := requestJSON[map[string]string](t, h, http.MethodPost, "/api/chat-clarify", payload, http.StatusBadRequest)
		if !strings.Contains(body["error"], "repository must belong to issue project") {
			t.Fatalf("payload %v: error = %q", payload, body["error"])
		}
	}
	select {
	case issue := <-called:
		t.Fatalf("clarification ran with a foreign repository: %+v", issue)
	default:
	}
}

func TestExecuteClarifyDoesNotAnalyzeForeignRepository(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	user := domain.User{ID: 891, LoginName: "cvb-cross-repo", ChineseName: "cvb cross", CodeBuddyAPIKey: "cvb-test-key"}
	if err := st.PutUser(user); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("AGENTFLOW_CLARIFY_SESSION_DIR", filepath.Join(root, "sessions"))
	t.Setenv("AGENTFLOW_MANAGED_CLI_ROOT", filepath.Join(root, "missing-inventory"))
	bin := filepath.Join(root, "codebuddy")
	script := "#!/bin/sh\nprintf '%s\\n' '{\"type\":\"result\",\"result\":\"{\\\"summary\\\":\\\"ok\\\",\\\"ready\\\":true,\\\"questions\\\":[]}\"}'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	if err := st.PutProject(domain.Project{ID: "other-project", Name: "Other"}); err != nil {
		t.Fatal(err)
	}
	foreignDir := t.TempDir()
	if err := st.PutRepository(domain.Repository{ID: "clarify-foreign-exec", ProjectID: "other-project", Name: "Foreign", LocalPath: foreignDir}); err != nil {
		t.Fatal(err)
	}
	h := &streamHandlers{deps: &deps{repo: st}}
	issue := domain.Issue{
		ProjectID: "platform", AssigneeUserID: user.ID, Title: "cross", Description: "cross",
		RepositoryIDs: []string{"clarify-foreign-exec"},
	}
	parsed, _, info, err := h.executeClarify(context.Background(), issue, chatClarifyRequest{}, nil)
	if err != nil || parsed == nil {
		t.Fatalf("executeClarify = %#v, %v", parsed, err)
	}
	if info["analyzed"] != false || !strings.Contains(fmt.Sprint(info["reason"]), "不属于当前项目") {
		t.Fatalf("foreign repository was analyzed: %+v", info)
	}
}
