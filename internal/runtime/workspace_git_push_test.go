package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/gitwork"
)

func TestSandboxPushTransportSettings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx := gitwork.WithHTTPRemote(t.Context(), "https://git.example.invalid/repo.git")
	ctx = WithSandboxGit(ctx, &localSandbox{id: "push", workspace: dir}, RunCredentials{})
	for _, args := range [][]string{
		{"push", "origin", "HEAD:refs/heads/topic"},
		{"push", "--force-with-lease=refs/heads/topic:1234", "origin", "HEAD:refs/heads/topic"},
		{"fetch", "origin", "+refs/heads/topic:refs/remotes/origin/topic"},
	} {
		out, err := gitwork.C(ctx, dir, args...)
		if err != nil {
			t.Fatalf("%s: %v", args[0], err)
		}
		for _, option := range []string{"http.lowSpeedLimit=1", "http.lowSpeedTime=60"} {
			if strings.Contains(out, option) != (args[0] == "push") {
				t.Errorf("unexpected transport options for %s: %s", args[0], out)
			}
		}
	}
}
