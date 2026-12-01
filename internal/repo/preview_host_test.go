package repo

import (
	"errors"
	"testing"
)

// The version never goes back, so a runner comparing versions cannot keep a
// secret from before a clear.
func TestComposePreviewHostVersionOnlyGrows(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, ok := s.ComposePreviewHost(); ok {
		t.Fatal("unset host reported")
	}
	first, err := s.SetComposePreviewHost("r1", "http://{id}.example:8088", "secret-1", 7)
	if err != nil || first.Version != 1 || first.Secret != "secret-1" || first.UpdatedBy != 7 {
		t.Fatalf("first = %+v %v", first, err)
	}
	if err := s.ClearComposePreviewHost("r2", 7); !errors.Is(err, ErrPreviewHostChanged) {
		t.Fatalf("clear other runner = %v", err)
	}
	if _, err := s.RotateComposePreviewSecret("r2", "x", 7); !errors.Is(err, ErrPreviewHostChanged) {
		t.Fatalf("rotate other runner = %v", err)
	}
	if err := s.ClearComposePreviewHost("r1", 7); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.ComposePreviewHost(); ok {
		t.Fatal("cleared host reported")
	}
	if _, err := s.RotateComposePreviewSecret("", "x", 7); !errors.Is(err, ErrPreviewHostChanged) {
		t.Fatalf("rotate without host = %v", err)
	}
	again, err := s.SetComposePreviewHost("r1", "http://{id}.example:8088", "secret-2", 7)
	if err != nil || again.Version != 3 || again.Secret != "secret-2" {
		t.Fatalf("set after clear = %+v %v", again, err)
	}
}
