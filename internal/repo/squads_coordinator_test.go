package repo

import (
	"testing"
)

func TestSquadCoordinatorUpgradeDefaultsToManual(t *testing.T) {
	// OpenTest always creates a fresh, in-memory SQLite database.
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.DB.Exec("ALTER TABLE issue_squads DROP COLUMN auto_handoff").Error; err != nil {
		t.Fatal(err)
	}
	err = st.DB.Exec("INSERT INTO issue_squads(project_id, issue_id, revision, agent_ids, user_ids) VALUES (?, ?, ?, ?, ?)", "p", "i", 23, `["a"]`, `[42]`).Error
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := autoMigrateIncremental(st.DB); err != nil {
			t.Fatal(err)
		}
		got, err := st.IssueSquad(t.Context(), "p", "i")
		if err != nil {
			t.Fatal(err)
		}
		if got.AutoHandoff || got.Revision != 23 || len(got.AgentIDs) != 1 || got.AgentIDs[0] != "a" || len(got.UserIDs) != 1 || got.UserIDs[0] != 42 {
			t.Fatal("legacy squad changed during upgrade")
		}
	}
}
