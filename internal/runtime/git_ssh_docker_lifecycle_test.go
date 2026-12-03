package runtime

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise the host subprocess protocol without a Docker daemon or real keys.
func TestDockerGitSSHRelaySubprocessLifecycle(t *testing.T) {
	t.Setenv("AGENTFLOW_MAC_DOCKER_SSH_RELAY", "1")
	root := t.TempDir()
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// Non-Linux hosts install a separate Linux helper. The simulated Docker
	// command checks its invocation but never executes this fixture.
	t.Setenv("AGENTFLOW_RUNNER_BINARY", filepath.Join(bin, "helper-{os}-{arch}"))
	helper, err := DockerRunnerHelperPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helper, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	const script = `#!/bin/sh
test "$1" = exec && test "$2" = -i && test "$3" = --workdir &&
test "$4" = / && test "$5" = fixture-container &&
test "$6" = /run/loopforge-git/bin/agentflow-helper &&
test "$7" = --git-ssh-agent-relay && test "$8" = /tmp/fixture-agent ||
{ echo "unexpected relay arguments" >&2; exit 93; }
case "$LF_RELAY_SCENARIO" in
ready) printf '\n'; exec cat;;
bad-marker) printf x;;
failed) echo 'helper failed before readiness' >&2; exit 42;;
wait) exec cat;;
*) exit 94;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	sandbox := &dockerSandbox{
		name:         "fixture-container",
		gitToolsRoot: root,
		requirements: SandboxRequirements{SinglePrincipalGitSSH: true},
	}
	relay := &dockerGitSSHRelay{dir: "/tmp/fixture-agent"}
	t.Run("missing mount", func(t *testing.T) {
		missing := &dockerSandbox{requirements: SandboxRequirements{SinglePrincipalGitSSH: true}}
		stop, err := missing.startGitSSHRelay(t.Context(), relay)
		if stop != nil {
			stop()
			t.Fatal("relay started without a read-only helper mount")
		}
		if !errors.Is(err, errDockerGitToolsMountMissing) {
			t.Fatalf("missing mount: %v", err)
		}
	})
	t.Run("invalid helper directory", func(t *testing.T) {
		invalid := t.TempDir()
		if err := os.WriteFile(filepath.Join(invalid, "bin"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		broken := &dockerSandbox{gitToolsRoot: invalid, requirements: SandboxRequirements{SinglePrincipalGitSSH: true}}
		stop, err := broken.startGitSSHRelay(t.Context(), relay)
		if stop != nil {
			stop()
			t.Fatal("relay started without installing helper")
		}
		if err == nil || !strings.Contains(err.Error(), "prepare Docker Git SSH relay") {
			t.Fatalf("helper install error: %v", err)
		}
	})
	for _, tc := range []struct{ scenario, want string }{
		{"bad-marker", "unexpected Git SSH relay response"},
		{"failed", "helper failed before readiness"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			t.Setenv("LF_RELAY_SCENARIO", tc.scenario)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			stop, err := sandbox.startGitSSHRelay(ctx, relay)
			if stop != nil {
				stop()
				t.Fatal("relay accepted a failed handshake")
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("handshake error: %v, want %q", err, tc.want)
			}
		})
	}
	t.Run("ready and stop", func(t *testing.T) {
		t.Setenv("LF_RELAY_SCENARIO", "ready")
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		exchange := make(chan error, 1)
		finished := make(chan struct{})
		active := &dockerGitSSHRelay{dir: relay.dir, serve: func(stream io.ReadWriter) error {
			defer close(finished)
			const request = "relay protocol fixture"
			if _, err := io.WriteString(stream, request); err != nil {
				exchange <- err
				return err
			}
			got := make([]byte, len(request))
			_, err := io.ReadFull(stream, got)
			if err == nil && string(got) != request {
				err = fmt.Errorf("echo = %q", got)
			}
			exchange <- err
			if err != nil {
				return err
			}
			_, err = io.Copy(io.Discard, stream)
			return err
		}}
		stop, err := sandbox.startGitSSHRelay(ctx, active)
		if err != nil {
			t.Fatal(err)
		}
		defer stop()
		select {
		case err := <-exchange:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("relay never exchanged protocol bytes")
		}
		stop()
		select {
		case <-finished:
		default:
			t.Fatal("stop returned before closing the relay")
		}
	})
}

// The Docker image account probe must clean up its stopped container on any
// failure, and must distinguish a missing file from a failed Docker operation.
func TestDockerPasswdProbeFailureModes(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	archive, log := filepath.Join(root, "passwd.tar"), filepath.Join(root, "calls")
	t.Setenv("LF_PASSWD_ARCHIVE", archive)
	t.Setenv("LF_DOCKER_LOG", log)
	const script = `#!/bin/sh
printf '%s\n' "$1" >> "$LF_DOCKER_LOG"
case "$1" in
create)
  if [ "$LF_PASSWD_SCENARIO" = create-failed ]; then exit 12; fi;;
