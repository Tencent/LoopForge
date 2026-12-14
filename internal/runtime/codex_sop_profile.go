package runtime

import (
	"crypto/rand"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/pelletier/go-toml/v2"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func validCodexProfileName(name string) bool {
	if name == "" {
		return false
	}
	for _, ch := range name {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' ||
			ch >= '0' && ch <= '9' || ch == '_' || ch == '-') {
			return false
		}
	}
	return true
}

// The exec CLI loads <profile>.config.toml above config.toml and below project
// and command-line overrides. App-server has no profile flag. Give it a
// command-scoped view of the private home with those two user layers combined.
func prepareCodexSOPProfile(cmd *exec.Cmd, workspace, profile string, trust bool) (func(), error) {
	if profile == "" {
		return func() {}, nil
	}
	homePath := lookupEnvSlice(cmd.Env, "CODEX_HOME")
	if homePath == "" {
		return nil, fmt.Errorf("Codex profile requires a private CODEX_HOME")
	}
	root, homeRel, err := openWorkspacePath(workspace, homePath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	home, err := root.OpenRoot(homeRel)
	if err != nil {
		return nil, err
	}
	defer home.Close()
	base, err := readCodexProfileTOML(home, "config.toml")
	if err != nil {
		return nil, err
	}
	legacy, _ := base["profiles"].(map[string]any)
	if base["profile"] == profile || legacy[profile] != nil {
		return nil, fmt.Errorf("Codex profile %q is also defined as a legacy profile in config.toml", profile)
	}
	overlay, err := readCodexProfileTOML(home, profile+".config.toml")
	if err != nil {
		return nil, err
	}
	if overlay == nil && !trust {
		return func() {}, nil // A missing profile file is an empty user layer in Codex.
	}
	if base == nil {
		base = map[string]any{}
	}
	if err := mergeCodexProfileTOML(base, overlay); err != nil {
		return nil, fmt.Errorf("merge Codex profile %q: %w", profile, err)
	}
	content, err := toml.Marshal(base)
	if err != nil {
		return nil, fmt.Errorf("encode Codex profile: %w", err)
	}

	// Share session files and the default state database with the original
	// private home, including when this command resumes a pre-existing thread.
	for _, dir := range []string{"sessions", "archived_sessions"} {
		if err := home.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
			return nil, err
		}
	}
	entries, err := fs.ReadDir(home.FS(), ".")
	if err != nil {
		return nil, err
	}
	parent, err := root.OpenRoot(filepath.Dir(homeRel))
	if err != nil {
		return nil, err
	}
	staging := ".codex-profile-" + strings.ToLower(rand.Text())
	if err := parent.Mkdir(staging, 0o700); err != nil {
		parent.Close()
		return nil, err
	}
	cleanup := func() {
		_ = parent.RemoveAll(staging)
		_ = parent.Close()
	}
	view, err := parent.OpenRoot(staging)
	if err != nil {
		cleanup()
		return nil, err
	}
	defer view.Close()
	if err := view.WriteFile("config.toml", content, 0o600); err != nil {
		cleanup()
		return nil, err
	}
	for _, entry := range entries {
		if entry.Name() == "config.toml" {
			continue
		}
		if err := view.Symlink(filepath.Join("..", filepath.Base(homeRel), entry.Name()), entry.Name()); err != nil {
			cleanup()
			return nil, err
		}
	}
	cmd.Env = upsertEnv(cmd.Env, "CODEX_HOME", filepath.Join(filepath.Dir(homePath), staging))
	if lookupEnvSlice(cmd.Env, "CODEX_SQLITE_HOME") == "" {
		cmd.Env = upsertEnv(cmd.Env, "CODEX_SQLITE_HOME", homePath)
	}
	return cleanup, nil
}

func readCodexProfileTOML(home *os.Root, name string) (map[string]any, error) {
	file, err := home.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read Codex %s: %w", name, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Codex %s must be a regular file", name)
	}
	var cfg map[string]any
	if err := toml.NewDecoder(file).Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse Codex %s: %w", name, err)
	}
	return cfg, nil
}

