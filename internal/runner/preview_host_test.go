package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/deploy"
	"agentflow/internal/domain"
	"agentflow/internal/previewenv"
)

// fakePreviewDocker stands in for the docker CLI of the edge stack.
type fakePreviewDocker struct {
	mu       sync.Mutex
	calls    [][]string
	envs     [][]string
	gateway  string
	gwErr    error
	running  bool
	workdir  string
	routes   string // source of the Caddy /etc/caddy/routes mount
	upCalled int
}

func (f *fakePreviewDocker) run(_ context.Context, env []string, args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, args)
	f.envs = append(f.envs, env)
	switch {
	case slices.Equal(args[:3], []string{"network", "inspect", "bridge"}):
		return f.gateway, f.gwErr
	case args[0] == "inspect" && strings.Contains(strings.Join(args, " "), "Mounts"):
		return f.routes + "\n", nil
	case args[0] == "inspect":
		if f.workdir == "" && !f.running {
			return "Error: No such object", errors.New("exit status 1")
		}
		state := "false"
		if f.running {
			state = "true"
		}
		return state + "|" + f.workdir + "\n", nil
	case args[0] == "compose":
		f.upCalled++
		f.running = true
		f.workdir = filepath.Dir(args[slices.Index(args, "-f")+1])
		f.routes = filepath.Join(filepath.Dir(f.workdir), "caddy", "routes")
		return "", nil
	}
	return "", nil
}

func (f *fakePreviewDocker) called(prefix ...string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, call := range f.calls {
		if len(call) >= len(prefix) && slices.Equal(call[:len(prefix)], prefix) {
			n++
		}
	}
	return n
}

func useFakePreviewDocker(t *testing.T, f *fakePreviewDocker) {
	t.Helper()
	previous := previewHostDocker
	previewHostDocker = f.run
	t.Cleanup(func() { previewHostDocker = previous })
}

func previewHostDaemon(t *testing.T) *Daemon {
	t.Helper()
	return &Daemon{cfg: Config{PreviewHost: true, PreviewRoot: filepath.Join(t.TempDir(), "lfpreview"), PreviewCaddy: defaultPreviewCaddy, PreviewAuthUpstream: defaultPreviewAuthUpstream}}
}

