package runtime

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestTaskIdentityEnvOverridesProfileAndCommand(t *testing.T) {
	script := domain.RunnerTask{ID: "task-1", RunID: "run-1", NodeID: "node-1"}
	agent := script
	agent.Invocation = &domain.RunnerInvocation{Agent: domain.AgentDefinition{ID: "agent-1"}}
	profile := map[string]string{"AGENTFLOW_RUN_ID": "profile", "AGENTFLOW_AGENT_ID": "profile"}
	for _, tc := range []struct {
		task  domain.RunnerTask
		agent string
	}{{script, ""}, {agent, "agent-1"}} {
		command := CommandSpec{Argv: []string{"true"}, environment: map[string]string{"AGENTFLOW_NODE_ID": "telemetry"}}
		bound, err := sandboxCommandEnvironment(WithTaskIdentityEnv(t.Context(), tc.task), command, profile)
		if err != nil {
			t.Fatal(err)
		}
		// The order docker exec, the network-isolated gate, process and local sandboxes merge in.
		env := map[string]string{}
		for _, line := range appendEnvironment(nil, profile, bound.environment) {
			name, value, _ := strings.Cut(line, "=")
			env[name] = value
		}
		want := map[string]string{"AGENTFLOW_RUN_ID": "run-1", "AGENTFLOW_NODE_ID": "node-1",
			"AGENTFLOW_TASK_ID": "task-1", "AGENTFLOW_AGENT_ID": tc.agent}
		for name, value := range want {
			if got, ok := env[name]; !ok || got != value {
				t.Errorf("agent %q: %s = %q (set %v), want %q", tc.agent, name, got, ok, value)
			}
		}
	}
}

func TestLocalSandboxExecCarriesTaskIdentity(t *testing.T) {
	sb := &localSandbox{workspace: t.TempDir(), environment: map[string]string{"AGENTFLOW_TASK_ID": "profile"}}
	ctx := WithTaskIdentityEnv(t.Context(), domain.RunnerTask{ID: "task-1", RunID: "run-1", NodeID: "node-1"})
	out, err := sb.Exec(ctx, CommandSpec{Argv: []string{"sh", "-c",
		`printf '%s|%s|%s|%s' "$AGENTFLOW_RUN_ID" "$AGENTFLOW_NODE_ID" "$AGENTFLOW_TASK_ID" "${AGENTFLOW_AGENT_ID-unset}"`}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "run-1|node-1|task-1|" {
		t.Fatalf("local sandbox env = %q", out)
	}
}
