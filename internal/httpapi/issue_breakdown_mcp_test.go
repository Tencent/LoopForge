package httpapi

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestIssueBreakdownOverMCP(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	repos := putIssueBranchRepositories(t, f.s)[:2]
	branches := map[string]string{repos[0]: "feature/accounts", repos[1]: "feature/profile"}
	call := func(tool string, args map[string]any, status int) json.RawMessage {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPost, "/mcp", map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args},
		}, true)
		var rpc struct {
			Result struct {
				IsError bool `json:"isError"`
				Content struct {
					Status int             `json:"status"`
					Data   json.RawMessage `json:"data"`
				} `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rpc); err != nil || rec.Code != http.StatusOK || rpc.Result.Content.Status != status || rpc.Result.IsError != (status >= 400) {
			t.Fatalf("%s want %d, got %d %s", tool, status, rec.Code, rec.Body.String())
		}
		return rpc.Result.Content.Data
	}
	save := func(title string, fields map[string]any) domain.Issue {
		t.Helper()
		fields["projectId"], fields["title"] = "platform", title
		var issue domain.Issue
		data := call("issues_save", map[string]any{"body": fields}, 200)
		if err := json.Unmarshal(data, &issue); err != nil || issue.ID == "" {
			t.Fatalf("save %s: %s", title, data)
		}
		return issue
	}
	get := func(id string) domain.Issue {
		t.Helper()
		var detail struct {
			Issue domain.Issue `json:"issue"`
		}
		data := call("issues_get", map[string]any{"path": map[string]string{"id": id}}, 200)
		if err := json.Unmarshal(data, &detail); err != nil || detail.Issue.ID != id {
			t.Fatalf("get %s: %s", id, data)
		}
		return detail.Issue
	}
	parent := save("Accounts", map[string]any{})
	db := save("Database", map[string]any{"parentId": parent.ID})
	api := save("API", map[string]any{"parentId": parent.ID, "dependsOn": []string{db.ID}, "autoDispatch": true})
	web := save("Web", map[string]any{"parentId": parent.ID, "dependsOn": []string{api.ID}, "autoDispatch": true})
	deps := []string{api.ID, web.ID}
	integration := save("Integration", map[string]any{"parentId": parent.ID, "dependsOn": deps, "autoDispatch": true, "repositoryIds": repos, "repositoryBranches": branches})
	for _, child := range []domain.Issue{db, api, web, integration} {
		if get(child.ID).ParentID != parent.ID {
			t.Fatalf("missing parent on %s", child.Title)
		}
	}
	if !slices.Equal(get(api.ID).DependsOn, []string{db.ID}) || !slices.Equal(get(web.ID).DependsOn, []string{api.ID}) {
		t.Fatal("incorrect prerequisite chain")
	}
	standalone := get(db.ID)
	standalone.AutoDispatch = true
	if autoDispatchReady(standalone, []domain.Issue{parent, standalone, api, web, integration}) {
		t.Fatal("a child with no prerequisites or children should not start automatically")
	}
	cycle := call("issues_save", map[string]any{"body": map[string]any{"projectId": "platform", "id": db.ID, "title": "Database", "dependsOn": []string{integration.ID}}}, 400)
	if !strings.Contains(string(cycle), "循环") || len(get(db.ID).DependsOn) != 0 {
		t.Fatalf("cycle was not rejected: %s", cycle)
	}
	save("Integration v2", map[string]any{"id": integration.ID})
	edited := get(integration.ID)
	if edited.Title != "Integration v2" || edited.ParentID != parent.ID || !slices.Equal(edited.DependsOn, deps) || !edited.AutoDispatch || !slices.Equal(edited.RepositoryIDs, repos) || !maps.Equal(edited.RepositoryBranches, branches) {
		t.Fatalf("edit lost relations or branches: %+v", edited)
	}
	save(edited.Title, map[string]any{"id": edited.ID, "parentId": "", "dependsOn": []string{}, "autoDispatch": false, "repositoryBranches": map[string]string{}})
	cleared := get(edited.ID)
	if cleared.ParentID != "" || len(cleared.DependsOn) > 0 || cleared.AutoDispatch || len(cleared.RepositoryBranches) > 0 || !slices.Equal(cleared.RepositoryIDs, repos) {
		t.Fatalf("explicit clear: %+v", cleared)
	}
}