func TestPreparePreviewHostDefaultsAndEdgeStack(t *testing.T) {
	fake := &fakePreviewDocker{gateway: "172.17.0.1 "}
	useFakePreviewDocker(t, fake)
	d := previewHostDaemon(t)
	if err := d.preparePreviewHost(t.Context()); err != nil {
		t.Fatal(err)
	}
	if d.cfg.PreviewAuthAddr != "172.17.0.1:9001" || d.cfg.PreviewEdgePort != defaultPreviewEdgePort {
		t.Fatalf("defaults: addr=%s port=%d", d.cfg.PreviewAuthAddr, d.cfg.PreviewEdgePort)
	}
	edge := filepath.Join(d.cfg.PreviewRoot, "edge")
	for name, want := range deploy.PreviewEdgeFiles() {
		if got, err := os.ReadFile(filepath.Join(edge, name)); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s not written from the embedded copy: %v", name, err)
		}
	}
	for _, dir := range []string{"caddy/routes", "previews"} {
		if _, err := os.Stat(filepath.Join(d.cfg.PreviewRoot, dir)); err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
	}
	up := slices.IndexFunc(fake.calls, func(c []string) bool { return c[0] == "compose" })
	if want := []string{"compose", "-p", previewEdgeProject, "-f", filepath.Join(edge, "compose.yaml"), "up", "-d"}; up < 0 || !slices.Equal(fake.calls[up], want) {
		t.Fatalf("compose call = %v", fake.calls)
	}
	if env := fake.envs[up]; !slices.Contains(env, "LOOPFORGE_PREVIEW_ROOT="+d.cfg.PreviewRoot) || !slices.Contains(env, "LF_PREVIEW_EDGE_PORT=8088") {
		t.Fatalf("compose env misses root/port: %v", env)
	}

	if fake.called("inspect", "-f", `{{range .Mounts}}{{if eq .Destination "/etc/caddy/routes"}}{{.Source}}{{end}}{{end}}`) != 0 {
		t.Fatal("self-managed edge stack had its mounts checked")
	}
	// Again with nothing changed: compose may confirm, Caddy is not reloaded.
	if err := d.ensurePreviewEdgeStack(t.Context()); err != nil {
		t.Fatal(err)
	}
	if fake.called("exec", defaultPreviewCaddy, "caddy", "reload") != 0 {
		t.Fatal("unchanged Caddyfile reloaded Caddy")
	}
	// A changed Caddyfile is rewritten in place and reloaded.
	caddyfile := filepath.Join(edge, "Caddyfile")
	if err := os.WriteFile(caddyfile, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(caddyfile)
	if err := d.ensurePreviewEdgeStack(t.Context()); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(caddyfile)
	if got, _ := os.ReadFile(caddyfile); !bytes.Equal(got, deploy.PreviewEdgeFiles()["Caddyfile"]) || !os.SameFile(before, after) {
		t.Fatal("Caddyfile not restored in place")
	}
	if fake.called("exec", defaultPreviewCaddy, "caddy", "reload") != 1 {
		t.Fatal("changed Caddyfile was not reloaded")
	}

	// A running Caddy this runner did not start is left alone, as long as it
	// reads routes from this runner's root.
	fake.workdir = "/opt/manual/preview-edge"
	ups := fake.upCalled
	if err := d.ensurePreviewEdgeStack(t.Context()); err != nil || fake.upCalled != ups {
		t.Fatalf("manual Caddy touched: %v (up %d -> %d)", err, ups, fake.upCalled)
	}
	// Docker Desktop reports the VM-side source; it is the same directory.
	resolved, _ := filepath.EvalSymlinks(filepath.Join(d.cfg.PreviewRoot, "caddy", "routes"))
	fake.routes = "/host_mnt" + resolved
	if err := d.ensurePreviewEdgeStack(t.Context()); err != nil {
		t.Fatalf("/host_mnt source rejected: %v", err)
	}
	if dockerHostPath("/srv/x") != "/srv/x" || dockerHostPath("/host_mnt/private/var/x") != "/private/var/x" {
		t.Fatal("dockerHostPath")
	}
	fake.routes = "/srv/other/caddy/routes"
	if err := d.ensurePreviewEdgeStack(t.Context()); err == nil || !strings.Contains(err.Error(), "/srv/other/caddy/routes") || !strings.Contains(err.Error(), "LOOPFORGE_PREVIEW_ROOT") {
		t.Fatalf("routes mismatch accepted: %v", err)
	}
	if fake.upCalled != ups {
		t.Fatal("mismatched manual Caddy was replaced")
	}

	// Explicit settings win over the derived ones.
	explicit := previewHostDaemon(t)
	explicit.cfg.PreviewAuthAddr, explicit.cfg.PreviewEdgePort = "127.0.0.1:9100", 9088
	fake.running, fake.workdir = false, ""
	if err := explicit.preparePreviewHost(t.Context()); err != nil || explicit.cfg.PreviewAuthAddr != "127.0.0.1:9100" {
		t.Fatalf("explicit: %v %s", err, explicit.cfg.PreviewAuthAddr)
	}
	last := -1
	for i, c := range fake.calls {
		if c[0] == "compose" {
			last = i
		}
	}
	if up := fake.envs[last]; !slices.Contains(up, "LF_PREVIEW_EDGE_PORT=9088") {
		t.Fatalf("edge port not passed: %v", up)
	}
	if previewAuthPort("host.docker.internal:9301") != "9301" || previewAuthPort("bad") != defaultPreviewAuthPort {
		t.Fatal("verify port not taken from the upstream")
	}
}

func TestPreparePreviewHostFailures(t *testing.T) {
	fake := &fakePreviewDocker{gwErr: errors.New("exit status 1"), gateway: "Cannot connect to the Docker daemon"}
	useFakePreviewDocker(t, fake)
	if err := previewHostDaemon(t).preparePreviewHost(t.Context()); err == nil ||
		!strings.Contains(err.Error(), "docker network inspect bridge") || !strings.Contains(err.Error(), "LOOPFORGE_PREVIEW_AUTH_ADDR") {
		t.Fatalf("gateway failure: %v", err)
	}
	fake.gwErr, fake.gateway = nil, " fd00::1 "
	if err := previewHostDaemon(t).preparePreviewHost(t.Context()); err == nil || !strings.Contains(err.Error(), "no IPv4 gateway") {
		t.Fatalf("no IPv4 gateway: %v", err)
	}
	// Not a preview host: nothing derived, docker never called.
	fake.calls = nil
	plain := &Daemon{cfg: Config{PreviewRoot: t.TempDir()}}
	if err := plain.preparePreviewHost(t.Context()); err != nil || plain.cfg.PreviewAuthAddr != "" || len(fake.calls) != 0 {
		t.Fatalf("plain runner: %v %q %v", err, plain.cfg.PreviewAuthAddr, fake.calls)
	}
	// A preview root this user cannot create explains how to fix it.
	blocked := previewHostDaemon(t)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	blocked.cfg.PreviewRoot = filepath.Join(file, "lfpreview")
	fake.gateway = "172.17.0.1"
	if err := blocked.preparePreviewHost(t.Context()); err == nil || !strings.Contains(err.Error(), "sudo mkdir -p") {
		t.Fatalf("unwritable root: %v", err)
	}
}

