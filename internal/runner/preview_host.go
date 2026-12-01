package runner

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"agentflow/deploy"
	"agentflow/internal/domain"
	"agentflow/internal/previewenv"
)

// Runner side of --preview-host (docs/proposals/compose-preview-environments.md §9):
// derive the defaults the manual setup asked for, run the edge stack from
// deploy/preview-edge, report the host in heartbeats and fetch the shared
// secret from the platform once an administrator picks this runner.

const (
	defaultPreviewEdgePort  = 8088
	defaultPreviewAuthPort  = "9001"
	previewEdgeProject      = "lf-preview-edge"
	previewComposeWorkdirLb = "com.docker.compose.project.working_dir"
)

// previewHostDocker runs the docker CLI for the edge stack; tests replace it.
var previewHostDocker = previewDocker

// preparePreviewHost fills the --preview-host defaults and starts the edge
// stack. Any failure stops the runner: a preview host without its edge or
// verify address would accept deploys that nobody can open.
func (d *Daemon) preparePreviewHost(ctx context.Context) error {
	if !d.cfg.PreviewHost {
		return nil
	}
	if d.cfg.PreviewEdgePort == 0 {
		d.cfg.PreviewEdgePort = defaultPreviewEdgePort
	}
	if d.cfg.PreviewAuthAddr == "" {
		gateway, err := dockerBridgeGateway(ctx)
		if err != nil {
			return fmt.Errorf("--preview-host: %w; is Docker installed and usable by this user? Set LOOPFORGE_PREVIEW_AUTH_ADDR to choose the verify address yourself", err)
		}
		d.cfg.PreviewAuthAddr = net.JoinHostPort(gateway, previewAuthPort(d.cfg.PreviewAuthUpstream))
	}
	if err := d.ensurePreviewEdgeStack(ctx); err != nil {
		return fmt.Errorf("--preview-host: edge stack: %w", err)
	}
	d.previewHostIP = previewHostIP()
	log.Printf("preview host: root %s, edge port %d, verify %s, host IP %s", d.cfg.PreviewRoot, d.cfg.PreviewEdgePort, d.cfg.PreviewAuthAddr, firstPreviewSetting(d.previewHostIP, "unknown"))
	return nil
}

// dockerBridgeGateway is the IPv4 gateway of the default bridge network
// (docker0): host.docker.internal:host-gateway resolves to it, so Caddy
// reaches a listener there and nothing outside the host does.
func dockerBridgeGateway(ctx context.Context) (string, error) {
	out, err := previewHostDocker(ctx, nil, "network", "inspect", "bridge", "--format", "{{range .IPAM.Config}}{{.Gateway}} {{end}}")
	if err != nil {
		return "", fmt.Errorf("read the docker bridge gateway (docker network inspect bridge): %v (%s)", err, tailString(strings.TrimSpace(out), previewOutputLimit))
	}
	for _, field := range strings.Fields(out) {
		if ip := net.ParseIP(field); ip != nil && ip.To4() != nil {
			return ip.String(), nil
		}
	}
	return "", fmt.Errorf("the docker bridge network has no IPv4 gateway (got %q)", strings.TrimSpace(out))
}

// previewAuthPort keeps the verify listener on the port Caddy routes call.
func previewAuthPort(upstream string) string {
	if _, port, err := net.SplitHostPort(upstream); err == nil && port != "" {
		return port
	}
	return defaultPreviewAuthPort
}

