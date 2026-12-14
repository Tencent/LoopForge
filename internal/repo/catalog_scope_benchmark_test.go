package repo

import (
	"fmt"
	"testing"

	"agentflow/internal/domain"
)

// Keep the old read-all path as a comparison on the same SQLite dataset.
// Both cases return identical repository IDs for an account with one project.
func BenchmarkRepositoryVisibility(b *testing.B) {
	s, err := OpenTest()
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	for n := 0; n < 100; n++ {
		project := fmt.Sprintf("p%03d", n)
		rows := make([]repositoryRow, 20)
		for i := range rows {
			id := fmt.Sprintf("r-%s-%02d", project, i)
			rows[i] = repositoryRow{ID: id, Name: id, ProjectID: project, Payload: mustJSON(domain.Repository{ID: id, Name: id, ProjectID: project, Provider: "github"})}
		}
		if err := s.DB.Create(&rows).Error; err != nil {
			b.Fatal(err)
		}
	}
	allowed := map[string]bool{"p014": true}
	for _, c := range []struct {
		name   string
		scoped bool
	}{{"decode_all", false}, {"sql_scope", true}} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				count := 0
				for _, r := range s.VisibleRepositories(allowed, c.scoped) {
					if allowed[r.ProjectID] {
						count++
					}
				}
				if count != 20 {
					b.Fatal(count)
				}
			}
		})
	}
}
