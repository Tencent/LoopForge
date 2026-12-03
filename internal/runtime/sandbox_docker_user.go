package runtime

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"
)

const dockerMappedPasswd = "sandbox-passwd"

func macDockerMappedUser() string {
	if goruntime.GOOS != "darwin" || os.Geteuid() == 0 || !macDockerSSHRelayEnabled() {
		return ""
	}
	return fmt.Sprintf("%d:%d", os.Geteuid(), os.Getegid())
}

// OpenSSH calls getpwuid before it reads its configuration. A Docker image
// running as the mapped Mac UID needs a matching passwd entry even if HOME is set.
func prepareDockerMappedPasswd(ctx context.Context, image, root string) (string, error) {
	output, err := readDockerImagePasswd(ctx, image)
	if err != nil {
		return "", fmt.Errorf("read Docker image user accounts: %w", err)
	}
	passwd, missing := dockerPasswdWithUser(output, os.Geteuid(), os.Getegid())
	if !missing {
		return "", nil
	}
	path := filepath.Join(root, dockerMappedPasswd)
	if err := writeManagedFile(root, path, []byte(passwd), 0o644); err != nil {
		return "", fmt.Errorf("prepare Docker mapped user: %w", err)
	}
	return path, nil
}

const maxDockerPasswdBytes = 1 << 20

// Inspect the stopped image filesystem; never execute an image-controlled shell
// as root merely to read its account database.
func readDockerImagePasswd(ctx context.Context, image string) (passwd string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	name := "agentflow-passwd-probe-" + rand.Text()
	defer func() {
		cleanup, done := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer done()
		output := &dockerPasswdBuffer{limit: 4096}
		remove := exec.CommandContext(cleanup, "docker", "rm", "-f", "-v", name)
		remove.Stdout, remove.Stderr = output, output
		remove.WaitDelay = time.Second
		cleanupErr := remove.Run()
		if cleanupErr != nil && (output.overflow || !dockerObjectGone(output.String(), cleanupErr)) {
			err = errors.Join(err, fmt.Errorf("remove Docker passwd probe: %w", cleanupErr))
		}
	}()
	create := exec.CommandContext(ctx, "docker", "create", "--name", name, "--pull=never",
		"--network", "none", "--read-only", "--cap-drop=ALL", "--security-opt", "no-new-privileges",
		"--entrypoint", "/bin/true", image)
	if err = create.Run(); err != nil {
		return "", err
	}
	return readDockerContainerPasswd(ctx, name)
}

func readDockerContainerPasswd(ctx context.Context, name string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// docker cp streams a tar archive without extracting host paths. Bound both
	// output streams and reject non-regular files or unexpected archive members.
	out := &dockerPasswdBuffer{limit: maxDockerPasswdBytes + 64*1024}
	diagnostic := &dockerPasswdBuffer{limit: 4096}
	copy := exec.CommandContext(ctx, "docker", "cp", name+":/etc/passwd", "-")
	copy.Stdout, copy.Stderr = out, diagnostic
	copy.WaitDelay = time.Second
	if err := copy.Run(); err != nil {
		if !out.overflow && !diagnostic.overflow && strings.Contains(diagnostic.String(), "Could not find the file /etc/passwd in container") {
			return "", nil
		}
		return "", err
	}
	if out.overflow || diagnostic.overflow {
		return "", errors.New("Docker passwd archive exceeds size limit")
	}
	return parseDockerPasswdArchive(out.Bytes())
}

type dockerPasswdBuffer struct {
	// Do not embed bytes.Buffer: its promoted ReadFrom method would let
	// io.Copy bypass Write and retain unbounded subprocess output.
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (b *dockerPasswdBuffer) Bytes() []byte  { return b.buf.Bytes() }
func (b *dockerPasswdBuffer) String() string { return b.buf.String() }

func (b *dockerPasswdBuffer) Write(p []byte) (int, error) {
	// Drain excess bytes without retaining them; the deadline bounds a hostile
	// or unresponsive daemon, and overflow is always rejected by the caller.
	if len(p) > b.limit-b.buf.Len() {
		b.overflow = true
		return len(p), nil
	}
	_, _ = b.buf.Write(p)
	return len(p), nil
}

func parseDockerPasswdArchive(data []byte) (string, error) {
	archive := tar.NewReader(bytes.NewReader(data))
	header, err := archive.Next()
	if err != nil {
		return "", fmt.Errorf("read Docker passwd archive: %w", err)
	}
	if (header.Name != "passwd" && header.Name != "./passwd") || header.Typeflag != tar.TypeReg ||
		header.Size < 0 || header.Size > maxDockerPasswdBytes {
		return "", errors.New("invalid Docker passwd archive entry")
	}
	body, err := io.ReadAll(archive)
	if err != nil {
		return "", err
	}
	if _, err = archive.Next(); err != io.EOF {
		return "", errors.New("unexpected entries in Docker passwd archive")
	}
	return string(body), nil
}

func dockerMappedUserExists(ctx context.Context, name string) (bool, error) {
	output, err := readDockerContainerPasswd(ctx, name)
	if err != nil {
		return false, fmt.Errorf("read Docker sandbox user accounts: %w", err)
	}
	_, missing := dockerPasswdWithUser(output, os.Geteuid(), os.Getegid())
	return !missing, nil
}

func dockerPasswdWithUser(passwd string, uid, gid int) (string, bool) {
	names := make(map[string]bool)
	for line := range strings.SplitSeq(passwd, "\n") {
		fields := strings.SplitN(line, ":", 7)
		if len(fields) != 7 {
			continue
		}
		if candidate, err := strconv.Atoi(fields[2]); err == nil && candidate == uid {
			return passwd, false
		}
		names[fields[0]] = true
	}
	name := "loopforge-cli-" + strconv.Itoa(uid)
	for names[name] {
		name += "_"
	}
	if passwd != "" && !strings.HasSuffix(passwd, "\n") {
		passwd += "\n"
	}
	return passwd + fmt.Sprintf("%s:!:%d:%d:LoopForge CLI:/tmp:/bin/false\n", name, uid, gid), true
}
