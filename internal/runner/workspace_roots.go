package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"agentflow/internal/domain"
)

// Roots and bindings live next to the Runner's identity, outside the checkouts
// that can be reclaimed. An empty binding names the installation's legacy root.
type workspaceRoots struct {
	mu        sync.RWMutex
	dir       string
	legacy    string
	current   string
	cacheRoot string
	bindings  map[string]string
}

type savedWorkspaceRoots struct {
	Legacy  string `json:"legacy"`
	Current string `json:"current"`
}

func loadWorkspaceRoots(startupRoot, statePath string) (*workspaceRoots, error) {
	initial, err := filepath.Abs(startupRoot)
	if err != nil {
		return nil, err
	}
	dir, err := filepath.Abs(statePath + ".workspaces")
	if err != nil {
		return nil, err
	}
	roots := &workspaceRoots{dir: dir, legacy: initial, current: initial, bindings: make(map[string]string)}
	raw, err := os.ReadFile(filepath.Join(dir, "roots.json"))
	if err == nil {
		var saved savedWorkspaceRoots
		if err := json.Unmarshal(raw, &saved); err != nil {
			return nil, err
		}
		if !filepath.IsAbs(saved.Legacy) || !filepath.IsAbs(saved.Current) {
			return nil, errors.New("invalid saved workspace roots")
		}
		roots.legacy, roots.current = saved.Legacy, saved.Current
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	bindingsDir := filepath.Join(dir, "bindings")
	files, err := os.ReadDir(bindingsDir)
	if errors.Is(err, os.ErrNotExist) {
		return roots, nil
	}
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		owner, ok := strings.CutSuffix(file.Name(), ".root")
		if !ok {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(bindingsDir, file.Name()))
		if err != nil {
			return nil, err
		}
		binding := string(raw)
		if !validWorkspaceOwner(owner) || (binding != "" && !filepath.IsAbs(binding)) {
			return nil, fmt.Errorf("invalid workspace binding %q", file.Name())
		}
		roots.bindings[owner] = binding
	}
	return roots, nil
}

// Relative task paths encode the same checkout owner used by workspace requests.
func relativeWorkspaceOwner(workspace string) string {
	relative := filepath.Clean(filepath.FromSlash(strings.TrimSpace(workspace)))
	runs, rest, _ := strings.Cut(filepath.ToSlash(relative), "/")
	owner, _, _ := strings.Cut(rest, "/")
	if runs == "runs" && validWorkspaceOwner(owner) {
		return owner
	}
	return ""
}

func (d *Daemon) workspaceBase(owner string) string {
	roots := d.workspaceRoots
	if roots == nil || owner == "" {
		return d.cfg.DefaultWorkspaceRoot
	}
	roots.mu.RLock()
	defer roots.mu.RUnlock()
	if base := roots.bindings[owner]; base != "" {
		return base
	}
	return roots.legacy
}

func (d *Daemon) bindWorkspace(owner string, allowNewRoot bool) error {
	roots := d.workspaceRoots
	if roots == nil || owner == "" {
		return nil
	}
	roots.mu.Lock()
	defer roots.mu.Unlock()
	if _, bound := roots.bindings[owner]; bound {
		return nil
	}
	binding := ""
	if allowNewRoot && roots.current != roots.legacy {
		// A checkout written by an older Runner has no binding. Preserve it
		// in place. Restores without a binding also use that legacy root.
		if _, err := os.Lstat(filepath.Join(roots.legacy, "runs", owner)); errors.Is(err, os.ErrNotExist) {
			binding = roots.current
		} else if err != nil {
			return err
		}
	}
	if err := writeRunnerStateFile(filepath.Join(roots.dir, "bindings", owner+".root"), []byte(binding)); err != nil {
		return err
	}
	roots.bindings[owner] = binding
	return nil
}

