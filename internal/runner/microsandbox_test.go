package runner

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
)

type fakeCmdCall struct {
	name string
	args []string
}

type fakeCmdRecorder struct {
	mu    sync.Mutex
	calls []fakeCmdCall
}

func (r *fakeCmdRecorder) record(name string, args ...string) {
	r.mu.Lock()
	r.calls = append(r.calls, fakeCmdCall{name: name, args: append([]string(nil), args...)})
	r.mu.Unlock()
}

func (r *fakeCmdRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

func safeMicrosandboxTestProber() (*microsandboxProber, *fakeCmdRecorder) {
	rec := &fakeCmdRecorder{}
	p := newMicrosandboxProber()
	p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		rec.record(name, args...)
		return "", errors.New("not configured")
	}
	p.platform = func() (string, string) { return "linux", "amd64" }
	return p, rec
}

func TestMicrosandboxProbeR1Scenarios(t *testing.T) {
	t.Run("R1.1 pass with unknown versions", func(t *testing.T) {
		p, _ := safeMicrosandboxTestProber()
		var reported []domain.MicrosandboxReport
		var repMu sync.Mutex
		p.report = func(rep domain.MicrosandboxReport) {
			repMu.Lock()
			reported = append(reported, rep)
			repMu.Unlock()
		}
		p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			switch {
			case name == "msb" && len(args) == 1 && args[0] == "doctor":
				return "Host setup is ready.", nil
			case name == "docker" && len(args) == 1 && args[0] == "info":
				return "", nil
			default:
				return "", errors.New("version unavailable")
			}
		}
		rep, ok := p.runReadyRound(context.Background())
		if !ok || !*rep.DoctorReady || !*rep.DockerReady || rep.CheckedAt == nil {
			t.Fatalf("expected ready round true: %+v ok=%v", rep, ok)
		}
		if p.runVersionQuery(context.Background(), "msb") || p.runVersionQuery(context.Background(), "docker") {
			t.Fatal("failed version queries must return false")
		}
		snap := p.snapshotForHeartbeat(1)
		if snap != nil && (snap.MSBVersion != nil || snap.DockerVersion != nil) {
			t.Fatalf("unknown versions must stay nil in snapshot: %+v", snap)
		}
		repMu.Lock()
		defer repMu.Unlock()
		for _, r := range reported {
			if r.MSBVersion != nil || r.DockerVersion != nil {
				t.Fatalf("failed versions must not be reported as values: %+v", r)
			}
		}
	})

	t.Run("R1.2 msb doctor missing target text", func(t *testing.T) {
		p, _ := safeMicrosandboxTestProber()
		p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			if name == "msb" {
				return "Host setup is NOT ready. token=SECRET", nil
			}
			return "", nil
		}
		rep, ok := p.runReadyRound(context.Background())
		if !ok || *rep.DoctorReady || !*rep.DockerReady {
			t.Fatalf("expected doctor=false docker=true: %+v", rep)
		}
		if domain.BuildMicrosandboxMessage(*rep.DoctorReady, *rep.DockerReady) != domain.MicrosandboxMsgDoctor {
			t.Fatal("expected msb guide")
		}
	})

	t.Run("R1.3 docker info non-zero and timeout", func(t *testing.T) {
		p, _ := safeMicrosandboxTestProber()
		p.readyTimeout = 30 * time.Millisecond
		p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			if name == "msb" {
				return "Host setup is ready", nil
			}
			<-ctx.Done() // docker info times out
			return "", ctx.Err()
		}
		start := time.Now()
		rep, ok := p.runReadyRound(context.Background())
		if time.Since(start) > time.Second {
			t.Fatal("ready round exceeded timeout budget")
		}
		if !ok || !*rep.DoctorReady || *rep.DockerReady {
			t.Fatalf("docker timeout must fail docker only: %+v", rep)
		}
		if domain.BuildMicrosandboxMessage(*rep.DoctorReady, *rep.DockerReady) != domain.MicrosandboxMsgDocker {
			t.Fatal("expected docker guide")
		}
	})

	t.Run("R1.4 both pass versions have no minimum", func(t *testing.T) {
		p, _ := safeMicrosandboxTestProber()
		p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			switch {
			case args[0] == "doctor":
				return "prefix Host setup is ready suffix", nil
			case args[0] == "info":
				return "verbose docker info", nil
			case name == "msb":
				return "0.0.1\n", nil
			default:
				return "18.03.0\n", nil
			}
		}
		rep, ok := p.runReadyRound(context.Background())
		if !ok || !*rep.DoctorReady || !*rep.DockerReady {
			t.Fatal("expected ready")
		}
		if !p.runVersionQuery(context.Background(), "msb") || !p.runVersionQuery(context.Background(), "docker") {
			t.Fatal("valid versions must be accepted")
		}
		p.SetOnlineSeq(1)
		snap := p.snapshotForHeartbeat(1)
		if snap == nil || snap.MSBVersion == nil || *snap.MSBVersion != "0.0.1" || snap.DockerVersion == nil || *snap.DockerVersion != "18.03.0" {
			t.Fatalf("versions missing from snapshot: %+v", snap)
		}
	})

	t.Run("R1.5 unsupported platform skips all 4 commands", func(t *testing.T) {
		for _, plat := range [][2]string{{"darwin", "amd64"}, {"darwin", "x86_64"}, {"windows", "amd64"}, {"linux", "386"}} {
			p, rec := safeMicrosandboxTestProber()
			p.platform = func() (string, string) { return plat[0], plat[1] }
			if _, ok := p.runReadyRound(context.Background()); ok {
				t.Fatalf("unsupported platform %v must skip readiness", plat)
			}
			p.triggerVersions(context.Background())
			time.Sleep(20 * time.Millisecond)
			if rec.count() != 0 {
				t.Fatalf("expected 0 command calls on %v, got %d", plat, rec.count())
			}
		}
	})

	t.Run("R1.6 invalid or timeout versions stay unknown while other kept", func(t *testing.T) {
		p, _ := safeMicrosandboxTestProber()
		p.versionTimeout = 20 * time.Millisecond
		p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			if name == "msb" {
				<-ctx.Done()
				return "", ctx.Err()
			}
			return "26.1.4", nil
		}
		if p.runVersionQuery(context.Background(), "msb") {
			t.Fatal("timed out msb version must fail")
		}
		if !p.runVersionQuery(context.Background(), "docker") {
			t.Fatal("docker version must succeed independently")
		}
		for _, bad := range []string{"", "   ", "garbage", "10.1.2.3"} {
			p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) { return bad, nil }
			if p.runVersionQuery(context.Background(), "msb") {
				t.Fatalf("invalid msb version %q must be rejected", bad)
			}
		}
		snap := p.snapshotForHeartbeat(1)
		if snap == nil || snap.DockerVersion == nil || *snap.DockerVersion != "26.1.4" || snap.MSBVersion != nil {
			t.Fatalf("only docker version should be known: %+v", snap)
		}
	})

	t.Run("R1.7 command not found fails independently", func(t *testing.T) {
		p, _ := safeMicrosandboxTestProber()
		p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			if name == "msb" {
				return "", errors.New(`exec: "msb": executable file not found in $PATH`)
			}
			return "", nil
		}
		rep, ok := p.runReadyRound(context.Background())
		if !ok || *rep.DoctorReady || !*rep.DockerReady {
			t.Fatalf("msb missing must only fail msb: %+v", rep)
		}
	})

	t.Run("R1.8 both fail versions retained", func(t *testing.T) {
		p, _ := safeMicrosandboxTestProber()
		p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			switch args[0] {
			case "doctor":
				return "broken", nil
			case "info":
				return "", errors.New("exit status 1")
			case "--version":
				return "0.9.2", nil
			default:
				return "26.1.4", nil
			}
		}
		p.SetOnlineSeq(1)
		rep, ok := p.runReadyRound(context.Background())
		if !ok || *rep.DoctorReady || *rep.DockerReady {
			t.Fatalf("expected both false: %+v", rep)
		}
		if !p.runVersionQuery(context.Background(), "msb") || !p.runVersionQuery(context.Background(), "docker") {
			t.Fatal("versions must still be queryable")
		}
		snap := p.snapshotForHeartbeat(1)
		if snap.MSBVersion == nil || snap.DockerVersion == nil || snap.DoctorReady == nil || *snap.DoctorReady || *snap.DockerReady {
			t.Fatalf("expected two versions and failed checks in snapshot: %+v", snap)
		}
	})

	t.Run("fixed command argv contract", func(t *testing.T) {
		p, rec := safeMicrosandboxTestProber()
		p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			rec.record(name, args...)
			return "", nil
		}
		p.runReadyRound(context.Background())
		p.runVersionQuery(context.Background(), "msb")
		p.runVersionQuery(context.Background(), "docker")
		rec.mu.Lock()
		defer rec.mu.Unlock()
		got := map[string]int{}
		for _, c := range rec.calls {
			got[c.name+" "+strings.Join(c.args, " ")]++
		}
		want := map[string]int{
			"msb doctor": 1, "docker info": 1,
			"msb --version": 1, "docker version --format {{.Server.Version}}": 1,
		}
		if len(got) != len(want) {
			t.Fatalf("unexpected command multiset: %+v want %+v", got, want)
		}
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("command %q count %d want %d (all: %+v)", k, got[k], v, got)
			}
		}
	})
}

