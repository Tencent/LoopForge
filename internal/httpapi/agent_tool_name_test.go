package httpapi

import (
	"testing"
	"time"
)

func TestAgentToolNamesFitModelLimit(t *testing.T) {
	resetAgentToolSessionsForTest()
	gw := &agentToolGateway{}
	for _, mode := range []AgentToolMode{AgentToolAssistant, AgentToolScheduled} {
		session := &AgentToolSession{Mode: mode, ExecMode: assistantExecMode{AutoWrite: true}, ExpiresAt: time.Now().Add(time.Minute), Final: make(chan AgentTerminalResult, 1)}
		upstream := map[string]bool{}
		for _, item := range gw.buildCatalog(nil, session) {
			flat := "mcp__" + agentToolSessionMCPName + "__" + item.Name
			if len(flat) > 64 {
				t.Errorf("%s: flattened tool name %q is %d characters, limit is 64", mode, flat, len(flat))
			}
			if item.Kind != "agentflow" {
				continue
			}
			upstream[item.UpstreamName] = true
			// A call by the advertised name must resolve to the same operation.
			if _, tool, ok := parseNamespacedAgentTool(flat); !ok || tool != item.UpstreamName {
				t.Errorf("%s: %q resolves to %q, want %q", mode, flat, tool, item.UpstreamName)
			}
		}
		for _, name := range []string{"project_business_domain_assign", "project_business_domain_history"} {
			if !upstream[name] {
				t.Errorf("%s: %s missing from catalog", mode, name)
			}
		}
	}
}
