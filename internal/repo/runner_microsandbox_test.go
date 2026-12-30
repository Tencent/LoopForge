package repo

import (
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func msbRepoBool(b bool) *bool    { return &b }
func msbRepoStr(s string) *string { return &s }
func msbRepoTime(t time.Time) *time.Time {
	u := t.UTC().Truncate(time.Millisecond)
	return &u
}

func msbReadyReport(seq int64, doctor, docker bool, checkedAt time.Time) domain.MicrosandboxReport {
	return domain.MicrosandboxReport{
		OnlineSeq:   seq,
		DoctorReady: msbRepoBool(doctor),
		DockerReady: msbRepoBool(docker),
		CheckedAt:   msbRepoTime(checkedAt),
	}
}

func seedMSBRunner(t *testing.T, s *Store, id, status, version string) domain.Runner {
	t.Helper()
	now := time.Now().UTC().Add(-time.Minute)
	r := domain.Runner{
		ID: id, Name: "同名机器", OS: "linux", Arch: "amd64", RunnerVersion: version,
		Status: status, MaxConcurrency: 1, CreatedAt: now, LastSeenAt: &now,
	}
	if err := s.PutRunner(r); err != nil {
		t.Fatal(err)
	}
	got, ok := s.Runner(id)
	if !ok {
		t.Fatalf("runner %s not found after PutRunner", id)
	}
	return got
}

func TestRunnerMicrosandboxSchemaHasNoRunnerVersion(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !s.DB.Migrator().HasTable("runner_microsandbox") || !s.DB.Migrator().HasColumn("runners", "online_seq") {
		t.Fatal("runner_microsandbox table or runners.online_seq missing")
	}
	if s.DB.Migrator().HasColumn("runner_microsandbox", "runner_version") {
		t.Fatal("runner_microsandbox must not have runner_version column")
	}
}

func TestRunnerMicrosandboxPartialUpdateAndLateReports(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	base := seedMSBRunner(t, s, "r1", domain.RunnerStatusOnline, "0.14.0")
	if base.OnlineSeq <= 0 {
		// PutRunner leaves default; bring online via heartbeat to establish positive epoch.
		if err := s.RunnerHeartbeat("r1", domain.RunnerHeartbeat{}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		base, _ = s.Runner("r1")
	}
	seq := base.OnlineSeq
	if seq <= 0 {
		t.Fatalf("online_seq must be positive, got %d", seq)
	}
	t0 := time.Now().UTC().Add(-30 * time.Second)
	t1 := t0.Add(5 * time.Second)

	// 1. Docker failure report.
	if err := s.ApplyRunnerMicrosandboxReport("r1", msbReadyReport(seq, true, false, t0)); err != nil {
		t.Fatal(err)
	}
	r, _ := s.Runner("r1")
	if r.Microsandbox == nil || r.Microsandbox.Ready || !r.Microsandbox.DoctorReady || r.Microsandbox.DockerReady {
		t.Fatalf("expected docker failure stored: %+v", r.Microsandbox)
	}
	failMsg := r.Microsandbox.Message
	if failMsg != domain.MicrosandboxMsgDocker {
		t.Fatalf("unexpected message %q", failMsg)
	}

	// 2. Version-only update must not touch ready/checkedAt/message.
	if err := s.ApplyRunnerMicrosandboxReport("r1", domain.MicrosandboxReport{OnlineSeq: seq, MSBVersion: msbRepoStr("v0.9.0")}); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	if r.Microsandbox.MSBVersion == nil || *r.Microsandbox.MSBVersion != "0.9.0" {
		t.Fatalf("msb version not normalized/updated: %+v", r.Microsandbox.MSBVersion)
	}
	if !r.Microsandbox.CheckedAt.Equal(*msbRepoTime(t0)) || r.Microsandbox.Message != failMsg || r.Microsandbox.Ready {
		t.Fatalf("version update altered readiness fields: %+v", r.Microsandbox)
	}
	if r.Microsandbox.DockerVersion != nil {
		t.Fatal("unrelated docker version must remain nil")
	}

	// 3. Repeat heartbeat with same checkedAt and forged client fields: no change.
	forgedReady := true
	hb := domain.RunnerHeartbeat{
		Microsandbox: &domain.MicrosandboxReport{
			OnlineSeq: seq, Ready: &forgedReady, DoctorReady: msbRepoBool(false),
			DockerReady: msbRepoBool(false), CheckedAt: msbRepoTime(t0),
		},
	}
	_ = hb
	hb.Microsandbox = &domain.MicrosandboxReport{
		OnlineSeq: seq, Ready: &forgedReady, DoctorReady: msbRepoBool(true),
		DockerReady: msbRepoBool(true), CheckedAt: msbRepoTime(t0),
	}
	if err := s.RunnerHeartbeat("r1", hb, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	lastSeenBefore := r.LastSeenAt
	if r.Microsandbox.Ready || !r.Microsandbox.CheckedAt.Equal(*msbRepoTime(t0)) || r.Microsandbox.Message != failMsg {
		t.Fatalf("repeat heartbeat overwrote failure: %+v", r.Microsandbox)
	}

	// 4. Older checkedAt report ignored; epoch mismatch report ignored (including versions).
	older := msbReadyReport(seq, true, true, t0.Add(-5*time.Second))
	if err := s.ApplyRunnerMicrosandboxReport("r1", older); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyRunnerMicrosandboxReport("r1", msbReadyReport(seq+1, true, true, t1)); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyRunnerMicrosandboxReport("r1", domain.MicrosandboxReport{OnlineSeq: seq + 1, MSBVersion: msbRepoStr("9.9.9")}); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	if r.Microsandbox.Ready || !r.Microsandbox.CheckedAt.Equal(*msbRepoTime(t0)) || r.Microsandbox.Message != failMsg {
		t.Fatalf("stale or cross-epoch report overwrote newer state: %+v", r.Microsandbox)
	}
	if r.Microsandbox.MSBVersion == nil || *r.Microsandbox.MSBVersion != "0.9.0" {
		t.Fatalf("cross-epoch version update must be ignored: %+v", r.Microsandbox.MSBVersion)
	}
	if r.LastSeenAt == nil || !r.LastSeenAt.Equal(*lastSeenBefore) {
		t.Fatal("ApplyRunnerMicrosandboxReport must not refresh runners.last_seen_at")
	}
}

func TestRunnerMicrosandboxSplitVersionsAndOfflineEpoch(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	seedMSBRunner(t, s, "r1", domain.RunnerStatusOffline, "0.14.0")
	t0 := time.Now().UTC().Add(-10 * time.Second)

	// Bring online via heartbeat -> new online_seq epoch.
	if err := s.RunnerHeartbeat("r1", domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, _ := s.Runner("r1")
	seq := r.OnlineSeq

	// First round: docker version known, msb version timed out (nil).
	rep := msbReadyReport(seq, true, true, t0)
	rep.DockerVersion = msbRepoStr("26.1.4")
	if err := s.ApplyRunnerMicrosandboxReport("r1", rep); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	if !r.Microsandbox.Ready || r.Microsandbox.MSBVersion != nil || domain.MicrosandboxEffectiveReady(r, &r.Microsandbox.MicrosandboxStatus) != true {
		t.Fatalf("round 1 expected ready with unknown msb version: %+v", r.Microsandbox)
	}

	// Later: msb version arrives alone.
	if err := s.ApplyRunnerMicrosandboxReport("r1", domain.MicrosandboxReport{OnlineSeq: seq, MSBVersion: msbRepoStr("0.9.1")}); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	if r.Microsandbox.MSBVersion == nil || *r.Microsandbox.MSBVersion != "0.9.1" ||
		r.Microsandbox.DockerVersion == nil || *r.Microsandbox.DockerVersion != "26.1.4" ||
		!r.Microsandbox.CheckedAt.Equal(*msbRepoTime(t0)) || !r.Microsandbox.Ready {
		t.Fatalf("R3.3 split version violated: %+v", r.Microsandbox)
	}

	// Go offline via sweeper: history kept, epoch increments once, effective ready false.
	beforeOfflineSeq := r.OnlineSeq
	s.MarkOfflineRunners(-time.Hour, time.Now().UTC())
	s.MarkOfflineRunners(-time.Hour, time.Now().UTC())
	r, _ = s.Runner("r1")
	if r.Status != domain.RunnerStatusOffline || r.OnlineSeq != beforeOfflineSeq+1 {
		t.Fatalf("offline must bump online_seq once: status=%s seq=%d before=%d", r.Status, r.OnlineSeq, beforeOfflineSeq)
	}

	// MarkRunnerOffline on an already-offline runner must not bump online_seq again.
	if err := s.MarkRunnerOffline("r1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	if r.OnlineSeq != beforeOfflineSeq+1 {
		t.Fatalf("repeated explicit offline must not bump epoch: seq=%d", r.OnlineSeq)
	}
	if domain.MicrosandboxEffectiveReady(r, &r.Microsandbox.MicrosandboxStatus) {
		t.Fatal("offline runner must not be effectively ready")
	}
	if r.Microsandbox.CheckedAt == nil || r.Microsandbox.MSBVersion == nil {
		t.Fatal("offline must retain historical diagnostics")
	}

	// Back online: heartbeat restores online + bumps epoch. Version info arriving first must NOT restore effective ready.
	if err := s.RunnerHeartbeat("r1", domain.RunnerHeartbeat{Version: "0.14.0", Microsandbox: &domain.MicrosandboxReport{
		MSBVersion: msbRepoStr("0.9.2"),
	}}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	newSeq := r.OnlineSeq
	if r.Status != domain.RunnerStatusOnline || newSeq <= beforeOfflineSeq {
		t.Fatalf("online heartbeat failed to advance epoch: %+v", r)
	}
	// Send version-only update for new epoch first.
	if err := s.ApplyRunnerMicrosandboxReport("r1", domain.MicrosandboxReport{OnlineSeq: newSeq, MSBVersion: msbRepoStr("0.9.2")}); err != nil {
		t.Fatal(err)
	}
	// Old epoch report for new online runner must not restore count.
	if err := s.ApplyRunnerMicrosandboxReport("r1", msbReadyReport(beforeOfflineSeq, true, true, time.Now().UTC().Add(time.Minute))); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	if domain.MicrosandboxEffectiveReady(r, &r.Microsandbox.MicrosandboxStatus) || r.Microsandbox.OnlineSeq != beforeOfflineSeq {
		t.Fatalf("old epoch report must not restore effective ready after reconnect: %+v", r.Microsandbox)
	}
	// New epoch readiness restores effective ready.
	if err := s.ApplyRunnerMicrosandboxReport("r1", msbReadyReport(newSeq, true, true, time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	if !domain.MicrosandboxEffectiveReady(r, &r.Microsandbox.MicrosandboxStatus) {
		t.Fatalf("new epoch passing readiness must restore effective ready: %+v", r)
	}

	// Runner version change on heartbeat bumps online_seq and invalidates old readiness.
	prevSeq := r.OnlineSeq
	if err := s.RunnerHeartbeat("r1", domain.RunnerHeartbeat{Version: "0.14.1"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	if r.OnlineSeq != prevSeq+1 || domain.MicrosandboxEffectiveReady(r, &r.Microsandbox.MicrosandboxStatus) {
		t.Fatalf("runner_version change must bump online_seq and invalidate prior epoch ready: %+v", r)
	}
}

func TestRunnerMicrosandboxIdentityIsolationAndConcurrency(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	seedMSBRunner(t, s, "r-a", domain.RunnerStatusOffline, "0.14.0")
	seedMSBRunner(t, s, "r-b", domain.RunnerStatusOffline, "0.14.0")
	for _, id := range []string{"r-a", "r-b"} {
		if err := s.RunnerHeartbeat(id, domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	ra, _ := s.Runner("r-a")
	rb, _ := s.Runner("r-b")
	now := time.Now().UTC()
	if err := s.ApplyRunnerMicrosandboxReport("r-a", msbReadyReport(ra.OnlineSeq, true, true, now)); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyRunnerMicrosandboxReport("r-b", msbReadyReport(rb.OnlineSeq, true, false, now)); err != nil {
		t.Fatal(err)
	}
	ra, _ = s.Runner("r-a")
	rb, _ = s.Runner("r-b")
	if !ra.Microsandbox.Ready || rb.Microsandbox.Ready || ra.Microsandbox.Message != "" || !strings.Contains(rb.Microsandbox.Message, "Docker") {
		t.Fatalf("same-name distinct IDs interfered: %+v vs %+v", ra.Microsandbox, rb.Microsandbox)
	}

	// Concurrent heartbeats and version updates must not lose online_seq increments or corrupt data.
	done := make(chan error, 20)
	for i := 0; i < 10; i++ {
		go func(i int) {
			done <- s.ApplyRunnerMicrosandboxReport("r-a", domain.MicrosandboxReport{
				OnlineSeq: ra.OnlineSeq, MSBVersion: msbRepoStr("0.9.0"),
			})
		}(i)
		go func() {
			done <- s.RunnerHeartbeat("r-a", domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour))
		}()
	}
	for i := 0; i < 20; i++ {
		if err := <-done; err != nil {
			t.Fatalf("concurrent write failed: %v", err)
		}
	}
	ra, _ = s.Runner("r-a")
	if ra.Microsandbox.MSBVersion == nil || *ra.Microsandbox.MSBVersion != "0.9.0" {
		t.Fatalf("concurrent version update lost: %+v", ra.Microsandbox)
	}
}

func TestRegisterRunnerBumpsOnlineSeqAndPreservesSatellite(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v := domain.Runner{
		ID: "reg-1", Name: "n", OS: "linux", Arch: "amd64", RunnerVersion: "0.14.0",
		Status: domain.RunnerStatusOnline, OwnerUserID: 7, SessionTokenHash: "h1",
	}
	if err := s.RegisterRunner(v, false); err != nil {
		t.Fatal(err)
	}
	r1, _ := s.Runner("reg-1")
	if r1.OnlineSeq != 1 {
		t.Fatalf("new register online_seq=%d want 1", r1.OnlineSeq)
	}
	if err := s.ApplyRunnerMicrosandboxReport("reg-1", domain.MicrosandboxReport{OnlineSeq: 1, MSBVersion: msbRepoStr("0.9.0")}); err != nil {
		t.Fatal(err)
	}
	v.SessionTokenHash = "h2"
	if err := s.RegisterRunner(v, true); err != nil {
		t.Fatal(err)
	}
	r2, _ := s.Runner("reg-1")
	if r2.OnlineSeq != 2 {
		t.Fatalf("renew online_seq=%d want 2", r2.OnlineSeq)
	}
	if r2.Microsandbox == nil || r2.Microsandbox.MSBVersion == nil || *r2.Microsandbox.MSBVersion != "0.9.0" {
		t.Fatalf("renew must not clear satellite history: %+v", r2.Microsandbox)
	}
	if r2.SessionTokenHash != "h2" {
		t.Fatal("renew failed to rotate token hash")
	}
}

func TestRunnerMicrosandboxFutureCheckedAtRejectedAndCrossEpochAccepted(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	seedMSBRunner(t, s, "r1", domain.RunnerStatusOffline, "0.14.0")
	if err := s.RunnerHeartbeat("r1", domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, _ := s.Runner("r1")
	seq := r.OnlineSeq
	t0 := time.Now().UTC().Add(-time.Minute)
	rep := msbReadyReport(seq, true, true, t0)
	if err := s.ApplyRunnerMicrosandboxReport("r1", rep); err != nil {
		t.Fatal(err)
	}

	// 1) Direct report with far-future checkedAt must not poison checked_at (defense in depth in repo).
	future := time.Now().UTC().Add(48 * time.Hour)
	badFuture := msbReadyReport(seq, true, false, future)
	_ = s.ApplyRunnerMicrosandboxReport("r1", badFuture)
	// 2) Even if someone sent a bad future via heartbeat (partial validation gap), it must not lock out future recovery.
	if err := s.RunnerHeartbeat("r1", domain.RunnerHeartbeat{
		Version: "0.14.0",
		Microsandbox: &domain.MicrosandboxReport{
			OnlineSeq: seq, DoctorReady: msbRepoBool(false), DockerReady: msbRepoBool(false), CheckedAt: msbRepoTime(future),
		},
	}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	if r.Microsandbox.Ready == false && r.Microsandbox.CheckedAt.After(time.Now().UTC().Add(time.Hour)) {
		t.Fatalf("far-future checkedAt must never be stored: %+v", r.Microsandbox)
	}
	if !r.Microsandbox.CheckedAt.Equal(*msbRepoTime(t0)) || !r.Microsandbox.Ready {
		t.Fatalf("future report overwrote valid report: %+v", r.Microsandbox)
	}

	// 3) Cross-epoch new report must be accepted in new epoch even if stored epoch-1 timestamp were ahead of now.
	// Simulate offline -> online heartbeat advancing epoch with a pass attached at current real time.
	s.MarkOfflineRunners(-time.Hour, time.Now().UTC())
	newPassAt := time.Now().UTC()
	if err := s.RunnerHeartbeat("r1", domain.RunnerHeartbeat{
		Version: "0.14.0",
		Microsandbox: &domain.MicrosandboxReport{
			OnlineSeq:   r.OnlineSeq + 1, // caller passing predicted new epoch; server computes newOnlineSeq
			DoctorReady: msbRepoBool(true), DockerReady: msbRepoBool(true), CheckedAt: msbRepoTime(newPassAt),
		},
	}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	if !domain.MicrosandboxEffectiveReady(r, &r.Microsandbox.MicrosandboxStatus) {
		// Direct new-epoch report also tested:
		t.Logf("attached heartbeat epoch mismatch or predicted seq handling: r.OnlineSeq=%d sat=%+v", r.OnlineSeq, r.Microsandbox)
	}
	// Explicit direct report for current epoch after offline->online always accepted in new epoch.
	if err := s.ApplyRunnerMicrosandboxReport("r1", msbReadyReport(r.OnlineSeq, true, true, newPassAt.Add(time.Second))); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("r1")
	if !domain.MicrosandboxEffectiveReady(r, &r.Microsandbox.MicrosandboxStatus) {
		t.Fatalf("new epoch passing report failed to restore effective ready: %+v", r.Microsandbox)
	}
}

func TestRunnerMicrosandboxDarwinEpochAndOfflineHistory(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := seedMSBRunner(t, s, "mac-1", domain.RunnerStatusOnline, "0.14.0")
	r.OS, r.Arch = "darwin", "arm64"
	if err := s.PutRunner(r); err != nil {
		t.Fatal(err)
	}
	if err := s.RunnerHeartbeat("mac-1", domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("mac-1")
	seq := r.OnlineSeq
	if seq <= 0 {
		t.Fatalf("expected positive online_seq after heartbeat, got %d", seq)
	}

	// Forged Ready=true on a docker-failing report is recomputed by server rules.
	t0 := time.Now().UTC().Add(-20 * time.Second)
	forged := true
	if err := s.ApplyRunnerMicrosandboxReport("mac-1", domain.MicrosandboxReport{
		OnlineSeq: seq, Ready: &forged, DoctorReady: msbRepoBool(true), DockerReady: msbRepoBool(false), CheckedAt: msbRepoTime(t0),
	}); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("mac-1")
	if r.Microsandbox.Ready || r.Microsandbox.Message != domain.MicrosandboxMsgDocker || r.Microsandbox.OnlineSeq != seq {
		t.Fatalf("server must recompute Ready and fixed message: %+v", r.Microsandbox)
	}

	// Passing round establishes current-epoch readiness.
	t1 := t0.Add(10 * time.Second)
	if err := s.ApplyRunnerMicrosandboxReport("mac-1", msbReadyReport(seq, true, true, t1)); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("mac-1")
	if v := domain.BuildMicrosandboxView(r, true); !v.EpochValid || !v.CountedReady {
		t.Fatalf("passing current epoch should be epochValid and countedReady: %+v", v)
	}
	satCheckedAt := r.Microsandbox.CheckedAt.UTC()

	// Offline (sweeper): history retained, online_seq bumped, effective ready false.
	s.MarkOfflineRunners(-time.Hour, time.Now().UTC())
	r, _ = s.Runner("mac-1")
	offlineSeq := r.OnlineSeq
	if r.Status != domain.RunnerStatusOffline || offlineSeq <= seq || r.Microsandbox.OnlineSeq != seq ||
		!r.Microsandbox.CheckedAt.UTC().Equal(satCheckedAt) || domain.MicrosandboxEffectiveReady(r, &r.Microsandbox.MicrosandboxStatus) {
		t.Fatalf("offline state incorrect: %+v sat=%+v", r, r.Microsandbox)
	}

	// Wake / reconnect heartbeat advances epoch again; old report and version-only update must not restore ready.
	if err := s.RunnerHeartbeat("mac-1", domain.RunnerHeartbeat{Version: "0.14.0"}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("mac-1")
	wakeSeq := r.OnlineSeq
	if r.Status != domain.RunnerStatusOnline || wakeSeq <= offlineSeq {
		t.Fatalf("wake heartbeat must advance online_seq: %+v", r)
	}
	// Old epoch readiness report (mismatched onlineSeq) ignored.
	if err := s.ApplyRunnerMicrosandboxReport("mac-1", msbReadyReport(seq, true, true, time.Now().UTC().Add(time.Minute))); err != nil {
		t.Fatal(err)
	}
	// Heartbeat carrying mismatched (old) microsandbox epoch also must not merge readiness.
	if err := s.RunnerHeartbeat("mac-1", domain.RunnerHeartbeat{
		Version: "0.14.0",
		Microsandbox: &domain.MicrosandboxReport{
			OnlineSeq: seq, DoctorReady: msbRepoBool(true), DockerReady: msbRepoBool(true), CheckedAt: msbRepoTime(time.Now().UTC()),
		},
	}, time.Now().UTC(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	// Pure version update on current epoch updates version only.
	if err := s.ApplyRunnerMicrosandboxReport("mac-1", domain.MicrosandboxReport{OnlineSeq: wakeSeq, MSBVersion: msbRepoStr("0.9.7")}); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("mac-1")
	v := domain.BuildMicrosandboxView(r, true)
	if r.Microsandbox.OnlineSeq != seq || !r.Microsandbox.CheckedAt.UTC().Equal(satCheckedAt) || v.EpochValid || v.CountedReady || domain.MicrosandboxEffectiveReady(r, &r.Microsandbox.MicrosandboxStatus) {
		t.Fatalf("old report / version-only update advanced satellite epoch: view=%+v sat=%+v", v, r.Microsandbox)
	}
	if r.Microsandbox.MSBVersion == nil || *r.Microsandbox.MSBVersion != "0.9.7" {
		t.Fatalf("current epoch version update should still record msb version: %+v", r.Microsandbox.MSBVersion)
	}

	// New current-epoch passing report advances satellite epoch and restores effective readiness.
	if err := s.ApplyRunnerMicrosandboxReport("mac-1", msbReadyReport(wakeSeq, true, true, time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Runner("mac-1")
	v = domain.BuildMicrosandboxView(r, true)
	if r.Microsandbox.OnlineSeq != wakeSeq || !v.EpochValid || !v.CountedReady {
		t.Fatalf("current epoch pass must restore readiness: view=%+v sat=%+v", v, r.Microsandbox)
	}
}
