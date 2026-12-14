package repo

import (
	"os"
	"sync"
	"testing"

	"gorm.io/gorm"
)

type schemaFixture struct {
	ID   int    `gorm:"primaryKey"`
	Note string `gorm:"size:60;index:idx_ddl_sample_note"`
}

const schemaFixtureTable = "lf_boot_fixture_missing_column"

func (schemaFixture) TableName() string { return schemaFixtureTable }

// Use only a disposable DB. This test never removes application columns or
// indexes. The standalone fixture creates a partially upgraded test table.
func TestMySQLConcurrentSchema(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_QUERY_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires isolated MySQL")
	}
	store := queryTestStore(t)
	const table = schemaFixtureTable
	if err := store.DB.Exec("CREATE TABLE " + table + " (id INT PRIMARY KEY)").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.DB.Exec("DROP TABLE " + table) })
	if err := store.DB.Exec("INSERT INTO " + table + " VALUES (1)").Error; err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			s, err := Open(dsn)
			if err != nil {
				t.Error(err)
				return
			}
			defer s.Close()
			err = withMySQLSchema(s.DB, func(db *gorm.DB, inventory *schemaInventory) error {
				if !inventory.columns[table]["id"] {
					t.Error("missing original column")
				}
				if err := addModelSchema(db, inventory, &schemaFixture{}); err != nil {
					return err
				}
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var n int64
	if err := store.DB.Table(table).Where("id=1 AND note IS NULL").Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("row not preserved n=%d err=%v", n, err)
	}
	if !store.DB.Migrator().HasIndex(table, "idx_ddl_sample_note") {
		t.Fatal("missing index")
	}
}
