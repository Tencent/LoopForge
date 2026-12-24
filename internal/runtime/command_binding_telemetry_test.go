package runtime

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestBindTelemetryEnvironmentNilLeavesEnvUntouched(t *testing.T) {
	env := map[string]string{"KEEP": "1"}
	bindTelemetryEnvironment(env, nil, "codebuddy")
	if len(env) != 1 || env["KEEP"] != "1" {
		t.Fatalf("nil telemetry changed env: %#v", env)
	}
}

func TestBindTelemetryEnvironmentSetsCollectorAndRunTags(t *testing.T) {
	t.Setenv("AGENTFLOW_OTEL_TRACES_ENDPOINT", "http://collector.test/v1/traces")
	env := map[string]string{}
	bindTelemetryEnvironment(env, &InvocationOptions{RunID: "run-1", NodeID: "node-a"}, "claude-code")
	want := map[string]string{
		"AGENTFLOW_RUN_ID":                   "run-1",
		"AGENTFLOW_NODE_ID":                  "node-a",
		"CLAUDE_CODE_ENABLE_TELEMETRY":       "1",
		"OTEL_TRACES_EXPORTER":               "otlp",
		"OTEL_EXPORTER_OTLP_PROTOCOL":        "http/protobuf",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://collector.test/v1/traces",
		"OTEL_LOG_TOOL_DETAILS":              "1",
		"OTEL_RESOURCE_ATTRIBUTES":           "agentflow.run_id=run-1,agentflow.node_id=node-a,agentflow.executor_kind=claude-code,service.name=agentflow-claude-code",
	}
	if len(env) != len(want) {
		t.Fatalf("env = %#v, want %#v", env, want)
	}
	for key, value := range want {
		if env[key] != value {
			t.Fatalf("%s = %q, want %q", key, env[key], value)
		}
	}
}

