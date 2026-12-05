package runtime

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// A role that names a connection must run with that account, and a name the
// user deleted must stop the run instead of billing the default key.
func TestAgentCLICredentialForNamedConnection(t *testing.T) {
	credentials := RunCredentials{
		AgentCLI: map[string]ProviderCredential{
			AgentCLIOpenCode: {APIKey: "default-key", BaseURL: "https://default.example.com"},
		},
		AgentCLIConnections: AgentCLIConnectionCredentials(domain.User{
			AgentCLIConnections: map[string][]domain.AgentCLIConnection{
				AgentCLIOpenCode: {
					{ID: "single", Name: "single", Default: true, APIKey: "default-key", BaseURL: "https://default.example.com"},
					{ID: "备份 Key", Name: "备份 Key", APIKey: "backup-key", BaseURL: "https://relay.example.com"},
				},
			},
		}),
	}

	cases := []struct {
		name       string
		connection string
		key        string
		baseURL    string
		refusal    string
	}{
		{"default when the role names none", "", "default-key", "https://default.example.com", ""},
		{"the named connection", "备份 Key", "backup-key", "https://relay.example.com", ""},
		{"a name that no longer exists", "已删除", "", "", "连接「已删除」不在你的个人配置里（可能已被删除，也可能属于别人），请重新选择模型或改用你自己的连接"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			command := CommandSpec{Provider: AgentCLIOpenCode, AgentCLI: AgentCLIOptions{Connection: tc.connection}}
			got, err := agentCLICredentialFor(command, credentials)
			if tc.refusal != "" {
				if err == nil || err.Error() != tc.refusal {
					t.Fatalf("refusal = %v, want %q", err, tc.refusal)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.APIKey != tc.key || got.BaseURL != tc.baseURL {
				t.Fatalf("credential = %+v, want key %q base %q", got, tc.key, tc.baseURL)
			}
		})
	}
}

// The index is keyed by name, which is the identity the menus and sessions use.
func TestAgentCLIConnectionCredentialsIndexesByName(t *testing.T) {
	index := AgentCLIConnectionCredentials(domain.User{
		AgentCLIConnections: map[string][]domain.AgentCLIConnection{
			AgentCLIOpenCode: {
				{ID: "legacy-id", Name: "备份 Key", APIKey: "backup-key", BaseURL: "https://relay.example.com"},
				{ID: "only-id", APIKey: "legacy-key"},
			},
			AgentCLIDeepSeek: {},
		},
	})
	if len(index) != 1 {
		t.Fatalf("index = %+v", index)
	}
	if index[AgentCLIOpenCode]["备份 Key"].APIKey != "backup-key" {
		t.Fatalf("named connection missing: %+v", index[AgentCLIOpenCode])
	}
	if index[AgentCLIOpenCode]["only-id"].APIKey != "legacy-key" {
		t.Fatalf("a connection without a name falls back to its id: %+v", index[AgentCLIOpenCode])
	}
	if AgentCLIConnectionCredentials(domain.User{}) != nil {
		t.Fatal("a user without connections must not allocate an index")
	}
}

// The chat path resolves its own connection, so an unnamed command keeps the
// user's default credential untouched.
func TestAgentCLICredentialForLeavesUnnamedCommandsAlone(t *testing.T) {
	credentials := RunCredentials{AgentCLI: map[string]ProviderCredential{
		AgentCLIOpenCode: {APIKey: "chat-key"},
	}}
	got, err := agentCLICredentialFor(CommandSpec{Provider: AgentCLIOpenCode}, credentials)
	if err != nil || got.APIKey != "chat-key" {
		t.Fatalf("credential = %+v err = %v", got, err)
	}
	if strings.Contains(got.APIKey, "backup") {
		t.Fatal("unnamed command must not borrow a connection key")
	}
}
