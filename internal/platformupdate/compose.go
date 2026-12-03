package platformupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const jobLabel = "io.loopforge.upgrade.target"
const imageName = "ghcr.io/tencent/loopforge:"

var projectName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

type Installation struct {
	Mode                                         string
	project, directory, socket, image, container string
}

// Compose's labels identify the actual running project, even with a renamed
// installation directory or a nondefault project name. Only the stock stack
// has a known upgrade procedure.
func Detect(ctx context.Context, current Build) Installation {
	mode := os.Getenv("LOOPFORGE_UPDATE_MODE")
	if mode == "source" {
		return Installation{Mode: "source"}
	}
	if mode == "compose-custom" {
		return Installation{Mode: "custom"}
	}
	if mode != "compose" || current.Tag == "" || current.Commit == "" {
		return Installation{Mode: "manual"}
	}
	host, err := os.Hostname()
	if err != nil {
		return Installation{Mode: "unavailable"}
	}
	const format = `{"id":{{json .Id}},"image":{{json .Image}},"ref":{{json .Config.Image}},"labels":{{json .Config.Labels}},"mounts":{{json .Mounts}}}`
	out, err := exec.CommandContext(ctx, "docker", "container", "inspect", "--format", format, host).Output()
	var self struct {
		ID, Image, Ref string
		Labels         map[string]string
		Mounts         []struct{ Source, Destination, Type string }
	}
	if err != nil || json.Unmarshal(out, &self) != nil {
		return Installation{Mode: "unavailable"}
	}
	dir := self.Labels["com.docker.compose.project.working_dir"]
	project := self.Labels["com.docker.compose.project"]
	if self.Labels["com.docker.compose.service"] != "platform" || !projectName.MatchString(project) ||
		!filepath.IsAbs(dir) || filepath.Clean(dir) == "/" || strings.Contains(dir, ":") ||
		self.Labels["com.docker.compose.project.config_files"] != filepath.Join(dir, "compose.yaml") ||
		self.Ref != imageName+ImageTag(current.Tag) {
		return Installation{Mode: "custom"}
	}
	for _, m := range self.Mounts {
		if m.Destination == "/var/run/docker.sock" && m.Type == "bind" && filepath.IsAbs(m.Source) && !strings.Contains(m.Source, ":") {
			return Installation{Mode: "compose", project: project, directory: dir, socket: m.Source, image: self.Image, container: self.ID}
		}
	}
	return Installation{Mode: "manual"}
}

type Job struct {
	Target string `json:"target"`
	State  string `json:"state"`
	Code   int    `json:"code,omitempty"`
	id     string
}

func (i Installation) name() string { return i.project + "-platform-upgrade" }

func (i Installation) Job(ctx context.Context) (*Job, error) {
	// Look up only this project's worker. A name collision with an unrelated
	// container must never make it eligible for removal on a retry.
	out, err := exec.CommandContext(ctx, "docker", "container", "ls", "-aq", "--no-trunc",
		"--filter", "name=^/"+i.name()+"$", "--filter", "label="+jobLabel).Output()
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(string(out))
	if id == "" {
		return nil, nil
	}
	const format = `{"target":{{json (index .Config.Labels "io.loopforge.upgrade.target")}},"state":{{json .State.Status}},"code":{{json .State.ExitCode}}}`
	out, err = exec.CommandContext(ctx, "docker", "container", "inspect", "--format", format, id).Output()
	if err != nil {
		return nil, err
	}
	job := &Job{id: id}
	if err := json.Unmarshal(out, job); err != nil {
		return nil, err
	}
	switch job.State {
	case "created", "running", "restarting", "paused":
		job.State = "running"
	case "exited":
		if job.Code == 0 {
			job.State = "succeeded"
		} else {
			job.State = "failed"
		}
	default:
		job.State = "failed"
	}
	return job, nil
}

func (i Installation) Start(ctx context.Context, current Build, target string, previous *Job) (*Job, error) {
	if i.Mode != "compose" || !stable(target) {
		return nil, errors.New("unsupported upgrade")
	}
	if previous != nil {
		if previous.State == "running" {
			return previous, nil
		}
		if err := exec.CommandContext(ctx, "docker", "container", "rm", previous.id).Run(); err != nil {
			return nil, err
		}
	}
	// Use this container's immutable image ID. The worker survives recreation
	// of the API, and Docker keeps its exit status until the next upgrade.
	err := exec.CommandContext(ctx, "docker", "run", "--detach", "--pull=never", "--name", i.name(),
		"--label", jobLabel+"="+target, "--volume", i.directory+":"+i.directory,
		"--volume", i.socket+":/var/run/docker.sock", "--workdir", i.directory,
		"--env", "COMPOSE_PROJECT_NAME="+i.project, "--env", "COMPOSE_FILE=compose.yaml",
		"--entrypoint", "python3", i.image, "/app/upgrade-platform.py", current.Commit, target, i.container).Run()
	if err != nil {
		if job, inspectErr := i.Job(ctx); inspectErr == nil && job != nil && job.State == "running" && job.Target == target {
			return job, nil
		}
		return nil, fmt.Errorf("start upgrade worker: %w", err)
	}
	return &Job{Target: target, State: "running"}, nil
}
