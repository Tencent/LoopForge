package runner

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/previewenv"
)

// TestPreviewDockerLifecycle deploys and tears down a one-service compose
// preview behind a real Caddy using deploy/preview-edge/Caddyfile, twice: with
// a Caddy started by hand (the manual install), and with the edge stack a
// --preview-host runner starts itself. It needs Docker and network access for
// nginx:alpine and caddy:2.8; the self-managed run needs no container named
// lf-caddy on the machine:
//
//	LOOPFORGE_PREVIEW_DOCKER_TEST=1 go test ./internal/runner -run TestPreviewDockerLifecycle -v
func TestPreviewDockerLifecycle(t *testing.T) {
	if os.Getenv("LOOPFORGE_PREVIEW_DOCKER_TEST") != "1" {
		t.Skip("set LOOPFORGE_PREVIEW_DOCKER_TEST=1 to run against the local Docker daemon")
	}
	repo, sha := previewDockerTestRepo(t)

	t.Run("manual-caddy", func(t *testing.T) {
		envID := fmt.Sprintf("pe-it%d", time.Now().UnixNano()%1_000_000_000)
		root := t.TempDir()
		caddy := "lf-caddy-" + envID
		secret := strings.Repeat("s", previewenv.MinSecretLen)
		// Verify listener reachable from Caddy through host.docker.internal.
		listener, err := net.Listen("tcp", "0.0.0.0:0")
		if err != nil {
			t.Fatal(err)
		}
		auth := newPreviewAuth([]byte(secret))
		go http.Serve(listener, auth)
		defer listener.Close()
		authPort := listener.Addr().(*net.TCPAddr).Port

		routes := filepath.Join(root, "caddy", "routes")
		if err := os.MkdirAll(routes, 0o755); err != nil {
			t.Fatal(err)
		}
		caddyfile, _ := filepath.Abs("../../deploy/preview-edge/Caddyfile")
		docker(t, "run", "-d", "--name", caddy, "-p", "127.0.0.1::80", "--add-host", "host.docker.internal:host-gateway",
			"-v", caddyfile+":/etc/caddy/Caddyfile:ro", "-v", routes+":/etc/caddy/routes:ro", "caddy:2.8")
		defer exec.Command("docker", "rm", "-f", caddy).Run()
		port := strings.TrimSpace(docker(t, "port", caddy, "80/tcp"))
		port = port[strings.LastIndex(port, ":")+1:]

		d := &Daemon{cfg: Config{PreviewRoot: root, PreviewCaddy: caddy, PreviewAuthUpstream: fmt.Sprintf("host.docker.internal:%d", authPort)}}
		exercisePreviewDocker(t, d, envID, port, secret, repo, sha)
	})

	t.Run("self-managed-edge", func(t *testing.T) {
		if out, err := exec.Command("docker", "inspect", defaultPreviewCaddy).CombinedOutput(); err == nil {
			t.Skipf("a %s container already exists on this machine; not touching it (%d bytes of inspect output)", defaultPreviewCaddy, len(out))
		}
		envID := fmt.Sprintf("pe-is%d", time.Now().UnixNano()%1_000_000_000)
		root := t.TempDir()
		secret := strings.Repeat("m", previewenv.MinSecretLen)
		authPort, edgePort := freeTCPPort(t), freeTCPPort(t)
		// The bridge gateway is not a host address on Docker Desktop, so pin the
		// verify address; Linux hosts derive it from docker network inspect bridge.
		d := &Daemon{cfg: Config{
			PreviewHost: true, PreviewRoot: root, PreviewCaddy: defaultPreviewCaddy, PreviewEdgePort: edgePort,
			PreviewAuthAddr: fmt.Sprintf("0.0.0.0:%d", authPort), PreviewAuthUpstream: fmt.Sprintf("host.docker.internal:%d", authPort),
		}}
		defer exec.Command("docker", "compose", "-p", previewEdgeProject, "-f", filepath.Join(root, "edge", "compose.yaml"), "down", "-v").Run()
		if err := d.preparePreviewHost(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := d.startPreviewAuth(t.Context()); err != nil {
			t.Fatal(err)
		}
		if d.previewAuth.ready() {
			t.Fatal("verify listener serving before the platform chose this runner")
		}
		if report := d.previewHostReport(t.Context()); !report.CaddyRunning || report.Verify != domain.PreviewVerifyWaiting || report.EdgePort != edgePort {
			t.Fatalf("report = %+v", report)
		}
		// Starting again leaves the running edge stack as it is.
		started := strings.TrimSpace(docker(t, "inspect", "-f", "{{.State.StartedAt}}", defaultPreviewCaddy))
		if err := d.ensurePreviewEdgeStack(t.Context()); err != nil {
			t.Fatal(err)
		}
		if again := strings.TrimSpace(docker(t, "inspect", "-f", "{{.State.StartedAt}}", defaultPreviewCaddy)); again != started {
			t.Fatalf("edge stack restarted: %s -> %s", started, again)
		}
		d.previewAuth.setSecret([]byte(secret)) // what syncPreviewConfig installs
		exercisePreviewDocker(t, d, envID, strconv.Itoa(edgePort), secret, repo, sha)
	})
}

// previewDockerTestRepo is a local repository with a preview compose file.
func previewDockerTestRepo(t *testing.T) (string, string) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	writeFile(t, filepath.Join(repo, ".loopforge/preview/compose.yaml"), `x-loopforge-preview: {service: web, port: 80}
services:
  web:
    build: {context: ../.., dockerfile: .loopforge/preview/Dockerfile}
    image: lf-preview/it:${LF_PREVIEW_ID}
    expose: ["80"]
    environment: {PREVIEW: "${LF_PREVIEW_ID}"}
    volumes: [html:/usr/share/nginx/html]
volumes:
  html: {}
`)
	// VOLUME gives the container an anonymous volume without compose or
	// lf.preview labels, as base images like postgres do.
	writeFile(t, filepath.Join(repo, ".loopforge/preview/Dockerfile"), "FROM nginx:alpine\nVOLUME /var/lib/lf-preview-it\n")
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "init"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	sha, _ := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	return repo, strings.TrimSpace(string(sha))
}