func TestMicrosandboxProberIntervalSingleFlightAndNonBlocking(t *testing.T) {
	if microsandboxProbeInterval != 60*time.Second || microsandboxReadyTimeout != 10*time.Second ||
		microsandboxVersionTimeout != 10*time.Second || microsandboxReportTimeout != 10*time.Second {
		t.Fatalf("centralized interval/timeout constants drifted: %v %v %v %v",
			microsandboxProbeInterval, microsandboxReadyTimeout, microsandboxVersionTimeout, microsandboxReportTimeout)
	}

	p, _ := safeMicrosandboxTestProber()
	p.interval = 30 * time.Millisecond
	p.versionTimeout = 200 * time.Millisecond
	p.readyTimeout = time.Second

	var activeRounds atomic.Int32
	var maxActive atomic.Int32
	var totalRounds atomic.Int32
	versionSlowRelease := make(chan struct{})
	t.Cleanup(func() { close(versionSlowRelease) })
	dockerVerDone := make(chan struct{}, 2)

	p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		switch args[0] {
		case "doctor":
			n := activeRounds.Add(1)
			for {
				prev := maxActive.Load()
				if n <= prev || maxActive.CompareAndSwap(prev, n) {
					break
				}
			}
			time.Sleep(15 * time.Millisecond)
			activeRounds.Add(-1)
			totalRounds.Add(1)
			return "Host setup is ready", nil
		case "info":
			return "", nil
		case "--version":
			<-versionSlowRelease // block longer than round timeout
			return "0.9.0", nil
		default:
			dockerVerDone <- struct{}{}
			return "26.1.4", nil
		}
	}
	p.SetOnlineSeq(1)

	// Concurrent triggers: max concurrent ready rounds must stay 1.
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); p.trigger() }()
	}
	wg.Wait()

	// While msb --version is still blocked, docker version and next ready round finish quickly.
	start := time.Now()
	p.runReadyRound(context.Background())
	if time.Since(start) > time.Second {
		t.Fatal("slow msb --version blocked ready round")
	}
	select {
	case <-dockerVerDone:
	case <-time.After(time.Second):
		t.Fatal("slow msb --version blocked docker version query")
	}

	// Heartbeat reads snapshot O(1) without blocking on msb --version.
	snapStart := time.Now()
	_ = p.snapshotForHeartbeat(1)
	if time.Since(snapStart) > 50*time.Millisecond {
		t.Fatal("snapshotForHeartbeat blocked on slow version query")
	}

	// Interval loop: start immediately triggers a round then repeats on ticker.
	before := totalRounds.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 110*time.Millisecond)
	defer cancel()
	done := p.start(ctx)
	<-done
	after := totalRounds.Load()
	if after-before < 2 {
		t.Fatalf("expected immediate + periodic rounds, got %d new rounds", after-before)
	}
	if maxActive.Load() > 1 {
		t.Fatalf("ready rounds overlapped: maxActive=%d", maxActive.Load())
	}
}

