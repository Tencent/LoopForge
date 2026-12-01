package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Read Codex's persisted layers before saving trust. Session flags and project
// files can affect discovery but cannot replace a saved trust decision.
func codexProjectTrustTarget(workspace, cwd string, raw json.RawMessage) (string, error) {
	type projectConfig struct {
		Projects map[string]struct {
			TrustLevel string `json:"trust_level"`
		}
	}
	var result struct {
		Config struct {
			RootMarkers []string `json:"project_root_markers"`
		}
		Layers []struct {
			Name           struct{ Type string }
			Config         projectConfig
			DisabledReason string
		}
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("read Codex trust configuration: %w", err)
	}
	if result.Layers == nil {
		return "", fmt.Errorf("Codex did not return the saved config layers needed for --trust")
	}
	workspace, cwd = codexTrustPath(workspace), codexTrustPath(cwd)
	markers := result.Config.RootMarkers
	if markers == nil {
		markers = []string{".git"}
	}
	project, repository := codexTrustRoots(workspace, cwd, markers)
	for _, dir := range []string{cwd, project, repository} {
		// config/read returns layers from highest to lowest precedence.
		for _, layer := range result.Layers {
			if layer.Name.Type == "sessionFlags" || layer.Name.Type == "project" {
				continue
			}
			for name, saved := range layer.Config.Projects {
				if !filepath.IsAbs(name) || codexTrustPath(name) != dir {
					continue
				}
				switch saved.TrustLevel {
				case "untrusted":
					return "", fmt.Errorf("Codex project %q is marked as untrusted", dir)
				case "trusted":
					return "", nil
				}
			}
		}
	}
	for _, layer := range result.Layers {
		// The native loader can discover a linked worktree's root outside
		// the node workspace. Respect its explicit denial in that case.
		if layer.Name.Type == "project" && strings.Contains(layer.DisabledReason, "marked as untrusted") {
			return "", fmt.Errorf("Codex project %q is marked as untrusted", cwd)
		}
	}
	return repository, nil
}

func codexTrustPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

func codexTrustRoots(workspace, cwd string, markers []string) (project, repository string) {
	rel, err := filepath.Rel(workspace, cwd)
	if err != nil || !filepath.IsLocal(rel) {
		return cwd, cwd
	}
	for dir := cwd; ; dir = filepath.Dir(dir) {
		if project == "" {
			for _, marker := range markers {
				if !filepath.IsLocal(marker) {
					continue
				}
				if _, err := os.Lstat(filepath.Join(dir, marker)); err == nil {
					project = dir
					break
				}
			}
		}
		if repository == "" {
			if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
				repository = dir
			}
		}
		if dir == workspace {
			break
		}
	}
	if project == "" {
		project = cwd
	}
	if repository == "" {
		repository = project
	}
	return project, repository
}

func saveCodexProjectTrust(workspace, homePath, filename, target string) error {
	path := filepath.Join(homePath, filename)
	unlock := lockWorkspace(path)
	defer unlock()
	root, rel, err := openWorkspacePath(workspace, homePath)
	if err != nil {
		return err
	}
	defer root.Close()
	home, err := root.OpenRoot(rel)
	if err != nil {
		return err
	}
	defer home.Close()
	cfg, err := readCodexProfileTOML(home, filename)
	if err != nil {
		return err
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
	projects, _ := cfg["projects"].(map[string]any)
	if projects == nil {
		projects = map[string]any{}
		cfg["projects"] = projects
	}
	for path, value := range projects {
		project, _ := value.(map[string]any)
		if project["trust_level"] == "untrusted" && codexTrustPath(path) == target {
			return fmt.Errorf("Codex project %q is marked as untrusted", target)
		}
	}
	mergeCodexProfileTOML(projects, map[string]any{target: map[string]any{"trust_level": "trusted"}})
	data, err := toml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode Codex project trust: %w", err)
	}
	return writeManagedFile(workspace, path, data, 0o600)
}
