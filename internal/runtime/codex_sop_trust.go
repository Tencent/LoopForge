package runtime

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/pelletier/go-toml/v2"
)

// Read Codex's persisted layers before saving trust. Session flags and project
// files can affect discovery but cannot replace a saved trust decision.
func codexProjectTrustTarget(cwd string, raw json.RawMessage) (string, error) {
	type projectConfig struct {
		RootMarkers []string `json:"project_root_markers"`
		Projects    map[string]struct {
			TrustLevel string `json:"trust_level"`
		}
	}
	var result struct {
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
	cwd = filepath.Clean(cwd)
	markers := []string{".git"}
	// Discovery happens before Codex loads project-local config. Session
	// flags may specify markers while trust decisions must come from disk.
	for _, layer := range result.Layers {
		if layer.Name.Type != "project" && layer.DisabledReason == "" && layer.Config.RootMarkers != nil {
			markers = layer.Config.RootMarkers
			break
		}
	}
	project, repository := codexTrustRoots(cwd, markers)
	for _, dir := range []string{cwd, project, repository} {
		// Codex checks the canonical key before the original spelling.
		// Within each key, config/read orders layers from highest to lowest.
		for _, key := range codexTrustKeys(dir) {
			for _, layer := range result.Layers {
				if layer.Name.Type == "sessionFlags" || layer.Name.Type == "project" || layer.DisabledReason != "" {
					continue
				}
				switch layer.Config.Projects[key].TrustLevel {
				case "untrusted":
					return "", fmt.Errorf("Codex project %q is marked as untrusted", key)
				case "trusted":
					return "", nil
				}
			}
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

func codexTrustKeys(path string) []string {
	if canonical := codexTrustPath(path); canonical != path {
		return []string{canonical, path}
	}
	return []string{path}
}

func codexTrustRoots(cwd string, markers []string) (project, repository string) {
	// The node workspace can be a subdirectory of the checkout. Codex's
	// saved trust lookup follows cwd ancestry across that boundary.
	foundGit := false
	for dir := cwd; ; dir = filepath.Dir(dir) {
		git := codexTrustMarker(dir, ".git")
		if project == "" {
			for _, marker := range markers {
				info := git
				if marker != ".git" {
					info = codexTrustMarker(dir, marker)
				}
				if info != nil {
					project = dir
					break
				}
			}
		}
		if !foundGit && git != nil {
			foundGit = true
			switch {
			case git.IsDir():
				repository = dir
			case git.Mode().IsRegular():
				repository = codexLinkedWorktreeRoot(dir)
			}
		}
		if (project != "" && foundGit) || dir == filepath.Dir(dir) {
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

func codexTrustMarker(dir, marker string) os.FileInfo {
	if !filepath.IsLocal(marker) {
		return nil
	}
	path := filepath.Join(dir, marker)
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if marker == ".git" && info.IsDir() {
		if _, err := os.Stat(filepath.Join(path, "HEAD")); err != nil {
			return nil
		}
	}
	return info
}

// A linked checkout inherits the main checkout's trust decision. Check both
// sides of the registration before using a root outside the node workspace.
func codexLinkedWorktreeRoot(checkout string) string {
	gitDir := readCodexGitPath(filepath.Join(checkout, ".git"), "gitdir:")
	info, err := os.Lstat(gitDir)
	if err != nil || !info.IsDir() {
		return ""
	}
	canonicalDir, err := filepath.EvalSymlinks(gitDir)
	if err != nil {
		return ""
	}
	worktrees := filepath.Dir(canonicalDir)
	if filepath.Base(worktrees) != "worktrees" {
		return ""
	}
	registered := readCodexGitPath(filepath.Join(canonicalDir, "gitdir"), "")
	common := readCodexGitPath(filepath.Join(canonicalDir, "commondir"), "")
	if filepath.Base(registered) != ".git" || codexTrustPath(filepath.Dir(registered)) != codexTrustPath(checkout) ||
		common == "" || codexTrustPath(common) != filepath.Dir(worktrees) {
		return ""
	}
	main := filepath.Dir(filepath.Dir(filepath.Dir(gitDir)))
	mainGit := filepath.Join(main, ".git")
	if info, err := os.Stat(mainGit); err != nil || !info.IsDir() {
		mainGit = readCodexGitPath(mainGit, "gitdir:")
	}
	if mainGit == "" || codexTrustPath(mainGit) != filepath.Dir(worktrees) {
		return ""
	}
	return main
}

func readCodexGitPath(path, prefix string) string {
	const maxFileSize = 64 << 10
	// Git metadata must be a small regular file. Avoid following a symlink or
	// blocking on a special file even if metadata changes during discovery.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFileSize {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil || len(data) > maxFileSize {
		return ""
	}
	const asciiWhitespace = " \t\n\r\v\f"
	value, ok := strings.CutPrefix(strings.Trim(string(data), asciiWhitespace), prefix)
	value = strings.Trim(value, asciiWhitespace)
	if !ok || value == "" {
		return ""
	}
	return codexSOPPath(filepath.Dir(path), value)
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
	keys := codexTrustKeys(target)
	for _, key := range keys {
		project, _ := projects[key].(map[string]any)
		if project["trust_level"] == "untrusted" {
			return fmt.Errorf("Codex project %q is marked as untrusted", key)
		}
	}
	mergeCodexTOMLTables(projects, map[string]any{keys[0]: map[string]any{"trust_level": "trusted"}})
	data, err := toml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode Codex project trust: %w", err)
	}
	return writeManagedFile(workspace, path, data, 0o600)
}