func TestMicrosandboxHoneypotNoSecretLeak(t *testing.T) {
	p, _ := safeMicrosandboxTestProber()
	var logBuf strings.Builder
	var logMu sync.Mutex
	p.logf = func(format string, args ...any) {
		logMu.Lock()
		logBuf.WriteString(format)
		logBuf.WriteString("\n")
		logMu.Unlock()
	}
	var reports []domain.MicrosandboxReport
	var repMu sync.Mutex
	p.report = func(rep domain.MicrosandboxReport) {
		repMu.Lock()
		reports = append(reports, rep)
		repMu.Unlock()
	}
	p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		switch {
		case args[0] == "doctor":
			return "Host setup is ready\nraw output token=SECRET 192.168.7.9", nil
		case args[0] == "info":
			return "", errors.New("dial tcp 192.168.7.9:2375 failed token=SECRET")
		default:
			return "token=SECRET 192.168.7.9", nil
		}
	}
	p.SetOnlineSeq(3)
	rep, _ := p.runReadyRound(context.Background())
	_ = p.runVersionQuery(context.Background(), "msb")
	_ = p.runVersionQuery(context.Background(), "docker")
	p.report(domain.MicrosandboxReport{OnlineSeq: 3, CheckedAt: rep.CheckedAt})
	p.triggerVersions(context.Background())
	time.Sleep(30 * time.Millisecond)

	logMu.Lock()
	logs := logBuf.String()
	logMu.Unlock()
	if strings.Contains(logs, "SECRET") || strings.Contains(logs, "192.168") || strings.Contains(logs, "raw output") {
		t.Fatalf("secret/internal IP/raw output leaked to logs: %s", logs)
	}
	repMu.Lock()
	defer repMu.Unlock()
	for _, r := range reports {
		raw, _ := json.Marshal(r)
		if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "192.168") || strings.Contains(string(raw), "token=") {
			t.Fatalf("honeypot leaked in report: %s", raw)
		}
	}
}

