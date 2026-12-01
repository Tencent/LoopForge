package preview

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// onePixelPNG is a valid 1x1 transparent PNG used as the capture fixture.
var onePixelPNG = mustBase64("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")

func mustBase64(raw string) []byte {
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		panic(err)
	}
	return data
}

// stubBrowser writes a script that behaves like headless Chromium for tests:
// it copies the fixture PNG to whatever --screenshot= points at.
func stubBrowser(t *testing.T, exit int) string {
	t.Helper()
	fixture := filepath.Join(t.TempDir(), "fixture.png")
	if err := os.WriteFile(fixture, onePixelPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AF_TEST_FIXTURE_PNG", fixture)
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-chrome.sh")
	script := "#!/bin/sh\nout=\"\"\nfor a in \"$@\"; do case \"$a\" in --screenshot=*) out=\"${a#--screenshot=}\";; esac; done\n" +
		"if [ -n \"$out\" ]; then cp \"$AF_TEST_FIXTURE_PNG\" \"$out\"; fi\nexit " + itoa(exit) + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

func screenshotTestService(t *testing.T, bin string) (*Service, *repo.Store) {
	t.Helper()
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := NewService(st, nil, Config{
		ScreenshotBaseURL: "http://127.0.0.1:9",
		ScreenshotBin:     bin,
		ScreenshotWidth:   100,
		ScreenshotHeight:  60,
		ScreenshotTimeout: 5 * time.Second,
		SessionTTL:        time.Minute,
	})
	return svc, st
}

func seedReadyPreview(t *testing.T, st *repo.Store) domain.RunPreview {
	t.Helper()
	run := domain.Run{ID: "run-shot-" + itoa(int(time.Now().UnixNano()%100000)), Status: "succeeded"}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	p := domain.RunPreview{
		ID:         repo.NewPreviewID(run.ID),
		RunID:      run.ID,
		Kind:       domain.PreviewKindStatic,
		Status:     domain.PreviewReady,
		StorageKey: "bundle-key",
		EntryFile:  "index.html",
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	if err := st.PutPreview(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCaptureScreenshotStoresBlobAndKey(t *testing.T) {
	svc, st := screenshotTestService(t, stubBrowser(t, 0))
	p := seedReadyPreview(t, st)

	svc.captureScreenshot(p)

	stored, ok := st.PreviewByRun(p.RunID)
	if !ok {
		t.Fatal("preview row missing")
	}
	if stored.ScreenshotKey == "" {
		t.Fatal("screenshot key not recorded")
	}
	if stored.ScreenshotAt.IsZero() {
		t.Fatal("screenshot timestamp not recorded")
	}
	file, obj, err := svc.Store().Open(context.Background(), stored.ScreenshotKey)
	if err != nil {
		t.Fatalf("screenshot blob missing: %v", err)
	}
	defer file.Close()
	if obj.Size != int64(len(onePixelPNG)) {
		t.Fatalf("blob size = %d, want %d", obj.Size, len(onePixelPNG))
	}
}

func TestCaptureScreenshotDisabledWithoutOrigin(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := NewService(st, nil, Config{ScreenshotBin: stubBrowser(t, 0)})
	p := seedReadyPreview(t, st)

	svc.captureScreenshot(p)

	stored, _ := st.PreviewByRun(p.RunID)
	if stored.ScreenshotKey != "" {
		t.Fatal("capture ran without a configured origin")
	}
}

func TestCaptureScreenshotFailureLeavesLifecycleUntouched(t *testing.T) {
	svc, st := screenshotTestService(t, stubBrowser(t, 3))
	p := seedReadyPreview(t, st)

	svc.captureScreenshot(p)

	stored, _ := st.PreviewByRun(p.RunID)
	if stored.ScreenshotKey != "" {
		t.Fatal("failed capture must not record a key")
	}
	if stored.Status != domain.PreviewReady || stored.StorageKey == "" {
		t.Fatalf("capture failure must not change preview state: status=%s key=%q", stored.Status, stored.StorageKey)
	}
}

func TestCaptureScreenshotRejectsNonPNG(t *testing.T) {
	dir := t.TempDir()
	fixture := filepath.Join(dir, "notpng.txt")
	if err := os.WriteFile(fixture, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AF_TEST_FIXTURE_PNG", fixture)
	bin := filepath.Join(dir, "fake-chrome.sh")
	script := "#!/bin/sh\nout=\"\"\nfor a in \"$@\"; do case \"$a\" in --screenshot=*) out=\"${a#--screenshot=}\";; esac; done\n" +
		"if [ -n \"$out\" ]; then cp \"$AF_TEST_FIXTURE_PNG\" \"$out\"; fi\nexit 0\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	svc, st := screenshotTestService(t, bin)
	p := seedReadyPreview(t, st)

	svc.captureScreenshot(p)

	stored, _ := st.PreviewByRun(p.RunID)
	if stored.ScreenshotKey != "" {
		t.Fatal("non-PNG output must not be stored")
	}
}

func TestExpireKeepsScreenshotForFallbackDisplay(t *testing.T) {
	svc, st := screenshotTestService(t, stubBrowser(t, 0))
	p := seedReadyPreview(t, st)
	svc.captureScreenshot(p)
	withShot, _ := st.PreviewByRun(p.RunID)
	if withShot.ScreenshotKey == "" {
		t.Fatal("precondition: screenshot missing")
	}

	stored, _ := st.PreviewByRun(p.RunID)
	stored.ExpiresAt = time.Now().UTC().Add(-time.Minute)
	_ = st.PutPreview(stored)
	svc.expire(stored)

	expired, _ := st.PreviewByRun(p.RunID)
	if expired.Status != domain.PreviewExpired {
		t.Fatalf("status = %s, want expired", expired.Status)
	}
	if expired.StorageKey != "" {
		t.Fatal("bundle key must be cleared on expiry")
	}
	if expired.ScreenshotKey == "" {
		t.Fatal("screenshot must survive bundle expiry")
	}
}

func TestDeletePreviewRemovesScreenshotBlob(t *testing.T) {
	svc, st := screenshotTestService(t, stubBrowser(t, 0))
	p := seedReadyPreview(t, st)
	svc.captureScreenshot(p)
	withShot, _ := st.PreviewByRun(p.RunID)
	key := withShot.ScreenshotKey

	if err := svc.DeletePreview(withShot); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Store().Open(context.Background(), key); err == nil {
		t.Fatal("screenshot blob should be deleted with the preview")
	}
}

func TestScreenshotsEnabledRequiresOrigin(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := NewService(st, nil, Config{})
	if svc.screenshotsEnabled() {
		t.Fatal("capture must stay off without an origin")
	}
	svc = NewService(st, nil, Config{ScreenshotBaseURL: "http://127.0.0.1:9", ScreenshotDisabled: true})
	if svc.screenshotsEnabled() {
		t.Fatal("capture must stay off when disabled")
	}
	svc = NewService(st, nil, Config{ScreenshotBaseURL: "http://127.0.0.1:9"})
	if !svc.screenshotsEnabled() {
		t.Fatal("capture should run with an origin configured")
	}
	if got := svc.captureOrigin(); !strings.HasPrefix(got, "http://") {
		t.Fatalf("origin = %q", got)
	}
}

func TestLoadConfigScreenshotEnv(t *testing.T) {
	t.Setenv("AGENTFLOW_PREVIEW_SCREENSHOT", "off")
	t.Setenv("AGENTFLOW_PREVIEW_SCREENSHOT_BASE_URL", "http://capture.example/")
	t.Setenv("AGENTFLOW_PREVIEW_SCREENSHOT_WIDTH", "0")
	t.Setenv("AGENTFLOW_PREVIEW_SCREENSHOT_TIMEOUT", "7")
	cfg := LoadConfig()
	if !cfg.ScreenshotDisabled {
		t.Fatal("off must disable capture")
	}
	if cfg.ScreenshotBaseURL != "http://capture.example" {
		t.Fatalf("base URL = %q, want trailing slash trimmed", cfg.ScreenshotBaseURL)
	}
	if cfg.ScreenshotWidth != DefaultScreenshotWidth {
		t.Fatalf("width = %d, want default", cfg.ScreenshotWidth)
	}
	if cfg.ScreenshotTimeout != 7*time.Second {
		t.Fatalf("timeout = %s, want 7s", cfg.ScreenshotTimeout)
	}

	t.Setenv("AGENTFLOW_PREVIEW_SCREENSHOT", "")
	cfg = LoadConfig()
	if cfg.ScreenshotDisabled {
		t.Fatal("capture must default to enabled when a base URL is set")
	}
	if got := NewService(nil, nil, cfg).captureOrigin(); !strings.HasPrefix(got, "http://capture.example") {
		t.Fatalf("origin = %q", got)
	}
}
