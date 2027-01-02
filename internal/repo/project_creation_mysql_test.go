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

func projectCreationTestStore(t *testing.T, isolation string) *Store {
	t.Helper()
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ParseTime = true
	if cfg.Params == nil {
		cfg.Params = make(map[string]string)
	}
	cfg.Params["transaction_isolation"] = "'" + isolation + "'"
	db, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	store := newStore(db)
	t.Cleanup(store.Close)
	if err := db.AutoMigrate(&projectRow{}, &projectMemberRow{}); err != nil {
		t.Fatal(err)
	}
	return store
}

func synchronizeCreateReads(t *testing.T, store *Store, table string, ids []string) {
	t.Helper()
	// Coordinate only the initial reads. Retried transactions must continue normally.
	var arrivals atomic.Int32
	t.Cleanup(func() {
		if count := arrivals.Load(); count != 2 {
			t.Errorf("%s: got %d initial reads for two creates, want no retries", table, count)
		}
	})
	ready := make(chan struct{})
	deadline, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	if err := store.DB.Callback().Query().After("gorm:query").Register("test:concurrent-create", func(tx *gorm.DB) {
		_, locked := tx.Statement.Clauses["FOR"]
		if tx.Statement.Table != table || !locked || tx.RowsAffected != 0 || len(tx.Statement.Vars) == 0 {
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
				tx.AddError(errors.New("both creates did not reach the initial read"))
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMySQLConcurrentProjectCreates(t *testing.T) {
	store := projectCreationTestStore(t, "REPEATABLE-READ")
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

	// Both reads should miss in the same primary-key gap without locking it.
	synchronizeCreateReads(t, store, "projects", ids)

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
	err := store.CreateProject(colliding)
	if conflict, ok := apperr.As(err); !ok || conflict.Kind != apperr.Conflict {
		t.Fatalf("creating an existing project should report conflict: %v", err)
	}
	original, ok := store.Project(colliding.ID)
	if !ok || original.Name != projects[0].Name {
		t.Fatalf("a conflicting create changed the original project: %+v", original)
	}
}

func TestMySQLConcurrentProjectCreatesWithSameID(t *testing.T) {
	store := projectCreationTestStore(t, "READ-COMMITTED")
	id := fmt.Sprintf("project-create-shared-id-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		if err := store.DB.Where("id = ?", id).Delete(&projectRow{}).Error; err != nil {
			t.Error(err)
		}
	})
	synchronizeCreateReads(t, store, "projects", []string{id})

	type result struct {
		name string
		err  error
	}
	names := []string{"Payments", "Support"}
	results := make(chan result, len(names))
	for _, name := range names {
		go func() {
			results <- result{name: name, err: store.CreateProject(domain.Project{ID: id, Name: name})}
		}()
	}
	var created []string
	conflicts := 0
	for range names {
		result := <-results
		if result.err == nil {
			created = append(created, result.name)
			continue
		}
		conflict, ok := apperr.As(result.err)
		if !ok || conflict.Kind != apperr.Conflict || conflict.Fields["code"] != "project_id_conflict" {
			t.Errorf("unexpected create result for %q: %v", result.name, result.err)
			continue
		}
		conflicts++
	}
	if len(created) != 1 || conflicts != 1 {
		t.Fatalf("want one successful create and one conflict, got %v and %d conflicts", created, conflicts)
	}
	if project, ok := store.Project(id); !ok || project.Name != created[0] {
		t.Fatalf("the stored project must match the successful create: %+v", project)
	}
}

func TestMySQLConcurrentProjectMemberSaves(t *testing.T) {
	st := projectCreationTestStore(t, "REPEATABLE-READ")
	prefix := fmt.Sprintf("members-%d-", time.Now().UnixNano())
	ids := []string{prefix + "a", prefix + "b"}
	t.Cleanup(func() {
		st.DB.Where("project_id IN ?", ids).Delete(&projectMemberRow{})
		st.DB.Where("id IN ?", ids).Delete(&projectRow{})
	})
	var projects []domain.Project
	for i, id := range ids {
		if err := st.CreateProject(domain.Project{ID: id, Name: id}); err != nil {
			t.Fatal(err)
		}
		p, ok := st.Project(id)
		if !ok {
			t.Fatal("project missing")
		}
		p.Members = []domain.ProjectMember{{UserID: int64(i + 1), Role: "member"}}
		projects = append(projects, p)
	}
	synchronizeCreateReads(t, st, "project_members", ids)
	done := make(chan error, 2)
	for _, p := range projects {
		go func() { done <- st.PutProject(p) }()
	}
	for range projects {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	for _, p := range projects {
		saved, ok := st.Project(p.ID)
		if !ok || len(saved.Members) != 1 || saved.Members[0].UserID != p.Members[0].UserID {
			t.Errorf("member mismatch for %s", p.ID)
		}
	}
}

func TestMySQLConcurrentFirstMemberApprovals(t *testing.T) {
	st := projectCreationTestStore(t, "REPEATABLE-READ")
	if err := st.DB.AutoMigrate(&issueRow{}, &projectJoinRequestRow{}); err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("join-%d-", time.Now().UnixNano())
	ids := []string{prefix + "a", prefix + "b"}
	t.Cleanup(func() {
		st.DB.Where("project_id IN ?", ids).Delete(&projectJoinRequestRow{})
		st.DB.Where("project_id IN ?", ids).Delete(&projectMemberRow{})
		st.DB.Where("id IN ?", ids).Delete(&projectRow{})
	})
	var reqs []domain.ProjectJoinRequest
	for i, id := range ids {
		if err := st.CreateProject(domain.Project{ID: id, Name: id, OwnerID: int64(i + 1)}); err != nil {
			t.Fatal(err)
		}
		req, err := st.CreateProjectJoinRequest(id, int64(i+21), "member", "")
		if err != nil {
			t.Fatal(err)
		}
		reqs = append(reqs, req)
	}
	synchronizeCreateReads(t, st, "project_members", ids)
	results := make(chan error, len(reqs))
	for i, req := range reqs {
		go func() {
			_, err := st.ReviewProjectJoinRequest(req.ID, int64(i+1), false, true, "member")
			results <- err
		}()
	}
	for range reqs {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	for _, req := range reqs {
		saved, ok := st.ProjectJoinRequest(req.ID)
		p, found := st.Project(req.ProjectID)
		if !ok || !found || saved.Status != domain.JoinRequestApproved || domain.ProjectMemberRole(p, req.UserID) != "member" {
			t.Error("approval and membership should both persist")
		}
	}
}
