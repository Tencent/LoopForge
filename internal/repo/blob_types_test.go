package repo

import (
	"regexp"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// The blob columns carry a size instead of a MySQL-only type so one tag maps
// to mediumblob/longblob on MySQL and bytea on PostgreSQL. No connection is
// opened: both drivers open lazily and DataTypeOf is pure.
func TestBlobColumnTypesPerDialect(t *testing.T) {
	my, err := gorm.Open(mysql.New(mysql.Config{DSN: "u:p@tcp(127.0.0.1:1)/x", SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	pg, err := gorm.Open(postgres.New(postgres.Config{DSN: "postgres://u:p@127.0.0.1:1/x"}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		model             any
		column            string
		mysqlType, pgType string
	}{
		{skillFileRow{}, "content", "mediumblob", "bytea"},
		{mcpFileRow{}, "content", "mediumblob", "bytea"},
		{workspaceCheckpointChunk{}, "data", "mediumblob", "bytea"},
		{WorkspaceCheckpoint{}, "archive", "mediumblob", "bytea"},
		{previewBlobRow{}, "content", "longblob", "bytea"},
	} {
		for _, d := range []struct {
			db   *gorm.DB
			want string
		}{{my, tc.mysqlType}, {pg, tc.pgType}} {
			stmt := &gorm.Statement{DB: d.db}
			if err := stmt.Parse(tc.model); err != nil {
				t.Fatal(err)
			}
			field := stmt.Schema.LookUpField(tc.column)
			if field == nil {
				t.Fatalf("%T has no column %s", tc.model, tc.column)
			}
			if got := d.db.Dialector.DataTypeOf(field); got != d.want {
				t.Errorf("%s %T.%s = %s, want %s", d.db.Dialector.Name(), tc.model, tc.column, got, d.want)
			}
		}
	}
}

// Every `type:json` column is jsonb on PostgreSQL and stays json on MySQL.
// Both the dialector and its migrator must agree, because AutoMigrate asks
// the migrator.
func TestJSONColumnsAreJSONBOnPostgres(t *testing.T) {
	my, err := gorm.Open(mysql.New(mysql.Config{DSN: "u:p@tcp(127.0.0.1:1)/x", SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	pg, err := gorm.Open(mustPostgresDialector(t), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, model := range allModels() {
		stmt := &gorm.Statement{DB: pg}
		if err := stmt.Parse(model); err != nil {
			t.Fatal(err)
		}
		for _, field := range stmt.Schema.Fields {
			if string(field.DataType) != "json" {
				continue
			}
			seen++
			// Constraints (NOT NULL, DEFAULT) may follow the type.
			if got := pg.Migrator().FullDataTypeOf(field).SQL; strings.Fields(got)[0] != "jsonb" {
				t.Errorf("postgres %s.%s = %q, want jsonb", stmt.Schema.Table, field.DBName, got)
			}
			if got := my.Migrator().FullDataTypeOf(field).SQL; strings.Fields(got)[0] != "json" {
				t.Errorf("mysql %s.%s = %q, want json", stmt.Schema.Table, field.DBName, got)
			}
		}
	}
	if seen < 40 {
		t.Fatalf("only %d json columns found; the model scan is broken", seen)
	}
}

// Models may size large columns with MySQL-only types (mediumtext,
// mediumblob, ...); PostgreSQL must get text/bytea for them, or AutoMigrate
// fails and the platform cannot start on PostgreSQL.
func TestPostgresModelsUseNoMySQLOnlyTypes(t *testing.T) {
	pg, err := gorm.Open(mustPostgresDialector(t), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	mysqlOnly := regexp.MustCompile(`(?i)\b(tiny|medium|long)(text|blob)\b|\bdatetime\b|\bunsigned\b`)
	for _, model := range allModels() {
		stmt := &gorm.Statement{DB: pg}
		if err := stmt.Parse(model); err != nil {
			t.Fatal(err)
		}
		for _, field := range stmt.Schema.Fields {
			if field.DBName == "" {
				continue
			}
			if got := pg.Migrator().FullDataTypeOf(field).SQL; mysqlOnly.MatchString(got) {
				t.Errorf("postgres %s.%s = %q", stmt.Schema.Table, field.DBName, got)
			}
		}
	}
}
