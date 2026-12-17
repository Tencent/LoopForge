package runtime

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// ReclaimOrphanedWorkload stops a run's Docker sandbox while processes of an
// earlier owner still live in it, and reports how many it found (-1 when the
// process table could not be read). Cancelling a node only kills the host-side
// docker exec client, and a worker that dies skips its cleanup entirely, so
// the agent CLI keeps writing the bind-mounted workspace after the workspace
// flock is released. Stopping the container ends its whole PID namespace; the
// workspace and the writable layer stay, and the next exec starts it again.
//
// Call it on a freshly acquired run sandbox, before anything touches the
// workspace. A conversation sandbox must not be fenced: its own native CLI and
// preview services outlive any single handle.
func ReclaimOrphanedWorkload(ctx context.Context, sandbox Sandbox) (int, error) {
	s, ok := unwrapSandbox(sandbox).(*dockerSandbox)
	if !ok {
		return 0, nil
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return 0, nil
	}
	return s.reclaimOrphanedWorkload(ctx)
}

func (s *dockerSandbox) reclaimOrphanedWorkload(ctx context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		// Every exec in the container already belongs to this handle.
		return 0, nil
	}
	out, err := exec.CommandContext(ctx, "docker", "inspect", "--type", "container", "--format", "{{.State.Running}}", s.name).CombinedOutput()
	if dockerObjectGone(string(out), err) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("inspect Docker sandbox state: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if strings.TrimSpace(string(out)) != "true" {
		return 0, nil
	}
	leftovers := -1
	listing, err := exec.CommandContext(ctx, "docker", "exec", "--workdir", "/", s.name, "sh", "-c", dockerProcessListing).Output()
	if err == nil {
		leftovers, err = countLeftoverProcesses(string(listing))
	}
	if err == nil && leftovers == 0 {
		return 0, nil
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	// An unreadable process table counts as leftovers: stopping an idle
	// container only costs a restart, missing a live CLI costs the workspace.
	if err != nil {
		leftovers = -1
	}
	out, err = exec.CommandContext(ctx, "docker", "stop", "-t", "0", s.name).CombinedOutput()
	if err != nil && !dockerObjectGone(string(out), err) {
		return leftovers, fmt.Errorf("停止仍有遗留进程的 Docker 沙箱 %s 失败: %w: %s", s.name, err, strings.TrimSpace(string(out)))
	}
	return leftovers, nil
}

// dockerProcessListing prints the listing shell's own PID, then "pid ppid
// starttime" for every process in the container. It needs only a POSIX sh.
const dockerProcessListing = `printf 'self %s\n' "$$"
for d in /proc/[0-9]*; do
  set -f
  IFS= read -r s 2>/dev/null < "$d/stat" || continue
  s=${s##*) }
  set -- $s
  printf '%s %s %s\n' "${d#/proc/}" "$2" "${20}"
done`

// countLeftoverProcesses counts processes outside the container's own init
// chain. docker run --init makes PID 1 tini, whose first child is the
// keep-alive command; both start with the container and stay. docker exec
// sessions have no parent in the namespace, and anything they leave behind is
// reparented to PID 1 after the keep-alive command started, so both count.
func countLeftoverProcesses(listing string) (int, error) {
	type process struct {
		ppid  int
		start uint64
	}
	self := 0
	processes := map[int]process{}
	for _, line := range strings.Split(listing, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "self" && len(fields) == 2 {
			pid, err := strconv.Atoi(fields[1])
			if err != nil {
				return 0, fmt.Errorf("parse container process listing: %q", line)
			}
			self = pid
			continue
		}
		if len(fields) != 3 {
			return 0, fmt.Errorf("parse container process listing: %q", line)
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		start, err3 := strconv.ParseUint(fields[2], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil {
			return 0, fmt.Errorf("parse container process listing: %q", line)
		}
		processes[pid] = process{ppid: ppid, start: start}
	}
	if self == 0 {
		return 0, fmt.Errorf("container process listing has no listing shell")
	}
	if _, ok := processes[1]; !ok {
		return 0, fmt.Errorf("container process listing has no PID 1")
	}
	children := map[int][]int{}
	for pid, p := range processes {
		children[p.ppid] = append(children[p.ppid], pid)
	}
	subtree := func(root int, into map[int]bool) {
		stack := []int{root}
		for len(stack) > 0 {
			pid := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if into[pid] {
				continue
			}
			into[pid] = true
			stack = append(stack, children[pid]...)
		}
	}
	ignored := map[int]bool{}
	subtree(self, ignored)
	ignored[1] = true
	keepAlive := 0
	for _, pid := range children[1] {
		if ignored[pid] {
			continue
		}
		if keepAlive == 0 || processes[pid].start < processes[keepAlive].start ||
			processes[pid].start == processes[keepAlive].start && pid < keepAlive {
			keepAlive = pid
		}
	}
	if keepAlive != 0 {
		subtree(keepAlive, ignored)
	}
	leftovers := 0
	for pid := range processes {
		if !ignored[pid] {
			leftovers++
		}
	}
	return leftovers, nil
}
