package repo

import (
	"crypto/rand"
	"maps"
	"os"
	"testing"

	"agentflow/internal/domain"
)

func TestPreviewSiteBackendsKeepConcurrentEdits(t *testing.T) {
	for _, db := range []string{"sqlite", "mysql"} {
		t.Run(db, func(t *testing.T) {
			var s *Store
			var err error
			if db == "mysql" {
				dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
				}
				s, err = Open(dsn)
			} else {
				s, err = OpenTest()
			}
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			id := rand.Text()
			p := domain.RunPreview{ID: id, RunID: id, Status: domain.PreviewReady, StorageKey: "archive"}
			if err := s.PutPreview(p); err != nil {
				t.Fatal(err)
			}
			defer s.DeletePreview(p.ID)
			expected := map[string]string{domain.RepositoryPreviewSiteDir(0): "https://shop.example.test", domain.RepositoryPreviewSiteDir(1): ""}
			start := make(chan struct{})
			results := make(chan error, len(expected))
			for site, backend := range expected {
				go func() {
					<-start
					_, err := s.UpdatePreviewSiteBackend(p, site, backend)
					results <- err
				}()
			}
			close(start)
			for range expected {
				if err := <-results; err != nil {
					t.Error(err)
				}
			}
			fresh, ok := s.Preview(p.ID)
			if !ok || !maps.Equal(fresh.SiteBackends, expected) {
				t.Fatalf("unexpected overrides after concurrent writes: %+v", fresh.SiteBackends)
			}

			// A rebuild can start from a snapshot taken before the edits.
			next := p
			next.StorageKey = "replacement"
			if err := s.PutPreview(next); err != nil {
				t.Fatal(err)
			}
			if _, err := s.UpdatePreviewSiteBackend(p, domain.RepositoryPreviewSiteDir(0), "https://stale.example.test"); err == nil {
				t.Fatal("an edit for an older bundle was accepted")
			}
			fresh, ok = s.Preview(p.ID)
			if !ok || !maps.Equal(fresh.SiteBackends, expected) {
				t.Fatalf("unexpected overrides after bundle replacement: %+v", fresh.SiteBackends)
			}
		})
	}
}
