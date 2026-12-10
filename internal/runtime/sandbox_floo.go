package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"agentflow/internal/domain"
)

// Floo sandbox driver: runs commands in an isolated Floo sandbox instead of a
// local process or a Docker container on the executing machine. Floo sandboxes
// are remote code-execution environments reached over the Floo API with a
// Floo API key; a micro-VM is attached only while a command runs, and the
// sandbox keeps its files, environment and id between machines. See
// https://getfloo.com and https://docs.getfloo.com.
//
// The driver speaks the JSON-over-HTTPS shape modeled on the calls the
// official floo-sandbox Python SDK (PyPI, version 0.2.0) makes on its wire
// protocol (create, run, terminate; wire version header "Floo-Sandbox-Wire: 1").
// The exact hosted endpoint paths need verification with a live FLOO_KEY
// before this driver is enabled by default; see the package comment in the
// pull request that introduced it.

const (
	// flooDefaultBaseURL is the public Floo API origin.
	flooDefaultBaseURL = "https://api.getfloo.com"
	// flooWireVersion mirrors WIRE_VERSION in the floo-sandbox Python SDK.
	flooWireVersion = "1"
	// flooRequestTimeout bounds one create/exec/terminate call. Command
	// execution on the service side may run longer; the caller's context is
	// what ultimately cancels a request.
	flooRequestTimeout = 30 * time.Minute
)

type flooSandbox struct {
	id, workspace string
	environment   map[string]string
	baseURL       string
	apiKey        string
	remoteID      string
	client        *http.Client
}

func (s *flooSandbox) ID() string        { return s.id }
func (s *flooSandbox) Workspace() string { return s.workspace }
func (s *flooSandbox) Driver() string    { return domain.SandboxDriverFloo }

// flooConfig resolves the driver settings the same way the other drivers
// resolve theirs: the profile's environment wins, the executing process's
// environment is the fallback. FLOO_KEY is the API key, matching the env var
// name Floo documents for its MCP server and API; FLOO_API_URL overrides the
// API origin for self-hosted or staging deployments.
func flooConfig(profile domain.SandboxProfile) (baseURL, apiKey string) {
	baseURL = flooDefaultBaseURL
	apiKey = os.Getenv("FLOO_KEY")
	if value := strings.TrimSpace(profile.Environment["FLOO_API_URL"]); value != "" {
		baseURL = value
	} else if value := strings.TrimSpace(os.Getenv("FLOO_API_URL")); value != "" {
		baseURL = value
	}
	if value := strings.TrimSpace(profile.Environment["FLOO_KEY"]); value != "" {
		apiKey = value
	}
	return strings.TrimRight(baseURL, "/"), apiKey
}

func createFloo(ctx context.Context, id, workspace string, profile domain.SandboxProfile) (Sandbox, error) {
	baseURL, apiKey := flooConfig(profile)
	if apiKey == "" {
		return nil, fmt.Errorf("Floo sandbox requires a Floo API key: set FLOO_KEY in the sandbox profile environment or on the executing machine")
	}
	sandbox := &flooSandbox{
		id:          id,
		workspace:   workspace,
		environment: profile.Environment,
		baseURL:     baseURL,
		apiKey:      apiKey,
		client:      &http.Client{Timeout: flooRequestTimeout},
	}
	// The profile environment is the sandbox's environment, minus the
	// driver credentials themselves: the key authenticates the API calls and
	// must not be forwarded into the remote environment by default.
	env := make(map[string]string, len(profile.Environment))
	for key, value := range profile.Environment {
		if key == "FLOO_KEY" || key == "FLOO_API_URL" {
			continue
		}
		env[key] = value
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := sandbox.call(ctx, http.MethodPost, "/v1/sandboxes", map[string]any{
		"name": id,
		"env":  env,
	}, &created); err != nil {
		return nil, fmt.Errorf("create Floo sandbox: %w", err)
	}
	if strings.TrimSpace(created.ID) == "" {
		return nil, fmt.Errorf("create Floo sandbox: response carried no sandbox id")
	}
	sandbox.remoteID = created.ID
	return sandbox, nil
}

// Exec runs one command in the remote sandbox and streams its combined output
// to the sink the same way the local and Docker drivers do: process.stdout /
// process.stderr telemetry lines, and the combined output as the return value.
func (s *flooSandbox) Exec(ctx context.Context, command CommandSpec, sink EventSink) (string, error) {
	if len(command.Argv) == 0 {
		return "", fmt.Errorf("empty command")
	}
	if command.NetworkIsolated {
		return "", fmt.Errorf("%w: network-isolated commands are not supported by the Floo sandbox driver", errProcessNotStarted)
	}
	command, err := sandboxCommandEnvironment(ctx, command, s.environment)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errProcessNotStarted, err)
	}
	env := make(map[string]string, len(command.environment))
	for key, value := range command.environment {
		if key == "FLOO_KEY" || key == "FLOO_API_URL" {
			continue
		}
		env[key] = value
	}
	workdir := command.WorkingDir
	var stdin string
	if command.Stdin != nil {
		data, err := io.ReadAll(command.Stdin)
		if err != nil {
			return "", fmt.Errorf("%w: read command stdin: %w", errProcessNotStarted, err)
		}
		stdin = string(data)
	}
	var result struct {
		Stdout   string `json:"stdout"`
		Stderr   string `json:"stderr"`
		ExitCode int    `json:"exit_code"`
	}
	if err := s.call(ctx, http.MethodPost, "/v1/sandboxes/"+s.remoteID+"/exec", map[string]any{
		"args":    command.Argv,
		"workdir": workdir,
		"env":     env,
		"stdin":   stdin,
	}, &result); err != nil {
		return "", fmt.Errorf("%w: Floo sandbox exec: %w", errProcessNotStarted, err)
	}
	emitFlooOutput(sink, "process.stdout", "info", result.Stdout)
	emitFlooOutput(sink, "process.stderr", "error", result.Stderr)
	out := result.Stdout + result.Stderr
	if result.ExitCode != 0 {
		return out, fmt.Errorf("Floo sandbox command exited with code %d", result.ExitCode)
	}
	return out, nil
}

func emitFlooOutput(sink EventSink, name, level, text string) {
	if sink == nil || text == "" {
		return
	}
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		sink(domain.TelemetryEvent{Category: "process", Name: name, Timestamp: time.Now().UTC(), Phase: "progress", Level: level, Message: line})
	}
}

// Close terminates the remote sandbox. The host workspace directory is owned
// by the Manager / runner caller, exactly as with the Docker driver, so only
// the remote side is torn down here.
func (s *flooSandbox) Close(ctx context.Context) error {
	if s.remoteID == "" {
		return nil
	}
	if err := s.call(ctx, http.MethodDelete, "/v1/sandboxes/"+s.remoteID, nil, nil); err != nil {
		return fmt.Errorf("terminate Floo sandbox %s: %w", s.remoteID, err)
	}
	s.remoteID = ""
	return nil
}

// call performs one authenticated JSON request against the Floo API. A nil
// body sends no payload; a nil out discards the response body.
func (s *flooSandbox) call(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Floo-Sandbox-Wire", flooWireVersion)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Floo API %s %s: %s: %s", method, path, resp.Status, strings.TrimSpace(string(data)))
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode Floo API response: %w", err)
		}
	}
	return nil
}
