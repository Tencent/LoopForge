package runtime

import (
	"archive/tar"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"

	"golang.org/x/crypto/ssh"
)

func TestDockerGitSSHRelayRejectsSharedSandboxBeforeDockerAccess(t *testing.T) {
	t.Setenv("AGENTFLOW_MAC_DOCKER_SSH_RELAY", "1")
	for _, profile := range []domain.SandboxProfile{{}, {Privileged: true}} {
		sandbox := &dockerSandbox{profile: profile}
		stop, err := sandbox.startGitSSHRelay(t.Context(), &dockerGitSSHRelay{dir: "/tmp/lf-git-ssh-test"})
		if stop != nil {
			stop()
		}
		if err == nil || !strings.Contains(err.Error(), "single-principal") {
			t.Fatalf("relay must reject shared or privileged sandbox before Docker access: %v", err)
		}
	}
}

func TestPrepareDockerMappedPasswdDoesNotExecuteImage(t *testing.T) {
	root := t.TempDir()
	bin := t.TempDir()
	log := filepath.Join(root, "docker.log")
	archive := filepath.Join(root, "passwd.tar")
	passwd := "root:x:0:0:root:/root:/bin/sh\n"
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "passwd", Mode: 0644, Size: int64(len(passwd)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(passwd)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$LF_DOCKER_LOG"
case "$1" in
  run) printf 'root:x:0:0:root:/root:/bin/sh\n';;
  create) printf 'fake-container\n';;
  cp) cat "$LF_PASSWD_ARCHIVE";;
  rm) :;;
  *) exit 93;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LF_DOCKER_LOG", log)
	t.Setenv("LF_PASSWD_ARCHIVE", archive)
	if _, err := prepareDockerMappedPasswd(t.Context(), "untrusted-test-image", root); err != nil {
		t.Fatal(err)
	}
	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(calls)), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "create ") ||
		!strings.HasPrefix(lines[1], "cp ") || !strings.Contains(lines[1], ":/etc/passwd -") ||
		!strings.HasPrefix(lines[2], "rm ") || !strings.Contains(lines[2], "-v") {
		t.Fatalf("expected create/copy/remove without starting the custom image, got:\n%s", calls)
	}
}

func TestMacDockerGitSSHBindingFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name            string
		optIn           string
		requirements    SandboxRequirements
		profile         domain.SandboxProfile
		isolatedNetwork bool
		want            string
	}{
		{name: "default off", requirements: SandboxRequirements{SinglePrincipalGitSSH: true}, want: "disabled"},
		{name: "shared", optIn: "1", want: "single-principal"},
		{name: "privileged", optIn: "1", requirements: SandboxRequirements{SinglePrincipalGitSSH: true}, profile: domain.SandboxProfile{Privileged: true}, want: "single-principal"},
		{name: "conversation", optIn: "1", requirements: SandboxRequirements{SinglePrincipalGitSSH: true, ConversationRoot: "/conversation"}, want: "single-principal"},
		{name: "network isolated", optIn: "1", requirements: SandboxRequirements{SinglePrincipalGitSSH: true}, isolatedNetwork: true, want: "single-principal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("AGENTFLOW_MAC_DOCKER_SSH_RELAY", tc.optIn)
			workspace := t.TempDir()
			sandbox := &dockerSandbox{workspace: workspace, profile: tc.profile, requirements: tc.requirements}
			command := CommandSpec{NetworkIsolated: tc.isolatedNetwork}
			keys := map[string]string{"git@github.com:org/repo.git": "must not be parsed"}
			stop, err := bindSandboxGitSSHOnPlatform(t.Context(), sandbox, workspace, &command, keys, false, "darwin")
			if stop != nil {
				stop()
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) || command.gitSSHRelay != nil {
				t.Fatalf("repository binding must fail closed: %v", err)
			}
			command = CommandSpec{NetworkIsolated: tc.isolatedNetwork}
			stop, err = bindSandboxGitSSHOnPlatform(t.Context(), sandbox, workspace, &command, keys, true, "darwin")
			if err != nil || stop == nil || command.gitSSHRelay != nil ||
				!strings.Contains(command.environment["GIT_SSH_COMMAND"], tc.want) ||
				command.environment["GIT_ALLOW_PROTOCOL"] == "" {
				t.Fatalf("optional workspace binding must allow HTTPS but deny SSH: %v", err)
			}
			stop()
			if files, err := os.ReadDir(workspace); err != nil || len(files) != 0 {
				t.Fatalf("binding prepared signing files before policy decision: %v, %v", files, err)
			}
		})
	}
}

