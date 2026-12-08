package runtime

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestWorkspaceRequestSlotsAllocateEightPerWorkspace(t *testing.T) {
	var slots WorkspaceRequestSlots
	var releases []func()
	var queued []*WorkspaceRequestSlot
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	for workspace := range 10 {
		key := strconv.Itoa(workspace)
		for slot := range 8 {
			release, err := slots.Acquire(ctx, key)
			if err != nil {
				t.Fatalf("workspace %s could not acquire slot %d: %v", key, slot+1, err)
			}
			releases = append(releases, release)
		}
		ninth := slots.Enqueue(key)
		select {
		case <-ninth.ready:
			t.Fatalf("workspace %s acquired a ninth slot", key)
		default:
		}
		queued = append(queued, ninth)
	}
	for _, release := range releases {
		release()
	}
	for _, slot := range queued {
		release, err := slot.Wait(ctx)
		if err != nil {
			t.Fatal(err)
		}
		release()
	}
	if len(slots.queues) != 0 {
		t.Fatal("idle workspaces kept entries in the slot counter")
	}
}

func TestWorkspaceRequestSlotsHandOffInOrderAndSkipCanceledWaiters(t *testing.T) {
	var slots WorkspaceRequestSlots
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var held []func()
	for range 8 {
		release, err := slots.Acquire(ctx, "work")
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, release)
	}
	canceled := slots.Enqueue("work")
	first := slots.Enqueue("work")
	next := slots.Enqueue("work")
	canceledCtx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := canceled.Wait(canceledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request got %v", err)
	}
	held[0]()
	select {
	case <-first.ready:
	default:
		t.Fatal("first live waiter did not get the released slot")
	}
	select {
	case <-next.ready:
		t.Fatal("second waiter jumped the queue")
	default:
	}
	if _, err := first.Wait(canceledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("request canceled during handoff got %v", err)
	}
	release, err := next.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	release()
	for _, release := range held[1:] {
		release()
	}
	if len(slots.queues) != 0 {
		t.Fatal("canceled waiters leaked a workspace queue")
	}
}
