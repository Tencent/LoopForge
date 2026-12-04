package httpapi

import (
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// A Claude gateway saved with /v1 is queried using the normalized gateway
// root. Invalidating the raw URL would leave stale model discovery entries.
func TestClaudeGatewayCredentialInvalidationUsesNormalizedDiscoveryKey(t *testing.T) {
	user := domain.User{
		ClaudeCodeAPIKey:  "fixture-cache-token",
		ClaudeCodeBaseURL: "https://gateway.example/anthropic/v1",
	}
	gateway := runtime.ClaudeGatewayBaseURL(user.ClaudeCodeBaseURL)
	if gateway == user.ClaudeCodeBaseURL {
		t.Fatal("fixture must exercise Claude URL normalization")
	}
	protocol := assistantEngineProtocol(user, assistantEngineClaude)
	if assistantEngineAnthropicModels(assistantEngineClaude, protocol) {
		protocol = runtime.AgentCLIProtocolMessages
	}
	key := assistantDiscoveryKey(assistantEngineClaude, protocol, user.ClaudeCodeAPIKey, gateway)
	assistantDiscoveryCache.Store(key, assistantDiscoveryEntry{expires: time.Now().Add(time.Hour)})
	t.Cleanup(func() { assistantDiscoveryCache.Delete(key) })

	invalidateAssistantEngineDiscoveryCache(user)
	if _, cached := assistantDiscoveryCache.Load(key); cached {
		t.Fatal("changing Claude gateway credentials did not invalidate the normalized model discovery cache")
	}
}