func mergeCodexProfileTOML(base, overlay map[string]any) error {
	const policy = "shell_environment_policy"
	inherited, _ := base[policy].(map[string]any)
	selected, _ := overlay[policy].(map[string]any)
	lower, err := codexProfileShellFilters(inherited)
	if err != nil {
		return fmt.Errorf("invalid shell environment policy in config.toml: %w", err)
	}
	upper, err := codexProfileShellFilters(selected)
	if err != nil {
		return fmt.Errorf("invalid shell environment policy in the profile: %w", err)
	}
	_, exclude := selected["exclude"]
	_, includeOnly := selected["include_only"]
	// The higher layer selects the filter representation even when it is empty.
	switch {
	case upper != nil:
		delete(inherited, "exclude")
		delete(inherited, "include_only")
		if lower != nil {
			inherited["filters"] = lower
			selected["filters"] = upper
		}
	case exclude || includeOnly:
		delete(inherited, "filters")
	}
	mergeCodexTOMLTables(base, overlay)
	return nil
}

// Validate each file's filters before an override can discard invalid fields.
// A nil result means this layer did not select the keyed representation.
func codexProfileShellFilters(policy map[string]any) (map[string]any, error) {
	raw, hasFilters := policy["filters"]
	for _, field := range []string{"exclude", "include_only"} {
		value, exists := policy[field]
		if !exists {
			continue
		}
		if hasFilters {
			return nil, fmt.Errorf("cannot mix filters with legacy exclude or include_only")
		}
		patterns, ok := value.([]any)
		if !ok {
			return nil, fmt.Errorf("%s must be an array of strings", field)
		}
		for _, pattern := range patterns {
			if _, ok := pattern.(string); !ok {
				return nil, fmt.Errorf("%s must be an array of strings", field)
			}
		}
	}
	if !hasFilters {
		return nil, nil
	}
	filters, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("filters must be a table")
	}
	normalized := make(map[string]any, len(filters))
	lower := cases.Lower(language.Und)
	for pattern, action := range filters {
		if action != "include" && action != "exclude" {
			return nil, fmt.Errorf("shell environment filter %q must be include or exclude", pattern)
		}
		key := lower.String(pattern)
		if _, exists := normalized[key]; exists {
			return nil, fmt.Errorf("duplicate shell environment filter %q ignoring case", pattern)
		}
		normalized[key] = action
	}
	return normalized, nil
}

func mergeCodexTOMLTables(base, overlay map[string]any) {
	for key, value := range overlay {
		dst, dstIsTable := base[key].(map[string]any)
		src, srcIsTable := value.(map[string]any)
		if dstIsTable && srcIsTable {
			mergeCodexTOMLTables(dst, src)
		} else {
			base[key] = value
		}
	}
}

// The app-server's state database can retain the temporary home path used to
// start a thread. Resume the durable rollout when it exists in this workspace.
func codexSOPRolloutPath(workspace, homePath, session string) string {
	if len(session) != 36 || !validCodexProfileName(session) || homePath == "" {
		return ""
	}
	root, rel, err := openWorkspacePath(workspace, homePath)
	if err != nil {
		return ""
	}
	defer root.Close()
	home, err := root.OpenRoot(rel)
	if err != nil {
		return ""
	}
	defer home.Close()
	pattern := "sessions/*/*/*/rollout-*-" + session + ".jsonl"
	matches, err := fs.Glob(home.FS(), pattern)
	if err == nil && len(matches) == 0 {
		matches, err = fs.Glob(home.FS(), pattern+".zst")
	}
	if err != nil || len(matches) != 1 {
		return ""
	}
	if err := rejectWorkspaceSymlinks(home, matches[0]); err != nil {
		return ""
	}
	info, err := home.Stat(matches[0])
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return filepath.Join(homePath, filepath.FromSlash(matches[0]))
}
