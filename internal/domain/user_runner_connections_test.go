package domain

import "testing"

func runnerConnectionsUser() User {
	return User{
		AgentCLIConnections: map[string][]AgentCLIConnection{
			"opencode": {
				{ID: "oc-1", Name: "官方", APIKey: "sk-a", BaseURL: "https://a.example"},
				{ID: "oc-2", Name: "备用", APIKey: "sk-b", BaseURL: "https://a.example", Default: true},
			},
		},
		AgentCLICredentials: map[string]AgentCLICredential{
			"opencode": {APIKey: "sk-b", BaseURL: "https://a.example"},
		},
	}
}

func TestWithRunnerConnectionsFollowsTheMachine(t *testing.T) {
	user := runnerConnectionsUser()
	runner := Runner{Runtimes: []RunnerRuntime{{Provider: "opencode", ConnectionID: "oc-1", AuthMode: RuntimeAuthPersonal}}}
	got := user.WithRunnerConnections(runner)
	if got.AgentCLICredentials["opencode"].APIKey != "sk-a" {
		t.Fatalf("machine selection ignored, got %q", got.AgentCLICredentials["opencode"].APIKey)
	}
	if user.AgentCLICredentials["opencode"].APIKey != "sk-b" {
		t.Fatalf("caller's user value was mutated")
	}
}

func TestWithRunnerConnectionsIgnoresLocalLogin(t *testing.T) {
	// Antigravity is the one CLI in the connection list that can also run on
	// the machine's own login; there the selection must not inject a key.
	user := User{
		AgentCLIConnections: map[string][]AgentCLIConnection{
			"agy": {{ID: "agy-1", APIKey: "sk-a", BaseURL: "https://a.example"}},
		},
		AgentCLICredentials: map[string]AgentCLICredential{
			"agy": {APIKey: "sk-default"},
		},
	}
	runner := Runner{Runtimes: []RunnerRuntime{{Provider: "agy", ConnectionID: "agy-1", AuthMode: RuntimeAuthLocal}}}
	got := user.WithRunnerConnections(runner)
	if got.AgentCLICredentials["agy"].APIKey != "sk-default" {
		t.Fatalf("local login must not inject a personal connection, got %q", got.AgentCLICredentials["agy"].APIKey)
	}
}

func TestWithRunnerConnectionsFallsBackOnMissingSelection(t *testing.T) {
	user := runnerConnectionsUser()
	runner := Runner{Runtimes: []RunnerRuntime{{Provider: "opencode", ConnectionID: "oc-gone", AuthMode: RuntimeAuthPersonal}}}
	got := user.WithRunnerConnections(runner)
	if got.AgentCLICredentials["opencode"].APIKey != "sk-b" {
		t.Fatalf("a deleted selection must fall back to the default, got %q", got.AgentCLICredentials["opencode"].APIKey)
	}
}

func TestWithConnectionPicksTheNamedConnection(t *testing.T) {
	user := runnerConnectionsUser()
	got, ok := user.WithConnection("opencode", "oc-1")
	if !ok {
		t.Fatal("a saved connection must resolve")
	}
	if got.AgentCLICredentials["opencode"].APIKey != "sk-a" {
		t.Fatalf("named connection not applied, got %q", got.AgentCLICredentials["opencode"].APIKey)
	}
	if user.AgentCLICredentials["opencode"].APIKey != "sk-b" {
		t.Fatalf("caller's user value was mutated")
	}
}

func TestWithConnectionRefusesAMissingName(t *testing.T) {
	user := runnerConnectionsUser()
	// A name the user no longer owns must not fall back to the default: that
	// would bill an account the request never named.
	if _, ok := user.WithConnection("opencode", "已删除"); ok {
		t.Fatal("a missing connection must report failure")
	}
	if _, ok := user.WithConnection("opencode", ""); !ok {
		t.Fatal("an empty selection must keep the default connection")
	}
	if _, ok := user.WithConnection("dsh", "oc-1"); ok {
		t.Fatal("a name from another CLI must not resolve")
	}
}
