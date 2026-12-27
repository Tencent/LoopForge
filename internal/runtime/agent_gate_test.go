package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"agentflow/internal/domain"
)

func TestAgentGateRequiresFreshValidStableFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "200ms")
		t.Setenv(AgentTimeoutEnv, "0")
		dir := t.TempDir()
		name := filepath.Join(dir, "result.json")
		write := func(value string) {
			t.Helper()
			if err := os.WriteFile(name, []byte(value), 0600); err != nil {
				t.Fatal(err)
			}
		}
		const valid = `{"decision":"pass","reason":"submitted"}`
		write(valid)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		stop := WatchAgentGate(ctx, dir, "result.json")
		if stop == nil || WatchAgentGate(ctx, dir, "../invalid") != nil {
			t.Fatal("unexpected gate path handling")
		}
		expectRunning := func(delay time.Duration) {
			t.Helper()
			time.Sleep(delay)
			synctest.Wait()
			select {
			case reason := <-stop:
				t.Fatalf("premature stop: %+v", reason)
			default:
			}
		}
		expectRunning(time.Second) // the previous invocation left a valid result
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
		external := filepath.Join(t.TempDir(), "gate")
		if err := os.WriteFile(external, []byte(valid), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(external, name); err != nil {
			t.Fatal(err)
		}
		expectRunning(time.Second)
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
		write(`{"decision":"human","reason":"incomplete"}`)
		expectRunning(time.Second)
		write(valid)
		expectRunning(150 * time.Millisecond)
		write("{")
		expectRunning(time.Second)
		write(`{"decision":"fail","reason":"checks failed"}`)
		select {
		case reason := <-stop:
			if reason.Err != nil || reason.decision != "fail" {
				t.Fatalf("wrong decision %+v", reason)
			}
		case <-time.After(time.Second):
			t.Fatal("fresh fail decision did not stop the CLI")
		}
	})
}

func TestAgentTimeoutIsExplicitAndSpecific(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "0")
		t.Setenv(AgentTimeoutEnv, "")
		if WatchAgentGate(t.Context(), dir, "gate.json") != nil {
			t.Fatal("unexpected default wall timeout")
		}
		t.Setenv(AgentTimeoutEnv, "2s")
		stop := WatchAgentGate(t.Context(), dir, "gate.json")
		select {
		case reason := <-stop:
			if !errors.Is(reason.Err, ErrAgentTimeout) || !IsAgentTimeout(errors.New(reason.Err.Error())) || IsAgentTimeout(context.DeadlineExceeded) {
				t.Fatalf("timeout: %+v", reason)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no timeout")
		}
	})
}

func TestAgentGateParserPreservesValidation(t *testing.T) {
	for _, raw := range []string{
		`{"decision":"pass","reason":" "}`,
		`{"decision":"human","reason":"choose"}`,
		`{"decision":"fail","reason":"wrong route","route":"yes"}`,
		`{"decision":"pass","reason":"ok","findings":[{}]}`,
	} {
		if _, err := domain.ParseGateResult([]byte(raw)); err == nil {
			t.Errorf("accepted invalid gate %s", raw)
		}
	}
}

type gateExitSandbox struct {
	root string
	exit string
}

func (s *gateExitSandbox) ID() string                  { return "test-gate-exit" }
func (s *gateExitSandbox) Workspace() string           { return s.root }
func (s *gateExitSandbox) Driver() string              { return domain.SandboxDriverDocker }
func (s *gateExitSandbox) Close(context.Context) error { return nil }
func (s *gateExitSandbox) Exec(ctx context.Context, command CommandSpec, _ EventSink) (string, error) {
	if command.runnerDockerExit == nil {
		return "", errors.New("missing Docker exit acknowledgement")
	}
	if err := os.WriteFile(filepath.Join(s.root, "gate.json"), []byte(`{"decision":"pass","reason":"verified"}`), 0600); err != nil {
		return "", err
	}
	<-ctx.Done()
	*command.runnerDockerExit = s.exit
	return "", ctx.Err()
}

func TestAgentGateControlledStopRequiresDockerExit(t *testing.T) {
	t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "100ms")
	t.Setenv(AgentTimeoutEnv, "0")
	t.Setenv("AGENTFLOW_BROWSER", "off")
	for _, tc := range []struct {
		name, exit string
		want       error
	}{
		{"confirmed", domain.RunnerDockerExitConfirmed, nil},
		{"no supervisor", "", ErrAgentExitUnconfirmed},
		{"stop failed", domain.RunnerDockerExitUnconfirmed, ErrAgentExitUnconfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			sb := &gateExitSandbox{root: t.TempDir(), exit: tc.exit}
			ex := domain.ExecutorDefinition{Kind: AgentCLIOpenCode, Binary: "opencode", Protocol: "stream-json"}
			_, err := NewExecutorRunner().Run(ctx, sb, "qa", ex, domain.AgentDefinition{ID: "reviewer", Name: "Review"}, domain.AgentAssetBundle{}, "check", InvocationOptions{GateResultPath: "gate.json", DisableBrowser: true}, nil)
			if ctx.Err() != nil || !errors.Is(err, tc.want) {
				t.Fatalf("controlled Docker stop = %v, want %v", err, tc.want)
			}
		})
	}
}
