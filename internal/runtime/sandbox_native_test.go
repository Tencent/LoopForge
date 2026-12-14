package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func stubBunFSMountPoint(t *testing.T, path string) string {
	t.Helper()
	previous := bunFSMountPoint
	bunFSMountPoint = path
	t.Cleanup(func() { bunFSMountPoint = previous })
	return path
}

func TestBwrapBunFSMountPoint(t *testing.T) {
	workspace := t.TempDir()
	claude := ProviderRequirements("claude-code")

	// Missing but creatable: created once, then mounted.
	created := stubBunFSMountPoint(t, filepath.Join(t.TempDir(), "$bunfs"))
	args, err := bwrapArgsCommand(workspace, claude)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(args, " "), "--tmpfs "+created) {
		t.Fatalf("creatable mount point not mounted: %v", args)
	}
	if info, err := os.Stat(created); err != nil || !info.IsDir() {
		t.Fatalf("mount point not created: %v", err)
	}

	// Cannot be created (parent missing / read-only root): skip the mount
	// instead of failing the whole sandbox.
	missing := stubBunFSMountPoint(t, filepath.Join(t.TempDir(), "absent", "$bunfs"))
	args, err = bwrapArgsCommand(workspace, claude)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(args, " "), missing) {
		t.Fatalf("uncreatable mount point must be skipped: %v", args)
	}

	// CLIs without BunFS never touch it.
	untouched := stubBunFSMountPoint(t, filepath.Join(t.TempDir(), "$bunfs"))
	if _, err := bwrapArgsCommand(workspace, ProviderRequirements("codex")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(untouched); !os.IsNotExist(err) {
		t.Fatalf("codex created the BunFS mount point: %v", err)
	}
}

func TestBwrapGitToolsExposeOnlyTheBoundInstallation(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	cache, err := nativeGitToolsRoot()
	if err != nil {
		t.Fatal(err)
	}
	args, err := bwrapGitTools([]string{"--"}, nil)
	if err != nil || !strings.Contains(strings.Join(args, "\x00"), "--tmpfs\x00"+cache+"\x00") {
		t.Fatalf("cold Git cache was not masked: %v, %v", args, err)
	}
	selected := filepath.Join(cache, "runner-selected", "credential")
	unrelated := filepath.Join(cache, "runner-unrelated", "credential")
	for _, tools := range []string{selected, unrelated} {
		if err := os.MkdirAll(filepath.Join(tools, "bin"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tools, "bin", "fixture"), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	environment := map[string]string{
		workspaceGitBinsEnv: filepath.Join(selected, "bin"),
		SessionGatewayEnv:   "http://127.0.0.1:1/fixture",
	}
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{name: "ordinary script"},
		{name: "explicit Git binding", env: environment},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			sb := &processSandbox{workspace: workspace, driver: "bwrap", binary: "bwrap"}
			command := WithCommandEnvironment(CommandSpec{Argv: []string{"true"}}, tc.env)
			cmd, err := sb.command(t.Context(), command, nil)
			if err != nil {
				t.Fatal(err)
			}
			args := strings.Join(cmd.Args, "\x00")
			if !strings.Contains(args, "--tmpfs\x00"+cache+"\x00") || strings.Contains(args, unrelated) {
				t.Fatalf("shared Git cache was not masked: %v", cmd.Args)
			}
			if bound := strings.Contains(args, "--ro-bind\x00"+selected+"\x00"+selected+"\x00"); bound != (tc.env != nil) {
				t.Fatalf("unexpected Git helper mount: %v", cmd.Args)
			}
			t.Run("sandbox", func(t *testing.T) {
				if !NativeSandboxAvailable("bwrap") {
					t.Skip("bubblewrap user namespaces unavailable")
				}
				check := `test ! -e "$1"; test "$3" = "$(test -r "$2" && printf yes || printf no)"`
				want := "no"
				if tc.env != nil {
					want = "yes"
				}
				command.Argv = []string{"sh", "-ec", check, "verify", unrelated,
					filepath.Join(selected, "bin", "fixture"), want}
				if out, err := sb.Exec(t.Context(), command, nil); err != nil {
					t.Fatalf("Git helper visibility did not match the binding: %v (%s)", err, out)
				}
			})
		})
	}
}

