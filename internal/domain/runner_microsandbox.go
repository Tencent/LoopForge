package domain

import (
	"errors"
	"net/netip"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Microsandbox support classifications (ordered by R4 card priority after the
// offline overlay). Frontend consumes these directly and never parses Runner versions.
const (
	MicrosandboxSupportUnsupportedPlatform = "unsupported_platform"
	MicrosandboxSupportRunnerOutdated      = "runner_outdated"
	MicrosandboxSupportRunnerUnknown       = "runner_unknown"
	MicrosandboxSupportSupported           = "supported"
)

const (
	MicrosandboxMsgDoctor = "请在执行机器上运行 `msb doctor` 检查环境"
	MicrosandboxMsgDocker = "请检查执行机器上的 Docker 服务和当前用户访问权限"
)

var microsandboxVersionRe = regexp.MustCompile(`^v?\d+(?:\.\d+){1,3}(?:[-+][0-9A-Za-z.-]+)?$`)

// MicrosandboxPlatformSupported reports whether the OS/arch pair belongs to the
// Microsandbox environment self-check matrix (not task-scheduling admission).
// Linux supports amd64/x86_64/arm64/aarch64; macOS only native Apple Silicon arm64/aarch64.
func MicrosandboxPlatformSupported(osName, arch string) bool {
	osName = strings.ToLower(strings.TrimSpace(osName))
	arch = strings.ToLower(strings.TrimSpace(arch))
	switch osName {
	case "linux":
		switch arch {
		case "amd64", "x86_64", "arm64", "aarch64":
			return true
		}
	case "darwin":
		switch arch {
		case "arm64", "aarch64":
			return true
		}
	}
	return false
}

func ClassifyMicrosandboxSupport(r Runner) string {
	if !MicrosandboxPlatformSupported(r.OS, r.Arch) {
		return MicrosandboxSupportUnsupportedPlatform
	}
	if _, ok := parseRunnerVersion(r.RunnerVersion); !ok {
		return MicrosandboxSupportRunnerUnknown
	}
	if !versionAtLeast(r.RunnerVersion, RunnerVersionMicrosandbox) {
		return MicrosandboxSupportRunnerOutdated
	}
	return MicrosandboxSupportSupported
}

// MicrosandboxStatus is the Q22 seven-field persisted status (OnlineSeq is the
// internal epoch of CheckedAt's readiness check and is never serialized).
type MicrosandboxStatus struct {
	Ready         bool       `json:"ready"`
	DoctorReady   bool       `json:"doctorReady"`
	DockerReady   bool       `json:"dockerReady"`
	MSBVersion    *string    `json:"msbVersion"`
	DockerVersion *string    `json:"dockerVersion"`
	CheckedAt     *time.Time `json:"checkedAt"`
	Message       string     `json:"message"`
	OnlineSeq     int64      `json:"-"`
}

// MicrosandboxReport is the Runner -> server payload. Ready and CheckedAt/Docker/MSB
// fields are partial-update hints; the server recomputes Ready and Message and
// ignores any client-supplied free-text message.
type MicrosandboxReport struct {
	OnlineSeq     int64      `json:"onlineSeq"`
	Ready         *bool      `json:"ready,omitempty"`
	DoctorReady   *bool      `json:"doctorReady,omitempty"`
	DockerReady   *bool      `json:"dockerReady,omitempty"`
	CheckedAt     *time.Time `json:"checkedAt,omitempty"`
	MSBVersion    *string    `json:"msbVersion,omitempty"`
	DockerVersion *string    `json:"dockerVersion,omitempty"`
}

type MicrosandboxView struct {
	MicrosandboxStatus
	Support      string `json:"support"`
	CountedReady bool   `json:"countedReady"`
	// EpochValid reports whether CheckedAt belongs to the runner's current online_seq epoch.
	// Old-epoch diagnostics are retained for offline/history display but never shown as current ready.
	EpochValid bool `json:"epochValid"`
}

type PlatformMicrosandboxView struct {
	MicrosandboxStatus
	Support     string `json:"support"`
	ReadyCount  int    `json:"readyCount"`
	PoolOnline  bool   `json:"poolOnline"`
	NodePresent bool   `json:"nodePresent"`
	EpochValid  bool   `json:"epochValid"`
	// OS/Arch come from the single selected display node so platform cards can
	// render the same macOS-specific unsupported guidance as personal cards.
	OS   string `json:"os,omitempty"`
	Arch string `json:"arch,omitempty"`
}

// NormalizeMicrosandboxVersion extracts a semver-like version token with an
// optional v prefix, stripping the prefix. CLIs print "<name> <version>" (msb
// --version is a clap command whose default output is "msb <version>"), so only
// the last space-separated token of a single line is considered. Bare IPv4
// addresses, control chars (multi-line output) and values longer than 64 chars
// are rejected.
func NormalizeMicrosandboxVersion(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 64 {
		return "", false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	if i := strings.LastIndexByte(s, ' '); i >= 0 {
		s = s[i+1:]
	}
	if !microsandboxVersionRe.MatchString(s) {
		return "", false
	}
	if addr, err := netip.ParseAddr(s); err == nil && addr.Is4() {
		return "", false
	}
	return strings.TrimPrefix(s, "v"), true
}

// BuildMicrosandboxMessage produces only fixed sanitized guidance from the two
// check outcomes; client text is never used.
func BuildMicrosandboxMessage(doctorReady, dockerReady bool) string {
	switch {
	case doctorReady && dockerReady:
		return ""
	case !doctorReady && dockerReady:
		return MicrosandboxMsgDoctor
	case doctorReady && !dockerReady:
		return MicrosandboxMsgDocker
	default:
		return MicrosandboxMsgDoctor + "\n" + MicrosandboxMsgDocker
	}
}

// HasCompleteMicrosandboxReadiness reports whether the readiness triplet is fully present.
func (r MicrosandboxReport) HasCompleteMicrosandboxReadiness() bool {
	return r.DoctorReady != nil && r.DockerReady != nil && r.CheckedAt != nil
}

// HasPartialMicrosandboxReadiness reports a broken triplet (1 or 2 of the 3 fields set).
func (r MicrosandboxReport) HasPartialMicrosandboxReadiness() bool {
	n := 0
	if r.DoctorReady != nil {
		n++
	}
	if r.DockerReady != nil {
		n++
	}
	if r.CheckedAt != nil {
		n++
	}
	return n > 0 && n < 3
}

// ValidateMicrosandboxReport validates report structure at the HTTP trust boundary.
// Stale epoch or old checkedAt values are NOT structural errors (they are 200 no-ops).
func ValidateMicrosandboxReport(r MicrosandboxReport, now time.Time) error {
	if r.OnlineSeq <= 0 {
		return errors.New("onlineSeq must be positive")
	}
	if r.HasPartialMicrosandboxReadiness() {
		return errors.New("doctorReady, dockerReady and checkedAt must be reported together")
	}
	readyValid := false
	if r.HasCompleteMicrosandboxReadiness() {
		if r.CheckedAt.IsZero() || r.CheckedAt.After(now.Add(5*time.Minute)) {
			return errors.New("checkedAt is invalid")
		}
		readyValid = true
	}
	versionValid := false
	if r.MSBVersion != nil {
		if _, ok := NormalizeMicrosandboxVersion(*r.MSBVersion); ok {
			versionValid = true
		}
	}
	if r.DockerVersion != nil {
		if _, ok := NormalizeMicrosandboxVersion(*r.DockerVersion); ok {
			versionValid = true
		}
	}
	if !readyValid && !versionValid {
		return errors.New("report contains no valid readiness or version update")
	}
	return nil
}

// MicrosandboxEffectiveReady reports whether the runner is ready to count right
// now in the current online epoch, with no time-based grace period.
func MicrosandboxEffectiveReady(r Runner, status *MicrosandboxStatus) bool {
	if status == nil || r.Status != RunnerStatusOnline || !r.SupportMicrosandbox() {
		return false
	}
	if status.CheckedAt == nil || status.OnlineSeq != r.OnlineSeq {
		return false
	}
	return status.DoctorReady && status.DockerReady
}

func microsandboxStatusOf(r Runner) MicrosandboxStatus {
	if r.Microsandbox == nil {
		return MicrosandboxStatus{}
	}
	return r.Microsandbox.MicrosandboxStatus
}

// BuildMicrosandboxView builds the per-runner card view for a viewer with the
// given CanUseInConversation permission.
func BuildMicrosandboxView(r Runner, canUse bool) MicrosandboxView {
	st := microsandboxStatusOf(r)
	return MicrosandboxView{
		MicrosandboxStatus: st,
		Support:            ClassifyMicrosandboxSupport(r),
		CountedReady:       canUse && MicrosandboxEffectiveReady(r, &st),
		EpochValid:         st.CheckedAt != nil && r.OnlineSeq > 0 && st.OnlineSeq == r.OnlineSeq,
	}
}

// BuildPlatformMicrosandboxView picks a single display node from project-scoped
// pool candidates (effective-ready first, then online, then ID ascending) and
// computes the 0/1 pool contribution. Fields never mix across nodes.
func BuildPlatformMicrosandboxView(candidates []Runner) PlatformMicrosandboxView {
	out := PlatformMicrosandboxView{Support: MicrosandboxSupportSupported}
	if len(candidates) == 0 {
		return out
	}
	ordered := append([]Runner(nil), candidates...)
	poolOnline := false
	for _, c := range ordered {
		if c.Status == RunnerStatusOnline {
			poolOnline = true
		}
		st := microsandboxStatusOf(c)
		if MicrosandboxEffectiveReady(c, &st) {
			out.ReadyCount = 1
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		si, sj := microsandboxStatusOf(ordered[i]), microsandboxStatusOf(ordered[j])
		ri, rj := MicrosandboxEffectiveReady(ordered[i], &si), MicrosandboxEffectiveReady(ordered[j], &sj)
		if ri != rj {
			return ri
		}
		oi, oj := ordered[i].Status == RunnerStatusOnline, ordered[j].Status == RunnerStatusOnline
		if oi != oj {
			return oi
		}
		return ordered[i].ID < ordered[j].ID
	})
	sel := ordered[0]
	out.OS = sel.OS
	out.Arch = sel.Arch
	out.PoolOnline = poolOnline
	out.NodePresent = true
	out.MicrosandboxStatus = microsandboxStatusOf(sel)
	out.Support = ClassifyMicrosandboxSupport(sel)
	out.EpochValid = out.CheckedAt != nil && sel.OnlineSeq > 0 && out.MicrosandboxStatus.OnlineSeq == sel.OnlineSeq
	return out
}
