package repo

import (
	"database/sql"
	"encoding/json"
	"os"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func productDeliveryTemplatePayload(t *testing.T, design string, review map[string]any) string {
	t.Helper()
	node := func(id string) map[string]any {
		return map[string]any{"id": id, "type": "agent", "agentId": "generic-product-delivery-" + id, "maxAttempts": 2}
	}
	reviewNode := node("review")
	for key, value := range review {
		reviewNode[key] = value
	}
	edge := func(source, target string) map[string]any {
		return map[string]any{"id": source + "-" + target, "source": source, "target": target, "when": "success"}
	}
	raw, err := json.Marshal(map[string]any{"Workflow": map[string]any{
		"id":    "generic-product-delivery",
		"nodes": []map[string]any{node("clarify"), node(design), reviewNode, node("accept"), node("deliver")},
		"edges": []map[string]any{edge("clarify", design), edge(design, "review"), edge("review", "accept"), edge("accept", "deliver")},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestMySQLProductReviewReworkMigrationKeepsCustomizedTemplates(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_PRODUCT_REWORK_MIGRATION_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an empty, disposable MySQL database")
	}
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.MultiStatements = true
	db, err := sql.Open("mysql", config.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	var tables int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if config.DBName == "" || tables != 0 {
		t.Fatal("requires an empty, disposable MySQL database")
	}
	if _, err := conn.ExecContext(ctx, `CREATE TABLE generic_templates (
  id VARCHAR(64) PRIMARY KEY, name VARCHAR(255), payload JSON NOT NULL, updated_at DATETIME(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/044_product_delivery_review_rework.sql")
	if err != nil {
		t.Fatal(err)
	}
	review := func(payload string) (rejectTo sql.NullString, maxReworks sql.NullInt64) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, "DELETE FROM generic_templates"); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, "INSERT INTO generic_templates (id, name, payload) VALUES ('generic-product-delivery', '通用产品方案 LOOP', ?)", payload); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, string(migration)); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRowContext(ctx, `SELECT JSON_UNQUOTE(JSON_EXTRACT(payload, '$.Workflow.nodes[2].rejectTo')),
  JSON_EXTRACT(payload, '$.Workflow.nodes[2].maxReworks') FROM generic_templates WHERE id = 'generic-product-delivery'`).Scan(&rejectTo, &maxReworks); err != nil {
			t.Fatal(err)
		}
		return rejectTo, maxReworks
	}

	if rejectTo, maxReworks := review(productDeliveryTemplatePayload(t, "design", nil)); rejectTo.String != "design" || maxReworks.Int64 != 2 {
		t.Fatalf("pre-044 stock template got rejectTo=%v maxReworks=%v, want design and 2", rejectTo, maxReworks)
	}
	// Re-saving the template from the application writes "maxReworks": 0.
	if rejectTo, maxReworks := review(productDeliveryTemplatePayload(t, "design", map[string]any{"maxReworks": 0})); rejectTo.String != "design" || maxReworks.Int64 != 2 {
		t.Fatalf("re-saved stock template got rejectTo=%v maxReworks=%v, want design and 2", rejectTo, maxReworks)
	}
	// A fresh install loads the seed, which already carries the rework target, before 044 runs.
	if rejectTo, maxReworks := review(productDeliveryTemplatePayload(t, "design", map[string]any{"rejectTo": "design", "maxReworks": 2})); rejectTo.String != "design" || maxReworks.Int64 != 2 {
		t.Fatalf("seeded template got rejectTo=%v maxReworks=%v, want it unchanged", rejectTo, maxReworks)
	}
	if rejectTo, maxReworks := review(productDeliveryTemplatePayload(t, "proposal", map[string]any{"maxReworks": 7})); rejectTo.Valid || maxReworks.Int64 != 7 {
		t.Fatalf("customized template got rejectTo=%v maxReworks=%v, want it untouched", rejectTo, maxReworks)
	}
	if rejectTo, _ := review(productDeliveryTemplatePayload(t, "proposal", nil)); rejectTo.Valid {
		t.Fatalf("a template without a design step got rejectTo=%v", rejectTo)
	}
	if rejectTo, maxReworks := review(productDeliveryTemplatePayload(t, "design", map[string]any{"maxReworks": 5})); rejectTo.Valid || maxReworks.Int64 != 5 {
		t.Fatalf("a tuned rework budget got rejectTo=%v maxReworks=%v, want it untouched", rejectTo, maxReworks)
	}
}
