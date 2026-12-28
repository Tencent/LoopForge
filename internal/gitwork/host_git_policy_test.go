package gitwork

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/procwatch"
)

// recordHostGit puts a git first on PATH that records its arguments and
// answers just enough for a merge on a dirty checkout of another branch. No
// real git runs. The returned function lists the recorded commands.
func recordHostGit(t *testing.T) func() [][]string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := `#!/bin/sh
{ printf '%s\037' "$@"; echo; } >> "$HOST_GIT_CALLS"
case "$*" in
  *"branch --show-current") echo main ;;
  *"rev-parse --verify MERGE_HEAD") exit 1 ;;
  *"rev-parse --is-shallow-repository") echo false ;;
  *"status --porcelain") echo " M file.txt" ;;
  *"diff --cached --quiet") exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOST_GIT_CALLS", log)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() [][]string {
		t.Helper()
		data, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		var calls [][]string
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			calls = append(calls, strings.Split(strings.TrimSuffix(line, "\x1f"), "\x1f"))
		}
		return calls
	}
}

// hostGitConfig splits a recorded command into its subcommand and the -c
// settings before it. As in git, the last value of a key wins.
func hostGitConfig(args []string) (string, map[string]string) {
	config := map[string]string{}
	for len(args) >= 2 && (args[0] == "-c" || args[0] == "-C") {
		if args[0] == "-c" {
			key, value, _ := strings.Cut(args[1], "=")
			config[strings.ToLower(key)] = value
		}
		args = args[2:]
	}
	if len(args) == 0 {
		return "", config
	}
	return args[0], config
}

// Host-side git works on checkouts whose config the platform does not own, so
// every command must override the settings that name programs to run.
func TestHostGitOverridesRepositoryPrograms(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(ctx context.Context, dir string) error
		want []string
	}{
		{"run", func(ctx context.Context, dir string) error {
			_, err := Run(ctx, dir, "push", "origin", "work")
			return err
		}, []string{"push"}},
		{"watch", func(ctx context.Context, dir string) error {
			_, err := Watch(ctx, dir, procwatch.Options{}, "clone", "source", ".")
			return err
		}, []string{"clone"}},
		{"scheduled integration", func(ctx context.Context, dir string) error {
			_, err := MergeLatestIntegration(ctx, dir, "work", "integrate", "")
			return err
		}, []string{"checkout", "commit", "fetch", "merge"}},
		{"baseline alignment", func(ctx context.Context, dir string) error {
			_, err := MergeLatestRemoteBranch(ctx, dir, "main")
			return err
		}, []string{"fetch", "merge"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := recordHostGit(t)
			if err := tc.run(t.Context(), t.TempDir()); err != nil {
				t.Fatal(err)
			}
			seen, problems := map[string]bool{}, map[string]bool{}
			for _, args := range calls() {
				name, config := hostGitConfig(args)
				seen[name] = true
				for key, want := range map[string]string{"core.hookspath": os.DevNull, "core.fsmonitor": ""} {
					if got, ok := config[key]; !ok {
						problems[fmt.Sprintf("git %s: %s is not overridden", name, key)] = true
					} else if got != want {
						problems[fmt.Sprintf("git %s: %s = %q, want %q", name, key, got, want)] = true
					}
				}
			}
			for problem := range problems {
				t.Error(problem)
			}
			for _, name := range tc.want {
				if !seen[name] {
					t.Errorf("git %s was not run", name)
				}
			}
		})
	}
}
