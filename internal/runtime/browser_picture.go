package runtime

import (
	"context"
	"time"
)

// The panel sends its display width in physical pixels, independent of the
// CSS viewport. Older clients keep the original JPEG-only protocol.
func browserPicturePreset(mode string) bool {
	switch mode {
	case "", "auto", "sharp", "fluid":
		return true
	}
	return false
}

func (v *browserView) setPicture(ctx context.Context, width int, mode string) error {
	v.mu.Lock()
	if mode == "" {
		mode = v.picture
	}
	if width <= 0 {
		width = v.frameWidth
	}
	changed := v.frameWidth != width || v.picture != mode || v.castFailed
	v.frameWidth, v.picture = width, mode
	session := v.session
	if changed {
		v.lastJPEG = ""
		v.cancelRefineLocked()
	}
	v.mu.Unlock()
	if !changed || session == "" {
		return nil
	}
	return v.restartScreencast(ctx, session)
}

func (v *browserView) cancelRefineLocked() {
	if v.refine != nil {
		v.refine.Stop()
		v.refine = nil
	}
	v.refineID++
	v.refinePending = false
}

// At most one capture is running. If the page changed while it was
// encoding, debounce the latest frame once the old capture has returned.
func (v *browserView) finishRefineLocked() {
	v.refining = false
	if v.refinePending {
		v.refinePending = false
		v.refineLocked()
	}
}

// A changing page stays on bounded JPEG frames. Once it settles, capture
// the viewport once at the browser's own density to retain fine text. One
// timer per view, no periodic screenshots and no backlog during animation.
func (v *browserView) refineLocked() {
	if v.picture == "" || v.picture == "fluid" || v.motion || v.session == "" || v.width <= 0 || v.height <= 0 {
		return
	}
	v.cancelRefineLocked()
	if v.refining {
		v.refinePending = true
		return
	}
	id, session, seq := v.refineID, v.session, v.seq
	delay := 240 * time.Millisecond
	if v.picture == "sharp" {
		delay = 150 * time.Millisecond
	}
	// Bound encoder work even when the page emits intermittent idle frames.
	delay = max(delay, time.Until(v.lastRefine.Add(900*time.Millisecond)))
	v.refine = time.AfterFunc(delay, func() {
		v.mu.Lock()
		current := func() bool {
			return id == v.refineID && v.session == session && v.seq == seq && !v.motion && !v.client.closed()
		}
		if !current() || v.refining {
			v.mu.Unlock()
			return
		}
		v.refining = true
		v.refine = nil
		v.lastRefine = time.Now()
		w, h, mode := v.width, v.height, v.picture
		v.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
		defer cancel()
		data := v.captureStill(ctx, session, mode, w, h)
		v.mu.Lock()
		defer v.mu.Unlock()
		v.finishRefineLocked()
		if !current() || data == "" || data == v.frame {
			return
		}
		v.frame = data
		v.seq++
		v.notify()
	})
}

// Limit work for very large screens; the existing high-quality JPEG remains
// available if the lossless frame is too large, unsupported or superseded.
func (v *browserView) captureStill(ctx context.Context, session, mode string, w, h float64) string {
	if w*h > 2100000 || ctx.Err() != nil {
		return ""
	}
	var shot struct {
		Data string `json:"data"`
	}
	params := map[string]any{"format": "png", "captureBeyondViewport": false, "fromSurface": true}
	if err := v.client.call(ctx, session, "Page.captureScreenshot", params, &shot); err != nil {
		return ""
	}
	limit := 2 << 20
	if mode == "sharp" {
		limit = 5 << 20
	}
	if len(shot.Data) > limit {
		return ""
	}
	return shot.Data
}
