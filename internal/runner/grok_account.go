package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// Grok's official CLI owns authentication and refresh in a dedicated profile.
// The Runner never reads, copies or returns auth.json, tokens or account details.
// This is an owner-requested connectivity probe, not a general agent executor.
func (d *Daemon) grokAccountProbe(ctx context.Context, action string) domain.RunnerWorkspaceResponse {
	if action != "status" && action != "test" && action != "models" {
		return domain.RunnerWorkspaceResponse{Status: 400, Error: "Unsupported Grok probe action"}
	}
	if !d.grokProbeMu.TryLock() {
		return domain.RunnerWorkspaceResponse{Status: 409, Error: "Grok account check is already running"}
	}
	defer d.grokProbeMu.Unlock()
	if d.runnerExecutionActive() {
		return domain.RunnerWorkspaceResponse{Status: 409, Error: "Runner is busy; retry when idle"}
	}
	binary := ""
	for _, rt := range d.currentRuntimes() {
		if rt.Provider == "grok" && slices.Contains(rt.Capabilities, domain.RuntimeCapabilityGrokAccountProbe) && (action != "models" || slices.Contains(rt.Capabilities, domain.RuntimeCapabilityGrokModelCatalog)) {
			binary = rt.BinaryPath
			break
		}
	}
	if binary == "" || !filepath.IsAbs(binary) {
		return domain.RunnerWorkspaceResponse{Status: 404, Error: "Grok Build is not available on this Runner"}
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return domain.RunnerWorkspaceResponse{Status: 409, Error: "Runner home is unavailable"}
	}
	profile := filepath.Join(home, ".loopforge-grok-account")
	result := domain.GrokAccountProbeResult{}
	// A missing profile means the owner has not opted in. Do not silently use
	// the machine's existing Grok account or create a profile from a remote call.
	info, err := os.Lstat(profile)
	if os.IsNotExist(err) {
		return runnerWorkspacePayload(result)
	}
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return domain.RunnerWorkspaceResponse{Status: 409, Error: "Grok account profile must be a private directory"}
	}
	if config, err := os.Lstat(filepath.Join(profile, ".grok")); err == nil && (!config.IsDir() || config.Mode().Perm()&0077 != 0) {
		return domain.RunnerWorkspaceResponse{Status: 409, Error: "Grok configuration must be private"}
	} else if err != nil && !os.IsNotExist(err) {
		return domain.RunnerWorkspaceResponse{Status: 409, Error: "Grok configuration is unavailable"}
	}
	scratch, err := os.MkdirTemp("", "lf-grok-probe-")
	if err != nil {
		return domain.RunnerWorkspaceResponse{Status: 500, Error: "Cannot create probe directory"}
	}
	defer os.RemoveAll(scratch)
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	output, err := runGrokAccountCommand(ctx, binary, profile, scratch, []string{"whoami", "--format", "json"})
	if err != nil {
		return domain.RunnerWorkspaceResponse{Status: 502, Error: "Grok could not check account status; sign in on the Runner and retry"}
	}
	var status struct {
		Authenticated bool `json:"isAuthenticated"`
	}
	if json.Unmarshal(output, &status) != nil {
		return domain.RunnerWorkspaceResponse{Status: 502, Error: "Grok returned an unsupported account-status format"}
	}
	result.Authenticated = status.Authenticated
	if !result.Authenticated || action == "status" {
		return runnerWorkspacePayload(result)
	}
	// Discover the exact account model before invoking the narrow native adapter.
	output, err = runGrokAccountCommand(ctx, binary, profile, scratch, []string{"models"})
	if err != nil {
		return domain.RunnerWorkspaceResponse{Status: 502, Error: "Grok model discovery failed"}
	}
	models, defaultModel := parseGrokAccountModels(output)
	if len(models) == 0 {
		return domain.RunnerWorkspaceResponse{Status: 502, Error: "Grok returned an unsupported model list"}
	}
	if action == "models" {
		result.Models, result.DefaultModel = models, defaultModel
		return runnerWorkspacePayload(result)
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return domain.RunnerWorkspaceResponse{Status: 500, Error: "Cannot allocate Grok session"}
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	session := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	// This remains a fixed owner-requested probe. No remote prompt, tools,
	// workspace, executable arguments, or credential values are accepted.
	verified := false
	err = runtime.RunGrokTextTurn(ctx, binary, runtime.GrokTextTurn{
		Model: defaultModel, SessionID: session, Prompt: "Respond with exactly LOOPFORGE_OK. Do not use tools.",
	}, func(event domain.TelemetryEvent) {
		var frame struct {
			Type, Subtype, Result string
			IsError               bool `json:"is_error"`
		}
		if json.Unmarshal([]byte(event.Message), &frame) == nil && frame.Type == "result" {
			verified = frame.Subtype == "success" && !frame.IsError && strings.TrimSpace(frame.Result) == "LOOPFORGE_OK"
		}
	})
	if err != nil || !verified {
		return domain.RunnerWorkspaceResponse{Status: 502, Error: "Grok model check did not complete; verify account entitlement and CLI compatibility"}
	}
	result.ModelVerified = true
	return runnerWorkspacePayload(result)
}

// The installed CLI exposes a human-readable model list. Accept only the
// explicit list section and bounded model IDs; never forward the raw output,
// account banner, diagnostics or other metadata.
var grokModelIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)

func parseGrokAccountModels(output []byte) ([]string, string) {
	var models []string
	var defaultModel string
	inList := false
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if !inList {
			if value, ok := strings.CutPrefix(line, "Default model: "); ok {
				if !grokModelIDPattern.MatchString(value) {
					return nil, ""
				}
				defaultModel = value
			}
			inList = line == "Available models:"
			continue
		}
		if line == "" {
			continue
		}
		id, ok := strings.CutPrefix(line, "* ")
		if !ok {
			return nil, ""
		}
		id, markedDefault := strings.CutSuffix(id, " (default)")
		if !grokModelIDPattern.MatchString(id) || (markedDefault && id != defaultModel) || slices.Contains(models, id) || len(models) >= 128 {
			return nil, ""
		}
		models = append(models, id)
	}
	if !inList || !slices.Contains(models, defaultModel) {
		return nil, ""
	}
	return models, defaultModel
}

type grokProbeOutput struct{ bytes.Buffer }

func (b *grokProbeOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 256<<10 {
		return 0, errors.New("Grok probe output limit exceeded")
	}
	return b.Buffer.Write(p)
}

func runGrokAccountCommand(ctx context.Context, binary, profile, scratch string, args []string) ([]byte, error) {
	// Use an explicit CLI-owned HOME and a fresh working directory, with no
	// inherited API keys, provider endpoints, host keyring or MCP environment.
	cmd := exec.CommandContext(ctx, binary, append(args, "--leader-socket", filepath.Join(scratch, "leader.sock"))...)
	cmd.Dir = scratch
	cmd.Env = []string{"HOME=" + profile, "GROK_HOME=" + filepath.Join(profile, ".grok"), "PATH=" + os.Getenv("PATH"), "TMPDIR=" + scratch, "LANG=C.UTF-8", "CI=1", "NO_COLOR=1", "GROK_DISABLE_AUTOUPDATER=1"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	var output grokProbeOutput
	cmd.Stdout = &output
	cmd.Stderr = io.Discard
	err := cmd.Run()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if err != nil {
		return nil, fmt.Errorf("Grok CLI probe failed")
	}
	return output.Bytes(), nil
}
