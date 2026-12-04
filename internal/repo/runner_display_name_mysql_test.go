package repo

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestMySQLRunnerDisplayNameSurvivesConcurrentDaemonRenewals(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	id := fmt.Sprintf("r149-display-%d", time.Now().UnixNano())
	const ownerID int64 = 9200149
	t.Cleanup(func() { _ = s.DB.Where("id = ?", id).Delete(&runnerRow{}).Error })
	if err := s.PutRunner(domain.Runner{ID: id, Name: "original-daemon", OwnerUserID: ownerID}); err != nil {
		t.Fatal(err)
	}
	beforeAlias, ok := s.Runner(id)
	if !ok || beforeAlias.Name != "original-daemon" {
		t.Fatalf("runner must display daemon-reported name before alias is set: %+v", beforeAlias)
	}

	const displayName = "Tên Runner tùy chỉnh · 用户"
	if err := s.SetRunnerDisplayName(id, ownerID, displayName); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errors := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			if err := s.RegisterRunner(domain.Runner{
				ID: id, Name: fmt.Sprintf("daemon-%d", n), OwnerUserID: ownerID,
			}, true); err != nil {
				errors <- err
			}
		}(i)
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Errorf("renewal failed: %v", err)
	}
	got, ok := s.Runner(id)
	if !ok || got.ID != id || got.OwnerUserID != ownerID || got.Name != displayName {
		t.Fatalf("concurrent renewals lost alias or identity: %+v", got)
	}
	var row runnerRow
	if err := s.DB.Where("id = ?", id).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.DisplayName != displayName || row.Name == displayName {
		t.Fatalf("reported name and display alias must remain separate: %+v", row)
	}
}
