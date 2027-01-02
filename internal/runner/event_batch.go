package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"agentflow/internal/domain"
)

// The existing events endpoint accepts at most 500 records and 2 MiB of JSON.
// A rejected batch must never poison all subsequent output. Count the escaped
// wire form when the conservative bound on the original string won't fit.
const (
	runnerEventCount = 500
	runnerEventBody  = 2 << 20
)

func nextEventBatch(events []domain.RunnerTaskEvent) int {
	remaining := runnerEventBody - len("{\"events\":[]}")
	for i := 0; i < min(len(events), runnerEventCount); i++ {
		e := events[i]
		// seq, keys, timestamp, punctuation and quotes fit in 128 bytes.
		// Each input byte costs at most six bytes in encoding/json.
		n := 128 + 6*(len(e.Type)+len(e.Data))
		if n > remaining || n > 32<<10 {
			encoded, err := json.Marshal(e)
			if err == nil {
				n = len(encoded)
			} else {
				n = runnerEventBody + 1
			}
		}
		if i > 0 {
			n++
		} // comma
		if n > remaining {
			if i == 0 {
				// A single record cannot be split across sequence numbers. Preserve
				// continuity and report the omission without leaking a partial JSON line.
				events[0] = domain.RunnerTaskEvent{Seq: e.Seq, Type: "system", Data: fmt.Sprintf("Runner event %d omitted: cannot encode within the 2 MiB request limit (%d data bytes)", e.Seq, len(e.Data))}
				return 1
			}
			return i
		}
		remaining -= n
	}
	return min(len(events), runnerEventCount)
}

func (b *eventBatcher) takeEvents() []domain.RunnerTaskEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	pending := b.buf
	b.buf = nil
	b.size = 0
	return pending
}

// Keep the lease and cancellation select loop responsive during a slow POST.
// There is at most one sender. Task completion joins it before the final flush.
func (b *eventBatcher) flushAsync(ctx context.Context) {
	if !b.sender.TryLock() {
		return
	}
	pending := b.takeEvents()
	if len(pending) == 0 {
		b.sender.Unlock()
		return
	}
	go func() {
		defer b.sender.Unlock()
		b.send(ctx, pending)
	}()
}

func (b *eventBatcher) flush(ctx context.Context) error {
	b.sender.Lock()
	defer b.sender.Unlock()
	return b.send(ctx, b.takeEvents())
}

// No next tick will pick up an unacknowledged suffix after process exit.
// Preserve the original final attempt even on shutdown. Give only transient
// failures two extra attempts sharing one short, cancelable budget. Never
// replay the command or change its result because an event upload failed.
func (b *eventBatcher) flushFinal(ctx context.Context) {
	err := b.flush(context.Background())
	if err == nil {
		return
	}
	retryCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if retryFailedTransfer(retryCtx, err, func() error { return b.flush(retryCtx) }) != nil {
		b.mu.Lock()
		count := len(b.buf)
		b.mu.Unlock()
		// The response body may contain user output. Log only task ID and count.
		log.Printf("runner task %q ended with %d unacknowledged events", b.taskID, count)
	}
}

func (b *eventBatcher) send(ctx context.Context, pending []domain.RunnerTaskEvent) error {
	for len(pending) > 0 {
		n := nextEventBatch(pending)
		if err := b.client.SendEvents(ctx, b.taskID, pending[:n]); err != nil {
			// New output can arrive during the request. Retry in sequence, including
			// the uncertain batch but never a previously acknowledged prefix.
			b.mu.Lock()
			for _, e := range pending {
				b.size += len(e.Data)
			}
			b.buf = append(pending, b.buf...)
			b.mu.Unlock()
			return err
		}
		clear(pending[:n])
		pending = pending[n:]
	}
	return nil
}

// Only the last resultTailBytes of newline-joined raw stdout can be returned.
// Keep that suffix in a lazily allocated ring, independent of the upload queue.
type runnerOutputTail struct {
	buf     []byte
	pos     int
	started bool
}

func (t *runnerOutputTail) add(line string) {
	if t.buf == nil {
		t.buf = make([]byte, 0, resultTailBytes)
	}
	if t.started {
		t.write("\n")
	}
	t.started = true
	t.write(line)
}

func (t *runnerOutputTail) write(s string) {
	if len(s) >= resultTailBytes {
		t.buf = append(t.buf[:0], s[len(s)-resultTailBytes:]...)
		t.pos = 0
		return
	}
	if len(t.buf) < resultTailBytes {
		n := min(len(s), resultTailBytes-len(t.buf))
		t.buf = append(t.buf, s[:n]...)
		s = s[n:]
	}
	if len(s) > 0 {
		written := copy(t.buf[t.pos:], s)
		copy(t.buf, s[written:])
		t.pos = (t.pos + len(s)) % resultTailBytes
	}
}

func (b *eventBatcher) result() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var joined strings.Builder
	joined.Grow(len(b.tail.buf))
	joined.Write(b.tail.buf[b.tail.pos:])
	joined.Write(b.tail.buf[:b.tail.pos])
	return tailString(joined.String(), resultTailBytes)
}
