package runtime

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"agentflow/internal/domain"
)

// Keep the connection open but delay a command's reply past the idle cutoff.
type delayedBrowserReply struct {
	*fakeCDPTransport
	resume chan struct{}
}

func (d *delayedBrowserReply) read() ([]byte, error) {
	select {
	case <-d.resume:
	case <-d.closed:
	}
	return d.fakeCDPTransport.read()
}

func TestBrowserIdleReaperWaitsForLastCommand(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := &delayedBrowserReply{newFakeCDPTransport(), make(chan struct{})}
		v := &browserView{runID: t.Name(), session: "tab", changed: make(chan struct{})}
		v.client = newCDPClient(tr, nil)
		defer v.client.close()
		browserViews.Lock()
		browserViews.items[v.runID] = v
		browserViews.Unlock()
		go v.reapWhenIdle()

		done := make(chan error, 1)
		go func() {
			_, err := HandleBrowser(context.Background(), v.runID, domain.BrowserRequest{Operation: "navigate", URL: "http://localhost/", Ensure: true})
			done <- err
		}()
		synctest.Wait()
		// A second caller leaving must not unpin the first one.
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := HandleBrowser(ctx, v.runID, domain.BrowserRequest{Operation: "reload"}); !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled request: %v", err)
		}
		// A Runner command without an HTTP deadline still has a finite budget.
		started := time.Now()
		if _, err := HandleBrowser(context.Background(), v.runID, domain.BrowserRequest{Operation: "reload"}); !errors.Is(err, context.DeadlineExceeded) || time.Since(started) != 15*time.Second {
			t.Fatalf("bounded reload: %v after %s", err, time.Since(started))
		}
		time.Sleep(browserViewIdle)
		if v.client.closed() {
			t.Fatal("closed a view with a pending navigation")
		}
		close(tr.resume)
		if err := <-done; err != nil {
			t.Fatalf("navigation: %v", err)
		}
		time.Sleep(browserViewIdle - time.Second)
		if v.client.closed() {
			t.Fatal("idle time must start at completion")
		}
		time.Sleep(12 * time.Second)
		synctest.Wait()
		if !v.client.closed() {
			t.Fatal("unused screencast still running")
		}
	})
}