// exercisePreviewDocker deploys envID through d, opens it through Caddy on
// 127.0.0.1:port with a ticket, and tears it down.
func exercisePreviewDocker(t *testing.T, d *Daemon, envID, port, secret, repo, sha string) {
	t.Helper()
	ctx := t.Context()
	defer d.previewTeardown(ctx, envID)
	inv := &domain.RunnerInvocation{Repositories: []domain.RunnerRepository{{CloneURL: repo, Ref: "main"}}}
	host := envID + ".preview.test"
	spec := domain.RunnerPreviewSpec{EnvID: envID, Host: host, Ref: "main", SHA: sha}
	result, err := d.previewDeploy(ctx, inv, spec)
	if err != nil || result.Status != domain.PreviewEnvReady {
		t.Fatalf("deploy: %+v %v", result, err)
	}
	if again, err := d.previewDeploy(ctx, inv, spec); err != nil || again.Seconds != 0 || again.LogsTail != "" {
		t.Fatalf("same-SHA redeploy is not a no-op: %+v %v", again, err)
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path, cookie string) (*http.Response, string) {
		req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+port+path, nil)
		req.Host = host
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: previewenv.CookieName, Value: cookie})
		}
		var resp *http.Response
		for i := 0; i < 20; i++ { // Caddy applies the reload asynchronously
			// 404 until Caddy applies the reload, 502/503 while the first upstream dial settles.
			if resp, err = client.Do(req); err == nil && resp.StatusCode != http.StatusNotFound &&
				resp.StatusCode != http.StatusBadGateway && resp.StatusCode != http.StatusServiceUnavailable {
				break
			}
			if err == nil {
				resp.Body.Close()
			}
			time.Sleep(250 * time.Millisecond)
		}
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(body)
	}
	if resp, _ := get("/", ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", resp.StatusCode)
	}
	ticket, _ := previewenv.MintTicket([]byte(secret), envID, time.Now())
	resp, _ := get("/?__lf="+ticket, "")
	if resp.StatusCode != http.StatusFound || len(resp.Cookies()) == 0 {
		t.Fatalf("ticket: %d %v", resp.StatusCode, resp.Header)
	}
	if resp, body := get("/", resp.Cookies()[0].Value); resp.StatusCode != http.StatusOK || !strings.Contains(body, "nginx") {
		t.Fatalf("with cookie: %d %q", resp.StatusCode, body)
	}

	if ids, err := previewImageIDs(ctx, envID); err != nil || len(ids) != 1 {
		t.Fatalf("built image not labelled: %v %v", ids, err)
	}
	var state previewState
	raw, _ := os.ReadFile(filepath.Join(d.previewDir(envID), "state.json"))
	if err := json.Unmarshal(raw, &state); err != nil || len(state.AnonymousVolumes) != 1 {
		t.Fatalf("image VOLUME not recorded: %s %v", raw, err)
	}
	anonymous := state.AnonymousVolumes[0]
	if out := docker(t, "volume", "inspect", "-f", "{{json .Labels}}", anonymous); strings.Contains(out, previewLabel) {
		t.Fatalf("anonymous volume unexpectedly labelled: %s", out)
	}
	// Its leftover is counted while it exists.
	if left, err := previewLeftover(ctx, envID, state.AnonymousVolumes); err != nil || left.Volumes < 1 {
		t.Fatalf("anonymous volume not counted: %+v %v", left, err)
	}
	// The container goes away on its own (orphan removed by a redeploy,
	// crash, manual cleanup): down -v can no longer see the volume, only
	// the name recorded at deploy can.
	for _, id := range strings.Fields(docker(t, "ps", "-aq", "--filter", "label=com.docker.compose.project="+previewProject(envID))) {
		docker(t, "rm", "-f", id)
	}
	if out, err := exec.Command("docker", "volume", "inspect", anonymous).CombinedOutput(); err != nil {
		t.Fatalf("anonymous volume gone with its container, the test no longer covers the leak: %s", out)
	}
	down, err := d.previewTeardown(ctx, envID)
	if err != nil || down.Status != domain.PreviewEnvDestroyed || down.Leftover == nil || *down.Leftover != (domain.RunnerPreviewLeftover{}) {
		t.Fatalf("teardown: %+v %v", down, err)
	}
	if out, err := exec.Command("docker", "volume", "inspect", anonymous).CombinedOutput(); err == nil {
		t.Fatalf("anonymous volume %s left after teardown: %s", anonymous, out)
	}
	if again, err := d.previewTeardown(ctx, envID); err != nil || again.Status != domain.PreviewEnvDestroyed {
		t.Fatalf("second teardown: %+v %v", again, err)
	}
	if _, err := os.Stat(d.previewDir(envID)); !os.IsNotExist(err) {
		t.Fatalf("preview dir left: %v", err)
	}
}

func freeTCPPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %v: %v %s", args, err, out)
	}
	return string(out)
}