func TestMicrosandboxHeartbeatSnapshotEpochAndClientReport(t *testing.T) {
	p, _ := safeMicrosandboxTestProber()
	p.SetOnlineSeq(5)
	p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		if args[0] == "doctor" {
			return "Host setup is ready", nil
		}
		if args[0] == "--version" {
			return "0.9.0", nil
		}
		return "", nil
	}
	rep, _ := p.runReadyRound(context.Background())
	_ = rep
	p.runVersionQuery(context.Background(), "msb")

	if p.snapshotForHeartbeat(0) != nil {
		t.Fatal("unknown onlineSeq=0 must not attach a snapshot")
	}
	s5 := p.snapshotForHeartbeat(5)
	if s5 == nil || s5.DoctorReady == nil || !*s5.DoctorReady || s5.CheckedAt == nil {
		t.Fatalf("current epoch snapshot must carry readiness: %+v", s5)
	}
	// Epoch change clears ready snapshot; stale cached readiness must not ride next heartbeat.
	p.SetOnlineSeq(6)
	s6 := p.snapshotForHeartbeat(6)
	if s6 != nil && s6.DoctorReady != nil {
		t.Fatalf("after epoch change old readiness must not be attached: %+v", s6)
	}

	// Client.ReportMicrosandbox HTTP contract.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/runners/microsandbox/report" || r.Header.Get("Authorization") != "Bearer tok-123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body domain.MicrosandboxReport
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.OnlineSeq != 6 || body.MSBVersion == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true,"onlineSeq":6}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	if err := c.ReportMicrosandbox(context.Background(), "tok-123", *s6); err != nil {
		t.Fatalf("ReportMicrosandbox failed: %v", err)
	}
	if err := c.ReportMicrosandbox(context.Background(), "wrong", *s6); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for wrong token, got %v", err)
	}
}

