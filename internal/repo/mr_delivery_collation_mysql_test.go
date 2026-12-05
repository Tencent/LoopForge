package repo

import (
	"os"
	"strings"
	"testing"
)

// TestMySQLMRDeliveryArtifactDiscoveryCollation reproduces the mixed-collation
// schema state that broke MR-delivery artifact discovery on deployments whose
// utf8mb4 default collation is not utf8mb4_unicode_ci (stock MySQL 8:
// utf8mb4_0900_ai_ci, MariaDB 11.8: utf8mb4_uca1400_ai_ci). run_artifacts was
// created with a hardcoded utf8mb4_unicode_ci while runs inherited the
// database default, and the discovery JOIN comparing the two then failed with
// "Illegal mix of collations" on every sync tick, silently disabling MR state
// discovery and refresh. It runs on the disposable local MySQL from
// `make test-mysql` through AGENTFLOW_TEST_MYSQL_DSN.
func TestMySQLMRDeliveryArtifactDiscoveryCollation(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	store, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	columnCollation := func(table, column string) string {
		t.Helper()
		var name string
		query := "SELECT collation_name FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name=? AND column_name=?"
		if err := store.DB.Raw(query, table, column).Row().Scan(&name); err != nil {
			t.Fatalf("read %s.%s collation: %v", table, column, err)
		}
		return name
	}
	var dbCharset, dbCollation string
	if err := store.DB.Raw("SELECT default_character_set_name, default_collation_name FROM information_schema.SCHEMATA WHERE schema_name = DATABASE()").Row().Scan(&dbCharset, &dbCollation); err != nil {
		t.Fatalf("read database defaults: %v", err)
	}
	artifacts := columnCollation("run_artifacts", "run_id")
	// A utf8mb4 database must not leave these tables on a collation the rest
	// of the schema does not share: the mr-delivery JOIN compares
	// run_artifacts.run_id with runs.id.
	if strings.EqualFold(dbCharset, "utf8mb4") && !strings.EqualFold(artifacts, dbCollation) {
		t.Fatalf("run_artifacts.run_id collation %s diverges from the utf8mb4 database default %s: cross-table joins fail with an illegal collation mix", artifacts, dbCollation)
	}

	// Deployments created before the fix keep the mixed schema: force that
	// state back and verify discovery still works on it.
	if !strings.EqualFold(artifacts, "utf8mb4_unicode_ci") {
		if err := store.DB.Exec("ALTER TABLE run_artifacts CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci").Error; err != nil {
			t.Fatalf("force the mixed-collation state: %v", err)
		}
		defer func() {
			if err := store.DB.Exec("ALTER TABLE run_artifacts CONVERT TO CHARACTER SET utf8mb4 COLLATE " + artifacts).Error; err != nil {
				t.Fatalf("restore run_artifacts collation %s: %v", artifacts, err)
			}
		}()
	}

	runID := "collation-discovery-run"
	artifactID := "collation-discovery-artifact"
	if err := store.DB.Exec("INSERT INTO runs (id, status, created_at, updated_at) VALUES (?, 'succeeded', NOW(3), NOW(3))", runID).Error; err != nil {
		t.Fatal(err)
	}
	defer store.DB.Exec("DELETE FROM runs WHERE id = ?", runID)
	if err := store.DB.Exec("INSERT INTO run_artifacts (id, run_id, node_id, name, content, created_at) VALUES (?, ?, 'mr', 'mr-body', ?, NOW(3))",
		artifactID, runID, "交付完成 https://git.example.com/example/collation-demo/-/merge_requests/1234 详情见产物").Error; err != nil {
		t.Fatal(err)
	}
	defer store.DB.Exec("DELETE FROM run_artifacts WHERE id = ?", artifactID)
	defer store.DB.Exec("DELETE FROM mr_delivery_states WHERE mr_project = ?", "example/collation-demo")

	// On the broken state this fails with MySQL error 1267 "Illegal mix of
	// collations" and the whole MR-delivery sync aborts every tick.
	if err := store.DiscoverMRDeliveryStatesFromArtifacts(); err != nil {
		t.Fatalf("artifact discovery failed on the %s/%s schema state: %v", dbCollation, artifacts, err)
	}
	states, err := store.ListMRDeliveryStates()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, state := range states {
		if state.MRProject == "example/collation-demo" && state.MRIID == 1234 {
			found = true
		}
	}
	if !found {
		t.Fatalf("artifact discovery did not register the merge request cited by the artifact (states: %+v)", states)
	}
}
