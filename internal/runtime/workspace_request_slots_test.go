package runtime

import (
	"strconv"
	"testing"
)

func TestWorkspaceRequestSlotsAllocateEightPerWorkspace(t *testing.T) {
	var slots WorkspaceRequestSlots
	var releases []func()
	for workspace := range 10 {
		key := strconv.Itoa(workspace)
		for slot := range 8 {
			release := slots.TryAcquire(key)
			if release == nil {
				t.Fatalf("workspace %s could not acquire slot %d", key, slot+1)
			}
			releases = append(releases, release)
		}
		if release := slots.TryAcquire(key); release != nil {
			release()
			t.Fatalf("workspace %s acquired a ninth slot", key)
		}
	}
	for _, release := range releases {
		release()
	}
	if len(slots.active) != 0 {
		t.Fatal("idle workspaces kept entries in the slot counter")
	}
}