func TestDaemonHeartbeatCarriesMicrosandboxSnapshotAndEpoch(t *testing.T) {
	if runnerVersion != domain.RunnerVersionMicrosandbox || domain.RunnerVersionMicrosandbox != "0.14.0" {
		t.Fatalf("daemon runnerVersion=%q want 0.14.0", runnerVersion)
	}

	var mu sync.Mutex
	var bodies []map[string]any
	seqToReturn := int64(7)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/runners/heartbeat" {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			bodies = append(bodies, body)
			seqOut := seqToReturn
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "onlineSeq": seqOut, "expiresAt": time.Now().Add(time.Hour)})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	d := &Daemon{client: NewClient(srv.URL), heartbeatWake: make(chan struct{}, 1)}
	p := d.microsandbox()
	// Replace production network reporting with no-op to keep test focused on heartbeat payloads.
	p.report = nil
	cmdStarted := make(chan struct{}, 8)
	p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		if args[0] == "doctor" {
			cmdStarted <- struct{}{}
			return "Host setup is ready", nil
		}
		if args[0] == "info" {
			return "", nil
		}
		return "", errors.New("no version")
	}

	// First heartbeat learns onlineSeq=7 from server response and triggers immediate probe.
	d.heartbeat(context.Background())
	select {
	case <-cmdStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("heartbeat onlineSeq learning did not trigger immediate readiness probe")
	}
	// Wait for snapshot ready.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		s := p.snapshotForHeartbeat(7)
		if s != nil && s.DoctorReady != nil && *s.DoctorReady {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Second heartbeat must attach the seq-7 readiness snapshot.
	d.heartbeat(context.Background())
	mu.Lock()
	if len(bodies) < 2 {
		mu.Unlock()
		t.Fatalf("expected >=2 heartbeats, got %d", len(bodies))
	}
	second := bodies[1]
	mu.Unlock()
	msb, ok := second["microsandbox"].(map[string]any)
	if !ok || msb["doctorReady"] != true || msb["dockerReady"] != true || msb["onlineSeq"].(float64) != 7 {
		t.Fatalf("heartbeat did not carry seq-7 microsandbox snapshot: %+v", second["microsandbox"])
	}

	// Server epoch advances (offline->online or version change): old snapshot dropped and new probe kicked.
	mu.Lock()
	seqToReturn = 8
	mu.Unlock()
	d.heartbeat(context.Background())
	if s := p.snapshotForHeartbeat(8); s != nil && s.DoctorReady != nil {
		t.Fatalf("old epoch snapshot must not attach to epoch 8: %+v", s)
	}
	select {
	case <-cmdStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("epoch change must kick a fresh probe")
	}
}

func TestMicrosandboxStartBeforeFirstHeartbeatStillTicksEveryInterval(t *testing.T) {
	p, _ := safeMicrosandboxTestProber()
	p.interval = 20 * time.Millisecond
	var rounds atomic.Int32
	p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		if args[0] == "doctor" {
			rounds.Add(1)
			return "Host setup is ready", nil
		}
		return "", nil
	}
	// Simulates Runner resuming saved session: prober loop starts before onlineSeq is known.
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	done := p.start(ctx)
	// Initially onlineSeq==0 -> no wasted probes/reports before server epoch learned.
	time.Sleep(30 * time.Millisecond)
	if rounds.Load() != 0 {
		t.Fatalf("should not probe before onlineSeq is known, got %d", rounds.Load())
	}
	// First heartbeat response arrives and delivers onlineSeq (then daemon kicks first probe).
	p.SetOnlineSeq(3)
	p.trigger()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && rounds.Load() < 3 {
		time.Sleep(10 * time.Millisecond)
	}
	<-done
	if rounds.Load() < 3 {
		t.Fatalf("expected periodic 60s-equivalent ticks after epoch learned, got %d rounds", rounds.Load())
	}
}

