package domain

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Compose preview host onboarding (docs/proposals/compose-preview-environments.md §9):
// a runner started with --preview-host reports RunnerPreviewHost in its
// heartbeat, and a platform administrator picks it on the 执行机器 page. The
// chosen runner, URL template and shared secret are ComposePreviewHost.

// Verify listener states reported by a preview host.
const (
	PreviewVerifyListening = "listening" // secret loaded, answering Caddy
	PreviewVerifyWaiting   = "waiting"   // bound, waiting to be chosen as the preview host

	PreviewSecretExplicit = "explicit" // LOOPFORGE_PREVIEW_SECRET
	PreviewSecretPlatform = "platform" // fetched from the control plane
)

// RunnerPreviewHost is the preview host capability a runner reports.
type RunnerPreviewHost struct {
	HostIP       string `json:"hostIp,omitempty"` // primary outbound IPv4
	EdgePort     int    `json:"edgePort,omitempty"`
	CaddyRunning bool   `json:"caddyRunning"`
	Verify       string `json:"verify,omitempty"`
	// ConfigVersion is the platform preview configuration the verify
	// listener currently uses; 0 when it has none.
	ConfigVersion int64 `json:"configVersion,omitempty"`
	// SecretSource is PreviewSecretExplicit when LOOPFORGE_PREVIEW_SECRET is
	// set: the runner never takes the platform secret then.
	SecretSource string    `json:"secretSource,omitempty"`
	Error        string    `json:"error,omitempty"`
	ReportedAt   time.Time `json:"reportedAt,omitempty"`
}

// ComposePreviewHost is the platform preview host setting. Secret never
// leaves the control plane except to the chosen runner's own session.
type ComposePreviewHost struct {
	RunnerID string `json:"runnerId"`
	BaseURL  string `json:"baseUrl"`
	Secret   string `json:"-"`
	// PreviousSecret is set only within the rotation grace window.
	PreviousSecret string    `json:"-"`
	Version        int64     `json:"version"`
	UpdatedBy      int64     `json:"updatedBy,omitempty"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// DefaultPreviewBaseURL is the sslip.io URL template for a host IP and edge
// port; sslip needs the dashed form of the address.
func DefaultPreviewBaseURL(hostIP string, edgePort int) string {
	ip := net.ParseIP(strings.TrimSpace(hostIP)).To4()
	if ip == nil {
		return ""
	}
	url := "http://{id}." + strings.ReplaceAll(ip.String(), ".", "-") + ".sslip.io"
	if edgePort > 0 && edgePort != 80 {
		url += ":" + strconv.Itoa(edgePort)
	}
	return url
}

// PreviewHostBlocker explains why the runner cannot become the preview host,
// or returns "".
func (r Runner) PreviewHostBlocker() string {
	if r.SupportsComposePreview() {
		return ""
	}
	version := strings.TrimSpace(r.RunnerVersion)
	if version == "" {
		version = "未知"
	}
	return fmt.Sprintf("执行机器版本 %s 过低，需升级至 %s 及以上才能设为预览主机", version, RunnerVersionComposePreview)
}
