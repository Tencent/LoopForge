package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestRunnerDiscoveryOverMCP(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "pick", Name: "Pick", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"mac", "private"} {
		r := domain.Runner{ID: id, Name: id, OwnerUserID: f.user.ID, OS: "darwin", RunnerVersion: domain.RunnerVersionConversationCLI, Status: "online", NativeSandboxAvailable: true, RunLimit: 3, MaxConcurrency: 2,
			Runtimes: []domain.RunnerRuntime{{Provider: "codex", BinaryPath: "hidden-path", Status: "online"}}, Labels: []string{"hidden-label"}}
		if err := f.s.PutRunner(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.s.SetRunnerRunLimit("mac", 3); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetRunnerSharedProjects("mac", f.user.ID, []string{project.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetDefaultRunner(f.user.ID, "mac", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRun(domain.Run{ID: "running", Status: "running", ExecutionContext: domain.TelemetryContext{ProjectID: project.ID, ExecutionRunnerID: "mac"}}); err != nil {
		t.Fatal(err)
	}
	list := func(p string, want int) map[string]any {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "runners_list", "arguments": map[string]any{"query": map[string]string{"projectId": p}}}}, true)
		var rpc struct {
			Result struct {
				Content struct {
					Status int
					Data   map[string]any
				} `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rpc); err != nil || rpc.Result.Content.Status != want || strings.Contains(rec.Body.String(), "hidden-") {
			t.Fatalf("discovery %d: %s", want, rec.Body.String())
		}
		return rpc.Result.Content.Data
	}
	got := list(project.ID, 200)
	all := got["runners"].([]any)
	if len(all) != 1 || got["defaultRunnerId"] != "mac" || got["defaultMode"] != "runner" {
		t.Fatalf("selection=%v", got)
	}
	machine := all[0].(map[string]any)
	if machine["id"] != "mac" || machine["nativeSandboxAvailable"] != true || machine["load"].(map[string]any)["runningRuns"] != float64(1) || machine["runLimit"] != float64(3) {
		t.Fatalf("runner=%v", machine)
	}
	if len(list("", 200)["runners"].([]any)) != 2 {
		t.Fatal("missing personal machines")
	}
	if err := f.s.SetProjectRunnerPreference(f.user.ID, project.ID, "", "auto"); err != nil {
		t.Fatal(err)
	}
	if auto := list(project.ID, 200); auto["defaultMode"] != "auto" || auto["defaultRunnerId"] != "" {
		t.Fatalf("auto preference %v", auto)
	}
	list("no-such-project", 403)
	if err := f.s.PutUser(domain.User{LoginName: "outside-project"}); err != nil {
		t.Fatal(err)
	}
	f.user, _ = f.s.UserByLoginName("outside-project")
	list(project.ID, 403)
	if other := list("", 200); len(other["runners"].([]any)) != 0 || other["defaultRunnerId"] != "" {
		t.Fatal("foreign runner exposed")
	}
}
