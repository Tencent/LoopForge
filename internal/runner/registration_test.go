package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type registrationTransport func(*http.Request) (*http.Response, error)

func (f registrationTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func registrationDaemon(t *testing.T, transport registrationTransport) *Daemon {
	t.Helper()
	t.Setenv("AGENTFLOW_RUNNER_SERVICE", "")
	root := t.TempDir()
	t.Setenv("PATH", root)
	d, err := New(Config{ServerURL: "https://registration.invalid", BootstrapToken: "fixture", StatePath: filepath.Join(root, "state.json"), DefaultWorkspaceRoot: root, DisableAutoUpdate: true})
	if err != nil {
		t.Fatal(err)
	}
	d.client.http.Transport = transport
	return d
}

func registrationResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

func TestRegistrationRecoversFromNetworkPermissionAndTransientHTTP(t *testing.T) {
	attempts := 0
	d := registrationDaemon(t, func(req *http.Request) (*http.Response, error) {
		attempts++
		switch attempts {
		case 1:
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.EHOSTUNREACH}
		case 2:
			return registrationResponse(503, "offline"), nil
		case 3:
			return registrationResponse(429, "slow down"), nil
		case 4:
			return registrationResponse(408, "timeout"), nil
		default:
			return registrationResponse(200, `{"runnerId":"runner","sessionToken":"ready","expiresAt":"2035-01-01T00:00:00Z"}`), nil
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := d.registerWithBackoff(ctx, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := d.registerUntilReady(ctx); err != nil {
		t.Fatal(err)
	}
	if attempts != 5 || d.clientSession() != "ready" {
		t.Fatalf("attempts = %d, session saved = %v", attempts, d.clientSession() != "")
	}
}

func TestRegistrationRejectsPermanentFailuresOnce(t *testing.T) {
	for _, status := range []int{400, 401, 403, 404} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			attempts := 0
			d := registrationDaemon(t, func(req *http.Request) (*http.Response, error) {
				attempts++
				return registrationResponse(status, "untrusted response body"), nil
			})
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			err := d.registerUntilReady(ctx)
			var httpErr *runnerHTTPError
			if attempts != 1 || !errors.As(err, &httpErr) || httpErr.status != status || !strings.Contains(err.Error(), fmt.Sprintf("HTTP %d", status)) || strings.Contains(err.Error(), "untrusted") {
				t.Fatalf("attempts = %d, error = %v", attempts, err)
			}
			if status == 401 && !strings.Contains(err.Error(), "binding code") {
				t.Fatalf("missing rebind guidance: %v", err)
			}
		})
	}
}

func TestRegistrationServiceWaitsForRebindOrCancellation(t *testing.T) {
	for _, status := range []int{401, 403, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			attempted := make(chan struct{}, 1)
			attempts := 0
			d := registrationDaemon(t, func(req *http.Request) (*http.Response, error) {
				attempts++
				select {
				case attempted <- struct{}{}:
				default:
				}
				return registrationResponse(status, "rejected"), nil
			})
			t.Setenv("AGENTFLOW_RUNNER_SERVICE", "1")
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- d.registerWithBackoff(ctx, time.Millisecond) }()
			select {
			case <-attempted:
			case <-ctx.Done():
				t.Fatal("no registration attempt")
			}
			if status != 503 {
				select {
				case <-attempted:
					t.Fatal("replayed rejected credential")
				case err := <-done:
					t.Fatalf("service would restart: %v", err)
				case <-time.After(50 * time.Millisecond):
				}
			}
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatalf("shutdown error = %v", err)
			}
			if status != 503 && attempts != 1 {
				t.Fatalf("attempts = %d", attempts)
			}
		})
	}
}
