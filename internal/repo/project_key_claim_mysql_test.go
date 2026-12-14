package repo

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestMySQLProjectKeyCommitConflict(t *testing.T) {
	store := projectCreationTestStore(t, "REPEATABLE-READ")
	prefix := fmt.Sprintf("claim-%d", time.Now().UnixNano())
	ids := []string{prefix + "-a", prefix + "-b"}
	t.Cleanup(func() {
		if err := store.DB.Where("id IN ?", ids).Delete(&projectRow{}).Error; err != nil {
			t.Error(err)
		}
	})
	// Exercise two open transactions. Neither should need the namespace lock
	// while reading its own project. The later commit must see the first.
	synchronizeProjectCreateReads(t, store, ids)
	results := make(chan error, 2)
	for i, key := range []string{"  " + prefix, domain.NormalizeProjectKey(prefix, "")} {
		go func() {
			results <- store.CreateProject(domain.Project{ID: ids[i], Key: key, Name: ids[i]})
		}()
	}
	created, rejected := 0, 0
	for range ids {
		err := <-results
		var conflict *ProjectKeyConflict
		switch {
		case err == nil:
			created++
		case errors.As(err, &conflict):
			rejected++
		default:
			t.Fatalf("unexpected claim result: %v", err)
		}
	}
	if created != 1 || rejected != 1 {
		t.Fatalf("created=%d conflicts=%d", created, rejected)
	}
	var saved []projectRow
	if err := store.DB.Where("id IN ?", ids).Find(&saved).Error; err != nil || len(saved) != 1 {
		t.Fatalf("expected only the winner to commit, rows=%d err=%v", len(saved), err)
	}
	other := ids[0]
	if saved[0].ID == other {
		other = ids[1]
	}
	if err := store.CreateProject(domain.Project{ID: other, Key: other, Name: "Original"}); err != nil {
		t.Fatal(err)
	}
	var conflict *ProjectKeyConflict
	if err := store.PutProject(domain.Project{ID: other, Key: prefix, Name: "Rejected"}); !errors.As(err, &conflict) {
		t.Fatalf("rename conflict=%v", err)
	}
	stored, ok := store.Project(other)
	if !ok || stored.Name != "Original" || stored.Key != domain.NormalizeProjectKey(other, "") {
		t.Fatalf("rejected rename did not roll back: name=%q key=%q", stored.Name, stored.Key)
	}
}
