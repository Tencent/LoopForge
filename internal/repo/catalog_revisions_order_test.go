package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

// Revisions written within the same instant tie on created_at; the counters in
// the ID are not zero-padded, so ordering by the ID string puts revision 9
// above revision 10. The newest snapshot must still come first.
func TestRevisionsOrderNewestFirstWhenCountersPassTen(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	instant := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	items := []domain.DefinitionRevision{
		{ID: "workflow-cvb-1-9-1000", Kind: "workflow", EntityID: "cvb-tie", Version: 1, Revision: 9, Name: "Tie", CreatedAt: instant},
		{ID: "workflow-cvb-1-10-1001", Kind: "workflow", EntityID: "cvb-tie", Version: 1, Revision: 10, Name: "Tie", CreatedAt: instant},
		{ID: "workflow-cvb-1-11-1002", Kind: "workflow", EntityID: "cvb-tie", Version: 1, Revision: 11, Name: "Tie", CreatedAt: instant},
		{ID: "workflow-cvb-2-0-1003", Kind: "workflow", EntityID: "cvb-tie", Version: 2, Revision: 0, Name: "Tie", CreatedAt: instant},
	}
	for _, item := range items {
		if err := store.DB.Table("definition_revisions").Create(map[string]any{
			"id": item.ID, "kind": item.Kind, "entity_id": item.EntityID, "version": item.Version,
			"revision": item.Revision, "name": item.Name, "payload": mustJSON(item), "created_at": timePtr(item.CreatedAt),
		}).Error; err != nil {
			t.Fatalf("store %s: %v", item.ID, err)
		}
	}
	got := store.Revisions("workflow", "cvb-tie")
	want := []int{0, 11, 10, 9}
	if len(got) != len(want) {
		t.Fatalf("revisions = %d, want %d", len(got), len(want))
	}
	for i, revision := range want {
		if got[i].Revision != revision {
			t.Fatalf("order = %v, want revisions %v", revisionNumbers(got), want)
		}
	}
}

func revisionNumbers(items []domain.DefinitionRevision) []int {
	out := make([]int, 0, len(items))
	for _, item := range items {
		out = append(out, item.Revision)
	}
	return out
}