// ensurePreviewEdgeStack writes the embedded compose file and Caddyfile to
// <root>/edge and runs them as compose project lf-preview-edge. Rerunning is
// idempotent: compose leaves an unchanged container alone, and a changed
// Caddyfile is reloaded. A running Caddy this runner did not start (the
// manual install) is used as it is.
func (d *Daemon) ensurePreviewEdgeStack(ctx context.Context) error {
	root := d.cfg.PreviewRoot
	dir := filepath.Join(root, "edge")
	for _, path := range []string{dir, filepath.Join(root, "caddy", "routes"), filepath.Join(root, "previews")} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			return fmt.Errorf("%w (create it once for this user: sudo mkdir -p %s && sudo chown -R $(id -u) %s)", err, root, root)
		}
	}
	caddyfileChanged := false
	for name, content := range deploy.PreviewEdgeFiles() {
		path := filepath.Join(dir, name)
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, content) {
			continue
		}
		// Rewrite in place: Caddy bind-mounts the file, and a rename would
		// leave the container on the old inode.
		if err := os.WriteFile(path, content, 0o644); err != nil {
			return err
		}
		caddyfileChanged = caddyfileChanged || name == "Caddyfile"
	}
	running, workdir := d.previewCaddyState(ctx)
	if running && !samePreviewDir(workdir, dir) {
		log.Printf("preview host: using the running %s container, which this runner did not start", d.cfg.PreviewCaddy)
		return d.checkPreviewCaddyRoutes(ctx)
	}
	if d.cfg.PreviewCaddy != defaultPreviewCaddy {
		return fmt.Errorf("Caddy container %s is not running, and the edge stack this runner starts is always named %s (unset LOOPFORGE_PREVIEW_CADDY)", d.cfg.PreviewCaddy, defaultPreviewCaddy)
	}
	env := append(os.Environ(), "LOOPFORGE_PREVIEW_ROOT="+root, "LF_PREVIEW_EDGE_PORT="+strconv.Itoa(d.cfg.PreviewEdgePort))
	if out, err := previewHostDocker(ctx, env, "compose", "-p", previewEdgeProject, "-f", filepath.Join(dir, "compose.yaml"), "up", "-d"); err != nil {
		return fmt.Errorf("docker compose up: %v (%s)", err, tailString(out, previewOutputLimit))
	}
	if running && caddyfileChanged {
		if out, err := previewHostDocker(ctx, nil, "exec", d.cfg.PreviewCaddy, "caddy", "reload", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"); err != nil {
			return fmt.Errorf("caddy reload: %v (%s)", err, tailString(out, previewOutputLimit))
		}
	}
	if up, _ := d.previewCaddyState(ctx); !up {
		logs, _ := previewHostDocker(ctx, nil, "logs", "--tail", "20", d.cfg.PreviewCaddy)
		return fmt.Errorf("%s is not running after docker compose up (port %d taken?): %s", d.cfg.PreviewCaddy, d.cfg.PreviewEdgePort, tailString(logs, previewOutputLimit))
	}
	// The mounts of the stack this runner started come from the embedded
	// compose file, so only a Caddy it did not start is checked.
	return nil
}

// checkPreviewCaddyRoutes refuses a Caddy that reads its routes from another
// directory than the one this runner writes to: every preview would be 404.
func (d *Daemon) checkPreviewCaddyRoutes(ctx context.Context) error {
	want := filepath.Join(d.cfg.PreviewRoot, "caddy", "routes")
	out, err := previewHostDocker(ctx, nil, "inspect", "-f", `{{range .Mounts}}{{if eq .Destination "/etc/caddy/routes"}}{{.Source}}{{end}}{{end}}`, d.cfg.PreviewCaddy)
	if err != nil {
		return fmt.Errorf("inspect %s mounts: %v (%s)", d.cfg.PreviewCaddy, err, tailString(strings.TrimSpace(out), previewOutputLimit))
	}
	if got := strings.TrimSpace(out); !samePreviewDir(dockerHostPath(got), want) {
		return fmt.Errorf("%s reads its routes from %q, but this runner writes them to %s: start it with LOOPFORGE_PREVIEW_ROOT=%s or set LOOPFORGE_PREVIEW_ROOT to match", d.cfg.PreviewCaddy, got, want, d.cfg.PreviewRoot)
	}
	return nil
}

// previewCaddyState reports whether the Caddy container runs and which
// compose working directory started it.
func (d *Daemon) previewCaddyState(ctx context.Context) (bool, string) {
	out, err := previewHostDocker(ctx, nil, "inspect", "-f", "{{.State.Running}}|{{index .Config.Labels \""+previewComposeWorkdirLb+"\"}}", d.cfg.PreviewCaddy)
	if err != nil {
		return false, ""
	}
	state, workdir, _ := strings.Cut(strings.TrimSpace(out), "|")
	return state == "true", workdir
}

