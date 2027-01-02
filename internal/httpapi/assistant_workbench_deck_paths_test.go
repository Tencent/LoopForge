package httpapi

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestFilterRecentRegularFiles(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	write := func(name string, mod time.Time) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
		return path
	}
	old := write("old.pptx", base.Add(-time.Minute))
	grace := write("grace.pptx", base.Add(-20*time.Second))
	inside := write("inside.pptx", base.Add(time.Minute))
	future := write("future.pptx", base.Add(time.Hour))
	subdir := filepath.Join(dir, "dir.pptx")
	if err := os.Mkdir(subdir, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.pptx")
	if err := os.Symlink(inside, link); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.pptx")
	all := []string{old, grace, inside, future, subdir, link, missing}

	got := filterRecentRegularFiles(all, base, base.Add(2*time.Minute))
	if want := []string{grace, inside}; !slices.Equal(got, want) {
		t.Fatalf("windowed=%v want %v", got, want)
	}
	got = filterRecentRegularFiles(all, time.Time{}, time.Time{})
	if want := []string{old, grace, inside, future}; !slices.Equal(got, want) {
		t.Fatalf("unbounded=%v want %v", got, want)
	}
}

func TestRecentDeckPathsInConversation(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, root)
	}
	mk := func(rel string) string {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// Even matching names in the host temp directory are unrelated.
	mk("top.PPTX")
	mk("my-ppt-job/deck.pptx")
	mk("Slides/a/b.pptx")
	mk("loopforge-build/c.pptx")

	ws := mk("session/ws/nested/deck.PPTX")
	private := mk("session/home/tmp/file.pptx")
	old := mk("session/ws/old.pptx")
	now := time.Now()
	if err := os.Chtimes(old, now.Add(-time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		got := recentDeckPathsIn(filepath.Join(root, "session"), now, time.Time{})
		if !slices.Equal(got, []string{ws, private}) {
			t.Fatalf("expected only fresh session decks, got %v", got)
		}
	}
	check()
	// The modification window also applies when host temp is unavailable.
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, filepath.Join(root, "does-not-exist"))
	}
	check()
}
