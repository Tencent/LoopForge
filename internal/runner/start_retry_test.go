package runner

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestStartTaskRetriesOnlyTransientFailures(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		wantAttempts int32
		wantErr      error
	}{
		{"transient", http.StatusServiceUnavailable, 2, nil},
		{"lease lost", http.StatusConflict, 1, ErrTaskLeaseLost},
		{"unauthorized", http.StatusUnauthorized, 1, ErrUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Path != "/runners/tasks/one/start" {
					t.Errorf("unexpected start %s %s", r.Method, r.URL.Path)
				}
				if attempts.Add(1) == 1 {
					w.WriteHeader(tc.status)
					if tc.status == http.StatusConflict {
						_, _ = w.Write([]byte(`{"error":"task lease lost"}`))
					}
					return
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()
			if err := NewClient(server.URL).StartTask(t.Context(), "one"); !errors.Is(err, tc.wantErr) || attempts.Load() != tc.wantAttempts {
				t.Fatalf("start: attempts=%d err=%v", attempts.Load(), err)
			}
		})
	}
}
