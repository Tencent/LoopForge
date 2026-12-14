package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/notification"
	"agentflow/internal/preview"
	"agentflow/internal/runner"
	"agentflow/internal/runtime"
)

func TestRunnerNativePreviewStreamsIndependentlyOfWorkspaceControl(t *testing.T) {
	t.Setenv("AGENTFLOW_SESSION_SECRET", "runner-preview-integration-test")
	t.Setenv("AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN", "runner-preview-test-bootstrap")
	h, owner, _, _, _ := sharedWorkbenchFixture(t)
	bg := &Background{}
	engine := engine.New(h.repo, runtime.NewManager(t.TempDir()))
	// On macOS the 208 simultaneous TCP dials can overflow the loopback
	// listen queue before the handler sees them. Admit connections in small
	// batches there, then release every module to the real router together.
	// The runner, control requests and upstream server bypass this gate.
	const modules = 208
	const batch = 8
	const stageConnections = goruntime.GOOS == "darwin"
	entered := make(chan struct{}, modules)
	release := make(chan struct{})
	releaseModules := sync.OnceFunc(func() { close(release) })
	defer releaseModules()
	router := newWithNotifications(h.repo, engine, nil, "", "", notification.New(h.repo), bg, nil)
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if stageConnections && strings.HasPrefix(filepath.Base(r.URL.Path), "module-") {
			entered <- struct{}{}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		router.ServeHTTP(w, r)
	}))
	t.Cleanup(platform.Close)

	root := t.TempDir()
	statePath := filepath.Join(root, "runner.json")
	d, err := runner.New(runner.Config{
		ServerURL: platform.URL, BootstrapToken: "runner-preview-test-bootstrap",
		StatePath: statePath, Name: "preview-integration",
		DefaultWorkspaceRoot: root, DisableAutoUpdate: true, MaxConcurrency: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	runnerDone := make(chan error, 1)
	go func() { runnerDone <- d.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-runnerDone:
		case <-time.After(5 * time.Second):
			t.Error("runner did not stop")
		}
	})
	var id string
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
		runners := h.repo.Runners()
		if len(runners) == 1 && bg.runnerControls.previewTunnel(runners[0].ID) != nil {
			id = runners[0].ID
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if id == "" {
		t.Fatal("runner preview connection did not negotiate")
	}
	state, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		Token string `json:"sessionToken"`
	}
	if err := json.Unmarshal(state, &session); err != nil || session.Token == "" {
		t.Fatal("runner registration did not persist a session")
	}
	replaced, err := http.NewRequestWithContext(ctx, http.MethodGet, platform.URL+preview.RunnerTunnelPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	replaced.Header.Set("Authorization", "Bearer "+session.Token)
	replaced.Header.Set(preview.RunnerTunnelConnection, "replaced-control-connection")
	response, err := platform.Client().Do(replaced)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("preview registration from a replaced control connection returned HTTP %d", response.StatusCode)
	}

	const previewRun = "runner-preview-burst"
	const otherRun = "runner-preview-other-workspace"
	for _, runID := range []string{previewRun, otherRun} {
		run := domain.Run{ID: runID, Status: "waiting", ExecutionContext: domain.TelemetryContext{
			ProjectID: "workbench", ExecutionMode: domain.ExecutionModeRunner,
			ExecutionRunnerID: id, RunnerWorkspaceLayout: domain.RunnerWorkspaceLayoutShared,
		}}
		if err := h.repo.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	otherRoot := filepath.Join(root, "runs", otherRun, "workspace")
	if err := os.MkdirAll(otherRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherRoot, "control-marker.txt"), []byte("runner control"), 0o600); err != nil {
		t.Fatal(err)
	}
	fakeHostBrowser(t, previewRun)

	started := make(chan struct{}, modules)
	finish := make(chan struct{})
	var finishOnce sync.Once
	unblock := func() { finishOnce.Do(func() { close(finish) }) }
	defer unblock()
	binaryBody := bytes.Repeat([]byte{0, 255, 2, 253}, 30<<10)
	cancelStarted, cancelSeen := make(chan struct{}, 1), make(chan struct{}, 1)
	dev := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/large.bin":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(binaryBody)
		case "/truncated.bin":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", "128")
			_, _ = io.WriteString(w, "short")
		case "/cancel":
			cancelStarted <- struct{}{}
			<-r.Context().Done()
			cancelSeen <- struct{}{}
		default:
			started <- struct{}{}
			select {
			case <-r.Context().Done():
				return
			case <-finish:
			}
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = io.WriteString(w, `import "/dependency.js"; export default 1;`)
		}
	}))
	t.Cleanup(dev.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(dev.URL, "http://"))
	prefix := fmt.Sprintf("/devpreview/%s/%s", previewRun, port)
	token, err := auth.NewClientFromEnv().SignUser(&auth.User{ID: owner.ID, LoginName: owner.LoginName, AuthTime: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	get := func(ctx context.Context, path string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, platform.URL+path, nil)
		if err != nil {
			return nil, err
		}
		req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
		response, err := platform.Client().Do(req)
		if err != nil {
			return nil, err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s returned HTTP %d: %s", path, response.StatusCode, body)
		}
		return body, err
	}
	results := make(chan error, modules)
	for i := range modules {
		go func() {
			body, err := get(ctx, fmt.Sprintf("%s/module-%d.js", prefix, i))
			if err == nil && !bytes.Contains(body, []byte(`import "`+prefix+`/dependency.js"`)) {
				err = fmt.Errorf("module %d import was not rewritten: %q", i, body)
			}
			results <- err
		}()
		if stageConnections && ((i+1)%batch == 0 || i+1 == modules) {
			for j := i - i%batch; j <= i; j++ {
				select {
				case <-entered:
				case err := <-results:
					t.Fatalf("module request finished before release after %d arrivals: %v", j, err)
				case <-ctx.Done():
					t.Fatalf("only %d module requests reached the test server: %v", j, ctx.Err())
				}
			}
		}
	}
	releaseModules()
	for range preview.RunnerTunnelConcurrency {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("the preview connection did not admit a full batch of modules")
		}
	}
	interactiveCtx, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	if body, err := get(interactiveCtx, "/api/runs/"+otherRun+"/workspace/tree"); err != nil || !bytes.Contains(body, []byte("control-marker.txt")) {
		t.Fatalf("workspace tree blocked by preview: %s, %v", body, err)
	}
	terminal := domain.RunnerWorkspaceRequest{
		RunID: otherRun, RunStatus: "waiting", WorkspaceLayout: domain.RunnerWorkspaceLayoutShared,
		Operation: domain.RunnerWorkspaceOperationTerminal, TerminalOwner: owner.ID,
		Terminal: &domain.WorkspaceTerminalRequest{Operation: "open", ExpiresAt: time.Now().Add(time.Minute)},
		Sandbox:  &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{Driver: "local"}},
		Workflow: &domain.WorkflowDefinition{},
	}
	if response, err := bg.runnerControls.requestWorkspace(interactiveCtx, id, terminal); err != nil || response.Status != http.StatusOK {
		t.Fatalf("workspace terminal blocked by preview: %+v, %v", response, err)
	}
	terminal.Terminal = &domain.WorkspaceTerminalRequest{Operation: "close-all"}
	if response, err := bg.runnerControls.requestWorkspace(interactiveCtx, id, terminal); err != nil || response.Status != http.StatusOK {
		t.Fatalf("close test workspace terminal: %+v, %v", response, err)
	}
	unblock()
	for range modules {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if body, err := get(ctx, prefix+"/large.bin"); err != nil || !bytes.Equal(body, binaryBody) {
		t.Fatalf("preview binary response: %d bytes, %v", len(body), err)
	}
	if _, err := get(ctx, prefix+"/truncated.bin"); err == nil || !strings.Contains(err.Error(), "HTTP 502") {
		t.Fatalf("truncated upstream response: %v", err)
	}

	requestCtx, cancelRequest := context.WithCancel(ctx)
	defer cancelRequest()
	go func() { _, _ = get(requestCtx, prefix+"/cancel") }()
	select {
	case <-cancelStarted:
	case <-ctx.Done():
		t.Fatal("the cancellable preview did not reach the sandbox")
	}
	cancelRequest()
	select {
	case <-cancelSeen:
	case <-time.After(3 * time.Second):
		t.Fatal("the sandbox did not receive the preview cancellation")
	}
}
