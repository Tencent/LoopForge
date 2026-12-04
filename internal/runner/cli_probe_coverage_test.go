package runner

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/managedcli"
)

func writeCoverageCLI(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func coverageRuntime(t *testing.T, runtimes []domain.RunnerRuntime, kind string) domain.RunnerRuntime {
	t.Helper()
	for _, rt := range runtimes {
		if rt.Provider == kind {
			return rt
		}
	}
	t.Fatalf("provider %q missing: %+v", kind, runtimes)
	return domain.RunnerRuntime{}
}

func TestCoverageCLILookupPathsAndExecutability(t *testing.T) {
	home := t.TempDir()
	pathDir := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", pathDir)
	local, user := filepath.Join(home, ".local", "bin"), filepath.Join(home, "bin")
	nvm20 := filepath.Join(home, ".nvm", "versions", "node", "v20", "bin")
	nvm22 := filepath.Join(home, ".nvm", "versions", "node", "v22", "bin")
	for name, dir := range map[string]string{
		"lf-local": local, "lf-user": user, "lf-nvm20": nvm20, "lf-nvm22": nvm22,
	} {
		want := writeCoverageCLI(t, filepath.Join(dir, name), "echo "+name)
		got, ok := lookupCLI(name)
		if !ok || got != want {
			t.Fatalf("%s lookup=%q,%v want %q", name, got, ok, want)
		}
	}
	paths := extraSearchPaths()
	for _, dir := range []string{local, user, nvm20, nvm22} {
		found := false
		for _, got := range paths {
			found = found || got == dir
		}
		if !found {
			t.Errorf("extraSearchPaths missing %q: %v", dir, paths)
		}
	}
	pathVersion := writeCoverageCLI(t, filepath.Join(pathDir, "lf-priority"), "echo path")
	writeCoverageCLI(t, filepath.Join(local, "lf-priority"), "echo home")
	if got, ok := lookupCLI("lf-priority"); !ok || got != pathVersion {
		t.Fatalf("PATH must precede HOME: %q %v", got, ok)
	}
	if err := os.WriteFile(filepath.Join(local, "lf-nonexec"), []byte("no"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := lookupCLI("lf-nonexec"); ok {
		t.Fatalf("non-executable reported: %q", got)
	}
	if err := os.Mkdir(filepath.Join(local, "lf-directory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, ok := lookupCLI("lf-directory"); ok {
		t.Fatalf("directory reported: %q", got)
	}
	if got, ok := lookupCLI("lf-absent"); ok {
		t.Fatalf("missing CLI reported: %q", got)
	}
}

func TestCoverageCLIProbeVersionArgumentsEnvironmentAndFailures(t *testing.T) {
	tool := writeCoverageCLI(t, filepath.Join(t.TempDir(), "probe"), strings.Join([]string{
		"[ \"$1\" = \"--output-format\" ] || exit 31",
		"[ \"$2\" = \"stream-json\" ] || exit 32",
		"[ \"$3\" = \"--version\" ] || exit 33",
		"[ \"$LOOPFORGE_PROBE_TOKEN\" = \"isolated-marker\" ] || exit 34",
		"printf ' CLI verified 2.4\\nignored\\n'",
	}, "\n"))
	version := probeVersion(context.Background(), tool, []string{"--output-format", "stream-json"}, map[string]string{"LOOPFORGE_PROBE_TOKEN": "isolated-marker"})
	if version != "CLI verified 2.4" {
		t.Fatalf("version=%q; expected trimmed first line after flags and env", version)
	}
	t.Setenv("LOOPFORGE_PROBE_TOKEN", "")
	if got := probeVersion(context.Background(), tool, []string{"--output-format", "stream-json"}); got != "" {
		t.Fatalf("CLI without required env was accepted: %q", got)
	}
	failed := writeCoverageCLI(t, filepath.Join(t.TempDir(), "failed"), "echo 4.2.0\nexit 18")
	if got := probeVersion(context.Background(), failed, nil); got != "" {
		t.Fatalf("nonzero version probe accepted: %q", got)
	}
	if got := probeVersion(context.Background(), filepath.Join(t.TempDir(), "absent"), nil); got != "" {
		t.Fatalf("missing executable version accepted: %q", got)
	}
	longLine := writeCoverageCLI(t, filepath.Join(t.TempDir(), "long"), "printf '%s\\n' '"+strings.Repeat("x", 150)+"'")
	if got := probeVersion(context.Background(), longLine, nil); len(got) != 128 || got != strings.Repeat("x", 128) {
		t.Fatalf("truncation failed: len=%d value=%q", len(got), got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := probeVersion(ctx, tool, nil); got != "" {
		t.Fatalf("canceled version probe accepted: %q", got)
	}
}

func TestCoverageCLIDiscoveryOverrideOrderAndNativeUpdates(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	writeCoverageCLI(t, filepath.Join(bin, "codex"), "echo default-wrong")
	override := writeCoverageCLI(t, filepath.Join(t.TempDir(), "codex"), "echo codex-override")
	agy := writeCoverageCLI(t, filepath.Join(bin, "agy"), "echo agy-1")
	alpha := writeCoverageCLI(t, filepath.Join(t.TempDir(), "alpha"), "echo alpha-1")
	omega := writeCoverageCLI(t, filepath.Join(t.TempDir(), "omega"), "echo omega-1")
	writeCoverageCLI(t, filepath.Join(bin, "zcode"), "[ \"$*\" = \"--version\" ] && echo incompatible-zcode && exit 0\nexit 1")
	got := DetectRuntimes(context.Background(), map[string]string{"codex": override, "omega": omega, "alpha": alpha})
	if rt := coverageRuntime(t, got, "codex"); rt.BinaryPath != override || rt.Version != "codex-override" || rt.Status != domain.RuntimeStatusOnline || !reflect.DeepEqual(rt.Capabilities, []string{"non_interactive", domain.RuntimeCapabilityNativeUpdate}) {
		t.Fatalf("override not preferred and native-updatable: %+v", rt)
	}
	if rt := coverageRuntime(t, got, "agy"); rt.BinaryPath != agy || rt.Version != "agy-1" || !reflect.DeepEqual(rt.Capabilities, []string{"non_interactive", domain.RuntimeCapabilityNativeUpdate}) {
		t.Fatalf("agy runtime not native-updatable: %+v", rt)
	}
	for _, kind := range []string{"alpha", "omega"} {
		rt := coverageRuntime(t, got, kind)
		if rt.Status != domain.RuntimeStatusOnline || !reflect.DeepEqual(rt.Capabilities, []string{"non_interactive"}) {
			t.Errorf("%s extra provider wrongly updateable: %+v", kind, rt)
		}
	}
	var names []string
	for _, rt := range got {
		names = append(names, rt.Provider)
		if rt.Provider == "zcode" {
			t.Errorf("incompatible zcode advertised: %+v", rt)
		}
	}
	if !reflect.DeepEqual(names, []string{"mock", "terminal", "codex", "agy", "alpha", "omega"}) {
		t.Fatalf("unstable discovery order: %v", names)
	}
}

func TestCoverageCLIManagedInventoryAndUpdatePolicy(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	t.Setenv("DISABLE_AUTOUPDATER", "")
	t.Setenv("OPENCODE_DISABLE_AUTOUPDATE", "")
	claude := writeCoverageCLI(t, filepath.Join(bin, "managed-claude"), "[ \"$DISABLE_AUTOUPDATER\" = 1 ] && [ \"$DISABLE_UPDATES\" = 1 ] || exit 2\necho claude-managed")
	opencode := writeCoverageCLI(t, filepath.Join(bin, "managed-opencode"), "[ \"$OPENCODE_DISABLE_AUTOUPDATE\" = 1 ] || exit 3\necho opencode-managed")
	pi := writeCoverageCLI(t, filepath.Join(bin, "managed-pi"), "echo pi-managed")
	inventory := managedcli.Inventory{
		"claude-code": {Binary: claude}, "opencode": {Binary: opencode}, "pi": {Binary: pi},
	}
	t.Setenv("AGENTFLOW_MANAGED_CLIS", "opencode,claude-code,pi")
	got := detectRuntimes(context.Background(), nil, inventory)
	for _, tc := range []struct{ kind, binary, version string }{
		{"claude-code", claude, "claude-managed"}, {"opencode", opencode, "opencode-managed"}, {"pi", pi, "pi-managed"},
	} {
		rt := coverageRuntime(t, got, tc.kind)
		if rt.BinaryPath != tc.binary || rt.Version != tc.version || rt.Status != domain.RuntimeStatusOnline ||
			!reflect.DeepEqual(rt.Capabilities, []string{"non_interactive", domain.RuntimeCapabilityManagedUpdate}) {
			t.Errorf("%s managed environment/capability: %+v", tc.kind, rt)
		}
	}
	for _, allowlist := range []string{"codex", "unlisted-provider"} {
		t.Setenv("AGENTFLOW_MANAGED_CLIS", allowlist)
		for _, kind := range []string{"claude-code", "opencode", "pi"} {
			rt := coverageRuntime(t, detectRuntimes(context.Background(), nil, inventory), kind)
			if rt.Version == "" || !reflect.DeepEqual(rt.Capabilities, []string{"non_interactive"}) {
				t.Errorf("allowlist=%q pinned %s must stay runnable without updates: %+v", allowlist, kind, rt)
			}
		}
	}
	t.Setenv("AGENTFLOW_MANAGED_CLIS", "codex")
	explicit := writeCoverageCLI(t, filepath.Join(t.TempDir(), "claude"), "echo claude-explicit")
	rt := coverageRuntime(t, detectRuntimes(context.Background(), map[string]string{"claude-code": explicit}, inventory), "claude-code")
	if rt.BinaryPath != explicit || rt.Version != "claude-explicit" || !reflect.DeepEqual(rt.Capabilities, []string{"non_interactive", domain.RuntimeCapabilityNativeUpdate}) {
		t.Fatalf("explicit override improperly pinned to managed CLI: %+v", rt)
	}
}

func TestCoverageCLIHelpCommandDiscoveryRejectsFalsePositives(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	for _, tc := range []struct {
		name, help string
		exit       int
		allow      bool
	}{
		{"standard", "Commands:\n  update [options]  Update this CLI\n", 0, true},
		{"available", "Available commands:\n  update|upgrade [options]\n", 0, true},
		{"subcommands", "Available subcommands:\n  lf-update-help update|upgrade [options]\n", 0, true},
		{"top-level-usage", "Usage: lf-update-help update\nupdate is supported\n", 0, false},
		{"other-command", "Commands:\n  upgrade  Upgrade this CLI\n", 0, false},
		{"different-section", "Commands:\n  run [options]\nOptions:\n  update [options]\n", 0, false},
		{"exit-error", "Commands:\n  update [options]\n", 10, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := "if [ \"$1\" != \"--help\" ]; then exit 99; fi\nprintf '%s' " + shellSingleQuote(tc.help) + "\n"
			if tc.exit != 0 {
				body += "exit " + string(rune('0'+tc.exit/10)) + string(rune('0'+tc.exit%10))
			}
			path := writeCoverageCLI(t, filepath.Join(t.TempDir(), "lf-update-help"), body)
			if got := cliListsUpdate(context.Background(), path, "update"); got != tc.allow {
				t.Fatalf("%s CLI update help reported %v, want %v", tc.name, got, tc.allow)
			}
		})
	}
}

func shellSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func TestCoverageCLIUpdateEnvironmentMinimizesInheritedSecrets(t *testing.T) {
	home := t.TempDir()
	binary := writeCoverageCLI(t, filepath.Join(home, "bin", "cli-updater"), "exit 0")
	t.Setenv("HOME", home)
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("CURSOR_API_KEY", "must-not-pass")
	t.Setenv("CODEBUDDY_API_KEY", "must-not-pass")
	t.Setenv("HTTP_PROXY", "http://safe-proxy.invalid:1234")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	env := cliUpdateEnvironment(binary)
	byKey := map[string]string{}
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			t.Fatalf("invalid environment variable: %q", entry)
		}
		byKey[key] = value
	}
	for key, want := range map[string]string{
		"HOME": home, "CI": "1", "NO_COLOR": "1",
		"HTTP_PROXY":     "http://safe-proxy.invalid:1234",
		"XDG_CACHE_HOME": filepath.Join(home, "cache"),
	} {
		if got := byKey[key]; got != want {
			t.Errorf("allowed updater environment %s = %q, want %q", key, got, want)
		}
	}
	if !strings.HasPrefix(byKey["PATH"], filepath.Dir(binary)+string(os.PathListSeparator)) {
		t.Fatalf("updater PATH must begin with its own binary directory: %q", byKey["PATH"])
	}
	for _, key := range []string{"CURSOR_API_KEY", "CODEBUDDY_API_KEY"} {
		if value, ok := byKey[key]; ok {
			t.Errorf("updater environment leaked %s=%q", key, value)
		}
	}
}

func TestCoverageCLINativeUpdateRejectsBusyAndUntrustedInstallers(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", filepath.Join(home, "bin"))
	cmd := writeCoverageCLI(t, filepath.Join(home, "bin", "codex"), strings.Join([]string{
		"if [ \"$1\" = \"--help\" ]; then printf 'Commands:\\n  update [options]\\n'; exit 0; fi",
		"[ \"$1\" = \"update\" ] || exit 81",
		"echo 'update denied by CLI'",
		"exit 9",
	}, "\n"))
	d := &Daemon{}
	rt := domain.RunnerRuntime{Provider: "codex", BinaryPath: cmd, Version: "1.0", Status: domain.RuntimeStatusOnline}
	if result := d.applyNativeCLIUpdate(context.Background(), domain.RunnerRuntime{Provider: "unknown", BinaryPath: cmd}); result.Status != "manual" {
		t.Fatalf("unsupported provider should require manual update: %+v", result)
	}
	if result := d.applyNativeCLIUpdate(context.Background(), domain.RunnerRuntime{Provider: "pi", BinaryPath: cmd}); result.Status != "manual" {
		t.Fatalf("provider without native update should be manual: %+v", result)
	}
	if result := d.applyNativeCLIUpdate(context.Background(), domain.RunnerRuntime{Provider: "codex"}); result.Status != "manual" {
		t.Fatalf("empty CLI path should be manual: %+v", result)
	}
	d.updateMu.Lock()
	result := d.applyNativeCLIUpdate(context.Background(), rt)
	d.updateMu.Unlock()
	if result.Status != "failed" {
		t.Fatalf("concurrent update must not start another one: %+v", result)
	}
	d.updateReady.Store(true)
	if result := d.applyNativeCLIUpdate(context.Background(), rt); result.Status != "failed" {
		t.Fatalf("pending Runner binary update must block CLI update: %+v", result)
	}
	d.updateReady.Store(false)
	d.running = 1
	if result := d.applyNativeCLIUpdate(context.Background(), rt); result.Status != "failed" {
		t.Fatalf("active run must block CLI update: %+v", result)
	}
	d.running = 0
	if result := d.applyNativeCLIUpdate(context.Background(), rt); result.Status != "failed" {
		t.Fatalf("CLI update subprocess failure must be reported: %+v", result)
	}
	manual := writeCoverageCLI(t, filepath.Join(home, "bin", "manual-codex"), strings.Join([]string{
		"if [ \"$1\" = \"--help\" ]; then printf 'Commands:\\n  update [options]\\n'; exit 0; fi",
		"printf 'Use your package manager\\n'",
		"exit 2",
	}, "\n"))
	rt.BinaryPath = manual
	if result := d.applyNativeCLIUpdate(context.Background(), rt); result.Status != "manual" {
		t.Fatalf("installer requiring package manager should be manual: %+v", result)
	}
	unsupported := writeCoverageCLI(t, filepath.Join(home, "bin", "no-update-codex"), "echo 'Commands:\n  exec [options]'")
	rt.BinaryPath = unsupported
	if result := d.applyNativeCLIUpdate(context.Background(), rt); result.Status != "manual" {
		t.Fatalf("CLI without documented update command should be manual: %+v", result)
	}
}