func TestBwrapOrdinaryCommandsSurviveAnUnusableGitCache(t *testing.T) {
	for _, parentBlocked := range []bool{false, true} {
		root := t.TempDir()
		t.Setenv("HOME", root)
		t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
		cache, err := nativeGitToolsRoot()
		if err != nil {
			t.Fatal(err)
		}
		blocked := cache
		if parentBlocked {
			blocked = filepath.Dir(cache)
		}
		if err := os.MkdirAll(filepath.Dir(blocked), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(blocked, nil, 0600); err != nil {
			t.Fatal(err)
		}
		sb := &processSandbox{workspace: t.TempDir(), driver: "bwrap", binary: "bwrap"}
		command := CommandSpec{Argv: []string{"true"}}
		cmd, err := sb.command(t.Context(), command, nil)
		if err != nil || strings.Contains(strings.Join(cmd.Args, "\x00"), cache) {
			t.Fatalf("ordinary command required the unusable cache %q: %v", blocked, err)
		}
		if NativeSandboxAvailable("bwrap") {
			if out, err := sb.Exec(t.Context(), command, nil); err != nil {
				t.Fatalf("ordinary command did not start: %v (%s)", err, out)
			}
		}
	}
}

func TestNativeSandboxResolvesPerOS(t *testing.T) {
	for _, tc := range []struct{ driver, goos, want string }{
		{"native", "darwin", "seatbelt"},
		{"native", "linux", "bwrap"},
		{" native ", "Linux", "bwrap"},
		{"native", "", "native"},
		{"docker", "linux", "docker"},
		{"local", "darwin", "local"},
		{"bwrap", "darwin", "bwrap"},
	} {
		got, err := domain.ResolveSandboxDriver(tc.driver, tc.goos)
		if err != nil || got != tc.want {
			t.Fatalf("ResolveSandboxDriver(%q, %q) = %q, %v; want %q", tc.driver, tc.goos, got, err, tc.want)
		}
	}
	if _, err := domain.ResolveSandboxDriver("native", "windows"); err == nil {
		t.Fatal("native on windows must fail")
	}
}

func TestOpenRemoteSandboxResolvesNative(t *testing.T) {
	// On the test host native must become the host's lightweight sandbox,
	// never reach the driver switch as "native".
	_, err := OpenRemoteSandbox(t.Context(), "native", t.TempDir(), domain.SandboxProfile{ID: "n", Driver: "native"}, SandboxRequirements{}, SandboxResources{})
	if err != nil && strings.Contains(err.Error(), "unsupported runner sandbox driver") {
		t.Fatalf("native leaked to the driver switch: %v", err)
	}
}

func TestBwrapProcIsolation(t *testing.T) {
	for _, mode := range []string{"", "private", "empty", "host"} {
		t.Run("proc-"+mode, func(t *testing.T) {
			t.Setenv("AGENTFLOW_BWRAP_PROC", mode)
			args, err := bwrapArgsCommand(t.TempDir(), SandboxRequirements{})
			if mode == "host" {
				if err == nil || args != nil {
					t.Fatal("unsupported proc mode accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			line := strings.Join(args, " ")
			proc := "--proc /proc"
			if mode == "empty" {
				proc = "--tmpfs /proc --remount-ro /proc"
			}
			if !strings.Contains(line, "--unshare-user --unshare-pid") || !strings.Contains(line, proc+" --dev-bind /dev /dev") || strings.Contains(line, "--bind /proc") || strings.Contains(line, "--ro-bind /proc") {
				t.Fatalf("unexpected isolation flags %s", line)
			}
		})
	}
}
