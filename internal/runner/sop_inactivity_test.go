package runner

import (
	"testing"
	"testing/synctest"
	"time"

	"agentflow/internal/domain"
)

func TestRunnerPartialOutputCountsAsActivity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, stream := range []string{"stdout", "stderr"} {
			b := newEventBatcher(domain.RunnerTask{}, nil)
			w := newLineStreamWriter(stream, b)
			time.Sleep(time.Minute)
			_, _ = w.Write([]byte("partial"))
			if b.idleFor() != 0 || len(b.buf) != 0 {
				t.Fatal("partial output must count as activity without publishing an incomplete line")
			}
			w.Flush()
			if len(b.buf) != 1 || b.buf[0].Data != "partial" {
				t.Fatalf("lost %s after flush", stream)
			}
		}
	})
}
