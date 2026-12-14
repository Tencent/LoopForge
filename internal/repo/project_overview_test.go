package repo

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestProjectActivityWindow(t *testing.T) {
	s := recoveryQueryStore(t)
	prefix := fmt.Sprintf("overview-%d-", time.Now().UnixNano())
	now := time.Now().UTC().Truncate(time.Second)
	for i := 0; i < 10; i++ {
		updated := now
		if i == 0 {
			updated = updated.Add(time.Minute)
		}
		project := prefix
		if i == 9 {
			project += "unrelated"
		}
		if err := s.DB.Create(&issueRow{ID: fmt.Sprintf("%s%d", prefix, i), Number: i + 1, ProjectID: project, Title: "example", Status: []string{"done", "todo"}[i%2], Updated: &updated, Payload: []byte(`{"title":"not a projection"}`)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	a, err := s.ProjectActivity(context.Background(), prefix)
	if err != nil || a.Counts["done"] != 5 || a.Counts["todo"] != 4 || len(a.Recent) != 6 || a.Recent[0].Number != 1 || a.Recent[1].Number != 9 || a.Recent[5].Number != 5 || a.Recent[1].Title != "example" || a.Recent[1].UpdatedAt == nil {
		t.Fatalf("%+v %v", a, err)
	}
	for _, tc := range []struct {
		id, query    string
		offset, want int
	}{
		{prefix + "9", "", 0, 0}, {prefix + "8", "", 0, 1}, {"", "#1", 0, 1}, {"", "%", 0, 0}, {"", "EXAMPLE", 6, 3},
	} {
		items, err := s.ProjectIssueOptions(context.Background(), prefix, tc.id, tc.query, tc.offset)
		if err != nil || len(items) != tc.want {
			t.Fatalf("%+v: %+v %v", tc, items, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.ProjectActivity(ctx, prefix); err == nil {
		t.Fatal("ignored cancellation")
	}
}
