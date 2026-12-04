package repo

import (
	"errors"
	"testing"

	"agentflow/internal/domain"
)

func TestRunnerDisplayNameOwnerOnlyPreservesReportedIdentityAcrossRenewal(t *testing.T) {
	s := newTestRunner(t)
	const runnerID = "runner-rename-owner"
	const ownerID int64 = 42
	if err := s.PutRunner(domain.Runner{ID: runnerID, Name: "host-reported", OwnerUserID: ownerID}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRunnerDisplayName(runnerID, ownerID+1, "forbidden"); !errors.Is(err, ErrRunnerRenameForbidden) {
		t.Fatalf("foreign owner rename: %v", err)
	}
	if err := s.SetRunnerDisplayName(runnerID, 0, "forbidden"); !errors.Is(err, ErrRunnerRenameForbidden) {
		t.Fatalf("anonymous rename: %v", err)
	}
	if err := s.SetRunnerDisplayName("missing", ownerID, "new name"); !errors.Is(err, ErrRunnerNotFound) {
		t.Fatalf("missing runner rename: %v", err)
	}
	if got, ok := s.Runner(runnerID); !ok || got.Name != "host-reported" {
		t.Fatalf("rejected operations changed reported name: %+v", got)
	}
	const displayName = "Máy xây dựng 🖥️"
	if err := s.SetRunnerDisplayName(runnerID, ownerID, displayName); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.Runner(runnerID); !ok || got.ID != runnerID || got.Name != displayName || got.OwnerUserID != ownerID {
		t.Fatalf("rename lost id/owner or display alias: %+v", got)
	}
	if err := s.RegisterRunner(domain.Runner{ID: runnerID, Name: "host-renewed", OwnerUserID: ownerID}, true); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.Runner(runnerID); !ok || got.Name != displayName {
		t.Fatalf("daemon renewal replaced display name: %+v", got)
	}
	var row runnerRow
	if err := s.DB.Where("id = ?", runnerID).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Name != "host-renewed" || row.DisplayName != displayName {
		t.Fatalf("reported and display names conflated: name=%q display=%q", row.Name, row.DisplayName)
	}
}

func TestRunnerDisplayNameCannotBeSetOnPlatformOwnedMachine(t *testing.T) {
	s := newTestRunner(t)
	if err := s.PutRunner(domain.Runner{ID: "platform-only", Name: "Platform"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRunnerDisplayName("platform-only", 1, "Claimed"); !errors.Is(err, ErrRunnerRenameForbidden) {
		t.Fatalf("platform machine must not be claimed by a user: %v", err)
	}
	if got, _ := s.Runner("platform-only"); got.Name != "Platform" {
		t.Fatalf("non-owner changed platform machine: %+v", got)
	}
}
