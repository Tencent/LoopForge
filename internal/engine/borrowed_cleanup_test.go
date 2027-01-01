package engine

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestReleasedBorrowerRetiresSharedContainers(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, mode := range []string{"local", "separate worker", "owner archive", "readmitted", "foreign owner"} {
		t.Run(mode, func(t *testing.T) {
			e, s := retryEngine(t)
			now := time.Now().UTC()
			ec := domain.TelemetryContext{ProjectID: "shared", ExecutionMode: domain.ExecutionModeCloud}
			owner := domain.Run{ID: "owner", Kind: domain.RunKindWorkspace, Status: "waiting", ExecutionContext: ec}
			if mode == "foreign owner" {
				owner.WorkspaceHost, owner.WorkspaceRoot = "other", t.TempDir()
			}
			if err := s.PutRun(owner); err != nil {
				t.Fatal(err)
			}
			ec.WorkspaceRunID, ec.ExecutionPinned = owner.ID, true
			run := stoppedSOPForReclaim(t, s, ec, "waiting", false)
			run.Nodes["work"].ChildRunID = "child"
			ec.ParentRunID = run.ID
			child := domain.Run{ID: "child", Status: "waiting", ExecutionContext: ec,
				Nodes: map[string]*domain.NodeRun{"step": {NodeID: "step", Status: "waiting_approval", ChildRunID: "leaf"}},
			}
			ec.ParentRunID = child.ID
			leaf := domain.Run{ID: "leaf", Status: "waiting", ExecutionContext: ec}
			for _, r := range []domain.Run{run, child, leaf} {
				if err := s.PutRun(r); err != nil {
					t.Fatal(err)
				}
			}
			run = setSOPIdleTime(t, s, run, now.Add(-75*time.Minute))
			envs := map[string]*recordingSandbox{}
			for _, id := range []string{owner.ID, run.ID, child.ID, leaf.ID} {
				envs[id] = &recordingSandbox{workspace: e.RunWorkspace(owner.ID)}
				e.runEnvs[id] = &runEnvironment{sandbox: envs[id]}
			}
			if mode == "local" {
				e.cleanupWorkspace(run, now)
			} else {
				if ok, err := s.ReleaseIdleBorrowedSOPAdmission(run.ID, run.Revision, now); !ok || err != nil {
					t.Fatalf("release: %t, %v", ok, err)
				}
				if mode == "readmitted" {
					run, _ = s.RunState(run.ID)
					run.Status = "running"
					if err := s.PutRun(run); err != nil {
						t.Fatal(err)
					}
				}
				if mode == "owner archive" {
					// A second worker holding a child sandbox must first release
					// its own flock. The owner's lock cannot protect this mount.
					busy, err := e.sandboxes.AcquireRunIn(t.Context(), child.ID, owner.ID,
						domain.SandboxProfile{Driver: "local"}, runtime.SandboxRequirements{}, runtime.RunCredentials{}, runtime.SandboxResources{})
					if err != nil {
						t.Fatal(err)
					}
					delete(e.runEnvs, child.ID)
					delete(envs, child.ID)
					if err := e.reclaimLocalWorkspace(owner, true); !errors.Is(err, repo.ErrWorkspaceInUse) {
						t.Errorf("archive while child locked: %v", err)
					}
					if err := busy.Close(t.Context()); err != nil {
						t.Fatal(err)
					}
					if err := e.reclaimLocalWorkspace(owner, true); err != nil {
						t.Fatal(err)
					}
				} else {
					e.discardIdleRunContainers(t.Context(), now)
				}
			}
			for id, env := range envs {
				want := mode == "owner archive" || id != owner.ID && (mode == "local" || mode == "separate worker")
				if env.closed != want || (e.runEnvs[id] == nil) != want {
					t.Errorf("sandbox %s closed=%t want=%t", id, env.closed, want)
				}
			}
		})
	}
}

func TestIdleSandboxTeardownSerializesApproval(t *testing.T) {
	e, s := retryEngine(t)
	e.executeRuns = false
	r := stoppedSOPForReclaim(t, s, domain.TelemetryContext{}, "waiting", false)
	sb := &recordingSandbox{workspace: e.RunWorkspace(r.ID)}
	e.runEnvs[r.ID] = &runEnvironment{sandbox: sb}
	entered, proceed := make(chan struct{}), make(chan struct{})
	e.WorkspaceActive = func(domain.Run) bool {
		close(entered)
		<-proceed
		return false
	}
	discarded := make(chan bool, 1)
	go func() { discarded <- e.discardIdleRunContainer(t.Context(), r.ID, time.Now().Add(3*time.Hour)) }()
	select {
	case <-entered:
	case <-discarded:
		t.Fatal("teardown skipped")
	case <-time.After(5 * time.Second):
		close(proceed)
		t.Fatal("teardown blocked")
	}
	approved := make(chan error, 1)
	go func() { approved <- e.Approve(r.ID, "work", "") }()
	select {
	case err := <-approved:
		close(proceed)
		<-discarded
		t.Fatalf("approval interleaved with teardown: %v", err)
	case <-time.After(100 * time.Millisecond):
		close(proceed)
	}
	if !<-discarded || !sb.closed {
		t.Error("idle handle survived")
	}
	if err := <-approved; err != nil {
		t.Fatal(err)
	}
	if e.discardIdleRunContainer(t.Context(), r.ID, time.Now().Add(3*time.Hour)) {
		t.Fatal("discarded an approved run")
	}
}