// A preview host without LOOPFORGE_PREVIEW_SECRET binds its verify listener
// but serves nothing until the platform hands it the secret; rotations are
// swapped in without a restart.
func TestPreviewHostFetchesAndRotatesSecret(t *testing.T) {
	var mu sync.Mutex
	config := PreviewConfigResponse{}
	var fetches atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/runners/self/preview-config" || r.Header.Get("Authorization") != "Bearer afr_session" {
			http.Error(w, "unexpected", http.StatusUnauthorized)
			return
		}
		fetches.Add(1)
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(w).Encode(config)
	}))
	defer server.Close()
	client := NewClient(server.URL)
	client.SetSession("afr_session")
	d := &Daemon{client: client, cfg: Config{PreviewHost: true, PreviewAuthAddr: "127.0.0.1:0", PreviewCaddy: defaultPreviewCaddy}}
	if err := d.startPreviewAuth(t.Context()); err != nil {
		t.Fatal(err)
	}
	verify := func(ticketSecret string) int {
		ticket, _ := previewenv.MintTicket([]byte(ticketSecret), "pe-0123456789", time.Now())
		req := httptest.NewRequest(http.MethodGet, "/verify?env=pe-0123456789", nil)
		req.Header.Set("X-Forwarded-Uri", "/?"+previewenv.TicketParam+"="+ticket)
		rec := httptest.NewRecorder()
		d.previewAuth.ServeHTTP(rec, req)
		return rec.Code
	}
	verifyCookie := func(cookieSecret string) int {
		cookie, _ := previewenv.MintCookie([]byte(cookieSecret), "pe-0123456789", time.Now())
		req := httptest.NewRequest(http.MethodGet, "/verify?env=pe-0123456789", nil)
		req.AddCookie(&http.Cookie{Name: previewenv.CookieName, Value: cookie})
		rec := httptest.NewRecorder()
		d.previewAuth.ServeHTTP(rec, req)
		return rec.Code
	}
	first, second, third := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	if d.previewAuth.ready() || verify(first) != http.StatusServiceUnavailable {
		t.Fatal("waiting listener must not authorize anything")
	}
	if err := d.requirePreviewHostReady(t.Context()); err == nil || !strings.Contains(err.Error(), "preview host") {
		t.Fatalf("deploy before designation: %v", err)
	}
	if report := d.previewHostReport(t.Context()); report == nil || report.Verify != domain.PreviewVerifyWaiting || report.ConfigVersion != 0 || report.SecretSource != domain.PreviewSecretPlatform {
		t.Fatalf("waiting report = %+v", report)
	}

	mu.Lock()
	config = PreviewConfigResponse{PreviewHost: true, Version: 3, Secret: first}
	mu.Unlock()
	d.syncPreviewConfig(t.Context(), 3)
	if !d.previewAuth.ready() || verify(first) != http.StatusFound || d.previewConfigVersion.Load() != 3 {
		t.Fatal("secret not installed")
	}
	n := fetches.Load()
	d.syncPreviewConfig(t.Context(), 3)
	if fetches.Load() != n {
		t.Fatal("unchanged version fetched again")
	}
	if report := d.previewHostReport(t.Context()); report.Verify != domain.PreviewVerifyListening || report.ConfigVersion != 3 {
		t.Fatalf("listening report = %+v", report)
	}

	mu.Lock()
	config = PreviewConfigResponse{PreviewHost: true, Version: 4, Secret: second, Grace: true}
	mu.Unlock()
	d.syncPreviewConfig(t.Context(), 4)
	if verify(first) != http.StatusUnauthorized || verify(second) != http.StatusFound {
		t.Fatal("rotation not applied in place")
	}
	// grace:true (a graceful rotation): the old secret's cookies still pass.
	if verifyCookie(first) != http.StatusOK || verifyCookie(second) != http.StatusOK {
		t.Fatal("graceful rotation refused the old cookie")
	}
	if err := d.requirePreviewHostReady(t.Context()); err != nil {
		t.Fatal(err)
	}
	// grace:false (immediate rotation): the replaced secret's cookies are
	// refused at once, and so is the earlier grace secret.
	mu.Lock()
	config = PreviewConfigResponse{PreviewHost: true, Version: 5, Secret: third, Grace: false}
	mu.Unlock()
	d.syncPreviewConfig(t.Context(), 5)
	if verifyCookie(second) != http.StatusUnauthorized || verifyCookie(first) != http.StatusUnauthorized || verifyCookie(third) != http.StatusOK {
		t.Fatal("immediate rotation kept an old cookie valid")
	}

	d.syncPreviewConfig(t.Context(), 0)
	if d.previewAuth.ready() || verify(third) != http.StatusServiceUnavailable {
		t.Fatal("secret kept after the runner stopped being the preview host")
	}

	// An explicit LOOPFORGE_PREVIEW_SECRET is never replaced or fetched.
	pinned := &Daemon{client: client, cfg: Config{PreviewHost: true, PreviewAuthAddr: "127.0.0.1:0", PreviewSecret: first}}
	if err := pinned.startPreviewAuth(t.Context()); err != nil {
		t.Fatal(err)
	}
	n = fetches.Load()
	pinned.syncPreviewConfig(t.Context(), 9)
	pinned.syncPreviewConfig(t.Context(), 0)
	if fetches.Load() != n || !pinned.previewAuth.ready() {
		t.Fatal("explicit secret was touched")
	}
	if report := pinned.previewHostReport(t.Context()); report.SecretSource != domain.PreviewSecretExplicit {
		t.Fatalf("explicit secret not reported: %+v", report)
	}
	// Without --preview-host the old rule holds: a secret is required.
	if err := (&Daemon{cfg: Config{PreviewAuthAddr: "127.0.0.1:0"}}).startPreviewAuth(t.Context()); err == nil {
		t.Fatal("manual setup without a secret was accepted")
	}
	if (&Daemon{}).previewHostReport(t.Context()) != nil {
		t.Fatal("ordinary runner reported a preview host")
	}
}

