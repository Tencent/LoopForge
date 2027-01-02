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
		write(`{"decision":"human","reason":"ask","actionRequired":"Choose","answerOptions":["A"," A "]}`)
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

func TestAgentDeadlineSurvivesGateChanges(t *testing.T) {
	for _, grace := range []string{"0", "5s", "unavailable", "touch"} {
		t.Run(grace, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir := t.TempDir()
				delay := grace
				if grace == "unavailable" {
					dir, delay = filepath.Join(dir, "missing"), "1s"
				} else if grace == "touch" {
					delay = "200ms"
				}
				t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", delay)
				t.Setenv(AgentTimeoutEnv, "2s")
				stop := WatchAgentGate(t.Context(), dir, "gate.json")
				for i := range 22 {
					if grace != "unavailable" {
						p := filepath.Join(dir, "gate.json")
						if err := os.WriteFile(p, []byte(`{"decision":"pass","reason":"done"}`), 0600); err != nil {
							t.Fatal(err)
						}
						ts := time.Unix(100+int64(i), 0)
						if err := os.Chtimes(p, ts, ts); err != nil {
							t.Fatal(err)
						}
					}
					time.Sleep(100 * time.Millisecond)
					synctest.Wait()
					select {
					case got := <-stop:
						if grace == "touch" {
							if got.decision != "pass" || i > 3 {
								t.Fatalf("unchanged decision did not settle: %+v", got)
							}
						} else if !IsAgentTimeout(got.Err) || i != 19 {
							t.Fatalf("deadline at tick %d: %+v", i, got)
						}
						return
					default:
					}
				}
				t.Fatal("no stop within the configured limit")
			})
		})
	}
}

func TestPendingAgentStopPreservesDeadlineOnProcessExit(t *testing.T) {
	stop := make(chan AgentStop, 1)
	stop <- AgentStop{Err: ErrAgentTimeout}
	if got := PendingAgentStop(stop); got == nil || !IsAgentTimeout(got.Err) {
		t.Fatalf("lost deadline on exit: %v", got)
	}
	if PendingAgentStop(stop) != nil || PendingAgentStop(nil) != nil {
		t.Fatal("replayed a consumed or disabled deadline")
	}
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
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
				defer cancel()
				sb := &gateExitSandbox{root: t.TempDir(), exit: tc.exit}
				ex := domain.ExecutorDefinition{Kind: AgentCLIOpenCode, Binary: "opencode", Protocol: "stream-json"}
				_, err := NewExecutorRunner().Run(ctx, sb, "qa", ex, domain.AgentDefinition{ID: "reviewer", Name: "Review"}, domain.AgentAssetBundle{}, "check", InvocationOptions{GateResultPath: "gate.json", DisableBrowser: true}, nil)
				if ctx.Err() != nil || !errors.Is(err, tc.want) {
					t.Fatalf("controlled Docker stop = %v, want %v", err, tc.want)
				}
			})
		})
	}
}
