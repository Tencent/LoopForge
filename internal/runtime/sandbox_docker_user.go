package runtime

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
)

const dockerMappedPasswd = "sandbox-passwd"

func macDockerMappedUser() string {
	if goruntime.GOOS != "darwin" || os.Geteuid() == 0 {
		return ""
	}
	return fmt.Sprintf("%d:%d", os.Geteuid(), os.Getegid())
}

// OpenSSH calls getpwuid before it reads its configuration. A Docker image
// running as the mapped Mac UID needs a matching passwd entry even if HOME is set.
func prepareDockerMappedPasswd(ctx context.Context, image, root string) (string, error) {
	args := []string{"run", "--rm", "--pull=never", "--network", "none", "--read-only", "--cap-drop=ALL",
		"--security-opt", "no-new-privileges", "--user", "0:0", "--workdir", "/", "--entrypoint", "sh",
		image, "-c", "if [ -r /etc/passwd ]; then cat /etc/passwd; fi"}
	output, err := exec.CommandContext(ctx, "docker", args...).Output()
	if err != nil {
		return "", fmt.Errorf("read Docker image user accounts: %w", err)
	}
	passwd, missing := dockerPasswdWithUser(string(output), os.Geteuid(), os.Getegid())
	if !missing {
		return "", nil
	}
	path := filepath.Join(root, dockerMappedPasswd)
	if err := writeManagedFile(root, path, []byte(passwd), 0o644); err != nil {
		return "", fmt.Errorf("prepare Docker mapped user: %w", err)
	}
	return path, nil
}

func dockerMappedUserExists(ctx context.Context, name string) (bool, error) {
	output, err := exec.CommandContext(ctx, "docker", "exec", "--workdir", "/", name, "sh", "-c",
		"if [ -r /etc/passwd ]; then cat /etc/passwd; fi").Output()
	if err != nil {
		return false, fmt.Errorf("read Docker sandbox user accounts: %w", err)
	}
	_, missing := dockerPasswdWithUser(string(output), os.Geteuid(), os.Getegid())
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