func (d *Daemon) workspaceRootSettings(ctx context.Context, settings *domain.RunnerWorkspaceRootSettings) domain.RunnerWorkspaceResponse {
	roots := d.workspaceRoots
	if roots == nil {
		return domain.RunnerWorkspaceResponse{Status: http.StatusInternalServerError, Error: "Runner 工作区配置不可用"}
	}
	if settings == nil {
		roots.mu.RLock()
		defer roots.mu.RUnlock()
		return runnerWorkspacePayload(domain.RunnerWorkspaceRootSettings{Path: roots.current})
	}
	path, err := roots.setDefault(ctx, settings.Path)
	if err != nil {
		return domain.RunnerWorkspaceResponse{Status: http.StatusBadRequest, Error: err.Error()}
	}
	return runnerWorkspacePayload(domain.RunnerWorkspaceRootSettings{Path: path})
}

func (r *workspaceRoots) setDefault(ctx context.Context, path string) (string, error) {
	if !filepath.IsAbs(path) || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return "", errors.New("请输入执行机器上的绝对路径。")
	}
	path, err := canonicalWorkspaceRoot(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("无法解析工作区根目录：%w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if path == r.current {
		return path, nil
	}
	if err := r.validateRootLocation(path); err != nil {
		return "", err
	}
	if err := checkWorkspaceRootWritable(path); err != nil {
		return "", fmt.Errorf("执行机器无法写入工作区根目录：%w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	saved, err := json.Marshal(savedWorkspaceRoots{Legacy: r.legacy, Current: path})
	if err != nil {
		return "", err
	}
	if err := writeRunnerStateFile(filepath.Join(r.dir, "roots.json"), saved); err != nil {
		return "", fmt.Errorf("无法保存工作区根目录：%w", err)
	}
	r.current = path
	return path, nil
}

func (r *workspaceRoots) knownRoots() map[string]struct{} {
	known := map[string]struct{}{r.legacy: {}, r.current: {}}
	for _, root := range r.bindings {
		if root != "" {
			known[root] = struct{}{}
		}
	}
	return known
}

func (r *workspaceRoots) checkCacheLocation(workspace string) error {
	if r.cacheRoot == "" {
		return nil
	}
	base, err := canonicalWorkspaceRoot(workspace)
	if err != nil {
		return err
	}
	if workspacePathWithin(base, r.cacheRoot) || workspacePathWithin(r.cacheRoot, base) {
		return errors.New("project cache and Runner workspace roots must be separate")
	}
	return nil
}

func (r *workspaceRoots) validateRootLocation(path string) error {
	if err := r.checkCacheLocation(path); err != nil {
		return err
	}
	stateDir, err := canonicalWorkspaceRoot(r.dir)
	if err != nil {
		return err
	}
	namespaces := []string{"runs", ".conversations"}
	for _, namespace := range namespaces {
		if workspacePathWithin(filepath.Join(path, namespace), stateDir) {
			return errors.New("工作区根目录的子目录覆盖了 Runner 状态目录")
		}
	}
	for root := range r.knownRoots() {
		other, err := canonicalWorkspaceRoot(root)
		if err != nil {
			return err
		}
		for _, namespace := range namespaces {
			existing, err := canonicalWorkspaceRoot(filepath.Join(other, namespace))
			if err != nil {
				return err
			}
			if workspacePathWithin(filepath.Join(path, namespace), other) ||
				workspacePathWithin(existing, path) {
				return errors.New("工作区根目录与现有工作区重叠")
			}
		}
	}
	return nil
}

func workspacePathWithin(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(relative)
}

// Resolve existing ancestors too, so an absolute path through a symlink is
// checked against the same physical roots before missing directories are made.
func canonicalWorkspaceRoot(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return resolved, err
	}
	parent := filepath.Dir(path)
	if parent == path {
		return "", err
	}
	resolved, err = canonicalWorkspaceRoot(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolved, filepath.Base(path)), nil
}

func checkWorkspaceRootWritable(path string) error {
	runs := filepath.Join(path, "runs")
	if err := os.MkdirAll(runs, 0o700); err != nil {
		return err
	}
	if info, err := os.Lstat(runs); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%q 必须是目录", runs)
	}
	probe, err := os.CreateTemp(runs, ".workspace-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(probe.Name())
	return probe.Close()
}
