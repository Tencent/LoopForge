package runner

import (
	"bytes"
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestStreamPipeHandlesLineLargerThan1MiB(t *testing.T) {
	batcher := newEventBatcher(domain.RunnerTask{ID: "task-big-line"}, nil)
	bigLine := strings.Repeat("a", (1<<20)+128) + "\ntail-line\n"
	done := make(chan struct{}, 1)
	streamPipe(bytes.NewBufferString(bigLine), "stdout", batcher, done)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("streamPipe hung on >1MiB line")
	}
	joined := batcher.result()
	if !strings.Contains(joined, "tail-line") {
		t.Fatalf("expected tail-line after >1MiB line, got %q", joined)
	}
}

func TestExecuteHostCommandDoesNotHangOnDetachedGrandchildHoldingPipe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix shell test")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	d, _, _ := managedTestDaemon(t, "", nil, nil, nil)
	task := domain.RunnerTask{ID: "task-detached-child"}

	start := time.Now()
	res := d.executeProcess(context.Background(), task, []string{"/bin/sh", "-c", "(sleep 30 &) ; echo done-main"})
	elapsed := time.Since(start)
	if res.status != domain.RunnerTaskSuccess {
		t.Fatalf("status=%q err=%q, want success", res.status, res.errMsg)
	}
	if !strings.Contains(res.result, "done-main") {
		t.Fatalf("expected done-main in output, got %q", res.result)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("executeHostCommand hung waiting on detached grandchild: %v", elapsed)
	}
}
