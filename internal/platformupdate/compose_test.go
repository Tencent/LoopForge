package platformupdate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComposeInstallationAndWorker(t *testing.T) {
	dir := t.TempDir()
	// Each invocation is a fresh process, as it is with a real Docker client.
	cli := `#!/bin/sh
echo "$*" >> "$TEST_DOCKER_LOG"
case "$1 $2" in
  "container inspect")
    case "$4" in
      *Config.Image*) printf '%s' "$TEST_DOCKER_SELF" ;;
      *) printf '%s' "$TEST_DOCKER_JOB" ;;
    esac ;;
  "container ls") printf '%s' "$TEST_DOCKER_JOB_ID" ;;
  "container rm") test "$3" = "$TEST_DOCKER_JOB_ID" ;;
  "run --detach") exit "${TEST_DOCKER_RUN_EXIT:-0}" ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(cli), 0700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "calls")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TEST_DOCKER_LOG", log)
	build := Build{Tag: "v0.4.3", Commit: "abc1234"}
	ctx := context.Background()
	for setting, want := range map[string]string{"source": "source", "compose-custom": "custom", "": "manual"} {
		t.Setenv("LOOPFORGE_UPDATE_MODE", setting)
		if got := Detect(ctx, build).Mode; got != want {
			t.Errorf("%q mode = %s, want %s", setting, got, want)
		}
	}
	t.Setenv("LOOPFORGE_UPDATE_MODE", "compose")
	const self = `{"id":"platform-id","image":"sha256:installed","ref":"ghcr.io/tencent/loopforge:0.4.3",
		"labels":{"com.docker.compose.service":"platform","com.docker.compose.project":"custom-name",
		"com.docker.compose.project.working_dir":"/srv/install","com.docker.compose.project.config_files":"/srv/install/compose.yaml"},
		"mounts":[{"type":"bind","source":"/run/docker.sock","destination":"/var/run/docker.sock"}]}`
	for _, tc := range []struct{ self, mode string }{
		{"unreadable", "unavailable"}, {strings.Replace(self, "0.4.3", "latest", 1), "custom"},
		{strings.Replace(self, "compose.yaml", "compose.yaml,compose.extra.yaml", 1), "custom"},
		{strings.Replace(self, "bind", "volume", 1), "manual"},
	} {
		t.Setenv("TEST_DOCKER_SELF", tc.self)
		if got := Detect(ctx, build).Mode; got != tc.mode {
			t.Errorf("installation mode = %s, want %s", got, tc.mode)
		}
	}
	t.Setenv("TEST_DOCKER_SELF", self)
	i := Detect(ctx, build)
	if i.Mode != "compose" || i.directory != "/srv/install" || i.name() != "custom-name-platform-upgrade" {
		t.Fatalf("wrong installation: %+v", i)
	}
	if job, err := i.Job(ctx); err != nil || job != nil {
		t.Fatalf("unexpected initial worker: %+v, %v", job, err)
	}
	const tag = "v0.4.4+20261201"
	t.Setenv("TEST_DOCKER_JOB_ID", "worker-id")
	for _, tc := range []struct{ status, code, want string }{
		{"created", "0", "running"}, {"running", "0", "running"},
		{"exited", "0", "succeeded"}, {"exited", "12", "failed"}, {"dead", "1", "failed"},
	} {
		t.Setenv("TEST_DOCKER_JOB", `{"target":"`+tag+`","state":"`+tc.status+`","code":`+tc.code+`}`)
		job, err := i.Job(ctx)
		if err != nil || job == nil || job.Target != tag || job.State != tc.want {
			t.Fatalf("%s/%s worker: %+v, %v", tc.status, tc.code, job, err)
		}
	}
	retry, err := i.Job(ctx)
	if err != nil {
		t.Fatal(err)
	}
	started, err := i.Start(ctx, build, tag, retry)
	if err != nil || started.State != "running" {
		t.Fatalf("start retry: %+v, %v", started, err)
	}
	if duplicate, err := i.Start(ctx, build, tag, started); err != nil || duplicate != started {
		t.Fatalf("duplicate start: %+v, %v", duplicate, err)
	}
	calls, err := os.ReadFile(log)
	if err != nil || strings.Count(string(calls), "run --detach") != 1 ||
		!strings.Contains(string(calls), "container rm worker-id") ||
		!strings.Contains(string(calls), "python3 sha256:installed /app/upgrade-platform.py abc1234 "+tag+" platform-id") {
		t.Fatalf("unexpected CLI calls: %s, %v", calls, err)
	}
	t.Setenv("TEST_DOCKER_RUN_EXIT", "1")
	t.Setenv("TEST_DOCKER_JOB", `{"target":"`+tag+`","state":"running","code":0}`)
	if concurrent, err := i.Start(ctx, build, tag, nil); err != nil || concurrent.Target != tag {
		t.Fatalf("simultaneous start: %+v, %v", concurrent, err)
	}
	if _, err := i.Start(ctx, build, "v0.5.0+20261202", nil); err == nil {
		t.Fatal("accepted another target's worker")
	}
}
