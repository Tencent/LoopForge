package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// --preview-host checks Docker before installing, prepares the preview root,
// and puts -preview-host plus the LOOPFORGE_PREVIEW_* overrides into the
// runner's start command and env file.
func TestBindCLIPreviewHost(t *testing.T) {
	run := func(t *testing.T, docker string) (string, string, error) {
		home := t.TempDir()
		runner := filepath.Join(home, "runner-source")
		if err := os.WriteFile(runner, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		fakeBin := filepath.Join(home, "fake-bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{
			"uname":  "#!/bin/sh\ncase \"$1\" in -s) echo Linux ;; -m) echo x86_64 ;; *) echo Linux ;; esac\n",
			"docker": docker,
			"curl": `#!/bin/sh
previous=""
for argument in "$@"; do
  if [ "$previous" = -o ]; then printf gate-helper > "$argument"; exit 0; fi
  previous="$argument"
done
exit 22
`,
		} {
			if err := os.WriteFile(filepath.Join(fakeBin, name), []byte(body), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		root := filepath.Join(home, "lfpreview")
		cmd := exec.Command("/bin/bash", "bind-cli.sh", "--server", "http://isolated.example", "--token", "bind-test",
			"--from", runner, "--bin-dir", filepath.Join(home, "bin"), "--no-start", "--preview-host")
		cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+fakeBin+":/usr/bin:/bin", "AGENTFLOW_BROWSER=off",
			"LOOPFORGE_PREVIEW_ROOT="+root, "LOOPFORGE_PREVIEW_EDGE_PORT=9088")
		out, err := cmd.CombinedOutput()
		return string(out), home, err
	}

	out, home, err := run(t, "#!/bin/sh\nexit 0\n")
	if err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	if !strings.Contains(out, "-preview-host") || !strings.Contains(out, "LOOPFORGE_PREVIEW_EDGE_PORT=9088") {
		t.Fatalf("start command lacks the preview host settings:\n%s", out)
	}
	env, err := os.ReadFile(filepath.Join(home, ".agentflow-runner", "env"))
	if err != nil || !strings.Contains(string(env), "LOOPFORGE_PREVIEW_HOST=1\n") || !strings.Contains(string(env), "LOOPFORGE_PREVIEW_EDGE_PORT=9088\n") {
		t.Fatalf("env file = %q %v", env, err)
	}
	if info, err := os.Stat(filepath.Join(home, "lfpreview")); err != nil || !info.IsDir() {
		t.Fatalf("preview root not created: %v", err)
	}

	out, _, err = run(t, "#!/bin/sh\n[ \"$1\" = info ] && exit 1\nexit 0\n")
	if err == nil || !strings.Contains(out, "无法访问 Docker") {
		t.Fatalf("docker without access accepted: %v\n%s", err, out)
	}
	out, _, err = run(t, "#!/bin/sh\n[ \"$1\" = compose ] && exit 1\nexit 0\n")
	if err == nil || !strings.Contains(out, "Compose 插件") {
		t.Fatalf("missing compose accepted: %v\n%s", err, out)
	}
}
