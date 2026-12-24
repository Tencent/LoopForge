package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	flowruntime "agentflow/internal/runtime"
)

func TestExecuteInvocationPreservesSandboxTelemetryEndpoint(t *testing.T) {
	for _, key := range []string{"AGENTFLOW_OTEL_TRACES_ENDPOINT", "AGENTFLOW_OTEL_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"} {
		t.Setenv(key, "")
	}
	const sandboxEndpoint = "http://sandbox-collector.test/v1/traces"
	script := filepath.Join(t.TempDir(), "codebuddy")
	body := "#!/bin/sh\nIFS= read -r line || true\nprintf '{\"type\":\"result\",\"result\":\"%s|%s\"}\\n' \"$OTEL_EXPORTER_OTLP_TRACES_ENDPOINT\" \"$AGENTFLOW_RUN_ID\"\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	d := &Daemon{
		cfg:      Config{ServerURL: server.URL, DefaultWorkspaceRoot: t.TempDir()},
		client:   NewClient(server.URL),
		executor: flowruntime.NewExecutorRunner(),
	}
	profile := domain.SandboxProfile{
		ID:          "sandbox-telemetry",
		Driver:      "local",
		Environment: map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": sandboxEndpoint},
	}
	task := domain.RunnerTask{
		ID: "sandbox-telemetry", RunID: "run-sandbox-telemetry", Provider: "codebuddy",
		Prompt:  "report environment",
		Sandbox: domain.RunnerSandbox(profile),
		Invocation: &domain.RunnerInvocation{
			RunID: "run-sandbox-telemetry", NodeID: "node-env", InvocationID: "inv-env",
			Executor:         domain.ExecutorDefinition{Kind: "codebuddy", Binary: script, Protocol: "stream-json"},
			Agent:            domain.AgentDefinition{ID: "agent", Name: "Agent"},
			CredentialSource: domain.RuntimeAuthPersonal,
			CodeBuddyAPIKey:  "fixture-key",
			DisableBrowser:   true,
		},
	}
	result, _ := d.executeInvocation(context.Background(), task)
	if result.status != domain.RunnerTaskSuccess {
		t.Fatalf("runner task failed: %+v", result)
	}
	if got, want := result.result, sandboxEndpoint+"|run-sandbox-telemetry"; got != want {
		t.Fatalf("child environment = %q, want %q", got, want)
	}
}
