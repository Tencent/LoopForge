package repo

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// MySQL's column-by-column migrator normally costs thousands of round trips.
// Take one database-scoped inventory under a connection lock. The inventory
// lives for this startup only. DDL remains additive and uses the model schema.
type schemaInventory struct {
	columns map[string]map[string]bool
	indexes map[string]map[string]bool
}

func readSchemaNames(db *gorm.DB, query string) (map[string]map[string]bool, error) {
	rows, err := db.Raw(query).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]map[string]bool)
	for rows.Next() {
		var table, name string
		if err := rows.Scan(&table, &name); err != nil {
			return nil, err
		}
		if result[table] == nil {
			result[table] = map[string]bool{}
		}
		result[table][strings.ToLower(name)] = true
	}
	return result, rows.Err()
}

// The deployment migration ledger uses its own lock. It may call a platform
// binary to add missing schema objects before applying versioned data SQL.
func withMySQLSchema(db *gorm.DB, apply func(*gorm.DB, *schemaInventory) error) error {
	return db.Connection(func(conn *gorm.DB) (result error) {
		// Connection hands us a single mutable statement. Start each query on
		// a fresh statement while retaining the pinned sql.Conn and its lock.
		conn = conn.Session(&gorm.Session{NewDB: true})
		const name = "SHA2(CONCAT('lf:ddl:', DATABASE()), 256)"
		var owned int
		if err := conn.Raw("SELECT GET_LOCK(" + name + ", 120)").Row().Scan(&owned); err != nil {
			return fmt.Errorf("lock schema: %w", err)
		}
		if owned != 1 {
			return fmt.Errorf("timed out waiting for schema lock")
		}
		defer func() {
			var released int
			err := conn.Raw("SELECT RELEASE_LOCK(" + name + ")").Row().Scan(&released)
			if result == nil {
				if err != nil {
					result = fmt.Errorf("unlock schema: %w", err)
				} else if released != 1 {
					result = fmt.Errorf("schema lock lost")
				}
			}
		}()
		columns, err := readSchemaNames(conn, "SELECT TABLE_NAME, COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE()")
		if err != nil {
			return fmt.Errorf("read schema columns: %w", err)
		}
		indexes, err := readSchemaNames(conn, "SELECT TABLE_NAME, INDEX_NAME FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE() AND SEQ_IN_INDEX = 1")
		if err != nil {
			return fmt.Errorf("read schema indexes: %w", err)
		}
		return apply(conn, &schemaInventory{columns, indexes})
	})
}
