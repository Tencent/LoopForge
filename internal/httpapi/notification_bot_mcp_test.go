package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"agentflow/internal/domain"
)

func TestNotificationBotsListMCPModelAndEffort(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	const projectID = "bot-catalog"
	if err := f.s.PutProject(domain.Project{ID: projectID, Name: "Bot catalog", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	const secret = "test-private-bot-secret"
	for _, bot := range []domain.NotificationBot{
		{ID: "a", BotID: "app-a", Name: "Review", ProjectID: projectID, OwnerID: f.user.ID, Channel: domain.BotChannelWeCom, Model: "codex:gpt-6.1-terra", Effort: "high", Enabled: true, InteractionEnabled: true, Health: "ready", Target: &domain.BotChat{ID: "group-1", Name: "Review group", Type: "group"}},
		{ID: "b", BotID: "app-b", Name: "Default", ProjectID: projectID, OwnerID: f.user.ID, Channel: domain.BotChannelWeCom, Model: "codex:gpt-6.1-terra"},
		{ID: "c", BotID: "app-c", Name: "Other", ProjectID: "platform", OwnerID: f.user.ID, Channel: domain.BotChannelWeCom},
	} {
		if err := f.s.SaveNotificationBot(bot, secret); err != nil {
			t.Fatal(err)
		}
	}
	query := func(tool string, params map[string]string, out any) {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPost, "/mcp", map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": map[string]any{"query": params}},
		}, true)
		if bytes.Contains(rec.Body.Bytes(), []byte(secret)) {
			t.Fatal("Bot credential in MCP response")
		}
		var rpc struct {
			Result struct {
				Content struct {
					Status int             `json:"status"`
					Data   json.RawMessage `json:"data"`
				} `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rpc); err != nil || rec.Code != 200 || rpc.Result.Content.Status != 200 {
			t.Fatalf("%s: %s", tool, rec.Body.String())
		}
		if err := json.Unmarshal(rpc.Result.Content.Data, out); err != nil {
			t.Fatal(err)
		}
	}
	var bots []map[string]any
	query("notification_bots_list", map[string]string{"projectId": projectID}, &bots)
	if len(bots) != 2 {
		t.Fatalf("expected only this project's two Bots, got %d", len(bots))
	}
	byID := map[string]map[string]any{}
	for _, bot := range bots {
		byID[bot["id"].(string)] = bot
	}
	pinned := byID["a"]
	target, _ := pinned["target"].(map[string]any)
	if pinned["model"] != "codex:gpt-6.1-terra" || pinned["effort"] != "high" || pinned["enabled"] != true || pinned["interactionEnabled"] != true || pinned["health"] != "ready" || target["name"] != "Review group" || target["type"] != "group" {
		t.Fatalf("unexpected pinned settings: %v", pinned)
	}
	fallback := byID["b"]
	if fallback["effort"] != nil || fallback["target"] != nil || fallback["enabled"] != false || fallback["interactionEnabled"] != false {
		t.Fatalf("unexpected defaults: %v", fallback)
	}
	var models map[string]executorModelCatalog
	query("executor_models_list", map[string]string{"projectId": projectID, "builtin": "1"}, &models)
	if !slices.ContainsFunc(models["codex"].Models, func(m executorModelInfo) bool {
		return "codex:"+m.ID == pinned["model"] && slices.ContainsFunc(m.Efforts, func(e executorEffortOption) bool { return e.Value == pinned["effort"] })
	}) {
		t.Fatal("Bot model and effort did not match the built-in model catalog")
	}
}