func TestMicrosandboxStaleRoundDiscardedWhenEpochChangesMidRound(t *testing.T) {
	p, _ := safeMicrosandboxTestProber()
	p.SetOnlineSeq(1)
	doctorStarted := make(chan struct{}, 1)
	releaseDoctor := make(chan struct{})
	var reports []domain.MicrosandboxReport
	var repMu sync.Mutex
	p.report = func(rep domain.MicrosandboxReport) {
		repMu.Lock()
		reports = append(reports, rep)
		repMu.Unlock()
	}
	p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		if name == "msb" && args[0] == "doctor" {
			doctorStarted <- struct{}{}
			<-releaseDoctor
			return "Host setup is ready", nil
		}
		return "", nil
	}
	type result struct {
		ran bool
	}
	doneCh := make(chan result, 1)
	go func() {
		_, ok := p.runReadyRound(context.Background())
		doneCh <- result{ran: ok}
	}()
	<-doctorStarted
	// Reconnect while old round's msb doctor still blocked: server epoch advances 1 -> 2.
	p.SetOnlineSeq(2)
	close(releaseDoctor)
	res := <-doneCh
	if res.ran {
		t.Fatal("stale epoch-1 round that finished after epoch bumped to 2 must be discarded")
	}
	snap := p.snapshotForHeartbeat(2)
	if snap != nil && snap.DoctorReady != nil {
		t.Fatalf("stale round stamped new epoch into snapshot: %+v", snap)
	}
	repMu.Lock()
	defer repMu.Unlock()
	for _, r := range reports {
		if r.DoctorReady != nil {
			t.Fatalf("stale round emitted readiness report stamped with new epoch: %+v", r)
		}
	}
}

func TestDaemonRegisterSendsKnownMicrosandboxVersions(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/runners/register" {
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"runnerId": "reg-msb-1", "sessionToken": "runner_sess_new", "onlineSeq": 9,
				"expiresAt": time.Now().Add(time.Hour),
			})
			return
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()

	d := &Daemon{
		cfg:    Config{ServerURL: srv.URL, BootstrapToken: "bt", StatePath: filepath.Join(t.TempDir(), "state.json"), DefaultWorkspaceRoot: t.TempDir()},
		client: NewClient(srv.URL),
	}
	p := d.microsandbox()
	p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		if args[0] == "--version" {
			return "0.9.7", nil
		}
		return "", nil
	}
	p.SetOnlineSeq(1)
	d.msbOnlineSeq.Store(1)
	p.runVersionQuery(context.Background(), "msb")

	if err := d.registerLocked(context.Background(), ""); err != nil {
		t.Fatalf("registerLocked failed: %v", err)
	}
	msb, ok := gotBody["microsandbox"].(map[string]any)
	if !ok || msb["msbVersion"] != "0.9.7" {
		t.Fatalf("register request must carry known microsandbox snapshot: %+v (ok=%v)", gotBody["microsandbox"], ok)
	}
}

