package repo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestMySQLConcurrentProjectCreates(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ParseTime = true
	db, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	store := newStore(db)
	t.Cleanup(store.Close)
	if err := db.AutoMigrate(&projectRow{}, &projectMemberRow{}); err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("project-create-%d", time.Now().UnixNano())
	projects := []domain.Project{
		{ID: prefix + "-a", Name: "Payments"},
		{ID: prefix + "-b", Name: "Support"},
	}
	ids := []string{projects[0].ID, projects[1].ID}
	t.Cleanup(func() {
		if err := store.DB.Where("id IN ?", ids).Delete(&projectRow{}).Error; err != nil {
			t.Error(err)
		}
	})

	// Hold both first transactions after locking the same gap between project
	// IDs. A retry must run through the normal transaction without this barrier.
	var arrivals atomic.Int32
	ready := make(chan struct{})
	deadline, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := store.DB.Callback().Query().After("gorm:query").Register("test:project-creation-gap", func(tx *gorm.DB) {
		if tx.Statement.Table != "projects" || !errors.Is(tx.Error, gorm.ErrRecordNotFound) ||
			len(tx.Statement.Vars) != 1 {
			return
		}
		id, ok := tx.Statement.Vars[0].(string)
		if !ok || !slices.Contains(ids, id) {
			return
		}
		count := arrivals.Add(1)
		if count == 2 {
			close(ready)
		}
		if count <= 2 {
			select {
			case <-ready:
			case <-deadline.Done():
				tx.AddError(errors.New("both project queries did not reach the locked gap"))
			}
		}
	}); err != nil {
		t.Fatal(err)
	}

	results := make(chan error, len(projects))
	for _, project := range projects {
		go func() { results <- store.CreateProject(project) }()
	}
	for range projects {
		if err := <-results; err != nil {
			t.Errorf("concurrent project create: %v", err)
		}
	}
	for _, project := range projects {
		saved, ok := store.Project(project.ID)
		if !ok || saved.Name != project.Name {
			t.Errorf("project %s was not saved: %+v", project.ID, saved)
		}
	}
	colliding := projects[0]
	colliding.Name = "Attempt to replace the existing project"
	err = store.CreateProject(colliding)
	if conflict, ok := apperr.As(err); !ok || conflict.Kind != apperr.Conflict {
		t.Fatalf("creating an existing project should report conflict: %v", err)
	}
	original, ok := store.Project(colliding.ID)
	if !ok || original.Name != projects[0].Name {
		t.Fatalf("a conflicting create changed the original project: %+v", original)
	}
}
