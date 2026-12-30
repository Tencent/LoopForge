package runner

// Capability microsandbox-readiness: probes host msb and Docker readiness and
// independently queries their versions under the runner's own task identity.
// This module neither stores nor compares Runner versions.

import (
	"context"
	"io"
	"log"
	"os/exec"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"agentflow/internal/domain"
)

const (
	microsandboxProbeInterval   = 60 * time.Second
	microsandboxReadyTimeout    = 10 * time.Second
	microsandboxVersionTimeout  = 10 * time.Second
	microsandboxReportTimeout   = 10 * time.Second
	microsandboxMaxStdoutBytes  = 64 << 10
	microsandboxDoctorReadyText = "Host setup is ready"
)

type microsandboxRunCmdFunc func(ctx context.Context, name string, args ...string) (string, error)

type microsandboxReadySnapshot struct {
	valid       bool
	onlineSeq   int64
	doctorReady bool
	dockerReady bool
	checkedAt   time.Time
}

type microsandboxVersionsCache struct {
	msb    string
	docker string
}

// cappedStdout keeps at most max bytes of stdout while discarding the rest so a
// noisy child never blocks on a full pipe or grows memory without bound.
type cappedStdout struct {
	buf strings.Builder
	max int
}

func (w *cappedStdout) Write(p []byte) (int, error) {
	n := len(p)
	if remaining := w.max - w.buf.Len(); remaining > 0 {
		if len(p) > remaining {
			p = p[:remaining]
		}
		w.buf.Write(p)
	}
	return n, nil
}

func (w *cappedStdout) String() string { return w.buf.String() }

// defaultMicrosandboxRunCmd runs fixed argv directly as the current user (no
// shell, no sudo, no Credential override, no auto-install/repair). Stderr is
// discarded and never retained or logged; docker info stdout is discarded too.
func defaultMicrosandboxRunCmd(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Stderr = io.Discard
	if name == "docker" && len(args) == 1 && args[0] == "info" {
		cmd.Stdout = io.Discard
		return "", cmd.Run()
	}
	out := &cappedStdout{max: microsandboxMaxStdoutBytes}
	cmd.Stdout = out
	err := cmd.Run()
	return out.String(), err
}

type microsandboxProber struct {
	runCmd   microsandboxRunCmdFunc
	platform func() (string, string)
	report   func(domain.MicrosandboxReport) // non-blocking or bounded caller contract
	logf     func(string, ...any)

	interval       time.Duration
	readyTimeout   time.Duration
	versionTimeout time.Duration
	reportTimeout  time.Duration

	mu            sync.Mutex
	ctx           context.Context
	onlineSeq     int64
	lastCheckedAt time.Time
	lastReady     microsandboxReadySnapshot
	versions      microsandboxVersionsCache
	readySem      chan struct{}
	msbVerSem     chan struct{}
	dockerVerSem  chan struct{}
}

func newMicrosandboxProber() *microsandboxProber {
	return &microsandboxProber{
		runCmd:         defaultMicrosandboxRunCmd,
		platform:       func() (string, string) { return goruntime.GOOS, goruntime.GOARCH },
		logf:           log.Printf,
		interval:       microsandboxProbeInterval,
		readyTimeout:   microsandboxReadyTimeout,
		versionTimeout: microsandboxVersionTimeout,
		reportTimeout:  microsandboxReportTimeout,
		readySem:       make(chan struct{}, 1),
		msbVerSem:      make(chan struct{}, 1),
		dockerVerSem:   make(chan struct{}, 1),
	}
}

func (p *microsandboxProber) platformSupported() bool {
	pf := p.platform
	if pf == nil {
		pf = func() (string, string) { return goruntime.GOOS, goruntime.GOARCH }
	}
	goos, goarch := pf()
	return domain.MicrosandboxPlatformSupported(goos, goarch)
}

// SetOnlineSeq records the server-issued online epoch. On epoch change any
// cached readiness snapshot is invalidated so it cannot ride the next heartbeat
// to revive counting (known versions may be retained). Returns true if changed.
func (p *microsandboxProber) SetOnlineSeq(seq int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.onlineSeq == seq {
		return false
	}
	p.onlineSeq = seq
	p.lastReady = microsandboxReadySnapshot{}
	return true
}

// start begins the periodic loop: one immediate probe then every interval.
// Returns a channel closed when ctx is canceled.
func (p *microsandboxProber) start(ctx context.Context) <-chan struct{} {
	p.mu.Lock()
	p.ctx = ctx
	p.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.triggerIfEpochKnown()
		ticker := time.NewTicker(p.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				p.triggerIfEpochKnown()
			}
		}
	}()
	return done
}

func (p *microsandboxProber) triggerIfEpochKnown() {
	p.mu.Lock()
	seq := p.onlineSeq
	p.mu.Unlock()
	if seq > 0 {
		p.trigger()
	}
}

// trigger kicks one asynchronous round (readiness + independent versions).
// Readiness single-flight and per-component version single-flight drop overlapping runs.
func (p *microsandboxProber) trigger() {
	p.mu.Lock()
	ctx := p.ctx
	p.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	go p.runReadyRound(ctx)
	p.triggerVersions(ctx)
}

