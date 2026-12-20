package repo

import (
	"os"
	"testing"

	"agentflow/internal/domain"
)

func TestAssistantMessageSendPreference(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			var st *Store
			var err error
			if driver == "mysql" {
				dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
				}
				st, err = Open(dsn)
			} else {
				st, err = OpenTest()
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			const userID = int64(801036)
			if err := st.DB.Where("user_id = ?", userID).Delete(&assistantPreferenceRow{}).Error; err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { st.DB.Where("user_id = ?", userID).Delete(&assistantPreferenceRow{}) })
			if st.AssistantPreferences(userID).SteerOnSend {
				t.Fatal("messages should queue by default")
			}
			for _, immediate := range []bool{true, false} {
				saved, err := st.PutAssistantPreferences(userID, domain.AssistantPreferences{SteerOnSend: immediate, Instructions: "keep this rule"})
				if err != nil {
					t.Fatal(err)
				}
				if saved.SteerOnSend != immediate || st.AssistantPreferences(userID).SteerOnSend != immediate || saved.Instructions != "keep this rule" {
					t.Fatalf("saved preferences: %+v", saved)
				}
				if st.AssistantPreferences(userID + 1).SteerOnSend {
					t.Fatal("preference leaked to another user")
				}
			}
		})
	}
}

func TestAssistantSkillsAndMemoryPreference(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			var st *Store
			var err error
			if driver == "mysql" {
				dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
				}
				st, err = Open(dsn)
			} else {
				st, err = OpenTest()
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			const userID = int64(801457)
			st.DB.Where("user_id = ?", userID).Delete(&assistantPreferenceRow{})
			t.Cleanup(func() { st.DB.Where("user_id = ?", userID).Delete(&assistantPreferenceRow{}) })
			if err := st.PutAssistantMemory(userID, "too early"); err == nil {
				t.Fatal("memory saved before the user turned it on")
			}
			saved, err := st.PutAssistantPreferences(userID, domain.AssistantPreferences{Skills: []string{"a", "b"}, MemoryEnabled: true, Memory: " 用 Go ", Instructions: "keep"})
			if err != nil {
				t.Fatal(err)
			}
			if len(saved.Skills) != 2 || saved.Skills[1] != "b" || !saved.MemoryEnabled || saved.Memory != "用 Go" {
				t.Fatalf("saved preferences: %+v", saved)
			}
			if err := st.PutAssistantMemory(userID, " 提交信息用英文 "); err != nil {
				t.Fatal(err)
			}
			got := st.AssistantPreferences(userID)
			if got.Memory != "提交信息用英文" || got.Instructions != "keep" || len(got.Skills) != 2 {
				t.Fatalf("memory update touched other settings: %+v", got)
			}
			stale := saved
			stale.Instructions = "changed"
			stale.Skills = nil
			if _, err := st.SaveAssistantPreferences(userID, stale, AssistantPreferencesKeep{Skills: true, MemoryEnabled: true, Memory: true}); err != nil {
				t.Fatal(err)
			}
			if got := st.AssistantPreferences(userID); got.Memory != "提交信息用英文" || got.Instructions != "changed" || len(got.Skills) != 2 || !got.MemoryEnabled {
				t.Fatalf("a save that keeps memory and skills replaced them: %+v", got)
			}
			const fresh = userID + 1
			st.DB.Where("user_id = ?", fresh).Delete(&assistantPreferenceRow{})
			t.Cleanup(func() { st.DB.Where("user_id = ?", fresh).Delete(&assistantPreferenceRow{}) })
			if _, err := st.SaveAssistantPreferences(fresh, domain.AssistantPreferences{MemoryEnabled: true, Memory: "first", Instructions: "new row"}, AssistantPreferencesKeep{Memory: true}); err != nil {
				t.Fatal(err)
			}
			if got := st.AssistantPreferences(fresh); got.Memory != "first" || got.Instructions != "new row" || !got.MemoryEnabled {
				t.Fatalf("a new row takes the saved values: %+v", got)
			}
			if _, err := st.PutAssistantPreferences(userID, domain.AssistantPreferences{Memory: got.Memory}); err != nil {
				t.Fatal(err)
			}
			if got := st.AssistantPreferences(userID); got.Skills != nil || got.MemoryEnabled {
				t.Fatalf("unbinding kept skills or memory on: %+v", got)
			}
			if err := st.PutAssistantMemory(userID, "after off"); err == nil {
				t.Fatal("memory saved after the user turned it off")
			}
		})
	}
}

func TestAssistantWorkspaceDriverPreference(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	const userID = int64(801042)
	if got := st.AssistantPreferences(userID).WorkspaceDriver; got != "" {
		t.Fatalf("the agent should choose by default, got %q", got)
	}
	saved, err := st.PutAssistantPreferences(userID, domain.AssistantPreferences{WorkspaceDriver: " native ", SteerOnSend: true})
	if err != nil {
		t.Fatal(err)
	}
	if saved.WorkspaceDriver != "native" || !saved.SteerOnSend || st.AssistantPreferences(userID+1).WorkspaceDriver != "" {
		t.Fatalf("saved preferences: %+v", saved)
	}
}
