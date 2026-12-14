package runtime

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBrowserPictureModes(t *testing.T) {
	if browserPicturePreset("other") {
		t.Fatal("unknown profile accepted")
	}
	for _, c := range []struct {
		name           string
		moving         bool
		width, quality int
	}{
		{"", false, 1800, 80}, {"", true, 900, 60},
		{"auto", false, 1800, 86}, {"auto", true, 1200, 70},
		{"sharp", false, 1800, 92}, {"sharp", true, 1440, 80},
		{"fluid", false, 1280, 74}, {"fluid", true, 640, 60},
	} {
		v := &browserView{frameWidth: 1800, motion: c.moving, picture: c.name}
		params := v.screencastParams()
		if !browserPicturePreset(c.name) || params["maxWidth"] != c.width || params["quality"] != c.quality {
			t.Errorf("%+v got %v", c, params)
		}
	}
}

func castPicture(t *testing.T, view *browserView, image string, scroll int) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"data": image, "sessionId": 1, "metadata": map[string]any{"deviceWidth": 600, "deviceHeight": 720, "scrollOffsetY": scroll}})
	if err != nil {
		t.Fatal(err)
	}
	view.onEvent(cdpMessage{Method: "Page.screencastFrame", SessionID: "page-1", Params: data})
}

func TestBrowserPictureRefineOnceAndIgnoreRepaint(t *testing.T) {
	fake := newFakeCDPTransport()
	fake.results = map[string]string{"Page.captureScreenshot": `{"data":"PNG"}`}
	v := newSettledFrameView(t, fake)
	if err := v.setPicture(context.Background(), 1200, "sharp"); err != nil {
		t.Fatal(err)
	}
	castPicture(t, v, "jpeg", 0)
	castPicture(t, v, "jpeg2", 0)
	v.waitFrame(context.Background(), 7, 2000)
	if s := v.state(0); s.Frame != "PNG" || s.Seq != 8 {
		t.Fatalf("expected still, got %+v", s)
	}
	castPicture(t, v, "jpeg2", 0)
	v.mu.Lock()
	if v.refine != nil || v.seq != 8 || v.frame != "PNG" {
		t.Error("duplicate repaint replaced still or queued new capture")
	}
	v.mu.Unlock()
	if cdpCalls(fake, "Page.captureScreenshot") != 1 {
		t.Fatal("expected exactly one capture")
	}
	castPicture(t, v, "jpeg2", 20)
	if s := v.state(0); s.ScrollY != 20 || s.Seq != 9 {
		t.Fatal("scroll update was lost")
	}
	if err := v.setPicture(context.Background(), 1200, "fluid"); err != nil {
		t.Fatal(err)
	}
	castPicture(t, v, "jpeg3", 20)
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.refine != nil {
		t.Error("queued lossless capture in fast mode")
	}
}

func TestBrowserPictureDoesNotReplaceNewTabOrExceedBudget(t *testing.T) {
	fake := newFakeCDPTransport()
	fake.results = map[string]string{"Page.captureScreenshot": `{"data":"` + strings.Repeat("a", (2<<20)+1) + `"}`}
	v := newSettledFrameView(t, fake)
	if err := v.setPicture(context.Background(), 1200, "sharp"); err != nil {
		t.Fatal(err)
	}
	castPicture(t, v, "jpeg", 0)
	v.mu.Lock()
	v.session = "page-2"
	v.mu.Unlock()
	time.Sleep(250 * time.Millisecond)
	if cdpCalls(fake, "Page.captureScreenshot") != 0 {
		t.Error("captured stale tab")
	}
	if v.captureStill(context.Background(), "page-2", "auto", 2000, 2000) != "" || cdpCalls(fake, "Page.captureScreenshot") != 0 {
		t.Error("captured oversized surface")
	}
	if v.captureStill(context.Background(), "page-2", "auto", 600, 400) != "" {
		t.Error("published oversized image")
	}
}

func TestBrowserPictureCoalescesIdleWhileCaptureRuns(t *testing.T) {
	fake := newFakeCDPTransport()
	fake.results = map[string]string{"Page.captureScreenshot": `{"data":"LATEST"}`}
	v := newSettledFrameView(t, fake)
	v.mu.Lock()
	v.picture = "sharp"
	v.refining = true
	v.mu.Unlock()
	castPicture(t, v, "one", 5)
	castPicture(t, v, "two", 10)
	v.ensureSettledFrame(context.Background(), "page-1", time.Millisecond)
	v.mu.Lock()
	if !v.refinePending || v.refine != nil || cdpCalls(fake, "Page.captureScreenshot") != 0 {
		t.Error("overlapping screenshots")
	}
	v.finishRefineLocked()
	v.mu.Unlock()
	v.waitFrame(context.Background(), 7, 2000)
	if s := v.state(0); s.Frame != "LATEST" || s.ScrollY != 10 || cdpCalls(fake, "Page.captureScreenshot") != 1 {
		t.Fatalf("lost final frame: %+v", s)
	}
}

func TestBrowserPictureRetriesCanceledStartAtSameSize(t *testing.T) {
	fake := newFakeCDPTransport()
	v := newSettledFrameView(t, fake)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if v.setPicture(ctx, 1200, "auto") == nil {
		t.Fatal("expected canceled request")
	}
	for i := 0; i < 2; i++ {
		if err := v.setPicture(context.Background(), 1200, "auto"); err != nil {
			t.Fatal(err)
		}
	}
	if cdpCalls(fake, "Page.startScreencast") != 1 {
		t.Fatal("failed start should retry exactly once")
	}
}