// snapshotForHeartbeat returns a lightweight O(1) copy for heartbeats. Readiness
// fields are attached only when they belong to the supplied current onlineSeq.
func (p *microsandboxProber) snapshotForHeartbeat(onlineSeq int64) *domain.MicrosandboxReport {
	if onlineSeq <= 0 {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out := &domain.MicrosandboxReport{OnlineSeq: onlineSeq}
	attached := false
	if p.versions.msb != "" {
		v := p.versions.msb
		out.MSBVersion = &v
		attached = true
	}
	if p.versions.docker != "" {
		v := p.versions.docker
		out.DockerVersion = &v
		attached = true
	}
	if p.lastReady.valid && p.lastReady.onlineSeq == onlineSeq {
		dr, dkr := p.lastReady.doctorReady, p.lastReady.dockerReady
		t := p.lastReady.checkedAt
		out.DoctorReady = &dr
		out.DockerReady = &dkr
		out.CheckedAt = &t
		attached = true
	}
	if !attached {
		return nil
	}
	return out
}

// runReadyRound executes msb doctor and docker info concurrently within one
// shared budget (10s in production). Only readiness fields are computed here;
// slow version queries never share this budget. Returns the report and whether
// a round actually ran (false on unsupported platform or when one is in flight).
func (p *microsandboxProber) runReadyRound(ctx context.Context) (domain.MicrosandboxReport, bool) {
	if !p.platformSupported() {
		// Q21 / R1.5: skip all four commands, produce no readiness report.
		return domain.MicrosandboxReport{}, false
	}
	select {
	case p.readySem <- struct{}{}:
	default:
		return domain.MicrosandboxReport{}, false
	}

	rep, ran := func() (domain.MicrosandboxReport, bool) {
		defer func() { <-p.readySem }()
		p.mu.Lock()
		roundSeq := p.onlineSeq
		p.mu.Unlock()

		cctx, cancel := context.WithTimeout(ctx, p.readyTimeout)
		defer cancel()
		var doctorOK, dockerOK bool
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			out, err := p.runCmd(cctx, "msb", "doctor")
			doctorOK = err == nil && strings.Contains(out, microsandboxDoctorReadyText)
		}()
		go func() {
			defer wg.Done()
			_, err := p.runCmd(cctx, "docker", "info")
			dockerOK = err == nil
		}()
		wg.Wait()

		p.mu.Lock()
		if p.onlineSeq != roundSeq {
			// Epoch changed while checks were running: this round started before
			// reconnect/re-register and must not be stamped with or restore the new epoch.
			p.mu.Unlock()
			return domain.MicrosandboxReport{}, false
		}
		seq := roundSeq
		now := time.Now().UTC()
		if !now.After(p.lastCheckedAt) {
			now = p.lastCheckedAt.Add(time.Millisecond)
		}
		p.lastCheckedAt = now
		p.lastReady = microsandboxReadySnapshot{
			valid: true, onlineSeq: seq,
			doctorReady: doctorOK, dockerReady: dockerOK, checkedAt: now,
		}
		rep := domain.MicrosandboxReport{
			OnlineSeq: seq, DoctorReady: &doctorOK, DockerReady: &dockerOK, CheckedAt: &now,
		}
		if p.versions.msb != "" {
			v := p.versions.msb
			rep.MSBVersion = &v
		}
		if p.versions.docker != "" {
			v := p.versions.docker
			rep.DockerVersion = &v
		}
		p.mu.Unlock()

		p.logf("microsandbox: readiness checked (doctorReady=%v dockerReady=%v)", doctorOK, dockerOK)
		return rep, true
	}()
	if !ran {
		return rep, false
	}
	if p.report != nil && rep.OnlineSeq > 0 {
		p.report(rep) // outside readySem; caller applies microsandboxReportTimeout
	}
	return rep, true
}

// triggerVersions launches the two version queries in independent goroutines
// with independent timeouts and single-flight locks at the same trigger point.
func (p *microsandboxProber) triggerVersions(ctx context.Context) {
	if !p.platformSupported() {
		return
	}
	go p.queryAndReportVersion(ctx, "msb")
	go p.queryAndReportVersion(ctx, "docker")
}

func (p *microsandboxProber) queryAndReportVersion(ctx context.Context, component string) {
	if !p.runVersionQuery(ctx, component) {
		return
	}
	p.mu.Lock()
	seq := p.onlineSeq
	var v string
	if component == "msb" {
		v = p.versions.msb
	} else {
		v = p.versions.docker
	}
	p.mu.Unlock()
	if p.report == nil || seq <= 0 || v == "" {
		return
	}
	rep := domain.MicrosandboxReport{OnlineSeq: seq}
	if component == "msb" {
		rep.MSBVersion = &v
	} else {
		rep.DockerVersion = &v
	}
	p.report(rep) // version-only report: never alters ready/checkedAt
}

func (p *microsandboxProber) runVersionQuery(ctx context.Context, component string) bool {
	if !p.platformSupported() {
		return false
	}
	var (
		sem  chan struct{}
		args []string
	)
	switch component {
	case "msb":
		sem, args = p.msbVerSem, []string{"--version"}
	case "docker":
		// {{.Server.Version}} passed as a single argv token, no shell quoting.
		sem, args = p.dockerVerSem, []string{"version", "--format", "{{.Server.Version}}"}
	default:
		return false
	}
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	default:
		return false
	}
	vctx, cancel := context.WithTimeout(ctx, p.versionTimeout)
	defer cancel()
	out, err := p.runCmd(vctx, component, args...)
	if err != nil {
		p.logf("microsandbox: %s version query failed (timeout=%v)", component, vctx.Err() != nil)
		return false
	}
	norm, ok := domain.NormalizeMicrosandboxVersion(out)
	if !ok {
		p.logf("microsandbox: %s version query returned unrecognized token", component)
		return false
	}
	p.mu.Lock()
	if component == "msb" {
		p.versions.msb = norm
	} else {
		p.versions.docker = norm
	}
	p.mu.Unlock()
	return true
}
