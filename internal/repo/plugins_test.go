package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// Only generated IDs are touched, including in optional MySQL integration tests.
func pluginFixture(t *testing.T) (*Store, domain.PluginManifest, string, string) {
	t.Helper()
	s := queryTestStore(t)
	key := fmt.Sprintf("plugin-%d", time.Now().UnixNano())
	a, b := key+"-a", key+"-b"
	t.Cleanup(func() {
		for _, model := range []any{&projectPluginRow{}, &pluginChangeRow{}, &pluginVersionRow{}} {
			s.DB.Where("plugin_id = ?", key).Delete(model)
		}
		s.DB.Where("project_id IN ?", []string{a, b}).Delete(&projectMemberRow{})
		s.DB.Where("id IN ?", []string{a, b}).Delete(&projectRow{})
	})
	for _, id := range []string{a, b} {
		if err := s.PutProject(domain.Project{ID: id, Name: id, OwnerID: 10, Members: []domain.ProjectMember{{UserID: 12, Role: domain.ProjectRoleViewer}}}); err != nil {
			t.Fatal(err)
		}
	}
	return s, domain.PluginManifest{API: domain.PluginAPI, ID: key, Version: "1.0.0", Name: "发布检查", UI: "https://review.example.org/"}, a, b
}

func TestPluginVersionSwitchAndRollback(t *testing.T) {
	s, m, a, b := pluginFixture(t)
	ctx := t.Context()
	if _, err := s.InstallPlugin(ctx, 1, m, true, []string{b, a}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.InstallPlugin(ctx, 1, m, true, nil); !errors.Is(err, ErrPluginExists) {
		t.Fatal("replaced an immutable manifest", err)
	}
	v2 := m
	v2.Version = "2.0.0"
	v2.UI = "https://review.example.org/v2"
	if _, err := s.InstallPlugin(ctx, 1, v2, true, []string{a, "missing-project"}); !errors.Is(err, ErrPluginProject) {
		t.Fatal("partial grant accepted", err)
	}
	if _, err := s.InstallPlugin(ctx, 1, v2, true, []string{a, a}); !errors.Is(err, ErrPluginProject) {
		t.Fatal("duplicate project accepted", err)
	}
	if _, err := s.InstallPlugin(ctx, 1, v2, true, []string{a}); err != nil {
		t.Fatal(err)
	}
	check := func(project, want string) {
		t.Helper()
		got, err := s.ProjectPlugins(ctx, project, 12, false)
		if err != nil || len(got) != 1 || got[0].Version != want {
			t.Fatalf("project %s has %+v: %v", project, got, err)
		}
	}
	check(a, v2.Version)
	check(b, m.Version)
	items, err := s.PluginVersions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	matched := 0
	for _, v := range items {
		if v.ID != m.ID {
			continue
		}
		matched++
		want := a
		if v.Version == m.Version {
			want = b
		}
		if !slices.Equal(v.ProjectIDs, []string{want}) {
			t.Fatalf("stale grants %+v", v)
		}
	}
	if matched != 2 {
		t.Fatalf("installed versions %d", matched)
	}
	// Fail the audit insert after the old grant has been displaced. Both
	// project assignments must survive unchanged.
	cb := m.ID + "-history-failure"
	if err := s.DB.Callback().Create().Before("gorm:create").Register(cb, func(tx *gorm.DB) {
		if tx.Statement.Table == "plugin_changes" {
			tx.AddError(errors.New("audit storage unavailable"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	_, err = s.SetPluginGrants(ctx, 2, m.ID, m.Version, true, []string{a, b})
	s.DB.Callback().Create().Remove(cb)
	if err == nil {
		t.Fatal("audit failure did not abort write")
	}
	check(a, v2.Version)
	check(b, m.Version)
	if _, err := s.SetPluginGrants(ctx, 2, m.ID, v2.Version, false, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPluginGrants(ctx, 2, m.ID, v2.Version, true, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := s.ProjectPlugins(ctx, a, 10, false); err != nil || len(got) != 0 {
		t.Fatal("reactivation restored a revoked grant", err)
	}
	history, err := s.PluginHistory(ctx, m.ID)
	if err != nil || len(history) != 5 || history[0].ActorID != 2 || history[0].Action != "enable" || history[1].Action != "disable" || history[3].Action != "switch" || !slices.Equal(history[3].ProjectIDs, []string{b}) {
		t.Fatalf("incorrect history %+v err=%v", history, err)
	}
	now := time.Now().UTC()
	if err := s.SetProjectArchived(b, &now, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProjectPlugins(ctx, b, 10, true); !errors.Is(err, ErrPluginAccess) {
		t.Fatal("archived project still visible", err)
	}
	if _, err := s.SetPluginGrants(ctx, 1, m.ID, m.Version, true, []string{b}); !errors.Is(err, ErrPluginProject) {
		t.Fatal("archived project accepted", err)
	}
}

func TestPluginRechecksMCPScope(t *testing.T) {
	s, m, a, b := pluginFixture(t)
	ctx := t.Context()
	m.UI = ""
	m.MCPServerID = m.ID + "-tools"
	srv := domain.MCPServerDefinition{ID: m.MCPServerID, Name: "Test tools", Scope: "project", ProjectID: a, Transport: "http", URL: "https://mcp.example.org/", Headers: map[string]string{"X-Test": "secret-value"}}
	t.Cleanup(func() { _ = s.DeleteMCPServer(srv.ID) })
	if _, err := s.InstallPlugin(ctx, 1, m, true, []string{a}); !errors.Is(err, ErrPluginMCP) {
		t.Fatal("missing server accepted", err)
	}
	if err := s.PutMCPServer(srv); err != nil {
		t.Fatal(err)
	}
	if _, err := s.InstallPlugin(ctx, 1, m, true, []string{b}); !errors.Is(err, ErrPluginMCP) {
		t.Fatal("foreign service accepted", err)
	}
	if _, err := s.InstallPlugin(ctx, 1, m, true, []string{a}); err != nil {
		t.Fatal(err)
	}
	list, err := s.ProjectPlugins(ctx, a, 10, false)
	if err != nil || len(list) != 1 || list[0].MCPServerID != srv.ID {
		t.Fatal("eligible MCP missing", err)
	}
	body, err := json.Marshal(list)
	if err != nil || strings.Contains(string(body), "secret-value") || strings.Contains(string(body), srv.URL) || strings.Contains(string(body), "projectIds") {
		t.Fatal("leaked MCP definition or project grants")
	}
	srv.Scope = "personal"
	srv.ProjectID = ""
	srv.OwnerUserID = 10
	if err := s.PutMCPServer(srv); err != nil {
		t.Fatal(err)
	}
	if items, err := s.ProjectPlugins(ctx, a, 10, false); err != nil || len(items) != 0 {
		t.Fatal("private service remained visible", err)
	}
	if _, err := s.SetPluginGrants(ctx, 1, m.ID, m.Version, true, []string{a}); !errors.Is(err, ErrPluginMCP) {
		t.Fatal("personal service accepted", err)
	}
	if err := s.DeleteMCPServer(srv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPluginGrants(ctx, 1, m.ID, m.Version, false, nil); err != nil {
		t.Fatal("broken plugin could not be disabled", err)
	}
}

func TestPluginConcurrentGrantSwitch(t *testing.T) {
	s, m, a, _ := pluginFixture(t)
	ctx := t.Context()
	for _, v := range []string{"1.0.0", "2.0.0"} {
		m.Version = v
		if _, err := s.InstallPlugin(ctx, 1, m, true, nil); err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	for _, v := range []string{"1.0.0", "2.0.0"} {
		go func() { <-start; _, err := s.SetPluginGrants(ctx, 1, m.ID, v, true, []string{a}); errs <- err }()
	}
	close(start)
	for range 2 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	if entries, err := s.ProjectPlugins(ctx, a, 10, false); err != nil || len(entries) != 1 {
		t.Fatal("concurrent switch did not converge to one active version", err)
	}
}
