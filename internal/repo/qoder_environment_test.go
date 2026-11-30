package repo

import (
	"testing"

	"agentflow/internal/domain"
)

func TestQoderEnvironmentCredentialUpdate(t *testing.T) {
	user := domain.User{AgentCLICredentials: map[string]domain.AgentCLICredential{
		"qoder": {APIKey: "saved", Models: []domain.CLIModel{{ID: "old"}}},
	}}
	cn := "cn"
	if err := applyAgentCLICredentialUpdates(&user, map[string]AgentCLICredentialUpdate{"qoder": {Environment: &cn}}); err != nil {
		t.Fatal(err)
	}
	got := user.AgentCLICredentials["qoder"]
	if got.Environment != "cn" || got.APIKey != "saved" || len(got.Models) != 0 {
		t.Fatalf("credential: %+v", got)
	}
	invalid := "unexpected"
	if err := applyAgentCLICredentialUpdates(&user, map[string]AgentCLICredentialUpdate{"qoder": {Environment: &invalid}}); err == nil {
		t.Fatal("invalid environment accepted")
	}
	if err := applyAgentCLICredentialUpdates(&user, map[string]AgentCLICredentialUpdate{"qoder": {APIKeyClear: true}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := user.AgentCLICredentials["qoder"]; ok {
		t.Fatal("cleared credential was retained")
	}
}
