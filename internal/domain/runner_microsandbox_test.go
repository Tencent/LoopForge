package domain

import (
	"strings"
	"testing"
	"time"
)

func msbStrPtr(s string) *string { return &s }

func TestMicrosandboxPlatformSupported(t *testing.T) {
	for _, tc := range []struct {
		os, arch string
		want     bool
	}{
		{"linux", "amd64", true},
		{"linux", "x86_64", true},
		{"linux", "arm64", true},
		{"linux", "aarch64", true},
		{"Linux", "AMD64", true},
		{" linux ", " x86_64 ", true},
		{"darwin", "arm64", true},
		{"darwin", "aarch64", true},
		{"Darwin", "ARM64", true},
		{" darwin ", " aarch64 ", true},
		{"darwin", "amd64", false},
		{"darwin", "x86_64", false},
		{"darwin", "386", false},
		{"windows", "amd64", false},
		{"windows", "arm64", false},
		{"linux", "386", false},
		{"linux", "arm", false},
		{"", "amd64", false},
	} {
		if got := MicrosandboxPlatformSupported(tc.os, tc.arch); got != tc.want {
			t.Errorf("MicrosandboxPlatformSupported(%q,%q)=%v want %v", tc.os, tc.arch, got, tc.want)
		}
	}
}

func TestRunnerSupportMicrosandboxAndClassification(t *testing.T) {
	if RunnerVersionMicrosandbox != "0.14.0" {
		t.Fatalf("RunnerVersionMicrosandbox=%q want unchanged 0.14.0", RunnerVersionMicrosandbox)
	}
	for _, tc := range []struct {
		name, os, arch, version string
		support                 bool
		class                   string
	}{
		{"0.13.9 outdated", "linux", "amd64", "0.13.9", false, MicrosandboxSupportRunnerOutdated},
		{"0.14.0 supported", "linux", "x86_64", "0.14.0", true, MicrosandboxSupportSupported},
		{"0.14.1 supported", "linux", "arm64", "0.14.1", true, MicrosandboxSupportSupported},
		{"v prefix supported", "linux", "aarch64", "v0.14.0", true, MicrosandboxSupportSupported},
		{"missing version", "linux", "amd64", "", false, MicrosandboxSupportRunnerUnknown},
		{"garbage version", "linux", "amd64", "abc", false, MicrosandboxSupportRunnerUnknown},
		{"prerelease unparsable", "linux", "amd64", "0.14.0-rc1", false, MicrosandboxSupportRunnerUnknown},
		{"mac arm64 0.14.0 supported", "darwin", "arm64", "0.14.0", true, MicrosandboxSupportSupported},
		{"mac aarch64 0.14.1 supported", "darwin", "aarch64", "0.14.1", true, MicrosandboxSupportSupported},
		{"mac arm64 0.13.9 outdated", "darwin", "arm64", "0.13.9", false, MicrosandboxSupportRunnerOutdated},
		{"mac arm64 missing version unknown", "darwin", "arm64", "", false, MicrosandboxSupportRunnerUnknown},
		{"mac arm64 garbage version unknown", "darwin", "arm64", "abc", false, MicrosandboxSupportRunnerUnknown},
		{"intel mac priority over outdated", "darwin", "amd64", "0.13.9", false, MicrosandboxSupportUnsupportedPlatform},
		{"x86_64 mac unsupported", "darwin", "x86_64", "0.14.0", false, MicrosandboxSupportUnsupportedPlatform},
		{"platform priority over outdated", "darwin", "amd64", "0.13.0", false, MicrosandboxSupportUnsupportedPlatform},
		{"platform priority over unknown", "windows", "amd64", "abc", false, MicrosandboxSupportUnsupportedPlatform},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Runner{OS: tc.os, Arch: tc.arch, RunnerVersion: tc.version}
			if got := r.SupportMicrosandbox(); got != tc.support {
				t.Errorf("SupportMicrosandbox()=%v want %v", got, tc.support)
			}
			if got := ClassifyMicrosandboxSupport(r); got != tc.class {
				t.Errorf("ClassifyMicrosandboxSupport()=%q want %q", got, tc.class)
			}
		})
	}
}

func TestVersionAtLeastRegression(t *testing.T) {
	for _, tc := range []struct {
		have, want string
		wantOK     bool
	}{
		{"0.14.0", "0.14.0", true},
		{"0.14", "0.14.0", true},
		{"v0.14.1", "0.14.0", true},
		{"0.13.9", "0.14.0", false},
		{"0.14.0-rc1", "0.14.0", false},
		{"", "0.14.0", false},
		{"abc", "0.14.0", false},
	} {
		if got := versionAtLeast(tc.have, tc.want); got != tc.wantOK {
			t.Errorf("versionAtLeast(%q,%q)=%v want %v", tc.have, tc.want, got, tc.wantOK)
		}
	}
}

