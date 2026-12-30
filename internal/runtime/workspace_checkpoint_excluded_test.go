package runtime

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCheckpointExclusionNames(t *testing.T) {
	cases := []struct {
		path             string
		capture, restore bool
	}{
		{"src/main.go", false, false},
		{".agentflow", true, true},
		{"repo/.agentflow/token", true, true},
		{"a/node_modules/x.js", true, false},
		{"pkg/.cache/blob", true, false},
		{"py/__pycache__/m.pyc", true, false},
		{".zvec-grep/index", true, false},
		{"deep/.zvec-grep", true, false},
		{"app/.next/server/chunk.js", true, false},
		{"web/src/.umi/core/routes.ts", true, false},
		{"web/src/.umi-production/umi.ts", true, false},
		{"web/.mfsu/mf-dep____vendor.js", true, false},
		{"web/.nuxt/dist/server.mjs", true, false},
		{".turbo/cache/abc.tar.zst", true, false},
		{"web/.vite/deps/react.js", true, false},
		{"web/.parcel-cache/data", true, false},
		{"build/app.bin", false, false},
		{"web/dist/assets/app.js", false, false},
		{"rust/target/debug/app", false, false},
		{"builder/main.go", false, false},
		{"web/distribution/app.js", false, false},
		{"rust/target.txt", false, false},
		{".cache2/file", false, false},
		{"my_node_modules/a", false, false},
		{"docs/.agentflow.md", false, false},
	}
	for _, tc := range cases {
		if got := checkpointExcluded(tc.path); got != tc.capture {
			t.Errorf("checkpointExcluded(%q) = %v, want %v", tc.path, got, tc.capture)
		}
		if got := checkpointRestoreExcluded(tc.path); got != tc.restore {
			t.Errorf("checkpointRestoreExcluded(%q) = %v, want %v", tc.path, got, tc.restore)
		}
	}
}

func TestCheckpointExcludedNamesDoNotAliasRestoreNames(t *testing.T) {
	if len(checkpointRestoreExcludedNames) != 1 || len(checkpointExcludedNames) != 13 {
		t.Fatalf("unexpected exclusion lists: restore=%v capture=%v", checkpointRestoreExcludedNames, checkpointExcludedNames)
	}
}

func TestCheckpointBuildOutputsPreserveTrackedFiles(t *testing.T) {
	for _, tc := range []struct{ dir, marker string }{{"build", "build.gradle"}, {"web/dist", "package.json"}, {"rust/target", "Cargo.toml"}} {
		dir, marker := tc.dir, tc.marker
		t.Run(dir, func(t *testing.T) {
			root := t.TempDir()
			git := func(args ...string) {
				t.Helper()
				cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git %v: %s (%v)", args, out, err)
				}
			}
			git("init", "-q")
			if err := os.MkdirAll(filepath.Join(root, filepath.Dir(dir)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, filepath.Dir(dir), marker), []byte("marker"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(filepath.Base(dir)+"/\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
				t.Fatal(err)
			}
			tracked := filepath.Join(dir, "tracked.txt")
			untracked := filepath.Join(dir, "generated.txt")
			ignored := filepath.Join(dir, "ignored.txt")
			for _, rel := range []string{tracked, untracked, ignored} {
				if err := os.WriteFile(filepath.Join(root, rel), []byte("original"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			git("add", "-f", "--", tracked)
			if err := os.WriteFile(filepath.Join(root, tracked), []byte("edited"), 0o644); err != nil {
				t.Fatal(err)
			}
			archive, err := CreateWorkspaceCheckpoint(root)
			if err != nil {
				t.Fatal(err)
			}
			dest := filepath.Join(t.TempDir(), "restored")
			if err := RestoreWorkspaceCheckpoint(dest, archive); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(filepath.Join(dest, tracked)); err != nil || string(got) != "edited" {
				t.Fatalf("tracked build output = %q (%v), want edited", got, err)
			}
			if _, err := os.Stat(filepath.Join(dest, ignored)); !os.IsNotExist(err) {
				t.Fatalf("ignored build output should not be restored: %v", err)
			}
		})
	}
}
