package runtime

import (
	"crypto/rand"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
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
	mergeCodexProfileTOML(base, overlay)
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
	raw, err := home.ReadFile(name)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read Codex %s: %w", name, err)
	}
	var cfg map[string]any
	if err := toml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse Codex %s: %w", name, err)
	}
	return cfg, nil
}

func mergeCodexProfileTOML(base, overlay map[string]any) {
	const policy = "shell_environment_policy"
	inherited, _ := base[policy].(map[string]any)
	selected, _ := overlay[policy].(map[string]any)
	_, filters := selected["filters"]
	_, exclude := selected["exclude"]
	_, includeOnly := selected["include_only"]
	// The higher layer selects the filter representation even when it is empty.
	switch {
	case filters:
		delete(inherited, "exclude")
		delete(inherited, "include_only")
		lower, lowerOK := inherited["filters"].(map[string]any)
		upper, upperOK := selected["filters"].(map[string]any)
		if lowerOK && upperOK {
			inherited["filters"] = normalizeCodexProfileFilters(lower)
			selected["filters"] = normalizeCodexProfileFilters(upper)
		}
	case exclude || includeOnly:
		delete(inherited, "filters")
	}
	mergeCodexTOMLTables(base, overlay)
}

func normalizeCodexProfileFilters(filters map[string]any) map[string]any {
	normalized := make(map[string]any, len(filters))
	for _, key := range slices.Sorted(maps.Keys(filters)) {
		normalized[strings.ToLower(key)] = filters[key]
	}
	return normalized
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
