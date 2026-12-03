package repo

import (
	"encoding/json"
	"testing"

	"agentflow/internal/domain"
)

func TestDecodeAgentCLIConnectionsReadsSingleCredential(t *testing.T) {
	raw := `{"dsh":{"apiKey":"sk-old","baseUrl":"https://a.example","protocol":"chat"}}`
	conns := decodeAgentCLIConnections(raw)
	list := conns["dsh"]
	if len(list) != 1 {
		t.Fatalf("got %d connections, want 1", len(list))
	}
	if !list[0].Default {
		t.Fatalf("single legacy credential must become the default connection")
	}
	if list[0].APIKey != "sk-old" || list[0].BaseURL != "https://a.example" || list[0].Protocol != "chat" {
		t.Fatalf("credential fields lost: %+v", list[0])
	}
	if list[0].ID == "" {
		t.Fatalf("connection without an id")
	}
}

func TestDecodeAgentCLIConnectionsKeepsListAndDefault(t *testing.T) {
	raw := `{"opencode":{
		"apiKey":"sk-a","baseUrl":"https://a.example",
		"connections":[
			{"id":"oc-1","name":"官方","apiKey":"sk-a","baseUrl":"https://a.example"},
			{"id":"oc-2","name":"备用","apiKey":"sk-b","baseUrl":"https://a.example","default":true}
		]}}`
	list := decodeAgentCLIConnections(raw)["opencode"]
	if len(list) != 2 {
		t.Fatalf("got %d connections, want 2", len(list))
	}
	if list[0].Default || !list[1].Default {
		t.Fatalf("default must stay on the second connection: %+v", list)
	}
	legacy := DefaultAgentCLICredentials(map[string][]domain.AgentCLIConnection{"opencode": list})
	if legacy["opencode"].APIKey != "sk-b" {
		t.Fatalf("legacy view must mirror the default connection, got %q", legacy["opencode"].APIKey)
	}
}

func TestEncodeAgentCLIConnectionsRoundTrip(t *testing.T) {
	conns := map[string][]domain.AgentCLIConnection{
		"kimi": {
			{ID: "kimi-1", Name: "官方", APIKey: "sk-a", BaseURL: "https://a.example"},
			{ID: "kimi-2", Name: "备用", APIKey: "sk-b", BaseURL: "https://a.example", Default: true},
		},
	}
	encoded, ok := encodeAgentCLIConnections(conns, nil).(string)
	if !ok {
		t.Fatalf("encode returned no string")
	}
	// The top-level fields stay readable for a build that only knows the
	// single-credential shape.
	var legacy map[string]domain.AgentCLICredential
	if err := json.Unmarshal([]byte(encoded), &legacy); err != nil {
		t.Fatalf("legacy decode failed: %v", err)
	}
	if legacy["kimi"].APIKey != "sk-b" {
		t.Fatalf("top-level fields must mirror the default connection, got %q", legacy["kimi"].APIKey)
	}
	back := decodeAgentCLIConnections(encoded)["kimi"]
	if len(back) != 2 || !back[1].Default || back[0].Name != "官方" {
		t.Fatalf("round trip changed the list: %+v", back)
	}
}

func TestApplyAgentCLICredentialUpdatesEditsOnlyDefault(t *testing.T) {
	user := domain.User{AgentCLIConnections: map[string][]domain.AgentCLIConnection{
		"pi": {
			{ID: "pi-1", Name: "个人", APIKey: "sk-personal", BaseURL: "https://a.example"},
			{ID: "pi-2", Name: "团队", APIKey: "sk-team", BaseURL: "https://b.example", Default: true},
		},
	}}
	url := "https://c.example"
	err := applyAgentCLICredentialUpdates(&user, map[string]AgentCLICredentialUpdate{
		"pi": {BaseURL: &url},
	})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	list := user.AgentCLIConnections["pi"]
	if len(list) != 2 {
		t.Fatalf("update dropped a connection: %+v", list)
	}
	if list[0].BaseURL != "https://a.example" || list[0].APIKey != "sk-personal" {
		t.Fatalf("non-default connection changed: %+v", list[0])
	}
	if list[1].BaseURL != "https://c.example" || list[1].APIKey != "sk-team" {
		t.Fatalf("default connection not updated: %+v", list[1])
	}
	if user.AgentCLICredentials["pi"].BaseURL != "https://c.example" {
		t.Fatalf("legacy view not refreshed")
	}
}