func TestMacDockerGitSSHBindingAllowsExplicitIsolatedTask(t *testing.T) {
	t.Setenv("AGENTFLOW_MAC_DOCKER_SSH_RELAY", "1")
	workspace := t.TempDir()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	private, err := ssh.MarshalPrivateKey(key, "single-principal test")
	if err != nil {
		t.Fatal(err)
	}
	sandbox := &dockerSandbox{workspace: workspace, requirements: SandboxRequirements{SinglePrincipalGitSSH: true}}
	command := CommandSpec{}
	stop, err := bindSandboxGitSSHOnPlatform(t.Context(), sandbox, workspace, &command,
		map[string]string{"git@github.com:org/repo.git": string(pem.EncodeToMemory(private))}, false, "darwin")
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if command.gitSSHRelay == nil || command.gitSSHRelay.serve == nil ||
		!strings.HasPrefix(command.gitSSHRelay.dir, "/tmp/lf-git-ssh-") {
		t.Fatal("isolated opt-in command did not get the host-memory signing relay")
	}
	if _, err := os.Stat(command.gitSSHRelay.dir); !os.IsNotExist(err) {
		t.Fatalf("binding created a host-side relay socket before Docker execution: %v", err)
	}
}

func TestDockerPasswdArchiveRejectsUnexpectedAndOversizeEntries(t *testing.T) {
	for _, tc := range []struct {
		name    string
		headers []*tar.Header
		want    string
	}{
		{name: "regular", headers: []*tar.Header{{Name: "passwd", Typeflag: tar.TypeReg, Size: 3}}, want: "xxx"},
		{name: "symlink", headers: []*tar.Header{{Name: "passwd", Typeflag: tar.TypeSymlink, Linkname: "/host/private"}}},
		{name: "other path", headers: []*tar.Header{{Name: "etc/shadow", Typeflag: tar.TypeReg, Size: 3}}},
		{name: "oversize", headers: []*tar.Header{{Name: "passwd", Typeflag: tar.TypeReg, Size: maxDockerPasswdBytes + 1}}},
		{name: "extra file", headers: []*tar.Header{{Name: "passwd", Typeflag: tar.TypeReg, Size: 3}, {Name: "other", Typeflag: tar.TypeReg, Size: 3}}},
		{name: "empty archive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data bytes.Buffer
			writer := tar.NewWriter(&data)
			for _, header := range tc.headers {
				header.Mode = 0644
				if err := writer.WriteHeader(header); err != nil {
					t.Fatal(err)
				}
				if header.Size > 0 {
					if _, err := writer.Write(bytes.Repeat([]byte("x"), int(header.Size))); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			got, err := parseDockerPasswdArchive(data.Bytes())
			if tc.want == "" {
				if err == nil {
					t.Fatalf("unsafe archive accepted: %q", got)
				}
			} else if err != nil || got != tc.want {
				t.Fatalf("passwd = %q, %v", got, err)
			}
		})
	}
	b := &dockerPasswdBuffer{limit: 4}
	_, _ = b.Write([]byte("1234"))
	_, _ = b.Write([]byte("56789"))
	if !b.overflow || b.String() != "1234" {
		t.Fatal("probe output was not bounded")
	}
}

func TestDockerPasswdWithMappedUID(t *testing.T) {
	const original = "root:x:0:0:root:/root:/bin/sh\nloopforge-cli-501:x:123:123:already-taken:/tmp:/bin/sh"
	got, added := dockerPasswdWithUser(original, 501, 20)
	if !added || !strings.HasSuffix(got, "\nloopforge-cli-501_:!:501:20:LoopForge CLI:/tmp:/bin/false\n") {
		t.Fatalf("mapped account = %q, added=%v", got, added)
	}
	if unchanged, added := dockerPasswdWithUser(got, 501, 20); added || unchanged != got {
		t.Fatal("existing mapped account was rewritten")
	}
}
