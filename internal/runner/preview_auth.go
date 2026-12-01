package runner

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"agentflow/internal/previewenv"
)

// previewAuth is the forward_auth target of the edge Caddy (GET
// /verify?env=<envId>). It checks gateway credentials locally with the secret
// shared with the control plane; see docs/proposals/compose-preview-environments.md §5.
type previewAuth struct {
	// secret is swapped in place when the platform rotates it; nil while a
	// --preview-host runner waits to be chosen as the preview host.
	secret atomic.Pointer[[]byte]
	// previous is the secret replaced by the last rotation; cookies signed
	// with it stay valid until its deadline (previewenv.RotationGrace).
	previous atomic.Pointer[graceSecret]
	nonces   *previewenv.Nonces
	now      func() time.Time

	mu     sync.Mutex
	access map[string]time.Time // envId -> last authorized request
}

func newPreviewAuth(secret []byte) *previewAuth {
	a := &previewAuth{nonces: previewenv.NewNonces(), now: time.Now, access: map[string]time.Time{}}
	a.setSecret(secret)
	return a
}

// setSecret installs a new secret, or none (empty), without restarting the
// listener. Tickets and cookies signed with the old secret stop working.
func (a *previewAuth) setSecret(secret []byte) { a.rotateSecret(secret, true) }

// rotateSecret installs secret; with grace the replaced secret keeps
// validating cookies for previewenv.RotationGrace, without it (immediate
// rotation) it stops at once.
func (a *previewAuth) rotateSecret(secret []byte, grace bool) {
	if len(secret) == 0 {
		a.secret.Store(nil)
		a.previous.Store(nil)
		return
	}
	copied := append([]byte(nil), secret...)
	old := a.secret.Swap(&copied)
	switch {
	case old == nil || string(*old) == string(copied):
	case grace:
		a.previous.Store(&graceSecret{secret: *old, until: a.now().Add(previewenv.RotationGrace)})
	default:
		a.previous.Store(nil)
	}
}

type graceSecret struct {
	secret []byte
	until  time.Time
}

// cookieValid accepts cookies signed with the current secret, or with the
// previous one while its grace lasts. Tickets only use the current secret.
func (a *previewAuth) cookieValid(secret []byte, cookie, envID string, now time.Time) bool {
	if previewenv.VerifyCookie(secret, cookie, envID, now) == nil {
		return true
	}
	prev := a.previous.Load()
	return prev != nil && now.Before(prev.until) && previewenv.VerifyCookie(prev.secret, cookie, envID, now) == nil
}

func (a *previewAuth) ready() bool { return a != nil && a.secret.Load() != nil }

func (a *previewAuth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/verify" || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	stored := a.secret.Load()
	if stored == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("preview host is not configured yet\n"))
		return
	}
	secret := *stored
	// Only the env id Caddy wrote into the route counts, never the client's Host.
	envID := r.URL.Query().Get("env")
	now := a.now()
	if cookie, err := r.Cookie(previewenv.CookieName); err == nil && envID != "" &&
		a.cookieValid(secret, cookie.Value, envID, now) {
		a.touch(envID, now)
		w.WriteHeader(http.StatusOK)
		return
	}
	rest, ticket := previewenv.StripTicket(r.Header.Get("X-Forwarded-Uri"))
	if ticket != "" && envID != "" && previewenv.VerifyTicket(secret, ticket, envID, now, a.nonces) == nil {
		value, err := previewenv.MintCookie(secret, envID, now)
		if err == nil {
			a.touch(envID, now)
			http.SetCookie(w, &http.Cookie{
				Name: previewenv.CookieName, Value: value, Path: "/",
				MaxAge: int(previewenv.CookieTTL / time.Second), HttpOnly: true, SameSite: http.SameSiteLaxMode,
			})
			w.Header().Set("Location", previewRedirectPath(rest))
			w.WriteHeader(http.StatusFound)
			return
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte("preview login required: open it from LoopForge\n"))
}

// previewRedirectPath keeps the 302 on the preview host: X-Forwarded-Uri can
// be forged, and "//evil.com" or "/\\evil.com" would leave it.
func previewRedirectPath(uri string) string {
	if !strings.HasPrefix(uri, "/") || strings.HasPrefix(uri, "//") || strings.HasPrefix(uri, "/\\") {
		return "/"
	}
	for _, r := range uri {
		if r < 0x20 || r == 0x7f {
			return "/"
		}
	}
	return uri
}

func (a *previewAuth) touch(envID string, now time.Time) {
	a.mu.Lock()
	a.access[envID] = now
	a.mu.Unlock()
}

// LastAccess returns the last authorized request per environment. Not
// reported yet; idle shutdown will read it.
func (a *previewAuth) LastAccess() map[string]time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make(map[string]time.Time, len(a.access))
	for id, at := range a.access {
		out[id] = at
	}
	return out
}

// PreviewLastAccess exposes the verify listener's last-access times; nil when
// the listener is not running.
func (d *Daemon) PreviewLastAccess() map[string]time.Time {
	if d.previewAuth == nil {
		return nil
	}
	return d.previewAuth.LastAccess()
}

// startPreviewAuth runs the verify listener until ctx ends when
// PreviewAuthAddr is set. A short secret or an address that cannot be bound
// is a configuration error: without the listener every preview answers 401,
// so the runner must not keep running as if it were healthy. A
// --preview-host runner without LOOPFORGE_PREVIEW_SECRET binds at once (so a
// taken port still fails at startup) and answers 503 until it fetches the
// secret from the platform.
func (d *Daemon) startPreviewAuth(ctx context.Context) error {
	addr := d.cfg.PreviewAuthAddr
	if addr == "" {
		return nil
	}
	waiting := d.cfg.PreviewHost && d.cfg.PreviewSecret == ""
	if !waiting && len(d.cfg.PreviewSecret) < previewenv.MinSecretLen {
		return fmt.Errorf("LOOPFORGE_PREVIEW_AUTH_ADDR is set but LOOPFORGE_PREVIEW_SECRET is shorter than %d bytes", previewenv.MinSecretLen)
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("preview verify listener LOOPFORGE_PREVIEW_AUTH_ADDR=%s: %w (another runner still running, or the address is not on this host?)", addr, err)
	}
	d.previewAuth = newPreviewAuth([]byte(d.cfg.PreviewSecret))
	server := &http.Server{Handler: d.previewAuth, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("preview verify listener: %v", err)
		}
	}()
	if waiting {
		log.Printf("preview verify listener on %s, waiting for a platform administrator to choose this runner as the preview host (执行机器 → 设为预览主机)", listener.Addr())
	} else {
		log.Printf("preview verify listener on %s", listener.Addr())
	}
	return nil
}
