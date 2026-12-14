package repo

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestMemoryLibraryIsolation(t *testing.T) {
	s := queryTestStore(t)
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	user := func(login string) int64 {
		check(s.PutUser(domain.User{LoginName: login}))
		account, ok := s.UserByLoginName(login)
		if !ok {
			t.Fatal(login)
		}
		return account.ID
	}
	a, b, c := user("memory-owner"), user("memory-reader"), user("memory-maintainer")
	p := domain.Project{ID: "memory-project", OwnerID: a, Name: "Memory project", Members: []domain.ProjectMember{{UserID: b, Role: domain.ProjectRoleViewer}, {UserID: c, Role: domain.ProjectRoleMaintainer}}}
	check(s.PutProject(p))
	_, err := s.PutAssistantPreferences(a, domain.AssistantPreferences{MemoryEnabled: true, Memory: "legacy"})
	check(err)
	check(s.PutAssistantSession(a, domain.AssistantSession{ID: "memory-personal", Title: "private title", Messages: []domain.AssistantMessage{{Role: "user", Content: "test"}}}))
	check(s.SuggestMemory(ctx, a, "memory-personal", "private suggestion"))
	if err := s.SuggestMemory(ctx, b, "memory-personal", "wrong owner"); err == nil {
		t.Fatal("foreign suggestion accepted")
	}
	lib, err := s.MemoryLibrary(ctx, a, "")
	check(err)
	if len(lib.Items) != 1 || lib.Items[0].Confirmed || lib.Items[0].SourceLabel != "private title" || lib.Items[0].SessionID != "memory-personal" {
		t.Fatalf("source %+v", lib)
	}
	item := lib.Items[0]
	text, err := s.PersonalMemoryContext(ctx, a)
	check(err)
	if text != "" {
		t.Fatal("unconfirmed suggestion injected")
	}
	confirm := domain.MemoryInput{Kind: item.Kind, Content: item.Content, Confirmed: true, Revision: item.Revision}
	if _, err := s.SaveMemory(ctx, b, item.ID, confirm); !errors.Is(err, ErrMemoryChanged) {
		t.Fatalf("foreign write %v", err)
	}
	saved, err := s.SaveMemory(ctx, a, item.ID, confirm)
	check(err)
	if saved.Revision != 2 || saved.SessionID != item.SessionID || saved.Source != "assistant" {
		t.Fatalf("changed source %+v", saved)
	}
	if _, err := s.SaveMemory(ctx, a, item.ID, confirm); !errors.Is(err, ErrMemoryChanged) {
		t.Fatalf("stale write %v", err)
	}
	text, err = s.PersonalMemoryContext(ctx, a)
	check(err)
	if !strings.Contains(text, "private suggestion") || strings.Contains(text, "private title") {
		t.Fatalf("prompt projection %q", text)
	}
	_, err = s.PutAssistantPreferences(a, domain.AssistantPreferences{Memory: "legacy"})
	check(err)
	if disabled, err := s.PersonalMemoryContext(ctx, a); disabled != "" || err != nil {
		t.Fatalf("disabled context %q %v", disabled, err)
	}
	_, err = s.PutAssistantPreferences(a, domain.AssistantPreferences{MemoryEnabled: true, Memory: "legacy"})
	check(err)
	if data, err := s.ProjectMemoryContext(ctx, "", a); data != "" || !errors.Is(err, ErrMemoryAccess) {
		t.Fatalf("empty project leakage %q %v", data, err)
	}
	if err := s.DeleteMemory(ctx, b, "", item.ID, 2); !errors.Is(err, ErrMemoryChanged) {
		t.Fatalf("foreign delete %v", err)
	}
	team := domain.MemoryInput{ProjectID: p.ID, Kind: "decision", Content: "use postgres", Confirmed: true}
	if _, err := s.SaveMemory(ctx, b, "", team); !errors.Is(err, ErrMemoryAccess) {
		t.Fatalf("viewer write %v", err)
	}
	shared, err := s.SaveMemory(ctx, c, "", team)
	check(err)
	if _, err := s.SaveMemory(ctx, c, shared.ID, confirm); !errors.Is(err, ErrMemoryChanged) {
		t.Fatalf("scope change %v", err)
	}
	if err := s.DeleteMemory(ctx, a, p.ID, item.ID, 2); !errors.Is(err, ErrMemoryChanged) {
		t.Fatalf("cross scope delete %v", err)
	}
	viewed, err := s.MemoryLibrary(ctx, b, p.ID)
	check(err)
	if viewed.CanManage || len(viewed.Items) != 1 || viewed.Items[0].Content != "use postgres" || viewed.Items[0].SessionID != "" {
		t.Fatalf("project list %+v", viewed)
	}
	data, err := s.ProjectMemoryContext(ctx, p.ID, b)
	check(err)
	if data != `[{"kind":"decision","content":"use postgres"}]` {
		t.Fatalf("project prompt %s", data)
	}
	team.Confirmed = false
	team.Revision = shared.Revision
	paused, err := s.SaveMemory(ctx, a, shared.ID, team)
	check(err)
	if paused.Confirmed || paused.UpdatedBy != a || paused.CreatorID != c {
		t.Fatalf("incorrect diff %+v", paused)
	}
	viewed, err = s.MemoryLibrary(ctx, b, p.ID)
	check(err)
	if len(viewed.Items) != 0 {
		t.Fatalf("paused row shown to reader %+v", viewed)
	}
	if data, err := s.ProjectMemoryContext(ctx, p.ID, a); data != "" || err != nil {
		t.Fatalf("paused data %s %v", data, err)
	}
	check(s.DeleteMemory(ctx, a, p.ID, paused.ID, paused.Revision))
	check(s.DeleteMemory(ctx, a, "", saved.ID, saved.Revision))
	if prefs := s.AssistantPreferences(a); prefs.Memory != "legacy" || !prefs.MemoryEnabled {
		t.Fatal("legacy preference overwritten")
	}
	for i := 0; i < domain.MemoryContextLimit+1; i++ {
		_, err := s.SaveMemory(ctx, a, "", domain.MemoryInput{Kind: "convention", ProjectID: p.ID, Content: "use \n## Markdown", Confirmed: true})
		check(err)
	}
	data, err = s.ProjectMemoryContext(ctx, p.ID, b)
	check(err)
	var rows []map[string]string
	check(json.Unmarshal([]byte(data), &rows))
	if len(rows) != domain.MemoryContextLimit || strings.Contains(data, "\n") {
		t.Fatalf("wrong memory limit or escaping %q", data)
	}
	p, _ = s.Project(p.ID)
	p.Members = []domain.ProjectMember{}
	check(s.PutProject(p))
	if data, err := s.ProjectMemoryContext(ctx, p.ID, b); data != "" || !errors.Is(err, ErrMemoryAccess) {
		t.Fatalf("revoked reader %s %v", data, err)
	}
	now := time.Now().UTC()
	check(s.SetProjectArchived(p.ID, &now, a))
	if data, err := s.ProjectMemoryContext(ctx, p.ID, a); data != "" || !errors.Is(err, ErrMemoryAccess) {
		t.Fatalf("archived project %s %v", data, err)
	}
}
