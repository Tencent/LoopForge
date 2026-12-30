package repo

import (
	"encoding/json"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestConversationSandboxMicrosandboxValidation(t *testing.T) {
	s := selectionTestStore(t)
	own := mustPutSelectionSandbox(t, s, selectionSandbox("own-msb", "p1", domain.SandboxDriverMicrosandbox, false))
	shared := mustPutSelectionSandbox(t, s, selectionSandbox("shared-msb", "p2", domain.SandboxDriverMicrosandbox, true))
	foreign := mustPutSelectionSandbox(t, s, selectionSandbox("foreign-secret-msb", "p2", domain.SandboxDriverMicrosandbox, false))
	foreign.Name = "FOREIGN_SECRET_NAME"
	raw, _ := json.Marshal(foreign)
	if err := s.DB.Table("sandboxes").Where("id = ?", foreign.ID).Update("payload", raw).Error; err != nil {
		t.Fatal(err)
	}

	got, err := s.ConversationSandbox("p1", own.ID)
	if err != nil || got.Driver != domain.SandboxDriverMicrosandbox {
		t.Fatalf("own microsandbox rejected or driver folded: %+v %v", got, err)
	}
	if _, err := s.ConversationSandbox("p1", shared.ID); err != nil {
		t.Fatalf("shared microsandbox rejected: %v", err)
	}
	// Personal conversation public validation still allows shared sandboxes (Agent auto-selection).
	if _, err := s.ConversationSandbox("", shared.ID); err != nil {
		t.Fatalf("personal scope cannot validate shared microsandbox: %v", err)
	}
	for _, tc := range []struct {
		projectID string
		id        string
		wantMsg   string
	}{
		{"p1", foreign.ID, "请选择本项目或共享的沙箱配置"},
		{"p1", "missing-msb", "请选择本项目或共享的沙箱配置"},
		{"", own.ID, "请选择共享的沙箱配置"},
	} {
		_, err := s.ConversationSandbox(tc.projectID, tc.id)
		if err == nil || err.Error() != tc.wantMsg {
			t.Fatalf("ConversationSandbox(%q, %q) error = %v, want %q", tc.projectID, tc.id, err, tc.wantMsg)
		}
		if strings.Contains(err.Error(), foreign.ID) || strings.Contains(err.Error(), foreign.Name) {
			t.Fatalf("private asset details leaked: %v", err)
		}
	}

	// Invalid microsandbox configurations are rejected without leaking secret values.
	invalidCases := []domain.SandboxProfile{
		{ID: "msb-no-recipe", Name: "msb-no-recipe", ProjectID: "p1", Driver: domain.SandboxDriverMicrosandbox},
		{ID: "msb-priv", Name: "msb-priv", ProjectID: "p1", Driver: domain.SandboxDriverMicrosandbox, Privileged: true, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine\n"}},
		{ID: "msb-bad-quota", Name: "msb-bad-quota", ProjectID: "p1", Driver: domain.SandboxDriverMicrosandbox, MemoryMiB: 10, Environment: map[string]string{"TOKEN": "SECRET_ENV_VALUE_123"}, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine\n"}},
	}
	for _, p := range invalidCases {
		raw, _ := json.Marshal(p)
		if err := s.DB.Table("sandboxes").Create(map[string]any{"id": p.ID, "name": p.Name, "payload": string(raw)}).Error; err != nil {
			t.Fatal(err)
		}
		_, err := s.ConversationSandbox("p1", p.ID)
		if err == nil {
			t.Fatalf("invalid microsandbox %s accepted", p.ID)
		}
		if strings.Contains(err.Error(), "SECRET_ENV_VALUE_123") {
			t.Fatalf("sensitive environment value leaked in error: %v", err)
		}
	}

	// Candidate list respects project/shared visibility and never folds driver.
	ids := map[string]string{}
	for _, p := range s.ConversationSandboxes("p1") {
		ids[p.ID] = p.Driver
	}
	if ids[own.ID] != domain.SandboxDriverMicrosandbox || ids[shared.ID] != domain.SandboxDriverMicrosandbox {
		t.Fatalf("project microsandboxes missing from candidates: %v", ids)
	}
	if _, ok := ids[foreign.ID]; ok {
		t.Fatal("foreign private microsandbox listed in candidates")
	}
	personalIDs := map[string]bool{}
	for _, p := range s.ConversationSandboxes("") {
		personalIDs[p.ID] = true
	}
	if !personalIDs[shared.ID] || personalIDs[own.ID] {
		t.Fatalf("personal conversation candidates wrong: shared=%v own=%v", personalIDs[shared.ID], personalIDs[own.ID])
	}

	// Unsupported driver fallback copy names all three supported families.
	if err := validateConversationSandbox("p1", domain.SandboxProfile{ID: "x", ProjectID: "p1", Driver: "podman"}); err == nil || err.Error() != "对话工作区只支持 Microsandbox、Docker 或系统轻量隔离沙箱" {
		t.Fatalf("unsupported driver message = %v", err)
	}
}