func TestBindCommandAppliesTelemetryEnvironment(t *testing.T) {
	t.Setenv("AGENTFLOW_OTEL_TRACES_ENDPOINT", "http://collector.test/v1/traces")
	workspace := t.TempDir()
	plain, err := bindCommand(t.Context(), &localSandbox{workspace: workspace}, workspace, CommandSpec{Argv: []string{"true"}}, RunCredentials{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := plain.environment["AGENTFLOW_RUN_ID"]; ok {
		t.Fatalf("command without telemetry got telemetry env: %#v", plain.environment)
	}
	traced, err := bindCommand(t.Context(), &localSandbox{workspace: workspace}, workspace, CommandSpec{Argv: []string{"true"}, Telemetry: &InvocationOptions{RunID: "run-2", NodeID: "node-b"}}, RunCredentials{})
	if err != nil {
		t.Fatal(err)
	}
	if traced.environment["AGENTFLOW_RUN_ID"] != "run-2" || traced.environment["AGENTFLOW_NODE_ID"] != "node-b" || traced.environment["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"] != "http://collector.test/v1/traces" {
		t.Fatalf("telemetry env not applied: %#v", traced.environment)
	}
}

func TestRunnerCommandEnvironmentAppliesTelemetryEnvironment(t *testing.T) {
	t.Setenv("AGENTFLOW_OTEL_TRACES_ENDPOINT", "http://collector.test/v1/traces")
	command := CommandSpec{Argv: []string{"true"}, Provider: "codebuddy", Telemetry: &InvocationOptions{RunID: "run-3", NodeID: "node-c"}}
	env := CommandEnvironment(command)
	if env["AGENTFLOW_RUN_ID"] != "run-3" || env["AGENTFLOW_NODE_ID"] != "node-c" ||
		env["CODEBUDDY_CODE_ENABLE_TELEMETRY"] != "1" || env["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"] != "http://collector.test/v1/traces" {
		t.Fatalf("CommandEnvironment missed telemetry: %#v", env)
	}
	if _, ok := command.environment["AGENTFLOW_RUN_ID"]; ok {
		t.Fatalf("CommandEnvironment mutated command: %#v", command.environment)
	}
	withEnv := WithCommandEnvironment(command, map[string]string{"EXTRA": "1"})
	if withEnv.environment["EXTRA"] != "1" || withEnv.environment["AGENTFLOW_RUN_ID"] != "run-3" || withEnv.environment["AGENTFLOW_NODE_ID"] != "node-c" {
		t.Fatalf("WithCommandEnvironment missed telemetry: %#v", withEnv.environment)
	}
}

func TestRunnerTelemetryEnvironmentKeepsExplicitStandardOTLPEndpoint(t *testing.T) {
	t.Setenv("AGENTFLOW_OTEL_TRACES_ENDPOINT", "")
	t.Setenv("AGENTFLOW_OTEL_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "http://runner-collector.test/v1/traces")
	command := CommandSpec{
		Argv:      []string{"sh", "-c", `printf '%s|%s' "$OTEL_EXPORTER_OTLP_TRACES_ENDPOINT" "$AGENTFLOW_RUN_ID"`},
		Provider:  "codebuddy",
		Telemetry: &InvocationOptions{RunID: "run-5", NodeID: "node-e"},
	}
	cmd := exec.Command(command.Argv[0], command.Argv[1:]...)
	cmd.Env = appendEnvironment(os.Environ(), CommandEnvironment(command))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("runner child failed: %v: %s", err, out)
	}
	if got, want := string(out), "http://runner-collector.test/v1/traces|run-5"; got != want {
		t.Fatalf("runner child env = %q, want %q", got, want)
	}
}

func TestRunnerSandboxTelemetryEnvironmentKeepsSandboxEndpoint(t *testing.T) {
	t.Setenv("AGENTFLOW_OTEL_TRACES_ENDPOINT", "")
	t.Setenv("AGENTFLOW_OTEL_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	const sandboxEndpoint = "http://sandbox-collector.test/v1/traces"
	command := CommandSpec{
		Argv:      []string{"sh", "-c", `printf '%s|%s' "$OTEL_EXPORTER_OTLP_TRACES_ENDPOINT" "$AGENTFLOW_RUN_ID"`},
		Provider:  "codebuddy",
		Telemetry: &InvocationOptions{RunID: "run-6", NodeID: "node-f"},
	}
	command = WithCommandEnvironment(command, nil)
	sandboxEnv := map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": sandboxEndpoint}
	env := CommandEnvironmentForSandbox(command, sandboxEnv)
	if _, set := env["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"]; set {
		t.Fatalf("sandbox command env overrode the sandbox endpoint: %#v", env)
	}
	command = WithCommandEnvironment(command, env)
	sandbox := &localSandbox{id: "telemetry-sandbox", workspace: t.TempDir(), environment: sandboxEnv}
	out, err := sandbox.Exec(t.Context(), command, nil)
	if err != nil {
		t.Fatalf("sandbox child failed: %v: %s", err, out)
	}
	if got, want := strings.TrimSpace(string(out)), sandboxEndpoint+"|run-6"; got != want {
		t.Fatalf("sandbox child env = %q, want %q", got, want)
	}
}

func TestPrepareRemoteCodeBuddyKeepsRunIDForRunnerCommands(t *testing.T) {
	t.Setenv("AGENTFLOW_OTEL_TRACES_ENDPOINT", "http://collector.test/v1/traces")
	prepared, err := NewExecutorRunner().PrepareRemote(t.TempDir(), RemoteInvocation{
		InvocationID: "sop-node",
		Executor:     domain.ExecutorDefinition{Kind: "codebuddy", Binary: "codebuddy", Protocol: "stream-json"},
		Agent:        domain.AgentDefinition{ID: "agent", Name: "Agent"},
		Prompt:       "do work",
		Options:      InvocationOptions{RunID: "run-4", NodeID: "node-d"},
	})
	if err != nil {
		t.Fatal(err)
	}
	env := CommandEnvironment(prepared.Command)
	if env["AGENTFLOW_RUN_ID"] != "run-4" || env["AGENTFLOW_NODE_ID"] != "node-d" ||
		env["CODEBUDDY_CODE_ENABLE_TELEMETRY"] != "1" {
		t.Fatalf("prepared runner command missed telemetry: %#v", env)
	}
}
