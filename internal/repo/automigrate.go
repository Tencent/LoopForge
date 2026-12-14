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
	if db.Dialector.Name() == "mysql" {
		return withMySQLSchema(db, applyMissingSchema)
	}
	return applyMissingSchema(db, nil)
}

func widenRunText(db *gorm.DB) error {
	if db.Dialector.Name() != "mysql" {
		return nil
	}
	var cols []string
	if err := db.Raw("SELECT COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='runs' AND COLUMN_NAME IN ('input','human_context') AND DATA_TYPE='text'").Scan(&cols).Error; err != nil {
		return err
	}
	if len(cols) == 0 {
		return nil
	}
	var ddl []string
	for _, col := range cols {
		switch col {
		case "input", "human_context":
			ddl = append(ddl, "MODIFY COLUMN "+col+" MEDIUMTEXT NULL")
		default:
			return fmt.Errorf("unexpected run column %s", col)
		}
	}
	return db.Exec("ALTER TABLE runs " + strings.Join(ddl, ", ")).Error
}

func applyMissingSchema(db *gorm.DB, inventory *schemaInventory) error {
	for _, group := range schemaGroups() {
		for _, model := range group.rows {
			if err := addModelSchema(db, inventory, model); err != nil {
				return fmt.Errorf("schema %s (%T): %w", group.owner, model, err)
			}
		}
	}
	return widenRunText(db)
}

func addModelSchema(db *gorm.DB, inventory *schemaInventory, model any) error {
	m := db.Migrator()
	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(model); err != nil {
		return fmt.Errorf("parse schema %T: %w", model, err)
	}
	var columns, indexes map[string]bool
	if inventory != nil {
		columns, indexes = inventory.columns[stmt.Table], inventory.indexes[stmt.Table]
	}
	// Probe unknown table names individually to respect servers with
	// case folding and avoid a false CREATE on restricted metadata.
	if columns == nil && !m.HasTable(model) {
		create := m
		// Bot chat may contain supplementary Unicode (emoji).
		// Do not inherit a legacy database utf8mb3 default for these tables.
		if needsUTF8MB4Table(model) && db.Dialector.Name() == "mysql" {
			create = db.Set("gorm:table_options", utf8mb4TableOptions(db)).Migrator()
		}
		if err := create.CreateTable(model); err != nil {
			return fmt.Errorf("create table %T: %w", model, err)
		}
		return nil
	}
	for _, field := range stmt.Schema.Fields {
		if field.DBName == "" {
			continue
		}
		if !columns[strings.ToLower(field.DBName)] && !m.HasColumn(model, field.DBName) {
			if err := m.AddColumn(model, field.DBName); err != nil {
				return fmt.Errorf("add column %T.%s: %w", model, field.DBName, err)
			}
		}
	}
	for _, index := range stmt.Schema.ParseIndexes() {
		if !indexes[strings.ToLower(index.Name)] && !m.HasIndex(model, index.Name) {
			if err := m.CreateIndex(model, index.Name); err != nil {
				return fmt.Errorf("create index %T.%s: %w", model, index.Name, err)
			}
		}
	}
	return nil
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