cp)
  case "$LF_PASSWD_SCENARIO" in
  missing) echo 'Could not find the file /etc/passwd in container' >&2; exit 1;;
  copy-failed) echo 'daemon unavailable' >&2; exit 1;;
  overflow) head -c 1200000 /dev/zero;;
  *) cat "$LF_PASSWD_ARCHIVE";;
  esac;;
rm)
  case "$LF_PASSWD_SCENARIO" in
  cleanup-failed) echo 'permission denied' >&2; exit 1;;
  create-failed|gone) echo 'No such container' >&2; exit 1;;
  esac;;
*) exit 93;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	passwd := fmt.Sprintf("fixture:x:%d:%d:Fixture:/tmp:/bin/false\n", os.Geteuid(), os.Getegid())
	var data bytes.Buffer
	w := tar.NewWriter(&data)
	if err := w.WriteHeader(&tar.Header{Name: "passwd", Typeflag: tar.TypeReg, Mode: 0644, Size: int64(len(passwd))}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, passwd); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ scenario, calls, want, wantErr string }{
		{"existing", "create\ncp\nrm\n", passwd, ""},
		{"missing", "create\ncp\nrm\n", "", ""},
		{"gone", "create\ncp\nrm\n", passwd, ""},
		{"create-failed", "create\nrm\n", "", "exit status 12"},
		{"copy-failed", "create\ncp\nrm\n", "", "exit status 1"},
		{"overflow", "create\ncp\nrm\n", "", "exceeds size limit"},
		{"cleanup-failed", "create\ncp\nrm\n", passwd, "remove Docker passwd probe"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			t.Setenv("LF_PASSWD_SCENARIO", tc.scenario)
			if err := os.WriteFile(log, nil, 0600); err != nil {
				t.Fatal(err)
			}
			got, err := readDockerImagePasswd(t.Context(), "fixture-image")
			if got != tc.want || (tc.wantErr == "" && err != nil) ||
				(tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr))) {
				t.Fatalf("passwd probe = %q, %v", got, err)
			}
			calls, err := os.ReadFile(log)
			if err != nil || string(calls) != tc.calls {
				t.Fatalf("Docker cleanup sequence = %q, %v; want %q", calls, err, tc.calls)
			}
		})
	}
	t.Run("mapped identity", func(t *testing.T) {
		t.Setenv("LF_PASSWD_SCENARIO", "existing")
		exists, err := dockerMappedUserExists(t.Context(), "fixture")
		if err != nil || !exists {
			t.Fatalf("existing user = %v, %v", exists, err)
		}
		path, err := prepareDockerMappedPasswd(t.Context(), "fixture-image", root)
		if err != nil || path != "" {
			t.Fatalf("existing user must not generate a replacement passwd: %q, %v", path, err)
		}
		t.Setenv("LF_PASSWD_SCENARIO", "missing")
		exists, err = dockerMappedUserExists(t.Context(), "fixture")
		if err != nil || exists {
			t.Fatalf("missing user = %v, %v", exists, err)
		}
		path, err = prepareDockerMappedPasswd(t.Context(), "fixture-image", root)
		if err != nil || path != filepath.Join(root, dockerMappedPasswd) {
			t.Fatalf("missing user must generate a managed passwd: %q, %v", path, err)
		}
		generated, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(generated), fmt.Sprintf(":!:%d:%d:", os.Geteuid(), os.Getegid())) {
			t.Fatalf("mapped passwd = %q, %v", generated, err)
		}
		// A root that is a regular file cannot accept a managed passwd.
		if _, err := prepareDockerMappedPasswd(t.Context(), "fixture-image", log); err == nil || !strings.Contains(err.Error(), "prepare Docker mapped user") {
			t.Fatalf("unsafe passwd destination: %v", err)
		}
		t.Setenv("LF_PASSWD_SCENARIO", "copy-failed")
		if _, err := dockerMappedUserExists(t.Context(), "fixture"); err == nil || !strings.Contains(err.Error(), "read Docker sandbox user accounts") {
			t.Fatalf("read sandbox account failure = %v", err)
		}
		if _, err := prepareDockerMappedPasswd(t.Context(), "fixture-image", root); err == nil || !strings.Contains(err.Error(), "read Docker image user accounts") {
			t.Fatalf("read image account failure = %v", err)
		}
	})
}