// dockerHostPath maps a bind mount source as Docker Desktop reports it
// (/host_mnt/<host path>) back to the host path; Linux sources are unchanged.
func dockerHostPath(source string) string {
	if rest, ok := strings.CutPrefix(source, "/host_mnt/"); ok {
		return "/" + rest
	}
	return source
}

func samePreviewDir(a, b string) bool {
	if a == "" {
		return false
	}
	if a == b {
		return true
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// previewHostIP is the primary outbound IPv4, used for the default sslip.io
// URL. Connecting a UDP socket sends nothing; it only picks the route.
// ponytail: the interface fallback may pick a bridge or VPN address on
// multi-homed hosts; the administrator edits the URL template then.
func previewHostIP() string {
	if conn, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		addr, _ := conn.LocalAddr().(*net.UDPAddr)
		conn.Close()
		if addr != nil && addr.IP.To4() != nil && !addr.IP.IsLoopback() {
			return addr.IP.String()
		}
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
			return n.IP.String()
		}
	}
	return ""
}

// previewHostReport is the heartbeat's previewHost field; nil unless this
// runner runs with --preview-host.
func (d *Daemon) previewHostReport(ctx context.Context) *domain.RunnerPreviewHost {
	if !d.cfg.PreviewHost {
		return nil
	}
	report := &domain.RunnerPreviewHost{HostIP: d.previewHostIP, EdgePort: d.cfg.PreviewEdgePort, ConfigVersion: d.previewConfigVersion.Load(), SecretSource: domain.PreviewSecretPlatform}
	if d.cfg.PreviewSecret != "" {
		report.SecretSource = domain.PreviewSecretExplicit
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	report.CaddyRunning, _ = d.previewCaddyState(ctx)
	if !report.CaddyRunning {
		report.Error = d.cfg.PreviewCaddy + " is not running"
	}
	switch {
	case d.previewAuth.ready():
		report.Verify = domain.PreviewVerifyListening
	case d.previewAuth != nil:
		report.Verify = domain.PreviewVerifyWaiting
	}
	return report
}

// syncPreviewConfig follows the preview configuration version a heartbeat
// returns: 0 drops the secret, any other change fetches it again and swaps
// it into the running verify listener. A negative version forces a fetch.
// An explicit LOOPFORGE_PREVIEW_SECRET is never replaced.
func (d *Daemon) syncPreviewConfig(ctx context.Context, version int64) {
	if !d.cfg.PreviewHost || d.previewAuth == nil || d.cfg.PreviewSecret != "" {
		return
	}
	d.previewConfigMu.Lock()
	defer d.previewConfigMu.Unlock()
	if version == d.previewConfigVersion.Load() {
		return
	}
	drop := func(reason string) {
		if d.previewAuth.ready() {
			log.Printf("preview host: %s; verify listener waiting", reason)
		}
		d.previewAuth.setSecret(nil)
		d.previewConfigVersion.Store(0)
	}
	if version == 0 {
		drop("no longer the platform preview host")
		return
	}
	cfg, err := d.client.PreviewConfig(ctx)
	if err != nil {
		log.Printf("preview host: fetch preview config: %v", err)
		return
	}
	if !cfg.PreviewHost || len(cfg.Secret) < previewenv.MinSecretLen {
		drop("not the platform preview host")
		return
	}
	d.previewAuth.rotateSecret([]byte(cfg.Secret), cfg.Grace)
	d.previewConfigVersion.Store(cfg.Version)
	log.Printf("preview host: chosen as the platform preview host (config version %d), verify listener active", cfg.Version)
	// Report the new version at once: the control plane signs tickets with
	// the previous secret until it sees it.
	select {
	case d.heartbeatWake <- struct{}{}:
	default:
	}
}

// requirePreviewHostReady refuses a deploy a --preview-host runner could not
// serve: without the secret every request to the preview answers 503.
func (d *Daemon) requirePreviewHostReady(ctx context.Context) error {
	if !d.cfg.PreviewHost || d.previewAuth.ready() {
		return nil
	}
	d.syncPreviewConfig(ctx, -1)
	if d.previewAuth.ready() {
		return nil
	}
	return fmt.Errorf("this runner has not been chosen as the preview host yet: a platform administrator sets it on the 执行机器 page")
}
