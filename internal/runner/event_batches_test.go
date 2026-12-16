package runner

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// Mirror the ingest endpoint's limits independently of the client constants.
func eventIngestServer(t *testing.T, accept func([]domain.RunnerTaskEvent) int) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Events []domain.RunnerTaskEvent }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
			t.Errorf("invalid or oversized events request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if n := len(body.Events); n == 0 || n > 500 {
			t.Errorf("batch contains %d events", n)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(accept(body.Events))
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL)
}

func TestEventBatcherRetryPreservesUnsentSuffix(t *testing.T) {
	b := &eventBatcher{taskID: "test"}
	var sizes []int
	var accepted int64
	b.client = eventIngestServer(t, func(events []domain.RunnerTaskEvent) int {
		sizes = append(sizes, len(events))
		if len(sizes) == 2 {
			b.add("stdout", "later")
			return http.StatusServiceUnavailable
		}
		for _, ev := range events {
			accepted++
			if ev.Seq != accepted {
				t.Errorf("got sequence %d, want %d", ev.Seq, accepted)
				break
			}
		}
		return http.StatusNoContent
	})
	for range 1003 {
		b.add("stdout", "x")
	}
	b.flush(t.Context())
	if len(b.buf) != 504 || b.size != 508 || b.buf[0].Seq != 501 || b.buf[503].Data != "later" {
		t.Fatalf("unexpected retry queue: %d events, %d bytes", len(b.buf), b.size)
	}
	b.flush(t.Context())
	if !slices.Equal(sizes, []int{500, 500, 500, 4}) || accepted != 1004 || len(b.buf) != 0 || b.size != 0 {
		t.Fatalf("batches %v, accepted %d, pending %d (%d bytes)", sizes, accepted, len(b.buf), b.size)
	}
}

func TestEventBatcherEncodedSizeAndOversizedEvent(t *testing.T) {
	var got []domain.RunnerTaskEvent
	client := eventIngestServer(t, func(events []domain.RunnerTaskEvent) int {
		got = append(got, events...)
		return http.StatusNoContent
	})
	b := &eventBatcher{client: client, taskID: "test"}
	escaped := strings.Repeat("<", 190000)
	b.add("stdout", escaped)
	b.add("stdout", escaped)
	b.add("observation", strings.Repeat("x", 2<<20))
	b.add("stdout", "after")
	b.flush(t.Context())
	if len(got) != 4 || got[0].Data != escaped || got[1].Data != escaped || got[3].Data != "after" {
		t.Fatalf("expected intact events around oversized entry, received %d events", len(got))
	}
	if got[2].Seq != 3 || got[2].Type != "system" || !strings.Contains(got[2].Data, "omitted") || got[3].Seq != 4 {
		t.Fatalf("expected an explicit omission at sequence 3 and continuation at 4")
	}
}
