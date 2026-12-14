package repo

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"agentflow/internal/objectstore"
	"agentflow/internal/objectstore/s3test"
)

// Changing a bucket prefix must not let a backlog for the old destination
// indefinitely block every expired provisional object for the current one.
func TestObjectCollectorAcrossDestinations(t *testing.T) {
	bucket := s3test.Start(t)
	s := queryTestStore(t)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("AGENTFLOW_S3_PREFIX", "old")
	old, err := objectstore.Required()
	check(err)
	var entries []pendingObjectRow
	identity := objectstore.Identity("preview", "", "test")
	for range 101 {
		entries = append(entries, pendingObjectRow{Token: old.NewToken(), Identity: identity, Due: time.Now().UTC().Add(-time.Hour)})
	}
	check(s.DB.Create(&entries).Error)
	t.Setenv("AGENTFLOW_S3_PREFIX", "unit")
	current, err := objectstore.Required()
	check(err)
	token := current.NewToken()
	data := bytes.Repeat([]byte("archive"), 100)
	check(current.Upload(ctx, identity, token, data, objectstore.Digest(data)))
	check(queueObject(s.DB, identity, token))
	if _, err := CollectObjects(ctx, s.DB, false); err != nil || bucket.Count() != 1 {
		t.Fatal("dry run changed remote", err)
	}
	n, err := CollectObjects(ctx, s.DB, true)
	if n != 1 || !errors.Is(err, objectstore.ErrUnavailable) || bucket.Count() != 0 {
		t.Fatalf("blocked active destination n=%d err=%v bucket=%d", n, err, bucket.Count())
	}
	var count int64
	check(s.DB.Model(&pendingObjectRow{}).Count(&count).Error)
	if count != 101 {
		t.Fatal("removed records from inaccessible bucket", count)
	}
}