func TestNormalizeMicrosandboxVersion(t *testing.T) {
	for _, tc := range []struct {
		in     string
		want   string
		wantOK bool
	}{
		{"0.9.0", "0.9.0", true},
		{"  v0.14.0\n", "0.14.0", true},
		{"26.1.4", "26.1.4", true},
		{"1.2", "1.2", true},
		{"1.2.3.4-rc.1", "1.2.3.4-rc.1", true},
		// Real CLIs print "<name> <version>": msb --version is a clap derive command
		// (name = "msb", version = ...) whose default output is "msb <version>".
		{"msb 0.8.7", "0.8.7", true},
		{"msb 0.8.7\n", "0.8.7", true},
		{"msb version 0.9.0", "0.9.0", true},
		{"", "", false},
		{"   ", "", false},
		{"1.2\n3.4", "", false},
		{"abc", "", false},
		{"token=SECRET", "", false},
		{"192.168.1.1", "", false},
		{"10.0.0.1", "", false},
		{"0.0.0\nHost setup is ready token=SECRET", "", false},
		{strings.Repeat("1", 65), "", false},
		{"1.2.3\x00", "", false},
	} {
		got, ok := NormalizeMicrosandboxVersion(tc.in)
		if ok != tc.wantOK || (ok && got != tc.want) {
			t.Errorf("NormalizeMicrosandboxVersion(%q)=(%q,%v) want (%q,%v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestBuildMicrosandboxMessage(t *testing.T) {
	const msbMsg = "请在执行机器上运行 `msb doctor` 检查环境"
	const dockerMsg = "请检查执行机器上的 Docker 服务和当前用户访问权限"
	if got := BuildMicrosandboxMessage(true, true); got != "" {
		t.Errorf("both ready message=%q want empty", got)
	}
	if got := BuildMicrosandboxMessage(false, true); got != msbMsg {
		t.Errorf("msb fail message=%q", got)
	}
	if got := BuildMicrosandboxMessage(true, false); got != dockerMsg {
		t.Errorf("docker fail message=%q", got)
	}
	both := BuildMicrosandboxMessage(false, false)
	if both != msbMsg+"\n"+dockerMsg || len(both) >= 512 {
		t.Errorf("both fail message=%q len=%d", both, len(both))
	}
}

func TestMicrosandboxEffectiveReady(t *testing.T) {
	now := time.Now().UTC()
	old := now.Add(-time.Hour) // older than 301s must still count when latest report passes (no grace period)
	r := Runner{
		ID: "r1", Status: RunnerStatusOnline, OS: "linux", Arch: "amd64",
		RunnerVersion: "0.14.0", OnlineSeq: 3,
	}
	base := &MicrosandboxStatus{
		Ready: true, DoctorReady: true, DockerReady: true,
		CheckedAt: &now, OnlineSeq: 3,
	}
	if !MicrosandboxEffectiveReady(r, base) {
		t.Fatal("expected effective ready for matching online epoch")
	}
	withoutVersions := *base
	withoutVersions.MSBVersion = nil
	withoutVersions.DockerVersion = nil
	if !MicrosandboxEffectiveReady(r, &withoutVersions) {
		t.Fatal("unknown versions must not prevent effective ready")
	}
	oldCheck := *base
	oldCheck.CheckedAt = &old
	if !MicrosandboxEffectiveReady(r, &oldCheck) {
		t.Fatal("old checkedAt must still count without grace-period window")
	}
	staleEpoch := *base
	staleEpoch.OnlineSeq = 2
	if MicrosandboxEffectiveReady(r, &staleEpoch) {
		t.Fatal("stale epoch must not be effectively ready")
	}
	offline := r
	offline.Status = RunnerStatusOffline
	if MicrosandboxEffectiveReady(offline, base) {
		t.Fatal("offline runner must not be effectively ready")
	}
	badVersion := r
	badVersion.RunnerVersion = "0.13.9"
	if MicrosandboxEffectiveReady(badVersion, base) {
		t.Fatal("outdated runner must not be effectively ready")
	}
	noCheck := *base
	noCheck.CheckedAt = nil
	if MicrosandboxEffectiveReady(r, &noCheck) {
		t.Fatal("nil checkedAt must not be effectively ready")
	}
	dockerDown := *base
	dockerDown.Ready = true // client-forged Ready must be ignored in favor of dockerReady
	dockerDown.DockerReady = false
	if MicrosandboxEffectiveReady(r, &dockerDown) {
		t.Fatal("dockerReady=false must not be effectively ready even if Ready=true")
	}
}

func TestBuildPlatformMicrosandboxView(t *testing.T) {
	now := time.Now().UTC()
	mk := func(id, status, msb, docker string) Runner {
		r := Runner{ID: id, Status: status, OS: "linux", Arch: "amd64", RunnerVersion: "0.14.0", OnlineSeq: 2}
		msbOK := msb == "ok"
		dockerOK := docker == "ok"
		st := MicrosandboxStatus{
			DoctorReady: msbOK, DockerReady: dockerOK, Ready: msbOK && dockerOK,
			CheckedAt: &now, OnlineSeq: 2, Message: BuildMicrosandboxMessage(msbOK, dockerOK),
		}
		v := MicrosandboxView{MicrosandboxStatus: st, Support: ClassifyMicrosandboxSupport(r)}
		r.Microsandbox = &v
		return r
	}

	// Only split pass across nodes A and B: 0 ready, no stitching.
	split := BuildPlatformMicrosandboxView([]Runner{mk("b", "online", "no", "ok"), mk("a", "online", "ok", "no")})
	if split.ReadyCount != 0 || !split.PoolOnline || !split.NodePresent {
		t.Fatalf("split pass view=%+v", split)
	}
	if split.DoctorReady && split.DockerReady {
		t.Fatal("display snapshot must not stitch doctorReady from one node and dockerReady from another")
	}

	// A offline with msb version cached, B ready online with unknown msb version.
	a := mk("a", "offline", "ok", "ok")
	a.Microsandbox.MSBVersion = msbStrPtr("0.9.0")
	b := mk("b", "online", "ok", "ok")
	switched := BuildPlatformMicrosandboxView([]Runner{a, b})
	if switched.ReadyCount != 1 || !switched.PoolOnline || !switched.NodePresent {
		t.Fatalf("switched readyCount view=%+v", switched)
	}
	if switched.MSBVersion != nil {
		t.Fatalf("must not reuse A's msbVersion on B: %+v", switched.MSBVersion)
	}

	// All offline: PoolOnline=false, ReadyCount=0, history retained from deterministic first ID.
	a1 := mk("a", "offline", "ok", "ok")
	a1.Microsandbox.MSBVersion = msbStrPtr("0.8.0")
	offlineAll := BuildPlatformMicrosandboxView([]Runner{mk("z", "offline", "ok", "no"), a1})
	if offlineAll.PoolOnline || offlineAll.ReadyCount != 0 || !offlineAll.NodePresent {
		t.Fatalf("all offline view=%+v", offlineAll)
	}
	if offlineAll.MSBVersion == nil || *offlineAll.MSBVersion != "0.8.0" || offlineAll.CheckedAt == nil {
		t.Fatalf("offline history must be retained from selected node: %+v", offlineAll)
	}

	// Empty pool.
	empty := BuildPlatformMicrosandboxView(nil)
	if empty.NodePresent || empty.PoolOnline || empty.ReadyCount != 0 || empty.CheckedAt != nil {
		t.Fatalf("empty pool view=%+v", empty)
	}
}

func TestValidateMicrosandboxReportBoundaries(t *testing.T) {
	now := time.Now().UTC()
	validVer := "0.9.0"
	badVer := "10.1.2.3"
	if err := ValidateMicrosandboxReport(MicrosandboxReport{OnlineSeq: 1, MSBVersion: &validVer}, now); err != nil {
		t.Fatalf("valid version-only report rejected: %v", err)
	}
	for _, tc := range []MicrosandboxReport{
		{OnlineSeq: 0, MSBVersion: &validVer},
		{OnlineSeq: -2, MSBVersion: &validVer},
		{OnlineSeq: 1},
		{OnlineSeq: 1, DoctorReady: msbTestBool(true)},
		{OnlineSeq: 1, DoctorReady: msbTestBool(true), DockerReady: msbTestBool(true)},
		{OnlineSeq: 1, CheckedAt: &now},
		{OnlineSeq: 1, DoctorReady: msbTestBool(true), DockerReady: msbTestBool(true), CheckedAt: ptrZeroTime()},
		{OnlineSeq: 1, DoctorReady: msbTestBool(true), DockerReady: msbTestBool(true), CheckedAt: ptrTimeValue(now.Add(time.Hour))},
		{OnlineSeq: 1, MSBVersion: &badVer},
		// Valid future within 5min tolerance should pass:
	} {
		if err := ValidateMicrosandboxReport(tc, now); err == nil {
			t.Errorf("expected error for report %+v", tc)
		}
	}
	future2min := now.Add(2 * time.Minute)
	if err := ValidateMicrosandboxReport(MicrosandboxReport{
		OnlineSeq: 1, DoctorReady: msbTestBool(true), DockerReady: msbTestBool(false), CheckedAt: &future2min,
	}, now); err != nil {
		t.Fatalf("future checkedAt within 5min tolerance should be accepted: %v", err)
	}
	// Old checkedAt is structurally valid (200 no-op handled by repo, not 400).
	old := now.Add(-time.Hour)
	if err := ValidateMicrosandboxReport(MicrosandboxReport{
		OnlineSeq: 1, DoctorReady: msbTestBool(true), DockerReady: msbTestBool(true), CheckedAt: &old,
	}, now); err != nil {
		t.Fatalf("old checkedAt is valid structure (idempotent no-op): %v", err)
	}
}

func msbTestBool(b bool) *bool { return &b }
func ptrZeroTime() *time.Time {
	var z time.Time
	return &z
}
func ptrTimeValue(t time.Time) *time.Time { return &t }

func TestMicrosandboxViewEpochValidFlag(t *testing.T) {
	now := time.Now().UTC()
	r := Runner{ID: "r1", Status: RunnerStatusOnline, OS: "linux", Arch: "amd64", RunnerVersion: "0.14.0", OnlineSeq: 3}
	st := MicrosandboxStatus{Ready: true, DoctorReady: true, DockerReady: true, CheckedAt: &now, OnlineSeq: 1}
	r.Microsandbox = &MicrosandboxView{MicrosandboxStatus: st}
	v := BuildMicrosandboxView(r, true)
	if v.EpochValid {
		t.Fatal("stale satellite epoch (1 != runner 3) must yield EpochValid=false")
	}
	if !v.CountedReady == false {
		t.Fatal("countedReady must be false")
	}
	st.OnlineSeq = 3
	r.Microsandbox.MicrosandboxStatus = st
	v2 := BuildMicrosandboxView(r, true)
	if !v2.EpochValid || !v2.CountedReady {
		t.Fatalf("matching epoch must yield EpochValid=true and CountedReady=true: %+v", v2)
	}

	// Platform view EpochValid from the single selected node.
	r2 := Runner{ID: "r0", Status: RunnerStatusOnline, OS: "linux", Arch: "amd64", RunnerVersion: "0.14.0", OnlineSeq: 5}
	stOld := st
	stOld.OnlineSeq = 2
	r2.Microsandbox = &MicrosandboxView{MicrosandboxStatus: stOld}
	pv := BuildPlatformMicrosandboxView([]Runner{r2})
	if pv.EpochValid {
		t.Fatalf("platform selected stale node must have EpochValid=false: %+v", pv)
	}
}

func TestBuildPlatformMicrosandboxViewExposesSelectedOSArch(t *testing.T) {
	now := time.Now().UTC()
	mac := Runner{ID: "a-mac", OS: "darwin", Arch: "amd64", RunnerVersion: "0.14.0", Status: RunnerStatusOnline, OnlineSeq: 1}
	mac.Microsandbox = &MicrosandboxView{MicrosandboxStatus: MicrosandboxStatus{
		DoctorReady: true, DockerReady: false, CheckedAt: &now, OnlineSeq: 1,
	}}
	lin := Runner{ID: "b-lin", OS: "linux", Arch: "amd64", RunnerVersion: "0.14.0", Status: RunnerStatusOnline, OnlineSeq: 1}
	lin.Microsandbox = &MicrosandboxView{MicrosandboxStatus: MicrosandboxStatus{
		DoctorReady: true, DockerReady: true, CheckedAt: &now, OnlineSeq: 1,
	}}
	pv := BuildPlatformMicrosandboxView([]Runner{mac, lin})
	if pv.OS != "linux" || pv.Arch != "amd64" {
		t.Fatalf("selected ready Linux node should supply os/arch, got %q/%q", pv.OS, pv.Arch)
	}
	linOffline := lin
	linOffline.Status = RunnerStatusOffline
	pv2 := BuildPlatformMicrosandboxView([]Runner{mac, linOffline})
	if pv2.OS != "darwin" || pv2.Arch != "amd64" {
		t.Fatalf("when mac node selected its os/arch must be exposed, got %q/%q", pv2.OS, pv2.Arch)
	}
	empty := BuildPlatformMicrosandboxView(nil)
	if empty.OS != "" || empty.Arch != "" {
		t.Fatalf("empty pool must not invent os/arch: %q/%q", empty.OS, empty.Arch)
	}
}
