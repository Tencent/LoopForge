package runner

import (
	"context"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func (d *Daemon) resourceRoots() runtime.ResourceRoots {
	r := runtime.ResourceRoots{RunnerBase: d.workspaceBase}
	add := func(base string) {
		if base == "" {
			return
		}
		root := filepath.Join(base, "runs")
		if !slices.Contains(r.Roots, root) {
			r.Roots = append(r.Roots, root)
		}
	}
	if b := d.workspaceRoots; b != nil {
		b.mu.RLock()
		defer b.mu.RUnlock()
		add(b.current)
		add(b.legacy)
		for _, base := range b.bindings {
			add(base)
		}
	} else {
		add(d.cfg.DefaultWorkspaceRoot)
	}
	return r
}

// Match runSandboxKey exactly. An ID can itself contain hyphens. A child
// sharing run-a's checkout must not pass a prefix check for run-a-child.
var resourceContainerName = regexp.MustCompile("^agentflow-rt-run-(run-[a-zA-Z0-9_-]+)-[0-9a-f]{12}(-browser|-scripts)?$")

func (d *Daemon) annotateResources(w *domain.WorkspaceUsage) {
	d.runSandboxMu.Lock()
	defer d.runSandboxMu.Unlock()
	for _, entry := range d.runSandboxes {
		if entry.runID != w.RunID {
			continue
		}
		if entry.active > 0 || entry.closing != nil {
			w.Busy = true
		}
		if !entry.lastUsed.IsZero() && (w.LastUsed == nil || entry.lastUsed.After(*w.LastUsed)) {
			used := entry.lastUsed
			w.LastUsed = &used
		}
	}
	// Child workflows can have their own handle over a parent's bind. Never
	// evict an unrelated handle using a guessed workspace owner.
	for _, c := range w.Containers {
		if match := resourceContainerName.FindStringSubmatch(c.Name); match == nil || match[1] != w.RunID {
			w.Busy = true
		}
	}
}

func (d *Daemon) handleResources(ctx context.Context, q *domain.ResourceQuery) domain.RunnerWorkspaceResponse {
	if q == nil {
		return domain.RunnerWorkspaceResponse{Status: 400, Error: "invalid resource request"}
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	roots := d.resourceRoots()
	if q.Release == "" {
		if !d.inventoryMu.TryLock() {
			return domain.RunnerWorkspaceResponse{Status: 409, Error: "资源采集中，请稍后重试"}
		}
		defer d.inventoryMu.Unlock()
		snapshot := roots.Inventory(ctx, q.Sizes)
		for i := range snapshot.Workspaces {
			d.annotateResources(&snapshot.Workspaces[i])
		}
		return runnerWorkspacePayload(snapshot)
	}
	conflict := domain.RunnerWorkspaceResponse{Status: http.StatusConflict, Error: "工作区正在使用或容器已变化，请刷新后重试"}
	gate := d.workspaceGate(q.Release)
	if !gate.TryLock() {
		return conflict
	}
	defer gate.Unlock()
	control := d.workspaceGate("resource:" + q.Release)
	if !control.TryLock() {
		return conflict
	}
	defer control.Unlock()
	group, err := roots.CheckGroup(ctx, q.Release, q.IDs)
	if err != nil {
		return conflict
	}
	w := domain.WorkspaceUsage{RunID: q.Release, Containers: group}
	d.annotateResources(&w)
	if w.Busy {
		return conflict
	}
	d.closeRunSandboxes(runtime.WithSelectedContainers(ctx, group), q.Release)
	if err := roots.RemoveRemaining(ctx, q.Release, q.IDs); err != nil {
		return domain.RunnerWorkspaceResponse{Status: 502, Error: "容器回收未完成，请刷新后检查"}
	}
	return runnerWorkspacePayload(true)
}