func TestReleasedBorrowerRetiresInheritedContainer(t *testing.T) {
	// Isolate dockerAvailable's once-per-process PATH lookup.
	if os.Getenv("LOOPFORGE_TEST_BORROWED_CONTAINER") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), "LOOPFORGE_TEST_BORROWED_CONTAINER=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("subprocess: %v\n%s", err, out)
		}
		return
	}
	e, s := retryEngine(t)
	now := time.Now().UTC()
	ec := domain.TelemetryContext{ProjectID: "project", ExecutionMode: domain.ExecutionModeCloud}
	owner := domain.Run{ID: "owner", Kind: domain.RunKindWorkspace, Status: "waiting", ExecutionContext: ec}
	if err := s.PutRun(owner); err != nil {
		t.Fatal(err)
	}
	ec.WorkspaceRunID, ec.ExecutionPinned = owner.ID, true
	run := stoppedSOPForReclaim(t, s, ec, "waiting", false)
	run = setSOPIdleTime(t, s, run, now.Add(-75*time.Minute))
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	script := `#!/bin/sh
case "$1" in
ps) echo inherited ;;
inspect) printf '/agentflow-idle-sop\t%s\n' "$MOUNT" ;;
rm) echo "$*" >>"$CALLS" ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CALLS", log)
	t.Setenv("PATH", bin)
	t.Setenv("MOUNT", filepath.Join(t.TempDir(), owner.ID))
	e.cleanupWorkspace(run, now)
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatal("discarded same-named sandbox under another root")
	}
	t.Setenv("MOUNT", e.RunWorkspace(owner.ID))
	e.discardIdleRunContainers(t.Context(), now)
	if calls, err := os.ReadFile(log); err != nil || !strings.Contains(string(calls), "rm -f -v agentflow-idle-sop\n") {
		t.Fatalf("inherited sandbox still mounted: %q, %v", calls, err)
	}
}

func TestBorrowedArchiveWithoutDockerDaemon(t *testing.T) {
	// Isolate the process-wide Docker CLI lookup. A failed inventory must
	// protect possible Docker mounts without blocking a native checkout.
	if os.Getenv("LOOPFORGE_TEST_BORROWED_NO_DAEMON") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), "LOOPFORGE_TEST_BORROWED_NO_DAEMON=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("subprocess: %v\n%s", err, out)
		}
		return
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\necho \"$*\" >> \"$CALLS\"\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, mode := range []string{"native", "passive", "docker", "legacy bound"} {
		t.Run(mode, func(t *testing.T) {
			log := filepath.Join(t.TempDir(), "calls")
			t.Setenv("CALLS", log)
			e, s := retryEngine(t)
			ec := domain.TelemetryContext{ProjectID: "project", ExecutionMode: domain.ExecutionModeCloud}
			owner := domain.Run{ID: "owner", Kind: domain.RunKindWorkspace, Status: "waiting", ExecutionContext: ec}
			if err := s.PutRun(owner); err != nil {
				t.Fatal(err)
			}
			ec.WorkspaceRunID, ec.ExecutionPinned = owner.ID, true
			run := stoppedSOPForReclaim(t, s, ec, "waiting", false)
			if mode == "native" || mode == "docker" {
				run.WorkflowSnapshot.SandboxSnapshot = domain.RunnerSandbox(domain.SandboxProfile{ID: "profile", Driver: mode})
			} else {
				run.WorkflowSnapshot.SandboxSnapshot = nil
			}
			if err := s.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if mode != "passive" {
				if err := s.DB.Table("runs").Where("id = ?", run.ID).Update("workspace_root", e.sandboxes.Root()).Error; err != nil {
					t.Fatal(err)
				}
			}
			now := time.Now().UTC()
			run = setSOPIdleTime(t, s, run, now.Add(-75*time.Minute))
			if ok, err := s.ReleaseIdleBorrowedSOPAdmission(run.ID, run.Revision, now); !ok || err != nil {
				t.Fatalf("release: %t, %v", ok, err)
			}
			err := e.discardBorrowedRunContainers(owner.ID, now)
			calls, _ := os.ReadFile(log)
			if mode == "native" || mode == "passive" {
				if err != nil || len(calls) != 0 {
					t.Fatalf("unexpected Docker dependency: calls=%q, err=%v", calls, err)
				}
			} else if err == nil || !strings.Contains(string(calls), "ps -aq") {
				t.Fatalf("unverified Docker mount: calls=%q, err=%v", calls, err)
			}
		})
	}
}
