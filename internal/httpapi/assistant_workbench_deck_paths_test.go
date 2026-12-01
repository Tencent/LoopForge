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
	deck := cvAPPTX(t, map[string]string{"slide1.xml": "<a:p><a:r><a:t>Fixture slide</a:t></a:r></a:p>"})
	for _, tc := range []struct {
		name, request, answer, sessionDir, want string
	}{
		{"ordinary reply", "你好", "你好！", "", ""},
		{"text brief", "请给我一份文字简报", "这是本周的摘要。", "", ""},
		{"session workspace output", "继续", "已经完成。", "ws", "session.pptx"},
		{"session temp output", "继续", "已经完成。", "home/tmp", "session.pptx"},
		{"presentation with session output", "请生成演示文稿", "已经完成。", "ws", "session.pptx"},
		{"presentation request", "请生成演示文稿", "已经完成。", "", "legacy.pptx"},
		{"presentation reply", "请继续", "Your PowerPoint file is ready.", "", "legacy.pptx"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			h, user := workbenchFixture(t)
			const sessionID = "deck-discovery"
			if err := os.WriteFile(filepath.Join(tmp, "legacy.pptx"), deck, 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.sessionDir != "" {
				dir := filepath.Join(assistantConversationRoot(user.ID, sessionID), tc.sessionDir)
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "session.pptx"), deck, 0o600); err != nil {
					t.Fatal(err)
				}
			}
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
			if tc.want == "" {
				if len(reply.Images) != 0 || reply.Message != tc.answer {
					t.Fatalf("ordinary reply collected a deck: %+v", reply)
				}
			} else if len(reply.Images) != 1 || reply.Images[0].Name != tc.want || !strings.Contains(reply.Message, "Fixture slide") {
				t.Fatalf("wanted %s and its slide preview, got %+v", tc.want, reply)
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

	got, err := tempDirDeckFiles()
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	want := []string{inSlide, inLF, inPPT, top}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("temp decks=%v want %v", got, want)
	}

	t.Setenv("TMPDIR", filepath.Join(root, "does-not-exist"))
	if _, err := tempDirDeckFiles(); err == nil {
		t.Fatal("expected error for missing temp dir")
	}
}