func TestMicrosandboxDarwinArm64ProbeContract(t *testing.T) {
	t.Run("darwin arm64 runs four exact commands without kvm or Docker Desktop checks", func(t *testing.T) {
		p, rec := safeMicrosandboxTestProber()
		p.platform = func() (string, string) { return "darwin", "arm64" }
		if !p.platformSupported() {
			t.Fatal("darwin/arm64 must be platformSupported")
		}
		var deadlines []time.Time
		var dlMu sync.Mutex
		p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			rec.record(name, args...)
			if dl, ok := ctx.Deadline(); ok {
				dlMu.Lock()
				deadlines = append(deadlines, dl)
				dlMu.Unlock()
			}
			switch {
			case name == "msb" && len(args) == 1 && args[0] == "doctor":
				return "Microsandbox 0.9\nHost setup is ready\n", nil
			case name == "docker" && len(args) == 1 && args[0] == "info":
				return "", nil
			case name == "msb" && len(args) == 1 && args[0] == "--version":
				return "msb 0.9.3\n", nil
			case name == "docker" && len(args) == 3 && args[0] == "version" && args[1] == "--format" && args[2] == "{{.Server.Version}}":
				return "27.3.1\n", nil
			default:
				return "", errors.New("unexpected command")
			}
		}
		p.SetOnlineSeq(4)
		start := time.Now()
		rep, ok := p.runReadyRound(context.Background())
		if !ok || !*rep.DoctorReady || !*rep.DockerReady {
			t.Fatalf("darwin/arm64 round should pass: %+v ok=%v", rep, ok)
		}
		if rep.OnlineSeq != 4 || microsandboxReadyTimeout != 10*time.Second {
			t.Fatalf("onlineSeq=%d readyTimeout=%v", rep.OnlineSeq, microsandboxReadyTimeout)
		}
		if !p.runVersionQuery(context.Background(), "msb") || !p.runVersionQuery(context.Background(), "docker") {
			t.Fatal("both version queries should succeed on darwin/arm64")
		}
		dlMu.Lock()
		var readyMaxDelta time.Duration
		if len(deadlines) >= 2 {
			d := deadlines[0].Sub(deadlines[1])
			if d < 0 {
				d = -d
			}
			if d > readyMaxDelta {
				readyMaxDelta = d
			}
		}
		span := time.Since(start)
		dlMu.Unlock()
		if readyMaxDelta > time.Second || span > 3*time.Second {
			t.Fatalf("doctor and docker info must share one ~10s budget: delta=%v span=%v", readyMaxDelta, span)
		}
		snap := p.snapshotForHeartbeat(4)
		if snap == nil || snap.MSBVersion == nil || *snap.MSBVersion != "0.9.3" ||
			snap.DockerVersion == nil || *snap.DockerVersion != "27.3.1" {
			t.Fatalf("snapshot versions incorrect: %+v", snap)
		}
		rec.mu.Lock()
		got := map[string]int{}
		for _, c := range rec.calls {
			got[c.name+" "+strings.Join(c.args, " ")]++
		}
		rec.mu.Unlock()
		want := map[string]int{
			"msb doctor": 1, "docker info": 1,
			"msb --version": 1, "docker version --format {{.Server.Version}}": 1,
		}
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("command %q count=%d want %d (all=%v)", k, got[k], v, got)
			}
		}
		if len(got) != 4 {
			t.Fatalf("unexpected extra commands (kvm/Docker Desktop?): %v", got)
		}
	})

	t.Run("darwin aarch64 also supported", func(t *testing.T) {
		p, _ := safeMicrosandboxTestProber()
		p.platform = func() (string, string) { return "darwin", "aarch64" }
		if !p.platformSupported() {
			t.Fatal("darwin/aarch64 must be platformSupported")
		}
	})

	t.Run("Intel and Rosetta skip all commands then native arm64 switch probes", func(t *testing.T) {
		p, rec := safeMicrosandboxTestProber()
		var plat atomic.Value
		plat.Store([2]string{"darwin", "amd64"})
		p.platform = func() (string, string) {
			v := plat.Load().([2]string)
			return v[0], v[1]
		}
		p.SetOnlineSeq(2)
		var reports []domain.MicrosandboxReport
		var mu sync.Mutex
		p.report = func(r domain.MicrosandboxReport) {
			mu.Lock()
			reports = append(reports, r)
			mu.Unlock()
		}
		p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			rec.record(name, args...)
			if args[0] == "doctor" {
				return "Host setup is ready", nil
			}
			if args[0] == "--version" {
				return "0.9.0", nil
			}
			return "26.1.4", nil
		}
		for _, arch := range []string{"amd64", "x86_64"} {
			plat.Store([2]string{"darwin", arch})
			if p.platformSupported() {
				t.Fatalf("darwin/%s must not be supported", arch)
			}
			if _, ok := p.runReadyRound(context.Background()); ok {
				t.Fatalf("darwin/%s must skip runReadyRound", arch)
			}
			if p.runVersionQuery(context.Background(), "msb") || p.runVersionQuery(context.Background(), "docker") {
				t.Fatalf("darwin/%s must skip version queries", arch)
			}
			p.triggerVersions(context.Background())
			p.trigger()
		}
		time.Sleep(50 * time.Millisecond)
		if rec.count() != 0 {
			t.Fatalf("Intel/Rosetta darwin must run 0 commands, got %d", rec.count())
		}
		mu.Lock()
		if len(reports) != 0 {
			t.Fatalf("Intel/Rosetta must emit 0 reports: %+v", reports)
		}
		mu.Unlock()
		if snap := p.snapshotForHeartbeat(2); snap != nil {
			t.Fatalf("Intel/Rosetta must have nil heartbeat snapshot, got %+v", snap)
		}

		// Switch to native Apple Silicon Runner: probes again in the current epoch.
		plat.Store([2]string{"darwin", "arm64"})
		p.SetOnlineSeq(3)
		rep, ok := p.runReadyRound(context.Background())
		if !ok || rep.OnlineSeq != 3 || !*rep.DoctorReady || !*rep.DockerReady {
			t.Fatalf("after switching to native arm64 expected pass report: %+v ok=%v", rep, ok)
		}
		if rec.count() != 2 {
			t.Fatalf("native arm64 switch should run exactly doctor+info here, got %d", rec.count())
		}
	})

	t.Run("darwin arm64 timeout singleflight version independence and stale epoch discard", func(t *testing.T) {
		p, _ := safeMicrosandboxTestProber()
		p.platform = func() (string, string) { return "darwin", "arm64" }
		p.readyTimeout = 40 * time.Millisecond
		p.versionTimeout = 150 * time.Millisecond
		var active atomic.Int32
		var maxActive atomic.Int32
		releaseVer := make(chan struct{})
		t.Cleanup(func() { close(releaseVer) })
		p.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			switch {
			case args[0] == "doctor":
				n := active.Add(1)
				for {
					prev := maxActive.Load()
					if n <= prev || maxActive.CompareAndSwap(prev, n) {
						break
					}
				}
				defer active.Add(-1)
				<-ctx.Done() // msb doctor hangs until shared timeout
				return "", ctx.Err()
			case args[0] == "info":
				return "", nil
			case args[0] == "--version":
				<-releaseVer
				return "0.9.9", nil
			default:
				return "27.0.1", nil
			}
		}
		p.SetOnlineSeq(10)
		start := time.Now()
		var wg sync.WaitGroup
		results := make(chan bool, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); _, ok := p.runReadyRound(context.Background()); results <- ok }()
		}
		wg.Wait()
		close(results)
		if time.Since(start) > time.Second {
			t.Fatal("darwin doctor timeout budget not respected")
		}
		ranCount := 0
		for ok := range results {
			if ok {
				ranCount++
			}
		}
		if ranCount != 1 || maxActive.Load() != 1 {
			t.Fatalf("single-flight violated on darwin: ran=%d maxActive=%d", ranCount, maxActive.Load())
		}

		// Slow msb version query must not block docker version or heartbeat snapshot.
		slowCtx, slowCancel := context.WithCancel(context.Background())
		defer slowCancel()
		go p.runVersionQuery(slowCtx, "msb")
		if !p.runVersionQuery(context.Background(), "docker") {
			t.Fatal("docker version should succeed while msb version is slow")
		}
		t0 := time.Now()
		if snap := p.snapshotForHeartbeat(10); snap == nil || snap.DockerVersion == nil || *snap.DockerVersion != "27.0.1" {
			t.Fatalf("expected docker version in heartbeat snapshot, got %+v", snap)
		}
		if time.Since(t0) > 50*time.Millisecond {
			t.Fatal("snapshotForHeartbeat blocked on slow msb version")
		}
		slowCancel()

		// Stale epoch result mid-round must be dropped on darwin/arm64 as well.
		p2, _ := safeMicrosandboxTestProber()
		p2.platform = func() (string, string) { return "darwin", "arm64" }
		p2.SetOnlineSeq(1)
		started := make(chan struct{}, 1)
		release := make(chan struct{})
		p2.runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			if args[0] == "doctor" {
				started <- struct{}{}
				<-release
				return "Host setup is ready", nil
			}
			return "", nil
		}
		doneCh := make(chan bool, 1)
		go func() { _, ok := p2.runReadyRound(context.Background()); doneCh <- ok }()
		<-started
		p2.SetOnlineSeq(2)
		close(release)
		if <-doneCh {
			t.Fatal("darwin round crossing onlineSeq change must be discarded")
		}
	})
}
