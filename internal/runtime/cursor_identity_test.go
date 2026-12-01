package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCursorBindingRejectsKnownGrokAlias(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, ".grok", "agent-host")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "cursor-agent")
	if err := os.Symlink(target, alias); err != nil {
		t.Fatal(err)
	}
	command := CommandSpec{Provider: AgentCLICursor, Argv: []string{alias}}
	if _, err := bindCommand(context.Background(), nil, dir, command, RunCredentials{}); err == nil || !strings.Contains(err.Error(), "Grok") {
		t.Fatalf("wrong provider accepted: %v", err)
	}
	if _, _, err := BindAgentCLICommand(nil, dir, command, ProviderCredential{}, command.Argv); err == nil || !strings.Contains(err.Error(), "Grok") {
		t.Fatalf("wrong provider accepted by Runner: %v", err)
	}
}

func TestFindLegacyCursorBinaryValidatesVersionAndIgnoresSymlinks(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".local", "share", "cursor-agent", "versions")
	valid := filepath.Join(root, "2026.11.30-6facbbb", "cursor-agent")
	wrong := filepath.Join(root, "2026.12.01-abcdef0", "cursor-agent")
	link := filepath.Join(root, "2026.12.02-abcdef0", "cursor-agent")
	for _, path := range []string{valid, wrong, link} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, body := range map[string]string{valid: "#!/bin/sh\necho 2026.11.30-6facbbb\n", wrong: "#!/bin/sh\necho 'grok 2.0.6'\n"} {
		if err := os.WriteFile(path, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(valid, link); err != nil {
		t.Fatal(err)
	}
	if got := FindLegacyCursorBinary(t.Context(), home); got != valid {
		t.Fatalf("selected %q, want %q", got, valid)
	}
}

func TestProbeGrokBuildVersionUsesIsolatedHome(t *testing.T) {
	t.Setenv("PROBE_FIXTURE_SECRET", "not-for-version-probe")
	bin := filepath.Join(t.TempDir(), "grok")
	script := `#!/bin/sh
test "$1" = "--version" || exit 1
test -z "$PROBE_FIXTURE_SECRET" || exit 2
test "$HOME" = "$PWD" || exit 3
echo 'grok 2.0.6 (build, public 1.0.97) [unified]'
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if got := ProbeGrokBuildVersion(t.Context(), bin); !strings.HasPrefix(got, "grok 2.0.6") {
		t.Fatalf("Grok version %q", got)
	}
}