// After a rotation, cookies signed with the old secret stay valid for
// previewenv.RotationGrace; tickets need the new secret.
func TestPreviewAuthRotationGrace(t *testing.T) {
	oldSecret, newSecret := []byte(strings.Repeat("o", 64)), []byte(strings.Repeat("n", 64))
	now := time.Now()
	auth := newPreviewAuth(oldSecret)
	auth.now = func() time.Time { return now }
	const env = "pe-0123456789"
	oldCookie, _ := previewenv.MintCookie(oldSecret, env, now)
	verify := func(cookie, ticketSecret []byte) int {
		req := httptest.NewRequest(http.MethodGet, "/verify?env="+env, nil)
		if cookie != nil {
			req.AddCookie(&http.Cookie{Name: previewenv.CookieName, Value: string(cookie)})
		}
		if ticketSecret != nil {
			ticket, _ := previewenv.MintTicket(ticketSecret, env, auth.now())
			req.Header.Set("X-Forwarded-Uri", "/?"+previewenv.TicketParam+"="+ticket)
		}
		rec := httptest.NewRecorder()
		auth.ServeHTTP(rec, req)
		return rec.Code
	}
	auth.setSecret(newSecret)
	if verify([]byte(oldCookie), nil) != http.StatusOK {
		t.Fatal("old cookie refused inside the grace window")
	}
	if verify(nil, oldSecret) != http.StatusUnauthorized || verify(nil, newSecret) != http.StatusFound {
		t.Fatal("tickets must use the new secret only")
	}
	// Setting the same secret again does not move the grace window.
	auth.setSecret(newSecret)
	now = now.Add(previewenv.RotationGrace + time.Second)
	if verify([]byte(oldCookie), nil) != http.StatusUnauthorized {
		t.Fatal("old cookie accepted after the grace window")
	}
	// An immediate rotation refuses the old cookie at once.
	immediate := newPreviewAuth(oldSecret)
	immediate.now = auth.now
	immediate.rotateSecret(newSecret, false)
	stillValid, _ := previewenv.MintCookie(oldSecret, env, now)
	auth2 := auth
	auth = immediate
	if verify([]byte(stillValid), nil) != http.StatusUnauthorized || verify(nil, newSecret) != http.StatusFound {
		t.Fatal("immediate rotation kept the old cookie valid")
	}
	auth = auth2
	// Losing the preview host role drops both secrets.
	auth.setSecret(nil)
	if auth.previous.Load() != nil || verify(nil, newSecret) != http.StatusServiceUnavailable {
		t.Fatal("secrets kept after clearing")
	}
}
