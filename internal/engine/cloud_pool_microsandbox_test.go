package engine

import (
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestMicrosandboxPoolCandidatesScope(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(t.TempDir()))
	e.ConfigureCloudRunnerPool(CloudRunnerPool{Label: "pool", Projects: []string{"p1"}})

	runners := []domain.Runner{
		{ID: "pool-online", OwnerUserID: 0, Status: domain.RunnerStatusOnline, OS: "linux", Arch: "amd64", RunnerVersion: "0.14.0", Labels: []string{"pool"}},
		{ID: "pool-offline", OwnerUserID: 0, Status: domain.RunnerStatusOffline, OS: "linux", Arch: "amd64", RunnerVersion: "0.14.0", Labels: []string{"pool"}},
		{ID: "pool-old-ver", OwnerUserID: 0, Status: domain.RunnerStatusOnline, OS: "linux", Arch: "amd64", RunnerVersion: "0.3.0", Labels: []string{"pool"}},
		{ID: "user-labelled", OwnerUserID: 7, Status: domain.RunnerStatusOnline, OS: "linux", Arch: "amd64", RunnerVersion: "0.14.0", Labels: []string{"pool"}},
		{ID: "other-label", OwnerUserID: 0, Status: domain.RunnerStatusOnline, OS: "linux", Arch: "amd64", RunnerVersion: "0.14.0", Labels: []string{"other"}},
	}
	for _, r := range runners {
		if err := s.PutRunner(r); err != nil {
			t.Fatal(err)
		}
	}

	candidates, served := e.MicrosandboxPoolCandidates("p1")
	if !served {
		t.Fatal("expected pool to serve p1")
	}
	ids := map[string]bool{}
	for _, c := range candidates {
		ids[c.ID] = true
		if c.ID == "pool-online" && c.Microsandbox == nil {
			t.Fatal("expected candidates to carry microsandbox status")
		}
	}
	if len(candidates) != 2 || !ids["pool-online"] || !ids["pool-offline"] {
		t.Fatalf("unexpected candidates: %+v", ids)
	}

	if outside, ok := e.MicrosandboxPoolCandidates("p2"); ok || len(outside) != 0 {
		t.Fatalf("project outside pool.Projects must get no candidates: served=%v n=%d", ok, len(outside))
	}
}
