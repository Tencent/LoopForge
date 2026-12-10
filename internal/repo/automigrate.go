package repo

import (
	"agentflow/internal/domain"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// autoMigrateIncremental completes every incremental DDL the running database
// is missing (columns, tables, indexes) using gorm's Migrator. Unlike a full
// AutoMigrate — which would also ALTER existing columns to match model
// defaults (e.g. rewriting JSON columns to longblob) — this only ever ADDS
// what is absent, so a production schema migrated by the master binary is
// left untouched except for genuinely missing objects.
//
// The runs.repositories / run_artifacts.repository_dir / runs.pause_requested
// / runs.human_context / runs.cancel_requested / runs.sandbox_id additions
// from the master migrations are all covered here, which removes any
// dependency on schema_migrations marker IDs.
func autoMigrateIncremental(db *gorm.DB) error {
	m := db.Migrator()
	for _, model := range allModels() {
		if !m.HasTable(model) {
			create := m
			// Bot chat may contain supplementary Unicode (emoji).
			// Do not inherit a legacy database utf8mb3 default for these tables.
			if needsUTF8MB4Table(model) && db.Dialector.Name() == "mysql" {
				create = db.Set("gorm:table_options", utf8mb4TableOptions(db)).Migrator()
			}
			if err := create.CreateTable(model); err != nil {
				return fmt.Errorf("create table %T: %w", model, err)
			}
			continue
		}
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(model); err != nil {
			return fmt.Errorf("parse schema %T: %w", model, err)
		}
		for _, field := range stmt.Schema.Fields {
			if field.DBName == "" {
				continue
			}
			if !m.HasColumn(model, field.DBName) {
				if err := m.AddColumn(model, field.DBName); err != nil {
					return fmt.Errorf("add column %T.%s: %w", model, field.DBName, err)
				}
				continue
			}
			if field.DataType == "mediumtext" {
				if err := widenTextColumn(db, model, field.DBName); err != nil {
					return fmt.Errorf("widen column %T.%s: %w", model, field.DBName, err)
				}
			}
		}
		for _, index := range stmt.Schema.ParseIndexes() {
			if !m.HasIndex(model, index.Name) {
				if err := m.CreateIndex(model, index.Name); err != nil {
					return fmt.Errorf("create index %T.%s: %w", model, index.Name, err)
				}
			}
		}
	}
	return nil
}

// widenTextColumn upgrades a legacy TEXT column to MEDIUMTEXT in place. TEXT
// caps a value at 65,535 bytes, so installations created before a column
// moved to mediumtext kept rejecting larger writes (run input and human
// context before migration 057). Only the type is revised; existing rows and
// indexes are untouched, and wide rows are stored out of line either way.
func widenTextColumn(db *gorm.DB, model any, column string) error {
	if db.Dialector.Name() != "mysql" {
		// SQLite stores column types loosely and never enforces TEXT's size.
		return nil
	}
	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(model); err != nil {
		return err
	}
	var dataType string
	if err := db.Raw(`SELECT DATA_TYPE FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`, stmt.Schema.Table, column).
		Scan(&dataType).Error; err != nil {
		return err
	}
	if !strings.EqualFold(dataType, "text") {
		return nil
	}
	return db.Exec(fmt.Sprintf("ALTER TABLE `%s` MODIFY COLUMN `%s` MEDIUMTEXT NULL", stmt.Schema.Table, column)).Error
}

func needsUTF8MB4Table(model any) bool {
	switch model.(type) {
	case domain.BotInteraction, botPendingDraftRow, botClarifySessionRow, issueImageRow, issueAttachmentRow, knowledgeConnectorRow, knowledgeConnectorUsageRow, knowledgeDocumentUsageRow, knowledgeUsageEventRow, runArtifactRow, runIssueAssetRow:
		return true
	}
	return false
}

// utf8mb4TableOptions keeps emoji-capable tables on utf8mb4 even when the
// database default is a legacy utf8mb3 charset, without pinning a collation
// the rest of the schema does not share. A hardcoded utf8mb4_unicode_ci
// leaves the schema internally mixed on servers whose utf8mb4 default
// differs (MySQL 8 utf8mb4_0900_ai_ci, MariaDB 11.8 utf8mb4_uca1400_ai_ci),
// and cross-table string comparisons such as the mr-delivery artifact JOIN
// then fail with "Illegal mix of collations". When the database default
// charset is utf8mb4 these tables inherit its default collation so they
// match every other table; otherwise they keep utf8mb4_unicode_ci. Queries
// that compare across charsets choose a compatible collation explicitly.
func utf8mb4TableOptions(db *gorm.DB) string {
	var charset, collation string
	err := db.Raw("SELECT default_character_set_name, default_collation_name FROM information_schema.SCHEMATA WHERE schema_name = DATABASE()").Row().Scan(&charset, &collation)
	if err != nil || !strings.EqualFold(charset, "utf8mb4") || !validCollationName(collation) {
		// Unknown or legacy defaults: keep the historical explicit collation,
		// which at least guarantees the utf8mb4 charset for emoji content.
		return "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci"
	}
	return "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=" + collation
}

// validCollationName guards collation identifiers interpolated into SQL.
func validCollationName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}
