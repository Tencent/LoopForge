package runtime

import (
	"context"
	"fmt"
	"os"
	goruntime "runtime"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/observability"
)

// OpenRemoteSandbox creates a sandbox at an existing runner task workspace.
// Unlike Manager.AcquireRun it does not choose a control-plane workspace:
// the caller owns the exact path and lifecycle on the execution machine.
func OpenRemoteSandbox(ctx context.Context, id, workspace string, profile domain.SandboxProfile, requirements SandboxRequirements, resources SandboxResources) (Sandbox, error) {
	if strings.TrimSpace(workspace) == "" {
		return nil, fmt.Errorf("runner sandbox workspace is required")
	}
	var err error
	if profile.Driver, err = domain.ResolveSandboxDriver(profile.Driver, goruntime.GOOS); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		return nil, err
	}
	return createDriverSandbox(ctx, "runner sandbox", id, workspace, profile, requirements, resources.Dockerfile)
}

// ExecRunnerCommand waits for process cleanup before returning to the daemon.
// A missing Docker acknowledgement is never inferred from a CLI exit code.
func ExecRunnerCommand(ctx context.Context, sandbox Sandbox, command CommandSpec, sink EventSink) (output, dockerExit string, err error) {
	command.OwnProcessGroup = true
	command.runnerDockerExit = &dockerExit
	output, err = sandbox.Exec(ctx, command, sink)
	return
}

// WithCommandEnvironment adds task-scoped environment values to a prepared
// command without exposing CommandSpec's internal execution fields.
func WithCommandEnvironment(command CommandSpec, values map[string]string) CommandSpec {
	bound := command
	bound.environment = mergeEnvironmentMaps(command.environment, values)
	// Runner commands bypass managedSandbox.Exec, which is where bindCommand
	// normally applies telemetry. Bind it here so prepared commands keep the
	// run/node tags in every execution path.
	bindRunnerTelemetryEnvironment(bound.environment, command)
	return bindRunnerLoginLease(bound)
}

// CommandProjectCredentialEnvironment returns the stdio MCP environment
// values a prepared command resolved from project credentials. Callers that
// spawn the command without a Sandbox.Exec binding layer (runner host path)
// merge them into the process environment; the values are never written to
// argv or configuration files.
func CommandProjectCredentialEnvironment(command CommandSpec) map[string]string {
	return mergeEnvironmentMaps(nil, command.projectCredentialEnv)
}

// CommandEnvironment returns a copy of the closed task-scoped environment for
// runner daemons that spawn a prepared remote command without a Sandbox.Exec
// binding layer.
func CommandEnvironment(command CommandSpec) map[string]string {
	env := mergeEnvironmentMaps(nil, command.environment)
	bindRunnerTelemetryEnvironment(env, command)
	if command.Telemetry != nil && strings.TrimSpace(env["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"]) == "" {
		env["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"] = resolvedTracesEndpoint()
	}
	return env
}

// CommandEnvironmentForSandbox is CommandEnvironment for a command that will
// run inside a sandbox whose profile environment is applied after the command
// environment. An endpoint explicitly configured on the sandbox wins, so the
// default is only added when neither the command nor the sandbox sets one.
func CommandEnvironmentForSandbox(command CommandSpec, sandboxEnvironment map[string]string) map[string]string {
	env := mergeEnvironmentMaps(nil, command.environment)
	bindRunnerTelemetryEnvironment(env, command)
	if command.Telemetry != nil && strings.TrimSpace(env["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"]) == "" &&
		strings.TrimSpace(sandboxEnvironment["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"]) == "" {
		env["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"] = resolvedTracesEndpoint()
	}
	return env
}

// bindRunnerTelemetryEnvironment binds telemetry fields for Runner commands
// while preserving any endpoint already present in env. Endpoint resolution is
// deferred until the sandbox and host environment layers are known.
func bindRunnerTelemetryEnvironment(env map[string]string, command CommandSpec) {
	if command.Telemetry == nil {
		return
	}
	endpoint := strings.TrimSpace(env["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"])
	bindTelemetryFields(env, command.Telemetry, command.Provider)
	if endpoint != "" {
		env["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"] = endpoint
	}
}

func resolvedTracesEndpoint() string {
	if endpoint := runnerExplicitTracesEndpoint(); endpoint != "" {
		return endpoint
	}
	return observability.CollectorTracesURL()
}

// runnerExplicitTracesEndpoint returns the traces endpoint configured on the
// Runner, if any. Precedence: AgentFlow-specific endpoint, explicit standard
// OTLP endpoint inherited by the Runner process, then AGENTFLOW_OTEL_ENDPOINT.
func runnerExplicitTracesEndpoint() string {
	if v := strings.TrimSpace(os.Getenv("AGENTFLOW_OTEL_TRACES_ENDPOINT")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT")); v != "" {
		return v
	}
	if base := strings.TrimSpace(os.Getenv("AGENTFLOW_OTEL_ENDPOINT")); base != "" {
		return strings.TrimRight(base, "/") + "/v1/traces"
	}
	return ""
}

// WithSandboxCredentials binds only explicitly requested command credentials to
// an already-open execution environment. The caller retains sandbox ownership;
// preparation helpers must not Close this wrapper independently of that owner.
func WithSandboxCredentials(sandbox Sandbox, credentials RunCredentials) Sandbox {
	if sandbox == nil {
		return nil
	}
	if managed, ok := sandbox.(*managedSandbox); ok {
		managed.SetCredentials(credentials)
		return managed
	}
	return &managedSandbox{Sandbox: sandbox, workspace: sandbox.Workspace(), credentials: credentials, slots: make(chan struct{}, 1)}
}
