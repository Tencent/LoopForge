package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestWorkbenchChatDeckDiscovery(t *testing.T) {
	slide := func(text string) []byte {
		return cvAPPTX(t, map[string]string{"slide1.xml": "<a:p><a:r><a:t>" + text + "</a:t></a:r></a:p>"})
	}
	type fixture struct{ temp, session string }
	// write places a deck under the fixture's temp or session root and sets
	// the mtime of the file and of each directory created for it. A non-nil
	// dirAge makes those directories look untouched for that long, as an
	// existing tool work directory would.
	write := func(t *testing.T, root, rel, text string, age time.Duration, dirAge *time.Duration) {
		t.Helper()
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, slide(text), 0o600); err != nil {
			t.Fatal(err)
		}
		mod := time.Now().Add(-age)
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
		if dirAge == nil {
			return
		}
		old := time.Now().Add(-*dirAge)
		for dir := filepath.Dir(path); dir != root; dir = filepath.Dir(dir) {
			if err := os.Chtimes(dir, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	hour := time.Hour
	staleTemp := func(t *testing.T, f fixture) {
		write(t, f.temp, "stale.pptx", "Stale", time.Hour, nil)
		// A fresh file inside an old deck-named directory is only reached by
		// walking that directory, which plain replies must not do.
		write(t, f.temp, "ppt-tool/out/nested.pptx", "Nested slide", 0, &hour)
	}
	for _, tc := range []struct {
		name, request, answer string
		setup                 func(*testing.T, fixture)
		want                  []string
		preview               string
	}{
		{"ordinary reply", "你好", "你好！", staleTemp, nil, ""},
		{"text brief", "请给我一份文字简报", "这是本周的摘要。", staleTemp, nil, ""},
		{"session workspace output", "继续", "已经完成。", func(t *testing.T, f fixture) {
			write(t, f.session, "ws/session.pptx", "Session slide", 0, nil)
		}, []string{"session.pptx"}, "Session slide"},
		{"session temp output", "继续", "已经完成。", func(t *testing.T, f fixture) {
			write(t, f.session, "home/tmp/session.pptx", "Session slide", 0, nil)
		}, []string{"session.pptx"}, "Session slide"},
		// Older tools write to the system temp dir and often only say "done".
		{"legacy temp output with plain reply", "继续", "已经完成。", func(t *testing.T, f fixture) {
			staleTemp(t, f)
			write(t, f.temp, "legacy.pptx", "Legacy slide", 0, nil)
		}, []string{"legacy.pptx"}, "Legacy slide"},
		{"legacy temp directory with plain reply", "继续", "已经完成。", func(t *testing.T, f fixture) {
			write(t, f.temp, "slides-job/out/legacy.pptx", "Legacy slide", 0, nil)
		}, []string{"legacy.pptx"}, "Legacy slide"},
		// A session deck from the grace window must not hide this turn's
		// deck in the system temp dir; the newest one leads the preview.
		{"session and temp decks merge", "请生成演示文稿", "已经完成。", func(t *testing.T, f fixture) {
			write(t, f.session, "ws/earlier-turn.pptx", "Earlier slide", 10*time.Second, nil)
			write(t, f.temp, "this-turn.pptx", "This turn slide", 0, nil)
		}, []string{"this-turn.pptx", "earlier-turn.pptx"}, "This turn slide"},
		{"newest two decks win", "继续", "已经完成。", func(t *testing.T, f fixture) {
			write(t, f.session, "ws/oldest.pptx", "Oldest slide", 20*time.Second, nil)
			write(t, f.session, "ws/session.pptx", "Session slide", 5*time.Second, nil)
			write(t, f.temp, "legacy.pptx", "Legacy slide", 0, nil)
		}, []string{"legacy.pptx", "session.pptx"}, "Legacy slide"},
		{"presentation request walks temp directories", "请生成演示文稿", "已经完成。", staleTemp, []string{"nested.pptx"}, "Nested slide"},
		{"presentation reply walks temp directories", "请继续", "Your PowerPoint file is ready.", staleTemp, []string{"nested.pptx"}, "Nested slide"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			h, user := workbenchFixture(t)
			const sessionID = "deck-discovery"
			tc.setup(t, fixture{temp: tmp, session: assistantConversationRoot(user.ID, sessionID)})
			h.generate = func(context.Context, string, domain.User) (string, error) { return tc.answer, nil }
			body, err := json.Marshal(assistantRequest{SessionID: sessionID, Messages: []assistantMessage{{Role: "user", Content: tc.request}}})
			if err != nil {
				t.Fatal(err)
			}
			c, rec := workbenchContext(user, http.MethodPost, "/api/assistant/chat", bytes.NewBuffer(body))
			h.chat(c)
			var reply assistantReply
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &reply) != nil {
				t.Fatalf("chat returned %d: %s", rec.Code, rec.Body)
			}
			var got []string
			for _, image := range reply.Images {
				got = append(got, image.Name)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("attachments=%v want %v (reply %q)", got, tc.want, reply.Message)
			}
			if tc.preview == "" {
				if reply.Message != tc.answer {
					t.Fatalf("ordinary reply changed: %q", reply.Message)
				}
			} else if !strings.Contains(reply.Message, tc.preview) {
				t.Fatalf("slide preview missing %q: %q", tc.preview, reply.Message)
			}
		})
	}
}

func TestTempDeckDiscoveryForAttachedPresentation(t *testing.T) {
	for _, a := range []domain.AssistantAttachment{{Name: "input.PPTX"}, {Name: "input", MimeType: pptxMIME}} {
		request := assistantMessage{Content: "更新最后一页", Attachments: []domain.AssistantAttachment{a}}
		if !shouldSearchTempDecks(request, "已经完成。") {
			t.Fatalf("missed a presentation edit with attachment %+v", a)
		}
	}
}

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

func TestTempDirDeckFiles(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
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
	top := mk("top.PPTX")
	mk("notes.txt")
	inPPT := mk("my-ppt-job/deck.pptx")
	inSlide := mk("Slides/a/b.pptx")
	inLF := mk("loopforge-x/c.pptx")
	mk("unrelated/d.pptx")

	got, err := tempDirDeckFiles(time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	want := []string{inSlide, inLF, inPPT, top}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("temp decks=%v want %v", got, want)
	}

	// With a window, only directories modified inside it are entered.
	since := time.Now()
	old := since.Add(-time.Hour)
	for _, dir := range []string{"my-ppt-job", "Slides/a", "Slides", "loopforge-x"} {
		if err := os.Chtimes(filepath.Join(root, dir), old, old); err != nil {
			t.Fatal(err)
		}
	}
	added := mk("loopforge-x/added.pptx")
	fresh := mk("ppt-new/e.pptx")
	got, err = tempDirDeckFiles(since)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	want = []string{inLF, added, fresh, top}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("windowed temp decks=%v want %v", got, want)
	}

	t.Setenv("TMPDIR", filepath.Join(root, "does-not-exist"))
	if _, err := tempDirDeckFiles(time.Time{}); err == nil {
		t.Fatal("expected error for missing temp dir")
	}
}
