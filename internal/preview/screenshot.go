package preview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"

	"agentflow/internal/domain"
)

// browserCandidates lists headless-capable Chromium flavors in probe order.
// Capture stays opt-in: when none is found the worker logs once and the
// preview lifecycle continues without a screenshot.
var browserNames = []string{
	"google-chrome",
	"google-chrome-stable",
	"chromium",
	"chromium-browser",
	"chrome",
	"msedge",
}

var browserPaths = []string{
	"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	"/Applications/Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary",
	"/Applications/Chromium.app/Contents/MacOS/Chromium",
	"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
}

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// screenshotsEnabled reports whether capture should run for this deployment:
// not disabled by env and a capture origin is resolvable.
func (s *Service) screenshotsEnabled() bool {
	if s == nil || s.cfg.ScreenshotDisabled {
		return false
	}
	return strings.TrimSpace(s.captureOrigin()) != ""
}

// captureOrigin resolves where the worker can reach the preview gateway.
// AGENTFLOW_PREVIEW_SCREENSHOT_BASE_URL wins; the configured preview serving
// origin (AGENTFLOW_PREVIEW_PUBLIC_URL) is the fallback. Local single-host
// deployments usually set neither and capture stays off.
func (s *Service) captureOrigin() string {
	if base := strings.TrimSpace(s.cfg.ScreenshotBaseURL); base != "" {
		return strings.TrimRight(base, "/")
	}
	if host := strings.TrimSpace(s.cfg.PublicHost); host != "" {
		scheme := strings.TrimSpace(s.cfg.PublicScheme)
		if scheme == "" {
			scheme = "https"
		}
		return scheme + "://" + host
	}
	return ""
}

// findBrowser returns a usable headless browser binary or "".
func findBrowser(preferred string) string {
	if preferred != "" {
		if _, err := os.Stat(preferred); err == nil {
			return preferred
		}
		if path, err := exec.LookPath(preferred); err == nil {
			return path
		}
		return ""
	}
	for _, name := range browserNames {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	for _, path := range browserPaths {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

// captureURL mints a preview session for the worker and returns the gateway
// URL to render. Sessions are the only supported access path for
// /preview/{token}/, so the worker uses the same grant Studio gets.
func (s *Service) captureURL(p domain.RunPreview) (string, error) {
	if !p.Serveable() {
		return "", fmt.Errorf("preview %s is not serveable", p.ID)
	}
	origin := s.captureOrigin()
	if origin == "" {
		return "", fmt.Errorf("no screenshot capture origin configured")
	}
	token, hash, err := newOpaqueToken()
	if err != nil {
		return "", err
	}
	now := s.clock()
	session := domain.PreviewSession{
		PreviewID:  p.ID,
		TokenHash:  hash,
		ExpiresAt:  now.Add(s.cfg.SessionTTL),
		CreatedAt:  now,
	}
	if err := s.repo.PutPreviewSession(session); err != nil {
		return "", err
	}
	_ = s.repo.MarkPreviewAccessed(p.ID, now)
	return origin + PreviewBasePath(token) + "/", nil
}

// captureScreenshot renders the preview gateway URL once with a headless
// Chromium and stores the PNG in the preview blob store. It never fails the
// preview lifecycle: every problem is logged and surfaced as a run event.
func (s *Service) captureScreenshot(p domain.RunPreview) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("preview screenshot %s: recovered: %v", p.ID, r)
		}
	}()
	if !s.screenshotsEnabled() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.ScreenshotTimeout)
	defer cancel()

	bin := findBrowser(s.cfg.ScreenshotBin)
	if bin == "" {
		log.Printf("preview screenshot %s: no headless browser found, capture skipped", p.ID)
		return
	}
	url, err := s.captureURL(p)
	if err != nil {
		log.Printf("preview screenshot %s: %v", p.ID, err)
		return
	}
	if err := s.renderScreenshot(ctx, p, bin, url); err != nil {
		s.failScreenshot(p, err.Error())
		return
	}
	s.event(p.RunID, "preview.screenshot.ready", "delivered screenshot captured")
}

// renderScreenshot runs the browser and persists the PNG under its
// content key, then records the key on the preview row.
func (s *Service) renderScreenshot(ctx context.Context, p domain.RunPreview, bin, url string) error {
	tmp, err := os.CreateTemp("", "af-shot-*.png")
	if err != nil {
		return err
	}
	out := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(out)

	// --no-sandbox keeps headless Chromium usable inside containers running
	// as root; the rendered content is the platform's own preview gateway.
	budget := int64(12000)
	if s.cfg.ScreenshotTimeout > 2*time.Second {
		budget = int64((s.cfg.ScreenshotTimeout - time.Second).Seconds() * 1000)
		if budget > 15000 {
			budget = 15000
		}
		if budget < 1000 {
			budget = 1000
		}
	}
	args := []string{
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--hide-scrollbars",
		fmt.Sprintf("--window-size=%d,%d", s.cfg.ScreenshotWidth, s.cfg.ScreenshotHeight),
		fmt.Sprintf("--virtual-time-budget=%d", budget),
		"--screenshot=" + out,
		url,
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	if combined, err := cmd.CombinedOutput(); err != nil {
		detail := strings.TrimSpace(string(combined))
		if len(detail) > 400 {
			detail = detail[len(detail)-400:]
		}
		return fmt.Errorf("headless capture failed: %s", clipPreviewError(detail))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	if len(data) == 0 || !bytes.HasPrefix(data, pngMagic) {
		return fmt.Errorf("browser did not produce a PNG")
	}
	if len(data) > MaxScreenshotBytes {
		return fmt.Errorf("screenshot exceeds %d bytes", MaxScreenshotBytes)
	}
	sum := sha256.Sum256(data)
	key := ContentKey(hex.EncodeToString(sum[:]))
	if err := s.store.Put(ctx, key, bytes.NewReader(data), int64(len(data)), hex.EncodeToString(sum[:])); err != nil {
		return err
	}
	if err := s.repo.UpdatePreviewScreenshot(p.ID, key, s.clock()); err != nil {
		_ = s.store.Delete(ctx, key)
		return err
	}
	return nil
}

func (s *Service) failScreenshot(p domain.RunPreview, msg string) {
	log.Printf("preview screenshot %s: %s", p.ID, msg)
	s.event(p.RunID, "preview.screenshot.failed", clipPreviewError(msg))
}
