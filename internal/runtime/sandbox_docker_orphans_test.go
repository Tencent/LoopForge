package runtime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestCountLeftoverProcesses(t *testing.T) {
	t.Parallel()
	// tini (1) -> keep-alive sh (7) -> sleep (8); the listing shell is 40 with
	// a transient child 41.
	const initChain = "1 0 100\n7 1 101\n8 7 101\n40 0 900\n41 40 901\n"
	cases := []struct {
		name    string
		listing string
		want    int
		wantErr bool
	}{
		{name: "only the init chain", listing: "self 40\n" + initChain},
		{name: "agent CLI still attached through docker exec", listing: "self 40\n" + initChain + "20 0 500\n21 20 501\n22 21 502\n", want: 3},
		{name: "tool orphaned to tini after the CLI died", listing: "self 40\n" + initChain + "30 1 600\n", want: 1},
		{name: "orphan started in the same tick as the keep-alive command", listing: "self 40\n" + initChain + "9 1 101\n", want: 1},
		{name: "container without tini", listing: "self 40\n1 0 100\n7 1 100\n40 0 900\n"},
		{name: "no PID 1", listing: "self 40\n7 1 101\n40 0 900\n", wantErr: true},
		{name: "no listing shell", listing: initChain, wantErr: true},
		{name: "garbage", listing: "self 40\n" + initChain + "x y\n", wantErr: true},
	}
	for _, tc := range cases {
		got, err := countLeftoverProcesses(tc.listing)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("%s: leftovers=%d err=%v, want %d (error %v)", tc.name, got, err, tc.want, tc.wantErr)
		}
	}
}

// The listing runs inside arbitrary sandbox images, so it must work with a
// plain POSIX sh (dash here) and describe the real process table.
func TestDockerProcessListingRunsInPOSIXShell(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat("/proc/1/stat"); err != nil {
		t.Skip("no procfs")
	}
	out, err := exec.Command("sh", "-c", dockerProcessListing).Output()
	if err != nil {
		t.Fatalf("listing: %v", err)
	}
	if _, err := countLeftoverProcesses(string(out)); err != nil {
		t.Fatalf("parse listing: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "\n"+strconv.Itoa(os.Getpid())+" ") {
		t.Fatalf("listing misses the test process %d:\n%s", os.Getpid(), out)
	}
}

func installOrphanFakeDocker(t *testing.T, running, listing string, listingFails bool) string {
	t.Helper()
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	fail := "0"
	if listingFails {
		fail = "1"
	}
	script := `#!/bin/sh
printf '%s\n' "$*" >> "` + calls + `"
case "$1" in
  inspect)
    if [ "` + running + `" = gone ]; then echo 'Error: No such object: box' >&2; exit 1; fi
    echo ` + running + `; exit 0 ;;
  exec)
    if [ ` + fail + ` = 1 ]; then echo 'OCI runtime exec failed' >&2; exit 126; fi
    printf '` + strings.ReplaceAll(listing, "\n", `\n`) + `'; exit 0 ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

func dockerCalls(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

func TestReclaimOrphanedWorkloadStopsContainerWithLeftovers(t *testing.T) {
	calls := installOrphanFakeDocker(t, "true", "self 40\n1 0 100\n7 1 101\n8 7 101\n40 0 900\n20 0 500\n21 20 501\n", false)
	sb := &dockerSandbox{id: "run", name: "box", workspace: t.TempDir()}
	got, err := ReclaimOrphanedWorkload(context.Background(), &managedSandbox{Sandbox: sb})
	if err != nil || got != 2 {
		t.Fatalf("leftovers=%d err=%v", got, err)
	}
	if log := dockerCalls(t, calls); !strings.Contains(log, "stop -t 0 box\n") {
		t.Fatalf("container with a live agent was not stopped:\n%s", log)
	}
}

func TestReclaimOrphanedWorkloadLeavesIdleContainerRunning(t *testing.T) {
	calls := installOrphanFakeDocker(t, "true", "self 40\n1 0 100\n7 1 101\n8 7 101\n40 0 900\n", false)
	sb := &dockerSandbox{id: "run", name: "box", workspace: t.TempDir()}
	if got, err := ReclaimOrphanedWorkload(context.Background(), sb); err != nil || got != 0 {
		t.Fatalf("leftovers=%d err=%v", got, err)
	}
	if log := dockerCalls(t, calls); strings.Contains(log, "stop") {
		t.Fatalf("idle container must keep running:\n%s", log)
	}
}

func TestReclaimOrphanedWorkloadStopsContainerItCannotInspect(t *testing.T) {
	calls := installOrphanFakeDocker(t, "true", "", true)
	sb := &dockerSandbox{id: "run", name: "box", workspace: t.TempDir()}
	if got, err := ReclaimOrphanedWorkload(context.Background(), sb); err != nil || got != -1 {
		t.Fatalf("leftovers=%d err=%v", got, err)
	}
	if log := dockerCalls(t, calls); !strings.Contains(log, "stop -t 0 box\n") {
		t.Fatalf("unreadable process table must fence the container:\n%s", log)
	}
}

func TestReclaimOrphanedWorkloadSkipsStoppedOrMissingContainer(t *testing.T) {
	for _, state := range []string{"false", "gone"} {
		calls := installOrphanFakeDocker(t, state, "", false)
		sb := &dockerSandbox{id: "run", name: "box", workspace: t.TempDir()}
		if got, err := ReclaimOrphanedWorkload(context.Background(), sb); err != nil || got != 0 {
			t.Fatalf("%s: leftovers=%d err=%v", state, got, err)
		}
		if log := dockerCalls(t, calls); strings.Contains(log, "exec") || strings.Contains(log, "stop") {
			t.Fatalf("%s: unexpected docker calls:\n%s", state, log)
		}
	}
}

// A handle that already started the container owns every exec in it, such as
// a parallel branch of the same run; it must never be fenced.
func TestReclaimOrphanedWorkloadIgnoresStartedHandle(t *testing.T) {
	calls := installOrphanFakeDocker(t, "true", "self 40\n1 0 100\n7 1 101\n20 0 500\n", false)
	sb := &dockerSandbox{id: "run", name: "box", workspace: t.TempDir(), started: true}
	if got, err := ReclaimOrphanedWorkload(context.Background(), sb); err != nil || got != 0 {
		t.Fatalf("leftovers=%d err=%v", got, err)
	}
	if log := dockerCalls(t, calls); log != "" {
		t.Fatalf("started handle must not call docker:\n%s", log)
	}
}
